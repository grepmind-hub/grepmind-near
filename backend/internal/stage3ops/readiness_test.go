package stage3ops

import "testing"

func TestRequiredFinancialAccountCodesIncludesRiderAndMerchant(t *testing.T) {
	want := map[string]bool{
		"rider_fulfillment_cost":     false,
		"rider_payable_liability":    false,
		"merchant_payable_liability": false,
		"gst_tcs_payable_liability":  false,
	}
	for _, code := range requiredFinancialAccountCodes {
		if _, ok := want[code]; ok {
			want[code] = true
		}
	}
	for code, found := range want {
		if !found {
			t.Fatalf("requiredFinancialAccountCodes missing %s", code)
		}
	}
}
