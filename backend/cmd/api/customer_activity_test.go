package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/discovery"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/pkg/config"
)

// TestCustomerActivityBuyBookAgain covers Phase 8C.8: buy-again
// revalidation (price/stock/eligibility), book-again professional
// eligibility, the unified activity timeline (order/service/appointment
// union, invoice flag, ordering), and cross-account isolation.
func TestCustomerActivityBuyBookAgain(t *testing.T) {
	db, _, _, customerA, customerB, businessID, businessBID, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS professional_profiles(business_id UUID PRIMARY KEY, accepts_requests BOOLEAN NOT NULL DEFAULT false, service_radius_m INT NOT NULL DEFAULT 5000, experience_years INT, service_description TEXT);
		CREATE TABLE IF NOT EXISTS billing_documents(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), order_id UUID NOT NULL, customer_user_id UUID NOT NULL, pdf_status TEXT NOT NULL DEFAULT 'pending');
		CREATE TABLE IF NOT EXISTS specializations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), name_en TEXT NOT NULL DEFAULT '');
		CREATE TABLE IF NOT EXISTS doctor_profiles(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), full_name TEXT NOT NULL, qualifications TEXT NOT NULL DEFAULT '', profile_photo_url TEXT, primary_specialization_id UUID NOT NULL, verification_status TEXT NOT NULL DEFAULT 'pending_verification', operational_status TEXT NOT NULL DEFAULT 'active', is_public_approved BOOLEAN NOT NULL DEFAULT false);
		CREATE TABLE IF NOT EXISTS doctor_locations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(), doctor_id UUID NOT NULL, business_id UUID NOT NULL, location_type TEXT NOT NULL DEFAULT 'clinic', consultation_fee_minor INTEGER NOT NULL DEFAULT 0, association_status TEXT NOT NULL DEFAULT 'pending_doctor_consent', is_active BOOLEAN NOT NULL DEFAULT true, UNIQUE(doctor_id,business_id));
		ALTER TABLE service_requests ADD COLUMN IF NOT EXISTS doctor_id UUID;
		ALTER TABLE service_requests ADD COLUMN IF NOT EXISTS doctor_location_id UUID;
		ALTER TABLE service_requests ADD COLUMN IF NOT EXISTS requested_for TIMESTAMPTZ;
		ALTER TABLE service_requests ADD COLUMN IF NOT EXISTS consultation_fee_minor INTEGER;
		ALTER TABLE service_requests ADD COLUMN IF NOT EXISTS reference_code TEXT;
	`); err != nil {
		t.Skipf("activity prerequisites unavailable: %v", err)
	}
	cfg := &config.Config{Env: "test", JWTSecret: "integration-test-secret-with-over-32-characters"}
	authSvc := auth.NewService(db, cfg)
	router := setupRouter(authSvc, discovery.NewService(db, cfg), nil, nil, notifications.NewHub(db.DB), nil, nil)
	tokA := quoteTestToken(t, cfg.JWTSecret, customerA)
	tokB := quoteTestToken(t, cfg.JWTSecret, customerB)

	// Products: one in stock, one out of stock (must drop out of buy-again).
	p1 := uuid.NewString()
	p2 := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO products(id,business_id,name,price,currency,is_published,stock_status,available_quantity) VALUES($1,$2,'Activity Rice',300,'INR',true,'in_stock',10),($3,$2,'Activity Gone',150,'INR',true,'out_of_stock',0)`, p1, businessID, p2); err != nil {
		t.Fatal(err)
	}
	orderID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO customer_orders(id,customer_user_id,business_id,order_type,status,item_total,delivery_fee,tax_amount,grand_total,reference_code) VALUES($1,$2,$3,'food_delivery','completed',450,0,0,450,'ACT-ORDER-1')`, orderID, customerA, businessID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO customer_order_items(order_id,product_id,product_name,unit_price,quantity) VALUES($1,$2,'Activity Rice',300,1),($1,$3,'Activity Gone',150,1)`, orderID, p1, p2); err != nil {
		t.Fatal(err)
	}
	// Price change after purchase: buy-again must show CURRENT price.
	if _, err := db.Exec(`UPDATE products SET price=350 WHERE id=$1`, p1); err != nil {
		t.Fatal(err)
	}
	// Invoice generated for the order.
	if _, err := db.Exec(`INSERT INTO billing_documents(order_id,customer_user_id,pdf_status) VALUES($1,$2,'generated')`, orderID, customerA); err != nil {
		t.Fatal(err)
	}

	// Services: A accepts requests, B does not.
	if _, err := db.Exec(`INSERT INTO professional_profiles(business_id,accepts_requests) VALUES($1,true),($2,false) ON CONFLICT (business_id) DO UPDATE SET accepts_requests=EXCLUDED.accepts_requests`, businessID, businessBID); err != nil {
		t.Fatal(err)
	}
	s1 := uuid.NewString()
	s2 := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO services(id,business_id,name,service_category_slug,is_active,pricing_model,price_minor,indicative_price_min,indicative_price_max) VALUES($1,$2,'Activity AC Service','ac_repair',true,'fixed',59900,599,899),($3,$4,'Activity Closed Service','plumber',true,'fixed',10000,100,200)`, s1, businessID, s2, businessBID); err != nil {
		t.Fatal(err)
	}
	req1 := uuid.NewString()
	req2 := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO service_requests(id,customer_user_id,business_id,service_id,description,status) VALUES($1,$2,$3,$4,'done','completed'),($5,$2,$6,$7,'done','completed')`, req1, customerA, businessID, s1, req2, businessBID, s2); err != nil {
		t.Fatal(err)
	}

	// Doctor appointment (service_request with doctor_id).
	specID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO specializations(id,name_en) VALUES($1,'Cardiology') ON CONFLICT DO NOTHING`, specID); err != nil {
		t.Fatal(err)
	}
	docID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO doctor_profiles(id,full_name,qualifications,primary_specialization_id,verification_status,is_public_approved) VALUES($1,'Dr Activity','MBBS',$2,'verified',true)`, docID, specID); err != nil {
		t.Fatal(err)
	}
	locID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO doctor_locations(id,doctor_id,business_id,location_type,consultation_fee_minor,association_status,is_active) VALUES($1,$2,$3,'clinic',50000,'approved',true)`, locID, docID, businessID); err != nil {
		t.Fatal(err)
	}
	apptID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO service_requests(id,customer_user_id,business_id,doctor_id,doctor_location_id,description,status,requested_for,consultation_fee_minor) VALUES($1,$2,$3,$4,$5,'visit','confirmed', now() + interval '2 days', 50000)`, apptID, customerA, businessID, docID, locID); err != nil {
		t.Fatalf("appointment seed: %v", err)
	}

	call := func(path, token string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	decodeList := func(rec *httptest.ResponseRecorder) []map[string]interface{} {
		t.Helper()
		var env struct {
			Data []map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		return env.Data
	}
	byID := func(rows []map[string]interface{}, key, id string) map[string]interface{} {
		for _, r := range rows {
			if r[key] == id {
				return r
			}
		}
		return nil
	}

	// Buy again: current price, in-stock only.
	rec := call("/api/v1/customer/buy-again", tokA)
	if rec.Code != http.StatusOK {
		t.Fatalf("buy-again = %d: %s", rec.Code, rec.Body)
	}
	buy := decodeList(rec)
	if got := byID(buy, "product_id", p1); got == nil {
		t.Fatalf("buy-again missing in-stock product: %s", rec.Body)
	} else if got["price"] != float64(350) {
		t.Fatalf("buy-again price=%v, want current 350", got["price"])
	}
	if byID(buy, "product_id", p2) != nil {
		t.Fatalf("out-of-stock product leaked into buy-again: %s", rec.Body)
	}

	// Book again: accepting professional only.
	rec = call("/api/v1/customer/book-again", tokA)
	if rec.Code != http.StatusOK {
		t.Fatalf("book-again = %d: %s", rec.Code, rec.Body)
	}
	book := decodeList(rec)
	if byID(book, "service_id", s1) == nil {
		t.Fatalf("book-again missing eligible service: %s", rec.Body)
	}
	if byID(book, "service_id", s2) != nil {
		t.Fatalf("non-accepting professional's service leaked: %s", rec.Body)
	}

	// Activity timeline: kinds, invoice flag, ordering.
	rec = call("/api/v1/customer/activity?limit=50", tokA)
	if rec.Code != http.StatusOK {
		t.Fatalf("activity = %d: %s", rec.Code, rec.Body)
	}
	acts := decodeList(rec)
	order := byID(acts, "id", orderID)
	if order == nil || order["kind"] != "order" {
		t.Fatalf("timeline missing order: %s", rec.Body)
	}
	if order["has_invoice"] != true {
		t.Fatalf("order has_invoice=%v, want true: %s", order["has_invoice"], rec.Body)
	}
	if order["reference_code"] != "ACT-ORDER-1" {
		t.Fatalf("order reference=%v", order["reference_code"])
	}
	if svc := byID(acts, "id", req1); svc == nil || svc["kind"] != "service" {
		t.Fatalf("timeline missing service request: %s", rec.Body)
	}
	if appt := byID(acts, "id", apptID); appt == nil || appt["kind"] != "appointment" {
		t.Fatalf("timeline missing appointment: %s", rec.Body)
	} else if appt["title"] != "Dr Activity" {
		t.Fatalf("appointment title=%v", appt["title"])
	}
	// Non-increasing occurred_at order.
	prev := time.Time{}
	for i, a := range acts {
		ts, err := time.Parse(time.RFC3339, a["occurred_at"].(string))
		if err != nil {
			t.Fatalf("occurred_at parse: %v", err)
		}
		if i > 0 && ts.After(prev) {
			t.Fatalf("timeline not desc-sorted at %d: %s", i, rec.Body)
		}
		prev = ts
	}

	// Cross-account: B sees none of A's items.
	recB := call("/api/v1/customer/activity?limit=50", tokB)
	if byID(decodeList(recB), "id", orderID) != nil {
		t.Fatalf("cross-account leak in activity: %s", recB.Body)
	}
	recB = call("/api/v1/customer/buy-again", tokB)
	if byID(decodeList(recB), "product_id", p1) != nil {
		t.Fatalf("cross-account leak in buy-again: %s", recB.Body)
	}

	// Validation + auth.
	if rec := call("/api/v1/customer/activity?limit=0", tokA); rec.Code != http.StatusBadRequest {
		t.Fatalf("limit=0 = %d, want 400", rec.Code)
	}
	if rec := call("/api/v1/customer/activity?limit=abc", tokA); rec.Code != http.StatusBadRequest {
		t.Fatalf("limit=abc = %d, want 400", rec.Code)
	}
	if rec := call("/api/v1/customer/activity", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated activity = %d, want 401", rec.Code)
	}
}
