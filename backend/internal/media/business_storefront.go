package media

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/minio/minio-go/v7"
)

const storefrontImageRoute = "/api/v1/business-storefront-images/"

// UploadBusinessStorefront replaces a merchant's storefront photo on their
// behalf. The upload stays linked to the owner and the audit records the Admin.
func (s *Service) UploadBusinessStorefront(w http.ResponseWriter, r *http.Request, actor string) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid business ID.")
		return
	}
	ctx := r.Context()
	var owner string
	err = s.db.GetContext(ctx, &owner, `SELECT owner_user_id::text FROM businesses WHERE id=$1 AND status<>'deleted'`, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Merchant not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load the merchant.")
		return
	}
	if !parseImageForm(w, r) {
		return
	}
	defer r.MultipartForm.RemoveAll()
	prefix := "storefront/" + id.String() + "/"
	publicPrefix := strings.TrimRight(s.cfg.BaseURL, "/") + storefrontImageRoute + id.String() + "/"
	s.uploadImage(w, r, owner, "storefront", prefix, publicPrefix, true, func(tx *sqlx.Tx, photoURL string) error {
		var updatedID string
		if err := tx.GetContext(ctx, &updatedID, `UPDATE businesses
			SET cover_photo_url=$3,updated_at=now() WHERE id=$1 AND owner_user_id=$2 AND status<>'deleted'
			RETURNING id::text`, id, owner, photoURL); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,target_type,target_id)
			VALUES($1,'merchant_storefront.photo_updated','business',$2)`, actor, updatedID)
		return err
	})
}

// PublicBusinessStorefront serves the current photo of an approved listing.
func (s *Service) PublicBusinessStorefront(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	filename := r.PathValue("filename")
	if err != nil || !productImageFilename.MatchString(filename) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Storefront photo not found.")
		return
	}
	key := "storefront/" + id.String() + "/" + filename
	var mime string
	var size int64
	allowSynthetic := s.cfg.Env == "qa" || s.cfg.Env == "test"
	err = s.db.QueryRowxContext(r.Context(), `
		SELECT m.content_type,m.size_bytes FROM businesses b JOIN media_uploads m
		  ON m.user_id=b.owner_user_id AND m.public_url=b.cover_photo_url
		WHERE b.id=$1 AND b.status='approved' AND ($4 OR NOT b.is_synthetic)
		  AND m.purpose='storefront' AND m.bucket=$2 AND m.object_key=$3
		LIMIT 1`, id, s.cfg.S3Bucket, key, allowSynthetic).Scan(&mime, &size)
	s.serveStorefront(w, r, key, mime, size, err)
}

// BusinessStorefront streams the listing's uploaded image to the Admin review.
func (s *Service) BusinessStorefront(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid business ID.")
		return
	}
	var key, mime string
	var size int64
	err = s.db.QueryRowxContext(r.Context(), `
		SELECT m.object_key, m.content_type, m.size_bytes
		FROM businesses b
		JOIN media_uploads m ON m.user_id = b.owner_user_id
		  AND b.cover_photo_url IN ('/media/' || m.object_key,m.public_url)
		WHERE b.id = $1 AND m.purpose = 'storefront' AND m.bucket = $2
		LIMIT 1
	`, id, s.cfg.S3Bucket).Scan(&key, &mime, &size)
	s.serveStorefront(w, r, key, mime, size, err)
}

func (s *Service) serveStorefront(w http.ResponseWriter, r *http.Request, key, mime string, size int64, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No storefront photo is attached.")
		return
	}
	if err != nil || allowedMIMEs[mime] == "" || size <= 0 || size > 10<<20 {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load the storefront photo.")
		return
	}
	object, err := s.client.GetObject(r.Context(), s.cfg.S3Bucket, key, minio.GetObjectOptions{})
	if err != nil {
		writeError(w, http.StatusBadGateway, "UNAVAILABLE", "Unable to load the storefront photo.")
		return
	}
	defer object.Close()
	info, err := object.Stat()
	if err != nil || info.Size != size {
		writeError(w, http.StatusBadGateway, "UNAVAILABLE", "Unable to load the storefront photo.")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = io.CopyN(w, object, size)
}
