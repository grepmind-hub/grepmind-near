package billing

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/pkg/database"
)

// Exercises the invoice created by an already-completed isolated order, not a
// replacement invoice fixture. Requires a private isolated MinIO endpoint.
func TestExistingSyntheticOrderPrivatePDFPostGIS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" || os.Getenv("MINIO_ENDPOINT") == "" {
		t.Skip("requires completed isolated lifecycle and private MinIO")
	}
	db, err := database.Open(dsn, 4, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var row struct {
		Doc      string `db:"doc"`
		Order    string `db:"order_id"`
		Customer string `db:"customer_id"`
		Number   string `db:"document_number"`
		Issuer   string `db:"issuer_type"`
		Total    int64  `db:"grand_total_minor"`
		Tax      int64  `db:"total_tax_minor"`
	}
	err = db.Get(&row, `SELECT d.id::text doc,o.id::text order_id,o.customer_user_id::text customer_id,d.document_number,d.issuer_type,d.grand_total_minor,d.total_tax_minor FROM billing_documents d JOIN customer_orders o ON o.id=d.order_id JOIN order_tax_snapshots s ON s.id=d.order_tax_snapshot_id AND s.order_id=o.id WHERE d.is_synthetic_qa AND s.is_synthetic_qa AND o.status='delivered' AND d.status='issued' ORDER BY o.created_at LIMIT 1`)
	if err != nil {
		t.Fatal(err)
	}
	if row.Number == "" || row.Issuer == "" || row.Total <= 0 || row.Tax < 0 {
		t.Fatal("invoice identity or totals missing")
	}
	var admin string
	if err = db.Get(&admin, `SELECT id::text FROM users WHERE phone_e164='+910000000000' AND status='active'`); err != nil {
		t.Fatal(err)
	}
	svc := NewService(db)
	key, sha, err := svc.GeneratePDFForDocument(context.Background(), row.Doc, admin)
	if err != nil || key == "" || len(sha) != 64 {
		t.Fatalf("private PDF generation failed: %v", err)
	}
	w := httptest.NewRecorder()
	svc.DownloadDocumentPDF(w, httptest.NewRequest(http.MethodGet, "/", nil), row.Customer, row.Doc, "customer", row.Customer)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF-")) || !bytes.Contains(w.Body.Bytes(), []byte(row.Number)) || !bytes.Contains(w.Body.Bytes(), []byte(row.Order)) {
		t.Fatal("owning customer did not receive the linked invoice PDF")
	}
	denied := httptest.NewRecorder()
	other := uuid.NewString()
	svc.DownloadDocumentPDF(denied, httptest.NewRequest(http.MethodGet, "/", nil), other, row.Doc, "customer", other)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("cross-customer download status=%d", denied.Code)
	}
}
