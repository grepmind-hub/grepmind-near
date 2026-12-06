package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/discovery"
	"grepmind-near/backend/internal/media"
	"grepmind-near/backend/internal/moderation"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/internal/operations"
	"grepmind-near/backend/internal/platformcommerce"
	"grepmind-near/backend/pkg/config"
)

func TestAdminMerchantProductImage(t *testing.T) {
	endpoint := os.Getenv("ABASHYAKA_TEST_MINIO_ENDPOINT")
	if endpoint == "" {
		t.Skip("isolated MinIO endpoint required")
	}
	db, adminID, _, customerID, _, businessID, otherBusinessID, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin')`, adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		ALTER TABLE businesses ADD COLUMN IF NOT EXISTS is_synthetic BOOLEAN NOT NULL DEFAULT false, ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();
		ALTER TABLE media_uploads ADD COLUMN bucket TEXT, ADD COLUMN content_type TEXT,
			ADD COLUMN size_bytes BIGINT, ADD COLUMN original_name TEXT;`); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Env: "test", JWTSecret: "isolated-admin-product-image-test-secret",
		BaseURL:    "https://api.fixture.test",
		S3Endpoint: endpoint, S3AccessKey: os.Getenv("ABASHYAKA_TEST_MINIO_USER"),
		S3SecretKey: os.Getenv("ABASHYAKA_TEST_MINIO_PASSWORD"), S3Bucket: "merchant-image-" + uuid.NewString(),
	}
	minioClient, err := minio.New(endpoint, &minio.Options{Creds: credentials.NewStaticV4(cfg.S3AccessKey, cfg.S3SecretKey, "")})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := minioClient.MakeBucket(ctx, cfg.S3Bucket, minio.MakeBucketOptions{}); err != nil {
		t.Fatal(err)
	}
	mediaSvc, err := media.NewService(db, cfg)
	if err != nil {
		t.Fatal(err)
	}
	router := setupRouter(auth.NewService(db, cfg), discovery.NewService(db, cfg), moderation.NewService(db, cfg),
		mediaSvc, notifications.NewHub(db.DB), operations.NewService(db), platformcommerce.NewService(db))
	token := func(subject string) string {
		t.Helper()
		claims := jwt.RegisteredClaims{Subject: subject, Issuer: "grepmind-near", IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute))}
		value, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(cfg.JWTSecret))
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	admin, customer := token(adminID), token(customerID)
	call := func(method, path, bearer, contentType string, body []byte, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		if method == http.MethodPost {
			r.Header.Set("Idempotency-Key", uuid.NewString())
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d. %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}

	var pixels bytes.Buffer
	if err := png.Encode(&pixels, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	var upload bytes.Buffer
	form := multipart.NewWriter(&upload)
	part, err := form.CreateFormFile("file", "test-product.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(pixels.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/admin/businesses/" + businessID
	call(http.MethodPost, path+"/product-image", customer, form.FormDataContentType(), upload.Bytes(), http.StatusForbidden)
	response := call(http.MethodPost, path+"/product-image", admin, form.FormDataContentType(), upload.Bytes(), http.StatusCreated)
	var uploaded struct {
		Data struct{ URL string }
	}
	if err := json.Unmarshal(response.Body.Bytes(), &uploaded); err != nil || !strings.HasPrefix(uploaded.Data.URL, "/api/v1/merchant-product-images/"+businessID+"/") {
		t.Fatalf("invalid uploaded image URL: %v, %+v", err, uploaded)
	}
	imageURL := uploaded.Data.URL
	call(http.MethodGet, imageURL, "", "", nil, http.StatusNotFound)
	payload := []byte(fmt.Sprintf(`{"name":"Image fixture product","image_url":%q}`, imageURL))
	call(http.MethodPost, "/api/v1/admin/businesses/"+otherBusinessID+"/products", admin, "application/json", payload, http.StatusBadRequest)
	createdResponse := call(http.MethodPost, path+"/products", admin, "application/json", payload, http.StatusCreated)
	var created struct{ Data adminMerchantProduct }
	if err := json.Unmarshal(createdResponse.Body.Bytes(), &created); err != nil || created.Data.ImageURL != imageURL {
		t.Fatalf("product image was not attached: %v", err)
	}
	call(http.MethodGet, imageURL, "", "", nil, http.StatusNotFound)
	call(http.MethodPatch, path+"/products/"+created.Data.ID, admin, "application/json",
		[]byte(fmt.Sprintf(`{"updated_at":%q,"is_published":true}`, created.Data.UpdatedAt.Format(time.RFC3339Nano))), http.StatusOK)
	published := call(http.MethodGet, imageURL, "", "", nil, http.StatusOK)
	if published.Header().Get("Content-Type") != "image/png" || !bytes.Equal(published.Body.Bytes(), pixels.Bytes()) {
		t.Fatal("published image did not match the bytes uploaded to MinIO")
	}

	const bannerUpload = "/api/v1/admin/app-ui/home/banner-images"
	call(http.MethodPost, bannerUpload, customer, form.FormDataContentType(), upload.Bytes(), http.StatusForbidden)
	bannerResponse := call(http.MethodPost, bannerUpload, admin, form.FormDataContentType(), upload.Bytes(), http.StatusCreated)
	if err := json.Unmarshal(bannerResponse.Body.Bytes(), &uploaded); err != nil ||
		!strings.HasPrefix(uploaded.Data.URL, "/api/v1/home-banner-images/") {
		t.Fatalf("invalid Home banner upload: %v", err)
	}
	banner := call(http.MethodGet, uploaded.Data.URL, "", "", nil, http.StatusOK)
	if banner.Header().Get("Content-Type") != "image/png" || !bytes.Equal(banner.Body.Bytes(), pixels.Bytes()) {
		t.Fatal("Home banner did not match the bytes uploaded to MinIO")
	}
	storefront := "/api/v1/admin/businesses/" + businessID + "/storefront"
	call(http.MethodPost, storefront, customer, form.FormDataContentType(), upload.Bytes(), http.StatusForbidden)
	response = call(http.MethodPost, storefront, admin, form.FormDataContentType(), upload.Bytes(), http.StatusCreated)
	if err := json.Unmarshal(response.Body.Bytes(), &uploaded); err != nil ||
		!strings.HasPrefix(uploaded.Data.URL, cfg.BaseURL+"/api/v1/business-storefront-images/"+businessID+"/") {
		t.Fatalf("invalid storefront URL: %v", err)
	}
	photoPath := strings.TrimPrefix(uploaded.Data.URL, cfg.BaseURL)
	photo := call(http.MethodGet, storefront, admin, "", nil, http.StatusOK)
	if !bytes.Equal(photo.Body.Bytes(), pixels.Bytes()) {
		t.Fatal("Admin storefront preview bytes differ from upload")
	}
	if _, err := db.Exec(`UPDATE businesses SET status='pending' WHERE id=$1`, businessID); err != nil {
		t.Fatal(err)
	}
	call(http.MethodGet, photoPath, "", "", nil, http.StatusNotFound)
	if _, err := db.Exec(`UPDATE businesses SET status='approved' WHERE id=$1`, businessID); err != nil {
		t.Fatal(err)
	}
	photo = call(http.MethodGet, photoPath, "", "", nil, http.StatusOK)
	if !bytes.Equal(photo.Body.Bytes(), pixels.Bytes()) {
		t.Fatal("Public storefront photo differs from upload")
	}
	call(http.MethodPost, storefront, admin, form.FormDataContentType(), upload.Bytes(), http.StatusCreated)
	call(http.MethodGet, photoPath, "", "", nil, http.StatusNotFound)
	var count int
	if err := db.Get(&count, `SELECT count(*) FROM audit_logs WHERE target_id=$1 AND actor_user_id=$2 AND action='merchant_storefront.photo_updated'`, businessID, adminID); err != nil || count != 2 {
		t.Fatalf("storefront audit entries: %d, %v", count, err)
	}
}
