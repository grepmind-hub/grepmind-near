package riderearnings

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/pkg/config"
	"grepmind-near/backend/pkg/database"
)

func TestSystemRiderPostingPostGIS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("disposable PostgreSQL required")
	}
	db, err := database.Open(dsn, 4, 4, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	if err := db.Get(&name, `SELECT current_database()`); err != nil || !strings.HasSuffix(name, "_qa") {
		t.Fatalf("disposable QA database required: %q %v", name, err)
	}
	ctx := context.Background()
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	id := uuid.NewString()
	const locality = "02200000-0000-4000-8000-000000000201"
	var actor, business, order, job string
	if err := tx.Get(&actor, `SELECT id::text FROM users WHERE phone_e164='+910000000000'`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Get(&business, `INSERT INTO businesses(owner_user_id,name,slug,category_slug,address_text,locality,city,postal_code,location,is_synthetic)
		VALUES($1,'QA posting test',$2,'restaurant','QA address','Chhatia','Jajpur','755046',ST_SetSRID(ST_MakePoint(86.22,20.75),4326)::geography,true)
		RETURNING id::text`, actor, "qa-posting-"+id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Get(&order, `INSERT INTO customer_orders(customer_user_id,business_id,order_type,status,fulfillment_type,item_total,grand_total,currency,reference_code)
		VALUES($1,$2,'food_delivery','delivered','delivery',0,0,'INR',$3) RETURNING id::text`, actor, business, "QA-"+id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Get(&job, `INSERT INTO delivery_jobs(order_id,business_id,locality_id,state,execution_state)
		VALUES($1,$2,$3,'assigned','delivered') RETURNING id::text`, order, business, locality); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO delivery_assignments(job_id,rider_user_id,state,ended_at) VALUES($1,$2,'released',now())`, job, actor)
	exec(`INSERT INTO delivery_execution_events(job_id,actor_user_id,actor_type,event_type,from_state,to_state)
		VALUES($1,$2,'rider','customer_otp_verified','en_route','delivered')`, job, actor)
	exec(`INSERT INTO rider_compensation_policies(policy_key,version,locality_id,currency,fixed_amount_minor,effective_from,status,is_synthetic)
		VALUES($1,1,$2,'INR',4000,now(),'active',true)`, id, locality)
	exec(`UPDATE financial_feature_config SET financial_posting_enabled=true,sandbox_rider_settlement_enabled=true,
		updated_by=$1,change_reason='Disposable system rider posting test' WHERE singleton`, actor)

	// The disposable database does not receive the deployment bootstrap grants.
	// Grant the tested direct-write privilege transactionally to reproduce them.
	exec(`GRANT INSERT ON financial_journals TO abashyaka_api`)
	exec(`SAVEPOINT direct_write`)
	exec(`SET LOCAL ROLE abashyaka_api`)
	if _, err := tx.Exec(`INSERT INTO financial_journals(currency,source_type,source_id,source_event,idempotency_key,request_fingerprint,description,system_actor)
		VALUES('INR','rider_earning_accrual',$1,'earning_recognized',$1,sha256(convert_to($1,'UTF8')),'Unauthorized test draft','qa_accounting')`, id); err == nil || !strings.Contains(err.Error(), "restricted accounting writer") {
		t.Fatalf("expected guard to reject API role direct write: %v", err)
	}
	exec(`ROLLBACK TO SAVEPOINT direct_write`)
	exec(`RELEASE SAVEPOINT direct_write`)

	svc := NewService(db, &config.Config{Env: "qa", RiderEarningsPostingEnabled: true, RiderEarningsAllowSynthetic: true})
	for attempt := 0; attempt < 2; attempt++ {
		if err := svc.RecordCompletionTx(ctx, tx, job, actor); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	var debit, credit int64
	if err := tx.QueryRowx(`SELECT count(DISTINCT j.id), SUM(p.amount_minor) FILTER (WHERE p.side='debit'),
		SUM(p.amount_minor) FILTER (WHERE p.side='credit')
		FROM rider_earning_entries e JOIN rider_earning_financial_mappings m ON m.earning_entry_id=e.id
		JOIN financial_journals j ON j.id=m.financial_journal_id
		JOIN financial_audit_events v ON v.journal_id=j.id AND v.system_actor=j.system_actor
		JOIN financial_postings p ON p.journal_id=j.id
		WHERE e.delivery_job_id=$1 AND j.system_actor='qa_accounting' AND j.actor_user_id IS NULL`, job).Scan(&count, &debit, &credit); err != nil {
		t.Fatal(err)
	}
	if count != 1 || debit != 4000 || credit != 4000 {
		t.Fatalf("unexpected rider journal count=%d debit=%d credit=%d", count, debit, credit)
	}
	if _, err := tx.Exec(`SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`SELECT public.post_system_rider_earning($1)`, uuid.NewString()); err == nil {
		t.Fatal("system posting accepted an unknown earning")
	}
}
