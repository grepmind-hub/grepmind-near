package media

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

const doctorPhotoRoute = "/api/v1/healthcare/doctor-photos/"

// UploadAdminDoctorPhoto uploads and binds a doctor's profile photo from the Admin portal.
func (s *Service) UploadAdminDoctorPhoto(w http.ResponseWriter, r *http.Request, adminID string) {
	doctorID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid doctor ID.")
		return
	}
	var exists bool
	if err := s.db.GetContext(r.Context(), &exists, `SELECT EXISTS(SELECT 1 FROM doctor_profiles WHERE id = $1)`, doctorID); err != nil || !exists {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor profile not found.")
		return
	}
	s.uploadDoctorPhoto(w, r, adminID, doctorID, "healthcare.doctor.photo_updated")
}

// UploadMyDoctorPhoto allows an authenticated doctor to upload their own profile photo.
func (s *Service) UploadMyDoctorPhoto(w http.ResponseWriter, r *http.Request, userID string) {
	var doctorID uuid.UUID
	err := s.db.GetContext(r.Context(), &doctorID, `SELECT id FROM doctor_profiles WHERE user_id = $1`, userID)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor profile not found for this account.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor profile.")
		return
	}
	s.uploadDoctorPhoto(w, r, userID, doctorID, "healthcare.doctor.self_photo_updated")
}

// UploadMerchantDoctorPhoto lets a verified pharmacy/clinic upload a photo for a doctor they added.
func (s *Service) UploadMerchantDoctorPhoto(w http.ResponseWriter, r *http.Request, userID string) {
	businessID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid business ID.")
		return
	}
	doctorID, err := uuid.Parse(r.PathValue("doctorId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid doctor ID.")
		return
	}
	var allowed bool
	err = s.db.GetContext(r.Context(), &allowed, `
		SELECT EXISTS(
			SELECT 1
			FROM doctor_profiles dp
			JOIN doctor_locations dl ON dl.doctor_id = dp.id
			WHERE dp.id = $1 AND dl.business_id = $2 AND dp.created_by = $3
		)
	`, doctorID, businessID, userID)
	if err != nil || !allowed {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only the merchant who added this doctor can upload their photo.")
		return
	}
	s.uploadDoctorPhoto(w, r, userID, doctorID, "healthcare.merchant_doctor.photo_updated")
}

func (s *Service) uploadDoctorPhoto(w http.ResponseWriter, r *http.Request, actorID string, doctorID uuid.UUID, auditAction string) {
	if !parseImageForm(w, r) {
		return
	}
	defer r.MultipartForm.RemoveAll()

	ctx := r.Context()
	prefix := "doctor-photos/" + doctorID.String() + "/"
	publicPrefix := strings.TrimRight(s.cfg.BaseURL, "/") + doctorPhotoRoute + doctorID.String() + "/"
	s.uploadImage(w, r, actorID, "doctor_photo", prefix, publicPrefix, true, func(tx *sqlx.Tx, photoURL string) error {
		if _, err := tx.ExecContext(ctx, `
			UPDATE doctor_profiles
			SET profile_photo_url = $2, updated_at = now()
			WHERE id = $1
		`, doctorID, photoURL); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO audit_logs(actor_user_id, action, target_type, target_id)
			VALUES ($1, $2, 'doctor_profile', $3)
		`, actorID, auditAction, doctorID.String())
		return err
	})
}

// PublicDoctorPhoto serves a doctor's profile photo stored in MinIO.
func (s *Service) PublicDoctorPhoto(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	filename := r.PathValue("filename")
	if err != nil || !productImageFilename.MatchString(filename) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor photo not found.")
		return
	}
	key := "doctor-photos/" + id.String() + "/" + filename
	var mime string
	var size int64
	err = s.db.QueryRowxContext(r.Context(), `
		SELECT m.content_type, m.size_bytes
		FROM doctor_profiles dp
		JOIN media_uploads m ON m.public_url = dp.profile_photo_url
		WHERE dp.id = $1
		  AND m.purpose = 'doctor_photo'
		  AND m.bucket = $2
		  AND m.object_key = $3
		LIMIT 1
	`, id, s.cfg.S3Bucket, key).Scan(&mime, &size)
	s.serveStorefront(w, r, key, mime, size, err)
}

// DeleteAdminDoctorPhoto clears a doctor's profile photo from Admin.
func (s *Service) DeleteAdminDoctorPhoto(w http.ResponseWriter, r *http.Request, adminID string) {
	doctorID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid doctor ID.")
		return
	}
	s.clearDoctorPhoto(w, r, adminID, doctorID, "healthcare.doctor.photo_removed")
}

// DeleteMyDoctorPhoto clears the authenticated doctor's own profile photo.
func (s *Service) DeleteMyDoctorPhoto(w http.ResponseWriter, r *http.Request, userID string) {
	var doctorID uuid.UUID
	err := s.db.GetContext(r.Context(), &doctorID, `SELECT id FROM doctor_profiles WHERE user_id = $1`, userID)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor profile not found for this account.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor profile.")
		return
	}
	s.clearDoctorPhoto(w, r, userID, doctorID, "healthcare.doctor.self_photo_removed")
}

// DeleteMerchantDoctorPhoto clears a doctor's photo when submitted by this merchant.
func (s *Service) DeleteMerchantDoctorPhoto(w http.ResponseWriter, r *http.Request, userID string) {
	businessID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid business ID.")
		return
	}
	doctorID, err := uuid.Parse(r.PathValue("doctorId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid doctor ID.")
		return
	}
	var allowed bool
	err = s.db.GetContext(r.Context(), &allowed, `
		SELECT EXISTS(
			SELECT 1 FROM doctor_profiles dp
			JOIN doctor_locations dl ON dl.doctor_id = dp.id
			WHERE dp.id = $1 AND dl.business_id = $2 AND dp.created_by = $3
		)
	`, doctorID, businessID, userID)
	if err != nil || !allowed {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only the merchant who added this doctor can remove their photo.")
		return
	}
	s.clearDoctorPhoto(w, r, userID, doctorID, "healthcare.merchant_doctor.photo_removed")
}

func (s *Service) clearDoctorPhoto(w http.ResponseWriter, r *http.Request, actorID string, doctorID uuid.UUID, auditAction string) {
	res, err := s.db.ExecContext(r.Context(), `
		UPDATE doctor_profiles SET profile_photo_url = NULL, updated_at = now() WHERE id = $1
	`, doctorID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to remove doctor photo.")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Doctor profile not found.")
		return
	}
	_, _ = s.db.ExecContext(r.Context(), `
		INSERT INTO audit_logs(actor_user_id, action, target_type, target_id)
		VALUES ($1, $2, 'doctor_profile', $3)
	`, actorID, auditAction, doctorID.String())
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": doctorID.String(), "removed": true}})
}
