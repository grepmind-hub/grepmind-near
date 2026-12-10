package main

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"grepmind-near/backend/pkg/database"
)

// Phase 8C.6 — Explore discovery feed.
//
// Explore differentiates from Home (personalized marketplace): it answers
// "what is new/trending here" with aggregate (non-personalized) sections —
// trending engagement, recently added businesses, live city offers, and
// admin-curated collections. Every item is re-validated against current
// eligibility (approved, non-synthetic, inside its published offer window,
// collection items resolvable right now), so nothing stale or unavailable
// can surface. Collections with zero eligible items are omitted rather
// than shown empty.

type exploreOffer struct {
	ID               string `json:"id"`
	BusinessID       string `json:"business_id"`
	Title            string `json:"title"`
	Description      string `json:"description,omitempty"`
	BusinessName     string `json:"business_name"`
	BusinessCity     string `json:"business_city"`
	BusinessLocality string `json:"business_locality,omitempty"`
	ImageURL         string `json:"image_url,omitempty"`
	BusinessPhotoURL string `json:"business_photo_url,omitempty"`
	DiscountPercent  *int   `json:"discount_percent,omitempty"`
	EndsAt           string `json:"ends_at"`
}

type exploreCollection struct {
	ID           string                  `json:"id"`
	Title        string                  `json:"title"`
	Subtitle     string                  `json:"subtitle"`
	CategorySlug string                  `json:"category_slug"`
	ImageURL     string                  `json:"image_url,omitempty"`
	ItemCount    int                     `json:"item_count"`
	Items        []experienceCatalogItem `json:"items"`
}

// exploreCategorySlugs mirrors the discovery top-level filter expansion
// (backend/internal/discovery/category_filter.go) for the slug families
// collections use. Kept local because the discovery helper is unexported;
// both must be updated together when the taxonomy changes.
func exploreCategorySlugs(slug string) []string {
	switch slug {
	case "food", "restaurant":
		return []string{"food", "restaurant", "cafe", "bakery"}
	case "grocery":
		return []string{"grocery", "kirana", "supermarket"}
	case "medicines", "medical":
		return []string{"medicines", "medical", "pharmacy"}
	case "doctors":
		return []string{"doctors", "doctor", "clinic", "hospital"}
	case "cab_auto", "transport":
		return []string{"cab_auto", "cab", "auto", "transport", "passenger_transport"}
	case "services", "service":
		return []string{"services", "service", "electrician", "plumber", "carpenter", "home_painting_decor", "painting", "ac_mechanic", "ac_repair", "refrigerator_repair", "washing_machine_repair", "tv_electronics_repair", "ro_water_purifier", "computer_laptop_repair", "mobile_repair", "cleaning", "home_cleaning", "pest_control", "mason_construction", "welder_fabrication", "tailoring", "laundry", "cctv_installation", "inverter_battery", "solar_installation", "vehicle_repair", "gardening", "packers_movers", "grocery", "shops"}
	case "shops", "retail":
		return []string{"shops", "retail", "general", "tailor", "tailoring", "stationery", "gifting"}
	case "hotels_stays", "hotel":
		return []string{"hotels_stays", "hotel", "stays"}
	case "fitness_wellness":
		return []string{"fitness_wellness", "fitness", "sports_fitness"}
	case "beauty_salon":
		return []string{"beauty_salon", "salon", "beauty"}
	case "automobile":
		return []string{"automobile", "automotive", "auto_repair"}
	case "construction":
		return []string{"construction", "hardware"}
	default:
		return []string{slug}
	}
}

func handleExperienceExplore(db *database.DB, w http.ResponseWriter, r *http.Request) {
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	locality := strings.TrimSpace(r.URL.Query().Get("locality"))
	if len(city) > 120 || len(locality) > 120 || (locality != "" && city == "") {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Check the city and locality filters.")
		return
	}

	out := map[string]interface{}{
		"trending":       []experienceCatalogItem{},
		"new_businesses": []experienceCatalogItem{},
		"offers":         []exploreOffer{},
		"collections":    []exploreCollection{},
	}

	// --- Trending (aggregate engagement, last 7 days; same source as Home) ---
	{
		rows, err := db.QueryxContext(r.Context(), `
			SELECT entity_type, entity_id, count(*) FROM customer_engagement_events e
			WHERE e.event_type IN ('search_submitted','listing_viewed','product_viewed','service_viewed')
			  AND e.created_at >= now() - interval '7 days'
			GROUP BY entity_type, entity_id
			ORDER BY count(*) DESC
			LIMIT 8
		`)
		if err == nil {
			defer rows.Close()
			type trendRef struct{ entityType, entityID string }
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

	// --- New businesses (approved within the last 60 days) ---
	{
		args := []interface{}{}
		idx := 1
		clause := experienceLocalityClause("b.", &idx, &args, city, locality)
		where := "b.status = 'approved' AND b.is_synthetic = false AND b.created_at >= now() - interval '60 days'"
		if clause != "" {
			where += " AND " + clause
		}
		query := `
			SELECT b.id::text, b.name, COALESCE(c.name, b.category_slug), COALESCE(b.city,''),
			       COALESCE(b.locality,''), COALESCE(b.cover_photo_url,''), b.created_at
			FROM businesses b
			LEFT JOIN categories c ON c.slug = b.category_slug
			WHERE ` + where + `
			ORDER BY b.created_at DESC, b.name ASC
			LIMIT 8
		`
		rows, err := db.QueryxContext(r.Context(), query, args...)
		if err == nil {
			defer rows.Close()
			items := []experienceCatalogItem{}
			for rows.Next() {
				var it experienceCatalogItem
				var created time.Time
				if err := rows.Scan(&it.ID, &it.Name, &it.CategoryName, &it.City, &it.Locality, &it.ImageURL, &created); err == nil {
					it.Type = "business"
					it.BusinessID = it.ID
					it.BusinessName = it.Name
					it.Currency = "INR"
					it.PublishedAt = created.UTC().Format(time.RFC3339)
					items = append(items, it)
				}
			}
			out["new_businesses"] = items
		}
	}

	// --- Live offers (published, inside window, approved businesses) ---
	{
		args := []interface{}{time.Now().UTC()}
		idx := 2
		clause := experienceLocalityClause("b.", &idx, &args, city, locality)
		where := "b.status = 'approved' AND b.is_synthetic = false AND o.status = 'published' AND o.starts_at <= $1 AND o.ends_at >= $1"
		if clause != "" {
			where += " AND " + clause
		}
		query := `
			SELECT o.id::text, o.business_id::text, o.title, COALESCE(o.description,''), o.ends_at,
			       COALESCE(o.image_url,''), o.discount_percent,
			       b.name, COALESCE(b.city,''), COALESCE(b.locality,''), COALESCE(b.cover_photo_url,'')
			FROM offers o
			JOIN businesses b ON b.id = o.business_id
			WHERE ` + where + `
			ORDER BY o.starts_at DESC, o.created_at DESC
			LIMIT 8
		`
		rows, err := db.QueryxContext(r.Context(), query, args...)
		if err == nil {
			defer rows.Close()
			items := []exploreOffer{}
			for rows.Next() {
				var it exploreOffer
				var disc sql.NullInt64
				var ends time.Time
				if err := rows.Scan(&it.ID, &it.BusinessID, &it.Title, &it.Description, &ends,
					&it.ImageURL, &disc, &it.BusinessName, &it.BusinessCity, &it.BusinessLocality, &it.BusinessPhotoURL); err == nil {
					it.EndsAt = ends.UTC().Format(time.RFC3339)
					if disc.Valid {
						v := int(disc.Int64)
						it.DiscountPercent = &v
					}
					items = append(items, it)
				}
			}
			out["offers"] = items
		}
	}

	// --- Collections (curated rows; items resolved against current eligibility) ---
	{
		rows, err := db.QueryxContext(r.Context(), `
			SELECT id::text, title, subtitle, category_slug, COALESCE(image_url,'')
			FROM experience_collections
			WHERE is_active = true AND (city IS NULL OR ($1 <> '' AND lower(city) = lower($1)))
			ORDER BY sort_order ASC, title ASC
		`, city)
		if err == nil {
			defer rows.Close()
			type colRow struct {
				id, title, subtitle, slug, image string
			}
			cols := []colRow{}
			for rows.Next() {
				var c colRow
				if err := rows.Scan(&c.id, &c.title, &c.subtitle, &c.slug, &c.image); err == nil {
					cols = append(cols, c)
				}
			}
			collections := []exploreCollection{}
			for _, c := range cols {
				slugs := exploreCategorySlugs(c.slug)
				args := []interface{}{slugs}
				idx := 2
				clause := experienceLocalityClause("b.", &idx, &args, city, locality)
				where := "b.status = 'approved' AND b.is_synthetic = false AND b.category_slug = ANY($1::text[])"
				if clause != "" {
					where += " AND " + clause
				}
				var count int
				if err := db.QueryRowxContext(r.Context(),
					`SELECT count(*) FROM businesses b WHERE `+where, args...).Scan(&count); err != nil || count == 0 {
					continue
				}
				itemRows, err := db.QueryxContext(r.Context(), `
					SELECT b.id::text, b.name, COALESCE(c.name, b.category_slug), COALESCE(b.city,''),
					       COALESCE(b.locality,''), COALESCE(b.cover_photo_url,'')
					FROM businesses b
					LEFT JOIN categories c ON c.slug = b.category_slug
					WHERE `+where+`
					ORDER BY b.name ASC
					LIMIT 6
				`, args...)
				items := []experienceCatalogItem{}
				if err == nil {
					for itemRows.Next() {
						var it experienceCatalogItem
						if err := itemRows.Scan(&it.ID, &it.Name, &it.CategoryName, &it.City, &it.Locality, &it.ImageURL); err == nil {
							it.Type = "business"
							it.BusinessID = it.ID
							it.BusinessName = it.Name
							it.Currency = "INR"
							items = append(items, it)
						}
					}
					itemRows.Close()
				}
				collections = append(collections, exploreCollection{
					ID: c.id, Title: c.title, Subtitle: c.subtitle,
					CategorySlug: c.slug, ImageURL: c.image,
					ItemCount: count, Items: items,
				})
			}
			out["collections"] = collections
		}
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": out,
		"meta": map[string]string{"request_id": "experience-explore"},
	})
}
