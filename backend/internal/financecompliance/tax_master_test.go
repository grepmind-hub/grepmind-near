package financecompliance

import "testing"

func TestTwelvePercentGSTCalculations(t *testing.T) {
	for _, tc := range []struct {
		name, state             string
		gross, cgst, sgst, igst int64
		inclusive               bool
	}{
		{"exclusive", "21", 10000, 600, 600, 0, false},
		{"inclusive", "21", 11200, 600, 600, 0, true},
		{"interstate", "27", 10000, 0, 0, 1200, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := CalculateTaxPreview(TaxPreviewInput{AmountMinor: tc.gross, GSTRateBps: 1200, IsTaxInclusive: tc.inclusive,
				MerchantClass: "regular_gst", SupplierStateCode: "21", RecipientStateCode: tc.state})
			if got.TaxableValueMinor != 10000 || got.TotalTaxMinor != 1200 || got.GrandTotalMinor != 11200 ||
				got.CGSTMinor != tc.cgst || got.SGSTMinor != tc.sgst || got.IGSTMinor != tc.igst {
				t.Fatalf("incorrect 12%% GST: %+v", got)
			}
		})
	}
}

func TestCalculateTaxPreviewScenarios(t *testing.T) {
	// 1. Regular GST intrastate (5% inclusive on Rs 105.00 = 10500 paise -> 10000 taxable + 250 CGST + 250 SGST)
	regIntra := CalculateTaxPreview(TaxPreviewInput{
		AmountMinor: 10500, GSTRateBps: 500, IsTaxInclusive: true,
		MerchantClass: "regular_gst", SupplierStateCode: "21", RecipientStateCode: "21",
	})
	if regIntra.TaxableValueMinor != 10000 || regIntra.CGSTMinor != 250 || regIntra.SGSTMinor != 250 || regIntra.IGSTMinor != 0 || regIntra.GrandTotalMinor != 10500 {
		t.Fatalf("unexpected regular intrastate inclusive result: %+v", regIntra)
	}
	if regIntra.LiabilityOwner != "merchant" || !regIntra.TCSApplicable || regIntra.DocumentTypeHint != "merchant_tax_invoice" {
		t.Fatalf("unexpected regular metadata: %+v", regIntra)
	}

	// 2. Regular GST interstate exclusive (18% on Rs 100.00 -> 1800 IGST, 11800 grand total)
	regInter := CalculateTaxPreview(TaxPreviewInput{
		AmountMinor: 10000, GSTRateBps: 1800, IsTaxInclusive: false,
		MerchantClass: "regular_gst", SupplierStateCode: "21", RecipientStateCode: "27",
	})
	if regInter.IGSTMinor != 1800 || regInter.CGSTMinor != 0 || regInter.SGSTMinor != 0 || regInter.GrandTotalMinor != 11800 {
		t.Fatalf("unexpected regular interstate exclusive result: %+v", regInter)
	}

	// 3. Odd-paise CGST + SGST split conservation
	oddSplit := CalculateTaxPreview(TaxPreviewInput{
		AmountMinor: 101, GSTRateBps: 500, IsTaxInclusive: false,
		MerchantClass: "regular_gst", SupplierStateCode: "21", RecipientStateCode: "21",
	})
	if oddSplit.CGSTMinor+oddSplit.SGSTMinor != oddSplit.TotalTaxMinor {
		t.Fatalf("CGST+SGST must equal TotalTaxMinor: %+v", oddSplit)
	}

	// 4. Composition goods merchant (interstate warning, zero GST)
	comp := CalculateTaxPreview(TaxPreviewInput{
		AmountMinor: 50000, GSTRateBps: 1200, IsTaxInclusive: true,
		MerchantClass: "composition", SupplierStateCode: "21", RecipientStateCode: "29",
	})
	if comp.TotalTaxMinor != 0 || comp.DocumentTypeHint != "composition_bill_of_supply" || len(comp.Warnings) == 0 {
		t.Fatalf("unexpected composition result: %+v", comp)
	}

	// 5. Unregistered eligible merchant (zero GST, no TCS, interstate warning)
	unreg := CalculateTaxPreview(TaxPreviewInput{
		AmountMinor: 25000, GSTRateBps: 500, IsTaxInclusive: true,
		MerchantClass: "unregistered_eligible", SupplierStateCode: "21", RecipientStateCode: "27",
	})
	if unreg.TotalTaxMinor != 0 || unreg.TCSApplicable || len(unreg.Warnings) == 0 {
		t.Fatalf("unexpected unregistered result: %+v", unreg)
	}

	// 6. Section 9(5) restaurant (unregistered merchant -> still platform_eco liability, TCS=false)
	rest := CalculateTaxPreview(TaxPreviewInput{
		AmountMinor: 21000, GSTRateBps: 500, IsTaxInclusive: true, IsSection95: true,
		MerchantClass: "unregistered_eligible", IsRestaurant: true,
		SupplierStateCode: "21", RecipientStateCode: "21",
	})
	if rest.LiabilityOwner != "platform_eco" || rest.TCSApplicable || rest.TaxableValueMinor != 20000 || rest.CGSTMinor != 500 || rest.SGSTMinor != 500 {
		t.Fatalf("unexpected Section 9(5) restaurant result: %+v", rest)
	}

	// 7. Exempt supply
	exempt := CalculateTaxPreview(TaxPreviewInput{
		AmountMinor: 15000, GSTRateBps: 500, IsExempt: true,
		MerchantClass: "regular_gst", SupplierStateCode: "21", RecipientStateCode: "21",
	})
	if exempt.TotalTaxMinor != 0 || exempt.DocumentTypeHint != "exempt_bill_of_supply" || exempt.TCSApplicable {
		t.Fatalf("unexpected exempt result: %+v", exempt)
	}
}
