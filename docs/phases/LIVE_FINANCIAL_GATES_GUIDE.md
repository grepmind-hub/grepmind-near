# Abashyaka — Live Financial Gates Guide (`financial_feature_config`)

This document explains the **7 live financial gates** stored in `financial_feature_config` (`singleton = true`), what prerequisites are required before enabling them, and **where / how** to configure them safely.

---

## 1. The 7 Live Financial Gates

| # | Column Name | Default (Staging / Pre-Prod) | Purpose |
|---|---|---|---|
| 1 | `statutory_tax_enabled` | `false` | Enables live statutory GST tax calculation and `order_tax_snapshots` enforcement for production orders. |
| 2 | `statutory_billing_enabled` | `false` | Enables live statutory tax invoice / credit note issuance (`billing_documents`) for production orders. |
| 3 | `upi_enabled` | `false` | Enables live UPI payment collection (e.g. PhonePe) instead of sandbox-only capture. |
| 4 | `cod_enabled` | `false` | Enables live Cash-on-Delivery collection and rider cash liability tracking for production orders. |
| 5 | `merchant_settlement_enabled` | `false` | Enables live merchant settlement batching and bank transfer execution (vs `simulated_only`). |
| 6 | `payout_enabled` | `false` | Enables live rider/merchant payout beneficiary transfers. |
| 7 | `real_money_enabled` | `false` | Master switch authorizing real-money movement across payments, settlements, and payouts. |

---

## 2. What Is Needed Before Enabling Them

1. **CA & Legal Sign-Off:**
   - Approved GST Tax Master rules (`tax_rules`) for all active categories/HSN/SAC codes.
   - Approved `gst_tcs_rules` (1% / 0.5% split), `income_tax_tds_rules` (Section 194-O), and `merchant_commission_policies`.
   - Verified `platform_legal_profiles` and `compliance_licences` (FSSAI, GSTIN, PAN).
2. **Payment Gateway & Banking Setup:**
   - Production PhonePe / UPI merchant credentials and webhook signing secret configured in backend environment variables (never in Git).
   - Verified payout/settlement bank account and beneficiary onboarding (`payout_beneficiaries`).
3. **Private Storage & PDFs:**
   - MinIO / S3 `abashyaka-private` bucket provisioned with `readwrite` IAM access for `abashyaka-api`.
4. **Maker-Checker Governance:**
   - Distinct `finance.configure`, `finance.post`, and `finance.reverse` principals granted via `financial_access_grants`.

---

## 3. How & Where to Enable Them Safely

- **Database Table:** `financial_feature_config` (defined in `backend/migrations/030_financial_foundation.sql` and extended in `057`–`059`).
- **Authorized Backend Path:** Use the `finance.configure` permissioned Admin endpoint/service (which records `updated_by` and `change_reason` in the audit trail) rather than ad-hoc SQL updates.
- **Environment Separation:**
  - Keep `APP_ENV=qa` / `sandbox_*` flags isolated to staging.
  - In production (`APP_ENV=production`), `sandbox_payment_enabled`, `sandbox_cod_enabled`, `sandbox_merchant_settlement_enabled`, and `sandbox_rider_settlement_enabled` must remain `false`.
  - Enable the 7 live gates incrementally (e.g. `statutory_tax_enabled` + `statutory_billing_enabled` first, then `upi_enabled` / `cod_enabled`, and finally `merchant_settlement_enabled` / `payout_enabled` / `real_money_enabled`) only after each stage's acceptance sign-off.
