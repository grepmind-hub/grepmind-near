package healthcare

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

var (
	errSlotFull          = errors.New("slot full")
	errSlotClosed        = errors.New("slot closed")
	errSlotExpired       = errors.New("slot expired")
	errInvalidTransition = errors.New("invalid transition")
	errScheduleConflict  = errors.New("schedule conflict")
)

// ListMerchantVisitingDoctors returns approved and pending doctor associations for a business.
func (s *Service) ListMerchantVisitingDoctors(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "view"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this business.")
		return
	}
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT
			dl.id AS location_id, dl.doctor_id, dl.location_type, dl.association_status,
			dl.consultation_fee_minor, dl.display_notes, dl.is_active,
			dp.full_name, dp.qualifications, dp.registration_number, dp.registration_authority,
			dp.verification_status, dp.operational_status,
			sp.name_en AS specialization_name_en
		FROM doctor_locations dl
		JOIN doctor_profiles dp ON dp.id = dl.doctor_id
		JOIN specializations sp ON sp.id = dp.primary_specialization_id
		WHERE dl.business_id = $1
		ORDER BY dl.association_status = 'approved' DESC, dp.full_name ASC
	`, businessID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load visiting doctors.")
		return
	}
	defer rows.Close()

	out := make([]map[string]any, 0)
	for rows.Next() {
		var locID, docID, locType, assocStatus, notes, docName, qual, regNum, regAuth, verStatus, opStatus, specEn string
		var feeMinor int
		var isActive bool
		if err := rows.Scan(&locID, &docID, &locType, &assocStatus, &feeMinor, &notes, &isActive,
			&docName, &qual, &regNum, &regAuth, &verStatus, &opStatus, &specEn); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"location_id":            locID,
			"doctor_id":              docID,
			"location_type":          locType,
			"association_status":     assocStatus,
			"consultation_fee_minor": feeMinor,
			"display_notes":          notes,
			"is_active":              isActive,
			"doctor_name":            docName,
			"qualifications":         qual,
			"registration_number":    regNum,
			"registration_authority": regAuth,
			"verification_status":    verStatus,
			"operational_status":     opStatus,
			"specialization_name_en": specEn,
			"schedules":              s.loadLocationScheduleSummaries(r, locID),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": out,
		"meta": map[string]any{"count": len(out)},
	})
}

// SearchVerifiableDoctorsForMerchant allows verified pharmacies/clinics to find verified doctors to invite.
func (s *Service) SearchVerifiableDoctorsForMerchant(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "manage"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only owner or manager can search doctors to associate.")
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT dp.id, dp.full_name, dp.qualifications, dp.registration_number, dp.registration_authority,
		       sp.name_en AS specialization_name_en
		FROM doctor_profiles dp
		JOIN specializations sp ON sp.id = dp.primary_specialization_id
		WHERE dp.verification_status = 'verified' AND dp.operational_status != 'suspended'
		  AND ($1 = '' OR dp.full_name ILIKE '%' || $1 || '%' OR dp.registration_number ILIKE '%' || $1 || '%')
		ORDER BY dp.full_name ASC
		LIMIT 25
	`, q)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to search verified doctors.")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, qual, regNum, regAuth, spec string
		if err := rows.Scan(&id, &name, &qual, &regNum, &regAuth, &spec); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"id":                     id,
			"full_name":              name,
			"qualifications":         qual,
			"registration_number":    regNum,
			"registration_authority": regAuth,
			"specialization_name_en": spec,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

// RequestDoctorAssociation lets a verified pharmacy/clinic request a verified doctor association.
// Doctor authorization + Admin approval are required before publishing.
func (s *Service) RequestDoctorAssociation(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "manage"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only owner or manager can request doctor associations.")
		return
	}
	var req struct {
		DoctorID             string `json:"doctor_id"`
		LocationType         string `json:"location_type"`
		ConsultationFeeMinor int    `json:"consultation_fee_minor"`
		DisplayNotes         string `json:"display_notes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid association request payload.")
		return
	}
	req.DoctorID = strings.TrimSpace(req.DoctorID)
	req.LocationType = strings.TrimSpace(req.LocationType)
	if req.LocationType == "" {
		req.LocationType = "pharmacy"
	}
	if req.DoctorID == "" || req.ConsultationFeeMinor < 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Valid doctor_id and consultation_fee_minor are required.")
		return
	}

	var bizApproved, docVerified bool
	_ = s.db.QueryRowxContext(r.Context(), `SELECT status = 'approved' FROM businesses WHERE id = $1`, businessID).Scan(&bizApproved)
	_ = s.db.QueryRowxContext(r.Context(), `SELECT verification_status = 'verified' FROM doctor_profiles WHERE id = $1`, req.DoctorID).Scan(&docVerified)
	if !bizApproved || !docVerified {
		writeError(w, http.StatusConflict, "VERIFICATION_REQUIRED", "Both the business and the doctor must be verified before requesting an association.")
		return
	}

	locID := uuid.NewString()
	_, err := s.db.ExecContext(r.Context(), `
		INSERT INTO doctor_locations (
			id, doctor_id, business_id, location_type, association_status,
			initiated_by_user_id, location_authorized_at, consultation_fee_minor, display_notes
		) VALUES ($1, $2, $3, $4, 'pending_doctor_consent', $5, now(), $6, $7)
	`, locID, req.DoctorID, businessID, req.LocationType, userID, req.ConsultationFeeMinor, strings.TrimSpace(req.DisplayNotes))
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "ASSOCIATION_EXISTS", "An association with this doctor already exists for this business.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create doctor association request.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"data": map[string]any{
			"location_id":        locID,
			"association_status": "pending_doctor_consent",
		},
	})
}

// RespondDoctorAssociation lets a business owner/manager approve or reject a doctor-initiated association.
func (s *Service) RespondDoctorAssociation(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	locID := r.PathValue("locId")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "manage"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only owner or manager can respond to doctor associations.")
		return
	}
	var req struct {
		Action string `json:"action"` // accept | reject
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid response payload.")
		return
	}
	nextStatus := "rejected"
	if strings.TrimSpace(req.Action) == "accept" {
		nextStatus = "pending_admin_approval"
	}
	res, err := s.db.ExecContext(r.Context(), `
		UPDATE doctor_locations
		SET association_status = $1,
		    location_authorized_at = CASE WHEN $1 = 'pending_admin_approval' THEN now() ELSE location_authorized_at END,
		    rejection_reason = NULLIF($2, ''),
		    updated_at = now()
		WHERE id = $3 AND business_id = $4 AND association_status = 'pending_location_consent'
	`, nextStatus, strings.TrimSpace(req.Reason), locID, businessID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update association.")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Pending association request not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"location_id": locID, "association_status": nextStatus}})
}

// ListDoctorSchedules lists active schedule rules for a business's visiting doctors.
func (s *Service) ListDoctorSchedules(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "view"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this business.")
		return
	}
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT r.id, r.doctor_location_id, dl.doctor_id, dp.full_name, r.recurrence_type,
		       r.weekdays, r.week_of_month, COALESCE(r.specific_date::text, ''),
		       to_char(r.start_time, 'HH24:MI'), to_char(r.end_time, 'HH24:MI'),
		       r.slot_duration_mins, r.max_patients_per_session, r.booking_mode, r.walk_in_quota,
		       r.valid_from::text, COALESCE(r.valid_until::text, ''), r.is_active
		FROM doctor_schedule_rules r
		JOIN doctor_locations dl ON dl.id = r.doctor_location_id
		JOIN doctor_profiles dp ON dp.id = dl.doctor_id
		WHERE dl.business_id = $1
		ORDER BY dp.full_name ASC, r.start_time ASC
	`, businessID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor schedules.")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, locID, docID, docName, recType, specDate, startStr, endStr, mode, vFrom, vUntil string
		var weekdaysRaw, womRaw []byte
		var dur, maxP, walkQuota int
		var active bool
		if err := rows.Scan(&id, &locID, &docID, &docName, &recType, &weekdaysRaw, &womRaw, &specDate,
			&startStr, &endStr, &dur, &maxP, &mode, &walkQuota, &vFrom, &vUntil, &active); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"id":                       id,
			"doctor_location_id":       locID,
			"doctor_id":                docID,
			"doctor_name":              docName,
			"recurrence_type":          recType,
			"weekdays":                 parsePgIntArray(string(weekdaysRaw)),
			"week_of_month":            parsePgIntArray(string(womRaw)),
			"specific_date":            specDate,
			"start_time":               startStr,
			"end_time":                 endStr,
			"slot_duration_mins":       dur,
			"max_patients_per_session": maxP,
			"booking_mode":             mode,
			"walk_in_quota":            walkQuota,
			"valid_from":               vFrom,
			"valid_until":              vUntil,
			"is_active":                active,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

// CreateDoctorScheduleRule creates a recurring/date schedule rule with cross-location conflict detection
// and materializes Asia/Kolkata availability_slots for the next 14 days.
func (s *Service) CreateDoctorScheduleRule(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "manage"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only owner or manager can manage doctor schedules.")
		return
	}
	var req struct {
		DoctorLocationID      string `json:"doctor_location_id"`
		RecurrenceType        string `json:"recurrence_type"`
		Weekdays              []int  `json:"weekdays"`
		WeekOfMonth           []int  `json:"week_of_month"`
		SpecificDate          string `json:"specific_date"`
		StartTime             string `json:"start_time"` // HH:MM
		EndTime               string `json:"end_time"`   // HH:MM
		BreakStart            string `json:"break_start"`
		BreakEnd              string `json:"break_end"`
		SlotDurationMins      int    `json:"slot_duration_mins"`
		MaxPatientsPerSession int    `json:"max_patients_per_session"`
		BookingMode           string `json:"booking_mode"`
		WalkInQuota           int    `json:"walk_in_quota"`
		ValidFrom             string `json:"valid_from"`
		ValidUntil            string `json:"valid_until"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid schedule payload.")
		return
	}
	if req.SlotDurationMins < 5 || req.SlotDurationMins > 120 {
		req.SlotDurationMins = 15
	}
	if req.MaxPatientsPerSession < 1 || req.MaxPatientsPerSession > 200 {
		req.MaxPatientsPerSession = 20
	}
	if req.BookingMode == "" {
		req.BookingMode = "combined"
	}
	if req.Weekdays == nil {
		req.Weekdays = []int{}
	}
	if req.WeekOfMonth == nil {
		req.WeekOfMonth = []int{}
	}
	startClock, err1 := time.Parse("15:04", strings.TrimSpace(req.StartTime))
	endClock, err2 := time.Parse("15:04", strings.TrimSpace(req.EndTime))
	if err1 != nil || err2 != nil || !endClock.After(startClock) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Valid start_time and end_time (HH:MM) are required.")
		return
	}

	loc := loadLocation(defaultHealthcareTimeZone)
	nowLocal := time.Now().In(loc)
	validFrom := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	if strings.TrimSpace(req.ValidFrom) != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", req.ValidFrom, loc); err == nil {
			validFrom = parsed
		}
	}
	var specDatePtr *time.Time
	if req.RecurrenceType == "specific_date" {
		parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(req.SpecificDate), loc)
		if err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "specific_date (YYYY-MM-DD) is required for specific_date recurrence.")
			return
		}
		specDatePtr = &parsed
	}

	var ruleID string
	var slotsCreated int
	txErr := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		var doctorID, tz string
		if err := tx.QueryRowxContext(r.Context(), `
			SELECT dl.doctor_id, b.time_zone
			FROM doctor_locations dl
			JOIN businesses b ON b.id = dl.business_id
			WHERE dl.id = $1 AND dl.business_id = $2 AND dl.association_status = 'approved' AND dl.is_active = true
		`, req.DoctorLocationID, businessID).Scan(&doctorID, &tz); err != nil {
			return err
		}

		// Serialize schedule mutations per doctor across ALL locations
		if _, err := tx.ExecContext(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended('doctor-schedule:' || $1, 0))`, doctorID); err != nil {
			return err
		}

		// Check cross-location rule overlap on existing active rules for this doctor
		existingRows, err := tx.QueryxContext(r.Context(), `
			SELECT r.doctor_location_id, r.recurrence_type, r.weekdays, COALESCE(r.specific_date::text, ''),
			       to_char(r.start_time, 'HH24:MI'), to_char(r.end_time, 'HH24:MI')
			FROM doctor_schedule_rules r
			JOIN doctor_locations dl ON dl.id = r.doctor_location_id
			WHERE dl.doctor_id = $1 AND r.is_active = true
			  AND (r.valid_until IS NULL OR r.valid_until >= $2::date)
		`, doctorID, validFrom.Format("2006-01-02"))
		if err != nil {
			return err
		}
		type existingRule struct {
			locID, recType, specDate, startT, endT string
			weekdays                               []int
		}
		var existing []existingRule
		for existingRows.Next() {
			var er existingRule
			var wdRaw []byte
			if err := existingRows.Scan(&er.locID, &er.recType, &wdRaw, &er.specDate, &er.startT, &er.endT); err == nil {
				er.weekdays = parsePgIntArray(string(wdRaw))
				existing = append(existing, er)
			}
		}
		existingRows.Close()

		for _, er := range existing {
			if HasScheduleWindowConflict(
				req.RecurrenceType, req.Weekdays, req.SpecificDate, req.StartTime, req.EndTime,
				er.recType, er.weekdays, er.specDate, er.startT, er.endT,
			) {
				return errScheduleConflict
			}
		}

		ruleID = uuid.NewString()
		_, err = tx.ExecContext(r.Context(), `
			INSERT INTO doctor_schedule_rules (
				id, doctor_location_id, recurrence_type, weekdays, week_of_month,
				specific_date, anchor_date, start_time, end_time, break_start, break_end,
				slot_duration_mins, max_patients_per_session, booking_mode, walk_in_quota,
				valid_from, valid_until, created_by
			) VALUES (
				$1, $2, $3, COALESCE($4, ARRAY[]::smallint[]), COALESCE($5, ARRAY[]::smallint[]),
				$6, $7, $8::time, $9::time, NULLIF($10, '')::time, NULLIF($11, '')::time,
				$12, $13, $14, $15,
				$16::date, NULLIF($17, '')::date, $18
			)
		`, ruleID, req.DoctorLocationID, req.RecurrenceType, pq.Array(req.Weekdays), pq.Array(req.WeekOfMonth),
			specDatePtr, validFrom, req.StartTime, req.EndTime, strings.TrimSpace(req.BreakStart), strings.TrimSpace(req.BreakEnd),
			req.SlotDurationMins, req.MaxPatientsPerSession, req.BookingMode, req.WalkInQuota,
			validFrom.Format("2006-01-02"), strings.TrimSpace(req.ValidUntil), userID)
		if err != nil {
			return err
		}

		// Materialize slots for the next 14 days in Asia/Kolkata
		tzLoc := loadLocation(tz)
		dates := GenerateRuleDates(req.RecurrenceType, req.Weekdays, req.WeekOfMonth, req.SpecificDate, validFrom, 14, tzLoc)
		for _, d := range dates {
			dayStart := time.Date(d.Year(), d.Month(), d.Day(), startClock.Hour(), startClock.Minute(), 0, 0, tzLoc)
			dayEnd := time.Date(d.Year(), d.Month(), d.Day(), endClock.Hour(), endClock.Minute(), 0, 0, tzLoc)
			for cur := dayStart; cur.Add(time.Duration(req.SlotDurationMins)*time.Minute).Compare(dayEnd) <= 0; cur = cur.Add(time.Duration(req.SlotDurationMins) * time.Minute) {
				slotEnd := cur.Add(time.Duration(req.SlotDurationMins) * time.Minute)
				if _, err := tx.ExecContext(r.Context(), `
					INSERT INTO availability_slots (
						business_id, doctor_id, doctor_location_id, schedule_rule_id,
						starts_at, ends_at, capacity, booked_count, status, booking_mode
					) VALUES ($1, $2, $3, $4, $5, $6, 1, 0, 'open', $7)
				`, businessID, doctorID, req.DoctorLocationID, ruleID, cur.UTC(), slotEnd.UTC(), req.BookingMode); err != nil {
					return err
				}
				slotsCreated++
			}
		}
		return nil
	})
	if txErr != nil {
		if txErr == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Approved doctor location not found.")
			return
		}
		if txErr == errScheduleConflict {
			writeError(w, http.StatusConflict, "SCHEDULE_CONFLICT", "Doctor already has an overlapping schedule at another or same location.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create doctor schedule.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"data": map[string]any{
			"id":            ruleID,
			"slots_created": slotsCreated,
		},
	})
}

// CreateDoctorScheduleException records a holiday, doctor unavailability, or cancelled session.
func (s *Service) CreateDoctorScheduleException(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "manage"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only owner or manager can manage schedule exceptions.")
		return
	}
	var req struct {
		DoctorLocationID string `json:"doctor_location_id"`
		LocalDate        string `json:"local_date"`
		ExceptionType    string `json:"exception_type"`
		Reason           string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid exception payload.")
		return
	}
	var doctorID string
	if err := s.db.QueryRowxContext(r.Context(), `
		SELECT doctor_id FROM doctor_locations WHERE id = $1 AND business_id = $2
	`, req.DoctorLocationID, businessID).Scan(&doctorID); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor location not found.")
		return
	}
	exID := uuid.NewString()
	_, err := s.db.ExecContext(r.Context(), `
		INSERT INTO doctor_schedule_exceptions (id, doctor_id, doctor_location_id, local_date, exception_type, reason, created_by)
		VALUES ($1, $2, $3, $4::date, $5, $6, $7)
	`, exID, doctorID, req.DoctorLocationID, req.LocalDate, req.ExceptionType, strings.TrimSpace(req.Reason), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save schedule exception.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"id": exID}})
}

// --- Independent / Visiting Doctor Self-Service ---

// GetMyDoctorProfile returns the authenticated doctor's own profile & credentials summary.
func (s *Service) GetMyDoctorProfile(w http.ResponseWriter, r *http.Request, userID string) {
	var id, fullName, qual, regNum, regAuth, verStatus, opStatus string
	var isPublic bool
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT id, full_name, qualifications, registration_number, registration_authority,
		       verification_status, operational_status, is_public_approved
		FROM doctor_profiles WHERE user_id = $1
	`, userID).Scan(&id, &fullName, &qual, &regNum, &regAuth, &verStatus, &opStatus, &isPublic)
	if err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor profile not found for this account.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor profile.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"id":                     id,
			"full_name":              fullName,
			"qualifications":         qual,
			"registration_number":    regNum,
			"registration_authority": regAuth,
			"verification_status":    verStatus,
			"operational_status":     opStatus,
			"is_public_approved":     isPublic,
		},
	})
}

// ListMyDoctorLocations lists all pharmacy/clinic/hospital associations for the authenticated doctor.
func (s *Service) ListMyDoctorLocations(w http.ResponseWriter, r *http.Request, userID string) {
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT dl.id, dl.business_id, b.name, b.locality, b.city, dl.location_type,
		       dl.association_status, dl.consultation_fee_minor
		FROM doctor_locations dl
		JOIN doctor_profiles dp ON dp.id = dl.doctor_id
		JOIN businesses b ON b.id = dl.business_id
		WHERE dp.user_id = $1
		ORDER BY dl.created_at DESC
	`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load consultation locations.")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, bizID, bizName, locality, city, locType, status string
		var feeMinor int
		if err := rows.Scan(&id, &bizID, &bizName, &locality, &city, &locType, &status, &feeMinor); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"location_id":            id,
			"business_id":            bizID,
			"business_name":          bizName,
			"locality":               locality,
			"city":                   city,
			"location_type":          locType,
			"association_status":     status,
			"consultation_fee_minor": feeMinor,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

// RespondMyDoctorAssociation lets an authenticated doctor authorize or reject a pharmacy's association request.
func (s *Service) RespondMyDoctorAssociation(w http.ResponseWriter, r *http.Request, userID string) {
	locID := r.PathValue("locId")
	var req struct {
		Action string `json:"action"` // accept | reject
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid payload.")
		return
	}
	nextStatus := "rejected"
	if strings.TrimSpace(req.Action) == "accept" {
		nextStatus = "pending_admin_approval"
	}
	res, err := s.db.ExecContext(r.Context(), `
		UPDATE doctor_locations dl
		SET association_status = $1,
		    doctor_authorized_at = CASE WHEN $1 = 'pending_admin_approval' THEN now() ELSE dl.doctor_authorized_at END,
		    rejection_reason = NULLIF($2, ''),
		    updated_at = now()
		FROM doctor_profiles dp
		WHERE dl.id = $3 AND dl.doctor_id = dp.id AND dp.user_id = $4
		  AND dl.association_status = 'pending_doctor_consent'
	`, nextStatus, strings.TrimSpace(req.Reason), locID, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to respond to association request.")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Pending association request not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"location_id": locID, "association_status": nextStatus}})
}

// HasScheduleWindowConflict checks whether two schedule rules overlap in time and day.
func HasScheduleWindowConflict(
	recA string, weekdaysA []int, specDateA, startA, endA string,
	recB string, weekdaysB []int, specDateB, startB, endB string,
) bool {
	sA, err1 := time.Parse("15:04", startA)
	eA, err2 := time.Parse("15:04", endA)
	sB, err3 := time.Parse("15:04", startB)
	eB, err4 := time.Parse("15:04", endB)
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		return false
	}
	// Time intervals [sA, eA) and [sB, eB) overlap iff sA < eB && sB < eA
	if !(sA.Before(eB) && sB.Before(eA)) {
		return false
	}
	if recA == "specific_date" && recB == "specific_date" {
		return specDateA != "" && specDateA == specDateB
	}
	if recA == "specific_date" && specDateA != "" {
		if d, err := time.Parse("2006-01-02", specDateA); err == nil {
			return intSliceContains(weekdaysB, int(d.Weekday()))
		}
	}
	if recB == "specific_date" && specDateB != "" {
		if d, err := time.Parse("2006-01-02", specDateB); err == nil {
			return intSliceContains(weekdaysA, int(d.Weekday()))
		}
	}
	for _, wd := range weekdaysA {
		if intSliceContains(weekdaysB, wd) {
			return true
		}
	}
	return false
}

// GenerateRuleDates expands a schedule rule over [start, start+days) in tzLoc.
func GenerateRuleDates(recType string, weekdays, weekOfMonth []int, specificDate string, start time.Time, days int, tzLoc *time.Location) []time.Time {
	out := make([]time.Time, 0)
	base := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, tzLoc)
	for i := 0; i < days; i++ {
		d := base.AddDate(0, 0, i)
		switch recType {
		case "specific_date":
			if d.Format("2006-01-02") == strings.TrimSpace(specificDate) {
				out = append(out, d)
			}
		case "weekly":
			if intSliceContains(weekdays, int(d.Weekday())) {
				out = append(out, d)
			}
		case "alternate_week":
			weeksSince := i / 7
			if weeksSince%2 == 0 && intSliceContains(weekdays, int(d.Weekday())) {
				out = append(out, d)
			}
		case "monthly":
			wom := ((d.Day() - 1) / 7) + 1
			if intSliceContains(weekOfMonth, wom) && (len(weekdays) == 0 || intSliceContains(weekdays, int(d.Weekday()))) {
				out = append(out, d)
			}
		}
	}
	return out
}

func intSliceContains(list []int, target int) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

// Helper for parsing integer query params safely.
func parseIntOrDefault(raw string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
		return n
	}
	return def
}
