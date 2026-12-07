package healthcare

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ListSpecializations returns Admin-managed active specializations for dynamic UI grids.
func (s *Service) ListSpecializations(w http.ResponseWriter, r *http.Request) {
	type specRow struct {
		ID        string `db:"id" json:"id"`
		Slug      string `db:"slug" json:"slug"`
		NameEn    string `db:"name_en" json:"name_en"`
		NameOr    string `db:"name_or" json:"name_or"`
		IconKey   string `db:"icon_key" json:"icon_key"`
		SortOrder int    `db:"sort_order" json:"sort_order"`
	}
	var rows []specRow
	if err := s.db.SelectContext(r.Context(), &rows, `
		SELECT id, slug, name_en, name_or, icon_key, sort_order
		FROM specializations
		WHERE is_active = true
		ORDER BY sort_order ASC, name_en ASC
	`); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load specializations.")
		return
	}
	if rows == nil {
		rows = []specRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": rows,
		"meta": map[string]any{"count": len(rows)},
	})
}

// SearchDoctors queries verified, publicly approved doctors with optional filters:
// specialization (slug or id), city, locality, availability (today|tomorrow|this_week),
// location_type (pharmacy|clinic|hospital|polyclinic|health_camp), language, q.
func (s *Service) SearchDoctors(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	spec := strings.TrimSpace(q.Get("specialization"))
	city := strings.TrimSpace(q.Get("city"))
	locality := strings.TrimSpace(q.Get("locality"))
	avail := strings.TrimSpace(q.Get("availability"))
	locType := strings.TrimSpace(q.Get("location_type"))
	language := strings.TrimSpace(q.Get("language"))
	searchText := strings.TrimSpace(q.Get("q"))
	limit := 30
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}

	loc := loadLocation(defaultHealthcareTimeZone)
	nowLocal := time.Now().In(loc)
	todayStart := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	var availStart, availEnd *time.Time
	switch avail {
	case "today":
		s0 := todayStart.UTC()
		e0 := todayStart.AddDate(0, 0, 1).UTC()
		availStart, availEnd = &s0, &e0
	case "tomorrow":
		s0 := todayStart.AddDate(0, 0, 1).UTC()
		e0 := todayStart.AddDate(0, 0, 2).UTC()
		availStart, availEnd = &s0, &e0
	case "this_week":
		s0 := todayStart.UTC()
		e0 := todayStart.AddDate(0, 0, 7).UTC()
		availStart, availEnd = &s0, &e0
	}

	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT
			dp.id,
			dp.full_name,
			COALESCE(dp.profile_photo_url, '') AS profile_photo_url,
			dp.qualifications,
			sp.slug AS specialization_slug,
			sp.name_en AS specialization_name_en,
			sp.name_or AS specialization_name_or,
			dp.experience_years,
			dp.languages_spoken,
			dp.operational_status,
			(dp.verification_status = 'verified') AS is_verified,
			COUNT(DISTINCT dl.id) FILTER (WHERE dl.association_status = 'approved' AND dl.is_active AND b.status = 'approved') AS location_count,
			COALESCE(ARRAY_AGG(DISTINCT b.name ORDER BY b.name) FILTER (WHERE dl.association_status = 'approved' AND dl.is_active AND b.status = 'approved'), ARRAY[]::text[]) AS location_names,
			MIN(dl.consultation_fee_minor) FILTER (WHERE dl.association_status = 'approved' AND dl.is_active AND b.status = 'approved') AS min_fee_minor,
			MIN(av.starts_at) FILTER (WHERE av.status = 'open' AND av.booked_count < av.capacity AND av.starts_at >= now()) AS next_slot_at,
			COALESCE((
				SELECT b2.name
				FROM availability_slots av2
				JOIN doctor_locations dl2 ON dl2.id = av2.doctor_location_id
				JOIN businesses b2 ON b2.id = dl2.business_id
				WHERE dl2.doctor_id = dp.id
				  AND dl2.association_status = 'approved' AND dl2.is_active = true
				  AND b2.status = 'approved'
				  AND av2.status = 'open' AND av2.booked_count < av2.capacity AND av2.starts_at >= now()
				ORDER BY av2.starts_at ASC
				LIMIT 1
			), '') AS next_slot_location_name
		FROM doctor_profiles dp
		JOIN specializations sp ON sp.id = dp.primary_specialization_id
		JOIN doctor_locations dl ON dl.doctor_id = dp.id
		JOIN businesses b ON b.id = dl.business_id
		LEFT JOIN availability_slots av ON av.doctor_location_id = dl.id
		WHERE dp.is_public_approved = true
		  AND dp.verification_status = 'verified'
		  AND dp.operational_status != 'suspended'
		  AND dl.association_status = 'approved'
		  AND dl.is_active = true
		  AND b.status = 'approved'
		  AND ($10 OR b.is_synthetic = false)
		  AND ($1 = '' OR sp.slug = $1 OR sp.id::text = $1)
		  AND ($2 = '' OR lower(b.city) = lower($2))
		  AND ($3 = '' OR lower(b.locality) = lower($3))
		  AND ($4 = '' OR dl.location_type = $4)
		  AND ($5 = '' OR $5 = ANY(dp.languages_spoken))
		  AND ($6 = '' OR dp.full_name ILIKE '%' || $6 || '%' OR sp.name_en ILIKE '%' || $6 || '%' OR b.name ILIKE '%' || $6 || '%')
		  AND ($7::timestamptz IS NULL OR EXISTS (
				SELECT 1 FROM availability_slots av2
				JOIN doctor_locations dl2 ON dl2.id = av2.doctor_location_id
				WHERE dl2.doctor_id = dp.id AND dl2.association_status = 'approved' AND dl2.is_active
				  AND av2.status = 'open' AND av2.booked_count < av2.capacity
				  AND av2.starts_at >= $7 AND av2.starts_at < $8
		  ))
		GROUP BY dp.id, sp.slug, sp.name_en, sp.name_or
		ORDER BY dp.operational_status = 'active' DESC, next_slot_at ASC NULLS LAST, dp.full_name ASC
		LIMIT $9
	`, spec, city, locality, locType, language, searchText, availStart, availEnd, limit, s.allowSynthetic(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to search doctors.")
		return
	}
	defer rows.Close()

	results := make([]map[string]any, 0)
	for rows.Next() {
		var id, fullName, photo, qual, specSlug, specEn, specOr, opStatus, nextLocName string
		var expYears sql.NullInt64
		var minFee sql.NullInt64
		var locCount int
		var nextSlot sql.NullTime
		var langsRaw, locNamesRaw []byte
		if err := rows.Scan(&id, &fullName, &photo, &qual, &specSlug, &specEn, &specOr, &expYears, &langsRaw, &opStatus, new(bool), &locCount, &locNamesRaw, &minFee, &nextSlot, &nextLocName); err != nil {
			continue
		}
		locNames := parsePgTextArray(string(locNamesRaw))
		item := map[string]any{
			"id":                     id,
			"full_name":              fullName,
			"profile_photo_url":      photo,
			"qualifications":         qual,
			"specialization_slug":    specSlug,
			"specialization_name_en": specEn,
			"specialization_name_or": specOr,
			"operational_status":     opStatus,
			"is_verified":            true,
			"location_count":         locCount,
			"location_names":         locNames,
			"languages_spoken":       parsePgTextArray(string(langsRaw)),
		}
		if strings.TrimSpace(nextLocName) != "" {
			item["next_slot_location_name"] = nextLocName
		}
		if expYears.Valid {
			item["experience_years"] = expYears.Int64
		}
		if minFee.Valid {
			item["min_consultation_fee_minor"] = minFee.Int64
		}
		if nextSlot.Valid {
			localNext := nextSlot.Time.In(loc)
			item["next_slot_at"] = nextSlot.Time.UTC()
			item["next_slot_local_label"] = localNext.Format("Mon 2 Jan, 3:04 PM")
		}
		results = append(results, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": results,
		"meta": map[string]any{"count": len(results)},
	})
}

// GetDoctorProfile returns a verified doctor's public profile and all approved consultation locations.
func (s *Service) GetDoctorProfile(w http.ResponseWriter, r *http.Request) {
	doctorID := r.PathValue("doctorId")
	var id, fullName, photo, qual, specSlug, specEn, specOr, regAuth, bio, opStatus string
	var expYears sql.NullInt64
	var langsRaw []byte
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT
			dp.id, dp.full_name, COALESCE(dp.profile_photo_url, ''), dp.qualifications,
			sp.slug, sp.name_en, sp.name_or, dp.registration_authority,
			dp.bio, dp.operational_status, dp.experience_years, dp.languages_spoken
		FROM doctor_profiles dp
		JOIN specializations sp ON sp.id = dp.primary_specialization_id
		WHERE dp.id = $1 AND dp.is_public_approved = true AND dp.verification_status = 'verified' AND dp.operational_status != 'suspended'
	`, doctorID).Scan(&id, &fullName, &photo, &qual, &specSlug, &specEn, &specOr, &regAuth, &bio, &opStatus, &expYears, &langsRaw)
	if err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Verified doctor profile not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor profile.")
		return
	}

	locRows, err := s.db.QueryxContext(r.Context(), `
		SELECT
			dl.id AS location_id, dl.business_id, b.name AS business_name,
			dl.location_type, b.locality, b.city, b.address_text,
			COALESCE(b.phone_e164, '') AS phone, dl.consultation_fee_minor, dl.display_notes,
			b.time_zone
		FROM doctor_locations dl
		JOIN businesses b ON b.id = dl.business_id
		WHERE dl.doctor_id = $1
		  AND dl.association_status = 'approved'
		  AND dl.is_active = true
		  AND b.status = 'approved'
		  AND ($2 OR b.is_synthetic = false)
		ORDER BY dl.location_type = 'pharmacy' DESC, b.name ASC
	`, doctorID, s.allowSynthetic(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load consultation locations.")
		return
	}
	defer locRows.Close()

	locations := make([]map[string]any, 0)
	for locRows.Next() {
		var locID, bizID, bizName, locType, locality, city, addr, phone, notes, tz string
		var feeMinor int
		if err := locRows.Scan(&locID, &bizID, &bizName, &locType, &locality, &city, &addr, &phone, &feeMinor, &notes, &tz); err != nil {
			continue
		}
		schedules := s.loadLocationScheduleSummaries(r, locID)
		locations = append(locations, map[string]any{
			"location_id":            locID,
			"business_id":            bizID,
			"business_name":          bizName,
			"location_type":          locType,
			"locality":               locality,
			"city":                   city,
			"address_text":           addr,
			"phone":                  phone,
			"consultation_fee_minor": feeMinor,
			"display_notes":          notes,
			"time_zone":              tz,
			"pay_at_location":        true,
			"schedules":              schedules,
		})
	}

	if len(locations) == 0 && !s.allowSynthetic(r) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Verified doctor profile not found.")
		return
	}

	profile := map[string]any{
		"id":                     id,
		"full_name":              fullName,
		"profile_photo_url":      photo,
		"qualifications":         qual,
		"specialization_slug":    specSlug,
		"specialization_name_en": specEn,
		"specialization_name_or": specOr,
		"registration_authority": regAuth,
		"bio":                    bio,
		"operational_status":     opStatus,
		"is_verified":            true,
		"languages_spoken":       parsePgTextArray(string(langsRaw)),
		"consultation_locations": locations,
	}
	if expYears.Valid {
		profile["experience_years"] = expYears.Int64
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": profile})
}

func (s *Service) loadLocationScheduleSummaries(r *http.Request, doctorLocationID string) []map[string]any {
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT id, recurrence_type, weekdays, to_char(start_time, 'HH12:MI AM'), to_char(end_time, 'HH12:MI AM'),
		       slot_duration_mins, booking_mode, COALESCE(fee_override_minor, -1)
		FROM doctor_schedule_rules
		WHERE doctor_location_id = $1 AND is_active = true
		  AND (valid_until IS NULL OR valid_until >= CURRENT_DATE)
		ORDER BY start_time ASC
	`, doctorLocationID)
	if err != nil {
		return []map[string]any{}
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, recType, startLbl, endLbl, mode string
		var duration, feeOverride int
		var weekdaysRaw []byte
		if err := rows.Scan(&id, &recType, &weekdaysRaw, &startLbl, &endLbl, &duration, &mode, &feeOverride); err != nil {
			continue
		}
		item := map[string]any{
			"id":                 id,
			"recurrence_type":    recType,
			"weekdays":           parsePgIntArray(string(weekdaysRaw)),
			"start_time_label":   strings.TrimSpace(startLbl),
			"end_time_label":     strings.TrimSpace(endLbl),
			"slot_duration_mins": duration,
			"booking_mode":       mode,
		}
		if feeOverride >= 0 {
			item["fee_override_minor"] = feeOverride
		}
		out = append(out, item)
	}
	return out
}

// GetDoctorLocationSlots returns date-grouped Asia/Kolkata slots for a verified doctor at an approved location.
func (s *Service) GetDoctorLocationSlots(w http.ResponseWriter, r *http.Request) {
	doctorID := r.PathValue("doctorId")
	locationID := r.PathValue("locationId")

	var businessID, bizName, tz string
	var feeMinor int
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT dl.business_id, b.name, b.time_zone, dl.consultation_fee_minor
		FROM doctor_locations dl
		JOIN doctor_profiles dp ON dp.id = dl.doctor_id
		JOIN businesses b ON b.id = dl.business_id
		WHERE dl.id = $1 AND dl.doctor_id = $2
		  AND dl.association_status = 'approved' AND dl.is_active = true
		  AND dp.is_public_approved = true AND dp.verification_status = 'verified'
		  AND b.status = 'approved'
		  AND ($3 OR b.is_synthetic = false)
	`, locationID, doctorID, s.allowSynthetic(r)).Scan(&businessID, &bizName, &tz, &feeMinor)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Approved consultation location not found.")
		return
	}

	loc := loadLocation(tz)
	nowLocal := time.Now().In(loc)
	from := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	if rawFrom := strings.TrimSpace(r.URL.Query().Get("from")); rawFrom != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", rawFrom, loc); err == nil {
			from = parsed
		}
	}
	to := from.AddDate(0, 0, 14)
	if rawTo := strings.TrimSpace(r.URL.Query().Get("to")); rawTo != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", rawTo, loc); err == nil && !parsed.Before(from) {
			to = parsed.AddDate(0, 0, 1)
		}
	}

	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT av.id, av.starts_at, av.ends_at, av.capacity, av.booked_count, av.status, av.booking_mode
		FROM availability_slots av
		WHERE av.doctor_location_id = $1
		  AND av.starts_at >= $2 AND av.starts_at < $3
		  AND av.starts_at >= now()
		  AND NOT EXISTS (
			SELECT 1 FROM doctor_schedule_exceptions ex
			WHERE ex.doctor_id = $4
			  AND (ex.doctor_location_id IS NULL OR ex.doctor_location_id = $1)
			  AND ex.local_date = (av.starts_at AT TIME ZONE $5)::date
			  AND ex.exception_type IN ('holiday', 'doctor_unavailable', 'cancelled_session')
		  )
		ORDER BY av.starts_at ASC
	`, locationID, from.UTC(), to.UTC(), doctorID, tz)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load consultation slots.")
		return
	}
	defer rows.Close()

	slots := make([]map[string]any, 0)
	for rows.Next() {
		var id, status, mode string
		var starts, ends time.Time
		var capacity, booked int
		if err := rows.Scan(&id, &starts, &ends, &capacity, &booked, &status, &mode); err != nil {
			continue
		}
		localStart := starts.In(loc)
		localEnd := ends.In(loc)
		available := status == "open" && booked < capacity
		slots = append(slots, map[string]any{
			"id":                 id,
			"starts_at":          starts.UTC(),
			"ends_at":            ends.UTC(),
			"local_date":         localStart.Format("2006-01-02"),
			"local_date_label":   localStart.Format("Mon 2"),
			"local_starts_at":    localStart.Format("15:04"),
			"local_start_label":  localStart.Format("3:04 PM"),
			"local_ends_at":      localEnd.Format("15:04"),
			"capacity":           capacity,
			"booked_count":       booked,
			"remaining_capacity": maxInt(0, capacity-booked),
			"is_available":       available,
			"status":             status,
			"booking_mode":       mode,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"doctor_id":              doctorID,
			"location_id":            locationID,
			"business_id":            businessID,
			"business_name":          bizName,
			"time_zone":              tz,
			"consultation_fee_minor": feeMinor,
			"pay_at_location":        true,
			"payment_notice":         "No online payment required.",
			"slots":                  slots,
		},
	})
}

// ListBusinessVisitingDoctors returns approved visiting doctors for a Pharmacy, Clinic, or Hospital.
func (s *Service) ListBusinessVisitingDoctors(w http.ResponseWriter, r *http.Request) {
	businessID := r.PathValue("id")
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT
			dl.id AS location_id,
			dp.id AS doctor_id,
			dp.full_name,
			COALESCE(dp.profile_photo_url, '') AS profile_photo_url,
			dp.qualifications,
			sp.slug AS specialization_slug,
			sp.name_en AS specialization_name_en,
			sp.name_or AS specialization_name_or,
			dl.consultation_fee_minor,
			dp.operational_status
		FROM doctor_locations dl
		JOIN doctor_profiles dp ON dp.id = dl.doctor_id
		JOIN specializations sp ON sp.id = dp.primary_specialization_id
		JOIN businesses b ON b.id = dl.business_id
		WHERE dl.business_id = $1
		  AND dl.association_status = 'approved'
		  AND dl.is_active = true
		  AND dp.is_public_approved = true
		  AND dp.verification_status = 'verified'
		  AND dp.operational_status != 'suspended'
		  AND b.status = 'approved'
		  AND ($2 OR b.is_synthetic = false)
		ORDER BY dp.full_name ASC
	`, businessID, s.allowSynthetic(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load visiting doctors.")
		return
	}
	defer rows.Close()

	doctors := make([]map[string]any, 0)
	for rows.Next() {
		var locID, docID, fullName, photo, qual, specSlug, specEn, specOr, opStatus string
		var feeMinor int
		if err := rows.Scan(&locID, &docID, &fullName, &photo, &qual, &specSlug, &specEn, &specOr, &feeMinor, &opStatus); err != nil {
			continue
		}
		doctors = append(doctors, map[string]any{
			"location_id":            locID,
			"doctor_id":              docID,
			"full_name":              fullName,
			"profile_photo_url":      photo,
			"qualifications":         qual,
			"specialization_slug":    specSlug,
			"specialization_name_en": specEn,
			"specialization_name_or": specOr,
			"consultation_fee_minor": feeMinor,
			"operational_status":     opStatus,
			"pay_at_location":        true,
			"schedules":              s.loadLocationScheduleSummaries(r, locID),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": doctors,
		"meta": map[string]any{"count": len(doctors)},
	})
}

// ListHealthCamps returns approved upcoming or active community health camps.
func (s *Service) ListHealthCamps(w http.ResponseWriter, r *http.Request) {
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	locality := strings.TrimSpace(r.URL.Query().Get("locality"))
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT hc.id, hc.title, hc.description, COALESCE(hc.organizer_business_id::text, ''),
		       COALESCE(b.name, ''), hc.locality, hc.city, hc.address_text,
		       hc.starts_at, hc.ends_at, hc.specialties_summary, hc.is_free
		FROM health_camps hc
		LEFT JOIN businesses b ON b.id = hc.organizer_business_id
		WHERE hc.status = 'approved'
		  AND hc.ends_at >= now()
		  AND ($3 OR (COALESCE(b.is_synthetic, false) = false AND hc.title NOT ILIKE '%QA%'))
		  AND ($1 = '' OR lower(hc.city) = lower($1))
		  AND ($2 = '' OR lower(hc.locality) = lower($2))
		ORDER BY hc.starts_at ASC
		LIMIT 50
	`, city, locality, s.allowSynthetic(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load health camps.")
		return
	}
	defer rows.Close()

	loc := loadLocation(defaultHealthcareTimeZone)
	camps := make([]map[string]any, 0)
	for rows.Next() {
		var id, title, desc, orgID, orgName, locName, cityName, addr, specs string
		var starts, ends time.Time
		var isFree bool
		if err := rows.Scan(&id, &title, &desc, &orgID, &orgName, &locName, &cityName, &addr, &starts, &ends, &specs, &isFree); err != nil {
			continue
		}
		camps = append(camps, map[string]any{
			"id":                    id,
			"title":                 title,
			"description":           desc,
			"organizer_business_id": orgID,
			"organizer_name":        orgName,
			"locality":              locName,
			"city":                  cityName,
			"address_text":          addr,
			"starts_at":             starts.UTC(),
			"ends_at":               ends.UTC(),
			"local_date_label":      starts.In(loc).Format("Mon 2 Jan, 3:04 PM"),
			"specialties_summary":   specs,
			"is_free":               isFree,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": camps,
		"meta": map[string]any{"count": len(camps)},
	})
}

func parsePgTextArray(raw string) []string {
	trimmed := strings.Trim(strings.TrimSpace(raw), "{}")
	if trimmed == "" {
		return []string{}
	}
	parts := strings.Split(trimmed, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		v := strings.Trim(strings.TrimSpace(p), `"`)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func parsePgIntArray(raw string) []int {
	trimmed := strings.Trim(strings.TrimSpace(raw), "{}")
	if trimmed == "" {
		return []int{}
	}
	parts := strings.Split(trimmed, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
