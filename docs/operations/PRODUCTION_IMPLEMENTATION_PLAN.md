# Abashyaka Production Implementation Plan

**Target Branch:** `abashyaka-dev-16-production`  
**Related Guides:**
- [LIVE_PAYMENT_PAYOUT_ACTIVATION_GUIDE.md](LIVE_PAYMENT_PAYOUT_ACTIVATION_GUIDE.md)
- [PRODUCTION_FINANCE_USER_GUIDE.md](PRODUCTION_FINANCE_USER_GUIDE.md)

---

## Phase 1 — Pre-Live Polish & Verification (No Provider Keys Required)

### 1.1 Web Portal (Admin & Merchant Web)
- [x] **Admin Header Identity (`apps/admin-web/components/AdminHeader.tsx`):** Display the signed-in Admin's `display_name` / `email` (e.g., `superadmin` vs `finance@abashyaka.com`) instead of the generic `Admin session` label so Maker-Checker handoffs are unambiguous.
- [x] **T+1 Batch Filter & UTR Search (`apps/admin-web/components/MerchantSettlementFinanceView.tsx`):** Add a filter for `scheduled_t1` draft batches and search by bank **UTR** / batch reference.
- [ ] **Merchant Web Parity Check (`apps/merchant-web`):** Verify Merchant Web displays the updated **Product GST / Commission (+18% GST) / TCS / TDS** breakdown, **Bank Beneficiary**, and **ORDER BILL SUMMARY** PDF download.

### 1.2 Mobile App (Flutter)
- [x] **Merchant Catalog GST/HSN Visibility (`apps/mobile`):** Surface each product's assigned **HSN/SAC** and **GST rate** in the Merchant mobile catalog screen to match Admin Portal.

### 1.3 Backend & Database Verification
- [ ] **PostGIS Integration Suite (`TEST_DATABASE_DSN`):** Run the full Go database integration test suite against a disposable PostGIS container covering `merchantfinance` live-mode SQL, `codcash` live-mode gates, `RepriceUnpriced`, `gstr1_hsn_summary`, and `ReconcileChallan`.

---

## Phase 2 — Live Payment SDK & Provider Wiring

### 2.1 Customer App Live UPI Checkout (`apps/mobile`)
- [ ] **Gateway SDK Integration:** Wire the official **Razorpay** or **Cashfree** Flutter checkout SDK in the Customer checkout flow to handle `razorpay://checkout/...` or `cashfree://session/...` session responses from `POST /api/v1/orders/{id}/payment-sessions`.
- [ ] **Timeout & Retry UX:** Verify pending/ambiguous payment states poll `GET /api/v1/orders/{id}/payment` cleanly without creating duplicate payment attempts.

### 2.2 Provider Onboarding & Webhooks
- [ ] Complete KYB/KYC for **Razorpay + RazorpayX** or **Cashfree PG + Cashfree Payouts** (with penny-drop validation enabled).
- [ ] Fund the provider current/virtual/escrow payout account and whitelist the API server's static outbound IP.
- [ ] Register production webhook URLs:
  - Payments: `https://api.abashyaka.com/api/v1/payments/webhooks/{razorpay|cashfree}`
  - Payouts: `https://api.abashyaka.com/api/v1/payouts/webhooks/{razorpayx|cashfree}`

---

## Phase 3 — Production Cutover & Configuration

### 3.1 Environment Configuration (`/opt/abashyaka/secrets/deployment.env`)
- [ ] Set `APP_ENV=production` and disable all QA/sandbox flags (`QA_OTP_DELIVERY_ENABLED=false`, `FCM_TEST_OTP_ENABLED=false`, `SANDBOX_COD_ENABLED=false`, `PAYMENT_SANDBOX_ENABLED=false`, `RIDER_EARNINGS_ALLOW_SYNTHETIC=false`).
- [ ] Set `SMS_PROVIDER=fast2sms` with production Fast2SMS API key and approved OTP template ID.
- [ ] Set `RIDER_EARNINGS_POSTING_ENABLED=true`, `RIDER_EARNINGS_POLICY_APPROVED=true`, `MERCHANT_SETTLEMENT_LIVE_ENABLED=true`, and `MERCHANT_SETTLEMENT_SCHEDULE_ENABLED=true`.
- [ ] Populate `PAYMENT_PROVIDER` and `PAYOUT_PROVIDER` credentials (`RAZORPAY_*` or `CASHFREE_*`).
- [ ] Rebuild and restart `api` container via Docker Compose.

### 3.2 Feature Flags (`financial_feature_config`)
- [ ] Disable `sandbox_payment_enabled`, `sandbox_cod_enabled`, `sandbox_merchant_settlement_enabled`, `sandbox_rider_settlement_enabled`.
- [ ] Enable `upi_enabled`, `cod_enabled`, `merchant_settlement_enabled`, `payout_enabled`, `real_money_enabled` (keeping `statutory_tax_enabled = true`, `statutory_billing_enabled = true`, `financial_posting_enabled = true`).

### 3.3 Master Data & Policies
- [ ] Verify two separate Admin principals hold `finance.read`, `finance.post`, and `finance.configure`.
- [ ] Approve `merchant_commission_policies` for all live merchants/verticals.
- [ ] Activate non-synthetic (`is_synthetic = false`) `rider_compensation_policies` for all active localities.
- [ ] Verify merchant GSTIN, FSSAI, and product HSN/SAC + GST rates in **GST Tax Master**.

---

## Phase 4 — Controlled Live Smoke Test (₹1–₹10) & Release Sign-Off

- [ ] **Physical Device Auth & Push:** Verify real Fast2SMS OTP login and real FCM order-offer notifications on physical Android devices (without `FCM_TEST_OTP_ENABLED`).
- [ ] **Penny-Drop Verification:** Register real Merchant & Rider bank accounts and verify via **Admin Portal → Settlements → Bank Beneficiary Verification**.
- [ ] **Live UPI Order:** Place a ₹1–₹10 GST product order via UPI, confirm HMAC webhook capture (`payment_status = paid`), deliver via OTP, and verify `ORDER BILL SUMMARY` PDF.
- [ ] **Live COD Order:** Place a ₹1–₹10 COD order, deliver via OTP, submit decimal COD remittance in Rider App, and verify in **Admin → COD Finance** (`Unremitted COD = ₹0.00`).
- [ ] **Live Payout & UTR Reconciliation:** Accrue payable, review & approve settlement batches (Maker-Checker), execute IMPS/NEFT transfer, confirm webhook `UTR`, and verify amounts in Merchant & Rider apps.
- [ ] **Statutory Filing Check:** Export **GSTR-1 Table 12 (HSN summary)** in **Accounting & Reports** and verify **TCS/TDS Challan Reconciliation**.
