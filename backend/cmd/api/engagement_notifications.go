package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/pkg/database"
)

// Phase 8C.10 — customer engagement notifications on the existing
// FCM/SSE hub. Classification matters:
//   - Promotional (followed-business offers, opted-in local offers):
//     requires the relevant opt-in, respects personalization opt-out,
//     quiet hours, and a configurable daily cap.
//   - User-requested (price alerts): immediate, bypasses marketing gates.
//   - Reminders (own appointments/bookings): essential, bypasses marketing
//     gates but is delayed while the user is in quiet hours (the scan
//     window is wide enough that a later tick lands outside quiet hours).
// Transactional commerce/service notifications (8A/8B matrices) are
// untouched. All copy is privacy-safe (no addresses, patient names, or
// other private details on lock screens). Dedup is durable via
// notifications.dedup_key plus a claim-check before publishing.

const engagementPromoDailyCapDefault = 2

var engagementNotifHub *notifications.Hub

func engagementPromoDailyCap() int {
	if v := strings.TrimSpace(os.Getenv("ENGAGEMENT_PROMO_DAILY_CAP")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return engagementPromoDailyCapDefault
}

type engagementPrefs struct {
	optOut    bool
	marketing bool
	quiet     map[string]interface{}
}

func loadEngagementPrefs(ctx context.Context, db *database.DB, userID string) engagementPrefs {
	prefs := engagementPrefs{quiet: map[string]interface{}{}}
	var favs []string
	var quietRaw []byte
	err := db.QueryRowxContext(ctx, `
		SELECT favorite_categories, personalization_opt_out, marketing_opt_in, quiet_hours
		FROM customer_preferences WHERE user_id = $1
	`, userID).Scan(pq.Array(&favs), &prefs.optOut, &prefs.marketing, &quietRaw)
	if err != nil {
		return prefs
	}
	if len(quietRaw) > 0 {
		_ = json.Unmarshal(quietRaw, &prefs.quiet)
	}
	if prefs.quiet == nil {
		prefs.quiet = map[string]interface{}{}
	}
	return prefs
}

func parseHHMMToMinutes(v interface{}) (int, bool) {
	s, ok := v.(string)
	if !ok {
		return 0, false
	}
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// inQuietHours reports whether `now` (converted to Asia/Kolkata, the
// platform's operating timezone) falls inside the user's quiet window.
// Empty/invalid configuration means no quiet hours.
func inQuietHours(prefs engagementPrefs, now time.Time) bool {
	start, ok1 := parseHHMMToMinutes(prefs.quiet["start"])
	end, ok2 := parseHHMMToMinutes(prefs.quiet["end"])
	if !ok1 || !ok2 || start == end {
		return false
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		loc = time.FixedZone("Asia/Kolkata", 5*3600+1800)
	}
	local := now.In(loc)
	current := local.Hour()*60 + local.Minute()
	if start < end {
		return current >= start && current < end
	}
	// Overnight window (e.g. 22:00–07:00).
	return current >= start || current < end
}

func engagementPromoSentToday(ctx context.Context, db *database.DB, userID string) int64 {
	var n int64
	_ = db.QueryRowxContext(ctx, `
		SELECT count(*) FROM notifications
		WHERE user_id = $1 AND event_type IN ('offer_published')
		  AND created_at >= date_trunc('day', now() AT TIME ZONE 'Asia/Kolkata') AT TIME ZONE 'Asia/Kolkata'
	`, userID).Scan(&n)
	return n
}

// claimEngagement returns false when this dedup key was already delivered
// for the user (durable guard across restarts; the hub also dedups in-memory).
func claimEngagement(ctx context.Context, db *database.DB, userID, dedupKey string) bool {
	if db == nil {
		return true
	}
	var exists bool
	if err := db.QueryRowxContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM notifications WHERE user_id = $1 AND dedup_key = $2)
	`, userID, dedupKey).Scan(&exists); err != nil {
		return true // fail-open to hub claim semantics when table missing (tests)
	}
	return !exists
}

func publishEngagement(ctx context.Context, hub *notifications.Hub, event notifications.Event) {
	if hub == nil {
		return
	}
	if event.FCMChannel == "" {
		event.FCMChannel = "orders"
	}
	event.SendFCM = true
	hub.Publish(ctx, event)
}

// fanoutOfferPublished notifies followers and opted-in customers when a
// merchant offer becomes published. Promotional gates apply.
func fanoutOfferPublished(ctx context.Context, db *database.DB, hub *notifications.Hub, businessID, offerID, offerTitle string) {
	if db == nil || hub == nil {
		return
	}
	var businessName string
	_ = db.QueryRowxContext(ctx, `SELECT name FROM businesses WHERE id = $1`, businessID).Scan(&businessName)
	if businessName == "" {
		businessName = "A followed business"
	}
	rows, err := db.QueryxContext(ctx, `
		SELECT user_id, source FROM (
			SELECT user_id, 'follow' AS source FROM customer_follows WHERE business_id = $1
			UNION
			SELECT user_id, 'marketing' AS source FROM customer_preferences
			WHERE marketing_opt_in = true AND personalization_opt_out = false
		) audience
		ORDER BY source DESC, user_id ASC
	`, businessID)
	if err != nil {
		return
	}
	defer rows.Close()
	type audienceRow struct {
		userID string
		source string
	}
	audience := []audienceRow{}
	for rows.Next() {
		var a audienceRow
		if err := rows.Scan(&a.userID, &a.source); err == nil {
			audience = append(audience, a)
		}
	}
	now := time.Now()
	cap := engagementPromoDailyCap()
	seen := map[string]bool{}
	for _, a := range audience {
		if seen[a.userID] {
			continue
		}
		seen[a.userID] = true
		prefs := loadEngagementPrefs(ctx, db, a.userID)
		if prefs.optOut {
			continue
		}
		if a.source == "marketing" && !prefs.marketing {
			continue
		}
		if inQuietHours(prefs, now) {
			continue
		}
		if cap >= 0 && engagementPromoSentToday(ctx, db, a.userID) >= int64(cap) {
			continue
		}
		dedupKey := fmt.Sprintf("offer_published:%s", offerID)
		if !claimEngagement(ctx, db, a.userID, dedupKey) {
			continue
		}
		publishEngagement(ctx, hub, notifications.Event{
			ID:         fmt.Sprintf("engagement.offer_published:%s:%s", offerID, a.userID),
			Type:       "offer_published",
			BusinessID: businessID,
			UserID:     a.userID,
			Title:      businessName,
			Body:       fmt.Sprintf("New offer: %s", offerTitle),
			Payload: map[string]interface{}{
				"offer_id":    offerID,
				"business_id": businessID,
				"source":      a.source,
			},
			DedupKey: dedupKey,
		})
	}
}

// checkPriceDropAlerts notifies active price-alert subscribers whose
// baseline is now above the new price. User-requested: bypasses marketing
// gates and quiet hours by design.
func checkPriceDropAlerts(ctx context.Context, db *database.DB, hub *notifications.Hub, productID string, newPrice float64) {
	if db == nil || hub == nil || newPrice <= 0 {
		return
	}
	var productName, businessID string
	if err := db.QueryRowxContext(ctx, `SELECT name, business_id::text FROM products WHERE id = $1`, productID).Scan(&productName, &businessID); err != nil {
		return
	}
	rows, err := db.QueryxContext(ctx, `
		SELECT user_id::text, baseline_price FROM price_alerts
		WHERE product_id = $1 AND is_active = true AND baseline_price > $2
	`, productID, newPrice)
	if err != nil {
		return
	}
	defer rows.Close()
	type alertRow struct {
		userID   string
		baseline float64
	}
	alerts := []alertRow{}
	for rows.Next() {
		var a alertRow
		if err := rows.Scan(&a.userID, &a.baseline); err == nil {
			alerts = append(alerts, a)
		}
	}
	minor := int(newPrice * 100)
	for _, a := range alerts {
		dedupKey := fmt.Sprintf("price_drop:%s:%d", productID, minor)
		if !claimEngagement(ctx, db, a.userID, dedupKey) {
			continue
		}
		publishEngagement(ctx, hub, notifications.Event{
			ID:         fmt.Sprintf("engagement.price_drop:%s:%s:%d", productID, a.userID, minor),
			Type:       "price_drop",
			BusinessID: businessID,
			UserID:     a.userID,
			Title:      productName,
			Body:       fmt.Sprintf("Price dropped to ₹%s", strconv.FormatFloat(newPrice, 'f', 0, 64)),
			Payload: map[string]interface{}{
				"product_id":  productID,
				"new_price":   newPrice,
				"business_id": businessID,
			},
			DedupKey: dedupKey,
		})
	}
}

// --- Reminder ticker ---

func startEngagementReminders(ctx context.Context, db *database.DB, hub *notifications.Hub) {
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		// First scan shortly after boot so fresh deploys catch due reminders.
		timer := time.NewTimer(30 * time.Second)
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				scanDueReminders(ctx, db, hub)
			case <-ticker.C:
				scanDueReminders(ctx, db, hub)
			}
		}
	}()
}

func scanDueReminders(ctx context.Context, db *database.DB, hub *notifications.Hub) {
	if db == nil || hub == nil {
		return
	}
	now := time.Now().UTC()
	rows, err := db.QueryxContext(ctx, `
		SELECT sr.id::text, sr.customer_user_id::text, sr.business_id::text,
		       (sr.doctor_id IS NOT NULL) AS is_appointment, sr.requested_for
		FROM service_requests sr
		WHERE sr.requested_for IS NOT NULL
		  AND sr.requested_for >= now() + interval '18 hours'
		  AND sr.requested_for <= now() + interval '30 hours'
		  AND sr.status NOT IN ('cancelled', 'completed', 'rejected', 'no_show')
		ORDER BY sr.requested_for ASC
		LIMIT 200
	`)
	if err != nil {
		return
	}
	defer rows.Close()
	type candidate struct {
		id            string
		userID        string
		businessID    string
		isAppointment bool
		requestedFor  time.Time
	}
	candidates := []candidate{}
	for rows.Next() {
		var c candidate
		var reqFor sql.NullTime
		if err := rows.Scan(&c.id, &c.userID, &c.businessID, &c.isAppointment, &reqFor); err == nil && reqFor.Valid {
			c.requestedFor = reqFor.Time
			candidates = append(candidates, c)
		}
	}
	for _, c := range candidates {
		prefs := loadEngagementPrefs(ctx, db, c.userID)
		if inQuietHours(prefs, now) {
			continue // later tick inside the wide window will retry
		}
		kind := "service"
		body := "You have a service booking coming up. Tap to view details."
		if c.isAppointment {
			kind = "appointment"
			body = "You have a doctor appointment coming up. Tap to view details."
		}
		dedupKey := fmt.Sprintf("reminder:%s:%s", kind, c.id)
		if !claimEngagement(ctx, db, c.userID, dedupKey) {
			continue
		}
		publishEngagement(ctx, hub, notifications.Event{
			ID:         fmt.Sprintf("engagement.reminder:%s:%s:%s", kind, c.id, c.userID),
			Type:       "booking_reminder",
			BusinessID: c.businessID,
			RequestID:  c.id,
			UserID:     c.userID,
			Title:      "Booking reminder",
			Body:       body,
			Payload: map[string]interface{}{
				"request_id": c.id,
				"kind":       kind,
				"starts_at":  c.requestedFor.UTC().Format(time.RFC3339),
			},
			DedupKey: dedupKey,
		})
	}
}

// --- Price alert endpoints ---

func handleCreatePriceAlert(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	var in struct {
		ProductID string `json:"product_id"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || strings.TrimSpace(in.ProductID) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "product_id is required.")
		return
	}
	var price sql.NullFloat64
	var published bool
	err := db.QueryRowxContext(r.Context(), `
		SELECT p.price, p.is_published FROM products p
		JOIN businesses b ON b.id = p.business_id
		WHERE p.id = $1 AND b.status = 'approved' AND b.is_synthetic = false
	`, in.ProductID).Scan(&price, &published)
	if err != nil || !published || !price.Valid || price.Float64 <= 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "This product is unavailable for price alerts.")
		return
	}
	if _, err := db.ExecContext(r.Context(), `
		INSERT INTO price_alerts (user_id, product_id, baseline_price, is_active)
		VALUES ($1, $2, $3, true)
		ON CONFLICT (user_id, product_id)
		DO UPDATE SET baseline_price = EXCLUDED.baseline_price, is_active = true, updated_at = now()
	`, userID, in.ProductID, price.Float64); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create price alert.")
		return
	}
	writeJSON(w, http.StatusCreated, envelope{
		"data": map[string]interface{}{"active": true, "product_id": in.ProductID, "baseline_price": price.Float64},
		"meta": map[string]string{"request_id": "price-alert-create"},
	})
}

func handleDeletePriceAlert(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	productID := strings.TrimSpace(r.PathValue("productId"))
	if productID == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Product ID required.")
		return
	}
	if _, err := db.ExecContext(r.Context(), `
		UPDATE price_alerts SET is_active = false, updated_at = now()
		WHERE user_id = $1 AND product_id = $2
	`, userID, productID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to remove price alert.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]bool{"active": false},
		"meta": map[string]string{"request_id": "price-alert-delete"},
	})
}

func handleListPriceAlerts(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	rows, err := db.QueryxContext(r.Context(), `
		SELECT pa.product_id::text, pa.baseline_price, p.name, p.price, COALESCE(p.image_url, b.cover_photo_url,''),
		       b.id::text, b.name
		FROM price_alerts pa
		JOIN products p ON p.id = pa.product_id
		JOIN businesses b ON b.id = p.business_id
		WHERE pa.user_id = $1 AND pa.is_active = true AND p.is_published
		  AND p.stock_status <> 'out_of_stock' AND b.status = 'approved'
		ORDER BY pa.created_at DESC
		LIMIT 50
	`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load price alerts.")
		return
	}
	defer rows.Close()
	items := []map[string]interface{}{}
	for rows.Next() {
		var productID, name, imageURL, businessID, businessName string
		var baseline float64
		var current sql.NullFloat64
		if err := rows.Scan(&productID, &baseline, &name, &current, &imageURL, &businessID, &businessName); err == nil {
			var currentVal interface{}
			if current.Valid {
				currentVal = current.Float64
			}
			items = append(items, map[string]interface{}{
				"product_id":     productID,
				"baseline_price": baseline,
				"current_price":  currentVal,
				"name":           name,
				"image_url":      imageURL,
				"business_id":    businessID,
				"business_name":  businessName,
			})
		}
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]string{"request_id": "price-alert-list"},
	})
}
