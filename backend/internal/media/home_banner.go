package media

import (
	"io"
	"net/http"
	"strconv"

	"github.com/minio/minio-go/v7"
)

func (s *Service) UploadHomeBanner(w http.ResponseWriter, r *http.Request, actor string) {
	if !parseImageForm(w, r) {
		return
	}
	defer r.MultipartForm.RemoveAll()
	s.uploadImage(w, r, actor, "home-banner", "home-banner/", "/api/v1/home-banner-images/", true, nil)
}

func (s *Service) HomeBanner(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	if !productImageFilename.MatchString(filename) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Banner image not found.")
		return
	}
	key := "home-banner/" + filename
	var mime string
	var size int64
	err := s.db.QueryRowxContext(r.Context(), `SELECT content_type,size_bytes FROM media_uploads
		WHERE purpose='home-banner' AND object_key=$1 AND bucket=$2`, key, s.cfg.S3Bucket).Scan(&mime, &size)
	if err != nil || allowedMIMEs[mime] == "" || size <= 0 || size > 10<<20 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Banner image not found.")
		return
	}
	object, err := s.client.GetObject(r.Context(), s.cfg.S3Bucket, key, minio.GetObjectOptions{})
	if err != nil {
		writeError(w, http.StatusBadGateway, "UNAVAILABLE", "Unable to load the banner.")
		return
	}
	defer object.Close()
	info, err := object.Stat()
	if err != nil || info.Size != size {
		writeError(w, http.StatusBadGateway, "UNAVAILABLE", "Unable to load the banner.")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = io.CopyN(w, object, size)
}
