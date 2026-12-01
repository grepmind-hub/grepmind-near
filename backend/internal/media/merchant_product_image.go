package media

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
)

const merchantProductImagePurpose = "merchant-product"
const merchantProductImageRoute = "/api/v1/merchant-product-images/"

var productImageFilename = regexp.MustCompile(`^[0-9]{8}_[a-f0-9]{16}\.(jpg|png|webp)$`)

func merchantProductImageKeyPrefix(businessID uuid.UUID) string {
	return merchantProductImagePurpose + "/" + businessID.String() + "/"
}

// MerchantProductImageKey only accepts URLs issued for this merchant's catalog.
func MerchantProductImageKey(businessID uuid.UUID, imageURL string) (string, bool) {
	filename, ok := strings.CutPrefix(imageURL, merchantProductImageRoute+businessID.String()+"/")
	if !ok || !productImageFilename.MatchString(filename) {
		return "", false
	}
	return merchantProductImageKeyPrefix(businessID) + filename, true
}

// UploadMerchantProductImage is served behind the admin route's role check.
func (s *Service) UploadMerchantProductImage(w http.ResponseWriter, r *http.Request, actorID string) {
	businessID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid merchant ID.")
		return
	}
	var exists bool
	if err := s.db.GetContext(r.Context(), &exists, `SELECT EXISTS(SELECT 1 FROM businesses WHERE id=$1 AND status<>'deleted')`, businessID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load the merchant.")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Merchant not found.")
		return
	}
	if !parseImageForm(w, r) {
		return
	}
	defer r.MultipartForm.RemoveAll()
	s.uploadImage(w, r, actorID, merchantProductImagePurpose, merchantProductImageKeyPrefix(businessID),
		merchantProductImageRoute+businessID.String()+"/", true, nil)
}

func (s *Service) MerchantProductImage(w http.ResponseWriter, r *http.Request) {
	businessID, err := uuid.Parse(r.PathValue("id"))
	filename := r.PathValue("filename")
	if err != nil || !productImageFilename.MatchString(filename) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Product image not found.")
		return
	}
	var mime string
	var size int64
	key := merchantProductImageKeyPrefix(businessID) + filename
	imageURL := merchantProductImageRoute + businessID.String() + "/" + filename
	allowSynthetic := s.cfg.Env == "qa" || s.cfg.Env == "test"
	err = s.db.QueryRowxContext(r.Context(), `
		SELECT m.content_type, m.size_bytes FROM media_uploads m
		WHERE m.purpose='merchant-product' AND m.object_key=$1 AND m.bucket=$2
		AND EXISTS (
			SELECT 1 FROM products p JOIN businesses b ON b.id=p.business_id
			WHERE b.id=$3 AND b.status='approved' AND ($5 OR NOT b.is_synthetic)
			AND p.is_published AND p.image_url=$4
		)`, key, s.cfg.S3Bucket, businessID, imageURL, allowSynthetic).Scan(&mime, &size)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Product image not found.")
		return
	}
	if err != nil || allowedMIMEs[mime] == "" || size <= 0 || size > 10<<20 {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load the product image.")
		return
	}
	object, err := s.client.GetObject(r.Context(), s.cfg.S3Bucket, key, minio.GetObjectOptions{})
	if err != nil {
		writeError(w, http.StatusBadGateway, "UNAVAILABLE", "Unable to load the product image.")
		return
	}
	defer object.Close()
	info, err := object.Stat()
	if err != nil || info.Size != size {
		writeError(w, http.StatusBadGateway, "UNAVAILABLE", "Unable to load the product image.")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.CopyN(w, object, size)
}
