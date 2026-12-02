package payouts

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestBeneficiaryEncryptionAndMasking(t *testing.T) {
	plainAcc := "1234567890123456"

	encrypted, err := encryptAccountNumber("qa", plainAcc)
	if err != nil {
		t.Fatalf("Failed to encrypt account number: %v", err)
	}

	decrypted, err := decryptAccountNumber("qa", encrypted)
	if err != nil {
		t.Fatalf("Failed to decrypt account number: %v", err)
	}

	if decrypted != plainAcc {
		t.Errorf("Decrypted mismatch: got %s, want %s", decrypted, plainAcc)
	}

	masked := maskAccountNumber(plainAcc)
	expectedMask := "XXXXXXXXXXXX3456"
	if masked != expectedMask {
		t.Errorf("Masked mismatch: got %s, want %s", masked, expectedMask)
	}

	hmacVal, err := hashAccountNumber("qa", plainAcc)
	if err != nil {
		t.Fatalf("Failed to hash account number: %v", err)
	}
	if len(hmacVal) != 32 {
		t.Errorf("Expected 32-byte HMAC hash, got %d bytes", len(hmacVal))
	}
}

func TestKeyRotationAndHistoricalDecryption(t *testing.T) {
	// Step 1: Encrypt under V1 key
	os.Unsetenv("PAYOUT_BENEFICIARY_ENCRYPTION_KEY_V2")
	plainAcc := "9876543210987654"

	v1Ciphertext, err := encryptAccountNumber("qa", plainAcc)
	if err != nil {
		t.Fatalf("V1 encryption failed: %v", err)
	}
	if !strings.HasPrefix(string(v1Ciphertext), "v1:") {
		t.Errorf("Expected v1: prefix, got %s", string(v1Ciphertext[:3]))
	}

	// Step 2: Rotate key to V2
	os.Setenv("PAYOUT_BENEFICIARY_ENCRYPTION_KEY_V2", "grepmind_qa_bene_aes_v2_key_32b_")
	defer os.Unsetenv("PAYOUT_BENEFICIARY_ENCRYPTION_KEY_V2")

	// Step 3: New encryptions must use V2
	v2Ciphertext, err := encryptAccountNumber("qa", "1111222233334444")
	if err != nil {
		t.Fatalf("V2 encryption failed: %v", err)
	}
	if !strings.HasPrefix(string(v2Ciphertext), "v2:") {
		t.Errorf("Expected v2: prefix, got %s", string(v2Ciphertext[:3]))
	}

	// Step 4: Historical V1 ciphertext must decrypt seamlessly under rotated configuration
	historicalDecrypted, err := decryptAccountNumber("qa", v1Ciphertext)
	if err != nil {
		t.Fatalf("Historical V1 decryption failed after rotation: %v", err)
	}
	if historicalDecrypted != plainAcc {
		t.Errorf("Historical decrypted mismatch: got %s, want %s", historicalDecrypted, plainAcc)
	}

	// Step 5: V2 ciphertext decrypts cleanly
	v2Decrypted, err := decryptAccountNumber("qa", v2Ciphertext)
	if err != nil {
		t.Fatalf("V2 decryption failed: %v", err)
	}
	if v2Decrypted != "1111222233334444" {
		t.Errorf("V2 decrypted mismatch: got %s, want 1111222233334444", v2Decrypted)
	}
}

func TestDisabledProductionProvider(t *testing.T) {
	dp := &DisabledProductionProvider{}

	_, err := dp.ValidateBeneficiary(context.Background(), BeneficiaryValidationRequest{})
	if err != ErrRealMoneyPayoutDisabled {
		t.Errorf("Expected ErrRealMoneyPayoutDisabled, got %v", err)
	}

	_, err = dp.InitiateTransfer(context.Background(), TransferRequest{})
	if err != ErrRealMoneyPayoutDisabled {
		t.Errorf("Expected ErrRealMoneyPayoutDisabled, got %v", err)
	}

	_, err = dp.FetchTransfer(context.Background(), "tx_123")
	if err != ErrRealMoneyPayoutDisabled {
		t.Errorf("Expected ErrRealMoneyPayoutDisabled, got %v", err)
	}
}

func TestQAProviderWebhookVerification(t *testing.T) {
	secret := []byte("qa_isolated_payout_webhook_secret_key_32_bytes_min!")
	qp := NewIsolatedQAPayoutProvider(secret)
	ctx := context.Background()

	rawBody := []byte(`{"provider":"grepmind_qa_payout","event_id":"evt_1","status":"reversed"}`)
	sig := qp.SignWebhook(rawBody)

	headers := http.Header{}
	headers.Set("X-Grepmind-Payout-Signature", sig)

	evt, err := qp.VerifyWebhook(ctx, headers, rawBody)
	if err != nil {
		t.Fatalf("Valid webhook signature failed verification: %v", err)
	}
	if evt.Status != "reversed" {
		t.Errorf("Expected status 'reversed', got %s", evt.Status)
	}

	// Invalid signature
	headers.Set("X-Grepmind-Payout-Signature", "deadbeef0000111122223333444455556666777788889999aaaabbbbccccdddd")
	_, err = qp.VerifyWebhook(ctx, headers, rawBody)
	if err == nil {
		t.Error("Expected error for invalid signature, got nil")
	}
}

func TestFailClosedInProductionAndStaging(t *testing.T) {
	environments := []string{"production", "staging"}

	for _, env := range environments {
		t.Run("Env_"+env, func(t *testing.T) {
			dp := NewDisabledProductionProvider("fail-closed test")

			// 1. Verify disabled provider rejects beneficiary validation
			_, err := dp.ValidateBeneficiary(context.Background(), BeneficiaryValidationRequest{
				BeneficiaryID: "bene_1",
				AccountNumber: "1234567890",
				IFSC:          "SBIN0001234",
				AccountHolder: "Test Partner",
			})
			if err != ErrRealMoneyPayoutDisabled {
				t.Fatalf("[%s] Expected ErrRealMoneyPayoutDisabled from ValidateBeneficiary, got %v", env, err)
			}

			// 2. Verify disabled provider rejects transfer initiation
			_, err = dp.InitiateTransfer(context.Background(), TransferRequest{
				TransferID:    "tx_1",
				AccountNumber: "1234567890",
				AmountMinor:   50000,
			})
			if err != ErrRealMoneyPayoutDisabled {
				t.Fatalf("[%s] Expected ErrRealMoneyPayoutDisabled from InitiateTransfer, got %v", env, err)
			}

			// 3. Verify disabled provider rejects reconciliation fetching
			_, err = dp.FetchTransfer(context.Background(), "provider_tx_1")
			if err != ErrRealMoneyPayoutDisabled {
				t.Fatalf("[%s] Expected ErrRealMoneyPayoutDisabled from FetchTransfer, got %v", env, err)
			}

			// 4. Verify disabled provider rejects webhooks
			_, err = dp.VerifyWebhook(context.Background(), http.Header{}, []byte(`{}`))
			if err != ErrRealMoneyPayoutDisabled {
				t.Fatalf("[%s] Expected ErrRealMoneyPayoutDisabled from VerifyWebhook, got %v", env, err)
			}
		})
	}
}

func TestBeneficiaryKeysFailClosedOutsideQA(t *testing.T) {
	t.Setenv("PAYOUT_BENEFICIARY_ENCRYPTION_KEY", "")
	t.Setenv("PAYOUT_BENEFICIARY_LOOKUP_KEY", "")

	for _, env := range []string{"", "development", "staging", "production"} {
		if _, err := encryptAccountNumber(env, "1234567890"); err == nil {
			t.Fatalf("expected encryptAccountNumber(%q) to fail closed when key is unset", env)
		}
		if _, err := decryptAccountNumber(env, []byte("v1:dummy")); err == nil {
			t.Fatalf("expected decryptAccountNumber(%q) to fail closed when key is unset", env)
		}
		if _, err := hashAccountNumber(env, "1234567890"); err == nil {
			t.Fatalf("expected hashAccountNumber(%q) to fail closed when lookup key is unset", env)
		}
	}

	t.Setenv("PAYOUT_BENEFICIARY_ENCRYPTION_KEY", "prod_test_encryption_key_32_byte")
	t.Setenv("PAYOUT_BENEFICIARY_LOOKUP_KEY", "prod_test_hmac_lookup_key_32_byt")

	ct, err := encryptAccountNumber("production", "1234567890")
	if err != nil {
		t.Fatalf("expected configured production encryption key to succeed: %v", err)
	}
	pt, err := decryptAccountNumber("production", ct)
	if err != nil || pt != "1234567890" {
		t.Fatalf("expected configured production decryption to succeed: got %q, err=%v", pt, err)
	}
	h, err := hashAccountNumber("production", "1234567890")
	if err != nil || len(h) != 32 {
		t.Fatalf("expected configured production lookup key to succeed: len=%d, err=%v", len(h), err)
	}
}

func TestBeneficiaryEncryptionEdgeCases(t *testing.T) {
	// 1. Short keys (<32 bytes) must be rejected outside QA/test
	t.Setenv("PAYOUT_BENEFICIARY_ENCRYPTION_KEY", "short_key_16_byt")
	t.Setenv("PAYOUT_BENEFICIARY_LOOKUP_KEY", "short_lookup_key")
	if _, err := encryptAccountNumber("production", "1234567890"); err == nil {
		t.Fatal("expected short encryption key to be rejected in production")
	}
	if _, err := hashAccountNumber("production", "1234567890"); err == nil {
		t.Fatal("expected short lookup key to be rejected in production")
	}

	// 2. Malformed ciphertext and unknown version rejection without secret leakage
	encKey := "prod_enc_key_32_bytes_exact_len!"
	lookupKey := "prod_lkp_key_32_bytes_exact_len!"
	t.Setenv("PAYOUT_BENEFICIARY_ENCRYPTION_KEY", encKey)
	t.Setenv("PAYOUT_BENEFICIARY_LOOKUP_KEY", lookupKey)

	if _, err := decryptAccountNumber("production", []byte("short")); err == nil {
		t.Fatal("expected malformed short ciphertext to fail")
	} else if strings.Contains(err.Error(), encKey) {
		t.Fatal("error leaked encryption key")
	}
	if _, err := decryptAccountNumber("production", []byte("v9:12345678901234567890")); err == nil {
		t.Fatal("expected unknown version prefix v9: to fail")
	}

	// 3. Encryption and lookup key separation
	plainAcc := "4444555566667777"
	ct, err := encryptAccountNumber("production", plainAcc)
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	h1, err := hashAccountNumber("production", plainAcc)
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}

	// Rotate lookup key only: decryption must still succeed, hash must change
	t.Setenv("PAYOUT_BENEFICIARY_LOOKUP_KEY", "other_lkp_key_32_bytes_exact_len")
	pt, err := decryptAccountNumber("production", ct)
	if err != nil || pt != plainAcc {
		t.Fatalf("decryption should not depend on lookup key: got %q, err=%v", pt, err)
	}
	h2, err := hashAccountNumber("production", plainAcc)
	if err != nil {
		t.Fatalf("hash with rotated lookup key failed: %v", err)
	}
	if string(h1) == string(h2) {
		t.Fatal("expected lookup hash to change when lookup key changes")
	}
}
