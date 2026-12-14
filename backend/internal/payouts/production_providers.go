package payouts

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
	"os"
	"strings"
	"time"

	"abashyaka/backend/pkg/config"
)

const (
	payoutProviderRazorpayX = "razorpayx"
	payoutProviderCashfree  = "cashfree"
	defaultPayoutTimeout    = 15 * time.Second
)

// ProductionProviderForConfig selects the payout provider for the environment.
// QA/test uses IsolatedQAPayoutProvider; production/staging stays fail-closed
// with DisabledProductionProvider unless explicit live credentials are configured.
func ProductionProviderForConfig(cfg *config.Config) PayoutProvider {
	if cfg == nil {
		return NewDisabledProductionProvider("payout config missing")
	}
	if strings.EqualFold(cfg.Env, "qa") || strings.EqualFold(cfg.Env, "test") {
		return NewIsolatedQAPayoutProvider([]byte(os.Getenv("PAYOUT_SANDBOX_WEBHOOK_SECRET")))
	}
	switch cfg.PayoutProvider {
	case payoutProviderRazorpayX:
		p, err := NewRazorpayXPayoutProvider(cfg.RazorpayKeyID, cfg.RazorpayKeySecret, cfg.RazorpayXAccountNumber, cfg.RazorpayXPayoutWebhookSecret)
		if err != nil {
			return NewDisabledProductionProvider("razorpayx credentials incomplete: " + err.Error())
		}
		return p
	case payoutProviderCashfree:
		p, err := NewCashfreePayoutProvider(cfg.CashfreePayoutClientID, cfg.CashfreePayoutClientSecret, cfg.CashfreePayoutWebhookSecret, cfg.CashfreePayoutBaseURL)
		if err != nil {
			return NewDisabledProductionProvider("cashfree payout credentials incomplete: " + err.Error())
		}
		return p
	default:
		return NewDisabledProductionProvider("production payouts disabled")
	}
}

func doPayoutHTTP(ctx context.Context, client *http.Client, method, url string, headers map[string]string, body any, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		// Network timeout or connection ambiguity must map to ErrProviderTimeout so callers
		// reconcile rather than re-initiating a duplicate bank transfer.
		return 0, fmt.Errorf("%w: %v", ErrProviderTimeout, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, fmt.Errorf("%w: %v", ErrProviderTimeout, err)
	}
	if resp.StatusCode >= 500 {
		return resp.StatusCode, fmt.Errorf("%w: HTTP %d", ErrProviderTimeout, resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return resp.StatusCode, fmt.Errorf("%w: HTTP %d: %s", ErrInvalidProviderRequest, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

func verifyPayoutHMAC(secret string, payload []byte, signatureHex string) bool {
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

// RazorpayXPayoutProvider implements PayoutProvider for RazorpayX Fund Account Validation, Payouts, and Webhooks.
type RazorpayXPayoutProvider struct {
	keyID         string
	keySecret     string
	accountNumber string
	webhookSecret string
	baseURL       string
	client        *http.Client
}

func NewRazorpayXPayoutProvider(keyID, keySecret, accountNumber, webhookSecret string) (*RazorpayXPayoutProvider, error) {
	if strings.TrimSpace(keyID) == "" || strings.TrimSpace(keySecret) == "" || strings.TrimSpace(accountNumber) == "" || len(strings.TrimSpace(webhookSecret)) < 16 {
		return nil, errors.New("razorpayx requires key ID, key secret, source account number, and webhook secret")
	}
	return &RazorpayXPayoutProvider{
		keyID:         strings.TrimSpace(keyID),
		keySecret:     strings.TrimSpace(keySecret),
		accountNumber: strings.TrimSpace(accountNumber),
		webhookSecret: strings.TrimSpace(webhookSecret),
		baseURL:       "https://api.razorpay.com/v1",
		client:        &http.Client{Timeout: defaultPayoutTimeout},
	}, nil
}

func (p *RazorpayXPayoutProvider) Name() string { return payoutProviderRazorpayX }

func (p *RazorpayXPayoutProvider) authHeaders() map[string]string {
	token := base64.StdEncoding.EncodeToString([]byte(p.keyID + ":" + p.keySecret))
	return map[string]string{"Authorization": "Basic " + token}
}

func (p *RazorpayXPayoutProvider) ValidateBeneficiary(ctx context.Context, req BeneficiaryValidationRequest) (BeneficiaryValidationResult, error) {
	if strings.TrimSpace(req.AccountNumber) == "" || strings.TrimSpace(req.IFSC) == "" || strings.TrimSpace(req.AccountHolder) == "" {
		return BeneficiaryValidationResult{}, ErrInvalidProviderRequest
	}
	var res struct {
		ID      string `json:"id"`
		Status  string `json:"status"`
		Results struct {
			AccountStatus  string `json:"account_status"`
			RegisteredName string `json:"registered_name"`
		} `json:"results"`
	}
	payload := map[string]any{
		"account_number": p.accountNumber,
		"fund_account": map[string]any{
			"account_type": "bank_account",
			"bank_account": map[string]any{
				"name":           req.AccountHolder,
				"ifsc":           strings.ToUpper(strings.TrimSpace(req.IFSC)),
				"account_number": strings.TrimSpace(req.AccountNumber),
			},
		},
		"amount":   100, // INR 1.00 penny-drop validation
		"currency": "INR",
		"notes":    map[string]string{"beneficiary_id": req.BeneficiaryID},
	}
	if _, err := doPayoutHTTP(ctx, p.client, http.MethodPost, p.baseURL+"/fund_accounts/validations", p.authHeaders(), payload, &res); err != nil {
		return BeneficiaryValidationResult{}, err
	}
	status := "rejected"
	reason := "Account validation did not return active status"
	if strings.EqualFold(res.Results.AccountStatus, "active") {
		status = "verified"
		reason = ""
	}
	return BeneficiaryValidationResult{
		ProviderBeneficiaryID: res.ID,
		Status:                status,
		RegisteredName:        res.Results.RegisteredName,
		FailureReason:         reason,
		Evidence:              map[string]any{"provider": payoutProviderRazorpayX, "validation_id": res.ID, "account_status": res.Results.AccountStatus},
	}, nil
}

func (p *RazorpayXPayoutProvider) InitiateTransfer(ctx context.Context, req TransferRequest) (TransferResult, error) {
	if req.AmountMinor <= 0 || req.Currency != "INR" || req.IdempotencyKey == "" || req.AccountNumber == "" || req.IFSC == "" {
		return TransferResult{}, ErrInvalidProviderRequest
	}
	var res struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		UTR    string `json:"utr"`
	}
	headers := p.authHeaders()
	headers["X-Payout-Idempotency"] = req.IdempotencyKey
	payload := map[string]any{
		"account_number":       p.accountNumber,
		"amount":               req.AmountMinor,
		"currency":             req.Currency,
		"mode":                 "IMPS",
		"purpose":              "payout",
		"queue_if_low_balance": false,
		"reference_id":         req.TransferID,
		"narration":            req.Narration,
		"fund_account": map[string]any{
			"account_type": "bank_account",
			"bank_account": map[string]any{
				"name":           req.AccountHolder,
				"ifsc":           req.IFSC,
				"account_number": req.AccountNumber,
			},
			"contact": map[string]any{
				"name": req.AccountHolder,
				"type": "vendor",
			},
		},
	}
	if _, err := doPayoutHTTP(ctx, p.client, http.MethodPost, p.baseURL+"/payouts", headers, payload, &res); err != nil {
		if errors.Is(err, ErrProviderTimeout) {
			return TransferResult{Status: "timeout", ErrorMessage: err.Error(), InitiatedAt: time.Now().UTC()}, ErrProviderTimeout
		}
		return TransferResult{Status: "failed", ErrorMessage: err.Error(), InitiatedAt: time.Now().UTC()}, err
	}
	return TransferResult{
		ProviderTransferID: res.ID,
		Status:             mapRazorpayXPayoutStatus(res.Status),
		UTR:                res.UTR,
		InitiatedAt:        time.Now().UTC(),
	}, nil
}

func (p *RazorpayXPayoutProvider) FetchTransfer(ctx context.Context, providerTransferID string) (TransferResult, error) {
	if strings.TrimSpace(providerTransferID) == "" {
		return TransferResult{}, ErrInvalidProviderRequest
	}
	var res struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		UTR    string `json:"utr"`
	}
	if _, err := doPayoutHTTP(ctx, p.client, http.MethodGet, p.baseURL+"/payouts/"+providerTransferID, p.authHeaders(), nil, &res); err != nil {
		return TransferResult{}, err
	}
	return TransferResult{
		ProviderTransferID: res.ID,
		Status:             mapRazorpayXPayoutStatus(res.Status),
		UTR:                res.UTR,
		InitiatedAt:        time.Now().UTC(),
	}, nil
}

func (p *RazorpayXPayoutProvider) VerifyWebhook(_ context.Context, headers http.Header, rawBody []byte) (VerifiedPayoutEvent, error) {
	if len(rawBody) == 0 || len(rawBody) > 64*1024 {
		return VerifiedPayoutEvent{}, errors.New("invalid webhook payload")
	}
	if !verifyPayoutHMAC(p.webhookSecret, rawBody, headers.Get("X-Razorpay-Signature")) {
		return VerifiedPayoutEvent{}, errors.New("invalid razorpayx webhook signature")
	}
	var evt struct {
		Event     string `json:"event"`
		CreatedAt int64  `json:"created_at"`
		Payload   struct {
			Payout struct {
				Entity struct {
					ID            string `json:"id"`
					ReferenceID   string `json:"reference_id"`
					Amount        int64  `json:"amount"`
					Status        string `json:"status"`
					UTR           string `json:"utr"`
					FailureReason string `json:"failure_reason"`
				} `json:"entity"`
			} `json:"payout"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(rawBody, &evt); err != nil {
		return VerifiedPayoutEvent{}, err
	}
	po := evt.Payload.Payout.Entity
	eventID := strings.TrimSpace(headers.Get("X-Razorpay-Event-Id"))
	if eventID == "" {
		eventID = evt.Event + ":" + po.ID
	}
	eventAt := time.Unix(evt.CreatedAt, 0).UTC()
	if evt.CreatedAt <= 0 {
		eventAt = time.Now().UTC()
	}
	return VerifiedPayoutEvent{
		Provider:           payoutProviderRazorpayX,
		EventID:            eventID,
		ProviderTransferID: po.ID,
		TransferID:         po.ReferenceID,
		EventType:          evt.Event,
		Status:             mapRazorpayXPayoutStatus(po.Status),
		AmountMinor:        po.Amount,
		UTR:                po.UTR,
		FailureReason:      po.FailureReason,
		EventAt:            eventAt,
	}, nil
}

func mapRazorpayXPayoutStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "processed":
		return "succeeded"
	case "failed", "rejected", "cancelled":
		return "failed"
	case "reversed":
		return "reversed"
	default:
		return "processing"
	}
}

// CashfreePayoutProvider implements PayoutProvider for Cashfree Payouts V2 & BAV.
type CashfreePayoutProvider struct {
	clientID      string
	clientSecret  string
	webhookSecret string
	baseURL       string
	client        *http.Client
}

func NewCashfreePayoutProvider(clientID, clientSecret, webhookSecret, baseURL string) (*CashfreePayoutProvider, error) {
	if strings.TrimSpace(clientID) == "" || strings.TrimSpace(clientSecret) == "" || len(strings.TrimSpace(webhookSecret)) < 16 {
		return nil, errors.New("cashfree payout requires client ID, client secret, and webhook secret")
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://payout-api.cashfree.com"
	}
	return &CashfreePayoutProvider{
		clientID:      strings.TrimSpace(clientID),
		clientSecret:  strings.TrimSpace(clientSecret),
		webhookSecret: strings.TrimSpace(webhookSecret),
		baseURL:       strings.TrimRight(baseURL, "/"),
		client:        &http.Client{Timeout: defaultPayoutTimeout},
	}, nil
}

func (p *CashfreePayoutProvider) Name() string { return payoutProviderCashfree }

func (p *CashfreePayoutProvider) authHeaders() map[string]string {
	return map[string]string{
		"x-client-id":     p.clientID,
		"x-client-secret": p.clientSecret,
		"x-api-version":   "2024-01-01",
	}
}

func (p *CashfreePayoutProvider) ValidateBeneficiary(ctx context.Context, req BeneficiaryValidationRequest) (BeneficiaryValidationResult, error) {
	if strings.TrimSpace(req.AccountNumber) == "" || strings.TrimSpace(req.IFSC) == "" || strings.TrimSpace(req.AccountHolder) == "" {
		return BeneficiaryValidationResult{}, ErrInvalidProviderRequest
	}
	var res struct {
		ReferenceID   int64  `json:"reference_id"`
		AccountStatus string `json:"account_status"`
		NameAtBank    string `json:"name_at_bank"`
	}
	payload := map[string]any{
		"bank_account": strings.TrimSpace(req.AccountNumber),
		"ifsc":         strings.ToUpper(strings.TrimSpace(req.IFSC)),
		"name":         req.AccountHolder,
	}
	if _, err := doPayoutHTTP(ctx, p.client, http.MethodPost, p.baseURL+"/verification/bav/sync", p.authHeaders(), payload, &res); err != nil {
		return BeneficiaryValidationResult{}, err
	}
	status := "rejected"
	reason := "Bank account validation failed"
	if strings.EqualFold(res.AccountStatus, "VALID") {
		status = "verified"
		reason = ""
	}
	return BeneficiaryValidationResult{
		ProviderBeneficiaryID: fmt.Sprintf("cf_bav_%d", res.ReferenceID),
		Status:                status,
		RegisteredName:        res.NameAtBank,
		FailureReason:         reason,
		Evidence:              map[string]any{"provider": payoutProviderCashfree, "account_status": res.AccountStatus},
	}, nil
}

func (p *CashfreePayoutProvider) InitiateTransfer(ctx context.Context, req TransferRequest) (TransferResult, error) {
	if req.AmountMinor <= 0 || req.Currency != "INR" || req.IdempotencyKey == "" || req.AccountNumber == "" || req.IFSC == "" {
		return TransferResult{}, ErrInvalidProviderRequest
	}
	var res struct {
		CFTransferID string `json:"cf_transfer_id"`
		Status       string `json:"status"`
		TransferUTR  string `json:"transfer_utr"`
	}
	headers := p.authHeaders()
	headers["x-idempotency-key"] = req.IdempotencyKey
	payload := map[string]any{
		"transfer_id":     req.TransferID,
		"transfer_amount": float64(req.AmountMinor) / 100.0,
		"transfer_mode":   "imps",
		"beneficiary_details": map[string]any{
			"beneficiary_name": req.AccountHolder,
			"beneficiary_instrument_details": map[string]any{
				"bank_account_number": req.AccountNumber,
				"bank_ifsc":           req.IFSC,
			},
		},
	}
	if _, err := doPayoutHTTP(ctx, p.client, http.MethodPost, p.baseURL+"/payout/transfers", headers, payload, &res); err != nil {
		if errors.Is(err, ErrProviderTimeout) {
			return TransferResult{Status: "timeout", ErrorMessage: err.Error(), InitiatedAt: time.Now().UTC()}, ErrProviderTimeout
		}
		return TransferResult{Status: "failed", ErrorMessage: err.Error(), InitiatedAt: time.Now().UTC()}, err
	}
	return TransferResult{
		ProviderTransferID: res.CFTransferID,
		Status:             mapCashfreePayoutStatus(res.Status),
		UTR:                res.TransferUTR,
		InitiatedAt:        time.Now().UTC(),
	}, nil
}

func (p *CashfreePayoutProvider) FetchTransfer(ctx context.Context, providerTransferID string) (TransferResult, error) {
	if strings.TrimSpace(providerTransferID) == "" {
		return TransferResult{}, ErrInvalidProviderRequest
	}
	var res struct {
		CFTransferID string `json:"cf_transfer_id"`
		Status       string `json:"status"`
		TransferUTR  string `json:"transfer_utr"`
	}
	if _, err := doPayoutHTTP(ctx, p.client, http.MethodGet, p.baseURL+"/payout/transfers?cf_transfer_id="+providerTransferID, p.authHeaders(), nil, &res); err != nil {
		return TransferResult{}, err
	}
	return TransferResult{
		ProviderTransferID: res.CFTransferID,
		Status:             mapCashfreePayoutStatus(res.Status),
		UTR:                res.TransferUTR,
		InitiatedAt:        time.Now().UTC(),
	}, nil
}

func (p *CashfreePayoutProvider) VerifyWebhook(_ context.Context, headers http.Header, rawBody []byte) (VerifiedPayoutEvent, error) {
	if len(rawBody) == 0 || len(rawBody) > 64*1024 {
		return VerifiedPayoutEvent{}, errors.New("invalid webhook payload")
	}
	ts := strings.TrimSpace(headers.Get("x-webhook-timestamp"))
	sig := strings.TrimSpace(headers.Get("x-webhook-signature"))
	if ts == "" || sig == "" {
		return VerifiedPayoutEvent{}, errors.New("missing cashfree payout webhook signature")
	}
	mac := hmac.New(sha256.New, []byte(p.webhookSecret))
	_, _ = mac.Write(append([]byte(ts), rawBody...))
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(sig)) {
		return VerifiedPayoutEvent{}, errors.New("invalid cashfree payout webhook signature")
	}
	var evt struct {
		Type string `json:"type"`
		Data struct {
			TransferID     string  `json:"transfer_id"`
			CFTransferID   string  `json:"cf_transfer_id"`
			Status         string  `json:"status"`
			TransferAmount float64 `json:"transfer_amount"`
			TransferUTR    string  `json:"transfer_utr"`
			FailureReason  string  `json:"reason"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawBody, &evt); err != nil {
		return VerifiedPayoutEvent{}, err
	}
	return VerifiedPayoutEvent{
		Provider:           payoutProviderCashfree,
		EventID:            evt.Type + ":" + evt.Data.CFTransferID,
		ProviderTransferID: evt.Data.CFTransferID,
		TransferID:         evt.Data.TransferID,
		EventType:          evt.Type,
		Status:             mapCashfreePayoutStatus(evt.Data.Status),
		AmountMinor:        int64(evt.Data.TransferAmount*100 + 0.5),
		UTR:                evt.Data.TransferUTR,
		FailureReason:      evt.Data.FailureReason,
		EventAt:            time.Now().UTC(),
	}, nil
}

func mapCashfreePayoutStatus(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "SUCCESS":
		return "succeeded"
	case "FAILED", "REJECTED":
		return "failed"
	case "REVERSED":
		return "reversed"
	default:
		return "processing"
	}
}
