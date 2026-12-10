package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/pkg/database"
)

// Phase 8C.9 — Admin Customer Experience Management (backend gaps).
//
// Existing admin surfaces already cover Home Feed/Banner management
// (app-ui-control), Offers & Promotions, Reports & Disputes (feedback /
// moderation), and the Audit Trail. This file adds the missing CX-specific
// pieces: an aggregate Experience Overview, aggregate Engagement Analytics
// (never per-customer browsing rows), and Featured Collections CRUD over
// the 8C.6 experience_collections table. Recommendation settings,
// sponsored placements, and search aliases already have admin endpoints
// (8C.3/8C.5) and gain UI in the admin web portal.

func adminExperienceCount(db *database.DB, r *http.Request, query string, args ...interface{}) int64 {
	var n int64
	_ = db.QueryRowxContext(r.Context(), query, args...).Scan(&n)
	return n
}

func adminExperienceOverview(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	eventsByType := map[string]int64{}
	rows, err := db.QueryxContext(r.Context(), `
		SELECT event_type, count(*) FROM customer_engagement_events
		WHERE created_at >= now() - interval '7 days'
		GROUP BY event_type
	`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var eventType string
			var n int64
			if err := rows.Scan(&eventType, &n); err == nil {
				eventsByType[eventType] = n
			}
		}
	}
	var recoEnabled bool
	_ = db.QueryRowxContext(r.Context(), `SELECT enabled FROM recommendation_settings WHERE singleton = true`).Scan(&recoEnabled)

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"saved_items_total":       adminExperienceCount(db, r, `SELECT count(*) FROM customer_saved_items`),
			"follows_total":           adminExperienceCount(db, r, `SELECT count(*) FROM customer_follows`),
			"collections_active":      adminExperienceCount(db, r, `SELECT count(*) FROM experience_collections WHERE is_active = true`),
			"collections_total":       adminExperienceCount(db, r, `SELECT count(*) FROM experience_collections`),
			"sponsored_active":        adminExperienceCount(db, r, `SELECT count(*) FROM sponsored_placements WHERE is_active = true AND approved_by IS NOT NULL AND starts_at <= now() AND ends_at >= now()`),
			"aliases_active":          adminExperienceCount(db, r, `SELECT count(*) FROM search_aliases WHERE is_active = true`),
			"recommendations_enabled": recoEnabled,
			"preferences_total":       adminExperienceCount(db, r, `SELECT count(*) FROM customer_preferences`),
			"opted_out_users":         adminExperienceCount(db, r, `SELECT count(*) FROM customer_preferences WHERE personalization_opt_out = true`),
			"events_7d_total":         adminExperienceCount(db, r, `SELECT count(*) FROM customer_engagement_events WHERE created_at >= now() - interval '7 days'`),
			"events_by_type_7d":       eventsByType,
		},
		"meta": map[string]string{"request_id": "admin-experience-overview"},
	})
}

func adminExperienceAnalytics(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	days := 7
	if v := strings.TrimSpace(r.URL.Query().Get("days")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 30 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "days must be between 1 and 30.")
			return
		}
		days = n
	}

	type dayPoint struct {
		Date   string           `json:"date"`
		Counts map[string]int64 `json:"counts"`
		Total  int64            `json:"total"`
	}
	series := []dayPoint{}
	byDate := map[string]*dayPoint{}
	rows, err := db.QueryxContext(r.Context(), `
		SELECT to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD') AS day, event_type, count(*)
		FROM customer_engagement_events
		WHERE created_at >= now() - make_interval(days => $1)
		GROUP BY day, event_type
		ORDER BY day ASC, event_type ASC
	`, days)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var day, eventType string
			var n int64
			if err := rows.Scan(&day, &eventType, &n); err != nil {
				continue
			}
			point, ok := byDate[day]
			if !ok {
				point = &dayPoint{Date: day, Counts: map[string]int64{}}
				byDate[day] = point
			}
			point.Counts[eventType] = n
			point.Total += n
		}
	}
	dates := make([]string, 0, len(byDate))
	for day := range byDate {
		dates = append(dates, day)
	}
	sort.Strings(dates)
	for _, day := range dates {
		series = append(series, *byDate[day])
	}

	type namedCount struct {
		Term  string `json:"term"`
		Count int64  `json:"count"`
	}
	topTerms := []namedCount{}
	trow, err := db.QueryxContext(r.Context(), `
		SELECT entity_id, count(*) FROM customer_engagement_events
		WHERE event_type = 'search_submitted' AND entity_id <> ''
		  AND created_at >= now() - make_interval(days => $1)
		GROUP BY entity_id ORDER BY count(*) DESC, entity_id ASC LIMIT 10
	`, days)
	if err == nil {
		defer trow.Close()
		for trow.Next() {
			var nc namedCount
			if err := trow.Scan(&nc.Term, &nc.Count); err == nil {
				topTerms = append(topTerms, nc)
			}
		}
	}

	totalsByType := map[string]int64{}
	vrow, err := db.QueryxContext(r.Context(), `
		SELECT event_type, count(*) FROM customer_engagement_events
		WHERE created_at >= now() - make_interval(days => $1)
		GROUP BY event_type
	`, days)
	if err == nil {
		defer vrow.Close()
		for vrow.Next() {
			var eventType string
			var n int64
			if err := vrow.Scan(&eventType, &n); err == nil {
				totalsByType[eventType] = n
			}
		}
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"days":             days,
			"series":           series,
			"totals_by_type":   totalsByType,
			"top_search_terms": topTerms,
		},
		"meta": map[string]string{"request_id": "admin-experience-analytics"},
	})
}

// --- Featured Collections admin CRUD ---

type adminCollection struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Subtitle     string  `json:"subtitle"`
	CategorySlug string  `json:"category_slug"`
	City         *string `json:"city"`
	SortOrder    int     `json:"sort_order"`
	ImageURL     string  `json:"image_url"`
	IsActive     bool    `json:"is_active"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

func scanAdminCollection(s interface {
	Scan(dest ...interface{}) error
}) (adminCollection, error) {
	var c adminCollection
	var city sql.NullString
	var created, updated string
	err := s.Scan(&c.ID, &c.Title, &c.Subtitle, &c.CategorySlug, &city, &c.SortOrder, &c.ImageURL, &c.IsActive, &created, &updated)
	if err == nil {
		if city.Valid {
			v := city.String
			c.City = &v
		}
		c.CreatedAt = created
		c.UpdatedAt = updated
	}
	return c, err
}

const adminCollectionColumns = `id::text, title, subtitle, category_slug, city, sort_order, image_url, is_active, created_at::text, updated_at::text`

func adminListCollections(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	rows, err := db.QueryxContext(r.Context(), `
		SELECT `+adminCollectionColumns+` FROM experience_collections
		ORDER BY sort_order ASC, title ASC
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load collections.")
		return
	}
	defer rows.Close()
	items := []adminCollection{}
	for rows.Next() {
		if c, err := scanAdminCollection(rows); err == nil {
			items = append(items, c)
		}
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]string{"request_id": "admin-collections"},
	})
}

type collectionInput struct {
	Title        string  `json:"title"`
	Subtitle     string  `json:"subtitle"`
	CategorySlug string  `json:"category_slug"`
	City         *string `json:"city"`
	SortOrder    *int    `json:"sort_order"`
	ImageURL     *string `json:"image_url"`
	IsActive     *bool   `json:"is_active"`
}

func validateCollectionInput(in collectionInput, requireAll bool) string {
	if requireAll || in.Title != "" {
		if strings.TrimSpace(in.Title) == "" || len([]rune(in.Title)) > 80 {
			return "Title must be 1-80 characters."
		}
	}
	if len([]rune(in.Subtitle)) > 160 {
		return "Subtitle must be at most 160 characters."
	}
	if requireAll || in.CategorySlug != "" {
		if strings.TrimSpace(in.CategorySlug) == "" || len([]rune(in.CategorySlug)) > 60 {
			return "Category slug must be 1-60 characters."
		}
	}
	if in.City != nil && len([]rune(*in.City)) > 120 {
		return "City must be at most 120 characters."
	}
	if in.ImageURL != nil && len([]rune(*in.ImageURL)) > 500 {
		return "Image URL must be at most 500 characters."
	}
	return ""
}

func auditExperienceAction(db *database.DB, r *http.Request, actor, action, targetID string) {
	_, _ = db.ExecContext(r.Context(), `
		INSERT INTO audit_logs (actor_user_id, action, target_type, target_id)
		VALUES ($1, $2, 'experience_collection', $3)
	`, actor, action, targetID)
}

func adminCreateCollection(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, actor string) {
	var in collectionInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid collection payload.")
		return
	}
	if msg := validateCollectionInput(in, true); msg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
		return
	}
	sortOrder := 0
	if in.SortOrder != nil {
		sortOrder = *in.SortOrder
	}
	imageURL := ""
	if in.ImageURL != nil {
		imageURL = *in.ImageURL
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	var cityArg interface{}
	if in.City != nil && strings.TrimSpace(*in.City) != "" {
		cityArg = strings.TrimSpace(*in.City)
	}
	id := uuid.NewString()
	if _, err := db.ExecContext(r.Context(), `
		INSERT INTO experience_collections (id, title, subtitle, category_slug, city, sort_order, image_url, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, id, strings.TrimSpace(in.Title), strings.TrimSpace(in.Subtitle), strings.TrimSpace(in.CategorySlug), cityArg, sortOrder, strings.TrimSpace(imageURL), active); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create collection.")
		return
	}
	auditExperienceAction(db, r, actor, "experience.collection.create", id)
	var created adminCollection
	row := db.QueryRowxContext(r.Context(), `SELECT `+adminCollectionColumns+` FROM experience_collections WHERE id = $1`, id)
	created, _ = scanAdminCollection(row)
	writeJSON(w, http.StatusCreated, envelope{
		"data": created,
		"meta": map[string]string{"request_id": "admin-collection-create"},
	})
}

func adminPatchCollection(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, actor string) {
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid collection ID.")
		return
	}
	var raw map[string]json.RawMessage
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	if err := dec.Decode(&raw); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid collection payload.")
		return
	}
	var in collectionInput
	// Re-decode into the typed struct for validation of known fields.
	adminPatchCollectionDecode(raw, &in)
	if msg := validateCollectionInput(in, false); msg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
		return
	}
	sets := []string{}
	args := []interface{}{}
	add := func(field string, present bool, value interface{}) {
		if !present {
			return
		}
		args = append(args, value)
		sets = append(sets, field+" = $"+strconv.Itoa(len(args)))
	}
	var title, subtitle, slug string
	if v, ok := raw["title"]; ok {
		_ = json.Unmarshal(v, &title)
		add("title", true, strings.TrimSpace(title))
	}
	if v, ok := raw["subtitle"]; ok {
		_ = json.Unmarshal(v, &subtitle)
		add("subtitle", true, strings.TrimSpace(subtitle))
	}
	if v, ok := raw["category_slug"]; ok {
		_ = json.Unmarshal(v, &slug)
		add("category_slug", true, strings.TrimSpace(slug))
	}
	if v, ok := raw["city"]; ok {
		var cityPtr *string
		_ = json.Unmarshal(v, &cityPtr)
		if cityPtr == nil || strings.TrimSpace(*cityPtr) == "" {
			add("city", true, nil)
		} else {
			add("city", true, strings.TrimSpace(*cityPtr))
		}
	}
	if v, ok := raw["sort_order"]; ok {
		var n int
		_ = json.Unmarshal(v, &n)
		add("sort_order", true, n)
	}
	if v, ok := raw["image_url"]; ok {
		var s string
		_ = json.Unmarshal(v, &s)
		add("image_url", true, strings.TrimSpace(s))
	}
	if v, ok := raw["is_active"]; ok {
		var b bool
		_ = json.Unmarshal(v, &b)
		add("is_active", true, b)
	}
	if len(sets) == 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "No updatable fields provided.")
		return
	}
	args = append(args, id)
	res, err := db.ExecContext(r.Context(), `
		UPDATE experience_collections SET `+strings.Join(sets, ", ")+`, updated_at = now()
		WHERE id = $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update collection.")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Collection not found.")
		return
	}
	auditExperienceAction(db, r, actor, "experience.collection.update", id)
	var updated adminCollection
	row := db.QueryRowxContext(r.Context(), `SELECT `+adminCollectionColumns+` FROM experience_collections WHERE id = $1`, id)
	updated, _ = scanAdminCollection(row)
	writeJSON(w, http.StatusOK, envelope{
		"data": updated,
		"meta": map[string]string{"request_id": "admin-collection-update"},
	})
}

func adminPatchCollectionDecode(raw map[string]json.RawMessage, in *collectionInput) {
	if v, ok := raw["title"]; ok {
		_ = json.Unmarshal(v, &in.Title)
	}
	if v, ok := raw["subtitle"]; ok {
		_ = json.Unmarshal(v, &in.Subtitle)
	}
	if v, ok := raw["category_slug"]; ok {
		_ = json.Unmarshal(v, &in.CategorySlug)
	}
	if v, ok := raw["city"]; ok {
		var p *string
		_ = json.Unmarshal(v, &p)
		in.City = p
	}
	if v, ok := raw["image_url"]; ok {
		var s string
		_ = json.Unmarshal(v, &s)
		in.ImageURL = &s
	}
}

func adminDeleteCollection(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, actor string) {
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid collection ID.")
		return
	}
	res, err := db.ExecContext(r.Context(), `DELETE FROM experience_collections WHERE id = $1`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to delete collection.")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Collection not found.")
		return
	}
	auditExperienceAction(db, r, actor, "experience.collection.delete", id)
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]bool{"deleted": true},
		"meta": map[string]string{"request_id": "admin-collection-delete"},
	})
}
