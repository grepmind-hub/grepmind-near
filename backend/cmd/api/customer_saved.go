package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/pkg/database"
)

// Phase 8C.7 — typed saved items, follows, and recently-viewed management.
//
// Identity comes only from the bearer token (requireAuth). Every entity is
// validated against CURRENT eligibility (resolveTrendItem) before saving —
// gone/ineligible entities return 404 instead of persisting dead saves.
// Business saves dual-write the legacy favorites table so existing clients
// (legacy toggle/list) stay consistent. Recently-viewed reads respect the
// personalization opt-out exactly like the Home feed; clearing is always
// allowed. Saved-state changes emit favorite_added/favorite_removed
// engagement events server-side (best-effort).

var savedEntityTypes = map[string]bool{
	"business": true, "product": true, "service": true, "doctor": true,
}

func emitSavedEvent(db *database.DB, r *http.Request, userID, entityType, entityID string, added bool) {
	eventType := "favorite_removed"
	if added {
		eventType = "favorite_added"
	}
	_, _ = db.ExecContext(r.Context(), `
		INSERT INTO customer_engagement_events (user_id, event_type, entity_type, entity_id)
		VALUES ($1, $2, $3, $4)
	`, userID, eventType, entityType, entityID)
}

// savedBusinessID resolves the owning business for denormalized storage.
func savedBusinessID(db *database.DB, r *http.Request, entityType, entityID string) interface{} {
	var businessID interface{}
	if entityType == "business" {
		return entityID
	}
	var target *string
	switch entityType {
	case "product":
		var v string
		if err := db.QueryRowxContext(r.Context(), `SELECT business_id::text FROM products WHERE id = $1`, entityID).Scan(&v); err == nil {
			target = &v
		}
	case "service":
		var v string
		if err := db.QueryRowxContext(r.Context(), `SELECT business_id::text FROM services WHERE id = $1`, entityID).Scan(&v); err == nil {
			target = &v
		}
	}
	if target != nil {
		businessID = *target
	}
	return businessID
}

func handleListSavedItems(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	out := map[string]interface{}{
		"businesses": []experienceCatalogItem{},
		"products":   []experienceCatalogItem{},
		"services":   []experienceCatalogItem{},
		"doctors":    []experienceCatalogItem{},
	}
	rows, err := db.QueryxContext(r.Context(), `
		SELECT entity_type, entity_id FROM customer_saved_items
		WHERE user_id = $1 ORDER BY created_at DESC LIMIT 200
	`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load saved items.")
		return
	}
	defer rows.Close()
	type ref struct{ entityType, entityID string }
	refs := []ref{}
	for rows.Next() {
		var rf ref
		if err := rows.Scan(&rf.entityType, &rf.entityID); err == nil {
			refs = append(refs, rf)
		}
	}
	groups := map[string][]experienceCatalogItem{
		"business": {}, "product": {}, "service": {}, "doctor": {},
	}
	counts := map[string]int{}
	for _, rf := range refs {
		if counts[rf.entityType] >= 50 {
			continue
		}
		if item, ok := resolveTrendItem(db, r, rf.entityType, rf.entityID, "", ""); ok {
			groups[rf.entityType] = append(groups[rf.entityType], item)
			counts[rf.entityType]++
		}
	}
	out["businesses"] = groups["business"]
	out["products"] = groups["product"]
	out["services"] = groups["service"]
	out["doctors"] = groups["doctor"]
	writeJSON(w, http.StatusOK, envelope{
		"data": out,
		"meta": map[string]string{"request_id": "customer-saved"},
	})
}

type saveItemRequest struct {
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
}

func handleSaveItem(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	var req saveItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid saved-item payload.")
		return
	}
	req.EntityType = strings.TrimSpace(req.EntityType)
	req.EntityID = strings.TrimSpace(req.EntityID)
	if !savedEntityTypes[req.EntityType] || req.EntityID == "" || len(req.EntityID) > 80 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid entity_type or entity_id.")
		return
	}
	if _, ok := resolveTrendItem(db, r, req.EntityType, req.EntityID, "", ""); !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "This item is unavailable.")
		return
	}
	businessID := savedBusinessID(db, r, req.EntityType, req.EntityID)
	if _, err := db.ExecContext(r.Context(), `
		INSERT INTO customer_saved_items (user_id, entity_type, entity_id, business_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, entity_type, entity_id) DO NOTHING
	`, userID, req.EntityType, req.EntityID, businessID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save this item.")
		return
	}
	if req.EntityType == "business" {
		_, _ = db.ExecContext(r.Context(), `
			INSERT INTO favorites (user_id, business_id) VALUES ($1, $2)
			ON CONFLICT (user_id, business_id) DO NOTHING
		`, userID, req.EntityID)
	}
	emitSavedEvent(db, r, userID, req.EntityType, req.EntityID, true)
	writeJSON(w, http.StatusCreated, envelope{
		"data": map[string]bool{"saved": true},
		"meta": map[string]string{"request_id": "customer-saved-create"},
	})
}

func handleDeleteSavedItem(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	entityType := strings.TrimSpace(r.PathValue("entityType"))
	entityID := strings.TrimSpace(r.PathValue("entityId"))
	if !savedEntityTypes[entityType] || entityID == "" || len(entityID) > 80 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid entity_type or entity_id.")
		return
	}
	if _, err := db.ExecContext(r.Context(), `
		DELETE FROM customer_saved_items WHERE user_id = $1 AND entity_type = $2 AND entity_id = $3
	`, userID, entityType, entityID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to remove this item.")
		return
	}
	if entityType == "business" {
		_, _ = db.ExecContext(r.Context(), `
			DELETE FROM favorites WHERE user_id = $1 AND business_id = $2
		`, userID, entityID)
	}
	emitSavedEvent(db, r, userID, entityType, entityID, false)
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]bool{"saved": false},
		"meta": map[string]string{"request_id": "customer-saved-delete"},
	})
}

func handleToggleFollow(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	businessID := strings.TrimSpace(r.PathValue("businessId"))
	if businessID == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Business ID required.")
		return
	}
	if _, ok := resolveTrendItem(db, r, "business", businessID, "", ""); !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "This business is unavailable.")
		return
	}
	var exists bool
	if err := db.QueryRowxContext(r.Context(), `
		SELECT EXISTS(SELECT 1 FROM customer_follows WHERE user_id = $1 AND business_id = $2)
	`, userID, businessID).Scan(&exists); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to check follow state.")
		return
	}
	following := !exists
	if exists {
		if _, err := db.ExecContext(r.Context(), `
			DELETE FROM customer_follows WHERE user_id = $1 AND business_id = $2
		`, userID, businessID); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to unfollow this business.")
			return
		}
	} else if _, err := db.ExecContext(r.Context(), `
		INSERT INTO customer_follows (user_id, business_id) VALUES ($1, $2)
		ON CONFLICT (user_id, business_id) DO NOTHING
	`, userID, businessID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to follow this business.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]bool{"following": following},
		"meta": map[string]string{"request_id": "customer-follow-toggle"},
	})
}

func handleListFollows(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	rows, err := db.QueryxContext(r.Context(), `
		SELECT business_id::text FROM customer_follows
		WHERE user_id = $1 ORDER BY created_at DESC LIMIT 100
	`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load followed businesses.")
		return
	}
	defer rows.Close()
	items := []experienceCatalogItem{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			if item, ok := resolveTrendItem(db, r, "business", id, "", ""); ok {
				items = append(items, item)
			}
		}
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]string{"request_id": "customer-follows"},
	})
}

const recentlyViewedTypesSQL = `'listing_viewed','product_viewed','service_viewed'`

func handleListRecentlyViewed(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	var optedOut bool
	_ = db.QueryRowxContext(r.Context(), `
		SELECT personalization_opt_out FROM customer_preferences WHERE user_id = $1
	`, userID).Scan(&optedOut)
	items := []experienceCatalogItem{}
	if !optedOut {
		rows, err := db.QueryxContext(r.Context(), `
			SELECT DISTINCT ON (entity_type, entity_id) entity_type, entity_id
			FROM customer_engagement_events
			WHERE user_id = $1 AND event_type IN (`+recentlyViewedTypesSQL+`)
			ORDER BY entity_type, entity_id, created_at DESC
			LIMIT 20
		`, userID)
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
			for _, rf := range refs {
				if item, ok := resolveTrendItem(db, r, rf.entityType, rf.entityID, "", ""); ok {
					items = append(items, item)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]string{"request_id": "experience-recently-viewed"},
	})
}

func handleClearRecentlyViewed(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	if _, err := db.ExecContext(r.Context(), `
		DELETE FROM customer_engagement_events
		WHERE user_id = $1 AND event_type IN (`+recentlyViewedTypesSQL+`)
	`, userID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to clear viewing history.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]bool{"cleared": true},
		"meta": map[string]string{"request_id": "experience-recently-viewed-clear"},
	})
}

func handleDeleteRecentlyViewed(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	entityType := strings.TrimSpace(r.PathValue("entityType"))
	entityID := strings.TrimSpace(r.PathValue("entityId"))
	if !savedEntityTypes[entityType] || entityID == "" || len(entityID) > 80 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid entity_type or entity_id.")
		return
	}
	if _, err := db.ExecContext(r.Context(), `
		DELETE FROM customer_engagement_events
		WHERE user_id = $1 AND entity_type = $2 AND entity_id = $3 AND event_type IN (`+recentlyViewedTypesSQL+`)
	`, userID, entityType, entityID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to remove this history item.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]bool{"removed": true},
		"meta": map[string]string{"request_id": "experience-recently-viewed-delete"},
	})
}
