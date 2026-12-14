package payouts

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"testing"

	"abashyaka/backend/pkg/config"
)

func TestProductionPayoutProviderForConfigFailClosed(t *testing.T) {
	if got := ProductionProviderForConfig(nil); got.Name() != "disabled_production" {
		t.Fatalf("nil config returned %q, want disabled_production", got.Name())
	}
	cfg := &config.Config{Env: "production", PayoutProvider: "razorpayx"}
	if got := ProductionProviderForConfig(cfg); got.Name() != "disabled_production" {
		t.Fatalf("missing razorpayx credentials returned %q, want disabled_production", got.Name())
	}
	cfg.RazorpayKeyID = "rzp_live"
	cfg.RazorpayKeySecret = "rzp_secret"
	cfg.RazorpayXAccountNumber = "232323001122"
	cfg.RazorpayXPayoutWebhookSecret = "razorpayx_webhook_secret_1234"
	if got := ProductionProviderForConfig(cfg); got.Name() != "razorpayx" {
		t.Fatalf("configured razorpayx returned %q, want razorpayx", got.Name())
	}
}

func TestRazorpayXPayoutVerifyWebhook(t *testing.T) {
	secret := "razorpayx_webhook_secret_123456"
	p, err := NewRazorpayXPayoutProvider("key", "secret", "acc_123", secret)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"event":"payout.processed","created_at":1700000000,"payload":{"payout":{"entity":{"id":"pout_123","reference_id":"xfer_1","amount":16852,"status":"processed","utr":"UTR123456"}}}}`)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	h := http.Header{}
	h.Set("X-Razorpay-Signature", sig)
	h.Set("X-Razorpay-Event-Id", "evt_po_1")

	evt, err := p.VerifyWebhook(context.Background(), h, body)
	if err != nil {
		t.Fatalf("expected valid razorpayx webhook, got %v", err)
	}
	if evt.Provider != "razorpayx" || evt.Status != "succeeded" || evt.UTR != "UTR123456" || evt.AmountMinor != 16852 {
		t.Fatalf("unexpected payout event: %+v", evt)
	}

	h.Set("X-Razorpay-Signature", "bad")
	if _, err := p.VerifyWebhook(context.Background(), h, body); err == nil {
		t.Fatal("expected invalid signature error")
	}
}

func TestCashfreePayoutVerifyWebhook(t *testing.T) {
	secret := "cashfree_payout_webhook_secret_1234"
	p, err := NewCashfreePayoutProvider("cf_id", "cf_secret", secret, "")
	if err != nil {
		t.Fatal(err)
	}
	ts := "1700000000"
	body := []byte(`{"type":"TRANSFER_SUCCESS","data":{"transfer_id":"xfer_2","cf_transfer_id":"cf_99","status":"SUCCESS","transfer_amount":160.00,"transfer_utr":"UTR999"}}`)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(append([]byte(ts), body...))
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	h := http.Header{}
	h.Set("x-webhook-timestamp", ts)
	h.Set("x-webhook-signature", sig)

	evt, err := p.VerifyWebhook(context.Background(), h, body)
	if err != nil {
		t.Fatalf("expected valid cashfree payout webhook, got %v", err)
	}
	if evt.Provider != "cashfree" || evt.Status != "succeeded" || evt.UTR != "UTR999" || evt.AmountMinor != 16000 {
		t.Fatalf("unexpected cashfree payout event: %+v", evt)
	}

	h.Set("x-webhook-signature", "bad")
	if _, err := p.VerifyWebhook(context.Background(), h, body); err == nil {
		t.Fatal("expected invalid signature error")
	}
}
