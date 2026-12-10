package main

import (
	"net/http"
	"strconv"
	"strings"

	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/pkg/database"
)

// Universal search (Phase 8C.2): one grouped response across businesses,
// products, services, and verified doctors. Every branch applies the same
// eligibility gates as the dedicated discovery endpoints (approved +
// published + coverage-locality when given; synthetic excluded outside QA).
// Ranking: exact name > prefix > trigram similarity > substring, then name.
// Typo tolerance comes from pg_trgm (`%` operator + similarity()) with an
// ILIKE substring fallback so short queries (<3 chars) still match.
//
// Optional auth: signed-in users get `search_submitted` engagement events
// recorded for trending/recents (8C.1 taxonomy). Anonymous is allowed.

type universalSearchOptions struct {
	query     string
	city      string
	locality  string
	category  string
	lat, lng  float64
	hasLoc    bool
	radiusM   int
	openNow   bool
	available bool
	limit     int
	offset    int
}

func parseUniversalSearch(r *http.Request) (universalSearchOptions, string) {
	q := r.URL.Query()
	o := universalSearchOptions{
		query:    normalizeSearchText(q.Get("q")),
		city:     strings.TrimSpace(q.Get("city")),
		locality: strings.TrimSpace(q.Get("locality")),
		category: strings.TrimSpace(q.Get("category")),
		radiusM:  5000,
		openNow:  q.Get("open_now") == "true",
		limit:    20,
	}
	if len(o.query) > 100 || len(o.city) > 120 || len(o.locality) > 120 || len(o.category) > 80 {
		return o, "Check the search text and filters."
	}
	if o.locality != "" && o.city == "" {
		return o, "A locality search requires its city."
	}
	latStr, lngStr := q.Get("lat"), q.Get("lng")
	if latStr != "" || lngStr != "" {
		lat, err1 := strconv.ParseFloat(latStr, 64)
		lng, err2 := strconv.ParseFloat(lngStr, 64)
		if err1 != nil || err2 != nil || lat < -90 || lat > 90 || lng < -180 || lng > 180 {
			return o, "Invalid coordinates."
		}
		o.lat, o.lng, o.hasLoc = lat, lng, true
	}
	if v := q.Get("radius_m"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 100 || n > 50000 {
			return o, "Radius must be between 100 and 50000 meters."
		}
		o.radiusM = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 50 {
			return o, "Limit must be between 1 and 50."
		}
		o.limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 10000 {
			return o, "Offset is out of range."
		}
		o.offset = n
	}
	if q.Get("available_now") == "true" {
		o.available = true
	}
	return o, ""
}

// matchRankSQL yields a 0..3 rank (0 best) for a name column against $n.
func matchRankSQL(col string, param int) string {
	p := "$" + strconv.Itoa(param)
	return `(CASE WHEN lower(` + col + `) = lower(` + p + `) THEN 0
		WHEN lower(` + col + `) LIKE lower(` + p + `) || '%' THEN 1
		WHEN ` + col + ` % ` + p + ` THEN 2
		ELSE 3 END)`
}

func simSQL(col string, param int) string {
	return `similarity(` + col + `, $` + strconv.Itoa(param) + `)`
}

// universalOpenNowSQL mirrors discovery.universalOpenNowSQL (unexported there).
// Keep in sync: approved business open per business_hours in Asia/Kolkata.
const universalOpenNowSQL = `EXISTS (
	SELECT 1 FROM business_hours bh
	CROSS JOIN LATERAL (SELECT now() AT TIME ZONE 'Asia/Kolkata' AS local_now) clock
	WHERE bh.business_id = b.id AND bh.is_closed = false
	  AND bh.opens_at IS NOT NULL AND bh.closes_at IS NOT NULL
	  AND (
		(bh.weekday = EXTRACT(DOW FROM clock.local_now)::int AND (
			(bh.opens_at < bh.closes_at AND bh.opens_at <= clock.local_now::time AND bh.closes_at > clock.local_now::time)
			OR (bh.opens_at > bh.closes_at AND bh.opens_at <= clock.local_now::time)
		))
		OR (bh.weekday = ((EXTRACT(DOW FROM clock.local_now)::int + 6) % 7)
			AND bh.opens_at > bh.closes_at AND bh.closes_at > clock.local_now::time)
	  )
)`

func handleUniversalSearch(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request) {
	opt, msg := parseUniversalSearch(r)
	if msg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
		return
	}
	// Optional auth: signed-in users get recents/event recording; anonymous
	// search is fully supported (cold start). Invalid tokens degrade to
	// anonymous rather than failing the search.
	userID := ""
	if authSvc != nil {
		if tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "); tok != "" {
			if claims, err := authSvc.ValidateAccessToken(r.Context(), tok); err == nil {
				userID = claims.Subject
			}
		}
	}
	if opt.query == "" && !opt.hasLoc && opt.category == "" {
		writeJSON(w, http.StatusOK, envelope{
			"data": map[string]interface{}{
				"businesses": []interface{}{}, "products": []interface{}{},
				"services": []interface{}{}, "doctors": []interface{}{},
			},
			"meta": map[string]string{"request_id": "universal-search"},
		})
		return
	}

	// Record the search for signed-in users (trending/recents in 8C.3+).
	if userID != "" && opt.query != "" {
		go func() {
			_, _ = db.Exec(`
				INSERT INTO customer_engagement_events (user_id, event_type, entity_type, entity_id)
				VALUES ($1, 'search_submitted', 'category', $2)
			`, userID, truncRunes(opt.query, 80))
		}()
	}

	// Multilingual alias expansion (8C.3): canonical terms matched with the
	// same substring/word-similarity predicates as the primary query.
	terms := expandSearchTerms(db, r, opt.query)
	expansions := []string{}
	if len(terms) > 1 {
		expansions = terms[1:]
	}

	groups := map[string]interface{}{}

	// --- Businesses (shops & professionals) ---
	{
		where := []string{"b.status = 'approved'", "b.is_synthetic = false"}
		args := []interface{}{opt.query}
		idx := 2
		if opt.city != "" {
			where = append(where, "lower(b.city) = lower($"+strconv.Itoa(idx)+")")
			args = append(args, opt.city)
			idx++
		}
		if opt.locality != "" {
			where = append(where, "lower(btrim(b.locality)) = lower($"+strconv.Itoa(idx)+")")
			args = append(args, opt.locality)
			idx++
		}
		if opt.category != "" {
			where = append(where, "b.category_slug = $"+strconv.Itoa(idx))
			args = append(args, opt.category)
			idx++
		}
		if opt.hasLoc {
			where = append(where, "ST_DWithin(b.location, ST_SetSRID(ST_MakePoint($"+strconv.Itoa(idx)+", $"+strconv.Itoa(idx+1)+")::geography, 4326), $"+strconv.Itoa(idx+2)+")")
			args = append(args, opt.lng, opt.lat, opt.radiusM)
			idx += 3
		}
		if opt.openNow {
			where = append(where, universalOpenNowSQL)
		}
		if opt.available {
			where = append(where, "EXISTS (SELECT 1 FROM professional_profiles pp WHERE pp.business_id = b.id AND pp.accepts_requests = true)")
		}
		if opt.query != "" {
			pred := "(b.name ILIKE '%' || $1 || '%' OR word_similarity($1, b.name) > 0.35 OR COALESCE(b.description,'') ILIKE '%' || $1 || '%'"
			if len(expansions) > 0 {
				pred += " OR " + matchClause("b.name", idx+2, expansions)
				pred += " OR " + matchClause("COALESCE(b.description,'')", idx+2, expansions)
			}
			pred += ")"
			where = append(where, pred)
		}
		orderExpr := "b.name ASC"
		if opt.query != "" {
			orderExpr = matchRankSQL("b.name", 1) + ", " + simSQL("b.name", 1) + " DESC, b.name ASC"
		}
		query := `
			SELECT b.id::text, b.name, COALESCE(b.category_slug,'') , COALESCE(b.city,''), COALESCE(b.locality,''),
			       COALESCE(b.cover_photo_url,''), COALESCE(b.verification_status,''),
			       ` + universalOpenNowSQL + ` AS is_open_now
			FROM businesses b
			WHERE ` + strings.Join(where, " AND ") + `
			ORDER BY ` + orderExpr + `
			LIMIT $` + strconv.Itoa(idx) + ` OFFSET $` + strconv.Itoa(idx+1)
		args = append(args, opt.limit, opt.offset)
		for _, e := range expansions {
			args = append(args, e)
		}
		rows, err := db.QueryxContext(r.Context(), query, args...)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to search businesses.")
			return
		}
		defer rows.Close()
		items := []map[string]interface{}{}
		for rows.Next() {
			var id, name, cat, city, loc, cover, verif string
			var open bool
			if err := rows.Scan(&id, &name, &cat, &city, &loc, &cover, &verif, &open); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read search results.")
				return
			}
			items = append(items, map[string]interface{}{
				"id": id, "name": name, "category_slug": cat, "city": city,
				"locality": loc, "image_url": cover, "verified": verif == "verified",
				"is_open_now": open,
			})
		}
		groups["businesses"] = items
	}

	// --- Products ---
	{
		where := []string{"p.is_published = true", "p.pack_parent_id IS NULL", "b.status = 'approved'", "b.is_synthetic = false"}
		args := []interface{}{opt.query}
		idx := 2
		if opt.city != "" {
			where = append(where, "lower(b.city) = lower($"+strconv.Itoa(idx)+")")
			args = append(args, opt.city)
			idx++
		}
		if opt.locality != "" {
			where = append(where, "lower(btrim(b.locality)) = lower($"+strconv.Itoa(idx)+")")
			args = append(args, opt.locality)
			idx++
		}
		if opt.category != "" {
			where = append(where, "b.category_slug = $"+strconv.Itoa(idx))
			args = append(args, opt.category)
			idx++
		}
		if opt.query != "" {
			pred := "(p.name ILIKE '%' || $1 || '%' OR word_similarity($1, p.name) > 0.35"
			if len(expansions) > 0 {
				pred += " OR " + matchClause("p.name", idx+2, expansions)
			}
			pred += ")"
			where = append(where, pred)
		}
		orderExpr := "p.name ASC"
		if opt.query != "" {
			orderExpr = matchRankSQL("p.name", 1) + ", " + simSQL("p.name", 1) + " DESC, p.name ASC"
		}
		query := `
			SELECT p.id::text, p.name, COALESCE(p.price::text,''), COALESCE(p.currency,'INR'),
			       COALESCE(p.image_url, b.cover_photo_url, ''), b.id::text, COALESCE(b.name,'')
			FROM products p
			JOIN businesses b ON b.id = p.business_id
			WHERE ` + strings.Join(where, " AND ") + `
			ORDER BY ` + orderExpr + `
			LIMIT $` + strconv.Itoa(idx) + ` OFFSET $` + strconv.Itoa(idx+1)
		args = append(args, opt.limit, opt.offset)
		for _, e := range expansions {
			args = append(args, e)
		}
		rows, err := db.QueryxContext(r.Context(), query, args...)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to search products.")
			return
		}
		defer rows.Close()
		items := []map[string]interface{}{}
		for rows.Next() {
			var id, name, price, curr, img, bizID, bizName string
			if err := rows.Scan(&id, &name, &price, &curr, &img, &bizID, &bizName); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read search results.")
				return
			}
			items = append(items, map[string]interface{}{
				"id": id, "name": name, "price": price, "currency": curr,
				"image_url": img, "business_id": bizID, "business_name": bizName,
			})
		}
		groups["products"] = items
	}

	// --- Services ---
	{
		where := []string{"s.is_active = true", "b.status = 'approved'", "b.is_synthetic = false"}
		args := []interface{}{opt.query}
		idx := 2
		if opt.category != "" {
			where = append(where, "s.service_category_slug = $"+strconv.Itoa(idx))
			args = append(args, opt.category)
			idx++
		}
		if opt.city != "" {
			where = append(where, "lower(b.city) = lower($"+strconv.Itoa(idx)+")")
			args = append(args, opt.city)
			idx++
		}
		if opt.locality != "" {
			where = append(where, "lower(btrim(b.locality)) = lower($"+strconv.Itoa(idx)+")")
			args = append(args, opt.locality)
			idx++
		}
		if opt.hasLoc {
			where = append(where, "ST_DWithin(b.location, ST_SetSRID(ST_MakePoint($"+strconv.Itoa(idx)+", $"+strconv.Itoa(idx+1)+")::geography, 4326), $"+strconv.Itoa(idx+2)+")")
			args = append(args, opt.lng, opt.lat, opt.radiusM)
			idx += 3
		}
		if opt.query != "" {
			pred := "(s.name ILIKE '%' || $1 || '%' OR word_similarity($1, s.name) > 0.35"
			if len(expansions) > 0 {
				pred += " OR " + matchClause("s.name", idx+2, expansions)
			}
			pred += ")"
			where = append(where, pred)
		}
		orderExpr := "s.name ASC"
		if opt.query != "" {
			orderExpr = matchRankSQL("s.name", 1) + ", " + simSQL("s.name", 1) + " DESC, s.name ASC"
		}
		query := `
			SELECT s.id::text, s.name, COALESCE(s.service_category_slug,''), COALESCE(s.pricing_model,''),
			       COALESCE(s.image_url, b.cover_photo_url, ''), b.id::text, COALESCE(b.name,'')
			FROM services s
			JOIN businesses b ON b.id = s.business_id
			WHERE ` + strings.Join(where, " AND ") + `
			ORDER BY ` + orderExpr + `
			LIMIT $` + strconv.Itoa(idx) + ` OFFSET $` + strconv.Itoa(idx+1)
		args = append(args, opt.limit, opt.offset)
		for _, e := range expansions {
			args = append(args, e)
		}
		rows, err := db.QueryxContext(r.Context(), query, args...)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to search services.")
			return
		}
		defer rows.Close()
		items := []map[string]interface{}{}
		for rows.Next() {
			var id, name, cat, pricing, img, bizID, bizName string
			if err := rows.Scan(&id, &name, &cat, &pricing, &img, &bizID, &bizName); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read search results.")
				return
			}
			items = append(items, map[string]interface{}{
				"id": id, "name": name, "service_category_slug": cat,
				"pricing_model": pricing, "image_url": img,
				"business_id": bizID, "business_name": bizName,
			})
		}
		groups["services"] = items
	}

	// --- Doctors (verified + publicly approved only; neutral discovery) ---
	{
		where := []string{
			"dp.is_public_approved = true",
			"dp.verification_status = 'verified'",
			"dp.operational_status != 'suspended'",
			"dl.association_status = 'approved'",
			"dl.is_active = true",
			"b.status = 'approved'",
			"b.is_synthetic = false",
		}
		args := []interface{}{opt.query}
		idx := 2
		if opt.city != "" {
			where = append(where, "lower(b.city) = lower($"+strconv.Itoa(idx)+")")
			args = append(args, opt.city)
			idx++
		}
		if opt.locality != "" {
			where = append(where, "lower(btrim(b.locality)) = lower($"+strconv.Itoa(idx)+")")
			args = append(args, opt.locality)
			idx++
		}
		useDoctorExpansions := false
		if opt.query != "" {
			// Class-keyword rule: when the (expanded) query names the entity
			// class itself ("doctor", via any language), return all eligible
			// doctors instead of requiring a name substring match.
			classQuery := false
			for _, t := range append([]string{opt.query}, expansions...) {
				if t == "doctor" || t == "doctors" {
					classQuery = true
					break
				}
			}
			if !classQuery {
				useDoctorExpansions = len(expansions) > 0
				pred := "(dp.full_name ILIKE '%' || $1 || '%' OR word_similarity($1, dp.full_name) > 0.35 OR sp.name_en ILIKE '%' || $1 || '%'"
				if len(expansions) > 0 {
					pred += " OR " + matchClause("dp.full_name", idx+2, expansions)
					pred += " OR " + matchClause("sp.name_en", idx+2, expansions)
				}
				pred += ")"
				where = append(where, pred)
			}
		}
		orderExpr := "dp.full_name ASC"
		rankSelect := ""
		if opt.query != "" {
			orderExpr = "match_rank, sim DESC, dp.full_name ASC"
			rankSelect = ", " + matchRankSQL("dp.full_name", 1) + " AS match_rank, " + simSQL("dp.full_name", 1) + " AS sim"
		}
		query := `
			SELECT dp.id::text, dp.full_name, COALESCE(dp.qualifications,''),
			       COALESCE(sp.name_en,''), COALESCE(dp.profile_photo_url,''),
			       count(DISTINCT dl.id) AS locations` + rankSelect + `
			FROM doctor_profiles dp
			JOIN specializations sp ON sp.id = dp.primary_specialization_id
			JOIN doctor_locations dl ON dl.doctor_id = dp.id
			JOIN businesses b ON b.id = dl.business_id
			WHERE ` + strings.Join(where, " AND ") + `
			GROUP BY dp.id, dp.full_name, dp.qualifications, sp.name_en, dp.profile_photo_url
			ORDER BY ` + orderExpr + `
			LIMIT $` + strconv.Itoa(idx) + ` OFFSET $` + strconv.Itoa(idx+1)
		args = append(args, opt.limit, opt.offset)
		if useDoctorExpansions {
			for _, e := range expansions {
				args = append(args, e)
			}
		}
		rows, err := db.QueryxContext(r.Context(), query, args...)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to search doctors.")
			return
		}
		defer rows.Close()
		items := []map[string]interface{}{}
		for rows.Next() {
			var id, name, qual, spec, photo string
			var locs int64
			if opt.query != "" {
				var rank int
				var sim float64
				if err := rows.Scan(&id, &name, &qual, &spec, &photo, &locs, &rank, &sim); err != nil {
					writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read search results.")
					return
				}
			} else if err := rows.Scan(&id, &name, &qual, &spec, &photo, &locs); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read search results.")
				return
			}
			items = append(items, map[string]interface{}{
				"id": id, "full_name": name, "qualifications": qual,
				"specialization": spec, "profile_photo_url": photo,
				"location_count": locs,
			})
		}
		groups["doctors"] = items
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": groups,
		"meta": map[string]string{"request_id": "universal-search"},
	})
}

func handleSearchSuggestions(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request) {
	q := normalizeSearchText(r.URL.Query().Get("q"))
	if len(q) > 100 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Search text is too long.")
		return
	}
	userID := ""
	if authSvc != nil {
		if tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "); tok != "" {
			if claims, err := authSvc.ValidateAccessToken(r.Context(), tok); err == nil {
				userID = claims.Subject
			}
		}
	}
	type suggestion struct {
		Text string `json:"text"`
		Kind string `json:"kind"`
	}
	suggestions := []suggestion{}

	if len(q) >= 2 {
		// Businesses + products + services name matches, incl. alias expansion.
		terms := expandSearchTerms(db, r, q)
		expansions := []string{}
		if len(terms) > 1 {
			expansions = terms[1:]
		}
		expArgs := make([]interface{}, 0, len(expansions)*3)
		for _, e := range expansions {
			expArgs = append(expArgs, e, e, e)
		}
		bizExp := matchClause("b.name", 2, expansions)
		prodExp := matchClause("p.name", 2+len(expansions), expansions)
		svcExp := matchClause("s.name", 2+2*len(expansions), expansions)
		or := func(clause string) string {
			if clause == "" {
				return ""
			}
			return " OR " + clause
		}
		query := `
			SELECT text, kind, sim FROM (
				(SELECT b.name AS text, 'business' AS kind, similarity(b.name, $1) AS sim FROM businesses b
					WHERE b.status='approved' AND b.is_synthetic=false AND (b.name ILIKE '%' || $1 || '%' OR word_similarity($1, b.name) > 0.35` + or(bizExp) + `) LIMIT 4)
				UNION ALL
				(SELECT p.name, 'product', similarity(p.name, $1) FROM products p JOIN businesses b ON b.id=p.business_id
					WHERE p.is_published AND b.status='approved' AND b.is_synthetic=false AND (p.name ILIKE '%' || $1 || '%' OR word_similarity($1, p.name) > 0.35` + or(prodExp) + `) LIMIT 4)
				UNION ALL
				(SELECT s.name, 'service', similarity(s.name, $1) FROM services s JOIN businesses b ON b.id=s.business_id
					WHERE s.is_active AND b.status='approved' AND b.is_synthetic=false AND (s.name ILIKE '%' || $1 || '%' OR word_similarity($1, s.name) > 0.35` + or(svcExp) + `) LIMIT 4)
			) u
			ORDER BY sim DESC
			LIMIT 8
		`
		args := append([]interface{}{q}, expArgs...)
		rows, err := db.QueryxContext(r.Context(), query, args...)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load suggestions.")
			return
		}
		defer rows.Close()
		for rows.Next() {
			var s suggestion
			var sim float64
			if err := rows.Scan(&s.Text, &s.Kind, &sim); err == nil {
				suggestions = append(suggestions, s)
			}
		}
	}

	// Recent searches for signed-in users (entity_id carries the term).
	if userID != "" {
		rows, err := db.QueryxContext(r.Context(), `
			SELECT DISTINCT entity_id FROM customer_engagement_events
			WHERE user_id=$1 AND event_type='search_submitted' AND entity_id<>''
			ORDER BY created_at DESC LIMIT 5
		`, userID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var term string
				if err := rows.Scan(&term); err == nil && term != "" {
					suggestions = append(suggestions, suggestion{Text: term, Kind: "recent"})
				}
			}
		}
	}

	if suggestions == nil {
		suggestions = []suggestion{}
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": suggestions,
		"meta": map[string]string{"request_id": "search-suggestions"},
	})
}

func truncRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
