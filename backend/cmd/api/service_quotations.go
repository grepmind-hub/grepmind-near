package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/pkg/database"
)

const quotationPaymentDisclosure = "Pay directly to the professional. Additional repair costs require your approval."

type quotationLineInput struct {
	LineType        string  `json:"line_type"`
	Description     string  `json:"description"`
	Quantity        float64 `json:"quantity"`
	UnitAmountMinor int64   `json:"unit_amount_minor"`
	IsOptional      bool    `json:"is_optional"`
	SortOrder       int     `json:"sort_order"`
}

type quotationWriteInput struct {
	EstimatedDurationMins *int                 `json:"estimated_duration_mins"`
	TaxDisclosureText     *string              `json:"tax_disclosure_text"`
	ValidityHours         *int                 `json:"validity_hours"`
	Notes                 *string              `json:"notes"`
	Submit                bool                 `json:"submit"`
	Lines                 []quotationLineInput `json:"lines"`
}

var allowedQuotationLineTypes = map[string]bool{
	"visit_charge": true, "labour": true, "material": true, "spare_part": true,
	"optional_service": true, "other": true, "tax": true,
}

func validateQuotationLines(lines []quotationLineInput) (int64, string) {
	if len(lines) == 0 || len(lines) > 50 {
		return 0, "A quotation needs between 1 and 50 line items."
	}
	total := int64(0)
	for _, line := range lines {
		if !allowedQuotationLineTypes[line.LineType] {
			return 0, "Invalid line type: " + line.LineType
		}
		if strings.TrimSpace(line.Description) == "" || len(line.Description) > 500 {
			return 0, "Each line needs a description of at most 500 characters."
		}
		if line.Quantity <= 0 || line.Quantity > 10000 {
			return 0, "Line quantity must be between 0 and 10000."
		}
		if line.UnitAmountMinor < 0 || line.UnitAmountMinor > 100_000_000_00 {
			return 0, "Line unit amount is out of range."
		}
		amount := int64(line.Quantity*float64(line.UnitAmountMinor) + 0.5)
		total += amount
		if total > 100_000_000_00 {
			return 0, "Quotation total is out of range."
		}
	}
	return total, ""
}

func loadQuotationRow(r *http.Request, db *database.DB, quoteID string) (id, reqID, bizID, status string, err error) {
	err = db.QueryRowxContext(r.Context(), `
		SELECT id, request_id, business_id, status FROM service_quotations WHERE id = $1
	`, quoteID).Scan(&id, &reqID, &bizID, &status)
	return
}

// quotationAccess authorizes the caller as request customer or business member.
func quotationAccess(r *http.Request, db *database.DB, userID, quoteID string) (qID, reqID, bizID, status string, isMerchant, ok bool) {
	qID, rID, bID, st, err := loadQuotationRow(r, db, quoteID)
	if err != nil {
		return "", "", "", "", false, false
	}
	var ownerID string
	if err := db.QueryRowxContext(r.Context(), `SELECT customer_user_id FROM service_requests WHERE id=$1`, rID).Scan(&ownerID); err != nil {
		return "", "", "", "", false, false
	}
	if ownerID == userID {
		return qID, rID, bID, st, false, true
	}
	if hasBusinessMembership(r.Context(), db, userID, bID) {
		return qID, rID, bID, st, true, true
	}
	return "", "", "", "", false, false
}

// requestAccess returns whether the caller is the request customer or a business member.
func requestAccess(r *http.Request, db *database.DB, userID, reqID string) (bizID, customerID, status string, isMerchant bool, ok bool) {
	var ownerID, bID, st string
	if err := db.QueryRowxContext(r.Context(), `
		SELECT customer_user_id, business_id, status FROM service_requests WHERE id = $1
	`, reqID).Scan(&ownerID, &bID, &st); err != nil {
		return "", "", "", false, false
	}
	if ownerID == userID {
		return bID, ownerID, st, false, true
	}
	if hasBusinessMembership(r.Context(), db, userID, bID) {
		return bID, ownerID, st, true, true
	}
	return "", "", "", false, false
}

func buildQuotationPayload(r *http.Request, db *database.DB, quoteID string) (map[string]interface{}, bool) {
	var (
		id, reqID, bizID, status, currency, paymentDisclosure string
		notes, taxDisclosure                                  string
		version                                               int
		totalMinor                                            int64
		estimated                                             sql.NullInt64
		validity                                              sql.NullTime
		createdAt                                             time.Time
		submittedAt, approvedAt, rejectedAt                   sql.NullTime
		approvedBy, rejectedBy                                sql.NullString
		rejectionReason                                       sql.NullString
		approvedSnapshot                                      []byte
	)
	err := db.QueryRowxContext(r.Context(), `
		SELECT id, request_id, business_id, version, status,
		       estimated_duration_mins, validity_expires_at,
		       tax_disclosure_text, total_minor, currency, payment_disclosure, notes,
		       created_at, submitted_at, approved_by, approved_at,
		       rejected_by, rejected_at, rejection_reason, approved_snapshot
		FROM service_quotations WHERE id = $1
	`, quoteID).Scan(
		&id, &reqID, &bizID, &version, &status,
		&estimated, &validity,
		&taxDisclosure, &totalMinor, &currency, &paymentDisclosure, &notes,
		&createdAt, &submittedAt, &approvedBy, &approvedAt,
		&rejectedBy, &rejectedAt, &rejectionReason, &approvedSnapshot,
	)
	if err != nil {
		return nil, false
	}

	type linePayload struct {
		ID              string  `json:"id"`
		LineType        string  `json:"line_type"`
		Description     string  `json:"description"`
		Quantity        float64 `json:"quantity"`
		UnitAmountMinor int64   `json:"unit_amount_minor"`
		AmountMinor     int64   `json:"amount_minor"`
		IsOptional      bool    `json:"is_optional"`
		SortOrder       int     `json:"sort_order"`
	}
	rows, err := db.QueryxContext(r.Context(), `
		SELECT id::text, line_type, description, quantity, unit_amount_minor, amount_minor, is_optional, sort_order
		FROM service_quotation_items WHERE quotation_id = $1
		ORDER BY sort_order, id
	`, quoteID)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	lines := []linePayload{}
	for rows.Next() {
		var line linePayload
		if err := rows.Scan(&line.ID, &line.LineType, &line.Description, &line.Quantity,
			&line.UnitAmountMinor, &line.AmountMinor, &line.IsOptional, &line.SortOrder); err != nil {
			return nil, false
		}
		lines = append(lines, line)
	}

	payload := map[string]interface{}{
		"id":                      id,
		"request_id":              reqID,
		"business_id":             bizID,
		"version":                 version,
		"status":                  status,
		"estimated_duration_mins": nil,
		"validity_expires_at":     nil,
		"tax_disclosure_text":     taxDisclosure,
		"total_minor":             totalMinor,
		"currency":                currency,
		"payment_disclosure":      paymentDisclosure,
		"notes":                   notes,
		"lines":                   lines,
		"created_at":              createdAt.Format(time.RFC3339),
	}
	if estimated.Valid {
		payload["estimated_duration_mins"] = estimated.Int64
	}
	if validity.Valid {
		payload["validity_expires_at"] = validity.Time.Format(time.RFC3339)
	}
	if submittedAt.Valid {
		payload["submitted_at"] = submittedAt.Time.Format(time.RFC3339)
	}
	if approvedAt.Valid {
		payload["approved_at"] = approvedAt.Time.Format(time.RFC3339)
		payload["approved_by"] = approvedBy.String
	}
	if rejectedAt.Valid {
		payload["rejected_at"] = rejectedAt.Time.Format(time.RFC3339)
		payload["rejected_by"] = rejectedBy.String
		if rejectionReason.Valid {
			payload["rejection_reason"] = rejectionReason.String
		}
	}
	if len(approvedSnapshot) > 0 {
		var snap interface{}
		if json.Unmarshal(approvedSnapshot, &snap) == nil {
			payload["approved_snapshot"] = snap
		}
	}
	return payload, true
}

func writeQuotationJSON(w http.ResponseWriter, code int, db *database.DB, r *http.Request, quoteID string) {
	data, ok := buildQuotationPayload(r, db, quoteID)
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Quotation not found.")
		return
	}
	writeJSON(w, code, envelope{"data": data, "meta": map[string]string{"request_id": "quotation"}})
}

func replaceQuotationItems(ctx context.Context, tx *sqlx.Tx, quoteID string, lines []quotationLineInput) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM service_quotation_items WHERE quotation_id=$1`, quoteID); err != nil {
		return err
	}
	for i, line := range lines {
		amount := int64(line.Quantity*float64(line.UnitAmountMinor) + 0.5)
		sort := line.SortOrder
		if sort == 0 {
			sort = i + 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO service_quotation_items
				(quotation_id, line_type, description, quantity, unit_amount_minor, amount_minor, is_optional, sort_order)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		`, quoteID, line.LineType, strings.TrimSpace(line.Description), line.Quantity,
			line.UnitAmountMinor, amount, line.IsOptional, sort); err != nil {
			return err
		}
	}
	return nil
}

func applyQuotationHeader(ctx context.Context, tx *sqlx.Tx, quoteID string, in *quotationWriteInput, totalMinor int64, validity *time.Time) error {
	set := []string{"total_minor = $2", "updated_at = now()"}
	args := []interface{}{quoteID, totalMinor}
	idx := 3
	if in.EstimatedDurationMins != nil {
		set = append(set, "estimated_duration_mins = $"+itoa(idx))
		args = append(args, *in.EstimatedDurationMins)
		idx++
	}
	if in.TaxDisclosureText != nil {
		set = append(set, "tax_disclosure_text = $"+itoa(idx))
		args = append(args, *in.TaxDisclosureText)
		idx++
	}
	if in.Notes != nil {
		set = append(set, "notes = $"+itoa(idx))
		args = append(args, *in.Notes)
		idx++
	}
	if validity != nil {
		set = append(set, "validity_expires_at = $"+itoa(idx))
		args = append(args, *validity)
		idx++
	}
	query := `UPDATE service_quotations SET ` + strings.Join(set, ", ") + ` WHERE id = $1`
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}

func updateRequestStatusIfAllowed(ctx context.Context, tx *sqlx.Tx, reqID, actorID, to string) error {
	var current string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM service_requests WHERE id=$1 FOR UPDATE`, reqID).Scan(&current); err != nil {
		return err
	}
	if current == to || !validServiceRequestTransition(current, to) {
		return nil
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE service_requests SET status=$1, updated_at=now() WHERE id=$2`, to, reqID); err != nil {
		return err
	}
	var actor interface{}
	if actorID != "" {
		actor = actorID
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO service_request_events(request_id,status,actor_user_id,created_at) VALUES($1,$2,$3,now())`,
		reqID, to, actor)
	return err
}

func nextQuotationVersion(ctx context.Context, tx *sqlx.Tx, reqID string) (int, error) {
	var version int
	err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version),0)+1 FROM service_quotations WHERE request_id=$1`, reqID).Scan(&version)
	return version, err
}

func decodeQuotationInput(w http.ResponseWriter, r *http.Request) (*quotationWriteInput, bool) {
	var in quotationWriteInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid payload.")
		return nil, false
	}
	return &in, true
}

func quotationValidity(in *quotationWriteInput) *time.Time {
	if in.ValidityHours == nil {
		return nil
	}
	hours := *in.ValidityHours
	if hours < 1 || hours > 24*30 {
		return nil
	}
	t := time.Now().UTC().Add(time.Duration(hours) * time.Hour)
	return &t
}

// handleCreateServiceQuotation — merchant creates a quotation for a service request.
func handleCreateServiceQuotation(notifHub *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		reqID := r.PathValue("id")
		if reqID == "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Request ID required.")
			return
		}
		bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "manage")
		if !ok {
			return
		}
		var ownerID, reqBiz, reqStatus string
		if err := db.QueryRowxContext(r.Context(),
			`SELECT customer_user_id, business_id, status FROM service_requests WHERE id=$1 FOR UPDATE`,
			reqID).Scan(&ownerID, &reqBiz, &reqStatus); err != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Service request not found.")
			return
		}
		if reqBiz != bizID {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "This request belongs to another business.")
			return
		}
		if reqStatus == "cancelled" || reqStatus == "completed" {
			writeError(w, http.StatusConflict, "INVALID_STATE", "Cannot quote a cancelled or completed request.")
			return
		}

		in, ok := decodeQuotationInput(w, r)
		if !ok {
			return
		}
		totalMinor, msg := validateQuotationLines(in.Lines)
		if msg != "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
			return
		}
		if in.EstimatedDurationMins != nil && (*in.EstimatedDurationMins < 1 || *in.EstimatedDurationMins > 10080) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Estimated duration is out of range.")
			return
		}

		var quoteID string
		ctx := r.Context()
		err := db.Transaction(ctx, func(tx *sqlx.Tx) error {
			// One live draft/submitted quotation at a time; approved may be superseded by a new version.
			var liveCount int
			if err := tx.QueryRowContext(ctx, `
				SELECT COUNT(*) FROM service_quotations
				WHERE request_id=$1 AND status IN ('draft','submitted')
			`, reqID).Scan(&liveCount); err != nil {
				return err
			}
			if liveCount > 0 {
				return errors.New("live quotation exists")
			}
			// Supersede an approved quotation when a revised version is created.
			if _, err := tx.ExecContext(ctx, `
				UPDATE service_quotations SET status='superseded', updated_at=now()
				WHERE request_id=$1 AND status='approved'
			`, reqID); err != nil {
				return err
			}
			version, err := nextQuotationVersion(ctx, tx, reqID)
			if err != nil {
				return err
			}
			status := "draft"
			var submittedAt interface{}
			if in.Submit {
				status = "submitted"
				submittedAt = time.Now().UTC()
			}
			validity := quotationValidity(in)
			if err := tx.QueryRowContext(ctx, `
				INSERT INTO service_quotations (
					request_id, business_id, version, status,
					validity_expires_at, estimated_duration_mins,
					tax_disclosure_text, total_minor, payment_disclosure, notes,
					created_by, submitted_at
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
				RETURNING id
			`, reqID, bizID, version, status,
				validity, in.EstimatedDurationMins,
				strings.TrimSpace(defaultString(in.TaxDisclosureText, "")), totalMinor,
				quotationPaymentDisclosure, strings.TrimSpace(defaultString(in.Notes, "")),
				userID, submittedAt).Scan(&quoteID); err != nil {
				return err
			}
			if err := replaceQuotationItems(ctx, tx, quoteID, in.Lines); err != nil {
				return err
			}
			if in.Submit {
				return updateRequestStatusIfAllowed(ctx, tx, reqID, userID, "quotation_submitted")
			}
			return nil
		})
		if err != nil {
			if err.Error() == "live quotation exists" {
				writeError(w, http.StatusConflict, "ALREADY_EXISTS", "A draft or submitted quotation already exists for this request.")
				return
			}
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create quotation.")
			return
		}

		if notifHub != nil {
			notifHub.Publish(r.Context(), notifications.Event{
				Type:       "service_quotation.created",
				BusinessID: bizID,
				RequestID:  reqID,
				UserID:     ownerID,
				Title:      "Service quotation updated",
				Body:       "A quotation is available for your service request.",
				Payload: map[string]interface{}{
					"request_id":   reqID,
					"quotation_id": quoteID,
					"total_minor":  totalMinor,
				},
				SendFCM: in.Submit,
			})
		}
		writeQuotationJSON(w, http.StatusCreated, db, r, quoteID)
	}
}

func defaultString(p *string, fallback string) string {
	if p == nil {
		return fallback
	}
	return *p
}

// handleUpdateServiceQuotation — merchant edits a draft quotation only.
func handleUpdateServiceQuotation(_ *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		quoteID := r.PathValue("id")
		qID, reqID, bizID, status, isMerchant, ok := quotationAccess(r, db, userID, quoteID)
		if !ok {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this quotation.")
			return
		}
		if !isMerchant {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Only the professional can edit a quotation.")
			return
		}
		if status != "draft" {
			writeError(w, http.StatusConflict, "INVALID_STATE", "Only draft quotations can be edited.")
			return
		}
		_ = reqID
		_ = bizID
		in, ok := decodeQuotationInput(w, r)
		if !ok {
			return
		}
		totalMinor, msg := validateQuotationLines(in.Lines)
		if msg != "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
			return
		}
		validity := quotationValidity(in)
		ctx := r.Context()
		err := db.Transaction(ctx, func(tx *sqlx.Tx) error {
			if err := applyQuotationHeader(ctx, tx, qID, in, totalMinor, validity); err != nil {
				return err
			}
			return replaceQuotationItems(ctx, tx, qID, in.Lines)
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update quotation.")
			return
		}
		writeQuotationJSON(w, http.StatusOK, db, r, qID)
	}
}

// handleSubmitServiceQuotation — draft → submitted.
func handleSubmitServiceQuotation(notifHub *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		quoteID := r.PathValue("id")
		qID, reqID, bizID, status, isMerchant, ok := quotationAccess(r, db, userID, quoteID)
		if !ok {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this quotation.")
			return
		}
		if !isMerchant {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Only the professional can submit a quotation.")
			return
		}
		if status != "draft" {
			writeError(w, http.StatusConflict, "INVALID_STATE", "Only draft quotations can be submitted.")
			return
		}
		var ownerID string
		_ = db.QueryRowxContext(r.Context(), `SELECT customer_user_id FROM service_requests WHERE id=$1`, reqID).Scan(&ownerID)

		ctx := r.Context()
		err := db.Transaction(ctx, func(tx *sqlx.Tx) error {
			result, err := tx.ExecContext(ctx, `
				UPDATE service_quotations
				SET status='submitted', submitted_at=COALESCE(submitted_at, now()), updated_at=now()
				WHERE id=$1 AND status='draft'
			`, qID)
			if err != nil {
				return err
			}
			if n, _ := result.RowsAffected(); n != 1 {
				return errors.New("not draft")
			}
			return updateRequestStatusIfAllowed(ctx, tx, reqID, userID, "quotation_submitted")
		})
		if err != nil {
			writeError(w, http.StatusConflict, "INVALID_STATE", "Quotation could not be submitted from its current state.")
			return
		}
		if notifHub != nil {
			notifHub.Publish(r.Context(), notifications.Event{
				Type:       "service_quotation.submitted",
				BusinessID: bizID,
				RequestID:  reqID,
				UserID:     ownerID,
				Title:      "Quotation submitted",
				Body:       "Your professional submitted a quotation for approval.",
				Payload:    map[string]interface{}{"request_id": reqID, "quotation_id": qID},
				SendFCM:    true,
			})
		}
		writeQuotationJSON(w, http.StatusOK, db, r, qID)
	}
}

// handleApproveServiceQuotation — customer approves a submitted quotation.
func handleApproveServiceQuotation(notifHub *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		quoteID := r.PathValue("id")
		qID, reqID, bizID, status, isMerchant, ok := quotationAccess(r, db, userID, quoteID)
		if !ok {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this quotation.")
			return
		}
		if isMerchant {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Only the customer can approve a quotation.")
			return
		}
		if status != "submitted" {
			writeError(w, http.StatusConflict, "INVALID_STATE", "Only submitted quotations can be approved.")
			return
		}

		ctx := r.Context()
		err := db.Transaction(ctx, func(tx *sqlx.Tx) error {
			// Idempotent approve: lock header, re-check status.
			var cur string
			if err := tx.QueryRowContext(ctx,
				`SELECT status FROM service_quotations WHERE id=$1 FOR UPDATE`, qID).Scan(&cur); err != nil {
				return err
			}
			if cur == "approved" {
				return nil
			}
			if cur != "submitted" {
				return errors.New("not submitted")
			}
			// Snapshot lines for immutable post-approval comparison.
			var snapshot []byte
			if err := tx.QueryRowContext(ctx, `
				SELECT COALESCE(jsonb_agg(jsonb_build_object(
					'line_type', i.line_type,
					'description', i.description,
					'quantity', i.quantity,
					'unit_amount_minor', i.unit_amount_minor,
					'amount_minor', i.amount_minor,
					'is_optional', i.is_optional
				) ORDER BY i.sort_order, i.id) FILTER (WHERE i.id IS NOT NULL), '[]'::jsonb)::text
				FROM service_quotation_items i WHERE i.quotation_id=$1
			`, qID).Scan(&snapshot); err != nil {
				return err
			}
			result, err := tx.ExecContext(ctx, `
				UPDATE service_quotations
				SET status='approved', approved_by=$2, approved_at=now(),
				    approved_snapshot=$3::jsonb, updated_at=now()
				WHERE id=$1 AND status='submitted'
			`, qID, userID, string(snapshot))
			if err != nil {
				return err
			}
			if n, _ := result.RowsAffected(); n != 1 {
				return errors.New("not submitted")
			}
			// No payment intent, no settlement obligation (Task 11).
			return updateRequestStatusIfAllowed(ctx, tx, reqID, userID, "quotation_approved")
		})
		if err != nil {
			if err.Error() == "not submitted" {
				writeError(w, http.StatusConflict, "INVALID_STATE", "This quotation is not awaiting approval.")
				return
			}
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to approve quotation.")
			return
		}
		if notifHub != nil {
			notifHub.Publish(r.Context(), notifications.Event{
				Type:       "service_quotation.approved",
				BusinessID: bizID,
				RequestID:  reqID,
				Title:      "Quotation approved",
				Body:       "The customer approved your quotation. Pay directly to the professional at completion.",
				Payload:    map[string]interface{}{"request_id": reqID, "quotation_id": qID},
				SendFCM:    false, // merchant receives via SSE; keep intermediate noise low
				FCMChannel: "merchant_operations",
			})
		}
		writeQuotationJSON(w, http.StatusOK, db, r, qID)
	}
}

// handleRejectServiceQuotation — customer rejects a submitted quotation.
func handleRejectServiceQuotation(notifHub *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		quoteID := r.PathValue("id")
		qID, reqID, bizID, status, isMerchant, ok := quotationAccess(r, db, userID, quoteID)
		if !ok {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this quotation.")
			return
		}
		if isMerchant {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Only the customer can reject a quotation.")
			return
		}
		if status != "submitted" {
			writeError(w, http.StatusConflict, "INVALID_STATE", "Only submitted quotations can be rejected.")
			return
		}
		var body struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body)
		reason := strings.TrimSpace(body.Reason)
		if len(reason) > 500 {
			reason = reason[:500]
		}

		ctx := r.Context()
		err := db.Transaction(ctx, func(tx *sqlx.Tx) error {
			result, err := tx.ExecContext(ctx, `
				UPDATE service_quotations
				SET status='rejected', rejected_by=$2, rejected_at=now(),
				    rejection_reason=$3, updated_at=now()
				WHERE id=$1 AND status='submitted'
			`, qID, userID, reason)
			if err != nil {
				return err
			}
			if n, _ := result.RowsAffected(); n != 1 {
				return errors.New("not submitted")
			}
			return updateRequestStatusIfAllowed(ctx, tx, reqID, userID, "quotation_rejected")
		})
		if err != nil {
			writeError(w, http.StatusConflict, "INVALID_STATE", "This quotation is not awaiting a decision.")
			return
		}
		if notifHub != nil {
			notifHub.Publish(r.Context(), notifications.Event{
				Type:       "service_quotation.rejected",
				BusinessID: bizID,
				RequestID:  reqID,
				Title:      "Quotation rejected",
				Body:       "The customer rejected the quotation. You may submit a revised version.",
				Payload:    map[string]interface{}{"request_id": reqID, "quotation_id": qID, "reason": reason},
			})
		}
		writeQuotationJSON(w, http.StatusOK, db, r, qID)
	}
}

// handleListRequestQuotations — customer or merchant lists versions for a request.
func handleListRequestQuotations(_ *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		reqID := r.PathValue("id")
		_, _, _, isMerchant, ok := requestAccess(r, db, userID, reqID)
		if !ok {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this service request.")
			return
		}
		_ = isMerchant
		rows, err := db.QueryxContext(r.Context(), `
			SELECT id FROM service_quotations
			WHERE request_id = $1
			ORDER BY version DESC
		`, reqID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load quotations.")
			return
		}
		defer rows.Close()
		ids := []string{}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read quotations.")
				return
			}
			ids = append(ids, id)
		}
		items := make([]map[string]interface{}, 0, len(ids))
		for _, id := range ids {
			if payload, ok := buildQuotationPayload(r, db, id); ok {
				items = append(items, payload)
			}
		}
		writeJSON(w, http.StatusOK, envelope{
			"data": items,
			"meta": map[string]interface{}{"request_id": "list-request-quotations", "count": len(items)},
		})
	}
}

// handleMerchantListQuotations — merchant quotations across their businesses.
func handleMerchantListQuotations(_ *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "view")
		if !ok {
			return
		}
		statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
		query := `
			SELECT id FROM service_quotations
			WHERE business_id = $1
		`
		args := []interface{}{bizID}
		if statusFilter != "" {
			query += ` AND status = $2`
			args = append(args, statusFilter)
		}
		query += ` ORDER BY created_at DESC LIMIT 100`
		rows, err := db.QueryxContext(r.Context(), query, args...)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load quotations.")
			return
		}
		defer rows.Close()
		ids := []string{}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read quotations.")
				return
			}
			ids = append(ids, id)
		}
		items := make([]map[string]interface{}, 0, len(ids))
		for _, id := range ids {
			if payload, ok := buildQuotationPayload(r, db, id); ok {
				items = append(items, payload)
			}
		}
		writeJSON(w, http.StatusOK, envelope{
			"data": items,
			"meta": map[string]interface{}{"request_id": "merchant-quotations", "count": len(items)},
		})
	}
}
