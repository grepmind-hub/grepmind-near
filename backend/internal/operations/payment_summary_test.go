package operations

import (
	"database/sql"
	"testing"
)

func TestPaymentSummaryRequiresVerifiedOrderEvidence(t *testing.T) {
	base := paymentEvidence{Method: "cash_on_delivery", OrderStatus: "out_for_delivery", Currency: "INR", Due: 20500, ObligationID: sql.NullString{String: "ob", Valid: true}, ObligationState: sql.NullString{String: "due", Valid: true}, ObligationAmount: sql.NullInt64{Int64: 20500, Valid: true}, ObligationCurrency: sql.NullString{String: "INR", Valid: true}}
	tests := []struct {
		name      string
		edit      func(*paymentEvidence)
		want      string
		collected bool
	}{
		{"due", func(*paymentEvidence) {}, "due_on_delivery", false},
		{"verified collection", func(e *paymentEvidence) {
			e.ObligationState.String = "collected"
			e.CollectionID = sql.NullString{String: "c", Valid: true}
			e.ValidCollection = true
		}, "cash_collected", true},
		{"unverified collection", func(e *paymentEvidence) {
			e.ObligationState.String = "collected"
			e.CollectionID = sql.NullString{String: "c", Valid: true}
		}, "under_review", false},
		{"incorrect amount", func(e *paymentEvidence) { e.ObligationAmount.Int64 = 2 }, "under_review", false},
		{"delivered without collection", func(e *paymentEvidence) { e.OrderStatus = "delivered" }, "confirmation_pending", false},
		{"cancelled without collection", func(e *paymentEvidence) { e.OrderStatus = "cancelled" }, "no_payment_collected", false},
		{"inconsistent cancelled collection", func(e *paymentEvidence) {
			e.OrderStatus = "cancelled"
			e.ObligationState.String = "collected"
			e.CollectionID = sql.NullString{String: "c", Valid: true}
			e.ValidCollection = true
		}, "under_review", false},
		{"review", func(e *paymentEvidence) { e.NeedsReview = true }, "under_review", false},
		{"upi pending", func(e *paymentEvidence) { e.Method = "upi" }, "confirmation_pending", false},
		{"upi verified", func(e *paymentEvidence) { e.Method = "upi"; e.ValidCapture = true; e.LegacyStatus = "paid" }, "paid", true},
		{"upi legacy paid only", func(e *paymentEvidence) { e.Method = "upi"; e.LegacyStatus = "paid" }, "under_review", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := base
			tc.edit(&e)
			got := summarizePayment(e)
			if got == nil || got.CustomerStatus != tc.want {
				t.Fatalf("got %#v want %s", got, tc.want)
			}
			if tc.collected && (got.AmountCollectedMinor == nil || *got.AmountCollectedMinor != e.Due || got.OutstandingMinor == nil || *got.OutstandingMinor != 0) {
				t.Fatalf("invalid verified amounts: %#v", got)
			}
		})
	}
	base.Method = ""
	if summarizePayment(base) != nil {
		t.Fatal("legacy order should retain its existing representation")
	}
}
