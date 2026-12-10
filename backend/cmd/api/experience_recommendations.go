package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/experience"
	"grepmind-near/backend/pkg/database"
)

// Phase 8C.5 — recommendation endpoint + admin settings/placements.
// Eligibility gates run in SQL first (approved, non-synthetic, locality/
// coverage, active); the pure scorer in internal/experience only ranks.
// Sponsored placements are resolved separately and never enter ranking.

type recoCandidateRow struct {
	it             experienceCatalogItem
	businessID     string
	categorySlug   string
	popularity     int64
	affinity       int64
	reviewAvg      float64
	hasReview      bool
	distanceM      *float64
	favoriteMatch  bool
}

func loadRecommendationWeights(r *http.Request, db *database.DB) (experience.Weights, bool) {
	var raw []byte
	var enabled bool
	err := db.QueryRowxContext(r.Context(), `SELECT weights, enabled FROM recommendation_settings WHERE singleton = true`).Scan(&raw, &enabled)
	if err != nil {
		return experience.DefaultWeights(), true
	}
	w := experience.DefaultWeights()
	_ = json.Unmarshal(raw, &w)
	return w, enabled
}

func fetchRecoCandidates(r *http.Request, db *database.DB, userID string, favorites []string, city, locality string, lat, lng *float64, limit int) []recoCandidateRow {
	args := []interface{}{}
	idx := 1
	where := []string{"b.status = 'approved'", "b.is_synthetic = false"}
	if city != "" {
		where = append(where, "lower(b.city) = lower($"+strconv.Itoa(idx)+")")
		args = append(args, city)
		idx++
	}
	if locality != "" {
		where = append(where, "lower(btrim(b.locality)) = lower($"+strconv.Itoa(idx)+")")
		args = append(args, locality)
		idx++
	}
	distExpr := "NULL::double precision"
	if lat != nil && lng != nil {
		where = append(where, "ST_DWithin(b.location, ST_SetSRID(ST_MakePoint($"+strconv.Itoa(idx)+", $"+strconv.Itoa(idx+1)+")::geography, 4326), 15000)")
		args = append(args, *lng, *lat)
		idx += 2
		distExpr = "ST_Distance(b.location, ST_SetSRID(ST_MakePoint($"+strconv.Itoa(idx-2)+", $"+strconv.Itoa(idx-1)+")::geography, 4326))"
	}
	affinityExpr := "0::bigint"
	if userID != "" {
		affinityExpr = `(SELECT count(*) FROM customer_engagement_events e
			WHERE e.user_id = $` + strconv.Itoa(idx) + ` AND (
				e.entity_id = b.id::text
				OR (e.entity_type = 'category' AND e.entity_id = b.category_slug)
			))`
		args = append(args, userID)
		idx++
	}
	query := `
		SELECT b.id::text, b.name, COALESCE(b.category_slug,''), COALESCE(c.name, b.category_slug),
		       COALESCE(b.city,''), COALESCE(b.locality,''), COALESCE(b.cover_photo_url,''),
		       (SELECT count(*) FROM customer_orders o WHERE o.business_id=b.id AND o.status IN ('completed','delivered'))
		       + (SELECT count(*) FROM service_requests sr WHERE sr.business_id=b.id AND sr.status='completed') AS popularity,
		       (SELECT COALESCE(avg(rating::double precision),0) FROM service_request_reviews r WHERE r.business_id=b.id) AS review_avg,
		       EXISTS(SELECT 1 FROM service_request_reviews r WHERE r.business_id=b.id) AS has_reviews,
		       ` + affinityExpr + ` AS affinity,
		       ` + distExpr + ` AS distance_m
		FROM businesses b
		LEFT JOIN categories c ON c.slug = b.category_slug
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY popularity DESC, b.name ASC
		LIMIT $` + strconv.Itoa(idx)
	args = append(args, limit)
	rows, err := db.QueryxContext(r.Context(), query, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	favSet := map[string]bool{}
	for _, f := range favorites {
		favSet[strings.ToLower(f)] = true
	}
	out := []recoCandidateRow{}
	for rows.Next() {
		var row recoCandidateRow
		var dist sql.NullFloat64
		var locality string
		var reviewAvg float64
		if err := rows.Scan(&row.it.ID, &row.it.Name, &row.categorySlug, &row.it.CategoryName,
			&row.it.City, &locality, &row.it.ImageURL, &row.popularity, &reviewAvg, &row.hasReview,
			&row.affinity, &dist); err != nil {
			continue
		}
		_ = locality
		row.it.Type = "business"
		row.it.BusinessID = row.it.ID
		row.it.BusinessName = row.it.Name
		row.it.Currency = "INR"
		row.businessID = row.it.ID
		row.reviewAvg = reviewAvg
		row.favoriteMatch = favSet[strings.ToLower(row.categorySlug)]
		if dist.Valid {
			v := dist.Float64
			row.distanceM = &v
		}
		out = append(out, row)
	}
	return out
}

func rankCandidates(rows []recoCandidateRow, w experience.Weights, hasPreferenceData bool) []experience.Scored {
	cands := make([]experience.Candidate, 0, len(rows))
	byID := map[string]recoCandidateRow{}
	for _, row := range rows {
		cands = append(cands, experience.Candidate{
			ID: row.it.ID, Type: row.it.Type, BusinessID: row.businessID, Name: row.it.Name,
			FavoriteMatch: row.favoriteMatch, DistanceM: row.distanceM,
			Popularity: row.popularity, Affinity: row.affinity,
			ReviewAvg: row.reviewAvg, HasReviewSignal: row.hasReview,
		})
		byID[row.it.ID] = row
	}
	scored := experience.Rank(cands, w, hasPreferenceData)
	_ = byID
	return scored
}

func fetchSponsored(r *http.Request, db *database.DB, city, locality string) []experienceCatalogItem {
	rows, err := db.QueryxContext(r.Context(), `
		SELECT sp.entity_type, sp.entity_id, sp.business_id::text
		FROM sponsored_placements sp
		WHERE sp.is_active AND sp.approved_by IS NOT NULL
		  AND sp.starts_at <= now() AND sp.ends_at > now()
		ORDER BY sp.created_at DESC
		LIMIT 8
	`)
	if err != nil {
		return []experienceCatalogItem{}
	}
	defer rows.Close()
	type ref struct{ typ, id, biz string }
	refs := []ref{}
	for rows.Next() {
		var rf ref
		var biz sql.NullString
		if err := rows.Scan(&rf.typ, &rf.id, &biz); err == nil {
			if biz.Valid {
				rf.biz = biz.String
			}
			refs = append(refs, rf)
		}
	}
	items := []experienceCatalogItem{}
	for _, rf := range refs {
		if item, ok := resolveTrendItem(db, r, rf.typ, rf.id, city, locality); ok {
			item.Sponsored = true
			items = append(items, item)
		}
	}
	return items
}

func handleRecommendations(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request) {
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	locality := strings.TrimSpace(r.URL.Query().Get("locality"))
	if len(city) > 120 || len(locality) > 120 || (locality != "" && city == "") {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Check the city and locality filters.")
		return
	}
	limit := 10
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 50 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Limit must be between 1 and 50.")
			return
		}
		limit = n
	}
	var latPtr, lngPtr *float64
	if ls, lg := r.URL.Query().Get("lat"), r.URL.Query().Get("lng"); ls != "" || lg != "" {
		lat, err1 := strconv.ParseFloat(ls, 64)
		lng, err2 := strconv.ParseFloat(lg, 64)
		if err1 != nil || err2 != nil || lat < -90 || lat > 90 || lng < -180 || lng > 180 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid coordinates.")
			return
		}
		latPtr, lngPtr = &lat, &lng
	}
	userID := ""
	if authSvc != nil {
		if tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "); tok != "" {
			if claims, err := authSvc.ValidateAccessToken(r.Context(), tok); err == nil {
				userID = claims.Subject
			}
		}
	}
	weights, enabled := loadRecommendationWeights(r, db)
	var favorites []string
	hasPrefs := false
	if userID != "" {
		var optOut bool
		var favs []string
		err := db.QueryRowxContext(r.Context(), `
			SELECT favorite_categories, personalization_opt_out FROM customer_preferences WHERE user_id = $1
		`, userID).Scan(pq.Array(&favs), &optOut)
		if err == nil {
			favorites = favs
			hasPrefs = !optOut
		}
	}

	organic := []map[string]interface{}{}
	if enabled {
		rows := fetchRecoCandidates(r, db, userID, favorites, city, locality, latPtr, lngPtr, 50)
		scored := rankCandidates(rows, weights, hasPrefs)
		byID := map[string]recoCandidateRow{}
		for _, row := range rows {
			byID[row.it.ID] = row
		}
		for i, s := range scored {
			if i >= limit {
				break
			}
			row := byID[s.Candidate.ID]
			m := map[string]interface{}{
				"id": row.it.ID, "type": row.it.Type, "business_id": row.it.BusinessID,
				"business_name": row.it.BusinessName, "city": row.it.City,
				"category_name": row.it.CategoryName, "name": row.it.Name,
				"currency": row.it.Currency, "image_url": row.it.ImageURL,
				"score": s.Score, "sponsored": false,
			}
			organic = append(organic, m)
		}
	}

	sponsored := []map[string]interface{}{}
	for _, it := range fetchSponsored(r, db, city, locality) {
		sponsored = append(sponsored, map[string]interface{}{
			"id": it.ID, "type": it.Type, "business_id": it.BusinessID,
			"business_name": it.BusinessName, "city": it.City,
			"category_name": it.CategoryName, "name": it.Name,
			"price": it.Price, "price_max": it.PriceMax, "currency": it.Currency,
			"image_url": it.ImageURL, "published_at": it.PublishedAt,
			"sponsored": true,
		})
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"organic":   organic,
			"sponsored": sponsored,
		},
		"meta": map[string]string{"request_id": "experience-recommendations"},
	})
}

// ---------- Admin: recommendation settings ----------

func adminGetRecommendationSettings(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	var raw []byte
	var enabled bool
	err := db.QueryRowxContext(r.Context(), `SELECT weights, enabled FROM recommendation_settings WHERE singleton = true`).Scan(&raw, &enabled)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load recommendation settings.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{"weights": json.RawMessage(raw), "enabled": enabled},
		"meta": map[string]string{"request_id": "admin-recommendation-settings"},
	})
}

func adminPatchRecommendationSettings(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, actor string) {
	var in struct {
		Weights *experience.Weights `json:"weights"`
		Enabled *bool               `json:"enabled"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid settings payload.")
		return
	}
	if in.Weights != nil {
		for _, v := range []float64{in.Weights.Preference, in.Weights.Distance, in.Weights.Popularity, in.Weights.Affinity, in.Weights.Review} {
			if v < 0 || v > 100 {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Each weight must be between 0 and 100.")
				return
			}
		}
	}
	raw, _ := json.Marshal(in.Weights)
	var weightsArg interface{}
	if in.Weights != nil {
		weightsArg = string(raw)
	}
	var enabledArg interface{}
	if in.Enabled != nil {
		enabledArg = *in.Enabled
	}
	if _, err := db.ExecContext(r.Context(), `
		UPDATE recommendation_settings SET
			weights = COALESCE($1::jsonb, weights),
			enabled = COALESCE($2, enabled),
			updated_by = $3,
			updated_at = now()
		WHERE singleton = true
	`, weightsArg, enabledArg, actor); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save recommendation settings.")
		return
	}
	adminGetRecommendationSettings(nil, db, w, r, actor)
}

// ---------- Admin: sponsored placements (maker-checker) ----------

func adminListSponsored(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	rows, err := db.QueryxContext(r.Context(), `
		SELECT id::text, entity_type, entity_id, COALESCE(business_id::text,''), starts_at, ends_at, is_active,
		       created_by::text, COALESCE(approved_by::text,''), created_at
		FROM sponsored_placements ORDER BY created_at DESC LIMIT 100
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load sponsored placements.")
		return
	}
	defer rows.Close()
	items := []map[string]interface{}{}
	for rows.Next() {
		var id, typ, eid, biz string
		var starts, ends, created time.Time
		var active bool
		var createdBy, approvedBy string
		if err := rows.Scan(&id, &typ, &eid, &biz, &starts, &ends, &active, &createdBy, &approvedBy, &created); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read sponsored placements.")
			return
		}
		items = append(items, map[string]interface{}{
			"id": id, "entity_type": typ, "entity_id": eid, "business_id": nilIfEmpty(biz),
			"starts_at": starts.Format(time.RFC3339), "ends_at": ends.Format(time.RFC3339),
			"is_active": active, "created_by": createdBy, "approved_by": nilIfEmpty(approvedBy),
			"created_at": created.Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]interface{}{"request_id": "admin-sponsored-list", "count": len(items)},
	})
}

func adminCreateSponsored(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, actor string) {
	var in struct {
		EntityType string     `json:"entity_type"`
		EntityID   string     `json:"entity_id"`
		BusinessID *string    `json:"business_id"`
		StartsAt   time.Time  `json:"starts_at"`
		EndsAt     time.Time  `json:"ends_at"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid placement payload.")
		return
	}
	if in.EntityType != "business" && in.EntityType != "product" && in.EntityType != "service" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "entity_type must be business, product, or service.")
		return
	}
	if strings.TrimSpace(in.EntityID) == "" || len(in.EntityID) > 80 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "entity_id must be 1-80 characters.")
		return
	}
	if !in.EndsAt.After(in.StartsAt) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "ends_at must be after starts_at.")
		return
	}
	var bizArg interface{}
	if in.BusinessID != nil && *in.BusinessID != "" {
		if _, err := uuid.Parse(*in.BusinessID); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid business_id.")
			return
		}
		bizArg = *in.BusinessID
	}
	var id string
	err := db.QueryRowxContext(r.Context(), `
		INSERT INTO sponsored_placements (entity_type, entity_id, business_id, starts_at, ends_at, is_active, created_by)
		VALUES ($1,$2,$3,$4,$5,false,$6) RETURNING id::text
	`, in.EntityType, in.EntityID, bizArg, in.StartsAt, in.EndsAt, actor).Scan(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create placement.")
		return
	}
	writeJSON(w, http.StatusCreated, envelope{
		"data": map[string]interface{}{"id": id, "is_active": false, "status": "draft"},
		"meta": map[string]string{"request_id": "admin-create-sponsored"},
	})
}

func adminPatchSponsored(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, actor string) {
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid placement ID.")
		return
	}
	var in struct {
		Approve  *bool      `json:"approve"`
		IsActive *bool      `json:"is_active"`
		StartsAt *time.Time `json:"starts_at"`
		EndsAt   *time.Time `json:"ends_at"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid placement payload.")
		return
	}
	// Maker-checker: approver must differ from creator (DB CHECK enforces,
	// handler gives a clean error first).
	var creator string
	if err := db.QueryRowxContext(r.Context(), `SELECT created_by::text FROM sponsored_placements WHERE id=$1`, id).Scan(&creator); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Placement not found.")
		return
	}
	if in.Approve != nil && *in.Approve && creator == actor {
		writeError(w, http.StatusConflict, "MAKER_CHECKER", "The creator cannot approve their own placement. Another admin must approve it.")
		return
	}
	setParts := []string{"updated_at = now()"}
	args := []interface{}{}
	idx := 1
	add := func(expr string, v interface{}) {
		setParts = append(setParts, expr+" = $"+strconv.Itoa(idx))
		args = append(args, v)
		idx++
	}
	if in.Approve != nil && *in.Approve {
		add("approved_by", actor)
		add("approved_at", time.Now().UTC())
	}
	if in.IsActive != nil {
		add("is_active", *in.IsActive)
	}
	if in.StartsAt != nil {
		add("starts_at", *in.StartsAt)
	}
	if in.EndsAt != nil {
		add("ends_at", *in.EndsAt)
	}
	if len(setParts) == 1 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "No fields to update.")
		return
	}
	args = append(args, id)
	res, err := db.ExecContext(r.Context(), `UPDATE sponsored_placements SET `+strings.Join(setParts, ", ")+` WHERE id = $`+strconv.Itoa(idx), args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update placement.")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Placement not found.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{"status": "updated"},
		"meta": map[string]string{"request_id": "admin-update-sponsored"},
	})
}

