package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/pkg/database"
)

// Phase 8C.1 — customer preferences + validated engagement events.
// Security invariants: identity comes only from the bearer token; event
// taxonomy is closed-enum; healthcare activity is recorded only as neutral
// discovery and is never used for advertising targeting; ingestion is
// rate-limited per user; retention is configurable via env.

var engagementEventTypes = map[string]bool{
	"search_submitted": true, "listing_viewed": true, "product_viewed": true,
	"service_viewed": true, "category_selected": true,
	"favorite_added": true, "favorite_removed": true,
	"recommendation_selected": true,
	"order_completed": true, "booking_completed": true,
}

var engagementEntityTypes = map[string]bool{
	"": true, "business": true, "product": true, "service": true,
	"doctor": true, "consultation_location": true, "category": true,
}

const (
	maxEngagementEventsPerMinute = 60
	engagementRetentionDefault   = 180 * 24 * time.Hour
)

type engagementRateLimiter struct {
	mu     sync.Mutex
	window map[string][]time.Time
}

var globalEngagementLimiter = &engagementRateLimiter{window: map[string][]time.Time{}}

func (l *engagementRateLimiter) allow(userID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-time.Minute)
	kept := l.window[userID][:0]
	for _, ts := range l.window[userID] {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= maxEngagementEventsPerMinute {
		l.window[userID] = kept
		return false
	}
	l.window[userID] = append(kept, now)
	return true
}

type customerPreferences struct {
	FavoriteCategories     []string               `json:"favorite_categories"`
	PersonalizationOptOut  bool                   `json:"personalization_opt_out"`
	MarketingOptIn         bool                   `json:"marketing_opt_in"`
	QuietHours             map[string]interface{} `json:"quiet_hours"`
	PreferredLanguage      string                 `json:"preferred_language"`
	NotificationPreferences map[string]bool       `json:"notification_preferences"`
}

func getCustomerPreferences(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	var favs []string
	var optOut, marketing bool
	var quiet []byte
	err := db.QueryRowxContext(r.Context(), `
		SELECT favorite_categories, personalization_opt_out, marketing_opt_in, quiet_hours
		FROM customer_preferences WHERE user_id = $1
	`, userID).Scan(pq.Array(&favs), &optOut, &marketing, &quiet)
	if err != nil {
		// No row yet: defaults (empty favorites, opted-in personalization,
		// marketing off) — creation is lazy on first PATCH.
		favs = []string{}
		quiet = []byte(`{}`)
	}
	if favs == nil {
		favs = []string{}
	}
	var lang string
	var notifPrefs []byte
	_ = db.QueryRowxContext(r.Context(), `
		SELECT preferred_language, notification_preferences FROM users WHERE id = $1
	`, userID).Scan(&lang, &notifPrefs)
	quietMap := map[string]interface{}{}
	_ = json.Unmarshal(quiet, &quietMap)
	if quietMap == nil {
		quietMap = map[string]interface{}{}
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"favorite_categories":      favs,
			"personalization_opt_out":  optOut,
			"marketing_opt_in":         marketing,
			"quiet_hours":              quietMap,
			"preferred_language":       lang,
			"notification_preferences": json.RawMessage(notifPrefs),
		},
		"meta": map[string]string{"request_id": "customer-preferences"},
	})
}

func patchCustomerPreferences(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	var input struct {
		FavoriteCategories      *[]string                `json:"favorite_categories"`
		PersonalizationOptOut   *bool                    `json:"personalization_opt_out"`
		MarketingOptIn          *bool                    `json:"marketing_opt_in"`
		QuietHours              *map[string]interface{}  `json:"quiet_hours"`
		PreferredLanguage       *string                  `json:"preferred_language"`
		NotificationPreferences *map[string]bool         `json:"notification_preferences"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid preferences payload.")
		return
	}
	if input.FavoriteCategories != nil {
		if len(*input.FavoriteCategories) > 32 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "At most 32 favorite categories are allowed.")
			return
		}
		for _, c := range *input.FavoriteCategories {
			if strings.TrimSpace(c) == "" || len(c) > 80 {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Favorite categories must be 1-80 characters.")
				return
			}
		}
	}
	if input.QuietHours != nil {
		for key := range *input.QuietHours {
			if key != "start" && key != "end" {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Quiet hours support only start/end (HH:MM).")
				return
			}
		}
	}
	if input.PreferredLanguage != nil && *input.PreferredLanguage != "en" && *input.PreferredLanguage != "or" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Choose a supported language.")
		return
	}
	if input.NotificationPreferences != nil {
		allowed := map[string]bool{"booking_updates": true, "offers": true, "service_updates": true}
		if len(*input.NotificationPreferences) != len(allowed) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid notification preferences.")
			return
		}
		for key := range *input.NotificationPreferences {
			if !allowed[key] {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid notification preferences.")
				return
			}
		}
	}

	quietJSON, _ := json.Marshal(input.QuietHours)
	if input.QuietHours == nil {
		quietJSON = nil
	}

	// Lazy-create the preferences row, then apply only present fields.
	if _, err := db.ExecContext(r.Context(), `
		INSERT INTO customer_preferences (user_id) VALUES ($1)
		ON CONFLICT (user_id) DO NOTHING
	`, userID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save preferences.")
		return
	}
	var favArg interface{}
	if input.FavoriteCategories != nil {
		favArg = *input.FavoriteCategories
	}
	var optOutArg, marketingArg interface{}
	if input.PersonalizationOptOut != nil {
		optOutArg = *input.PersonalizationOptOut
	}
	if input.MarketingOptIn != nil {
		marketingArg = *input.MarketingOptIn
	}
	res, err := db.ExecContext(r.Context(), `
		UPDATE customer_preferences SET
			favorite_categories = COALESCE($1::text[], favorite_categories),
			personalization_opt_out = COALESCE($2, personalization_opt_out),
			marketing_opt_in = COALESCE($3, marketing_opt_in),
			quiet_hours = COALESCE($4::jsonb, quiet_hours),
			updated_at = now()
		WHERE user_id = $5
	`, favArg, optOutArg, marketingArg, nullableJSON(quietJSON, input.QuietHours != nil), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save preferences.")
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save preferences (no row updated).")
		return
	}
	// Language + transactional notification prefs stay on the users row
	// (single source of truth, same validation as PATCH /me).
	if input.PreferredLanguage != nil || input.NotificationPreferences != nil {
		var prefsJSON []byte
		if input.NotificationPreferences != nil {
			prefsJSON, _ = json.Marshal(*input.NotificationPreferences)
		}
		if _, err := db.ExecContext(r.Context(), `
			UPDATE users SET
				preferred_language = COALESCE($1, preferred_language),
				notification_preferences = COALESCE($2::jsonb, notification_preferences),
				updated_at = now()
			WHERE id = $3 AND status = 'active'
		`, input.PreferredLanguage, nullableJSON(prefsJSON, input.NotificationPreferences != nil), userID); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save profile preferences.")
			return
		}
	}
	getCustomerPreferences(nil, db, w, r, userID)
}

func postEngagementEvent(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	var input struct {
		EventType   string  `json:"event_type"`
		EntityType  string  `json:"entity_type"`
		EntityID    string  `json:"entity_id"`
		LocalityID  *string `json:"locality_id"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid event payload.")
		return
	}
	input.EventType = strings.TrimSpace(input.EventType)
	input.EntityType = strings.TrimSpace(input.EntityType)
	input.EntityID = strings.TrimSpace(input.EntityID)
	if !engagementEventTypes[input.EventType] {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Unsupported event_type.")
		return
	}
	if !engagementEntityTypes[input.EntityType] {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Unsupported entity_type.")
		return
	}
	if len(input.EntityID) > 80 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "entity_id is too long.")
		return
	}
	var localityID interface{}
	if input.LocalityID != nil && *input.LocalityID != "" {
		if _, err := uuid.Parse(*input.LocalityID); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid locality_id.")
			return
		}
		localityID = *input.LocalityID
	}
	if !globalEngagementLimiter.allow(userID) {
		writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many engagement events. Please retry shortly.")
		return
	}
	if _, err := db.ExecContext(r.Context(), `
		INSERT INTO customer_engagement_events (user_id, event_type, entity_type, entity_id, locality_id)
		VALUES ($1, $2, $3, $4, $5)
	`, userID, input.EventType, input.EntityType, input.EntityID, localityID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to record event.")
		return
	}
	writeJSON(w, http.StatusCreated, envelope{
		"data": map[string]string{"status": "recorded"},
		"meta": map[string]string{"request_id": "engagement-event"},
	})
}
