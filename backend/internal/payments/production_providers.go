package payments

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"abashyaka/backend/pkg/config"
)

const (
	providerRazorpay       = "razorpay"
	providerCashfree       = "cashfree"
	defaultHTTPTimeout     = 15 * time.Second
	maxWebhookPayloadBytes = 64 * 1024
)

// ProductionProviderForConfig selects the configured payment provider.
// QA/test environments continue using the isolated sandbox provider; staging/production
// fail closed with UnconfiguredProvider unless explicit live credentials are present.
func ProductionProviderForConfig(cfg *config.Config) PaymentProvider {
	if cfg == nil {
		return UnconfiguredProvider{}
	}
	if strings.EqualFold(cfg.Env, "qa") || strings.EqualFold(cfg.Env, "test") {
		return ProviderForEnvironment(cfg.Env)
	}
	switch cfg.PaymentProvider {
	case providerRazorpay:
		p, err := NewRazorpayProvider(cfg.RazorpayKeyID, cfg.RazorpayKeySecret, cfg.RazorpayWebhookSecret)
		if err != nil {
			return UnconfiguredProvider{}
		}
		return p
	case providerCashfree:
		p, err := NewCashfreeProvider(cfg.CashfreeClientID, cfg.CashfreeClientSecret, cfg.CashfreeWebhookSecret, cfg.CashfreeBaseURL)
		if err != nil {
			return UnconfiguredProvider{}
		}
		return p
	default:
		return UnconfiguredProvider{}
	}
}

func verifyHMACSHA256Hex(secret string, payload []byte, signatureHex string) bool {
	if secret == "" || signatureHex == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	expected := mac.Sum(nil)
	got, err := hex.DecodeString(strings.TrimSpace(signatureHex))
	if err != nil || len(got) != len(expected) {
		return false
	}
	return hmac.Equal(got, expected)
}

func verifyHMACSHA256Base64(secret string, payload []byte, signatureB64 string) bool {
	if secret == "" || signatureB64 == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	expected := mac.Sum(nil)
	got, err := base64.StdEncoding.DecodeString(strings.TrimSpace(signatureB64))
	if err != nil || len(got) != len(expected) {
		return false
	}
	return hmac.Equal(got, expected)
}

func doJSONRequest(ctx context.Context, client *http.Client, method, url string, headers map[string]string, body any, out any) (int, error) {
	var bodyReader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		bodyReader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode >= 400 {
		return resp.StatusCode, fmt.Errorf("provider returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

// RazorpayProvider implements PaymentProvider against Razorpay Orders, Payments, Refunds, and Webhooks.
type RazorpayProvider struct {
	keyID         string
	keySecret     string
	webhookSecret string
	baseURL       string
	client        *http.Client
}

func NewRazorpayProvider(keyID, keySecret, webhookSecret string) (*RazorpayProvider, error) {
	if strings.TrimSpace(keyID) == "" || strings.TrimSpace(keySecret) == "" || len(strings.TrimSpace(webhookSecret)) < 16 {
		return nil, errors.New("razorpay provider requires key ID, key secret, and webhook secret")
	}
	return &RazorpayProvider{
		keyID:         strings.TrimSpace(keyID),
		keySecret:     strings.TrimSpace(keySecret),
		webhookSecret: strings.TrimSpace(webhookSecret),
		baseURL:       "https://api.razorpay.com/v1",
		client:        &http.Client{Timeout: defaultHTTPTimeout},
	}, nil
}

func (p *RazorpayProvider) Name() string { return providerRazorpay }

func (p *RazorpayProvider) authHeaders() map[string]string {
	token := base64.StdEncoding.EncodeToString([]byte(p.keyID + ":" + p.keySecret))
	return map[string]string{"Authorization": "Basic " + token}
}

func (p *RazorpayProvider) CreateSession(ctx context.Context, req CreateSessionRequest) (ProviderSession, error) {
	if req.AmountMinor <= 0 || req.Currency != "INR" || req.IdempotencyKey == "" || req.IntentID == "" {
		return ProviderSession{}, ErrInvalidProviderRequest
	}
	var res struct {
		ID string `json:"id"`
	}
	payload := map[string]any{
		"amount":   req.AmountMinor,
		"currency": req.Currency,
		"receipt":  req.IntentID,
		"notes": map[string]string{
			"order_id":        req.OrderID,
			"idempotency_key": req.IdempotencyKey,
		},
	}
	if _, err := doJSONRequest(ctx, p.client, http.MethodPost, p.baseURL+"/orders", p.authHeaders(), payload, &res); err != nil {
		return ProviderSession{}, err
	}
	if res.ID == "" {
		return ProviderSession{}, errors.New("razorpay returned empty order id")
	}
	return ProviderSession{
		Reference: res.ID,
		LaunchURL: "razorpay://checkout/" + res.ID,
		ExpiresAt: req.ExpiresAt.UTC(),
	}, nil
}

func (p *RazorpayProvider) VerifyWebhook(_ context.Context, headers http.Header, rawBody []byte) (VerifiedProviderEvent, error) {
	if len(rawBody) == 0 || len(rawBody) > maxWebhookPayloadBytes {
		return VerifiedProviderEvent{}, ErrInvalidWebhook
	}
	if !verifyHMACSHA256Hex(p.webhookSecret, rawBody, headers.Get("X-Razorpay-Signature")) {
		return VerifiedProviderEvent{}, ErrInvalidWebhook
	}
	var evt struct {
		Event     string `json:"event"`
		CreatedAt int64  `json:"created_at"`
		Payload   struct {
			Payment struct {
				Entity struct {
					ID       string `json:"id"`
					OrderID  string `json:"order_id"`
					Amount   int64  `json:"amount"`
					Currency string `json:"currency"`
					Status   string `json:"status"`
				} `json:"entity"`
			} `json:"payment"`
			Refund struct {
				Entity struct {
					ID        string `json:"id"`
					PaymentID string `json:"payment_id"`
					Amount    int64  `json:"amount"`
					Currency  string `json:"currency"`
					Status    string `json:"status"`
				} `json:"entity"`
			} `json:"refund"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(rawBody, &evt); err != nil {
		return VerifiedProviderEvent{}, ErrInvalidWebhook
	}
	eventID := strings.TrimSpace(headers.Get("X-Razorpay-Event-Id"))
	eventAt := time.Unix(evt.CreatedAt, 0).UTC()
	if evt.CreatedAt <= 0 {
		eventAt = time.Now().UTC()
	}
	if strings.HasPrefix(evt.Event, "refund.") {
		r := evt.Payload.Refund.Entity
		if eventID == "" {
			eventID = evt.Event + ":" + r.ID
		}
		return VerifiedProviderEvent{
			ObjectType:        "refund",
			Provider:          providerRazorpay,
			EventID:           eventID,
			ProviderReference: r.ID,
			Status:            mapRazorpayStatus(r.Status),
			Currency:          r.Currency,
			AmountMinor:       r.Amount,
			EventAt:           eventAt,
		}, nil
	}
	pay := evt.Payload.Payment.Entity
	ref := pay.OrderID
	if ref == "" {
		ref = pay.ID
	}
	if eventID == "" {
		eventID = evt.Event + ":" + pay.ID
	}
	return VerifiedProviderEvent{
		ObjectType:        "payment",
		Provider:          providerRazorpay,
		EventID:           eventID,
		ProviderReference: ref,
		Status:            mapRazorpayStatus(pay.Status),
		Currency:          pay.Currency,
		AmountMinor:       pay.Amount,
		EventAt:           eventAt,
	}, nil
}

func (p *RazorpayProvider) FetchPayment(ctx context.Context, reference string) (ProviderPayment, error) {
	if strings.TrimSpace(reference) == "" {
		return ProviderPayment{}, ErrInvalidProviderRequest
	}
	// Razorpay order reference maps to /orders/{id}/payments or /payments/{id}
	if strings.HasPrefix(reference, "order_") {
		var list struct {
			Items []struct {
				ID       string `json:"id"`
				Amount   int64  `json:"amount"`
				Currency string `json:"currency"`
				Status   string `json:"status"`
			} `json:"items"`
		}
		if _, err := doJSONRequest(ctx, p.client, http.MethodGet, p.baseURL+"/orders/"+reference+"/payments", p.authHeaders(), nil, &list); err != nil {
			return ProviderPayment{}, err
		}
		if len(list.Items) == 0 {
			return ProviderPayment{Reference: reference, Status: "pending", Currency: "INR"}, nil
		}
		last := list.Items[len(list.Items)-1]
		return ProviderPayment{Reference: reference, Status: mapRazorpayStatus(last.Status), Currency: last.Currency, AmountMinor: last.Amount}, nil
	}
	var res struct {
		ID       string `json:"id"`
		Amount   int64  `json:"amount"`
		Currency string `json:"currency"`
		Status   string `json:"status"`
	}
	if _, err := doJSONRequest(ctx, p.client, http.MethodGet, p.baseURL+"/payments/"+reference, p.authHeaders(), nil, &res); err != nil {
		return ProviderPayment{}, err
	}
	return ProviderPayment{Reference: reference, Status: mapRazorpayStatus(res.Status), Currency: res.Currency, AmountMinor: res.Amount}, nil
}

func (p *RazorpayProvider) CreateRefund(ctx context.Context, req CreateRefundRequest) (ProviderRefund, error) {
	if req.AmountMinor <= 0 || req.Currency != "INR" || req.PaymentReference == "" || req.IdempotencyKey == "" {
		return ProviderRefund{}, ErrInvalidProviderRequest
	}
	var res struct {
		ID       string `json:"id"`
		Amount   int64  `json:"amount"`
		Currency string `json:"currency"`
		Status   string `json:"status"`
	}
	payload := map[string]any{
		"amount": req.AmountMinor,
		"notes": map[string]string{
			"refund_id":       req.RefundID,
			"idempotency_key": req.IdempotencyKey,
		},
	}
	if _, err := doJSONRequest(ctx, p.client, http.MethodPost, p.baseURL+"/payments/"+req.PaymentReference+"/refund", p.authHeaders(), payload, &res); err != nil {
		return ProviderRefund{}, err
	}
	return ProviderRefund{Reference: res.ID, PaymentReference: req.PaymentReference, Status: mapRazorpayStatus(res.Status), Currency: res.Currency, AmountMinor: res.Amount}, nil
}

func (p *RazorpayProvider) FetchRefund(ctx context.Context, reference string) (ProviderRefund, error) {
	if strings.TrimSpace(reference) == "" {
		return ProviderRefund{}, ErrInvalidProviderRequest
	}
	var res struct {
		ID        string `json:"id"`
		PaymentID string `json:"payment_id"`
		Amount    int64  `json:"amount"`
		Currency  string `json:"currency"`
		Status    string `json:"status"`
	}
	if _, err := doJSONRequest(ctx, p.client, http.MethodGet, p.baseURL+"/refunds/"+reference, p.authHeaders(), nil, &res); err != nil {
		return ProviderRefund{}, err
	}
	return ProviderRefund{Reference: res.ID, PaymentReference: res.PaymentID, Status: mapRazorpayStatus(res.Status), Currency: res.Currency, AmountMinor: res.Amount}, nil
}

func mapRazorpayStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "captured", "processed":
		return "succeeded"
	case "failed":
		return "failed"
	default:
		return "pending"
	}
}

// CashfreeProvider implements PaymentProvider against Cashfree PG v2023-08-01.
type CashfreeProvider struct {
	clientID      string
	clientSecret  string
	webhookSecret string
	baseURL       string
	client        *http.Client
}

func NewCashfreeProvider(clientID, clientSecret, webhookSecret, baseURL string) (*CashfreeProvider, error) {
	if strings.TrimSpace(clientID) == "" || strings.TrimSpace(clientSecret) == "" || len(strings.TrimSpace(webhookSecret)) < 16 {
		return nil, errors.New("cashfree provider requires client ID, client secret, and webhook secret")
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://api.cashfree.com/pg"
	}
	return &CashfreeProvider{
		clientID:      strings.TrimSpace(clientID),
		clientSecret:  strings.TrimSpace(clientSecret),
		webhookSecret: strings.TrimSpace(webhookSecret),
		baseURL:       strings.TrimRight(baseURL, "/"),
		client:        &http.Client{Timeout: defaultHTTPTimeout},
	}, nil
}

func (p *CashfreeProvider) Name() string { return providerCashfree }

func (p *CashfreeProvider) authHeaders() map[string]string {
	return map[string]string{
		"x-client-id":     p.clientID,
		"x-client-secret": p.clientSecret,
		"x-api-version":   "2023-08-01",
	}
}

func (p *CashfreeProvider) CreateSession(ctx context.Context, req CreateSessionRequest) (ProviderSession, error) {
	if req.AmountMinor <= 0 || req.Currency != "INR" || req.IdempotencyKey == "" || req.IntentID == "" {
		return ProviderSession{}, ErrInvalidProviderRequest
	}
	var res struct {
		OrderID          string `json:"order_id"`
		PaymentSessionID string `json:"payment_session_id"`
	}
	headers := p.authHeaders()
	headers["x-idempotency-key"] = req.IdempotencyKey
	payload := map[string]any{
		"order_id":       req.IntentID,
		"order_amount":   float64(req.AmountMinor) / 100.0,
		"order_currency": req.Currency,
		"order_note":     "Abashyaka order " + req.OrderID,
	}
	if _, err := doJSONRequest(ctx, p.client, http.MethodPost, p.baseURL+"/orders", headers, payload, &res); err != nil {
		return ProviderSession{}, err
	}
	if res.OrderID == "" {
		return ProviderSession{}, errors.New("cashfree returned empty order id")
	}
	return ProviderSession{
		Reference: res.OrderID,
		LaunchURL: "cashfree://session/" + res.PaymentSessionID,
		ExpiresAt: req.ExpiresAt.UTC(),
	}, nil
}

func (p *CashfreeProvider) VerifyWebhook(_ context.Context, headers http.Header, rawBody []byte) (VerifiedProviderEvent, error) {
	if len(rawBody) == 0 || len(rawBody) > maxWebhookPayloadBytes {
		return VerifiedProviderEvent{}, ErrInvalidWebhook
	}
	ts := strings.TrimSpace(headers.Get("x-webhook-timestamp"))
	sig := strings.TrimSpace(headers.Get("x-webhook-signature"))
	if ts == "" || sig == "" {
		return VerifiedProviderEvent{}, ErrInvalidWebhook
	}
	// Cashfree signs timestamp + rawBody with HMAC-SHA256 base64.
	signed := append([]byte(ts), rawBody...)
	if !verifyHMACSHA256Base64(p.webhookSecret, signed, sig) {
		return VerifiedProviderEvent{}, ErrInvalidWebhook
	}
	if sec, err := strconv.ParseInt(ts, 10, 64); err == nil {
		if age := time.Since(time.Unix(sec, 0)); age > 10*time.Minute || age < -2*time.Minute {
			return VerifiedProviderEvent{}, ErrInvalidWebhook
		}
	}
	var evt struct {
		Type      string `json:"type"`
		EventTime string `json:"event_time"`
		Data      struct {
			Order struct {
				OrderID       string  `json:"order_id"`
				OrderAmount   float64 `json:"order_amount"`
				OrderCurrency string  `json:"order_currency"`
			} `json:"order"`
			Payment struct {
				CFPaymentID   int64   `json:"cf_payment_id"`
				PaymentStatus string  `json:"payment_status"`
				PaymentAmount float64 `json:"payment_amount"`
			} `json:"payment"`
			Refund struct {
				RefundID     string  `json:"refund_id"`
				RefundStatus string  `json:"refund_status"`
				RefundAmount float64 `json:"refund_amount"`
			} `json:"refund"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawBody, &evt); err != nil {
		return VerifiedProviderEvent{}, ErrInvalidWebhook
	}
	eventAt, err := time.Parse(time.RFC3339, evt.EventTime)
	if err != nil {
		eventAt = time.Now().UTC()
	}
	if strings.Contains(strings.ToUpper(evt.Type), "REFUND") {
		minor := int64(evt.Data.Refund.RefundAmount*100 + 0.5)
		return VerifiedProviderEvent{
			ObjectType:        "refund",
			Provider:          providerCashfree,
			EventID:           evt.Type + ":" + evt.Data.Refund.RefundID,
			ProviderReference: evt.Data.Refund.RefundID,
			Status:            mapCashfreeStatus(evt.Data.Refund.RefundStatus),
			Currency:          evt.Data.Order.OrderCurrency,
			AmountMinor:       minor,
			EventAt:           eventAt.UTC(),
		}, nil
	}
	minor := int64(evt.Data.Payment.PaymentAmount*100 + 0.5)
	if minor <= 0 {
		minor = int64(evt.Data.Order.OrderAmount*100 + 0.5)
	}
	return VerifiedProviderEvent{
		ObjectType:        "payment",
		Provider:          providerCashfree,
		EventID:           fmt.Sprintf("%s:%d", evt.Type, evt.Data.Payment.CFPaymentID),
		ProviderReference: evt.Data.Order.OrderID,
		Status:            mapCashfreeStatus(evt.Data.Payment.PaymentStatus),
		Currency:          evt.Data.Order.OrderCurrency,
		AmountMinor:       minor,
		EventAt:           eventAt.UTC(),
	}, nil
}

func (p *CashfreeProvider) FetchPayment(ctx context.Context, reference string) (ProviderPayment, error) {
	if strings.TrimSpace(reference) == "" {
		return ProviderPayment{}, ErrInvalidProviderRequest
	}
	var res struct {
		OrderID       string  `json:"order_id"`
		OrderStatus   string  `json:"order_status"`
		OrderAmount   float64 `json:"order_amount"`
		OrderCurrency string  `json:"order_currency"`
	}
	if _, err := doJSONRequest(ctx, p.client, http.MethodGet, p.baseURL+"/orders/"+reference, p.authHeaders(), nil, &res); err != nil {
		return ProviderPayment{}, err
	}
	return ProviderPayment{
		Reference:   res.OrderID,
		Status:      mapCashfreeStatus(res.OrderStatus),
		Currency:    res.OrderCurrency,
		AmountMinor: int64(res.OrderAmount*100 + 0.5),
	}, nil
}

func (p *CashfreeProvider) CreateRefund(ctx context.Context, req CreateRefundRequest) (ProviderRefund, error) {
	if req.AmountMinor <= 0 || req.Currency != "INR" || req.PaymentReference == "" || req.IdempotencyKey == "" {
		return ProviderRefund{}, ErrInvalidProviderRequest
	}
	var res struct {
		RefundID     string  `json:"refund_id"`
		RefundStatus string  `json:"refund_status"`
		RefundAmount float64 `json:"refund_amount"`
	}
	headers := p.authHeaders()
	headers["x-idempotency-key"] = req.IdempotencyKey
	payload := map[string]any{
		"refund_amount": float64(req.AmountMinor) / 100.0,
		"refund_id":     req.RefundID,
	}
	if _, err := doJSONRequest(ctx, p.client, http.MethodPost, p.baseURL+"/orders/"+req.PaymentReference+"/refunds", headers, payload, &res); err != nil {
		return ProviderRefund{}, err
	}
	return ProviderRefund{
		Reference:        res.RefundID,
		PaymentReference: req.PaymentReference,
		Status:           mapCashfreeStatus(res.RefundStatus),
		Currency:         req.Currency,
		AmountMinor:      int64(res.RefundAmount*100 + 0.5),
	}, nil
}

func (p *CashfreeProvider) FetchRefund(ctx context.Context, reference string) (ProviderRefund, error) {
	return ProviderRefund{Reference: reference, Status: "pending", Currency: "INR"}, nil
}

func mapCashfreeStatus(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "SUCCESS", "PAID":
		return "succeeded"
	case "FAILED", "CANCELLED", "USER_DROPPED":
		return "failed"
	default:
		return "pending"
	}
}
