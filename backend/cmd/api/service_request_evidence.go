package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jmoiron/sqlx"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/pkg/database"
)

const (
	maxCompletionEvidenceURLs  = 6
	maxCompletionEvidenceChars = 500
)

var (
	errEvidenceStatus = errors.New("evidence status not allowed")
	errAssignStatus   = errors.New("assign status not allowed")
)

// validateEvidenceURLs enforces a bounded list of HTTPS media URLs.
func validateEvidenceURLs(urls []string) ([]string, string) {
	if len(urls) == 0 || len(urls) > maxCompletionEvidenceURLs {
		return nil, "Attach between 1 and 6 evidence photos."
	}
	cleaned := make([]string, 0, len(urls))
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u == "" || len(u) > maxCompletionEvidenceChars || !strings.HasPrefix(u, "https://") {
			return nil, "Evidence photos must be valid https image URLs."
		}
		cleaned = append(cleaned, u)
	}
	return cleaned, ""
}

// merchantRequestMemberScope resolves the business for a merchant request
// action with the same access rules as status updates: any active member or
// the owner, with an optional business_id query override for branch switchers.
func merchantRequestMemberScope(w http.ResponseWriter, r *http.Request, db *database.DB, userID string) (string, bool) {
	bizID, _, err := resolveMerchantBusiness(r.Context(), db, userID, r.URL.Query().Get("business_id"))
	if err != nil {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this business.")
		return "", false
	}
	return bizID, true
}

// handleUploadCompletionEvidence stores or replaces completion evidence for a
// merchant-managed service request. The array is replaced atomically and only
// while work is in progress or already completed.
func handleUploadCompletionEvidence(_ *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		reqID := r.PathValue("id")
		if reqID == "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Request ID required.")
			return
		}
		bizID, ok := merchantRequestMemberScope(w, r, db, userID)
		if !ok {
			return
		}
		var body struct {
			URLs []string `json:"urls"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid payload.")
			return
		}
		urls, msg := validateEvidenceURLs(body.URLs)
		if msg != "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
			return
		}
		encoded, err := json.Marshal(urls)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to store evidence.")
			return
		}

		var status string
		err = db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
			if err := tx.QueryRowContext(r.Context(),
				`SELECT status FROM service_requests WHERE id=$1 AND business_id=$2 FOR UPDATE`,
				reqID, bizID).Scan(&status); err != nil {
				return err
			}
			if status != "in_progress" && status != "completed" {
				return errEvidenceStatus
			}
			_, err := tx.ExecContext(r.Context(), `
				UPDATE service_requests
				SET completion_evidence_urls = $1::jsonb, updated_at = now()
				WHERE id = $2 AND business_id = $3
			`, string(encoded), reqID, bizID)
			return err
		})
		if errors.Is(err, errEvidenceStatus) {
			writeError(w, http.StatusConflict, "INVALID_STATE",
				"Completion evidence can only be recorded while work is in progress or completed.")
			return
		}
		if err != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Service request not found.")
			return
		}

		writeJSON(w, http.StatusOK, envelope{
			"data": map[string]interface{}{
				"id":                       reqID,
				"status":                   status,
				"completion_evidence_urls": urls,
			},
			"meta": map[string]string{"request_id": "completion-evidence"},
		})
	}
}

// handleAssignServiceTechnician assigns (or reassigns) the business owner or
// an active team member as the responsible technician for a service request.
func handleAssignServiceTechnician(_ *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		reqID := r.PathValue("id")
		if reqID == "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Request ID required.")
			return
		}
		bizID, ok := merchantRequestMemberScope(w, r, db, userID)
		if !ok {
			return
		}
		var body struct {
			MemberID string `json:"member_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid payload.")
			return
		}
		memberID := strings.TrimSpace(body.MemberID)
		if memberID == "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "member_id is required.")
			return
		}

		var isAssignable bool
		if err := db.QueryRowContext(r.Context(), `
			SELECT EXISTS(
				SELECT 1 FROM businesses WHERE id = $1 AND owner_user_id = $2
				UNION ALL
				SELECT 1 FROM business_members WHERE business_id = $1 AND user_id = $2 AND status = 'active'
			)
		`, bizID, memberID).Scan(&isAssignable); err != nil || !isAssignable {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR",
				"Choose an owner or active team member of this business.")
			return
		}

		var status string
		err := db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
			if err := tx.QueryRowContext(r.Context(),
				`SELECT status FROM service_requests WHERE id=$1 AND business_id=$2 FOR UPDATE`,
				reqID, bizID).Scan(&status); err != nil {
				return err
			}
			if status == "cancelled" || status == "declined" || status == "rejected" {
				return errAssignStatus
			}
			_, err := tx.ExecContext(r.Context(), `
				UPDATE service_requests SET assigned_member_id = $1, updated_at = now()
				WHERE id = $2 AND business_id = $3
			`, memberID, reqID, bizID)
			return err
		})
		if errors.Is(err, errAssignStatus) {
			writeError(w, http.StatusConflict, "INVALID_STATE",
				"Cannot assign a technician to a closed request.")
			return
		}
		if err != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Service request not found.")
			return
		}

		var name, phone string
		_ = db.QueryRowContext(r.Context(),
			`SELECT COALESCE(NULLIF(display_name,''), 'Team member'), phone_e164 FROM users WHERE id=$1`,
			memberID).Scan(&name, &phone)

		writeJSON(w, http.StatusOK, envelope{
			"data": map[string]interface{}{
				"id":                   reqID,
				"assigned_member_id":   memberID,
				"assigned_member_name": name,
				"assigned_member_phone": phone,
			},
			"meta": map[string]string{"request_id": "assign-technician"},
		})
	}
}

// handleUnassignServiceTechnician clears the assigned technician.
func handleUnassignServiceTechnician(_ *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		reqID := r.PathValue("id")
		if reqID == "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Request ID required.")
			return
		}
		bizID, ok := merchantRequestMemberScope(w, r, db, userID)
		if !ok {
			return
		}
		result, err := db.ExecContext(r.Context(), `
			UPDATE service_requests SET assigned_member_id = NULL, updated_at = now()
			WHERE id = $1 AND business_id = $2 AND assigned_member_id IS NOT NULL
		`, reqID, bizID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update assignment.")
			return
		}
		if n, _ := result.RowsAffected(); n == 0 {
			var exists bool
			_ = db.QueryRowContext(r.Context(),
				`SELECT EXISTS(SELECT 1 FROM service_requests WHERE id=$1 AND business_id=$2)`,
				reqID, bizID).Scan(&exists)
			if !exists {
				writeError(w, http.StatusNotFound, "NOT_FOUND", "Service request not found.")
				return
			}
		}
		writeJSON(w, http.StatusOK, envelope{
			"data": map[string]interface{}{
				"id":                 reqID,
				"assigned_member_id": nil,
			},
			"meta": map[string]string{"request_id": "unassign-technician"},
		})
	}
}
