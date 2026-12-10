package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"github.com/lib/pq"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/pkg/database"
)

// Phase 8C.4 — personalized home experience feed.
//
// One optional-auth endpoint composing the personalized sections client
// rails render: recommended, trending, buy_again, book_again,
// recently_viewed. Anonymous callers get cold-start content (popular
// nearby businesses + aggregate trending); signed-in users get
// preference-aware ranking unless they opted out, in which case
// recommended/recently-viewed stay empty (buy/book-again remain — they
// are transaction-history utilities, not targeting).
//
// Every item is re-validated against current eligibility (approved,
// published/active, in stock for buy-again, coverage locality) — historical
// rows never leak stale/unavailable entities.

type experienceCatalogItem struct {
	ID           string   `json:"id"`
	Type         string   `json:"type"`
	BusinessID   string   `json:"business_id"`
	BusinessName string   `json:"business_name"`
	City         string   `json:"city"`
	Locality     string   `json:"business_locality,omitempty"`
	CategoryName string   `json:"category_name"`
	Name         string   `json:"name"`
	Description  string   `json:"description,omitempty"`
	Price        *float64 `json:"price,omitempty"`
	PriceMax     *float64 `json:"price_max,omitempty"`
	Currency     string   `json:"currency"`
	ImageURL     string   `json:"image_url,omitempty"`
	PublishedAt  string   `json:"published_at,omitempty"`
	Sponsored    bool     `json:"sponsored,omitempty"`
}

func experienceLocalityClause(prefix string, idx *int, args *[]interface{}, city, locality string) string {
	clauses := []string{}
	if city != "" {
		clauses = append(clauses, "lower("+prefix+"city) = lower($"+strconv.Itoa(*idx)+")")
		*args = append(*args, city)
		*idx++
	}
	if locality != "" {
		clauses = append(clauses, "lower(btrim("+prefix+"locality)) = lower($"+strconv.Itoa(*idx)+")")
		*args = append(*args, locality)
		*idx++
	}
	return strings.Join(clauses, " AND ")
}

func handleExperienceHome(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request) {
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	locality := strings.TrimSpace(r.URL.Query().Get("locality"))
	if len(city) > 120 || len(locality) > 120 || (locality != "" && city == "") {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Check the city and locality filters.")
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

	var favorites []string
	optedOut := false
	if userID != "" {
		var favs []string
		_ = db.QueryRowxContext(r.Context(), `
			SELECT favorite_categories, personalization_opt_out
			FROM customer_preferences WHERE user_id = $1
		`, userID).Scan(pq.Array(&favs), &optedOut)
		favorites = favs
	}

	out := map[string]interface{}{
		"recommended":     []experienceCatalogItem{},
		"trending":        []experienceCatalogItem{},
		"buy_again":       []experienceCatalogItem{},
		"book_again":      []experienceCatalogItem{},
		"recently_viewed": []experienceCatalogItem{},
	}

	// --- Recommended (8C.5 scorer: favorites/affinity/popularity/distance/review) ---
	if !optedOut {
		weights, enabled := loadRecommendationWeights(r, db)
		if enabled {
			rows := fetchRecoCandidates(r, db, userID, favorites, city, locality, nil, nil, 50)
			scored := rankCandidates(rows, weights, userID != "")
			byID := map[string]experienceCatalogItem{}
			for _, row := range rows {
				byID[row.it.ID] = row.it
			}
			items := []experienceCatalogItem{}
			for i, s := range scored {
				if i >= 8 {
					break
				}
				items = append(items, byID[s.Candidate.ID])
			}
			out["recommended"] = items
		}
	}

	// --- Sponsored (separate array; never blended into organic ranking) ---
	out["sponsored"] = fetchSponsored(r, db, city, locality)

	// --- Trending (aggregate engagement, last 7 days; works anonymous) ---
	{
		query := `
			SELECT entity_type, entity_id, count(*) FROM customer_engagement_events e
			WHERE e.event_type IN ('search_submitted','listing_viewed','product_viewed','service_viewed')
			  AND e.created_at >= now() - interval '7 days'
			GROUP BY entity_type, entity_id
			ORDER BY count(*) DESC
			LIMIT 8
		`
		rows, err := db.QueryxContext(r.Context(), query)
		if err == nil {
			defer rows.Close()
			type trendRef struct {
				entityType, entityID string
			}
			refs := []trendRef{}
			for rows.Next() {
				var ref trendRef
				var n int64
				if err := rows.Scan(&ref.entityType, &ref.entityID, &n); err == nil {
					refs = append(refs, ref)
				}
			}
			items := []experienceCatalogItem{}
			for _, ref := range refs {
				if item, ok := resolveTrendItem(db, r, ref.entityType, ref.entityID, city, locality); ok {
					items = append(items, item)
				}
			}
			out["trending"] = items
		}
	}

	if userID != "" {
		// --- Buy again: revalidated products from completed orders ---
		{
			query := `
				SELECT DISTINCT ON (p.id) p.id::text, p.name, p.price, p.currency,
				       COALESCE(p.image_url, b.cover_photo_url,''), b.id::text, COALESCE(b.name,''),
				       COALESCE(b.city,''), COALESCE(c.name, b.category_slug), COALESCE(b.locality,'')
				FROM customer_order_items i
				JOIN customer_orders o ON o.id = i.order_id
				JOIN products p ON p.id = i.product_id
				JOIN businesses b ON b.id = p.business_id
				LEFT JOIN categories c ON c.slug = b.category_slug
				WHERE o.customer_user_id = $1 AND o.status IN ('completed','delivered')
				  AND p.is_published AND p.stock_status <> 'out_of_stock'
				  AND (p.available_quantity IS NULL OR p.available_quantity > 0)
				  AND b.status = 'approved' AND b.is_synthetic = false
				ORDER BY p.id, o.created_at DESC
				LIMIT 8
			`
			rows, err := db.QueryxContext(r.Context(), query, userID)
			if err == nil {
				defer rows.Close()
				items := []experienceCatalogItem{}
				for rows.Next() {
					var it experienceCatalogItem
					var priceVal sql.NullFloat64
					var locality string
					if err := rows.Scan(&it.ID, &it.Name, &priceVal, &it.Currency, &it.ImageURL, &it.BusinessID, &it.BusinessName, &it.City, &it.CategoryName, &locality); err == nil {
						it.Type = "product"
						if priceVal.Valid {
							v := priceVal.Float64
							it.Price = &v
						}
						items = append(items, it)
					}
				}
				out["buy_again"] = items
			}
		}

		// --- Book again: distinct services from completed requests ---
		{
			query := `
				SELECT DISTINCT ON (s.id) s.id::text, s.name, s.indicative_price_min, s.indicative_price_max,
				       COALESCE(s.currency,'INR'), COALESCE(s.image_url, b.cover_photo_url,''),
				       b.id::text, COALESCE(b.name,''), COALESCE(b.city,''), COALESCE(b.locality,'')
				FROM service_requests sr
				JOIN services s ON s.id = sr.service_id
				JOIN businesses b ON b.id = s.business_id
				JOIN professional_profiles pp ON pp.business_id = b.id AND pp.accepts_requests = true
				WHERE sr.customer_user_id = $1 AND sr.status = 'completed'
				  AND s.is_active AND b.status = 'approved' AND b.is_synthetic = false
				ORDER BY s.id, sr.updated_at DESC
				LIMIT 8
			`
			rows, err := db.QueryxContext(r.Context(), query, userID)
			if err == nil {
				defer rows.Close()
				items := []experienceCatalogItem{}
				for rows.Next() {
					var it experienceCatalogItem
					var pmin, pmax *float64
					var locality string
					if err := rows.Scan(&it.ID, &it.Name, &pmin, &pmax, &it.Currency, &it.ImageURL, &it.BusinessID, &it.BusinessName, &it.City, &locality); err == nil {
						it.Type = "service"
						it.Price = pmin
						it.PriceMax = pmax
						items = append(items, it)
					}
				}
				out["book_again"] = items
			}
		}

		// --- Recently viewed (respects personalization opt-out) ---
		if !optedOut {
			query := `
				SELECT DISTINCT ON (entity_type, entity_id) entity_type, entity_id
				FROM customer_engagement_events
				WHERE user_id = $1 AND event_type IN ('listing_viewed','product_viewed','service_viewed')
				ORDER BY entity_type, entity_id, created_at DESC
				LIMIT 10
			`
			rows, err := db.QueryxContext(r.Context(), query, userID)
			if err == nil {
				defer rows.Close()
				type ref struct{ entityType, entityID string }
				refs := []ref{}
				for rows.Next() {
					var rf ref
					if err := rows.Scan(&rf.entityType, &rf.entityID); err == nil {
						refs = append(refs, rf)
					}
				}
				items := []experienceCatalogItem{}
				for _, rf := range refs {
					if item, ok := resolveTrendItem(db, r, rf.entityType, rf.entityID, "", ""); ok {
						items = append(items, item)
					}
				}
				out["recently_viewed"] = items
			}
		}
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": out,
		"meta": map[string]string{"request_id": "experience-home"},
	})
}

// resolveTrendItem maps an engagement (entity_type, entity_id) to a current,
// eligible catalog item. Returns false when the entity is gone/ineligible.
func resolveTrendItem(db *database.DB, r *http.Request, entityType, entityID, city, locality string) (experienceCatalogItem, bool) {
	ctx := r.Context()
	cityClause := ""
	if city != "" {
		cityClause = " AND lower(b.city) = lower('" + strings.ReplaceAll(city, "'", "''") + "')"
	}
	switch entityType {
	case "business":
		var it experienceCatalogItem
		err := db.QueryRowxContext(ctx, `
			SELECT b.id::text, b.name, COALESCE(b.category_slug,''), COALESCE(c.name, b.category_slug),
			       COALESCE(b.city,''), COALESCE(b.cover_photo_url,'')
			FROM businesses b LEFT JOIN categories c ON c.slug=b.category_slug
			WHERE b.id=$1 AND b.status='approved' AND b.is_synthetic=false`+cityClause, entityID).
			Scan(&it.ID, &it.Name, &it.Type, &it.CategoryName, &it.City, &it.ImageURL)
		if err != nil {
			return it, false
		}
		it.Type = "business"
		it.BusinessID = it.ID
		it.BusinessName = it.Name
		it.Currency = "INR"
		return it, true
	case "product":
		var it experienceCatalogItem
		var price float64
		err := db.QueryRowxContext(ctx, `
			SELECT p.id::text, p.name, p.price, p.currency, COALESCE(p.image_url, b.cover_photo_url,''),
			       b.id::text, COALESCE(b.name,''), COALESCE(b.city,''), COALESCE(c.name,b.category_slug)
			FROM products p JOIN businesses b ON b.id=p.business_id
			LEFT JOIN categories c ON c.slug=b.category_slug
			WHERE p.id=$1 AND p.is_published AND p.pack_parent_id IS NULL AND b.status='approved' AND b.is_synthetic=false`+cityClause, entityID).
			Scan(&it.ID, &it.Name, &price, &it.Currency, &it.ImageURL, &it.BusinessID, &it.BusinessName, &it.City, &it.CategoryName)
		if err != nil {
			return it, false
		}
		it.Type = "product"
		it.Price = &price
		return it, true
	case "service":
		var it experienceCatalogItem
		var pmin, pmax *float64
		err := db.QueryRowxContext(ctx, `
			SELECT s.id::text, s.name, s.indicative_price_min, s.indicative_price_max, COALESCE(s.currency,'INR'),
			       COALESCE(s.image_url, b.cover_photo_url,''), b.id::text, COALESCE(b.name,''),
			       COALESCE(b.city,''), COALESCE(s.service_category_slug,'')
			FROM services s JOIN businesses b ON b.id=s.business_id
			WHERE s.id=$1 AND s.is_active AND b.status='approved' AND b.is_synthetic=false`+cityClause, entityID).
			Scan(&it.ID, &it.Name, &pmin, &pmax, &it.Currency, &it.ImageURL, &it.BusinessID, &it.BusinessName, &it.City, &it.CategoryName)
		if err != nil {
			return it, false
		}
		it.Type = "service"
		it.Price = pmin
		it.PriceMax = pmax
		return it, true
	case "doctor":
		var it experienceCatalogItem
		err := db.QueryRowxContext(ctx, `
			SELECT dp.id::text, dp.full_name, COALESCE(dp.profile_photo_url,''), COALESCE(sp.name_en,'')
			FROM doctor_profiles dp
			JOIN specializations sp ON sp.id = dp.primary_specialization_id
			WHERE dp.id=$1 AND dp.is_public_approved=true AND dp.verification_status='verified' AND dp.operational_status != 'suspended'`, entityID).
			Scan(&it.ID, &it.Name, &it.ImageURL, &it.CategoryName)
		if err != nil {
			return it, false
		}
		it.Type = "doctor"
		it.Currency = "INR"
		return it, true
	case "category":
		// A searched category resolves to its top eligible business.
		var it experienceCatalogItem
		err := db.QueryRowxContext(ctx, `
			SELECT b.id::text, b.name, COALESCE(b.category_slug,''), COALESCE(b.city,''), COALESCE(b.cover_photo_url,'')
			FROM businesses b
			WHERE b.status='approved' AND b.is_synthetic=false AND b.category_slug=$1`+cityClause+`
			ORDER BY b.name ASC LIMIT 1`, entityID).
			Scan(&it.ID, &it.Name, &it.CategoryName, &it.City, &it.ImageURL)
		if err != nil {
			return it, false
		}
		it.Type = "business"
		it.BusinessID = it.ID
		it.BusinessName = it.Name
		it.Currency = "INR"
		return it, true
	}
	return experienceCatalogItem{}, false
}
