package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/pkg/database"
)

// Phase 8C.8 — customer convenience: Buy Again / Book Again revalidation
// and the unified My Activity timeline.
//
// Buy Again revalidates CURRENT price, publication, stock, and partner
// eligibility at read time — a product that sold out or was unpublished
// since the original order simply does not appear. Book Again requires the
// service to still be active and the professional to still accept requests
// (historical quotations are never reused; booking always starts a fresh
// request flow in the client). The timeline unions orders, service
// requests, and doctor appointments (service_requests with doctor_id) for
// the signed-in customer only.

type buyAgainItem struct {
	ProductID     string   `json:"product_id"`
	Name          string   `json:"name"`
	Price         *float64 `json:"price,omitempty"`
	Currency      string   `json:"currency"`
	ImageURL      string   `json:"image_url,omitempty"`
	BusinessID    string   `json:"business_id"`
	BusinessName  string   `json:"business_name"`
	City          string   `json:"city"`
	Locality      string   `json:"business_locality,omitempty"`
	AvailableQty  *int     `json:"available_quantity,omitempty"`
	LastOrderedAt string   `json:"last_ordered_at"`
}

type bookAgainItem struct {
	ServiceID    string   `json:"service_id"`
	Name         string   `json:"name"`
	BusinessID   string   `json:"business_id"`
	BusinessName string   `json:"business_name"`
	PriceMin     *float64 `json:"price_min,omitempty"`
	PriceMax     *float64 `json:"price_max,omitempty"`
	Currency     string   `json:"currency"`
	ImageURL     string   `json:"image_url,omitempty"`
	City         string   `json:"city"`
	Locality     string   `json:"business_locality,omitempty"`
	LastBookedAt string   `json:"last_booked_at"`
}

type activityItem struct {
	Kind         string   `json:"kind"` // order | service | appointment
	ID           string   `json:"id"`
	Reference    string   `json:"reference_code,omitempty"`
	Title        string   `json:"title"`
	Subtitle     string   `json:"subtitle,omitempty"`
	BusinessName string   `json:"business_name,omitempty"`
	Status       string   `json:"status"`
	Amount       *float64 `json:"amount,omitempty"`
	OccurredAt   string   `json:"occurred_at"`
	HasInvoice   bool     `json:"has_invoice,omitempty"`
}

func handleBuyAgain(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	rows, err := db.QueryxContext(r.Context(), `
		SELECT DISTINCT ON (p.id) p.id::text, p.name, p.price, p.currency,
		       COALESCE(p.image_url, b.cover_photo_url,''), b.id::text, COALESCE(b.name,''),
		       COALESCE(b.city,''), COALESCE(b.locality,''), p.available_quantity, o.created_at
		FROM customer_order_items i
		JOIN customer_orders o ON o.id = i.order_id
		JOIN products p ON p.id = i.product_id
		JOIN businesses b ON b.id = p.business_id
		WHERE o.customer_user_id = $1 AND o.status IN ('completed','delivered')
		  AND p.is_published AND p.stock_status <> 'out_of_stock'
		  AND (p.available_quantity IS NULL OR p.available_quantity > 0)
		  AND b.status = 'approved' AND b.is_synthetic = false
		ORDER BY p.id, o.created_at DESC
		LIMIT 20
	`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load buy-again items.")
		return
	}
	defer rows.Close()
	items := []buyAgainItem{}
	for rows.Next() {
		var it buyAgainItem
		var price sql.NullFloat64
		var qty sql.NullInt64
		var last time.Time
		if err := rows.Scan(&it.ProductID, &it.Name, &price, &it.Currency, &it.ImageURL,
			&it.BusinessID, &it.BusinessName, &it.City, &it.Locality, &qty, &last); err == nil {
			if price.Valid {
				v := price.Float64
				it.Price = &v
			}
			if qty.Valid {
				v := int(qty.Int64)
				it.AvailableQty = &v
			}
			it.LastOrderedAt = last.UTC().Format(time.RFC3339)
			items = append(items, it)
		}
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]string{"request_id": "customer-buy-again"},
	})
}

func handleBookAgain(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	rows, err := db.QueryxContext(r.Context(), `
		SELECT DISTINCT ON (s.id) s.id::text, s.name, b.id::text, COALESCE(b.name,''),
		       s.indicative_price_min, s.indicative_price_max, COALESCE(s.currency,'INR'),
		       COALESCE(s.image_url, b.cover_photo_url,''), COALESCE(b.city,''), COALESCE(b.locality,''),
		       sr.updated_at
		FROM service_requests sr
		JOIN services s ON s.id = sr.service_id
		JOIN businesses b ON b.id = s.business_id
		JOIN professional_profiles pp ON pp.business_id = b.id AND pp.accepts_requests = true
		WHERE sr.customer_user_id = $1 AND sr.status = 'completed' AND sr.doctor_id IS NULL
		  AND s.is_active AND b.status = 'approved' AND b.is_synthetic = false
		ORDER BY s.id, sr.updated_at DESC
		LIMIT 20
	`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load book-again items.")
		return
	}
	defer rows.Close()
	items := []bookAgainItem{}
	for rows.Next() {
		var it bookAgainItem
		var pmin, pmax *float64
		var last time.Time
		if err := rows.Scan(&it.ServiceID, &it.Name, &it.BusinessID, &it.BusinessName,
			&pmin, &pmax, &it.Currency, &it.ImageURL, &it.City, &it.Locality, &last); err == nil {
			it.PriceMin = pmin
			it.PriceMax = pmax
			it.LastBookedAt = last.UTC().Format(time.RFC3339)
			items = append(items, it)
		}
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]string{"request_id": "customer-book-again"},
	})
}

func handleCustomerActivity(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	limit := 30
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 100 {
			limit = n
		} else {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid limit.")
			return
		}
	}
	query := `
		SELECT kind, id, reference_code, title, subtitle, business_name, status, amount, occurred_at, has_invoice
		FROM (
			SELECT 'order' AS kind, o.id::text AS id, COALESCE(o.reference_code,'') AS reference_code,
			       COALESCE(b.name, 'Order') AS title, '' AS subtitle,
			       COALESCE(b.name,'') AS business_name, o.status,
			       o.grand_total::double precision AS amount, o.created_at AS occurred_at,
			       EXISTS(SELECT 1 FROM billing_documents bd
			              WHERE bd.order_id = o.id AND bd.customer_user_id = o.customer_user_id
			                AND bd.pdf_status = 'generated') AS has_invoice
			FROM customer_orders o
			LEFT JOIN businesses b ON b.id = o.business_id
			WHERE o.customer_user_id = $1

			UNION ALL

			SELECT 'service', sr.id::text, COALESCE(sr.reference_code,''),
			       COALESCE(s.name, 'Service request'), COALESCE(s.service_category_slug,''),
			       COALESCE(b.name,''), sr.status,
			       NULL::double precision, COALESCE(sr.requested_for, sr.created_at),
			       false
			FROM service_requests sr
			LEFT JOIN services s ON s.id = sr.service_id
			LEFT JOIN businesses b ON b.id = sr.business_id
			WHERE sr.customer_user_id = $1 AND sr.doctor_id IS NULL

			UNION ALL

			SELECT 'appointment', sr.id::text, COALESCE(sr.reference_code,''),
			       COALESCE(dp.full_name, 'Doctor appointment'), COALESCE(sp.name_en,''),
			       COALESCE(b.name,''), sr.status,
			       (sr.consultation_fee_minor::double precision / 100.0),
			       COALESCE(sr.requested_for, sr.created_at),
			       false
			FROM service_requests sr
			JOIN doctor_profiles dp ON dp.id = sr.doctor_id
			LEFT JOIN specializations sp ON sp.id = dp.primary_specialization_id
			LEFT JOIN businesses b ON b.id = sr.business_id
			WHERE sr.customer_user_id = $1 AND sr.doctor_id IS NOT NULL
		) timeline
		ORDER BY occurred_at DESC, kind ASC, id ASC
		LIMIT $2
	`
	rows, err := db.QueryxContext(r.Context(), query, userID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load activity.")
		return
	}
	defer rows.Close()
	items := []activityItem{}
	for rows.Next() {
		var it activityItem
		var amount sql.NullFloat64
		var occurred time.Time
		if err := rows.Scan(&it.Kind, &it.ID, &it.Reference, &it.Title, &it.Subtitle,
			&it.BusinessName, &it.Status, &amount, &occurred, &it.HasInvoice); err == nil {
			if amount.Valid {
				v := amount.Float64
				it.Amount = &v
			}
			it.OccurredAt = occurred.UTC().Format(time.RFC3339)
			items = append(items, it)
		}
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]interface{}{"request_id": "customer-activity", "limit": limit, "count": len(items)},
	})
}
