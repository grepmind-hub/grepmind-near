package payouts

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/financialledger"
	"grepmind-near/backend/pkg/database"
)

type spyPayoutProvider struct {
	validateCalls int32
	transferCalls int32
	fetchCalls    int32
}

func (s *spyPayoutProvider) Name() string { return "spy_qa_provider" }

func (s *spyPayoutProvider) ValidateBeneficiary(_ context.Context, req BeneficiaryValidationRequest) (BeneficiaryValidationResult, error) {
	atomic.AddInt32(&s.validateCalls, 1)
	return BeneficiaryValidationResult{
		Status:                "verified",
		ProviderBeneficiaryID: "spy_bene_" + req.BeneficiaryID[:8],
		Evidence:              map[string]any{"source": "spy"},
	}, nil
}

func (s *spyPayoutProvider) InitiateTransfer(_ context.Context, req TransferRequest) (TransferResult, error) {
	atomic.AddInt32(&s.transferCalls, 1)
	return TransferResult{ProviderTransferID: "spy_tx_" + req.TransferID[:8], Status: "succeeded", UTR: "SPYUTR1"}, nil
}

func (s *spyPayoutProvider) FetchTransfer(_ context.Context, providerTransferID string) (TransferResult, error) {
	atomic.AddInt32(&s.fetchCalls, 1)
	return TransferResult{ProviderTransferID: providerTransferID, Status: "succeeded", UTR: "SPYUTR1"}, nil
}

func (s *spyPayoutProvider) VerifyWebhook(_ context.Context, _ http.Header, _ []byte) (VerifiedPayoutEvent, error) {
	return VerifiedPayoutEvent{}, nil
}

func TestBeneficiaryAndPayoutNegativeAuthorizationIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set; skipping DB-backed negative authorization tests")
	}
	db, err := database.Open(dsn, 5, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	spy := &spyPayoutProvider{}
	svc := NewService(db, spy, "qa")

	customerID := uuid.NewString()
	merchantID := uuid.NewString()
	riderID := uuid.NewString()
	plainAdminID := uuid.NewString()
	financeAdminID := uuid.NewString()
	for _, u := range []struct{ id, phone string }{
		{customerID, "+9196" + uuid.NewString()[:8]},
		{merchantID, "+9197" + uuid.NewString()[:8]},
		{riderID, "+9198" + uuid.NewString()[:8]},
		{plainAdminID, "+9199" + uuid.NewString()[:8]},
		{financeAdminID, "+9195" + uuid.NewString()[:8]},
	} {
		if _, err := db.Exec(`INSERT INTO users(id,phone_e164,status) VALUES($1,$2,'active') ON CONFLICT(phone_e164) DO NOTHING`, u.id, u.phone); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin'),($2,'admin') ON CONFLICT DO NOTHING`, plainAdminID, financeAdminID); err != nil {
		t.Fatal(err)
	}
	var rootID string
	if err := db.Get(&rootID, `SELECT id::text FROM users WHERE phone_e164='+910000000000' AND status='active'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO financial_access_grants(user_id,permission,granted_by,approved_by,reason) VALUES($1,'finance.post',$2,$3,'Stage 0 test') ON CONFLICT DO NOTHING`, financeAdminID, plainAdminID, rootID); err != nil {
		t.Fatal(err)
	}

	// Create a pending rider beneficiary owned by riderID
	encAcc, err := encryptAccountNumber("qa", "123456789012")
	if err != nil {
		t.Fatal(err)
	}
	hmacAcc, err := hashAccountNumber("qa", "123456789012")
	if err != nil {
		t.Fatal(err)
	}
	var beneID string
	if err := db.QueryRowx(`INSERT INTO bank_beneficiaries(
		beneficiary_type, rider_user_id, account_holder_name, account_number_encrypted,
		account_number_masked, account_number_hmac, ifsc_code, bank_name,
		verification_status, created_by
	) VALUES('rider',$1,'Test Rider',$2,'XXXXXXXX9012',$3,'SBIN0001234','SBI','pending_verification',$1)
	RETURNING id::text`, riderID, encAcc, hmacAcc).Scan(&beneID); err != nil {
		t.Fatal(err)
	}

	// 1. Non-admins cannot read masked beneficiary via Admin GetBeneficiary
	for _, actor := range []string{customerID, merchantID, riderID} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/finance/beneficiaries/"+beneID, nil)
		svc.GetBeneficiary(rec, req, actor, beneID)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for non-admin GetBeneficiary(%s), got %d", actor, rec.Code)
		}
	}

	// 2. Read-only admin CAN read masked beneficiary via GetBeneficiary
	recRead := httptest.NewRecorder()
	reqRead := httptest.NewRequest(http.MethodGet, "/api/v1/admin/finance/beneficiaries/"+beneID, nil)
	svc.GetBeneficiary(recRead, reqRead, plainAdminID, beneID)
	if recRead.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin GetBeneficiary, got %d (%s)", recRead.Code, recRead.Body.String())
	}

	// 3. Customer, merchant, rider, and read-only admin WITHOUT finance.post CANNOT verify; provider must NOT be called
	for _, actor := range []string{customerID, merchantID, riderID, plainAdminID} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/beneficiaries/"+beneID+"/verify", nil)
		svc.VerifyBeneficiary(rec, req, actor, beneID)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for unauthorized VerifyBeneficiary(%s), got %d", actor, rec.Code)
		}
	}
	if atomic.LoadInt32(&spy.validateCalls) != 0 {
		t.Fatalf("expected 0 provider ValidateBeneficiary calls on unauthorized attempts, got %d", spy.validateCalls)
	}

	// 4. Self-approval: if financeAdminID created a beneficiary, financeAdminID cannot verify it
	var selfBeneID string
	if err := db.QueryRowx(`INSERT INTO bank_beneficiaries(
		beneficiary_type, rider_user_id, account_holder_name, account_number_encrypted,
		account_number_masked, account_number_hmac, ifsc_code, bank_name,
		verification_status, created_by
	) VALUES('rider',$1,'Self Rider',$2,'XXXXXXXX9012',$3,'SBIN0001234','SBI','pending_verification',$4)
	RETURNING id::text`, uuid.NewString(), encAcc, hmacAcc, financeAdminID).Scan(&selfBeneID); err == nil {
		recSelf := httptest.NewRecorder()
		reqSelf := httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/beneficiaries/"+selfBeneID+"/verify", nil)
		svc.VerifyBeneficiary(recSelf, reqSelf, financeAdminID, selfBeneID)
		if recSelf.Code != http.StatusForbidden {
			t.Fatalf("expected 403 SELF_APPROVAL_FORBIDDEN, got %d (%s)", recSelf.Code, recSelf.Body.String())
		}
	}

	// 5. Authorized financeAdminID CAN verify pending beneficiary once; duplicate verification is blocked (409)
	recOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/beneficiaries/"+beneID+"/verify", nil)
	svc.VerifyBeneficiary(recOK, reqOK, financeAdminID, beneID)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for authorized VerifyBeneficiary, got %d (%s)", recOK.Code, recOK.Body.String())
	}
	if atomic.LoadInt32(&spy.validateCalls) != 1 {
		t.Fatalf("expected exactly 1 provider ValidateBeneficiary call, got %d", spy.validateCalls)
	}
	recDup := httptest.NewRecorder()
	reqDup := httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/beneficiaries/"+beneID+"/verify", nil)
	svc.VerifyBeneficiary(recDup, reqDup, financeAdminID, beneID)
	if recDup.Code != http.StatusConflict {
		t.Fatalf("expected 409 INVALID_STATE on duplicate verification, got %d", recDup.Code)
	}

	// 6. Payout transfer / rider settlement operations deny admin without finance.post
	ctx := context.Background()
	if _, err := svc.CreateRiderSettlementBatch(ctx, riderID, "2026-01-01", "2026-01-31", plainAdminID); !errors.Is(err, financialledger.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for CreateRiderSettlementBatch without finance.post, got %v", err)
	}
	if err := svc.ApproveRiderSettlementBatch(ctx, uuid.NewString(), plainAdminID, "test"); !errors.Is(err, financialledger.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for ApproveRiderSettlementBatch without finance.post, got %v", err)
	}
	if err := svc.ApprovePayoutTransfer(ctx, uuid.NewString(), plainAdminID, "test"); !errors.Is(err, financialledger.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for ApprovePayoutTransfer without finance.post, got %v", err)
	}
	if _, err := svc.ExecutePayoutTransfer(ctx, uuid.NewString(), plainAdminID); !errors.Is(err, financialledger.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for ExecutePayoutTransfer without finance.post, got %v", err)
	}
	if _, err := svc.ReconcileTransfer(ctx, uuid.NewString(), plainAdminID); !errors.Is(err, financialledger.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for ReconcileTransfer without finance.post, got %v", err)
	}
	if atomic.LoadInt32(&spy.transferCalls) != 0 || atomic.LoadInt32(&spy.fetchCalls) != 0 {
		t.Fatalf("expected 0 provider transfer/fetch calls on unauthorized attempts, got transfer=%d fetch=%d", spy.transferCalls, spy.fetchCalls)
	}
}
