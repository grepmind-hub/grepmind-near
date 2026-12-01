package moderation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"grepmind-near/backend/pkg/database"
)

func TestAdminSearchTerms(t *testing.T) {
	for _, tt := range []struct{ input, code, phone string }{
		{" ar-1000 ", "AR-1000", ""},
		{"gn-c9f246da", "GN-C9F246DA", ""},
		{"+91 (99990) 00101", "", "+919999000101"},
		{"99990-00101", "", "+919999000101"},
		{"99990", "", ""},
		{strings.Repeat("A", 51), "", ""},
	} {
		code, phone := adminSearchTerms(tt.input)
		if code != tt.code || phone != tt.phone {
			t.Errorf("adminSearchTerms(%q) = (%q, %q), want (%q, %q)", tt.input, code, phone, tt.code, tt.phone)
		}
	}
}

func TestExecutiveReportRange(t *testing.T) {
	from, until, valid := adminDateRangeIST("2026-11-27", "2026-11-27")
	if !valid || from.UTC().Format(time.RFC3339) != "2026-11-26T18:30:00Z" || until.UTC().Format(time.RFC3339) != "2026-11-27T18:30:00Z" {
		t.Fatalf("unexpected inclusive IST date range: %v – %v, valid=%v", from, until, valid)
	}
	for _, dates := range [][2]string{{"2026-11-28", "2026-11-27"}, {"2026-02-30", ""}, {"", "2026-11-1"}} {
		if _, _, valid := adminDateRangeIST(dates[0], dates[1]); valid {
			t.Errorf("accepted invalid date range %v", dates)
		}
	}
}

func TestAdminDirectoryReadsPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set")
	}
	// Use temporary tables on a single connection. Existing databases and rows are untouched.
	db, err := database.Open(dsn, 1, 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const person = "00000000-0000-0000-0000-000000000001"
	for _, query := range []string{
		`CREATE TEMP TABLE users (id uuid, phone_e164 text, email text, display_name text, status text, created_at timestamptz DEFAULT now())`,
		`CREATE TEMP TABLE user_roles (user_id uuid, role text)`,
		`CREATE TEMP TABLE rider_profiles (id text, user_id uuid, rider_code text, display_name text, status text, created_at timestamptz, field_executive_id text)`,
		`CREATE TEMP TABLE businesses (id text, owner_user_id uuid, merchant_code text, name text, status text, created_at timestamptz, phone_e164 text, verification_status text, field_executive_id text)`,
		`CREATE TEMP TABLE field_executives (id text, user_id uuid, executive_code text, display_name text, is_active boolean, granted_at timestamptz)`,
		`CREATE TEMP TABLE customer_orders (id text, customer_user_id uuid, business_id text, reference_code text, status text, created_at timestamptz)`,
		`INSERT INTO users(id,phone_e164,email,display_name,status) VALUES ('person', '+919999000101','fixture@example.test','Fixture Customer','active')`,
		`INSERT INTO user_roles VALUES ('person','customer')`,
		`INSERT INTO field_executives VALUES ('executive', 'person', 'AFE-1000', 'Fixture Executive', true, '2026-11-26 00:00Z'),
			 ('revoked', 'other', 'AFE-1001', 'Former Executive', false, '2026-11-26 00:00Z')`,
		`INSERT INTO businesses VALUES
			('merchant', 'person', 'AM-1000', 'Fixture Shop', 'approved', '2026-11-27 18:29:59Z', null, 'verified', 'executive'),
			('pending', 'other', 'AM-1001', 'Fixture Pending Shop', 'approved', '2026-11-26 18:30:00Z', null, 'pending', 'executive'),
			('outside', 'other', 'AM-1002', 'Later Shop', 'approved', '2026-11-27 18:30:00Z', null, 'verified', 'executive')`,
		`INSERT INTO rider_profiles VALUES
			('rider', 'person', 'AR-1000', 'Fixture Rider', 'approved', '2026-11-27 00:00Z', 'executive'),
			('pending', 'other', 'AR-1001', 'Fixture Pending Rider', 'under_review', '2026-11-27 00:00Z', 'executive'),
			('draft', 'other', 'AR-1002', 'Fixture Draft Rider', 'draft', '2026-11-27 00:00Z', 'executive')`,
		`INSERT INTO customer_orders VALUES ('order', 'person', 'merchant', 'GN-C9F246DA', 'placed', '2026-11-27 10:00Z')`,
	} {
		query = strings.NewReplacer("'person'", "'"+person+"'", "'other'", "'00000000-0000-0000-0000-000000000002'").Replace(query)
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}

	svc := NewService(db, nil)
	for term, want := range map[string]int{"9999000101": 5, "FIXTURE@example.test": 5, person: 5, "AFE-1000": 1, "AM-1000": 1, "AR-1000": 1, "GN-C9F246DA": 1, "AM-9999": 0} {
		req := httptest.NewRequest(http.MethodGet, "/admin/search", nil)
		req.Header.Set("X-Admin-Search", term)
		rec := httptest.NewRecorder()
		svc.AdminSearch(rec, req)
		var result struct{ Data []adminSearchResult }
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || rec.Code != http.StatusOK || len(result.Data) != want {
			t.Fatalf("search %s: HTTP %d %s", term, rec.Code, rec.Body.String())
		}
		if want == 5 && (result.Data[0].Kind != "customer" || result.Data[4].Kind != "order") {
			t.Fatalf("customer should come first and order last: %+v", result.Data)
		}
	}

	rec := httptest.NewRecorder()
	svc.AdminExecutivePerformance(rec, httptest.NewRequest(http.MethodGet, "/admin/field-executives/performance?from=2026-11-27&to=2026-11-27", nil))
	var report struct{ Data []executivePerformanceRow }
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil || rec.Code != http.StatusOK || len(report.Data) != 2 {
		t.Fatalf("performance: HTTP %d %s", rec.Code, rec.Body.String())
	}
	row := report.Data[0]
	if row.Code != "AFE-1000" || row.MerchantsPending != 1 || row.MerchantsApproved != 1 || row.RidersPending != 1 || row.RidersApproved != 1 {
		t.Fatalf("unexpected executive breakdown: %+v", row)
	}
	if row := report.Data[1]; row.Active || row.MerchantsApproved != 0 || row.RidersApproved != 0 {
		t.Fatalf("expected revoked executive with no activity: %+v", row)
	}
}
