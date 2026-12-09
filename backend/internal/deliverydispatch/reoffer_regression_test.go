package deliverydispatch

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/pkg/config"
	"grepmind-near/backend/pkg/database"
)

// TestDeclinedRiderNotReofferedSameJob is the regression for the observed
// production loop: with a single eligible rider, declining (or letting
// expire) an offer exhausted the dispatch run, and the recovery scan
// immediately reopened the job with a new run — re-offering the same rider
// forever (FCM spam). A rider who declined/expired an offer for a job must
// never be offered that job again, across runs or sweeps.
func TestDeclinedRiderNotReofferedSameJob(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set")
	}
	if !strings.HasSuffix(databaseNameFromDSN(dsn), "_qa") && !strings.HasSuffix(databaseNameFromDSN(dsn), "_test") {
		t.Fatal("refusing delivery dispatch integration test: database name must end in _qa or _test")
	}
	db, err := database.Open(dsn, 8, 8, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	// Isolate this test's rider pool from leftover QA state.
	if _, err := db.ExecContext(ctx, `UPDATE rider_availability_sessions SET is_online=false,updated_at=now()`); err != nil {
		t.Fatalf("could not isolate QA rider availability: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE delivery_offers SET state='expired',responded_at=now() WHERE state='offered'`); err != nil {
		t.Fatalf("could not clear stale QA offers: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE delivery_assignments SET state='cancelled',ended_at=now() WHERE state='active'`); err != nil {
		t.Fatalf("could not clear stale QA assignments: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE delivery_dispatch_runs SET state='no_rider_available',completed_at=now() WHERE state='searching'`); err != nil {
		t.Fatalf("could not close stale QA dispatch runs: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE delivery_jobs SET state='cancelled',updated_at=now() WHERE state IN ('pending_dispatch','offered','no_rider_available')`); err != nil {
		t.Fatalf("could not close stale QA jobs: %v", err)
	}

	newID := func() string { return uuid.NewString() }
	customerID, merchantID, businessID := newID(), newID(), newID()
	riderID := newID()
	orderID, quoteID, addressID := newID(), newID(), newID()
	productID, variantID := newID(), newID()
	localityID := "02200000-0000-4000-8000-000000000101" // Cuttack → Kuanpal

	queries := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users(id,phone_e164,display_name,status) VALUES($1,$2,$3,'active')`, []any{customerID, "+91" + phoneSuffix(), "QA Reoffer Customer"}},
		{`INSERT INTO user_roles(user_id,role) VALUES($1,'customer')`, []any{customerID}},
		{`INSERT INTO users(id,phone_e164,display_name,status) VALUES($1,$2,$3,'active')`, []any{merchantID, "+91" + phoneSuffix(), "QA Reoffer Merchant"}},
		{`INSERT INTO user_roles(user_id,role) VALUES($1,'merchant')`, []any{merchantID}},
		{`INSERT INTO businesses(id,owner_user_id,name,slug,description,category_slug,phone_e164,address_text,locality,city,postal_code,location,status,verification_status,is_synthetic) VALUES($1,$2,'QA Reoffer Partner',$3,'Disposable QA fulfillment partner','restaurant',$4,'QA partner pickup '||$3,'Kuanpal','Cuttack','754082',ST_SetSRID(ST_MakePoint(85.75,20.45)::geography,4326),'approved','verified',true)`, []any{businessID, merchantID, "qa-reoffer-" + uuid.NewString(), "+91" + phoneSuffix()}},
		{`INSERT INTO platform_partner_delivery_localities(business_id,locality_id,is_active) VALUES($1,$2,true)`, []any{businessID, localityID}},
		{`INSERT INTO users(id,phone_e164,display_name,status) VALUES($1,$2,$3,'active')`, []any{riderID, "+91" + phoneSuffix(), "QA Reoffer Rider"}},
		{`INSERT INTO user_roles(user_id,role) VALUES($1,'rider')`, []any{riderID}},
		{`INSERT INTO rider_profiles(user_id,display_name,vehicle_type,status) VALUES($1,'QA Reoffer Rider','two_wheeler','approved')`, []any{riderID}},
		{`INSERT INTO rider_documents(rider_profile_id,requirement_id,bucket,object_key,content_type,size_bytes,sha256,review_status,reviewed_at)
			SELECT p.id,q.id,'qa-fixture',p.id::text||'/'||q.id::text,'image/png',1,sha256(convert_to(p.id::text||q.id::text,'UTF8')),'accepted',now()
			FROM rider_profiles p JOIN rider_document_requirements q ON q.is_active AND q.is_required AND q.vehicle_type IN ('any',p.vehicle_type)
			WHERE p.user_id = $1`, []any{riderID}},
		{`INSERT INTO rider_profile_localities(rider_profile_id,locality_id,status) SELECT id,$2,'approved' FROM rider_profiles WHERE user_id = $1`, []any{riderID, localityID}},
		{`INSERT INTO rider_availability_sessions(rider_user_id,is_online,lease_expires_at,last_heartbeat_at) VALUES($1,true,now()+interval '10 minutes',now())`, []any{riderID}},
		{`INSERT INTO customer_addresses(id,customer_user_id,label,recipient_name,address_line1,locality,city,state,postal_code,contact_phone,is_default,delivery_locality_id) VALUES($1,$2,'QA','QA Customer','QA House 1','Kuanpal','Cuttack','Odisha','754082',$3,true,$4)`, []any{addressID, customerID, "+91" + phoneSuffix(), localityID}},
		{`INSERT INTO platform_checkout_quotes(id,customer_user_id,vertical,locality_id,service_date,address_id,address_updated_at,partner_business_id,items,item_subtotal_minor,delivery_fee_minor,tax_minor,grand_total_minor,expires_at) SELECT $1,$2,'food',$3,CURRENT_DATE,$4,updated_at,$5,'[{}]'::jsonb,10000,0,0,10000,now()+interval '5 minutes' FROM customer_addresses WHERE id=$4`, []any{quoteID, customerID, localityID, addressID, businessID}},
		{`INSERT INTO customer_orders(id,customer_user_id,business_id,order_type,status,fulfillment_type,item_total,grand_total,reference_code,order_source,platform_vertical,delivery_locality_id,platform_checkout_quote_id,delivery_address_snapshot) VALUES($1,$2,$3,'platform_order','placed','delivery',100,100,$4,'platform_catalog','food',$5,$6,'{"address_line1":"QA House","locality":"Kuanpal","city":"Cuttack","state":"Odisha","postal_code":"754082","recipient_name":"QA Customer"}'::jsonb)`, []any{orderID, customerID, businessID, "QA-REOFFER-"+uuid.NewString(), localityID, quoteID}},
		{`INSERT INTO platform_catalog_products(id,sku,category_id,name,status) SELECT $1,$2,id,'QA Reoffer Dish','active' FROM platform_catalog_categories WHERE vertical='food' AND slug='food'`, []any{productID, "qa-reoffer-" + uuid.NewString()}},
		{`INSERT INTO platform_catalog_variants(id,product_id,sku,name,unit_label,price_minor) VALUES($1,$2,$3,'QA Portion','1 serving',10000)`, []any{variantID, productID, "qa-reoffer-variant-" + uuid.NewString()}},
		{`INSERT INTO platform_customer_order_items(order_id,product_id,variant_id,vertical,product_name,variant_name,unit_label,unit_price_minor,quantity,price_revision) VALUES($1,$2,$3,'food','QA Reoffer Dish','QA Portion','1 serving',10000,1,1)`, []any{orderID, productID, variantID}},
		{`UPDATE platform_checkout_quotes SET consumed_order_id=$1 WHERE id=$2`, []any{orderID, quoteID}},
		{`UPDATE customer_orders SET status='accepted' WHERE id=$1`, []any{orderID}},
		{`UPDATE customer_orders SET status='preparing' WHERE id=$1`, []any{orderID}},
		{`UPDATE customer_orders SET status='ready_for_pickup' WHERE id=$1`, []any{orderID}},
	}
	for _, item := range queries {
		if _, err := db.ExecContext(ctx, item.query, item.args...); err != nil {
			t.Fatalf("QA fixture/setup failed: %v", err)
		}
	}

	service := NewService(db, nil, &config.Config{RiderDispatchEnabled: true, RiderOfferTimeout: 30 * time.Second, RiderAvailabilityLease: 2 * time.Minute})

	// Drive sweeps until the trigger-created job gets its first offer.
	var jobID string
	for sweep := 0; sweep < 5; sweep++ {
		if err := service.Process(ctx); err != nil {
			t.Fatalf("process sweep %d failed: %v", sweep, err)
		}
		err := db.GetContext(ctx, &jobID, `SELECT id::text FROM delivery_jobs WHERE order_id=$1`, orderID)
		if err == nil && jobID != "" {
			break
		}
	}
	if jobID == "" {
		t.Fatal("dispatch job was never created for ready order")
	}
	var offerID string
	if err := db.GetContext(ctx, &offerID, `SELECT id::text FROM delivery_offers WHERE job_id=$1 AND state='offered'`, jobID); err != nil {
		t.Fatalf("expected initial offer: %v", err)
	}

	// Rider declines.
	declineRec := httptest.NewRecorder()
	declineReq := httptest.NewRequest("POST", "/rider/offers/"+offerID+"/decline", strings.NewReader(`{"reason":"Too far from pickup point"}`))
	declineReq.SetPathValue("offerId", offerID)
	declineReq.Header.Set("Content-Type", "application/json")
	service.RespondOffer(declineRec, declineReq, riderID, "decline")
	if declineRec.Code != 200 {
		t.Fatalf("decline failed: HTTP %d %s", declineRec.Code, declineRec.Body.String())
	}
	var afterDecline int
	if err := db.GetContext(ctx, &afterDecline, `SELECT count(*) FROM delivery_offers WHERE job_id=$1 AND state='offered'`, jobID); err != nil {
		t.Fatal(err)
	}
	if afterDecline != 0 {
		t.Fatalf("decline left %d active offers, want 0", afterDecline)
	}

	// Multiple sweeps + going offline/online again must NOT re-offer.
	for sweep := 0; sweep < 3; sweep++ {
		if err := service.Process(ctx); err != nil {
			t.Fatalf("post-decline sweep %d failed: %v", sweep, err)
		}
	}
	onlineRec := httptest.NewRecorder()
	service.SetAvailability(onlineRec, httptest.NewRequest("PUT", "/rider/availability", strings.NewReader(`{"online":true}`)), riderID)
	if onlineRec.Code != 200 {
		t.Fatalf("re-online failed: HTTP %d %s", onlineRec.Code, onlineRec.Body.String())
	}

	var offerCount, offeredNow int
	if err := db.GetContext(ctx, &offerCount, `SELECT count(*) FROM delivery_offers WHERE job_id=$1`, jobID); err != nil {
		t.Fatal(err)
	}
	if err := db.GetContext(ctx, &offeredNow, `SELECT count(*) FROM delivery_offers WHERE job_id=$1 AND state='offered'`, jobID); err != nil {
		t.Fatal(err)
	}
	if offerCount != 1 || offeredNow != 0 {
		t.Fatalf("declining rider was re-offered the same job: offers=%d active=%d (want 1/0)", offerCount, offeredNow)
	}
	var jobState string
	if err := db.GetContext(ctx, &jobState, `SELECT state FROM delivery_jobs WHERE id=$1`, jobID); err != nil {
		t.Fatal(err)
	}
	if jobState != "no_rider_available" {
		t.Fatalf("job state=%q, want no_rider_available (exhausted, awaiting another rider)", jobState)
	}
}
