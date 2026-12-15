package financecompliance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

var (
	ErrMerchantTaxProfileMissing = errors.New("COMPLIANCE_BLOCKED: merchant has no approved active tax profile")
	ErrMerchantLicenceInvalid    = errors.New("COMPLIANCE_BLOCKED: merchant lacks a valid non-expired required licence")
	ErrInterstateRestricted      = errors.New("COMPLIANCE_BLOCKED: interstate supply is not permitted for this merchant tax profile")
	ErrTaxRuleMissing            = errors.New("TAX_CONFIGURATION_MISSING: no approved active tax rule matches this supply")
	ErrTaxRuleAmbiguous          = errors.New("TAX_CONFIGURATION_AMBIGUOUS: multiple overlapping approved tax rules match this supply")
	ErrMoneyOverflow             = errors.New("MONEY_OVERFLOW: monetary calculation exceeds int64 bounds")
)

func checkedAdd(a, b int64) (int64, error) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		return 0, ErrMoneyOverflow
	}
	return a + b, nil
}

func checkedMul(a, b int64) (int64, error) {
	if a == 0 || b == 0 {
		return 0, nil
	}
	if a > 0 && b > 0 && a > math.MaxInt64/b {
		return 0, ErrMoneyOverflow
	}
	return a * b, nil
}

type StatutoryLineInput struct {
	LineIndex             int
	ProductID             string
	VariantID             string
	ServiceID             string
	CategorySlug          string
	Description           string
	HSNSACCode            string
	Quantity              int
	UnitPriceMinor        int64
	MerchantDiscountMinor int64
	PlatformDiscountMinor int64
}

type StatutoryQuoteInput struct {
	QuoteID            string
	QuoteSource        string // merchant | platform
	CustomerUserID     string
	SellerBusinessID   string
	PlaceOfSupplyState string
	PricingMethod      string // inclusive | exclusive
	DeliveryFeeMinor   int64
	PlatformFeeMinor   int64
	FeeGSTRateBps      int64
	Lines              []StatutoryLineInput
	AtTime             time.Time
	IsSyntheticQA      bool
	RequireFoodLicence bool
}

type StatutoryLineSnapshot struct {
	LineIndex         int    `json:"line_index"`
	ProductID         string `json:"product_id,omitempty"`
	VariantID         string `json:"variant_id,omitempty"`
	Description       string `json:"description"`
	HSNSACCode        string `json:"hsn_sac_code,omitempty"`
	Quantity          int    `json:"quantity"`
	UnitPriceMinor    int64  `json:"unit_price_minor"`
	GrossAmountMinor  int64  `json:"gross_amount_minor"`
	DiscountMinor     int64  `json:"discount_minor"`
	TaxableValueMinor int64  `json:"taxable_value_minor"`
	GSTRateBps        int    `json:"gst_rate_bps"`
	CessBps           int    `json:"cess_bps"`
	CGSTMinor         int64  `json:"cgst_minor"`
	SGSTMinor         int64  `json:"sgst_minor"`
	IGSTMinor         int64  `json:"igst_minor"`
	CessMinor         int64  `json:"cess_minor"`
	LiabilityOwner    string `json:"liability_owner"`
	TaxRuleID         string `json:"tax_rule_id"`
	IsTaxInclusive    bool   `json:"is_tax_inclusive"`
	IsExempt          bool   `json:"is_exempt"`
	IsNilRated        bool   `json:"is_nil_rated"`
	IsSection95       bool   `json:"is_section_9_5"`
}

type StatutoryQuoteSnapshot struct {
	SnapshotID            string                  `json:"snapshot_id"`
	QuoteID               string                  `json:"quote_id"`
	QuoteSource           string                  `json:"quote_source"`
	CustomerUserID        string                  `json:"customer_user_id"`
	SellerBusinessID      string                  `json:"seller_business_id"`
	MerchantTaxProfileID  string                  `json:"merchant_tax_profile_id"`
	MerchantClass         string                  `json:"merchant_classification"`
	IsRestaurant          bool                    `json:"is_restaurant"`
	SupplierGSTIN         string                  `json:"supplier_gstin,omitempty"`
	PlatformGSTIN         string                  `json:"platform_gstin,omitempty"`
	PlaceOfSupplyState    string                  `json:"place_of_supply_state"`
	PricingMethod         string                  `json:"pricing_method"`
	ItemGrossMinor        int64                   `json:"item_gross_minor"`
	MerchantDiscountMinor int64                   `json:"merchant_discount_minor"`
	PlatformDiscountMinor int64                   `json:"platform_discount_minor"`
	TaxableTotalMinor     int64                   `json:"taxable_total_minor"`
	DeliveryFeeMinor      int64                   `json:"delivery_fee_minor"`
	DeliveryTaxMinor      int64                   `json:"delivery_tax_minor"`
	PlatformFeeMinor      int64                   `json:"platform_fee_minor"`
	PlatformFeeTaxMinor   int64                   `json:"platform_fee_tax_minor"`
	CGSTMinor             int64                   `json:"cgst_minor"`
	SGSTMinor             int64                   `json:"sgst_minor"`
	IGSTMinor             int64                   `json:"igst_minor"`
	CessMinor             int64                   `json:"cess_minor"`
	TotalTaxMinor         int64                   `json:"total_tax_minor"`
	RoundingAdjustment    int64                   `json:"rounding_adjustment_minor"`
	GrandTotalMinor       int64                   `json:"grand_total_minor"`
	Currency              string                  `json:"currency"`
	IsSyntheticQA         bool                    `json:"is_synthetic_qa"`
	Lines                 []StatutoryLineSnapshot `json:"lines"`
}

// ResolveAndCalculateOrderTaxTx resolves approved merchant tax profile, licences, and effective-dated GST rules.
func ResolveAndCalculateOrderTaxTx(ctx context.Context, tx *sqlx.Tx, in StatutoryQuoteInput) (StatutoryQuoteSnapshot, error) {
	if in.AtTime.IsZero() {
		in.AtTime = time.Now().UTC()
	}

	var profile struct {
		ID                string         `db:"id"`
		GSTIN             sql.NullString `db:"gstin"`
		GSTClassification string         `db:"gst_classification"`
		IsRestaurant      bool           `db:"is_restaurant"`
		StateCode         string         `db:"state_code"`
		InterstateAllowed bool           `db:"interstate_allowed"`
	}
	err := tx.QueryRowxContext(ctx, `SELECT id::text, gstin, gst_classification, is_restaurant, state_code, interstate_allowed
		FROM merchant_tax_profiles
		WHERE business_id=$1::uuid AND status='approved'
		  AND effective_from <= $2 AND (effective_to IS NULL OR effective_to > $2)
		ORDER BY effective_from DESC LIMIT 1`, in.SellerBusinessID, in.AtTime).StructScan(&profile)
	if errors.Is(err, sql.ErrNoRows) {
		return StatutoryQuoteSnapshot{}, ErrMerchantTaxProfileMissing
	}
	if err != nil {
		return StatutoryQuoteSnapshot{}, err
	}

	interstate := in.PlaceOfSupplyState != "" && profile.StateCode != in.PlaceOfSupplyState
	if interstate && (!profile.InterstateAllowed || profile.GSTClassification == "composition" || profile.GSTClassification == "unregistered_eligible") {
		return StatutoryQuoteSnapshot{}, ErrInterstateRestricted
	}

	if in.RequireFoodLicence || profile.IsRestaurant {
		var hasFoodLicence bool
		if err := tx.GetContext(ctx, &hasFoodLicence, `SELECT EXISTS(
			SELECT 1 FROM compliance_licences
			WHERE owner_type='merchant' AND business_id=$1::uuid
			  AND licence_type IN ('fssai_registration','fssai_state','fssai_central')
			  AND status='approved'
			  AND (expires_at IS NULL OR expires_at >= $2::date)
		)`, in.SellerBusinessID, in.AtTime); err != nil {
			return StatutoryQuoteSnapshot{}, err
		}
		if !hasFoodLicence {
			return StatutoryQuoteSnapshot{}, ErrMerchantLicenceInvalid
		}
	}

	var platformGSTIN sql.NullString
	if err := tx.GetContext(ctx, &platformGSTIN, `WITH active_profile AS (
		SELECT id FROM platform_legal_profiles WHERE status='approved'
			AND effective_from <= $1 AND (effective_to IS NULL OR effective_to > $1)
			AND (NOT is_synthetic_profile OR $2)
		ORDER BY is_synthetic_profile DESC,approved_at DESC NULLS LAST,id LIMIT 1
	)
	SELECT registration_number FROM platform_registrations
	WHERE registration_type='gst_regular' AND status='approved'
		AND (issued_at IS NULL OR issued_at <= $1::date)
		AND (expires_at IS NULL OR expires_at >= $1::date)
		AND (legal_profile_id=(SELECT id FROM active_profile)
			OR (legal_profile_id IS NULL AND NOT EXISTS (SELECT 1 FROM active_profile)))
	ORDER BY approved_at DESC NULLS LAST,id LIMIT 1`, in.AtTime, in.IsSyntheticQA); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return StatutoryQuoteSnapshot{}, err
	}

	snap := StatutoryQuoteSnapshot{
		SnapshotID:           uuid.NewString(),
		QuoteID:              in.QuoteID,
		QuoteSource:          in.QuoteSource,
		CustomerUserID:       in.CustomerUserID,
		SellerBusinessID:     in.SellerBusinessID,
		MerchantTaxProfileID: profile.ID,
		MerchantClass:        profile.GSTClassification,
		IsRestaurant:         profile.IsRestaurant,
		SupplierGSTIN:        profile.GSTIN.String,
		PlatformGSTIN:        platformGSTIN.String,
		PlaceOfSupplyState:   in.PlaceOfSupplyState,
		PricingMethod:        in.PricingMethod,
		DeliveryFeeMinor:     in.DeliveryFeeMinor,
		PlatformFeeMinor:     in.PlatformFeeMinor,
		Currency:             "INR",
		IsSyntheticQA:        in.IsSyntheticQA,
		Lines:                make([]StatutoryLineSnapshot, 0, len(in.Lines)),
	}

	for _, line := range in.Lines {
		type ruleRow struct {
			ID            string         `db:"id"`
			HSNSACCode    sql.NullString `db:"hsn_sac_code"`
			GSTRateBps    int            `db:"gst_rate_bps"`
			CessBps       int            `db:"cess_bps"`
			IsTaxIncl     bool           `db:"is_tax_inclusive"`
			IsExempt      bool           `db:"is_exempt"`
			IsNilRated    bool           `db:"is_nil_rated"`
			IsSection95   bool           `db:"is_section_9_5"`
			Liability     string         `db:"liability_owner"`
			ScopePriority int            `db:"scope_priority"`
		}
		var matches []ruleRow
		err := tx.SelectContext(ctx, &matches, `SELECT id::text, hsn_sac_code, gst_rate_bps, cess_bps,
			is_tax_inclusive, is_exempt, is_nil_rated, is_section_9_5, liability_owner,
			CASE scope_type WHEN 'product' THEN 1 WHEN 'service' THEN 2 WHEN 'category' THEN 3 ELSE 4 END AS scope_priority
			FROM tax_rules
			WHERE status='approved'
			  AND effective_from <= $1 AND (effective_to IS NULL OR effective_to > $1)
			  AND (state_code IS NULL OR state_code = $2)
			  AND (
			    (scope_type='product' AND product_id = NULLIF($3,'')::uuid)
			    OR (scope_type='service' AND service_id = NULLIF($4,'')::uuid)
			    OR (scope_type='category' AND category_slug = $5)
			    OR (scope_type='global')
			  )
			ORDER BY scope_priority ASC, state_code NULLS LAST`,
			in.AtTime, in.PlaceOfSupplyState, line.ProductID, line.ServiceID, line.CategorySlug)
		if err != nil {
			return StatutoryQuoteSnapshot{}, err
		}
		if len(matches) == 0 {
			return StatutoryQuoteSnapshot{}, fmt.Errorf("%w: %s", ErrTaxRuleMissing, line.Description)
		}
		topPrio := matches[0].ScopePriority
		if len(matches) > 1 && matches[1].ScopePriority == topPrio {
			return StatutoryQuoteSnapshot{}, fmt.Errorf("%w: %s", ErrTaxRuleAmbiguous, line.Description)
		}
		rule := matches[0]

		gross, err := checkedMul(line.UnitPriceMinor, int64(line.Quantity))
		if err != nil {
			return StatutoryQuoteSnapshot{}, err
		}
		if line.MerchantDiscountMinor > gross {
			return StatutoryQuoteSnapshot{}, errors.New("DISCOUNT_INVALID: merchant discount exceeds line gross")
		}
		netConsideration := gross - line.MerchantDiscountMinor

		// Section 9(5) applies only when BOTH the supply/establishment qualifies AND the approved rule is Section 9(5).
		sec95 := profile.IsRestaurant && rule.IsSection95
		isTaxIncl := rule.IsTaxIncl
		if in.PricingMethod == "inclusive" {
			isTaxIncl = true
		} else if in.PricingMethod == "exclusive" {
			isTaxIncl = false
		}
		preview := CalculateTaxPreview(TaxPreviewInput{
			AmountMinor:        netConsideration,
			GSTRateBps:         int64(rule.GSTRateBps),
			CessBps:            int64(rule.CessBps),
			IsTaxInclusive:     isTaxIncl,
			IsExempt:           rule.IsExempt,
			IsNilRated:         rule.IsNilRated,
			IsSection95:        sec95,
			MerchantClass:      profile.GSTClassification,
			IsRestaurant:       sec95,
			SupplierStateCode:  profile.StateCode,
			RecipientStateCode: in.PlaceOfSupplyState,
		})

		hsn := line.HSNSACCode
		if hsn == "" && rule.HSNSACCode.Valid {
			hsn = rule.HSNSACCode.String
		}

		ls := StatutoryLineSnapshot{
			LineIndex:         line.LineIndex,
			ProductID:         line.ProductID,
			VariantID:         line.VariantID,
			Description:       line.Description,
			HSNSACCode:        hsn,
			Quantity:          line.Quantity,
			UnitPriceMinor:    line.UnitPriceMinor,
			GrossAmountMinor:  gross,
			DiscountMinor:     line.MerchantDiscountMinor + line.PlatformDiscountMinor,
			TaxableValueMinor: preview.TaxableValueMinor,
			GSTRateBps:        rule.GSTRateBps,
			CessBps:           rule.CessBps,
			CGSTMinor:         preview.CGSTMinor,
			SGSTMinor:         preview.SGSTMinor,
			IGSTMinor:         preview.IGSTMinor,
			CessMinor:         preview.CessMinor,
			LiabilityOwner:    preview.LiabilityOwner,
			TaxRuleID:         rule.ID,
			IsTaxInclusive:    isTaxIncl,
			IsExempt:          rule.IsExempt,
			IsNilRated:        rule.IsNilRated,
			IsSection95:       sec95,
		}
		snap.Lines = append(snap.Lines, ls)

		snap.ItemGrossMinor, err = checkedAdd(snap.ItemGrossMinor, gross)
		if err != nil {
			return StatutoryQuoteSnapshot{}, err
		}
		snap.MerchantDiscountMinor, _ = checkedAdd(snap.MerchantDiscountMinor, line.MerchantDiscountMinor)
		snap.PlatformDiscountMinor, _ = checkedAdd(snap.PlatformDiscountMinor, line.PlatformDiscountMinor)
		snap.TaxableTotalMinor, _ = checkedAdd(snap.TaxableTotalMinor, ls.TaxableValueMinor)
		snap.CGSTMinor, _ = checkedAdd(snap.CGSTMinor, ls.CGSTMinor)
		snap.SGSTMinor, _ = checkedAdd(snap.SGSTMinor, ls.SGSTMinor)
		snap.IGSTMinor, _ = checkedAdd(snap.IGSTMinor, ls.IGSTMinor)
		snap.CessMinor, _ = checkedAdd(snap.CessMinor, ls.CessMinor)
	}

	// Fee taxes (resolve from approved tax_rules when FeeGSTRateBps is not explicitly supplied)
	feeGSTRateBps := in.FeeGSTRateBps
	if feeGSTRateBps == 0 && (in.DeliveryFeeMinor > 0 || in.PlatformFeeMinor > 0) {
		var resolvedFeeBps int64
		if err := tx.GetContext(ctx, &resolvedFeeBps, `SELECT gst_rate_bps FROM tax_rules
			WHERE status='approved' AND scope_type='category' AND category_slug IN ('platform_fees','delivery_fees','additional_charges')
			  AND effective_from <= $1 AND (effective_to IS NULL OR effective_to > $1)
			  AND (state_code IS NULL OR state_code = $2)
			ORDER BY state_code NULLS LAST, effective_from DESC LIMIT 1`, in.AtTime, in.PlaceOfSupplyState); err == nil {
			feeGSTRateBps = resolvedFeeBps
		}
	}
	if in.DeliveryFeeMinor > 0 && feeGSTRateBps > 0 {
		snap.DeliveryTaxMinor = roundHalfUp(in.DeliveryFeeMinor*feeGSTRateBps, 10000)
	}
	if in.PlatformFeeMinor > 0 && feeGSTRateBps > 0 {
		snap.PlatformFeeTaxMinor = roundHalfUp(in.PlatformFeeMinor*feeGSTRateBps, 10000)
	}
	feeTax := snap.DeliveryTaxMinor + snap.PlatformFeeTaxMinor
	if interstate {
		snap.IGSTMinor += feeTax
	} else {
		combinedGST := snap.CGSTMinor + snap.SGSTMinor + feeTax
		snap.CGSTMinor = combinedGST / 2
		snap.SGSTMinor = combinedGST - snap.CGSTMinor
	}

	snap.TotalTaxMinor = snap.CGSTMinor + snap.SGSTMinor + snap.IGSTMinor + snap.CessMinor
	if snap.PricingMethod == "" {
		allIncl := len(snap.Lines) > 0
		for _, ls := range snap.Lines {
			if !ls.IsTaxInclusive {
				allIncl = false
				break
			}
		}
		if allIncl {
			snap.PricingMethod = "inclusive"
		} else {
			snap.PricingMethod = "exclusive"
		}
	}
	// Uniformly: each line's customer payable is TaxableValue + line taxes, so TaxableTotal + TotalTaxMinor
	// (minus platform discount) + fees equals grand total for inclusive, exclusive, and mixed carts.
	snap.GrandTotalMinor = snap.TaxableTotalMinor - snap.PlatformDiscountMinor + snap.DeliveryFeeMinor + snap.PlatformFeeMinor + snap.TotalTaxMinor
	if snap.GrandTotalMinor < 0 {
		snap.GrandTotalMinor = 0
	}
	return snap, nil
}

// SaveCheckoutTaxSnapshotTx persists an immutable checkout quote tax snapshot and line components.
func SaveCheckoutTaxSnapshotTx(ctx context.Context, tx *sqlx.Tx, snap StatutoryQuoteSnapshot) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO checkout_tax_snapshots(
		id, quote_id, quote_source, customer_user_id, seller_business_id, merchant_tax_profile_id,
		supplier_gstin, platform_gstin, place_of_supply_state, pricing_method,
		item_gross_minor, merchant_discount_minor, platform_discount_minor, taxable_total_minor,
		delivery_fee_minor, delivery_tax_minor, platform_fee_minor, platform_fee_tax_minor,
		cgst_minor, sgst_minor, igst_minor, cess_minor, total_tax_minor, rounding_adjustment_minor,
		grand_total_minor, currency, is_synthetic_qa
	) VALUES($1::uuid,$2::uuid,$3,$4::uuid,$5::uuid,NULLIF($6,'')::uuid,NULLIF($7,''),NULLIF($8,''),$9,$10,
		$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27)`,
		snap.SnapshotID, snap.QuoteID, snap.QuoteSource, snap.CustomerUserID, snap.SellerBusinessID,
		snap.MerchantTaxProfileID, snap.SupplierGSTIN, snap.PlatformGSTIN, snap.PlaceOfSupplyState, snap.PricingMethod,
		snap.ItemGrossMinor, snap.MerchantDiscountMinor, snap.PlatformDiscountMinor, snap.TaxableTotalMinor,
		snap.DeliveryFeeMinor, snap.DeliveryTaxMinor, snap.PlatformFeeMinor, snap.PlatformFeeTaxMinor,
		snap.CGSTMinor, snap.SGSTMinor, snap.IGSTMinor, snap.CessMinor, snap.TotalTaxMinor, snap.RoundingAdjustment,
		snap.GrandTotalMinor, snap.Currency, snap.IsSyntheticQA)
	if err != nil {
		return err
	}
	for _, l := range snap.Lines {
		_, err := tx.ExecContext(ctx, `INSERT INTO checkout_line_tax_components(
			snapshot_id, line_index, product_id, variant_id, description, hsn_sac_code,
			quantity, unit_price_minor, gross_amount_minor, discount_minor, taxable_value_minor,
			gst_rate_bps, cess_bps, cgst_minor, sgst_minor, igst_minor, cess_minor,
			liability_owner, tax_rule_id, is_exempt, is_nil_rated, is_section_9_5
		) VALUES($1::uuid,$2,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,$5,NULLIF($6,''),
			$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,NULLIF($19,'')::uuid,$20,$21,$22)`,
			snap.SnapshotID, l.LineIndex, l.ProductID, l.VariantID, l.Description, l.HSNSACCode,
			l.Quantity, l.UnitPriceMinor, l.GrossAmountMinor, l.DiscountMinor, l.TaxableValueMinor,
			l.GSTRateBps, l.CessBps, l.CGSTMinor, l.SGSTMinor, l.IGSTMinor, l.CessMinor,
			l.LiabilityOwner, l.TaxRuleID, l.IsExempt, l.IsNilRated, l.IsSection95)
		if err != nil {
			return err
		}
	}
	return nil
}

// PromoteQuoteSnapshotToOrderTx atomically copies a quote tax snapshot to an immutable order tax snapshot.
func PromoteQuoteSnapshotToOrderTx(ctx context.Context, tx *sqlx.Tx, quoteID, quoteSource, orderID, orderSource string) (string, error) {
	var quoteSnapID string
	err := tx.GetContext(ctx, &quoteSnapID, `SELECT id::text FROM checkout_tax_snapshots WHERE quote_id=$1::uuid AND quote_source=$2`, quoteID, quoteSource)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	orderSnapID := uuid.NewString()
	_, err = tx.ExecContext(ctx, `INSERT INTO order_tax_snapshots(
		id, order_id, order_source, quote_snapshot_id, customer_user_id, seller_business_id,
		merchant_tax_profile_id, supplier_gstin, platform_gstin, place_of_supply_state, pricing_method,
		item_gross_minor, merchant_discount_minor, platform_discount_minor, taxable_total_minor,
		delivery_fee_minor, delivery_tax_minor, platform_fee_minor, platform_fee_tax_minor,
		cgst_minor, sgst_minor, igst_minor, cess_minor, total_tax_minor, rounding_adjustment_minor,
		grand_total_minor, currency, is_synthetic_qa
	)
	SELECT $1::uuid, $2::uuid, $3, id, customer_user_id, seller_business_id,
		merchant_tax_profile_id, supplier_gstin, platform_gstin, place_of_supply_state, pricing_method,
		item_gross_minor, merchant_discount_minor, platform_discount_minor, taxable_total_minor,
		delivery_fee_minor, delivery_tax_minor, platform_fee_minor, platform_fee_tax_minor,
		cgst_minor, sgst_minor, igst_minor, cess_minor, total_tax_minor, rounding_adjustment_minor,
		grand_total_minor, currency, is_synthetic_qa
	FROM checkout_tax_snapshots WHERE id=$4::uuid`, orderSnapID, orderID, orderSource, quoteSnapID)
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO order_line_tax_components(
		order_snapshot_id, line_index, product_id, variant_id, description, hsn_sac_code,
		quantity, unit_price_minor, gross_amount_minor, discount_minor, taxable_value_minor,
		gst_rate_bps, cess_bps, cgst_minor, sgst_minor, igst_minor, cess_minor,
		liability_owner, tax_rule_id, is_exempt, is_nil_rated, is_section_9_5
	)
	SELECT $1::uuid, line_index, product_id, variant_id, description, hsn_sac_code,
		quantity, unit_price_minor, gross_amount_minor, discount_minor, taxable_value_minor,
		gst_rate_bps, cess_bps, cgst_minor, sgst_minor, igst_minor, cess_minor,
		liability_owner, tax_rule_id, is_exempt, is_nil_rated, is_section_9_5
	FROM checkout_line_tax_components WHERE snapshot_id=$2::uuid`, orderSnapID, quoteSnapID)
	if err != nil {
		return "", err
	}
	return orderSnapID, nil
}
