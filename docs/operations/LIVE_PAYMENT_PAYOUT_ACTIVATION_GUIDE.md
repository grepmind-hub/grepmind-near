# Abashyaka Live Payment & Payout Activation Guide (Razorpay / Cashfree)

This step-by-step guide explains how to enable **real UPI payments**, **live COD**, and **real Merchant & Rider bank payouts** once your Razorpay / RazorpayX or Cashfree / Cashfree Payouts credentials are ready.

---

## Step 1: Collect Provider Credentials & Whitelist Server IP

### Option A — Razorpay & RazorpayX
1. Complete KYB/KYC and activate **Razorpay Payment Gateway** + **RazorpayX Payouts** (with Fund Account Validation / penny-drop enabled).
2. Fund your **RazorpayX Current/Virtual Account** and note the **Source Account Number**.
3. Whitelist your API server's static outbound IP in the RazorpayX dashboard.
4. Generate **Live API Key ID**, **Key Secret**, and **Webhook Secrets** (minimum 16 characters):
   - Payment webhook URL: `https://api.abashyaka.com/api/v1/payments/webhooks/razorpay`
     - Subscribe to: `payment.captured`, `payment.failed`, `refund.processed`, `refund.failed`
   - Payout webhook URL: `https://api.abashyaka.com/api/v1/payouts/webhooks/razorpayx`
     - Subscribe to: `payout.processed`, `payout.failed`, `payout.reversed`

### Option B — Cashfree PG & Cashfree Payouts
1. Complete KYB/KYC and activate **Cashfree Payment Gateway** + **Cashfree Payouts V2** (with Bank Account Verification / BAV enabled).
2. Whitelist your API server's static outbound IP and fund your Cashfree Payouts account.
3. Generate **Client ID**, **Client Secret**, and **Webhook Secrets** (minimum 16 characters):
   - Payment webhook URL: `https://api.abashyaka.com/api/v1/payments/webhooks/cashfree`
   - Payout webhook URL: `https://api.abashyaka.com/api/v1/payouts/webhooks/cashfree`

---

## Step 2: Configure Environment Variables (`/opt/abashyaka/secrets/deployment.env`)

Set `APP_ENV=production` and **disable all QA/sandbox flags** (`ValidateProductionGuards` in `backend/pkg/config/config.go` enforces this on startup):

```dotenv
APP_ENV=production

# Disable all QA / Sandbox flags in production
QA_OTP_DELIVERY_ENABLED=false
FCM_TEST_OTP_ENABLED=false
SANDBOX_COD_ENABLED=false
PAYMENT_SANDBOX_ENABLED=false
RIDER_EARNINGS_ALLOW_SYNTHETIC=false

# Real SMS OTP & Rider Earnings
SMS_PROVIDER=fast2sms
RIDER_EARNINGS_POSTING_ENABLED=true
RIDER_EARNINGS_POLICY_APPROVED=true
MERCHANT_SETTLEMENT_LIVE_ENABLED=true
```

### Add Your Chosen Provider Keys

#### If using Razorpay + RazorpayX:
```dotenv
PAYMENT_PROVIDER=razorpay
RAZORPAY_KEY_ID=rzp_live_xxxxxxxxxxxx
RAZORPAY_KEY_SECRET=xxxxxxxxxxxxxxxxxxxx
RAZORPAY_WEBHOOK_SECRET=your_payment_webhook_secret_min_16_chars

PAYOUT_PROVIDER=razorpayx
RAZORPAYX_ACCOUNT_NUMBER=232323xxxxxxxxxx
RAZORPAYX_WEBHOOK_SECRET=your_payout_webhook_secret_min_16_chars
```

#### If using Cashfree PG + Cashfree Payouts:
```dotenv
PAYMENT_PROVIDER=cashfree
CASHFREE_CLIENT_ID=xxxxxxxxxxxxxxxx
CASHFREE_CLIENT_SECRET=xxxxxxxxxxxxxxxx
CASHFREE_WEBHOOK_SECRET=your_payment_webhook_secret_min_16_chars
CASHFREE_BASE_URL=https://api.cashfree.com/pg

PAYOUT_PROVIDER=cashfree
CASHFREE_PAYOUT_CLIENT_ID=xxxxxxxxxxxxxxxx
CASHFREE_PAYOUT_CLIENT_SECRET=xxxxxxxxxxxxxxxx
CASHFREE_PAYOUT_WEBHOOK_SECRET=your_payout_webhook_secret_min_16_chars
CASHFREE_PAYOUT_BASE_URL=https://payout-api.cashfree.com
```

Restart the API container after updating `deployment.env`:
```bash
cd /mnt/d/abashyaka-hub/deploy/abashyaka
docker compose --env-file /opt/abashyaka/secrets/deployment.env up -d --build api
```

---

## Step 3: Enable Live Feature Flags in PostgreSQL (`financial_feature_config`)

Turn **OFF** all `sandbox_*` flags and turn **ON** the live production flags in `financial_feature_config`:

```sql
UPDATE financial_feature_config
SET
  financial_posting_enabled           = true,
  payment_intent_creation_enabled     = true,
  payment_attempt_creation_enabled    = true,
  statutory_tax_enabled               = true,
  statutory_billing_enabled           = true,

  -- Disable sandbox flags
  sandbox_payment_enabled             = false,
  sandbox_cod_enabled                 = false,
  sandbox_merchant_settlement_enabled = false,
  sandbox_rider_settlement_enabled    = false,

  -- Enable live production flags
  upi_enabled                         = true,
  cod_enabled                         = true,
  merchant_settlement_enabled         = true,
  payout_enabled                      = true,
  real_money_enabled                  = true,

  change_reason = 'Activate live Razorpay/Cashfree payments, COD, and bank payouts',
  updated_at    = now()
WHERE singleton = true;
```

---

## Step 4: Pre-Flight Data Checklist (Admin Portal)

1. **Two Separate Finance Admins:** Ensure at least two active Admin accounts hold `finance.post` / `finance.configure` (for maker-checker separation).
2. **Commission & Rider Policies:**
   - Approve `merchant_commission_policies` for your live merchants/verticals in **Admin Portal → Settlements → Commission policy versions**.
   - Ensure active non-synthetic (`is_synthetic = false`) `rider_compensation_policies` rows exist for your service localities.
3. **Merchant GST & HSN/SAC:** Verify HSN/SAC codes and GST rates in **Admin Portal → GST Tax Master → Product GST & HSN**.

---

## Step 5: Live End-to-End Test Plan (Start with ₹1–₹10 Real Order)

1. **Beneficiary & Penny-Drop Test:**
   - Merchant registers bank account in **Merchant App → Earnings**.
   - Rider registers bank account in **Rider App → Earnings**.
   - Second Finance Admin opens **Admin Portal → Settlements → Bank Beneficiary Verification** and clicks **Verify** (`ValidateBeneficiary` executes live ₹1 penny-drop and marks status `verified`).
2. **Live UPI Order & Webhook Test:**
   - Customer places a low-value (₹1–₹10) GST product order via **UPI** and completes payment.
   - Confirm `POST /api/v1/payments/webhooks/{provider}` verifies the HMAC signature, marks `customer_orders.payment_status = 'paid'`, and posts a balanced capture journal.
   - Complete pickup & customer OTP delivery; confirm order appears in **Admin → Settlements → Eligible delivered orders**.
3. **Live COD Order & Remittance Test:**
   - Customer places a low-value **COD** order; Rider completes customer OTP delivery (`cod_collections` recorded).
   - Rider submits COD remittance in **Rider App → Cash Accountability**; Admin verifies in **COD Finance** (`Unremitted COD` drops to `₹0.00`).
4. **Live Merchant & Rider Payout Execution:**
   - Admin 1 runs **Accrue payable** (verify Product GST, Commission + 18% GST, TCS, TDS, Net Payable) and creates the settlement batch.
   - Admin 2 **reviews & approves** the batch, creates payout transfer, approves, and executes (`InitiateTransfer`).
   - Confirm live webhook (`payout.processed`) updates transfer status to `succeeded` with a real bank **`UTR`**, and verify the settled amount appears in Merchant/Rider App **Earnings & Settlements**.
