package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/pkg/database"
)

// adminLocalServicesOverview aggregates the KPI tiles for the Admin Local
// Services dashboard. All values come live from the service-request tables.
func adminLocalServicesOverview(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	var total, active, completed, disputed, noShow int64
	err := db.QueryRowxContext(r.Context(), `
		SELECT COUNT(*),
			COUNT(*) FILTER (WHERE status IN ('requested','accepted','scheduled','rescheduled','professional_travelling','arrived','inspection_completed','quotation_submitted','quotation_approved','in_progress')),
			COUNT(*) FILTER (WHERE status = 'completed'),
			COUNT(*) FILTER (WHERE status = 'disputed'),
			COUNT(*) FILTER (WHERE status = 'no_show')
		FROM service_requests
	`).Scan(&total, &active, &completed, &disputed, &noShow)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load service overview.")
		return
	}
	var quotesTotal, quotesAwaiting int64
	if err := db.QueryRowxContext(r.Context(), `
		SELECT COUNT(*),
			COUNT(*) FILTER (WHERE status = 'submitted')
		FROM service_quotations
	`).Scan(&quotesTotal, &quotesAwaiting); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load quotation overview.")
		return
	}
	var professionals int64
	if err := db.QueryRowxContext(r.Context(), `
		SELECT COUNT(*) FROM professional_profiles
	`).Scan(&professionals); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load professional overview.")
		return
	}
	var reviewsCount int64
	var avgRating sql.NullFloat64
	if err := db.QueryRowxContext(r.Context(), `
		SELECT COUNT(*), AVG(rating::numeric)
		FROM service_request_reviews
	`).Scan(&reviewsCount, &avgRating); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load review overview.")
		return
	}
	rows, err := db.QueryxContext(r.Context(), `
		SELECT COALESCE(s.service_category_slug, 'uncategorized') AS category, COUNT(*)
		FROM service_requests sr
		LEFT JOIN services s ON s.id = sr.service_id
		GROUP BY 1
		ORDER BY COUNT(*) DESC
		LIMIT 12
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load category breakdown.")
		return
	}
	defer rows.Close()
	byCategory := make([]map[string]interface{}, 0)
	for rows.Next() {
		var category string
		var count int64
		if err := rows.Scan(&category, &count); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read category breakdown.")
			return
		}
		byCategory = append(byCategory, map[string]interface{}{"category": category, "count": count})
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read category breakdown.")
		return
	}
	data := map[string]interface{}{
		"total_requests":        total,
		"active_requests":       active,
		"completed_requests":    completed,
		"disputed_requests":     disputed,
		"no_show_requests":      noShow,
		"total_quotations":      quotesTotal,
		"quotations_awaiting":   quotesAwaiting,
		"professionals":         professionals,
		"reviews_count":         reviewsCount,
		"reviews_average":       nil,
		"requests_by_category":  byCategory,
	}
	if avgRating.Valid {
		data["reviews_average"] = avgRating.Float64
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": data,
		"meta": map[string]string{"request_id": "admin-local-services-overview"},
	})
}

func adminLocalServicesBounded(limitParam, def, min, max int) int {
	if limitParam < min {
		return def
	}
	if limitParam > max {
		return max
	}
	return limitParam
}

func adminLocalServicesRequests(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	limit := 50
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil {
		limit = adminLocalServicesBounded(v, 50, 1, 100)
	}
	query := `
		SELECT sr.id::text, COALESCE(sr.reference_code, ''),
			COALESCE(b.name, ''), COALESCE(b.city, ''),
			COALESCE(u.display_name, 'Customer'), COALESCE(u.phone_e164, ''),
			COALESCE(sr.description, ''), sr.status,
			COALESCE(s.service_category_slug, 'uncategorized'),
			sr.requested_for, sr.created_at, sr.updated_at,
			COALESCE(sr.assigned_member_id::text, ''),
			COALESCE(au.display_name, ''),
			COALESCE(sr.completion_evidence_urls::text, '[]'),
			COALESCE(sr.cancel_reason, ''),
			COALESCE(sr.dispute_reason, '')
		FROM service_requests sr
		JOIN businesses b ON b.id = sr.business_id
		JOIN users u ON u.id = sr.customer_user_id
		LEFT JOIN services s ON s.id = sr.service_id
		LEFT JOIN users au ON au.id = sr.assigned_member_id
	`
	args := []interface{}{}
	if status != "" {
		query += ` WHERE sr.status = $1`
		args = append(args, status)
		query += ` ORDER BY sr.created_at DESC LIMIT $2`
		args = append(args, limit)
	} else {
		query += ` ORDER BY sr.created_at DESC LIMIT $1`
		args = append(args, limit)
	}
	rows, err := db.QueryxContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load service requests.")
		return
	}
	defer rows.Close()
	statuses := []string{"requested", "accepted", "scheduled", "rescheduled", "professional_travelling", "arrived", "inspection_completed", "quotation_submitted", "quotation_approved", "quotation_rejected", "in_progress", "completed", "no_show", "disputed", "cancelled", "declined", "rejected"}
	allowed := map[string]bool{}
	for _, s := range statuses {
		allowed[s] = true
	}
	var items []map[string]interface{}
	for rows.Next() {
		var item struct {
			ID, Ref, Business, City, Customer, Phone, Description, Status, Category string
			RequestedFor, CreatedAt, UpdatedAt                                      sql.NullTime
			AssignedID, AssignedName, EvidenceRaw, CancelReason, DisputeReason      string
		}
		if err := rows.Scan(&item.ID, &item.Ref, &item.Business, &item.City, &item.Customer,
			&item.Phone, &item.Description, &item.Status, &item.Category,
			&item.RequestedFor, &item.CreatedAt, &item.UpdatedAt,
			&item.AssignedID, &item.AssignedName, &item.EvidenceRaw, &item.CancelReason, &item.DisputeReason); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read service requests.")
			return
		}
		_ = allowed
		m := map[string]interface{}{
			"id":                         item.ID,
			"reference_code":             item.Ref,
			"business_name":              item.Business,
			"city":                       item.City,
			"customer_name":              item.Customer,
			"customer_phone":             item.Phone,
			"description":                item.Description,
			"status":                     item.Status,
			"service_category_slug":      item.Category,
			"assigned_member_id":         nilIfEmpty(item.AssignedID),
			"assigned_member_name":       nilIfEmpty(item.AssignedName),
			"completion_evidence_urls":   parseEvidenceURLs(item.EvidenceRaw),
			"cancel_reason":              item.CancelReason,
			"dispute_reason":             item.DisputeReason,
		}
		if item.RequestedFor.Valid {
			m["requested_for"] = item.RequestedFor.Time.Format("2006-01-02T15:04:05Z07:00")
		} else {
			m["requested_for"] = nil
		}
		m["created_at"] = item.CreatedAt.Time.Format("2006-01-02T15:04:05Z07:00")
		m["updated_at"] = item.UpdatedAt.Time.Format("2006-01-02T15:04:05Z07:00")
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read service requests.")
		return
	}
	if items == nil {
		items = []map[string]interface{}{}
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]interface{}{"request_id": "admin-local-services-requests", "count": len(items)},
	})
}

func nilIfEmpty(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func parseEvidenceURLs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return []string{}
	}
	// stored as JSON array text
	trimmed := strings.Trim(raw, "[]")
	if trimmed == "" {
		return []string{}
	}
	parts := strings.Split(trimmed, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		v := strings.Trim(p, " \"")
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func adminLocalServicesQuotations(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	limit := 50
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil {
		limit = adminLocalServicesBounded(v, 50, 1, 100)
	}
	query := `
		SELECT q.id::text, q.request_id::text, COALESCE(sr.reference_code, ''),
			COALESCE(b.name, ''), q.version, q.status, q.total_minor, COALESCE(q.currency, 'INR'),
			q.created_at, q.submitted_at, q.approved_at, q.rejected_at
		FROM service_quotations q
		JOIN businesses b ON b.id = q.business_id
		LEFT JOIN service_requests sr ON sr.id = q.request_id
	`
	args := []interface{}{}
	if status != "" {
		query += ` WHERE q.status = $1 ORDER BY q.created_at DESC LIMIT $2`
		args = append(args, status, limit)
	} else {
		query += ` ORDER BY q.created_at DESC LIMIT $1`
		args = append(args, limit)
	}
	rows, err := db.QueryxContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load quotations.")
		return
	}
	defer rows.Close()
	items := []map[string]interface{}{}
	for rows.Next() {
		var id, requestID, ref, business string
		var version int
		var statusVal, currency string
		var totalMinor int64
		var createdAt sql.NullTime
		var submittedAt, approvedAt, rejectedAt sql.NullTime
		if err := rows.Scan(&id, &requestID, &ref, &business, &version, &statusVal,
			&totalMinor, &currency, &createdAt, &submittedAt, &approvedAt, &rejectedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read quotations.")
			return
		}
		m := map[string]interface{}{
			"id":             id,
			"request_id":     requestID,
			"reference_code": ref,
			"business_name":  business,
			"version":        version,
			"status":         statusVal,
			"total_minor":    totalMinor,
			"currency":       currency,
		}
		if createdAt.Valid {
			m["created_at"] = createdAt.Time.Format("2006-01-02T15:04:05Z07:00")
		}
		if submittedAt.Valid {
			m["submitted_at"] = submittedAt.Time.Format("2006-01-02T15:04:05Z07:00")
		}
		if approvedAt.Valid {
			m["approved_at"] = approvedAt.Time.Format("2006-01-02T15:04:05Z07:00")
		}
		if rejectedAt.Valid {
			m["rejected_at"] = rejectedAt.Time.Format("2006-01-02T15:04:05Z07:00")
		}
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read quotations.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]interface{}{"request_id": "admin-local-services-quotations", "count": len(items)},
	})
}

func adminLocalServicesReviews(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	limit := 50
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil {
		limit = adminLocalServicesBounded(v, 50, 1, 100)
	}
	rows, err := db.QueryxContext(r.Context(), `
		SELECT r.id::text, r.request_id::text, COALESCE(sr.reference_code, ''),
			COALESCE(b.name, ''), r.rating, COALESCE(r.comment, ''), r.created_at
		FROM service_request_reviews r
		JOIN businesses b ON b.id = r.business_id
		LEFT JOIN service_requests sr ON sr.id = r.request_id
		ORDER BY r.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load reviews.")
		return
	}
	defer rows.Close()
	items := []map[string]interface{}{}
	for rows.Next() {
		var id, requestID, ref, business, comment string
		var rating int
		var createdAt sql.NullTime
		if err := rows.Scan(&id, &requestID, &ref, &business, &rating, &comment, &createdAt); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read reviews.")
			return
		}
		m := map[string]interface{}{
			"id":             id,
			"request_id":     requestID,
			"reference_code": ref,
			"business_name":  business,
			"rating":         rating,
			"comment":        comment,
		}
		if createdAt.Valid {
			m["created_at"] = createdAt.Time.Format("2006-01-02T15:04:05Z07:00")
		}
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read reviews.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]interface{}{"request_id": "admin-local-services-reviews", "count": len(items)},
	})
}

func adminLocalServicesProfessionals(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	limit := 50
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil {
		limit = adminLocalServicesBounded(v, 50, 1, 100)
	}
	rows, err := db.QueryxContext(r.Context(), `
		SELECT b.id::text, COALESCE(b.name, ''), COALESCE(b.city, ''),
			COALESCE(b.category_slug, ''), COALESCE(b.status, ''), COALESCE(b.verification_status, ''),
			COALESCE(pp.provider_type, 'independent'), pp.accepts_requests,
			COALESCE(pp.service_radius_m, 0), pp.experience_years, pp.updated_at
		FROM professional_profiles pp
		JOIN businesses b ON b.id = pp.business_id
		ORDER BY pp.updated_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load professionals.")
		return
	}
	defer rows.Close()
	items := []map[string]interface{}{}
	for rows.Next() {
		var id, name, city, category, status, verification, providerType string
		var accepts bool
		var radius int
		var expYears sql.NullInt32
		var createdAt sql.NullTime
		if err := rows.Scan(&id, &name, &city, &category, &status, &verification,
			&providerType, &accepts, &radius, &expYears, &createdAt); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read professionals.")
			return
		}
		m := map[string]interface{}{
			"id":                  id,
			"business_name":       name,
			"city":                city,
			"category_slug":       category,
			"status":              status,
			"verification_status": verification,
			"provider_type":       providerType,
			"accepts_requests":    accepts,
			"service_radius_m":    radius,
			"experience_years":    nil,
		}
		if expYears.Valid {
			m["experience_years"] = expYears.Int32
		}
		if createdAt.Valid {
			m["created_at"] = createdAt.Time.Format("2006-01-02T15:04:05Z07:00")
		}
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read professionals.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]interface{}{"request_id": "admin-local-services-professionals", "count": len(items)},
	})
}
