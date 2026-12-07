package healthcare

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// AdminOverview returns healthcare KPIs for Admin Portal.
func (s *Service) AdminOverview(w http.ResponseWriter, r *http.Request, _ string) {
	var verifiedDoctors, pendingDoctors, activeAssociations, pendingAssociations, todayAppointments, activeCamps int
	_ = s.db.QueryRowxContext(r.Context(), `SELECT COUNT(*) FROM doctor_profiles WHERE verification_status = 'verified' AND is_public_approved = true`).Scan(&verifiedDoctors)
	_ = s.db.QueryRowxContext(r.Context(), `SELECT COUNT(*) FROM doctor_profiles WHERE verification_status = 'pending_verification'`).Scan(&pendingDoctors)
	_ = s.db.QueryRowxContext(r.Context(), `SELECT COUNT(*) FROM doctor_locations WHERE association_status = 'approved' AND is_active = true`).Scan(&activeAssociations)
	_ = s.db.QueryRowxContext(r.Context(), `SELECT COUNT(*) FROM doctor_locations WHERE association_status = 'pending_admin_approval'`).Scan(&pendingAssociations)
	_ = s.db.QueryRowxContext(r.Context(), `SELECT COUNT(*) FROM service_requests WHERE doctor_id IS NOT NULL AND (requested_for AT TIME ZONE 'Asia/Kolkata')::date = (now() AT TIME ZONE 'Asia/Kolkata')::date`).Scan(&todayAppointments)
	_ = s.db.QueryRowxContext(r.Context(), `SELECT COUNT(*) FROM health_camps WHERE status = 'approved' AND ends_at >= now()`).Scan(&activeCamps)

	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"verified_doctors":     verifiedDoctors,
			"pending_doctors":      pendingDoctors,
			"active_associations":  activeAssociations,
			"pending_associations": pendingAssociations,
			"today_appointments":   todayAppointments,
			"active_health_camps":  activeCamps,
		},
	})
}

// AdminListSpecializations lists all specializations (active and inactive).
func (s *Service) AdminListSpecializations(w http.ResponseWriter, r *http.Request, _ string) {
	type specRow struct {
		ID        string `db:"id" json:"id"`
		Slug      string `db:"slug" json:"slug"`
		NameEn    string `db:"name_en" json:"name_en"`
		NameOr    string `db:"name_or" json:"name_or"`
		IconKey   string `db:"icon_key" json:"icon_key"`
		SortOrder int    `db:"sort_order" json:"sort_order"`
		IsActive  bool   `db:"is_active" json:"is_active"`
	}
	var rows []specRow
	if err := s.db.SelectContext(r.Context(), &rows, `
		SELECT id, slug, name_en, name_or, icon_key, sort_order, is_active
		FROM specializations
		ORDER BY sort_order ASC, name_en ASC
	`); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load specializations.")
		return
	}
	if rows == nil {
		rows = []specRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rows})
}

// AdminCreateSpecialization adds a new dynamic specialization for Flutter/Web.
func (s *Service) AdminCreateSpecialization(w http.ResponseWriter, r *http.Request, adminID string) {
	var req struct {
		Slug      string `json:"slug"`
		NameEn    string `json:"name_en"`
		NameOr    string `json:"name_or"`
		IconKey   string `json:"icon_key"`
		SortOrder int    `json:"sort_order"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid specialization payload.")
		return
	}
	req.Slug = strings.TrimSpace(strings.ToLower(req.Slug))
	req.NameEn = strings.TrimSpace(req.NameEn)
	if req.Slug == "" || req.NameEn == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "slug and name_en are required.")
		return
	}
	if req.IconKey == "" {
		req.IconKey = "medical_services"
	}
	if req.SortOrder == 0 {
		req.SortOrder = 100
	}
	id := uuid.NewString()
	_, err := s.db.ExecContext(r.Context(), `
		INSERT INTO specializations (id, slug, name_en, name_or, icon_key, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, id, req.Slug, req.NameEn, strings.TrimSpace(req.NameOr), strings.TrimSpace(req.IconKey), req.SortOrder)
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "DUPLICATE_SLUG", "Specialization slug already exists.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create specialization.")
		return
	}
	s.recordAdminAudit(r, adminID, "healthcare.specialization.created", "specialization", id)
	writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"id": id, "slug": req.Slug}})
}

// AdminUpdateSpecialization toggles active status or updates labels/sort order.
func (s *Service) AdminUpdateSpecialization(w http.ResponseWriter, r *http.Request, adminID string) {
	id := r.PathValue("id")
	var req struct {
		NameEn    *string `json:"name_en"`
		NameOr    *string `json:"name_or"`
		IconKey   *string `json:"icon_key"`
		SortOrder *int    `json:"sort_order"`
		IsActive  *bool   `json:"is_active"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid payload.")
		return
	}
	res, err := s.db.ExecContext(r.Context(), `
		UPDATE specializations
		SET name_en = COALESCE($1, name_en),
		    name_or = COALESCE($2, name_or),
		    icon_key = COALESCE($3, icon_key),
		    sort_order = COALESCE($4, sort_order),
		    is_active = COALESCE($5, is_active),
		    updated_at = now()
		WHERE id = $6
	`, req.NameEn, req.NameOr, req.IconKey, req.SortOrder, req.IsActive, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update specialization.")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Specialization not found.")
		return
	}
	s.recordAdminAudit(r, adminID, "healthcare.specialization.updated", "specialization", id)
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": id}})
}

// AdminListDoctors returns all doctor profiles for registry & verification queue.
func (s *Service) AdminListDoctors(w http.ResponseWriter, r *http.Request, _ string) {
	verStatus := strings.TrimSpace(r.URL.Query().Get("verification_status"))
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT dp.id, dp.full_name, COALESCE(dp.profile_photo_url, ''), dp.qualifications,
		       dp.primary_specialization_id, dp.registration_number, dp.registration_authority,
		       dp.verification_status, dp.operational_status, dp.is_public_approved,
		       COALESCE(dp.experience_years, 0), dp.languages_spoken, COALESCE(dp.bio, ''),
		       sp.name_en AS specialization_name_en, dp.created_at
		FROM doctor_profiles dp
		JOIN specializations sp ON sp.id = dp.primary_specialization_id
		WHERE ($1 = '' OR dp.verification_status = $1)
		ORDER BY dp.verification_status = 'pending_verification' DESC, dp.created_at DESC
		LIMIT 100
	`, verStatus)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctors.")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, photo, qual, specID, regNum, regAuth, vStatus, oStatus, bio, spec string
		var isPub bool
		var exp int
		var langsRaw []byte
		var createdAt time.Time
		if err := rows.Scan(&id, &name, &photo, &qual, &specID, &regNum, &regAuth, &vStatus, &oStatus, &isPub, &exp, &langsRaw, &bio, &spec, &createdAt); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"id":                        id,
			"full_name":                 name,
			"profile_photo_url":         photo,
			"qualifications":            qual,
			"primary_specialization_id": specID,
			"registration_number":       regNum,
			"registration_authority":    regAuth,
			"verification_status":       vStatus,
			"operational_status":        oStatus,
			"is_public_approved":        isPub,
			"experience_years":          exp,
			"languages_spoken":          parsePgTextArray(string(langsRaw)),
			"bio":                       bio,
			"specialization_name_en":    spec,
			"created_at":                createdAt.UTC(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

// AdminCreateDoctor registers a doctor profile in the centralized registry (preventing duplicate registration).
func (s *Service) AdminCreateDoctor(w http.ResponseWriter, r *http.Request, adminID string) {
	var req struct {
		FullName                string   `json:"full_name"`
		Qualifications          string   `json:"qualifications"`
		PrimarySpecializationID string   `json:"primary_specialization_id"`
		RegistrationNumber      string   `json:"registration_number"`
		RegistrationAuthority   string   `json:"registration_authority"`
		ExperienceYears         *int     `json:"experience_years"`
		LanguagesSpoken         []string `json:"languages_spoken"`
		Bio                     string   `json:"bio"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid doctor payload.")
		return
	}
	if strings.TrimSpace(req.FullName) == "" || strings.TrimSpace(req.RegistrationNumber) == "" || strings.TrimSpace(req.RegistrationAuthority) == "" || strings.TrimSpace(req.PrimarySpecializationID) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "full_name, primary_specialization_id, registration_number, and registration_authority are required.")
		return
	}
	if len(req.LanguagesSpoken) == 0 {
		req.LanguagesSpoken = []string{"English", "Odia"}
	}
	id := uuid.NewString()
	_, err := s.db.ExecContext(r.Context(), `
		INSERT INTO doctor_profiles (
			id, full_name, qualifications, primary_specialization_id,
			registration_number, registration_authority, experience_years,
			languages_spoken, bio, verification_status, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'pending_verification', $10)
	`, id, strings.TrimSpace(req.FullName), strings.TrimSpace(req.Qualifications), strings.TrimSpace(req.PrimarySpecializationID),
		strings.TrimSpace(req.RegistrationNumber), strings.TrimSpace(req.RegistrationAuthority), req.ExperienceYears,
		pq.Array(req.LanguagesSpoken), strings.TrimSpace(req.Bio), adminID)
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "DUPLICATE_DOCTOR_REGISTRATION", "A doctor with this registration authority and registration number already exists.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create doctor profile.")
		return
	}
	s.recordAdminAudit(r, adminID, "healthcare.doctor.created", "doctor_profile", id)
	writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"id": id, "verification_status": "pending_verification"}})
}

// AdminVerifyDoctor approves, rejects, or suspends a doctor profile (with maker-checker self-approval guard).
func (s *Service) AdminVerifyDoctor(w http.ResponseWriter, r *http.Request, adminID string) {
	doctorID := r.PathValue("id")
	var req struct {
		Decision string `json:"decision"` // approve | reject | suspend
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid verification decision payload.")
		return
	}
	var verStatus, opStatus string
	var isPublic bool
	switch strings.TrimSpace(req.Decision) {
	case "approve":
		verStatus, opStatus, isPublic = "verified", "active", true
	case "reject":
		verStatus, opStatus, isPublic = "rejected", "unavailable", false
	case "suspend":
		verStatus, opStatus, isPublic = "suspended", "suspended", false
	default:
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "decision must be approve, reject, or suspend.")
		return
	}

	var createdBy sql.NullString
	if err := s.db.QueryRowxContext(r.Context(), `SELECT created_by FROM doctor_profiles WHERE id = $1`, doctorID).Scan(&createdBy); err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor profile not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to inspect doctor profile.")
		return
	}
	if createdBy.Valid && createdBy.String == adminID && verStatus == "verified" {
		writeError(w, http.StatusForbidden, "SELF_APPROVAL_FORBIDDEN", "Maker-checker policy forbids verifying a doctor profile you created.")
		return
	}

	_, err := s.db.ExecContext(r.Context(), `
		UPDATE doctor_profiles
		SET verification_status = $1,
		    operational_status = $2,
		    is_public_approved = $3,
		    verified_by = $4,
		    verified_at = now(),
		    rejection_reason = NULLIF($5, ''),
		    updated_at = now()
		WHERE id = $6
	`, verStatus, opStatus, isPublic, adminID, strings.TrimSpace(req.Reason), doctorID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update doctor verification.")
		return
	}
	s.recordAdminAudit(r, adminID, "healthcare.doctor."+verStatus, "doctor_profile", doctorID)
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": doctorID, "verification_status": verStatus, "is_public_approved": isPublic}})
}

// AdminUpdateDoctor updates a doctor profile's details, photo URL, or operational status.
func (s *Service) AdminUpdateDoctor(w http.ResponseWriter, r *http.Request, adminID string) {
	doctorID := r.PathValue("id")
	var req struct {
		FullName                *string  `json:"full_name"`
		Qualifications          *string  `json:"qualifications"`
		PrimarySpecializationID *string  `json:"primary_specialization_id"`
		RegistrationNumber      *string  `json:"registration_number"`
		RegistrationAuthority   *string  `json:"registration_authority"`
		ExperienceYears         *int     `json:"experience_years"`
		LanguagesSpoken         []string `json:"languages_spoken"`
		Bio                     *string  `json:"bio"`
		OperationalStatus       *string  `json:"operational_status"`
		ProfilePhotoURL         *string  `json:"profile_photo_url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid doctor update payload.")
		return
	}
	if req.OperationalStatus != nil {
		switch strings.TrimSpace(*req.OperationalStatus) {
		case "active", "unavailable", "suspended":
		default:
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "operational_status must be active, unavailable, or suspended.")
			return
		}
	}

	var curName, curQual, curSpecID, curRegNum, curRegAuth, curBio, curOpStatus, curPhoto string
	var curExp sql.NullInt64
	var curLangsRaw []byte
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT full_name, qualifications, primary_specialization_id, registration_number, registration_authority,
		       experience_years, languages_spoken, COALESCE(bio, ''), operational_status, COALESCE(profile_photo_url, '')
		FROM doctor_profiles WHERE id = $1
	`, doctorID).Scan(&curName, &curQual, &curSpecID, &curRegNum, &curRegAuth, &curExp, &curLangsRaw, &curBio, &curOpStatus, &curPhoto)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor profile not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor profile.")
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
	if req.OperationalStatus != nil {
		curOpStatus = strings.TrimSpace(*req.OperationalStatus)
	}
	if req.ProfilePhotoURL != nil {
		curPhoto = strings.TrimSpace(*req.ProfilePhotoURL)
	}

	_, err = s.db.ExecContext(r.Context(), `
		UPDATE doctor_profiles
		SET full_name = $2,
		    qualifications = $3,
		    primary_specialization_id = $4,
		    registration_number = $5,
		    registration_authority = $6,
		    experience_years = $7,
		    languages_spoken = $8,
		    bio = $9,
		    operational_status = $10,
		    profile_photo_url = NULLIF($11, ''),
		    updated_at = now()
		WHERE id = $1
	`, doctorID, curName, curQual, curSpecID, curRegNum, curRegAuth, curExp, pq.Array(langs), curBio, curOpStatus, curPhoto)
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "DUPLICATE_DOCTOR_REGISTRATION", "A doctor with this registration authority and registration number already exists.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update doctor profile.")
		return
	}
	s.recordAdminAudit(r, adminID, "healthcare.doctor.updated", "doctor_profile", doctorID)
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": doctorID, "updated": true}})
}

// AdminDeleteDoctor removes a doctor profile when no appointment history references it.
func (s *Service) AdminDeleteDoctor(w http.ResponseWriter, r *http.Request, adminID string) {
	doctorID := r.PathValue("id")
	var apptCount int
	if err := s.db.QueryRowxContext(r.Context(), `SELECT COUNT(*) FROM service_requests WHERE doctor_id = $1`, doctorID).Scan(&apptCount); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to inspect doctor appointment history.")
		return
	}
	if apptCount > 0 {
		writeError(w, http.StatusConflict, "APPOINTMENTS_EXIST", "Cannot delete a doctor who has appointment history; suspend the profile instead.")
		return
	}
	res, err := s.db.ExecContext(r.Context(), `DELETE FROM doctor_profiles WHERE id = $1`, doctorID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to delete doctor profile.")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor profile not found.")
		return
	}
	s.recordAdminAudit(r, adminID, "healthcare.doctor.deleted", "doctor_profile", doctorID)
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": doctorID, "deleted": true}})
}

// AdminListAssociations lists doctor-location associations for moderation.
func (s *Service) AdminListAssociations(w http.ResponseWriter, r *http.Request, _ string) {
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT dl.id, dl.doctor_id, dp.full_name, dl.business_id, b.name, b.locality, b.city,
		       dl.location_type, dl.association_status, dl.consultation_fee_minor, dl.created_at
		FROM doctor_locations dl
		JOIN doctor_profiles dp ON dp.id = dl.doctor_id
		JOIN businesses b ON b.id = dl.business_id
		WHERE ($1 = '' OR dl.association_status = $1)
		ORDER BY dl.association_status = 'pending_admin_approval' DESC, dl.created_at DESC
		LIMIT 100
	`, statusFilter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor-location associations.")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, docID, docName, bizID, bizName, locality, city, locType, status string
		var feeMinor int
		var createdAt time.Time
		if err := rows.Scan(&id, &docID, &docName, &bizID, &bizName, &locality, &city, &locType, &status, &feeMinor, &createdAt); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"location_id":            id,
			"doctor_id":              docID,
			"doctor_name":            docName,
			"business_id":            bizID,
			"business_name":          bizName,
			"locality":               locality,
			"city":                   city,
			"location_type":          locType,
			"association_status":     status,
			"consultation_fee_minor": feeMinor,
			"created_at":             createdAt.UTC(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

// AdminDecideAssociation approves, rejects, or suspends a doctor-location association.
func (s *Service) AdminDecideAssociation(w http.ResponseWriter, r *http.Request, adminID string) {
	locID := r.PathValue("locId")
	var req struct {
		Decision string `json:"decision"` // approve | reject | suspend
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid decision payload.")
		return
	}
	nextStatus := ""
	isActive := false
	switch strings.TrimSpace(req.Decision) {
	case "approve":
		nextStatus, isActive = "approved", true
	case "reject":
		nextStatus, isActive = "rejected", false
	case "suspend":
		nextStatus, isActive = "suspended", false
	default:
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "decision must be approve, reject, or suspend.")
		return
	}
	res, err := s.db.ExecContext(r.Context(), `
		UPDATE doctor_locations
		SET association_status = $1,
		    is_active = $2,
		    admin_approved_by = $3,
		    admin_approved_at = now(),
		    rejection_reason = NULLIF($4, ''),
		    updated_at = now()
		WHERE id = $5
	`, nextStatus, isActive, adminID, strings.TrimSpace(req.Reason), locID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to decide association.")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Association not found.")
		return
	}
	s.recordAdminAudit(r, adminID, "healthcare.association."+nextStatus, "doctor_location", locID)
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"location_id": locID, "association_status": nextStatus}})
}

// AdminListAppointments provides Admin oversight of healthcare appointments.
func (s *Service) AdminListAppointments(w http.ResponseWriter, r *http.Request, _ string) {
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT sr.id, sr.status, sr.booking_channel, sr.queue_token_number,
		       sr.requested_for, sr.consultation_fee_minor,
		       dp.full_name, b.name, b.locality, b.city, sr.created_at
		FROM service_requests sr
		JOIN doctor_profiles dp ON dp.id = sr.doctor_id
		JOIN businesses b ON b.id = sr.business_id
		WHERE sr.doctor_id IS NOT NULL
		  AND ($1 = '' OR sr.status = $1)
		ORDER BY sr.created_at DESC
		LIMIT 100
	`, statusFilter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load appointments.")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, status, channel, docName, bizName, locality, city string
		var tokenNum, feeMinor sql.NullInt64
		var reqFor sql.NullTime
		var createdAt time.Time
		if err := rows.Scan(&id, &status, &channel, &tokenNum, &reqFor, &feeMinor, &docName, &bizName, &locality, &city, &createdAt); err != nil {
			continue
		}
		item := map[string]any{
			"id":              id,
			"status":          status,
			"booking_channel": channel,
			"doctor_name":     docName,
			"business_name":   bizName,
			"locality":        locality,
			"city":            city,
			"created_at":      createdAt.UTC(),
		}
		if tokenNum.Valid {
			item["queue_token_number"] = tokenNum.Int64
		}
		if feeMinor.Valid {
			item["consultation_fee_minor"] = feeMinor.Int64
		}
		if reqFor.Valid {
			item["requested_for"] = reqFor.Time.UTC()
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

// AdminListHealthCamps & AdminCreateHealthCamp manage community health camps.
func (s *Service) AdminListHealthCamps(w http.ResponseWriter, r *http.Request, _ string) {
	rows, err := s.db.QueryxContext(r.Context(), `
		SELECT id, title, locality, city, address_text, starts_at, ends_at, specialties_summary, is_free, status
		FROM health_camps
		ORDER BY starts_at DESC
		LIMIT 100
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load health camps.")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, title, locality, city, addr, specs, status string
		var starts, ends time.Time
		var isFree bool
		if err := rows.Scan(&id, &title, &locality, &city, &addr, &starts, &ends, &specs, &isFree, &status); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"id":                  id,
			"title":               title,
			"locality":            locality,
			"city":                city,
			"address_text":        addr,
			"starts_at":           starts.UTC(),
			"ends_at":             ends.UTC(),
			"specialties_summary": specs,
			"is_free":             isFree,
			"status":              status,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (s *Service) AdminCreateHealthCamp(w http.ResponseWriter, r *http.Request, adminID string) {
	var req struct {
		Title              string `json:"title"`
		Description        string `json:"description"`
		Locality           string `json:"locality"`
		City               string `json:"city"`
		AddressText        string `json:"address_text"`
		StartsAt           string `json:"starts_at"`
		EndsAt             string `json:"ends_at"`
		SpecialtiesSummary string `json:"specialties_summary"`
		IsFree             bool   `json:"is_free"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid health camp payload.")
		return
	}
	starts, err1 := time.Parse(time.RFC3339, req.StartsAt)
	ends, err2 := time.Parse(time.RFC3339, req.EndsAt)
	if strings.TrimSpace(req.Title) == "" || err1 != nil || err2 != nil || !ends.After(starts) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Valid title, starts_at, and ends_at (RFC3339) are required.")
		return
	}
	id := uuid.NewString()
	_, err := s.db.ExecContext(r.Context(), `
		INSERT INTO health_camps (id, title, description, locality, city, address_text, starts_at, ends_at, specialties_summary, is_free, status, created_by, approved_by, approved_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'approved', $11, $11, now())
	`, id, strings.TrimSpace(req.Title), strings.TrimSpace(req.Description), strings.TrimSpace(req.Locality),
		strings.TrimSpace(req.City), strings.TrimSpace(req.AddressText), starts.UTC(), ends.UTC(),
		strings.TrimSpace(req.SpecialtiesSummary), req.IsFree, adminID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create health camp.")
		return
	}
	s.recordAdminAudit(r, adminID, "healthcare.camp.created", "health_camp", id)
	writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"id": id, "status": "approved"}})
}

func (s *Service) recordAdminAudit(r *http.Request, adminID, action, targetType, targetID string) {
	_, _ = s.db.ExecContext(r.Context(), `
		INSERT INTO audit_logs (actor_user_id, action, target_type, target_id, metadata)
		VALUES ($1, $2, $3, $4, '{}'::jsonb)
	`, adminID, action, targetType, targetID)
}
