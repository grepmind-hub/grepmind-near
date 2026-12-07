package healthcare

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// CreateAppointment books a healthcare consultation slot inside a transaction
// with FOR UPDATE locking, duplicate-booking protection, and zero payment intents.
func (s *Service) CreateAppointment(w http.ResponseWriter, r *http.Request, userID string) {
	var req struct {
		DoctorID         string `json:"doctor_id"`
		LocationID       string `json:"location_id"`
		SlotID           string `json:"slot_id"`
		PatientName      string `json:"patient_name"`
		PatientAgeGroup  string `json:"patient_age_group"`
		PatientGender    string `json:"patient_gender"`
		VisitReason      string `json:"visit_reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid appointment request payload.")
		return
	}
	req.DoctorID = strings.TrimSpace(req.DoctorID)
	req.LocationID = strings.TrimSpace(req.LocationID)
	req.SlotID = strings.TrimSpace(req.SlotID)
	req.PatientName = strings.TrimSpace(req.PatientName)
	req.VisitReason = strings.TrimSpace(req.VisitReason)
	if req.DoctorID == "" || req.LocationID == "" || req.SlotID == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "doctor_id, location_id, and slot_id are required.")
		return
	}
	if len(req.PatientName) > 120 || len(req.VisitReason) > 200 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Patient name or visit reason exceeds maximum length.")
		return
	}

	var businessID, bizName, tz, docName string
	var feeMinor int
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT dl.business_id, b.name, b.time_zone, dp.full_name, dl.consultation_fee_minor
		FROM doctor_locations dl
		JOIN doctor_profiles dp ON dp.id = dl.doctor_id
		JOIN businesses b ON b.id = dl.business_id
		WHERE dl.id = $1 AND dl.doctor_id = $2
		  AND dl.association_status = 'approved' AND dl.is_active = true
		  AND dp.is_public_approved = true AND dp.verification_status = 'verified'
		  AND dp.operational_status = 'active' AND b.status = 'approved'
	`, req.LocationID, req.DoctorID).Scan(&businessID, &bizName, &tz, &docName, &feeMinor)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Verified doctor consultation location is unavailable.")
		return
	}

	var slotStarts time.Time
	var requestID string
	txErr := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		var ends time.Time
		var capacity, booked int
		var slotStatus, bookingMode string
		if err := tx.QueryRowxContext(r.Context(), `
			SELECT starts_at, ends_at, capacity, booked_count, status, booking_mode
			FROM availability_slots
			WHERE id = $1 AND doctor_location_id = $2 AND business_id = $3
			FOR UPDATE
		`, req.SlotID, req.LocationID, businessID).Scan(&slotStarts, &ends, &capacity, &booked, &slotStatus, &bookingMode); err != nil {
			return err
		}
		if slotStatus != "open" || bookingMode == "walk_in_only" {
			return errSlotClosed
		}
		if slotStarts.Before(time.Now()) {
			return errSlotExpired
		}
		if booked >= capacity {
			return errSlotFull
		}
		var closedByException bool
		if err := tx.QueryRowxContext(r.Context(), `
			SELECT EXISTS (
				SELECT 1 FROM doctor_schedule_exceptions ex
				WHERE ex.doctor_id = $1
				  AND (ex.doctor_location_id IS NULL OR ex.doctor_location_id = $2)
				  AND ex.local_date = ($3::timestamptz AT TIME ZONE $4)::date
				  AND ex.exception_type IN ('holiday', 'doctor_unavailable', 'cancelled_session')
			)
		`, req.DoctorID, req.LocationID, slotStarts, tz).Scan(&closedByException); err != nil {
			return err
		}
		if closedByException {
			return errSlotClosed
		}

		res, err := tx.ExecContext(r.Context(), `
			UPDATE availability_slots
			SET booked_count = booked_count + 1, updated_at = now()
			WHERE id = $1 AND status = 'open' AND booked_count < capacity
		`, req.SlotID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errSlotFull
		}

		requestID = uuid.NewString()
		_, err = tx.ExecContext(r.Context(), `
			INSERT INTO service_requests (
				id, customer_user_id, business_id, slot_id, doctor_id, doctor_location_id,
				booking_channel, patient_name, patient_age_group, patient_gender, visit_reason,
				consultation_fee_minor, description, requested_for, status
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				'appointment', NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''),
				$11, NULLIF($10, ''), $12, 'requested'
			)
		`, requestID, userID, businessID, req.SlotID, req.DoctorID, req.LocationID,
			req.PatientName, strings.TrimSpace(req.PatientAgeGroup), strings.TrimSpace(req.PatientGender), req.VisitReason,
			feeMinor, slotStarts)
		if err != nil {
			return err
		}

		_, err = tx.ExecContext(r.Context(), `
			INSERT INTO service_request_events (request_id, status, actor_user_id)
			VALUES ($1, 'requested', $2)
		`, requestID, userID)
		return err
	})

	if txErr != nil {
		if isUniqueViolation(txErr) {
			writeError(w, http.StatusConflict, "DUPLICATE_BOOKING", "You already have an active appointment for this slot.")
			return
		}
		switch txErr {
		case sql.ErrNoRows:
			writeError(w, http.StatusNotFound, "SLOT_NOT_FOUND", "Selected time slot was not found.")
		case errSlotFull:
			writeError(w, http.StatusConflict, "SLOT_FULL", "This time slot is already full.")
		case errSlotClosed:
			writeError(w, http.StatusConflict, "SLOT_UNAVAILABLE", "This consultation slot is unavailable.")
		case errSlotExpired:
			writeError(w, http.StatusBadRequest, "SLOT_EXPIRED", "Selected time slot is in the past.")
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create appointment.")
		}
		return
	}

	loc := loadLocation(tz)
	whenLabel := slotStarts.In(loc).Format("Mon 2 Jan, 3:04 PM")
	s.publishAppointmentEvent(r.Context(), "appointment.requested", requestID, userID, businessID, docName, bizName, whenLabel, "requested")

	writeJSON(w, http.StatusCreated, map[string]any{
		"data": map[string]any{
			"id":                     requestID,
			"status":                 "requested",
			"doctor_id":              req.DoctorID,
			"doctor_name":            docName,
			"location_id":            req.LocationID,
			"business_id":            businessID,
			"business_name":          bizName,
			"requested_for":          slotStarts.UTC(),
			"local_date_label":       whenLabel,
			"consultation_fee_minor": feeMinor,
			"pay_at_location":        true,
			"payment_notice":         "No online payment required.",
		},
	})
}

// ListCustomerAppointments returns the authenticated customer's healthcare appointments.
func (s *Service) ListCustomerAppointments(w http.ResponseWriter, r *http.Request, userID string) {
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT
			sr.id, sr.status, sr.booking_channel, sr.queue_token_number,
			sr.requested_for, sr.consultation_fee_minor, sr.created_at,
			COALESCE(sr.patient_name, ''), COALESCE(sr.visit_reason, ''),
			dp.id AS doctor_id, dp.full_name AS doctor_name, dp.qualifications,
			sp.name_en AS specialization_name_en,
			dl.id AS location_id, dl.location_type,
			b.id AS business_id, b.name AS business_name, b.locality, b.city, b.time_zone
		FROM service_requests sr
		JOIN doctor_profiles dp ON dp.id = sr.doctor_id
		JOIN specializations sp ON sp.id = dp.primary_specialization_id
		JOIN doctor_locations dl ON dl.id = sr.doctor_location_id
		JOIN businesses b ON b.id = sr.business_id
		WHERE sr.customer_user_id = $1 AND sr.doctor_id IS NOT NULL
		ORDER BY COALESCE(sr.requested_for, sr.created_at) DESC
		LIMIT 100
	`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load appointments.")
		return
	}
	defer rows.Close()

	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, status, channel, patientName, reason, docID, docName, qual, specEn, locID, locType, bizID, bizName, locality, city, tz string
		var tokenNum, feeMinor sql.NullInt64
		var reqFor sql.NullTime
		var createdAt time.Time
		if err := rows.Scan(&id, &status, &channel, &tokenNum, &reqFor, &feeMinor, &createdAt, &patientName, &reason,
			&docID, &docName, &qual, &specEn, &locID, &locType, &bizID, &bizName, &locality, &city, &tz); err != nil {
			continue
		}
		loc := loadLocation(tz)
		item := map[string]any{
			"id":                     id,
			"status":                 status,
			"booking_channel":        channel,
			"patient_name":           patientName,
			"visit_reason":           reason,
			"doctor_id":              docID,
			"doctor_name":            docName,
			"qualifications":         qual,
			"specialization_name_en": specEn,
			"location_id":            locID,
			"location_type":          locType,
			"business_id":            bizID,
			"business_name":          bizName,
			"locality":               locality,
			"city":                   city,
			"pay_at_location":        true,
			"created_at":             createdAt.UTC(),
		}
		if tokenNum.Valid {
			item["queue_token_number"] = tokenNum.Int64
		}
		if feeMinor.Valid {
			item["consultation_fee_minor"] = feeMinor.Int64
		}
		if reqFor.Valid {
			item["requested_for"] = reqFor.Time.UTC()
			item["local_date_label"] = reqFor.Time.In(loc).Format("Mon 2 Jan, 3:04 PM")
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": out,
		"meta": map[string]any{"count": len(out)},
	})
}

// CancelCustomerAppointment cancels an appointment owned by userID and releases slot capacity.
func (s *Service) CancelCustomerAppointment(w http.ResponseWriter, r *http.Request, userID string) {
	reqID := r.PathValue("id")
	var businessID, docName, bizName string
	var requestedFor sql.NullTime
	txErr := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		var status string
		var slotID sql.NullString
		if err := tx.QueryRowxContext(r.Context(), `
			SELECT sr.status, sr.slot_id, sr.business_id, sr.requested_for, dp.full_name, b.name
			FROM service_requests sr
			JOIN doctor_profiles dp ON dp.id = sr.doctor_id
			JOIN businesses b ON b.id = sr.business_id
			WHERE sr.id = $1 AND sr.customer_user_id = $2 AND sr.doctor_id IS NOT NULL
			FOR UPDATE OF sr
		`, reqID, userID).Scan(&status, &slotID, &businessID, &requestedFor, &docName, &bizName); err != nil {
			return err
		}
		if !ValidAppointmentTransition(status, "cancelled") {
			return errInvalidTransition
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE service_requests SET status = 'cancelled', updated_at = now() WHERE id = $1`, reqID); err != nil {
			return err
		}
		if slotID.Valid && slotID.String != "" {
			if _, err := tx.ExecContext(r.Context(), `UPDATE availability_slots SET booked_count = GREATEST(booked_count - 1, 0), updated_at = now() WHERE id = $1`, slotID.String); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(r.Context(), `INSERT INTO service_request_events (request_id, status, actor_user_id) VALUES ($1, 'cancelled', $2)`, reqID, userID)
		return err
	})
	if txErr != nil {
		if txErr == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Appointment not found.")
			return
		}
		if txErr == errInvalidTransition {
			writeError(w, http.StatusConflict, "INVALID_TRANSITION", "This appointment can no longer be cancelled.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to cancel appointment.")
		return
	}
	whenLabel := ""
	if requestedFor.Valid {
		whenLabel = requestedFor.Time.In(loadLocation(defaultHealthcareTimeZone)).Format("Mon 2 Jan, 3:04 PM")
	}
	s.publishAppointmentEvent(r.Context(), "appointment.cancelled", reqID, userID, businessID, docName, bizName, whenLabel, "cancelled")
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": reqID, "status": "cancelled"}})
}

// ConfirmAppointmentReschedule confirms a merchant/doctor-proposed reschedule.
func (s *Service) ConfirmAppointmentReschedule(w http.ResponseWriter, r *http.Request, userID string) {
	reqID := r.PathValue("id")
	var businessID, docName, bizName string
	var requestedFor sql.NullTime
	txErr := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		var status string
		if err := tx.QueryRowxContext(r.Context(), `
			SELECT sr.status, sr.business_id, sr.requested_for, dp.full_name, b.name
			FROM service_requests sr
			JOIN doctor_profiles dp ON dp.id = sr.doctor_id
			JOIN businesses b ON b.id = sr.business_id
			WHERE sr.id = $1 AND sr.customer_user_id = $2 AND sr.doctor_id IS NOT NULL
			FOR UPDATE OF sr
		`, reqID, userID).Scan(&status, &businessID, &requestedFor, &docName, &bizName); err != nil {
			return err
		}
		if status != "rescheduled" {
			return errInvalidTransition
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE service_requests SET status = 'accepted', updated_at = now() WHERE id = $1`, reqID); err != nil {
			return err
		}
		_, err := tx.ExecContext(r.Context(), `INSERT INTO service_request_events (request_id, status, actor_user_id) VALUES ($1, 'accepted', $2)`, reqID, userID)
		return err
	})
	if txErr != nil {
		if txErr == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Appointment not found.")
			return
		}
		if txErr == errInvalidTransition {
			writeError(w, http.StatusConflict, "INVALID_TRANSITION", "Only rescheduled appointments can be confirmed.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to confirm reschedule.")
		return
	}
	whenLabel := ""
	if requestedFor.Valid {
		whenLabel = requestedFor.Time.In(loadLocation(defaultHealthcareTimeZone)).Format("Mon 2 Jan, 3:04 PM")
	}
	s.publishAppointmentEvent(r.Context(), "appointment.accepted", reqID, userID, businessID, docName, bizName, whenLabel, "accepted")
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": reqID, "status": "accepted"}})
}

// ListMerchantAppointments lists appointments scoped strictly to the authorized business.
func (s *Service) ListMerchantAppointments(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "view"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this business.")
		return
	}
	doctorID := strings.TrimSpace(r.URL.Query().Get("doctor_id"))
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	channelFilter := strings.TrimSpace(r.URL.Query().Get("booking_channel"))

	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT
			sr.id, sr.status, sr.booking_channel, sr.queue_token_number,
			sr.requested_for, sr.consultation_fee_minor, sr.created_at,
			COALESCE(sr.patient_name, ''), COALESCE(sr.patient_age_group, ''), COALESCE(sr.visit_reason, ''),
			dp.id AS doctor_id, dp.full_name AS doctor_name,
			dl.id AS location_id, b.time_zone
		FROM service_requests sr
		JOIN doctor_profiles dp ON dp.id = sr.doctor_id
		JOIN doctor_locations dl ON dl.id = sr.doctor_location_id
		JOIN businesses b ON b.id = sr.business_id
		WHERE sr.business_id = $1 AND sr.doctor_id IS NOT NULL
		  AND ($2 = '' OR sr.doctor_id::text = $2)
		  AND ($3 = '' OR sr.status = $3)
		  AND ($4 = '' OR sr.booking_channel = $4)
		ORDER BY COALESCE(sr.requested_for, sr.created_at) ASC
		LIMIT 150
	`, businessID, doctorID, statusFilter, channelFilter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load business appointments.")
		return
	}
	defer rows.Close()

	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, status, channel, patientName, ageGroup, reason, docID, docName, locID, tz string
		var tokenNum, feeMinor sql.NullInt64
		var reqFor sql.NullTime
		var createdAt time.Time
		if err := rows.Scan(&id, &status, &channel, &tokenNum, &reqFor, &feeMinor, &createdAt, &patientName, &ageGroup, &reason, &docID, &docName, &locID, &tz); err != nil {
			continue
		}
		loc := loadLocation(tz)
		item := map[string]any{
			"id":                id,
			"status":            status,
			"booking_channel":   channel,
			"patient_name":      patientName,
			"patient_age_group": ageGroup,
			"visit_reason":      reason,
			"doctor_id":         docID,
			"doctor_name":       docName,
			"location_id":       locID,
			"created_at":        createdAt.UTC(),
		}
		if tokenNum.Valid {
			item["queue_token_number"] = tokenNum.Int64
		}
		if feeMinor.Valid {
			item["consultation_fee_minor"] = feeMinor.Int64
		}
		if reqFor.Valid {
			item["requested_for"] = reqFor.Time.UTC()
			item["local_date_label"] = reqFor.Time.In(loc).Format("Mon 2 Jan, 3:04 PM")
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": out,
		"meta": map[string]any{"count": len(out)},
	})
}

// CreateWalkInAppointment registers a walk-in patient token for a doctor visiting this location.
func (s *Service) CreateWalkInAppointment(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "view"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this business.")
		return
	}
	var req struct {
		DoctorLocationID string `json:"doctor_location_id"`
		PatientName      string `json:"patient_name"`
		PatientAgeGroup  string `json:"patient_age_group"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid walk-in payload.")
		return
	}
	req.DoctorLocationID = strings.TrimSpace(req.DoctorLocationID)
	req.PatientName = strings.TrimSpace(req.PatientName)
	if req.DoctorLocationID == "" || req.PatientName == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "doctor_location_id and patient_name are required.")
		return
	}

	var requestID string
	var tokenNum int
	var feeMinor int
	txErr := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		var doctorID, tz string
		if err := tx.QueryRowxContext(r.Context(), `
			SELECT dl.doctor_id, dl.consultation_fee_minor, b.time_zone
			FROM doctor_locations dl
			JOIN businesses b ON b.id = dl.business_id
			WHERE dl.id = $1 AND dl.business_id = $2 AND dl.association_status = 'approved' AND dl.is_active = true
			FOR UPDATE OF dl
		`, req.DoctorLocationID, businessID).Scan(&doctorID, &feeMinor, &tz); err != nil {
			return err
		}
		loc := loadLocation(tz)
		todayLocal := time.Now().In(loc).Format("2006-01-02")
		if err := tx.QueryRowxContext(r.Context(), `
			SELECT COALESCE(MAX(queue_token_number), 0) + 1
			FROM service_requests
			WHERE doctor_location_id = $1
			  AND booking_channel = 'walk_in'
			  AND (created_at AT TIME ZONE $2)::date = $3::date
		`, req.DoctorLocationID, tz, todayLocal).Scan(&tokenNum); err != nil {
			return err
		}

		requestID = uuid.NewString()
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO service_requests (
				id, customer_user_id, business_id, doctor_id, doctor_location_id,
				booking_channel, queue_token_number, patient_name, patient_age_group,
				consultation_fee_minor, requested_for, status
			) VALUES (
				$1, $2, $3, $4, $5,
				'walk_in', $6, $7, NULLIF($8, ''),
				$9, now(), 'checked_in'
			)
		`, requestID, userID, businessID, doctorID, req.DoctorLocationID, tokenNum, req.PatientName, strings.TrimSpace(req.PatientAgeGroup), feeMinor); err != nil {
			return err
		}
		_, err := tx.ExecContext(r.Context(), `
			INSERT INTO service_request_events (request_id, status, actor_user_id)
			VALUES ($1, 'checked_in', $2)
		`, requestID, userID)
		return err
	})
	if txErr != nil {
		if txErr == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Approved visiting doctor location not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to register walk-in token.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"data": map[string]any{
			"id":                     requestID,
			"booking_channel":        "walk_in",
			"queue_token_number":     tokenNum,
			"status":                 "checked_in",
			"consultation_fee_minor": feeMinor,
		},
	})
}

// UpdateAppointmentStatus advances an appointment through the Phase 8A clinical-visit lifecycle.
func (s *Service) UpdateAppointmentStatus(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	reqID := r.PathValue("reqId")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "view"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this business.")
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid status payload.")
		return
	}
	nextStatus := strings.TrimSpace(req.Status)

	var customerID, docName, bizName, tz string
	var requestedFor sql.NullTime
	txErr := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		var current string
		var slotID sql.NullString
		if err := tx.QueryRowxContext(r.Context(), `
			SELECT sr.status, sr.slot_id, sr.customer_user_id, sr.requested_for, dp.full_name, b.name, b.time_zone
			FROM service_requests sr
			JOIN doctor_profiles dp ON dp.id = sr.doctor_id
			JOIN businesses b ON b.id = sr.business_id
			WHERE sr.id = $1 AND sr.business_id = $2 AND sr.doctor_id IS NOT NULL
			FOR UPDATE OF sr
		`, reqID, businessID).Scan(&current, &slotID, &customerID, &requestedFor, &docName, &bizName, &tz); err != nil {
			return err
		}
		if !ValidAppointmentTransition(current, nextStatus) {
			return errInvalidTransition
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE service_requests SET status = $1, updated_at = now() WHERE id = $2`, nextStatus, reqID); err != nil {
			return err
		}
		if freesAppointmentSlot(nextStatus) && slotID.Valid && slotID.String != "" {
			if _, err := tx.ExecContext(r.Context(), `UPDATE availability_slots SET booked_count = GREATEST(booked_count - 1, 0), updated_at = now() WHERE id = $1`, slotID.String); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(r.Context(), `INSERT INTO service_request_events (request_id, status, actor_user_id) VALUES ($1, $2, $3)`, reqID, nextStatus, userID)
		return err
	})
	if txErr != nil {
		if txErr == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Appointment not found.")
			return
		}
		if txErr == errInvalidTransition {
			writeError(w, http.StatusConflict, "INVALID_TRANSITION", "Requested appointment status transition is not allowed.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update appointment status.")
		return
	}

	whenLabel := ""
	if requestedFor.Valid {
		whenLabel = requestedFor.Time.In(loadLocation(tz)).Format("Mon 2 Jan, 3:04 PM")
	}
	s.publishAppointmentEvent(r.Context(), "appointment."+nextStatus, reqID, customerID, businessID, docName, bizName, whenLabel, nextStatus)
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": reqID, "status": nextStatus}})
}

// RescheduleAppointment swaps an appointment to another open slot for the same doctor & location.
func (s *Service) RescheduleAppointment(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	reqID := r.PathValue("reqId")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "manage"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only owner or manager can reschedule appointments.")
		return
	}
	var req struct {
		SlotID string `json:"slot_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&req); err != nil || strings.TrimSpace(req.SlotID) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "slot_id is required.")
		return
	}
	newSlotID := strings.TrimSpace(req.SlotID)

	var customerID, docName, bizName, tz string
	var newStarts time.Time
	txErr := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		var status, docLocID string
		var oldSlot sql.NullString
		if err := tx.QueryRowxContext(r.Context(), `
			SELECT sr.status, sr.slot_id, sr.customer_user_id, sr.doctor_location_id, dp.full_name, b.name, b.time_zone
			FROM service_requests sr
			JOIN doctor_profiles dp ON dp.id = sr.doctor_id
			JOIN businesses b ON b.id = sr.business_id
			WHERE sr.id = $1 AND sr.business_id = $2 AND sr.doctor_id IS NOT NULL
			FOR UPDATE OF sr
		`, reqID, businessID).Scan(&status, &oldSlot, &customerID, &docLocID, &docName, &bizName, &tz); err != nil {
			return err
		}
		if !ValidAppointmentTransition(status, "rescheduled") {
			return errInvalidTransition
		}

		// Lock slots in UUID order to prevent deadlocks
		first, second := newSlotID, oldSlot.String
		if second != "" && first > second {
			first, second = second, first
		}
		if first != "" {
			_, _ = tx.ExecContext(r.Context(), `SELECT id FROM availability_slots WHERE id = $1 FOR UPDATE`, first)
		}
		if second != "" && second != first {
			_, _ = tx.ExecContext(r.Context(), `SELECT id FROM availability_slots WHERE id = $1 FOR UPDATE`, second)
		}

		var capVal, bookedVal int
		var slotStatus string
		if err := tx.QueryRowxContext(r.Context(), `
			SELECT starts_at, capacity, booked_count, status
			FROM availability_slots
			WHERE id = $1 AND doctor_location_id = $2
		`, newSlotID, docLocID).Scan(&newStarts, &capVal, &bookedVal, &slotStatus); err != nil {
			return err
		}
		if slotStatus != "open" || bookedVal >= capVal || newStarts.Before(time.Now()) {
			return errSlotFull
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE availability_slots SET booked_count = booked_count + 1, updated_at = now() WHERE id = $1`, newSlotID); err != nil {
			return err
		}
		if oldSlot.Valid && oldSlot.String != "" && oldSlot.String != newSlotID {
			if _, err := tx.ExecContext(r.Context(), `UPDATE availability_slots SET booked_count = GREATEST(booked_count - 1, 0), updated_at = now() WHERE id = $1`, oldSlot.String); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(r.Context(), `
			UPDATE service_requests
			SET slot_id = $1, requested_for = $2, status = 'rescheduled', updated_at = now()
			WHERE id = $3
		`, newSlotID, newStarts, reqID); err != nil {
			return err
		}
		_, err := tx.ExecContext(r.Context(), `INSERT INTO service_request_events (request_id, status, actor_user_id) VALUES ($1, 'rescheduled', $2)`, reqID, userID)
		return err
	})
	if txErr != nil {
		if txErr == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Appointment or target slot not found.")
			return
		}
		if txErr == errInvalidTransition {
			writeError(w, http.StatusConflict, "INVALID_TRANSITION", "Appointment cannot be rescheduled from its current status.")
			return
		}
		if txErr == errSlotFull {
			writeError(w, http.StatusConflict, "SLOT_FULL", "Target slot is unavailable or full.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to reschedule appointment.")
		return
	}
	whenLabel := newStarts.In(loadLocation(tz)).Format("Mon 2 Jan, 3:04 PM")
	s.publishAppointmentEvent(r.Context(), "appointment.rescheduled", reqID, customerID, businessID, docName, bizName, whenLabel, "rescheduled")
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": reqID, "status": "rescheduled", "requested_for": newStarts.UTC()}})
}
