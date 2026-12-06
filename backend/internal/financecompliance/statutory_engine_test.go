package financecompliance

import (
	"context"
	"errors"
	"math"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/pkg/database"
)

func TestCheckedArithmeticAndRounding(t *testing.T) {
	if _, err := checkedAdd(math.MaxInt64, 1); !errors.Is(err, ErrMoneyOverflow) {
		t.Fatalf("expected ErrMoneyOverflow on add, got %v", err)
	}
	if _, err := checkedMul(math.MaxInt64, 2); !errors.Is(err, ErrMoneyOverflow) {
		t.Fatalf("expected ErrMoneyOverflow on mul, got %v", err)
	}
	if got := roundHalfUp(5, 2); got != 3 {
		t.Fatalf("expected half-up 5/2=3, got %d", got)
	}
}

func TestStatutoryTaxEnginePostGISScenarios(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set; skipping Stage 2 statutory engine DB tests")
	}
	db, err := database.Open(dsn, 5, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	var rootID string
	if err := db.Get(&rootID, `SELECT id::text FROM users WHERE phone_e164='+910000000000' AND status='active'`); err != nil {
		t.Fatal(err)
	}
	makerID := uuid.NewString()
	for _, u := range []struct{ id, phone string }{{makerID, "+9190" + uuid.NewString()[:8]}} {
		if _, err := db.Exec(`INSERT INTO users(id,phone_e164,status) VALUES($1,$2,'active') ON CONFLICT DO NOTHING`, u.id, u.phone); err != nil {
			t.Fatal(err)
		}
	}

	makeBiz := func(class string, isRest, interstate bool, gstin string) string {
		bID := uuid.NewString()
		if _, err := db.Exec(`INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,locality,city,postal_code,location,status,verification_status)
			VALUES($1,$2,'Stage2 Biz',$3,'grocery','QA premises ' || $3,'Loc','Cuttack','753001',ST_SetSRID(ST_MakePoint(85.9,20.5),4326)::geography,'approved','verified')`,
			bID, rootID, "s2-"+bID[:8]); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO merchant_tax_profiles(business_id,legal_business_name,trade_name,entity_type,gstin,gst_classification,is_restaurant,state_code,interstate_allowed,status,created_by,reviewed_by,reviewed_at)
			VALUES($1,'Legal Name','Trade Name','proprietorship',NULLIF($2,''),$3,$4,'21',$5,'approved',$6,$7,now())`,
			bID, gstin, class, isRest, interstate, makerID, rootID); err != nil {
			t.Fatal(err)
		}
		return bID
	}

	// Approved 5% & 18% category tax rules (isolated by unique category slugs)
	cat5 := "s2-groc-5-" + uuid.NewString()[:6]
	cat18 := "s2-groc-18-" + uuid.NewString()[:6]
	cat95 := "s2-rest-95-" + uuid.NewString()[:6]
	catUnapp := "s2-unapp-" + uuid.NewString()[:6]
	cat12 := "s2-12-" + uuid.NewString()[:6]
	if _, err := db.Exec(`INSERT INTO tax_rules(rule_name,scope_type,category_slug,hsn_sac_code,gst_rate_bps,is_tax_inclusive,is_section_9_5,tcs_applicable,liability_owner,status,created_by,approved_by,approved_at)
		VALUES('S2 5%','category',$1,'1006',500,true,false,true,'merchant','approved',$5,$6,now()),
		      ('S2 18%','category',$2,'2106',1800,true,false,true,'merchant','approved',$5,$6,now()),
		      ('S2 9(5)','category',$3,'996331',500,true,true,false,'platform_eco','approved',$5,$6,now()),
		      ('S2 Draft','category',$4,'1001',500,true,false,true,'merchant','draft',$5,NULL,NULL)`,
		cat5, cat18, cat95, catUnapp, makerID, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO tax_rules(rule_name,scope_type,category_slug,hsn_sac_code,gst_rate_bps,is_tax_inclusive,
		tcs_applicable,liability_owner,status,created_by,approved_by,approved_at,effective_from)
		VALUES('Synthetic 12%','category',$1,'2106',1200,false,true,'merchant','approved',$2,$3,now(),now()-interval '1 day')`,
		cat12, makerID, rootID); err != nil {
		t.Fatal(err)
	}

	regBiz := makeBiz("regular_gst", false, true, "21AAAAA0000A1Z5")
	unregBiz := makeBiz("unregistered_eligible", false, false, "")
	compBiz := makeBiz("composition", false, false, "21BBBBB0000B1Z5")
	restBiz := makeBiz("unregistered_eligible", true, false, "")

	// Add valid FSSAI licence for restBiz
	if _, err := db.Exec(`INSERT INTO compliance_licences(owner_type,business_id,licence_type,licence_number,issuing_authority,expires_at,status,created_by,reviewed_by,reviewed_at)
		VALUES('merchant',$1,'fssai_registration','FSSAI-S2-001','FSSAI',CURRENT_DATE + interval '90 days','approved',$2,$3,now())`, restBiz, makerID, rootID); err != nil {
		t.Fatal(err)
	}

	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	approved12, err := ResolveAndCalculateOrderTaxTx(ctx, tx, StatutoryQuoteInput{
		QuoteID: uuid.NewString(), QuoteSource: "merchant", CustomerUserID: rootID, SellerBusinessID: regBiz,
		PlaceOfSupplyState: "21", PricingMethod: "exclusive", IsSyntheticQA: true,
		Lines: []StatutoryLineInput{{CategorySlug: cat12, Description: "Synthetic 12 percent item", Quantity: 1, UnitPriceMinor: 10000}},
	})
	if err != nil || approved12.CGSTMinor != 600 || approved12.SGSTMinor != 600 || approved12.GrandTotalMinor != 11200 {
		t.Fatalf("approved 12 percent checkout: %+v %v", approved12, err)
	}
	if err := SaveCheckoutTaxSnapshotTx(ctx, tx, approved12); err != nil {
		t.Fatal(err)
	}

	// 1. Mixed GST rates + merchant & platform discount + fee tax (intra-state)
	snap, err := ResolveAndCalculateOrderTaxTx(ctx, tx, StatutoryQuoteInput{
		QuoteID: uuid.NewString(), QuoteSource: "merchant", CustomerUserID: rootID, SellerBusinessID: regBiz,
		PlaceOfSupplyState: "21", PricingMethod: "inclusive", DeliveryFeeMinor: 2000, PlatformFeeMinor: 1000, FeeGSTRateBps: 1800,
		Lines: []StatutoryLineInput{
			{LineIndex: 0, CategorySlug: cat5, Description: "Rice", Quantity: 2, UnitPriceMinor: 5250, MerchantDiscountMinor: 0},
			{LineIndex: 1, CategorySlug: cat18, Description: "Snack", Quantity: 1, UnitPriceMinor: 11800, PlatformDiscountMinor: 1000},
		},
		IsSyntheticQA: true,
	})
	if err != nil {
		t.Fatalf("mixed rate regular GST failed: %v", err)
	}
	if snap.CGSTMinor == 0 || snap.SGSTMinor == 0 || snap.IGSTMinor != 0 || snap.DeliveryTaxMinor != 360 || snap.PlatformFeeTaxMinor != 180 {
		t.Fatalf("unexpected mixed-rate intra snapshot: %+v", snap)
	}

	// 2. Inter-state regular GST -> IGST
	snapInter, err := ResolveAndCalculateOrderTaxTx(ctx, tx, StatutoryQuoteInput{
		QuoteID: uuid.NewString(), QuoteSource: "merchant", CustomerUserID: rootID, SellerBusinessID: regBiz,
		PlaceOfSupplyState: "27", PricingMethod: "exclusive",
		Lines: []StatutoryLineInput{{LineIndex: 0, CategorySlug: cat18, Description: "Snack", Quantity: 1, UnitPriceMinor: 10000}},
	})
	if err != nil || snapInter.IGSTMinor != 1800 || snapInter.GrandTotalMinor != 11800 {
		t.Fatalf("unexpected interstate exclusive snapshot: snap=%+v err=%v", snapInter, err)
	}

	// 3. Unregistered & Composition interstate rejection
	for _, bID := range []string{unregBiz, compBiz} {
		if _, err := ResolveAndCalculateOrderTaxTx(ctx, tx, StatutoryQuoteInput{
			QuoteID: uuid.NewString(), QuoteSource: "merchant", CustomerUserID: rootID, SellerBusinessID: bID,
			PlaceOfSupplyState: "27", Lines: []StatutoryLineInput{{LineIndex: 0, CategorySlug: cat5, Description: "Rice", Quantity: 1, UnitPriceMinor: 1000}},
		}); !errors.Is(err, ErrInterstateRestricted) {
			t.Fatalf("expected ErrInterstateRestricted for %s, got %v", bID, err)
		}
	}

	// 4. Section 9(5) restaurant supply -> platform_eco liability
	snapRest, err := ResolveAndCalculateOrderTaxTx(ctx, tx, StatutoryQuoteInput{
		QuoteID: uuid.NewString(), QuoteSource: "merchant", CustomerUserID: rootID, SellerBusinessID: restBiz,
		PlaceOfSupplyState: "21", PricingMethod: "inclusive",
		Lines: []StatutoryLineInput{{LineIndex: 0, CategorySlug: cat95, Description: "Meal", Quantity: 1, UnitPriceMinor: 21000}},
	})
	if err != nil || !snapRest.Lines[0].IsSection95 || snapRest.Lines[0].LiabilityOwner != "platform_eco" {
		t.Fatalf("unexpected Section 9(5) snapshot: snap=%+v err=%v", snapRest, err)
	}

	// 5. Missing & Unapproved tax rule rejection (fail closed)
	if _, err := ResolveAndCalculateOrderTaxTx(ctx, tx, StatutoryQuoteInput{
		QuoteID: uuid.NewString(), QuoteSource: "merchant", CustomerUserID: rootID, SellerBusinessID: regBiz,
		PlaceOfSupplyState: "21", Lines: []StatutoryLineInput{{LineIndex: 0, CategorySlug: catUnapp, Description: "DraftItem", Quantity: 1, UnitPriceMinor: 1000}},
	}); !errors.Is(err, ErrTaxRuleMissing) {
		t.Fatalf("expected ErrTaxRuleMissing for draft rule, got %v", err)
	}

	// 6. Save quote snapshot & promote to immutable order snapshot
	if err := SaveCheckoutTaxSnapshotTx(ctx, tx, snap); err != nil {
		t.Fatalf("SaveCheckoutTaxSnapshotTx failed: %v", err)
	}
	orderID := uuid.NewString()
	orderSnapID, err := PromoteQuoteSnapshotToOrderTx(ctx, tx, snap.QuoteID, "merchant", orderID, "merchant")
	if err != nil || orderSnapID == "" {
		t.Fatalf("PromoteQuoteSnapshotToOrderTx failed: id=%s err=%v", orderSnapID, err)
	}
	if _, err := tx.Exec(`UPDATE order_tax_snapshots SET grand_total_minor=999 WHERE id=$1::uuid`, orderSnapID); err == nil {
		t.Fatal("expected immutable order_tax_snapshots trigger to reject UPDATE")
	}
}
