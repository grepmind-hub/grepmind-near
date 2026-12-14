# Abashyaka Payment & Settlement Operations Guide (COD & UPI)

This guide covers the end-to-end operational and financial validation workflow for **Merchants**, **Riders**, and **Platform Admins** across **UPI (Sandbox)** and **Cash on Delivery (Synthetic QA)** orders.

> **Environment Safety Notice:** All live/real-money gates (`upi_enabled`, `cod_enabled`, `merchant_settlement_enabled`, `payout_enabled`, `real_money_enabled`) remain **disabled** during QA validation. All settlements run through `IsolatedQAPayoutProvider` and balanced double-entry journals (`financial_journals`).

---

## 1. Prerequisites (One-Time Setup)

### 1.1 Merchant Bank Beneficiary Registration (Merchant Android App)
1. Open **Merchant Workspace → Earnings** (or **Register Bank Details** quick action).
2. Tap **Register Bank Beneficiary** (`POST /api/v1/merchant/businesses/{businessId}/bank-beneficiary`).
3. Enter **Account Holder Name**, **Account Number**, **IFSC Code**, and **Bank Name**.
4. Status starts as `pending_verification`.

### 1.2 Rider Bank Beneficiary Registration (Rider Android App)
1. Open **Rider Workspace → Earnings**.
2. Tap **Register Bank Beneficiary** (`POST /api/v1/rider/bank-beneficiary`).
3. Enter **Account Holder Name**, **Account Number**, **IFSC Code**, and **Bank Name**.
4. Status starts as `pending_verification`.

### 1.3 Admin Beneficiary Verification (Admin Web Portal)
1. Open **Admin Portal → Finance & Taxation → Settlements** (`MerchantSettlementFinanceView`).
2. Locate the pending record in the **Bank Beneficiary Verification & Penny-Drop** table (`GET /api/v1/admin/finance/beneficiaries`).
3. Click **Inspect** to review masked account & IFSC details, then click **Verify** (`POST /api/v1/admin/finance/beneficiaries/{id}/verify`).
   - *Maker-Checker Rule:* The Admin verifying a beneficiary must have `finance.post` permission and cannot be the same user who created the beneficiary record.
4. Confirm status changes to `verified`.

### 1.4 Statutory & Policy Configuration (Admin Web Portal)
- **GST & HSN/SAC:** Configure product-level HSN/SAC, GST rate (bps), and tax-inclusive flag in **Finance & Taxation → GST Tax Master → Product GST & HSN** or **Merchant Registry → View details → Product Catalog**.
- **Commission Policy:** Ensure an **approved** commission policy exists in **Settlements → Commission policy versions** (draft policies never apply).
- **Rider Compensation Policy:** Ensure an active `rider_compensation_policies` record exists for the delivery locality so completed deliveries record `delivery_earning` (instead of `unpriced`).

---

## 2. Order & Collection Flows

### 2.1 UPI (Sandbox) Order Flow
1. **Customer:** Places order with UPI → completes sandbox capture (`POST /api/v1/orders/{id}/sandbox-payment-outcomes`) → `customer_orders.payment_status` becomes `paid` and a balanced capture journal is posted.
2. **Merchant:** Accepts order → Marks **Preparing** → Marks **Ready for Pickup**.
3. **Rider:** Accepts delivery offer → Verifies merchant pickup code → Delivers to customer using 8-digit customer delivery verification code.
4. **Result:** Order is `delivered` and appears in **Admin → Settlements → Eligible delivered orders** (`payment_source = 'sandbox_upi'`).

### 2.2 Cash on Delivery (COD) Flow
1. **Customer:** Places COD order (`cod_obligations` created).
2. **Merchant & Rider:** Same pickup and customer delivery OTP verification flow.
3. **COD Collection:** On customer OTP handover, the backend atomically records `cod_collections` and posts a balanced journal (`DR rider_cash_receivable` / `CR cod_collection_clearing`).
   - *Accounting Rule:* COD collection does **not** mark `payment_status = 'paid'` and does **not** auto-accrue merchant payables.
4. **Rider Cash Remittance (Rider Android App):**
   - Rider opens **Rider Workspace → Cash Liability / Remittances**.
   - Submits remittance claim (`POST /api/v1/rider/cash-remittances`) with reference and amount.
5. **Admin COD Verification (Admin Web Portal):**
   - Open **Finance & Taxation → COD Finance** (`CODFinanceView`).
   - Review the submitted remittance and click **Verify** with a mandatory review reason (`POST /api/v1/admin/cod/remittances/{remittanceId}/review`).
   - Once verified, the rider's unremitted COD liability drops to `₹0.00`, and the verified remittance becomes eligible to fund merchant COD settlement batches (`verified_cod_remittance`).

---

## 3. Merchant Payable Accrual & Settlement Process (Admin Web Portal)

Open **Admin Portal → Finance & Taxation → Settlements**:

1. **Accrue Payable (`POST /api/v1/admin/finance/orders/{orderId}/accrue-payable`):**
   - In **Eligible delivered orders**, verify priced items match item count and click **Accrue payable**.
   - The backend creates an immutable `merchant_payable_snapshots` row recording:
     - `Customer Gross` & `Partner Supply`
     - `Product GST` (`product_gst_collected_minor`)
     - `Commission` + `Commission GST` (18% on platform commission)
     - `GST TCS` & `Income Tax TDS`
     - `Net Payable` (`net_payable_minor`)
2. **Ensure Funding Backing:**
   - **UPI orders:** Create/verify a **Synthetic UPI funding pool** (`synthetic_qa_pool`) matching the verified sandbox capture.
   - **COD orders:** Ensure the rider's COD remittance is **verified** in **COD Finance** (`verified_cod_remittance`).
3. **Create & Transition Settlement Batch:**
   - Select unallocated payables in **Payable snapshots** and click **Create simulated batch** (`POST /api/v1/admin/finance/settlements`).
   - **Approve** the batch (maker-checker enforced).
4. **Create & Execute Payout Transfer:**
   - Click **Create transfer** (`POST /api/v1/admin/finance/settlements/{batchId}/payout-transfer`) — requires a `verified` Merchant bank beneficiary.
   - **Approve** transfer → **Execute** (sandbox) → **Reconcile** (`POST /api/v1/admin/finance/payout-transfers/{transferId}/{approve,execute,reconcile}`).
5. **Merchant Verification (Merchant Android App):**
   - Merchant opens **Earnings / Settlements** and confirms the payable snapshot and reconciled settlement batch appear with matching net amounts (read-only).

---

## 4. Rider Earnings & Settlement Process (Admin Web Portal)

Open **Admin Portal → Finance & Taxation → Settlements → Rider treasury (Synthetic QA)**:

1. **Check Rider Readiness & COD Blocker:**
   - Inspect the **Rider settlement readiness & COD cash isolation** table:
     - **Unremitted COD** must be **`₹0.00`**. If `> ₹0.00`, rider settlement is blocked until all collected COD cash is remitted and verified in **COD Finance**. *(COD cash is never netted against rider earnings.)*
     - **Unbatched earnings** must be `> ₹0.00`.
     - **Verified bank** must show `Verified`.
2. **Ensure Rider Treasury Funding:**
   - Register a treasury source (`QA-BANK-...`) and funding evidence (`QA-FUND-...`), then click **Verify funding**.
3. **Create & Approve Rider Settlement Batch:**
   - Click **Create batch** next to the eligible rider (`POST /api/v1/admin/finance/riders/{riderId}/settlement-batches`).
   - Under pending batches, enter a review reason and click **Approve and reserve** (`POST /api/v1/admin/finance/rider-settlements/{batchId}/approve`).
4. **Create & Execute Payout Transfer:**
   - Click **Create transfer** (`POST /api/v1/admin/finance/rider-settlements/{batchId}/payout-transfer`).
   - Click **Approve transfer** → **Simulate** (`execute`) → **Reconcile**.
5. **Rider Verification (Rider Android App):**
   - Rider opens **Earnings → Settlement History** (`GET /api/v1/rider/settlements`) and confirms the reconciled batch and net payout amount match Admin Portal.

---

## 5. Reconciliation & Troubleshooting Checklist

| Symptom / Blocker | Root Cause | Resolution |
|---|---|---|
| `ErrBeneficiaryUnverified` on transfer creation | Merchant or Rider has no `verified` bank beneficiary | Register bank details in Mobile App → Verify in Admin **Beneficiary Verification** |
| `COD_REMITTANCE_REQUIRED` on Rider batch | Rider has unremitted COD cash (`collections > verified remittances`) | Rider submits remittance in App → Admin verifies in **COD Finance** |
| Rider deliveries show `unpriced` | No active `rider_compensation_policies` or posting disabled | Activate locality compensation policy and enable `RIDER_EARNINGS_POSTING_ENABLED` |
| `SELF_APPROVAL_FORBIDDEN` (HTTP 403) | Same Admin user attempting both creation and approval/verification | Sign in as a second Admin with `finance.post` for maker-checker approval |
| Order missing from **Eligible delivered orders** | UPI not captured (`payment_status != 'paid'`) or COD not yet collected | Complete sandbox UPI capture or customer OTP delivery handover |
