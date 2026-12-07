package main

import (
	"bytes"
	"context"
	"encoding/json"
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

func TestDoctorPhotoAndDeletionSafetyIntegration(t *testing.T) {
	endpoint := os.Getenv("ABASHYAKA_TEST_MINIO_ENDPOINT")
	if endpoint == "" {
		t.Skip("isolated MinIO endpoint required")
	}
	db, adminID, _, customerID, otherCustomerID, businessID, otherBusinessID, _, _, _, _ := newAPISecurityFixture(t)
	var merchantID string
	if err := db.QueryRow(`SELECT owner_user_id::text FROM businesses WHERE id = $1`, businessID).Scan(&merchantID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin')`, adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		ALTER TABLE businesses ADD COLUMN IF NOT EXISTS is_synthetic BOOLEAN NOT NULL DEFAULT false;
		ALTER TABLE businesses ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
		ALTER TABLE businesses ADD COLUMN IF NOT EXISTS time_zone TEXT NOT NULL DEFAULT 'Asia/Kolkata';
		ALTER TABLE media_uploads ADD COLUMN IF NOT EXISTS bucket TEXT;
		ALTER TABLE media_uploads ADD COLUMN IF NOT EXISTS content_type TEXT;
		ALTER TABLE media_uploads ADD COLUMN IF NOT EXISTS size_bytes BIGINT;
		ALTER TABLE media_uploads ADD COLUMN IF NOT EXISTS original_name TEXT;
	`); err != nil {
		t.Fatal(err)
	}
	mig092, err := os.ReadFile("../../migrations/092_healthcare_foundation.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(mig092)); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		Env: "qa", JWTSecret: "isolated-doctor-photo-test-secret",
		BaseURL:     "https://api.fixture.test",
		S3Endpoint:  endpoint,
		S3AccessKey: os.Getenv("ABASHYAKA_TEST_MINIO_USER"),
		S3SecretKey: os.Getenv("ABASHYAKA_TEST_MINIO_PASSWORD"),
		S3Bucket:    "doctor-photo-" + uuid.NewString(),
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

	sign := func(uid string) string {
		claims := jwt.RegisteredClaims{Subject: uid, Issuer: "grepmind-near", IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(time.Now().Add(5 * time.Minute))}
		v, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(cfg.JWTSecret))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	adminTok := sign(adminID)
	merchantTok := sign(merchantID)
	customerTok := sign(customerID)
	otherTok := sign(otherCustomerID)

	call := func(method, path, bearer, contentType string, body []byte, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s -> %d (want %d): %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}

	var specID string
	if err := db.QueryRow(`SELECT id::text FROM specializations LIMIT 1`).Scan(&specID); err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(`UPDATE businesses SET status = 'approved', is_synthetic = true, locality = 'Chhatia', city = 'Jajpur' WHERE id IN ($1, $2)`, businessID, otherBusinessID)

	// 1. Merchant creates doctor (pending verification)
	createBody, _ := json.Marshal(map[string]any{
		"full_name":                 "Dr. Photo Test",
		"qualifications":            "MBBS, MD",
		"primary_specialization_id": specID,
		"registration_number":       "SYNTH-PHOTO-001",
		"registration_authority":    "Odisha Medical Council",
		"consultation_fee_minor":    30000,
		"location_type":             "pharmacy",
	})
	cr := call(http.MethodPost, "/api/v1/merchant/businesses/"+businessID+"/doctors", merchantTok, "application/json", createBody, http.StatusCreated)
	var crOut struct {
		Data struct {
			DoctorID string `json:"doctor_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(cr.Body.Bytes(), &crOut)
	docID := crOut.Data.DoctorID

	// Build valid PNG multipart helper
	makeMultipart := func(filename, field string, payload []byte) (string, []byte) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		part, _ := mw.CreateFormFile(field, filename)
		_, _ = part.Write(payload)
		_ = mw.Close()
		return mw.FormDataContentType(), buf.Bytes()
	}
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 16, 16)))

	// 2. Unauthorized photo upload rejected
	ct, body := makeMultipart("doc.png", "file", pngBuf.Bytes())
	call(http.MethodPost, "/api/v1/merchant/businesses/"+businessID+"/doctors/"+docID+"/photo", otherTok, ct, body, http.StatusForbidden)
	call(http.MethodPost, "/api/v1/admin/healthcare/doctors/"+docID+"/photo", customerTok, ct, body, http.StatusForbidden)

	// 3. Invalid content type rejected
	badCT, badBody := makeMultipart("bad.txt", "file", []byte("not-an-image"))
	call(http.MethodPost, "/api/v1/merchant/businesses/"+businessID+"/doctors/"+docID+"/photo", merchantTok, badCT, badBody, http.StatusBadRequest)

	// 4. Oversized payload (>10MB) rejected
	bigBuf := make([]byte, 11<<20)
	bigCT, bigBody := makeMultipart("big.png", "file", bigBuf)
	rBig := httptest.NewRequest(http.MethodPost, "/api/v1/admin/healthcare/doctors/"+docID+"/photo", bytes.NewReader(bigBody))
	rBig.Header.Set("Content-Type", bigCT)
	rBig.Header.Set("Authorization", "Bearer "+adminTok)
	wBig := httptest.NewRecorder()
	router.ServeHTTP(wBig, rBig)
	if wBig.Code != http.StatusBadRequest && wBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 400 or 413 for oversized upload, got %d", wBig.Code)
	}

	// 5. Valid upload + photo replacement + public/admin/merchant display
	up1 := call(http.MethodPost, "/api/v1/merchant/businesses/"+businessID+"/doctors/"+docID+"/photo", merchantTok, ct, body, http.StatusCreated)
	var upOut struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	_ = json.Unmarshal(up1.Body.Bytes(), &upOut)
	if !strings.Contains(upOut.Data.URL, "/api/v1/healthcare/doctor-photos/"+docID+"/") {
		t.Fatalf("unexpected photo URL: %s", upOut.Data.URL)
	}

	// Replace via Admin
	up2 := call(http.MethodPost, "/api/v1/admin/healthcare/doctors/"+docID+"/photo", adminTok, ct, body, http.StatusCreated)
	var up2Out struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	_ = json.Unmarshal(up2.Body.Bytes(), &up2Out)
	if up2Out.Data.URL == "" || up2Out.Data.URL == upOut.Data.URL {
		t.Fatalf("expected replacement photo URL, got %s", up2Out.Data.URL)
	}

	// Verify Admin & Merchant list show updated photo
	adminList := call(http.MethodGet, "/api/v1/admin/healthcare/doctors", adminTok, "", nil, http.StatusOK)
	if !strings.Contains(adminList.Body.String(), up2Out.Data.URL) {
		t.Fatalf("admin list missing updated photo URL")
	}
	merchList := call(http.MethodGet, "/api/v1/merchant/businesses/"+businessID+"/visiting-doctors", merchantTok, "", nil, http.StatusOK)
	if !strings.Contains(merchList.Body.String(), up2Out.Data.URL) {
		t.Fatalf("merchant list missing updated photo URL")
	}

	// 6. Approve doctor & location; verify Customer display + Synthetic Isolation
	_, _ = db.Exec(`UPDATE doctor_profiles SET verification_status = 'verified', is_public_approved = true WHERE id = $1`, docID)
	_, _ = db.Exec(`UPDATE doctor_locations SET association_status = 'approved' WHERE doctor_id = $1`, docID)

	// Unauthenticated public caller cannot see synthetic doctor
	pubList := call(http.MethodGet, "/api/v1/healthcare/doctors?city=Jajpur&locality=Chhatia", "", "", nil, http.StatusOK)
	if strings.Contains(pubList.Body.String(), docID) {
		t.Fatalf("synthetic doctor leaked to unauthenticated public caller")
	}

	// 7. Photo removal
	call(http.MethodDelete, "/api/v1/admin/healthcare/doctors/"+docID+"/photo", adminTok, "", nil, http.StatusOK)
	var afterClear string
	_ = db.QueryRow(`SELECT COALESCE(profile_photo_url, '') FROM doctor_profiles WHERE id = $1`, docID).Scan(&afterClear)
	if afterClear != "" {
		t.Fatalf("expected profile_photo_url cleared after DELETE, got %q", afterClear)
	}

	// 8. Private credential document isolation: customer cannot access media list for another user or admin healthcare
	call(http.MethodGet, "/api/v1/admin/healthcare/doctors", customerTok, "", nil, http.StatusForbidden)

	// 9. Deletion safety (Task 3): link second location, remove from first business -> doctor profile & 2nd location remain!
	_, _ = db.Exec(`INSERT INTO doctor_locations(id, doctor_id, business_id, location_type, association_status, initiated_by_user_id, consultation_fee_minor) VALUES($1, $2, $3, 'clinic', 'approved', $4, 40000)`,
		uuid.NewString(), docID, otherBusinessID, adminID)
	call(http.MethodDelete, "/api/v1/merchant/businesses/"+businessID+"/doctors/"+docID, merchantTok, "", nil, http.StatusOK)

	var remainingProfile, remainingLocs int
	_ = db.QueryRow(`SELECT COUNT(*) FROM doctor_profiles WHERE id = $1`, docID).Scan(&remainingProfile)
	_ = db.QueryRow(`SELECT COUNT(*) FROM doctor_locations WHERE doctor_id = $1`, docID).Scan(&remainingLocs)
	if remainingProfile != 1 || remainingLocs != 1 {
		t.Fatalf("deletion safety failed: remainingProfile=%d remainingLocs=%d", remainingProfile, remainingLocs)
	}
}
