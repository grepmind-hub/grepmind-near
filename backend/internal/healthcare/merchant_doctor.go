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
			dp.full_name, COALESCE(dp.profile_photo_url, ''), dp.qualifications,
			dp.primary_specialization_id, dp.registration_number, dp.registration_authority,
			dp.verification_status, dp.operational_status, COALESCE(dp.experience_years, 0),
			dp.languages_spoken, COALESCE(dp.bio, ''), (dp.created_by = $2) AS created_by_me,
			sp.name_en AS specialization_name_en
		FROM doctor_locations dl
		JOIN doctor_profiles dp ON dp.id = dl.doctor_id
		JOIN specializations sp ON sp.id = dp.primary_specialization_id
		WHERE dl.business_id = $1
		ORDER BY dl.association_status = 'approved' DESC, dp.full_name ASC
	`, businessID, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load visiting doctors.")
		return
	}
	defer rows.Close()

	out := make([]map[string]any, 0)
	for rows.Next() {
		var locID, docID, locType, assocStatus, notes, docName, photo, qual, specID, regNum, regAuth, verStatus, opStatus, bio, specEn string
		var feeMinor, expYears int
		var isActive, createdByMe bool
		var langsRaw []byte
		if err := rows.Scan(&locID, &docID, &locType, &assocStatus, &feeMinor, &notes, &isActive,
			&docName, &photo, &qual, &specID, &regNum, &regAuth, &verStatus, &opStatus, &expYears, &langsRaw, &bio, &createdByMe, &specEn); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"location_id":               locID,
			"doctor_id":                 docID,
			"location_type":             locType,
			"association_status":        assocStatus,
			"consultation_fee_minor":    feeMinor,
			"display_notes":             notes,
			"is_active":                 isActive,
			"doctor_name":               docName,
			"profile_photo_url":         photo,
			"qualifications":            qual,
			"primary_specialization_id": specID,
			"registration_number":       regNum,
			"registration_authority":    regAuth,
			"verification_status":       verStatus,
			"operational_status":        opStatus,
			"experience_years":          expYears,
			"languages_spoken":          parsePgTextArray(string(langsRaw)),
			"bio":                       bio,
			"created_by_me":             createdByMe,
			"specialization_name_en":    specEn,
			"schedules":                 s.loadLocationScheduleSummaries(r, locID),
		})
	}
	for _, entry := range out {
		var booked, capTotal int
		_ = s.db.QueryRowxContext(r.Context(), `
			SELECT COALESCE(SUM(booked_count), 0), COALESCE(SUM(capacity), 0)
			FROM availability_slots
			WHERE doctor_location_id = $1
			  AND (starts_at AT TIME ZONE 'Asia/Kolkata')::date = (now() AT TIME ZONE 'Asia/Kolkata')::date
		`, entry["location_id"]).Scan(&booked, &capTotal)
		entry["today_booked_count"] = booked
		entry["today_capacity"] = capTotal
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
	s.createScheduleRuleForDoctorLocation(w, r, userID, "", req.DoctorLocationID, req.RecurrenceType, req.Weekdays, req.WeekOfMonth, req.SpecificDate, req.StartTime, req.EndTime, req.BreakStart, req.BreakEnd, req.SlotDurationMins, req.MaxPatientsPerSession, req.BookingMode)
}

func (s *Service) createScheduleRuleForDoctorLocation(w http.ResponseWriter, r *http.Request, userID, expectedDoctorID, doctorLocationID, recType string, weekdays, weekOfMonth []int, specificDate, startTime, endTime, breakStart, breakEnd string, slotDurationMins, maxPatientsPerSession int, bookingMode string) {
	if slotDurationMins < 5 || slotDurationMins > 120 {
		slotDurationMins = 15
	}
	if maxPatientsPerSession < 1 || maxPatientsPerSession > 200 {
		maxPatientsPerSession = 20
	}
	if bookingMode == "" {
		bookingMode = "combined"
	}
	if weekdays == nil {
		weekdays = []int{}
	}
	if weekOfMonth == nil {
		weekOfMonth = []int{}
	}
	startClock, err1 := time.Parse("15:04", strings.TrimSpace(startTime))
	endClock, err2 := time.Parse("15:04", strings.TrimSpace(endTime))
	if err1 != nil || err2 != nil || !endClock.After(startClock) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Valid start_time and end_time (HH:MM) are required.")
		return
	}

	loc := loadLocation(defaultHealthcareTimeZone)
	nowLocal := time.Now().In(loc)
	validFrom := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	var specDatePtr *time.Time
	if recType == "specific_date" {
		parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(specificDate), loc)
		if err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "specific_date (YYYY-MM-DD) is required for specific_date recurrence.")
			return
		}
		specDatePtr = &parsed
	}

	var ruleID string
	var slotsCreated int
	txErr := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		var doctorID, businessID, tz string
		if err := tx.QueryRowxContext(r.Context(), `
			SELECT dl.doctor_id, dl.business_id, b.time_zone
			FROM doctor_locations dl
			JOIN businesses b ON b.id = dl.business_id
			WHERE dl.id = $1 AND dl.association_status = 'approved' AND dl.is_active = true
			  AND ($2 = '' OR dl.doctor_id = $2)
		`, strings.TrimSpace(doctorLocationID), expectedDoctorID).Scan(&doctorID, &businessID, &tz); err != nil {
			return err
		}

		if _, err := tx.ExecContext(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended('doctor-schedule:' || $1, 0))`, doctorID); err != nil {
			return err
		}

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
				recType, weekdays, specificDate, startTime, endTime,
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
				$16::date, NULL, $17
			)
		`, ruleID, strings.TrimSpace(doctorLocationID), recType, pq.Array(weekdays), pq.Array(weekOfMonth),
			specDatePtr, validFrom, startTime, endTime, strings.TrimSpace(breakStart), strings.TrimSpace(breakEnd),
			slotDurationMins, maxPatientsPerSession, bookingMode, 0,
			validFrom.Format("2006-01-02"), userID)
		if err != nil {
			return err
		}

		tzLoc := loadLocation(tz)
		dates := GenerateRuleDates(recType, weekdays, weekOfMonth, specificDate, validFrom, 14, tzLoc)
		for _, d := range dates {
			dayStart := time.Date(d.Year(), d.Month(), d.Day(), startClock.Hour(), startClock.Minute(), 0, 0, tzLoc)
			dayEnd := time.Date(d.Year(), d.Month(), d.Day(), endClock.Hour(), endClock.Minute(), 0, 0, tzLoc)
			for cur := dayStart; cur.Add(time.Duration(slotDurationMins)*time.Minute).Compare(dayEnd) <= 0; cur = cur.Add(time.Duration(slotDurationMins) * time.Minute) {
				slotEnd := cur.Add(time.Duration(slotDurationMins) * time.Minute)
				if _, err := tx.ExecContext(r.Context(), `
					INSERT INTO availability_slots (
						business_id, doctor_id, doctor_location_id, schedule_rule_id,
						starts_at, ends_at, capacity, booked_count, status, booking_mode
					) VALUES ($1, $2, $3, $4, $5, $6, 1, 0, 'open', $7)
				`, businessID, doctorID, strings.TrimSpace(doctorLocationID), ruleID, cur.UTC(), slotEnd.UTC(), bookingMode); err != nil {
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

// UpdateDoctorScheduleRule updates visiting days, timings, duration, or capacity for an existing schedule rule.
func (s *Service) UpdateDoctorScheduleRule(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	ruleID := r.PathValue("ruleId")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "manage"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only owner or manager can edit doctor schedules.")
		return
	}
	var req struct {
		Weekdays              []int   `json:"weekdays"`
		StartTime             *string `json:"start_time"`
		EndTime               *string `json:"end_time"`
		SlotDurationMins      *int    `json:"slot_duration_mins"`
		MaxPatientsPerSession *int    `json:"max_patients_per_session"`
		BookingMode           *string `json:"booking_mode"`
		IsActive              *bool   `json:"is_active"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid schedule update payload.")
		return
	}
	var curStart, curEnd, curMode string
	var curDur, curMax int
	var curActive bool
	var curWdays pq.Int64Array
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT sr.weekdays, to_char(sr.start_time, 'HH24:MI'), to_char(sr.end_time, 'HH24:MI'),
		       sr.slot_duration_mins, sr.max_patients_per_session, sr.booking_mode, sr.is_active
		FROM doctor_schedule_rules sr
		JOIN doctor_locations dl ON dl.id = sr.doctor_location_id
		WHERE sr.id = $1 AND dl.business_id = $2
	`, ruleID, businessID).Scan(&curWdays, &curStart, &curEnd, &curDur, &curMax, &curMode, &curActive)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Schedule rule not found for this business.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load schedule rule.")
		return
	}
	wdays := make([]int, 0, len(curWdays))
	for _, v := range curWdays {
		wdays = append(wdays, int(v))
	}
	if req.Weekdays != nil {
		wdays = req.Weekdays
	}
	if req.StartTime != nil && strings.TrimSpace(*req.StartTime) != "" {
		curStart = strings.TrimSpace(*req.StartTime)
	}
	if req.EndTime != nil && strings.TrimSpace(*req.EndTime) != "" {
		curEnd = strings.TrimSpace(*req.EndTime)
	}
	if req.SlotDurationMins != nil && *req.SlotDurationMins >= 5 && *req.SlotDurationMins <= 120 {
		curDur = *req.SlotDurationMins
	}
	if req.MaxPatientsPerSession != nil && *req.MaxPatientsPerSession >= 1 && *req.MaxPatientsPerSession <= 200 {
		curMax = *req.MaxPatientsPerSession
	}
	if req.BookingMode != nil && strings.TrimSpace(*req.BookingMode) != "" {
		curMode = strings.TrimSpace(*req.BookingMode)
	}
	if req.IsActive != nil {
		curActive = *req.IsActive
	}
	if _, err := s.db.ExecContext(r.Context(), `
		UPDATE doctor_schedule_rules
		SET weekdays = COALESCE($2, ARRAY[]::smallint[]),
		    start_time = $3::time,
		    end_time = $4::time,
		    slot_duration_mins = $5,
		    max_patients_per_session = $6,
		    booking_mode = $7,
		    is_active = $8,
		    updated_at = now()
		WHERE id = $1
	`, ruleID, pq.Array(wdays), curStart, curEnd, curDur, curMax, curMode, curActive); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update schedule rule.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": ruleID, "updated": true}})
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
	var id, fullName, photo, qual, regNum, regAuth, verStatus, opStatus, bio string
	var isPublic bool
	var expYears sql.NullInt64
	var langsRaw []byte
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT id, full_name, COALESCE(profile_photo_url, ''), qualifications, registration_number, registration_authority,
		       verification_status, operational_status, is_public_approved, experience_years, languages_spoken, COALESCE(bio, '')
		FROM doctor_profiles WHERE user_id = $1
	`, userID).Scan(&id, &fullName, &photo, &qual, &regNum, &regAuth, &verStatus, &opStatus, &isPublic, &expYears, &langsRaw, &bio)
	if err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor profile not found for this account.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor profile.")
		return
	}
	data := map[string]any{
		"id":                     id,
		"full_name":              fullName,
		"profile_photo_url":      photo,
		"qualifications":         qual,
		"registration_number":    regNum,
		"registration_authority": regAuth,
		"verification_status":    verStatus,
		"operational_status":     opStatus,
		"is_public_approved":     isPublic,
		"languages_spoken":       parsePgTextArray(string(langsRaw)),
		"bio":                    bio,
	}
	if expYears.Valid {
		data["experience_years"] = expYears.Int64
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

// UpdateMyDoctorProfile updates safe self-service fields while keeping verified credentials locked to Admin.
func (s *Service) UpdateMyDoctorProfile(w http.ResponseWriter, r *http.Request, userID string) {
	var req struct {
		Bio               *string  `json:"bio"`
		LanguagesSpoken   []string `json:"languages_spoken"`
		ExperienceYears   *int     `json:"experience_years"`
		OperationalStatus *string  `json:"operational_status"`
		ProfilePhotoURL   *string  `json:"profile_photo_url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid profile update payload.")
		return
	}
	if req.OperationalStatus != nil {
		switch strings.TrimSpace(*req.OperationalStatus) {
		case "active", "unavailable":
		default:
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "operational_status must be active or unavailable.")
			return
		}
	}
	var doctorID, curBio, curOpStatus, curPhoto string
	var curExp sql.NullInt64
	var curLangsRaw []byte
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT id, COALESCE(bio, ''), operational_status, COALESCE(profile_photo_url, ''), experience_years, languages_spoken
		FROM doctor_profiles WHERE user_id = $1
	`, userID).Scan(&doctorID, &curBio, &curOpStatus, &curPhoto, &curExp, &curLangsRaw)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor profile not found for this account.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor profile.")
		return
	}
	if req.Bio != nil {
		curBio = strings.TrimSpace(*req.Bio)
	}
	if req.OperationalStatus != nil {
		curOpStatus = strings.TrimSpace(*req.OperationalStatus)
	}
	if req.ProfilePhotoURL != nil {
		curPhoto = strings.TrimSpace(*req.ProfilePhotoURL)
	}
	if req.ExperienceYears != nil && *req.ExperienceYears >= 0 {
		curExp = sql.NullInt64{Int64: int64(*req.ExperienceYears), Valid: true}
	}
	langs := parsePgTextArray(string(curLangsRaw))
	if req.LanguagesSpoken != nil && len(req.LanguagesSpoken) > 0 {
		langs = req.LanguagesSpoken
	}
	if _, err := s.db.ExecContext(r.Context(), `
		UPDATE doctor_profiles
		SET bio = $2,
		    languages_spoken = $3,
		    experience_years = $4,
		    operational_status = $5,
		    profile_photo_url = NULLIF($6, ''),
		    updated_at = now()
		WHERE id = $1
	`, doctorID, curBio, pq.Array(langs), curExp, curOpStatus, curPhoto); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update doctor profile.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": doctorID, "updated": true}})
}

// MerchantCreateDoctor lets an approved pharmacy/clinic submit a new doctor profile (pending Admin verification).
func (s *Service) MerchantCreateDoctor(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "manage"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only owner or manager can add doctors to this business.")
		return
	}
	var bizApproved bool
	_ = s.db.QueryRowxContext(r.Context(), `SELECT status = 'approved' FROM businesses WHERE id = $1`, businessID).Scan(&bizApproved)
	if !bizApproved {
		writeError(w, http.StatusConflict, "BUSINESS_NOT_APPROVED", "Your business must be approved before adding doctors.")
		return
	}
	var req struct {
		FullName                string   `json:"full_name"`
		Qualifications          string   `json:"qualifications"`
		PrimarySpecializationID string   `json:"primary_specialization_id"`
		RegistrationNumber      string   `json:"registration_number"`
		RegistrationAuthority   string   `json:"registration_authority"`
		ExperienceYears         *int     `json:"experience_years"`
		LanguagesSpoken         []string `json:"languages_spoken"`
		Bio                     string   `json:"bio"`
		LocationType            string   `json:"location_type"`
		ConsultationFeeMinor    int      `json:"consultation_fee_minor"`
		DisplayNotes            string   `json:"display_notes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid doctor payload.")
		return
	}
	if strings.TrimSpace(req.FullName) == "" || strings.TrimSpace(req.PrimarySpecializationID) == "" ||
		strings.TrimSpace(req.RegistrationNumber) == "" || strings.TrimSpace(req.RegistrationAuthority) == "" ||
		req.ConsultationFeeMinor < 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "full_name, primary_specialization_id, registration_number, registration_authority, and valid consultation_fee_minor are required.")
		return
	}
	locType := strings.TrimSpace(req.LocationType)
	if locType == "" {
		locType = "pharmacy"
	}
	if len(req.LanguagesSpoken) == 0 {
		req.LanguagesSpoken = []string{"English", "Odia"}
	}

	tx, err := s.db.BeginTxx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to start transaction.")
		return
	}
	defer tx.Rollback()

	docID := uuid.NewString()
	_, err = tx.ExecContext(r.Context(), `
		INSERT INTO doctor_profiles (
			id, full_name, qualifications, primary_specialization_id,
			registration_number, registration_authority, experience_years,
			languages_spoken, bio, verification_status, is_public_approved, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'pending_verification', false, $10)
	`, docID, strings.TrimSpace(req.FullName), strings.TrimSpace(req.Qualifications),
		strings.TrimSpace(req.PrimarySpecializationID), strings.TrimSpace(req.RegistrationNumber),
		strings.TrimSpace(req.RegistrationAuthority), req.ExperienceYears,
		pq.Array(req.LanguagesSpoken), strings.TrimSpace(req.Bio), userID)
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "DUPLICATE_DOCTOR_REGISTRATION", "A doctor with this registration authority and registration number already exists.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to submit doctor profile.")
		return
	}

	locID := uuid.NewString()
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO doctor_locations (
			id, doctor_id, business_id, location_type, association_status,
			initiated_by_user_id, location_authorized_at, consultation_fee_minor, display_notes
		) VALUES ($1, $2, $3, $4, 'pending_admin_approval', $5, now(), $6, $7)
	`, locID, docID, businessID, locType, userID, req.ConsultationFeeMinor, strings.TrimSpace(req.DisplayNotes)); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to link doctor to business.")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to commit doctor submission.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"data": map[string]any{
			"doctor_id":           docID,
			"location_id":         locID,
			"verification_status": "pending_verification",
			"association_status":  "pending_admin_approval",
		},
	})
}

// MerchantUpdateDoctor updates a doctor profile created by this merchant (verified credentials stay locked after Admin approval).
func (s *Service) MerchantUpdateDoctor(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	doctorID := r.PathValue("doctorId")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "manage"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only owner or manager can update doctors for this business.")
		return
	}
	var req struct {
		FullName                *string  `json:"full_name"`
		Qualifications          *string  `json:"qualifications"`
		PrimarySpecializationID *string  `json:"primary_specialization_id"`
		RegistrationNumber      *string  `json:"registration_number"`
		RegistrationAuthority   *string  `json:"registration_authority"`
		ExperienceYears         *int     `json:"experience_years"`
		LanguagesSpoken         []string `json:"languages_spoken"`
		Bio                     *string  `json:"bio"`
		ProfilePhotoURL         *string  `json:"profile_photo_url"`
		ConsultationFeeMinor    *int     `json:"consultation_fee_minor"`
		DisplayNotes            *string  `json:"display_notes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid doctor update payload.")
		return
	}

	var locID, verStatus, curName, curQual, curSpecID, curRegNum, curRegAuth, curBio, curPhoto string
	var createdBy sql.NullString
	var curExp sql.NullInt64
	var curLangsRaw []byte
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT dl.id, dp.verification_status, dp.created_by::text,
		       dp.full_name, dp.qualifications, dp.primary_specialization_id,
		       dp.registration_number, dp.registration_authority,
		       dp.experience_years, dp.languages_spoken, COALESCE(dp.bio, ''), COALESCE(dp.profile_photo_url, '')
		FROM doctor_profiles dp
		JOIN doctor_locations dl ON dl.doctor_id = dp.id
		WHERE dp.id = $1 AND dl.business_id = $2
	`, doctorID, businessID).Scan(&locID, &verStatus, &createdBy, &curName, &curQual, &curSpecID, &curRegNum, &curRegAuth, &curExp, &curLangsRaw, &curBio, &curPhoto)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor is not associated with this business.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor.")
		return
	}
	if !createdBy.Valid || createdBy.String != userID {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only the merchant who added this doctor can edit their profile.")
		return
	}
	if verStatus == "verified" && (req.FullName != nil || req.Qualifications != nil || req.PrimarySpecializationID != nil || req.RegistrationNumber != nil || req.RegistrationAuthority != nil) {
		writeError(w, http.StatusForbidden, "VERIFIED_CREDENTIALS_LOCKED", "Verified doctor credentials can only be modified by Admin.")
		return
	}

	if req.FullName != nil && strings.TrimSpace(*req.FullName) != "" {
		curName = strings.TrimSpace(*req.FullName)
	}
	if req.Qualifications != nil {
		curQual = strings.TrimSpace(*req.Qualifications)
	}
	if req.PrimarySpecializationID != nil && strings.TrimSpace(*req.PrimarySpecializationID) != "" {
		curSpecID = strings.TrimSpace(*req.PrimarySpecializationID)
	}
	if req.RegistrationNumber != nil && strings.TrimSpace(*req.RegistrationNumber) != "" {
		curRegNum = strings.TrimSpace(*req.RegistrationNumber)
	}
	if req.RegistrationAuthority != nil && strings.TrimSpace(*req.RegistrationAuthority) != "" {
		curRegAuth = strings.TrimSpace(*req.RegistrationAuthority)
	}
	if req.ExperienceYears != nil && *req.ExperienceYears >= 0 {
		curExp = sql.NullInt64{Int64: int64(*req.ExperienceYears), Valid: true}
	}
	langs := parsePgTextArray(string(curLangsRaw))
	if req.LanguagesSpoken != nil && len(req.LanguagesSpoken) > 0 {
		langs = req.LanguagesSpoken
	}
	if req.Bio != nil {
		curBio = strings.TrimSpace(*req.Bio)
	}
	if req.ProfilePhotoURL != nil {
		curPhoto = strings.TrimSpace(*req.ProfilePhotoURL)
	}

	if _, err := s.db.ExecContext(r.Context(), `
		UPDATE doctor_profiles
		SET full_name = $2,
		    qualifications = $3,
		    primary_specialization_id = $4,
		    registration_number = $5,
		    registration_authority = $6,
		    experience_years = $7,
		    languages_spoken = $8,
		    bio = $9,
		    profile_photo_url = NULLIF($10, ''),
		    updated_at = now()
		WHERE id = $1
	`, doctorID, curName, curQual, curSpecID, curRegNum, curRegAuth, curExp, pq.Array(langs), curBio, curPhoto); err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "DUPLICATE_DOCTOR_REGISTRATION", "A doctor with this registration authority and registration number already exists.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update doctor profile.")
		return
	}
	if req.ConsultationFeeMinor != nil && *req.ConsultationFeeMinor >= 0 {
		_, _ = s.db.ExecContext(r.Context(), `UPDATE doctor_locations SET consultation_fee_minor = $2, updated_at = now() WHERE id = $1`, locID, *req.ConsultationFeeMinor)
	}
	if req.DisplayNotes != nil {
		_, _ = s.db.ExecContext(r.Context(), `UPDATE doctor_locations SET display_notes = $2, updated_at = now() WHERE id = $1`, locID, strings.TrimSpace(*req.DisplayNotes))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"doctor_id": doctorID, "updated": true}})
}

// MerchantDeleteDoctor removes a doctor from this business (and deletes unverified profiles created by this merchant).
func (s *Service) MerchantDeleteDoctor(w http.ResponseWriter, r *http.Request, userID string) {
	businessID := r.PathValue("id")
	doctorID := r.PathValue("doctorId")
	if _, ok := s.AuthorizeBusiness(r.Context(), userID, businessID, "manage"); !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only owner or manager can remove doctors from this business.")
		return
	}
	var locID, verStatus string
	var createdBy sql.NullString
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT dl.id, dp.verification_status, dp.created_by::text
		FROM doctor_locations dl
		JOIN doctor_profiles dp ON dp.id = dl.doctor_id
		WHERE dl.business_id = $1 AND dl.doctor_id = $2
	`, businessID, doctorID).Scan(&locID, &verStatus, &createdBy)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor is not associated with this business.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to inspect doctor association.")
		return
	}

	var apptCount int
	_ = s.db.QueryRowxContext(r.Context(), `SELECT COUNT(*) FROM service_requests WHERE doctor_location_id = $1`, locID).Scan(&apptCount)
	if apptCount > 0 {
		// Preserve historical appointments & centralized doctor identity: deactivate this location association only.
		if _, err := s.db.ExecContext(r.Context(), `
			UPDATE doctor_locations
			SET is_active = false, association_status = 'revoked', updated_at = now()
			WHERE id = $1
		`, locID); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to deactivate doctor association.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"doctor_id": doctorID, "removed": true, "deactivated": true, "profile_deleted": false}})
		return
	}

	tx, err := s.db.BeginTxx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to start transaction.")
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(), `DELETE FROM doctor_locations WHERE id = $1`, locID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to remove doctor association.")
		return
	}
	profileDeleted := false
	if createdBy.Valid && createdBy.String == userID && verStatus != "verified" {
		var remainingLocs, totalAppts int
		_ = tx.QueryRowxContext(r.Context(), `SELECT COUNT(*) FROM doctor_locations WHERE doctor_id = $1`, doctorID).Scan(&remainingLocs)
		_ = tx.QueryRowxContext(r.Context(), `SELECT COUNT(*) FROM service_requests WHERE doctor_id = $1`, doctorID).Scan(&totalAppts)
		if remainingLocs == 0 && totalAppts == 0 {
			_, _ = tx.ExecContext(r.Context(), `DELETE FROM doctor_profiles WHERE id = $1`, doctorID)
			profileDeleted = true
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to complete removal.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"doctor_id": doctorID, "removed": true, "deactivated": false, "profile_deleted": profileDeleted}})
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

// ListMyDoctorSchedules lists all schedule rules for the authenticated doctor across all approved locations.
func (s *Service) ListMyDoctorSchedules(w http.ResponseWriter, r *http.Request, userID string) {
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT sr.id, sr.doctor_location_id, b.name AS business_name, sr.recurrence_type,
		       sr.weekdays, sr.week_of_month, COALESCE(to_char(sr.specific_date, 'YYYY-MM-DD'), ''),
		       to_char(sr.start_time, 'HH24:MI'), to_char(sr.end_time, 'HH24:MI'),
		       sr.slot_duration_mins, sr.max_patients_per_session, sr.booking_mode, sr.is_active
		FROM doctor_schedule_rules sr
		JOIN doctor_locations dl ON dl.id = sr.doctor_location_id
		JOIN doctor_profiles dp ON dp.id = dl.doctor_id
		JOIN businesses b ON b.id = dl.business_id
		WHERE dp.user_id = $1
		ORDER BY sr.is_active DESC, sr.created_at DESC
	`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor schedules.")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, locID, bizName, recType, specDate, startStr, endStr, mode string
		var dur, maxPat int
		var active bool
		var wdays, wom pq.Int64Array
		if err := rows.Scan(&id, &locID, &bizName, &recType, &wdays, &wom, &specDate, &startStr, &endStr, &dur, &maxPat, &mode, &active); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"id":                       id,
			"doctor_location_id":       locID,
			"business_name":            bizName,
			"recurrence_type":          recType,
			"weekdays":                 []int64(wdays),
			"week_of_month":            []int64(wom),
			"specific_date":            specDate,
			"start_time":               startStr,
			"end_time":                 endStr,
			"slot_duration_mins":       dur,
			"max_patients_per_session": maxPat,
			"booking_mode":             mode,
			"is_active":                active,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

// CreateMyDoctorScheduleRule lets an authenticated doctor add a schedule at one of their approved locations.
func (s *Service) CreateMyDoctorScheduleRule(w http.ResponseWriter, r *http.Request, userID string) {
	var req struct {
		DoctorLocationID      string `json:"doctor_location_id"`
		RecurrenceType        string `json:"recurrence_type"`
		Weekdays              []int  `json:"weekdays"`
		WeekOfMonth           []int  `json:"week_of_month"`
		SpecificDate          string `json:"specific_date"`
		StartTime             string `json:"start_time"`
		EndTime               string `json:"end_time"`
		BreakStart            string `json:"break_start"`
		BreakEnd              string `json:"break_end"`
		SlotDurationMins      int    `json:"slot_duration_mins"`
		MaxPatientsPerSession int    `json:"max_patients_per_session"`
		BookingMode           string `json:"booking_mode"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid schedule rule payload.")
		return
	}
	var doctorID, assocStatus string
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT dl.doctor_id, dl.association_status
		FROM doctor_locations dl
		JOIN doctor_profiles dp ON dp.id = dl.doctor_id
		WHERE dl.id = $1 AND dp.user_id = $2
	`, strings.TrimSpace(req.DoctorLocationID), userID).Scan(&doctorID, &assocStatus)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor location not found for this account.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to inspect doctor location.")
		return
	}
	if assocStatus != "approved" {
		writeError(w, http.StatusConflict, "ASSOCIATION_NOT_APPROVED", "Consultation location must be approved before creating schedules.")
		return
	}
	s.createScheduleRuleForDoctorLocation(w, r, userID, doctorID, req.DoctorLocationID, req.RecurrenceType, req.Weekdays, req.WeekOfMonth, req.SpecificDate, req.StartTime, req.EndTime, req.BreakStart, req.BreakEnd, req.SlotDurationMins, req.MaxPatientsPerSession, req.BookingMode)
}

// CreateMyDoctorScheduleException lets a doctor record temporary unavailability or holiday exceptions.
func (s *Service) CreateMyDoctorScheduleException(w http.ResponseWriter, r *http.Request, userID string) {
	var req struct {
		DoctorLocationID string `json:"doctor_location_id"`
		ExceptionDate    string `json:"exception_date"`
		ExceptionType    string `json:"exception_type"`
		Reason           string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid exception payload.")
		return
	}
	if strings.TrimSpace(req.DoctorLocationID) == "" || strings.TrimSpace(req.ExceptionDate) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "doctor_location_id and exception_date are required.")
		return
	}
	if req.ExceptionType == "" {
		req.ExceptionType = "unavailable"
	}
	var owns bool
	_ = s.db.QueryRowxContext(r.Context(), `
		SELECT EXISTS(
			SELECT 1 FROM doctor_locations dl
			JOIN doctor_profiles dp ON dp.id = dl.doctor_id
			WHERE dl.id = $1 AND dp.user_id = $2
		)
	`, strings.TrimSpace(req.DoctorLocationID), userID).Scan(&owns)
	if !owns {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor location not found for this account.")
		return
	}
	exID := uuid.NewString()
	_, err := s.db.ExecContext(r.Context(), `
		INSERT INTO doctor_schedule_exceptions (
			id, doctor_location_id, exception_date, exception_type, reason, created_by
		) VALUES ($1, $2, $3::date, $4, $5, $6)
	`, exID, strings.TrimSpace(req.DoctorLocationID), strings.TrimSpace(req.ExceptionDate), req.ExceptionType, strings.TrimSpace(req.Reason), userID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Unable to save schedule exception.")
		return
	}
	if req.ExceptionType == "unavailable" || req.ExceptionType == "holiday" {
		_, _ = s.db.ExecContext(r.Context(), `
			UPDATE availability_slots
			SET status = 'doctor_unavailable'
			WHERE doctor_location_id = $1
			  AND (starts_at AT TIME ZONE 'Asia/Kolkata')::date = $2::date
		`, strings.TrimSpace(req.DoctorLocationID), strings.TrimSpace(req.ExceptionDate))
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"id": exID, "exception_type": req.ExceptionType}})
}

// ListMyDoctorAppointments lists appointments and consultation history for the authenticated doctor.
func (s *Service) ListMyDoctorAppointments(w http.ResponseWriter, r *http.Request, userID string) {
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT sr.id, sr.status, sr.appointment_type, COALESCE(sr.patient_name, ''),
		       COALESCE(sr.patient_age_band, ''), COALESCE(sr.visit_reason, ''),
		       sr.queue_token_number, sr.consultation_fee_minor,
		       b.name AS business_name, sr.doctor_location_id,
		       av.starts_at, sr.created_at
		FROM service_requests sr
		JOIN doctor_profiles dp ON dp.id = sr.doctor_id
		JOIN businesses b ON b.id = sr.business_id
		LEFT JOIN availability_slots av ON av.id = sr.availability_slot_id
		WHERE dp.user_id = $1
		  AND ($2 = '' OR sr.status = $2)
		ORDER BY COALESCE(av.starts_at, sr.created_at) DESC
		LIMIT 100
	`, userID, statusFilter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor appointments.")
		return
	}
	defer rows.Close()
	loc := loadLocation(defaultHealthcareTimeZone)
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, st, apptType, pName, pAge, reason, bizName, locID string
		var token sql.NullInt64
		var feeMinor int
		var startsAt sql.NullTime
		var createdAt time.Time
		if err := rows.Scan(&id, &st, &apptType, &pName, &pAge, &reason, &token, &feeMinor, &bizName, &locID, &startsAt, &createdAt); err != nil {
			continue
		}
		item := map[string]any{
			"id":                     id,
			"status":                 st,
			"appointment_type":       apptType,
			"patient_name":           pName,
			"patient_age_band":       pAge,
			"visit_reason":           reason,
			"consultation_fee_minor": feeMinor,
			"business_name":          bizName,
			"doctor_location_id":     locID,
			"created_at":             createdAt.UTC(),
		}
		if token.Valid {
			item["queue_token_number"] = token.Int64
		}
		if startsAt.Valid {
			item["starts_at"] = startsAt.Time.UTC()
			item["local_date_label"] = startsAt.Time.In(loc).Format("Mon 2 Jan, 3:04 PM")
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

// UpdateMyDoctorAppointmentStatus updates the status of an appointment belonging to the authenticated doctor.
func (s *Service) UpdateMyDoctorAppointmentStatus(w http.ResponseWriter, r *http.Request, userID string) {
	reqID := r.PathValue("reqId")
	var req struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid status update payload.")
		return
	}
	var currentStatus, customerID, businessID, docName, bizName string
	var slotID sql.NullString
	var startsAt sql.NullTime
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT sr.status, sr.customer_user_id::text, sr.business_id::text,
		       COALESCE(sr.availability_slot_id::text, ''), dp.full_name, b.name, av.starts_at
		FROM service_requests sr
		JOIN doctor_profiles dp ON dp.id = sr.doctor_id
		JOIN businesses b ON b.id = sr.business_id
		LEFT JOIN availability_slots av ON av.id = sr.availability_slot_id
		WHERE sr.id = $1 AND dp.user_id = $2
	`, reqID, userID).Scan(&currentStatus, &customerID, &businessID, &slotID, &docName, &bizName, &startsAt)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Appointment not found for this doctor.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load appointment.")
		return
	}
	next := strings.TrimSpace(req.Status)
	allowed := map[string][]string{
		"requested":   {"accepted", "rejected", "cancelled", "doctor_unavailable"},
		"accepted":    {"checked_in", "in_progress", "completed", "no_show", "cancelled", "doctor_unavailable"},
		"rescheduled": {"checked_in", "in_progress", "completed", "no_show", "cancelled", "doctor_unavailable"},
		"checked_in":  {"in_progress", "completed", "no_show", "cancelled"},
		"in_progress": {"completed", "no_show"},
	}
	ok := false
	for _, cand := range allowed[currentStatus] {
		if cand == next {
			ok = true
			break
		}
	}
	if !ok {
		writeError(w, http.StatusConflict, "INVALID_TRANSITION", "Invalid appointment status transition.")
		return
	}
	if _, err := s.db.ExecContext(r.Context(), `
		UPDATE service_requests SET status = $2, updated_at = now() WHERE id = $1
	`, reqID, next); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update appointment status.")
		return
	}
	if (next == "rejected" || next == "cancelled" || next == "doctor_unavailable") && slotID.Valid && slotID.String != "" {
		_, _ = s.db.ExecContext(r.Context(), `
			UPDATE availability_slots SET booked_count = GREATEST(0, booked_count - 1), updated_at = now() WHERE id = $1
		`, slotID.String)
	}
	whenLabel := ""
	if startsAt.Valid {
		whenLabel = startsAt.Time.In(loadLocation(defaultHealthcareTimeZone)).Format("Mon 2 Jan, 3:04 PM")
	}
	s.publishAppointmentEvent(r.Context(), "appointment."+next, reqID, customerID, businessID, docName, bizName, whenLabel, next)
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": reqID, "status": next}})
}
