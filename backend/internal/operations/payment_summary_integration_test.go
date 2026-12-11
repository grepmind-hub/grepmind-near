package operations

import (
	"context"
	"os"
	"testing"
	"time"

	"grepmind-near/backend/pkg/database"
)

// Runs after an isolated lifecycle fixture; it never inserts financial data.
func TestPaymentSummaryExistingSyntheticLifecyclePostGIS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("requires isolated synthetic lifecycle database")
	}
	db, err := database.Open(dsn, 4, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var row struct {
		ID     string `db:"id"`
		UserID string `db:"customer_user_id"`
		Method string `db:"method"`
	}
	err = db.Get(&row, `SELECT o.id::text id,o.customer_user_id::text customer_user_id,o.payment_method method FROM customer_orders o JOIN order_tax_snapshots s ON s.order_id=o.id WHERE s.is_synthetic_qa AND o.status='delivered' AND o.payment_method IN ('upi','cash_on_delivery') ORDER BY o.created_at LIMIT 1`)
	if err != nil {
		t.Fatalf("synthetic delivered order missing: %v", err)
	}
	orders := []orderResponse{{ID: row.ID, PaymentMethod: row.Method}}
	if err := NewService(db).populatePaymentSummaries(context.Background(), orders, row.UserID); err != nil {
		t.Fatal(err)
	}
	want := "paid"
	if row.Method == "cash_on_delivery" {
		want = "cash_collected"
	}
	if orders[0].PaymentSummary == nil || orders[0].PaymentSummary.CustomerStatus != want {
		t.Fatalf("got %#v want %s", orders[0].PaymentSummary, want)
	}
	orders[0].PaymentSummary = nil
	if err := NewService(db).populatePaymentSummaries(context.Background(), orders, "00000000-0000-4000-8000-000000000000"); err != nil {
		t.Fatal(err)
	}
	if orders[0].PaymentSummary != nil {
		t.Fatal("cross-customer summary leaked")
	}
	// No extra access is granted: an underprivileged application role must
	// retain order reads and receive an explicitly pending summary.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("SET ROLE abashyaka_api"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("RESET ROLE")
	orders[0].PaymentAmountMinor = 20500
	orders[0].Currency = "INR"
	if err := NewService(db).populatePaymentSummaries(context.Background(), orders, row.UserID); err != nil {
		t.Fatal(err)
	}
	if orders[0].PaymentSummary == nil || (row.Method == "cash_on_delivery" && orders[0].PaymentSummary.CustomerStatus != "cash_collected") || (row.Method == "upi" && orders[0].PaymentSummary.CustomerStatus != "confirmation_pending" && orders[0].PaymentSummary.CustomerStatus != "paid") {
		t.Fatalf("restricted-role summary unexpected: %#v", orders[0].PaymentSummary)
	}
}
