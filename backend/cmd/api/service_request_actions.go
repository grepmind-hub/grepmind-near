package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/pkg/database"
)

// handleCustomerRescheduleRequest lets the customer who owns a request propose
// a new appointment time (slot swap for slot bookings, requested_for update
// for free-form requests). The request lands in `rescheduled` until the
// merchant accepts (rescheduled -> scheduled) or declines (-> cancelled).
func handleCustomerRescheduleRequest(hub *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		requestID := r.PathValue("id")
		if _, err := uuid.Parse(requestID); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "A valid request ID is required.")
			return
		}
		var body struct {
			SlotID       *string `json:"slot_id"`
			RequestedFor *string `json:"requested_for"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "A replacement time is required.")
			return
		}
		if body.SlotID == nil && body.RequestedFor == nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Provide a new slot or appointment time.")
			return
		}

		tx, err := db.BeginTxx(r.Context(), nil)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to reschedule this request.")
			return
		}
		defer tx.Rollback()

		var ownerID, businessID, currentStatus string
		var currentSlotID *string
		err = tx.QueryRowxContext(r.Context(), `
			SELECT customer_user_id, business_id, status, slot_id
			FROM service_requests WHERE id=$1 FOR UPDATE
		`, requestID).Scan(&ownerID, &businessID, &currentStatus, &currentSlotID)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Service request not found.")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load service request.")
			return
		}
		if ownerID != userID {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this service request.")
			return
		}
		switch currentStatus {
		case "requested", "accepted", "scheduled":
		default:
			writeError(w, http.StatusConflict, "INVALID_STATE", "This request can no longer be rescheduled.")
			return
		}

		var newSlotID *string
		var newRequestedFor time.Time

		if body.SlotID != nil {
			slotID, err := uuid.Parse(*body.SlotID)
			if err != nil {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "A valid replacement slot is required.")
				return
			}
			if currentSlotID != nil && *currentSlotID == slotID.String() {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Choose a different appointment slot.")
				return
			}
			type lockedSlot struct {
				ID       string    `db:"id"`
				StartsAt time.Time `db:"starts_at"`
				EndsAt   time.Time `db:"ends_at"`
				Capacity int       `db:"capacity"`
				Booked   int       `db:"booked_count"`
				Status   string    `db:"status"`
			}
			lockedSlots := make(map[string]lockedSlot, 2)
			var slotRows interface {
				Next() bool
				StructScan(dest interface{}) error
				Err() error
				Close() error
			}
			if currentSlotID == nil {
				rows, qErr := tx.QueryxContext(r.Context(), `
					SELECT id,starts_at,ends_at,capacity,booked_count,status
					FROM availability_slots WHERE id=$1 AND business_id=$2 FOR UPDATE
				`, slotID.String(), businessID)
				if qErr != nil {
					writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to lock appointment slots.")
					return
				}
				slotRows = rows
			} else {
				// Lock both slots in UUID order to avoid deadlocks.
				rows, qErr := tx.QueryxContext(r.Context(), `
					SELECT id,starts_at,ends_at,capacity,booked_count,status
					FROM availability_slots
					WHERE business_id=$1 AND id IN ($2,$3)
					ORDER BY id
					FOR UPDATE
				`, businessID, slotID.String(), *currentSlotID)
				if qErr != nil {
					writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to lock appointment slots.")
					return
				}
				slotRows = rows
			}
			for slotRows.Next() {
				var row lockedSlot
				if err := slotRows.StructScan(&row); err != nil {
					_ = slotRows.Close()
					writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load appointment slots.")
					return
				}
				lockedSlots[row.ID] = row
			}
			if err := slotRows.Err(); err != nil {
				_ = slotRows.Close()
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load appointment slots.")
				return
			}
			_ = slotRows.Close()
			replacement, exists := lockedSlots[slotID.String()]
			if !exists {
				writeError(w, http.StatusNotFound, "NOT_FOUND", "Replacement appointment slot not found.")
				return
			}
			if currentSlotID != nil {
				if _, exists := lockedSlots[*currentSlotID]; !exists {
					writeError(w, http.StatusConflict, "INVALID_STATE", "The current appointment reservation is inconsistent; refresh before rescheduling.")
					return
				}
			}
			if replacement.Status != "open" || replacement.Booked >= replacement.Capacity ||
				!replacement.StartsAt.After(time.Now().UTC()) || !replacement.EndsAt.After(replacement.StartsAt) {
				writeError(w, http.StatusConflict, "SLOT_UNAVAILABLE", "The replacement appointment slot is no longer available.")
				return
			}
			var timeZone string
			if err := tx.GetContext(r.Context(), &timeZone, `SELECT time_zone FROM businesses WHERE id=$1`, businessID); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Business time zone is invalid.")
				return
			}
			var closedDate bool
			if err := tx.GetContext(r.Context(), &closedDate, `
				SELECT EXISTS (
					SELECT 1 FROM business_availability_exceptions e
					WHERE e.business_id=$1 AND e.local_date=($2 AT TIME ZONE $3)::date AND e.is_closed=true
				)
			`, businessID, replacement.StartsAt, timeZone); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to validate replacement appointment date.")
				return
			}
			if closedDate {
				writeError(w, http.StatusConflict, "SLOT_UNAVAILABLE", "The replacement appointment date is closed.")
				return
			}
			result, err := tx.ExecContext(r.Context(), `
				UPDATE availability_slots
				SET booked_count=booked_count+1,updated_at=now()
				WHERE id=$1 AND business_id=$2 AND status='open' AND booked_count<capacity
			`, slotID.String(), businessID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to reserve replacement appointment slot.")
				return
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				writeError(w, http.StatusConflict, "SLOT_UNAVAILABLE", "The replacement appointment slot is no longer available.")
				return
			}
			if currentSlotID != nil {
				result, err = tx.ExecContext(r.Context(), `
					UPDATE availability_slots SET booked_count=booked_count-1,updated_at=now()
					WHERE id=$1 AND business_id=$2 AND booked_count>0
				`, *currentSlotID, businessID)
				if err != nil {
					writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to release the previous appointment slot.")
					return
				}
				if affected, _ := result.RowsAffected(); affected != 1 {
					writeError(w, http.StatusConflict, "INVALID_STATE", "The current appointment reservation is inconsistent; refresh before rescheduling.")
					return
				}
			}
			idStr := slotID.String()
			newSlotID = &idStr
			newRequestedFor = replacement.StartsAt
		} else {
			if currentSlotID != nil {
				writeError(w, http.StatusConflict, "INVALID_STATE", "Choose a new available time slot for this booking.")
				return
			}
			parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*body.RequestedFor))
			if err != nil {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "A valid replacement time is required.")
				return
			}
			if !parsed.After(time.Now().UTC().Add(-time.Minute)) {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Choose a future appointment time.")
				return
			}
			newRequestedFor = parsed.UTC()
		}

		if newSlotID != nil {
			if _, err := tx.ExecContext(r.Context(), `
				UPDATE service_requests SET slot_id=$1, requested_for=$2, status='rescheduled', updated_at=now()
				WHERE id=$3
			`, *newSlotID, newRequestedFor, requestID); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update the appointment time.")
				return
			}
		} else {
			if _, err := tx.ExecContext(r.Context(), `
				UPDATE service_requests SET requested_for=$1, status='rescheduled', updated_at=now()
				WHERE id=$2
			`, newRequestedFor, requestID); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update the appointment time.")
				return
			}
		}
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO service_request_events (request_id, status, actor_user_id, created_at)
			VALUES ($1, 'rescheduled', $2, now())
		`, requestID, userID); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to record the reschedule.")
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save the new appointment time.")
			return
		}

		if hub != nil {
			hub.Publish(r.Context(), notifications.Event{
				Type: "service_request.reschedule_requested", BusinessID: businessID, RequestID: requestID,
				Title: "Customer requested a new appointment time",
				Body:  "The customer proposed a different appointment time. Review and confirm or decline it.",
				Payload: map[string]interface{}{
					"request_id": requestID, "business_id": businessID,
					"requested_for": newRequestedFor, "status": "rescheduled",
				},
			})
		}
		writeJSON(w, http.StatusOK, envelope{"data": map[string]interface{}{
			"id": requestID, "status": "rescheduled",
			"slot_id": newSlotID, "requested_for": newRequestedFor,
		}})
	}
}

// handleCreateServiceRequestReview records a one-time 1–5 star review after the
// customer's request reaches `completed`.
func handleCreateServiceRequestReview(_ *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		requestID := r.PathValue("id")
		if _, err := uuid.Parse(requestID); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "A valid request ID is required.")
			return
		}
		var body struct {
			Rating  int    `json:"rating"`
			Comment string `json:"comment"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "A valid review is required.")
			return
		}
		if body.Rating < 1 || body.Rating > 5 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Rating must be between 1 and 5.")
			return
		}
		body.Comment = strings.TrimSpace(body.Comment)
		if len(body.Comment) > 1000 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Comment must be 1000 characters or fewer.")
			return
		}

		var ownerID, businessID, status string
		if err := db.QueryRowxContext(r.Context(), `
			SELECT customer_user_id, business_id, status FROM service_requests WHERE id=$1
		`, requestID).Scan(&ownerID, &businessID, &status); err != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Service request not found.")
			return
		}
		if ownerID != userID {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this service request.")
			return
		}
		if status != "completed" {
			writeError(w, http.StatusConflict, "INVALID_STATE", "Reviews are available after the service is completed.")
			return
		}

		var reviewID string
		err := db.QueryRowxContext(r.Context(), `
			INSERT INTO service_request_reviews (request_id, business_id, customer_user_id, rating, comment)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (request_id) DO NOTHING
			RETURNING id
		`, requestID, businessID, userID, body.Rating, body.Comment).Scan(&reviewID)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusConflict, "ALREADY_REVIEWED", "You have already reviewed this request.")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save the review.")
			return
		}
		writeJSON(w, http.StatusCreated, envelope{"data": map[string]interface{}{
			"id": reviewID, "request_id": requestID, "business_id": businessIdOrNil(businessID),
			"rating": body.Rating, "comment": body.Comment,
		}})
	}
}

// handleListBusinessReviews returns the public review list for a business.
// Customer identities are never exposed.
func handleListBusinessReviews(_ *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		bizID := r.PathValue("id")
		if _, err := uuid.Parse(bizID); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "A valid business ID is required.")
			return
		}
		rows, err := db.QueryxContext(r.Context(), `
			SELECT rating, comment, created_at
			FROM service_request_reviews
			WHERE business_id = $1
			ORDER BY created_at DESC
			LIMIT 50
		`, bizID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load reviews.")
			return
		}
		defer rows.Close()
		type reviewItem struct {
			Rating    int       `json:"rating"`
			Comment   string    `json:"comment"`
			CreatedAt time.Time `json:"created_at"`
		}
		items := make([]reviewItem, 0, 16)
		var ratingSum int
		for rows.Next() {
			var item reviewItem
			if err := rows.Scan(&item.Rating, &item.Comment, &item.CreatedAt); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read reviews.")
				return
			}
			ratingSum += item.Rating
			items = append(items, item)
		}
		average := 0.0
		if len(items) > 0 {
			average = float64(ratingSum) / float64(len(items))
		}
		writeJSON(w, http.StatusOK, envelope{
			"data": items,
			"meta": map[string]interface{}{
				"request_id":    "business-reviews",
				"count":         len(items),
				"average_rating": average,
			},
		})
	}
}

// handleServiceRequestSupport files a support report for a service request and,
// when dispute=true, moves an in-progress/completed request into `disputed`.
func handleServiceRequestSupport(hub *notifications.Hub) authedHandler {
	return func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		requestID := r.PathValue("id")
		if _, err := uuid.Parse(requestID); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "A valid request ID is required.")
			return
		}
		var body struct {
			Reason  string `json:"reason"`
			Dispute bool   `json:"dispute"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "A valid reason is required.")
			return
		}
		body.Reason = strings.TrimSpace(body.Reason)
		if len(body.Reason) < 5 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Describe the issue in at least 5 characters.")
			return
		}
		if len(body.Reason) > 1000 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Reason must be 1000 characters or fewer.")
			return
		}

		tx, err := db.BeginTxx(r.Context(), nil)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to file the report.")
			return
		}
		defer tx.Rollback()

		var ownerID, businessID, status string
		if err := tx.QueryRowxContext(r.Context(), `
			SELECT customer_user_id, business_id, status FROM service_requests WHERE id=$1 FOR UPDATE
		`, requestID).Scan(&ownerID, &businessID, &status); err != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Service request not found.")
			return
		}
		if ownerID != userID {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this service request.")
			return
		}

		newStatus := status
		if body.Dispute {
			switch status {
			case "in_progress", "completed":
			default:
				writeError(w, http.StatusConflict, "INVALID_STATE", "Only an in-progress or completed service can be disputed.")
				return
			}
			if _, err := tx.ExecContext(r.Context(), `
				UPDATE service_requests
				SET status='disputed', disputed_at=COALESCE(disputed_at, now()), dispute_reason=$2, updated_at=now()
				WHERE id=$1
			`, requestID, body.Reason); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to record the dispute.")
				return
			}
			if _, err := tx.ExecContext(r.Context(), `
				INSERT INTO service_request_events (request_id, status, actor_user_id, created_at)
				VALUES ($1, 'disputed', $2, now())
			`, requestID, userID); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to record the dispute.")
				return
			}
			newStatus = "disputed"
		}

		var reportID string
		if err := tx.QueryRowxContext(r.Context(), `
			INSERT INTO reports (reporter_user_id, target_type, target_id, reason)
			VALUES ($1, 'service_request', $2, $3)
			RETURNING id
		`, userID, requestID, body.Reason).Scan(&reportID); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to file the report.")
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to file the report.")
			return
		}

		if hub != nil {
			if body.Dispute {
				hub.Publish(r.Context(), notifications.Event{
					Type: "service_request.disputed", BusinessID: businessID, RequestID: requestID,
					Title: "Customer raised a dispute",
					Body:  "The customer disputed this service. Review the request and respond.",
					Payload: map[string]interface{}{
						"request_id": requestID, "business_id": businessID, "status": "disputed",
					},
				})
			}
		}
		writeJSON(w, http.StatusCreated, envelope{"data": map[string]interface{}{
			"id": requestID, "status": newStatus, "report_id": reportID, "dispute": body.Dispute,
		}})
	}
}

func businessIdOrNil(id string) interface{} {
	if id == "" {
		return nil
	}
	return id
}
