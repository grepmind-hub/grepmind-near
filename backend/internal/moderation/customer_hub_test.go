package moderation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"grepmind-near/backend/pkg/database"
)

func TestCustomerHubReadsPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set")
	}
	db, err := database.Open(dsn, 1, 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const owner = "00000000-0000-0000-0000-000000000001"
	const merchant = "00000000-0000-0000-0000-000000000002"
	const otherCustomer = "00000000-0000-0000-0000-000000000003"
	const order = "00000000-0000-0000-0000-000000000004"
	// Temporary tables shadow the application tables only for this connection.
	for _, query := range []string{
		`CREATE TEMP TABLE users (id uuid, display_name text, phone_e164 text, email text, status text, preferred_language text, created_at timestamptz DEFAULT now(), updated_at timestamptz DEFAULT now(), password_hash text)`,
		`INSERT INTO users(id,display_name,phone_e164,password_hash) VALUES ('00000000-0000-0000-0000-000000000001','ଅଜୟ','+919999000111','excluded-field'), ('00000000-0000-0000-0000-000000000002','Merchant','+919999000222','excluded-field')`,
		`CREATE TEMP TABLE user_roles (user_id uuid, role text)`,
		`INSERT INTO user_roles VALUES ('00000000-0000-0000-0000-000000000001','customer'),('00000000-0000-0000-0000-000000000001','rider'),('00000000-0000-0000-0000-000000000002','merchant')`,
		`INSERT INTO user_roles VALUES ('00000000-0000-0000-0000-000000000003','customer')`,
		`CREATE TEMP TABLE businesses (id int, name text, locality text, city text, category_slug text, status text)`,
		`INSERT INTO businesses VALUES (1,'Fixture Shop','Kuanpal','Cuttack','grocery','approved')`,
		`CREATE TEMP TABLE categories (slug text, name text)`,
		`INSERT INTO categories VALUES ('grocery','Grocery')`,
		`CREATE TEMP TABLE customer_orders (id uuid, customer_user_id uuid, business_id int, reference_code text, order_type text, status text DEFAULT 'placed', fulfillment_type text, payment_method text, payment_status text, grand_total numeric, currency char(3), reservation_at timestamptz, created_at timestamptz DEFAULT now(), updated_at timestamptz DEFAULT now())`,
		`INSERT INTO customer_orders (id,customer_user_id,business_id,reference_code,grand_total,currency) VALUES ('00000000-0000-0000-0000-000000000004','00000000-0000-0000-0000-000000000001',1,'GN-FIXTURE',150,'INR')`,
		`CREATE TEMP TABLE customer_order_items (order_id uuid, product_id int, product_name text, quantity int, unit_price numeric)`,
		`INSERT INTO customer_order_items VALUES ('00000000-0000-0000-0000-000000000004',1,'Rice',1,100)`,
		`CREATE TEMP TABLE platform_customer_order_items (order_id uuid, variant_id int, product_name text, variant_name text, quantity int, unit_price_minor bigint)`,
		`INSERT INTO platform_customer_order_items VALUES ('00000000-0000-0000-0000-000000000004',2,'Milk','500 ml',1,5000)`,
		`CREATE TEMP TABLE customer_order_status_events (id int, order_id uuid, status text, event_kind text, created_at timestamptz DEFAULT now())`,
		`INSERT INTO customer_order_status_events (id,order_id,status,event_kind) VALUES (1,'00000000-0000-0000-0000-000000000004','placed','history_snapshot')`,
		`CREATE TEMP TABLE delivery_jobs (id int, order_id uuid, state text, execution_state text)`,
		`INSERT INTO delivery_jobs VALUES (1,'00000000-0000-0000-0000-000000000004','assigned','returned')`,
		`CREATE TEMP TABLE delivery_execution_events (id int, job_id int, event_type text, to_state text, created_at timestamptz DEFAULT now())`,
		`INSERT INTO delivery_execution_events (id,job_id,event_type,to_state) VALUES (1,1,'return_received','returned')`,
		`CREATE TEMP TABLE delivery_exceptions (id int, job_id int, exception_type text, state text, created_at timestamptz DEFAULT now(), resolved_at timestamptz)`,
		`INSERT INTO delivery_exceptions (id,job_id,exception_type,state) VALUES (1,1,'customer_unreachable','resolved')`,
		`CREATE TEMP TABLE delivery_return_receipts (job_id int, received_at timestamptz, inventory_disposition text, finalized_at timestamptz)`,
		`INSERT INTO delivery_return_receipts VALUES (1,now(),'restockable',now())`,
		`CREATE TEMP TABLE favorites (user_id uuid, business_id int, created_at timestamptz DEFAULT now())`,
		`INSERT INTO favorites(user_id,business_id) VALUES ('00000000-0000-0000-0000-000000000001',1)`,
		`CREATE TEMP TABLE services (id int, name text)`,
		`CREATE TEMP TABLE service_requests (id int, customer_user_id uuid, business_id int, service_id int, description text, status text DEFAULT 'requested', requested_for timestamptz, created_at timestamptz DEFAULT now(), updated_at timestamptz DEFAULT now())`,
		`INSERT INTO service_requests (id,customer_user_id,business_id,description) VALUES (1,'00000000-0000-0000-0000-000000000001',1,'Fixture appointment')`,
		`CREATE TEMP TABLE unserved_location_demand (id int, user_id uuid, query text, locality text, city text, created_at timestamptz DEFAULT now())`,
		`INSERT INTO unserved_location_demand(id,user_id,query) VALUES (1,'00000000-0000-0000-0000-000000000001','Plumber'),(2,null,'Unlinked query'),(3,'00000000-0000-0000-0000-000000000002','Other account query')`,
		`CREATE TEMP TABLE customer_addresses (id int, customer_user_id uuid, label text, locality text, city text, state text, postal_code text, is_default bool, updated_at timestamptz DEFAULT now(), address_line1 text)`,
		`INSERT INTO customer_addresses (id,customer_user_id,label,address_line1) VALUES (1,'00000000-0000-0000-0000-000000000001','Home','excluded-street')`,
		`CREATE TEMP TABLE reports (id int, reporter_user_id uuid, target_type text, reason text, status text, created_at timestamptz DEFAULT now(), resolved_at timestamptz, resolution_reason text)`,
		`INSERT INTO reports(id,reporter_user_id,reason,status) VALUES (1,'00000000-0000-0000-0000-000000000001','Open fixture report','open'),(2,'00000000-0000-0000-0000-000000000001','Closed fixture report','dismissed')`,
		`INSERT INTO customer_orders (id,customer_user_id,business_id,reference_code)
			VALUES ('00000000-0000-0000-0000-000000000005','00000000-0000-0000-0000-000000000003',1,'GN-FOREIGN')`,
		`CREATE TEMP TABLE notifications (id int, user_id uuid, title text, body text, event_type text, reference_id text, payload jsonb, is_read bool, created_at timestamptz DEFAULT now())`,
		`INSERT INTO notifications (id,user_id,title,body,event_type,reference_id,payload,is_read) VALUES
			(1,'00000000-0000-0000-0000-000000000001','Fixture order update','excluded-body','order.status',NULL,'{"order_id":"00000000-0000-0000-0000-000000000004","private":"excluded-payload"}',true),
			(2,'00000000-0000-0000-0000-000000000001','Fixture service update','excluded-body','service_request.status_updated','1','{"order_id":"00000000-0000-0000-0000-000000000005"}',false),
			(3,'00000000-0000-0000-0000-000000000003','excluded-other-account',NULL,'order.status',NULL,'{}',false),
			(4,NULL,'excluded-business-only',NULL,'order.status',NULL,'{}',false)`,
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewService(db, nil)
	req := httptest.NewRequest(http.MethodGet, "/admin/customer-hub", nil)
	req.Header.Set("X-Admin-Customer-Search", url.PathEscape("ଅଜୟ"))
	rec := httptest.NewRecorder()
	svc.AdminCustomerHub(rec, req)
	assertPage := func(rec *httptest.ResponseRecorder, text string) {
		t.Helper()
		var payload struct {
			Data []json.RawMessage
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil || rec.Code != 200 || len(payload.Data) != 1 || !strings.Contains(rec.Body.String(), text) {
			t.Fatalf("wanted one row containing %q, got HTTP %d %s", text, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("customer response missing no-store")
		}
	}
	assertPage(rec, owner)
	if strings.Contains(rec.Body.String(), "excluded-field") {
		t.Fatal("customer directory exposed a credential field")
	}
	for section, fixture := range map[string]string{
		"orders": "Milk", "saved-businesses": "Fixture Shop", "service-requests": "Fixture appointment",
		"searches": "Plumber", "addresses": "Home",
	} {
		req := httptest.NewRequest(http.MethodGet, "/admin/customer-hub", nil)
		req.SetPathValue("id", owner)
		req.SetPathValue("section", section)
		rec := httptest.NewRecorder()
		svc.AdminCustomerHubRecords(rec, req)
		assertPage(rec, fixture)
		if section == "orders" && !strings.Contains(rec.Body.String(), "Rice") {
			t.Fatal("merchant order line item missing")
		}
		if strings.Contains(rec.Body.String(), "excluded-street") {
			t.Fatal("precise address unexpectedly exposed")
		}
	}
	req.SetPathValue("id", owner)
	req.SetPathValue("section", "notifications")
	rec = httptest.NewRecorder()
	svc.AdminCustomerHubRecords(rec, req)
	var notifications struct {
		Data []struct {
			Title   string  `json:"title"`
			Read    bool    `json:"is_read"`
			Order   *string `json:"order_reference"`
			Service *string `json:"service_request_id"`
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &notifications); err != nil || rec.Code != 200 || len(notifications.Data) != 2 {
		t.Fatalf("unexpected notification history: HTTP %d %s", rec.Code, rec.Body.String())
	}
	service, orderNotification := notifications.Data[0], notifications.Data[1]
	if service.Title != "Fixture service update" || service.Read || service.Order != nil || service.Service == nil || *service.Service != "1" ||
		orderNotification.Title != "Fixture order update" || !orderNotification.Read || orderNotification.Order == nil || *orderNotification.Order != "GN-FIXTURE" || orderNotification.Service != nil {
		t.Fatalf("unexpected notification metadata: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "excluded-") || strings.Contains(rec.Body.String(), "GN-FOREIGN") {
		t.Fatal("notification history exposed unrelated data or internal message fields")
	}
	var stillUnread bool
	if err := db.Get(&stillUnread, `SELECT NOT is_read FROM notifications WHERE id=2`); err != nil || !stillUnread {
		t.Fatalf("reading customer notifications changed their stored read status: %v", err)
	}
	req.SetPathValue("id", merchant)
	req.SetPathValue("section", "orders")
	rec = httptest.NewRecorder()
	svc.AdminCustomerHubRecords(rec, req)
	if rec.Code != 404 {
		t.Fatalf("non-customer details returned HTTP %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/admin/customer-hub?filter=open", nil)
	req.SetPathValue("id", owner)
	req.SetPathValue("section", "reports")
	rec = httptest.NewRecorder()
	svc.AdminCustomerHubRecords(rec, req)
	assertPage(rec, "Open fixture report")
	rec = httptest.NewRecorder()
	svc.AdminCustomerHubProfile(rec, req)
	var profile struct {
		Data struct {
			ActiveOrders int             `json:"active_orders"`
			OpenServices int             `json:"open_service_requests"`
			OpenReports  int             `json:"open_reports"`
			Latest       json.RawMessage `json:"latest_activity"`
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &profile); err != nil || rec.Code != 200 || profile.Data.ActiveOrders != 1 ||
		profile.Data.OpenServices != 1 || profile.Data.OpenReports != 1 || !strings.Contains(string(profile.Data.Latest), "section") {
		t.Fatalf("unexpected profile summary: %s", rec.Body.String())
	}
	req.SetPathValue("orderId", order)
	for _, test := range []struct {
		handler  http.HandlerFunc
		fixtures []string
	}{
		{svc.AdminCustomerHubOrder, []string{"GN-FIXTURE", "history_snapshot"}},
		{svc.AdminCustomerHubDelivery, []string{"customer_unreachable", "return_received", "restockable"}},
	} {
		req.SetPathValue("id", owner)
		rec = httptest.NewRecorder()
		test.handler(rec, req)
		for _, fixture := range test.fixtures {
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), fixture) {
				t.Fatalf("missing %q from HTTP %d %s", fixture, rec.Code, rec.Body.String())
			}
		}
		req.SetPathValue("id", otherCustomer)
		rec = httptest.NewRecorder()
		test.handler(rec, req)
		if rec.Code != 404 {
			t.Fatalf("order detail under the wrong customer returned HTTP %d", rec.Code)
		}
	}

	for _, query := range []string{
		`UPDATE customer_orders SET created_at='2026-11-27 18:30:00Z' WHERE reference_code='GN-FIXTURE'`,
		`INSERT INTO customer_orders(id,customer_user_id,business_id,reference_code,status,created_at) VALUES
			('00000000-0000-0000-0000-000000000006','00000000-0000-0000-0000-000000000001',1,'GN-PREVIOUS','placed','2026-11-27 18:29:59Z'),
			('00000000-0000-0000-0000-000000000007','00000000-0000-0000-0000-000000000001',1,'GN-NEXT','placed','2026-11-28 18:30:00Z'),
			('00000000-0000-0000-0000-000000000008','00000000-0000-0000-0000-000000000001',1,'GN-RETURNED','returned','2026-11-28 18:29:59Z')`,
		`INSERT INTO service_requests(id,customer_user_id,business_id,description,status,created_at) VALUES
			(2,'00000000-0000-0000-0000-000000000001',1,'Completed fixture','completed','2026-11-28 18:29:59Z'),
			(3,'00000000-0000-0000-0000-000000000001',1,'Earlier completed fixture','completed','2026-11-27 18:29:59Z')`,
		`UPDATE reports SET created_at='2026-11-28 18:29:59Z' WHERE id=2`,
		`INSERT INTO reports(id,reporter_user_id,reason,status,created_at) VALUES
			(3,'00000000-0000-0000-0000-000000000001','Following day report','dismissed','2026-11-28 18:30:00Z')`,
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct{ section, params, fixture string }{
		{"orders", "status=placed&from=2026-11-28&to=2026-11-28", "GN-FIXTURE"},
		{"service-requests", "status=completed&from=2026-11-28", "Completed fixture"},
		{"reports", "status=dismissed&to=2026-11-28", "Closed fixture report"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/admin/customer-hub?"+test.params, nil)
		req.SetPathValue("id", owner)
		req.SetPathValue("section", test.section)
		rec := httptest.NewRecorder()
		svc.AdminCustomerHubRecords(rec, req)
		assertPage(rec, test.fixture)
	}
	for _, test := range []struct{ section, params string }{
		{"orders", "status=action_taken"},
		{"reports", "from=2026-11-29&to=2026-11-28"},
		{"service-requests", "from=2026-02-30"},
		{"notifications", "to=2026-11-28"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/admin/customer-hub?"+test.params, nil)
		req.SetPathValue("id", owner)
		req.SetPathValue("section", test.section)
		rec := httptest.NewRecorder()
		svc.AdminCustomerHubRecords(rec, req)
		if rec.Code != 400 {
			t.Fatalf("invalid %s filter %s returned HTTP %d", test.section, test.params, rec.Code)
		}
	}
}
