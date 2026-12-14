# Abashyaka Production Finance, COD, Earnings & Settlement User Guide

**Audience:** Rider · Merchant · Platform Operations Admin · Finance Checker  
**Scope:** End-to-end production workflow for UPI & Cash on Delivery (COD) orders, COD cash remittance, GST/TCS/TDS accounting, and bank payout settlements.

---

## Quick Role & Separation Rules

1. **Two-Person Control (Maker-Checker):** A single Admin cannot both create and approve/verify the same commission policy, bank beneficiary, settlement batch, payable adjustment, or payout transfer.
   - **Operations Admin (Maker):** Prepares records, accrues payables, creates draft batches, submits/verifies operational readiness.
   - **Finance User (Checker — Admin with `finance.read`, `finance.post`, `finance.configure`):** Reviews, approves, verifies COD remittances & bank beneficiaries, executes payouts, and reconciles statutory filings.
2. **Strict COD vs. Earnings Separation:** Cash collected by a Rider on COD orders is **never** deducted from or netted against Rider delivery earnings. If a Rider has any unremitted COD (`> ₹0.00`), Rider earnings payout is blocked (`COD_REMITTANCE_REQUIRED`) until COD cash is remitted and verified by Finance.

---

## 1. Rider Guide

### 1.1 Step-by-Step: After Receiving COD Cash from a Customer

1. **Complete Customer Handover:**
   - Collect the exact order grand total in cash from the customer.
   - Ask the customer for their **8-digit Delivery Verification Code** and enter it in the **Rider App → Deliveries** screen.
   - Confirm delivery. The system atomically records the COD collection against your **Cash Accountability** ledger.
2. **Check Your Outstanding Cash Liability:**
   - Open **Rider App → Earnings** and scroll to **Cash Accountability**.
   - Review:
     - **COD collected:** Total cash collected across delivered COD orders.
     - **Verified remittances:** Cash already verified by Finance.
     - **Outstanding cash liability:** Remaining cash you must deposit/remit.
3. **Deposit / Remit the Cash:**
   - Deposit the collected cash via the company's designated bank/UPI/branch deposit channel and note the **Deposit / UTR Reference**.
4. **Submit Your Remittance Claim in the App:**
   - Tap **Submit synthetic remittance** (or **Submit remittance**).
   - Enter the **exact amount in rupees and paise** (decimals supported, e.g. `1581.30` or `0.30`) and the **Submission Reference** (e.g. `UTR-20261215-01`).
   - Tap **Submit**. Status shows as `submitted` (`Pending verification`).
5. **Wait for Finance Verification:**
   - Once the Finance team verifies your deposit, status updates to `verified` and your **Outstanding cash liability** drops to **`₹0.00`**.

---

### 1.2 Step-by-Step: How a Rider Claims & Receives Earnings

1. **Register Your Bank Account (One-Time Setup):**
   - Open **Rider App → Earnings → Register Bank Beneficiary**.
   - Enter **Account Holder Name** (must match bank records), **Bank Account Number**, **IFSC Code**, and **Bank Name**.
   - Submit. Your beneficiary status starts as `pending_verification`.
   - Finance runs **penny-drop verification** (`₹1` test validation). Once passed, status becomes `verified`.
2. **Earn Per Completed Delivery:**
   - Complete deliveries with valid customer OTP handover.
   - Each completed trip automatically records your delivery fee in **Rider App → Earnings → Ledger activity** based on the active locality compensation policy.
   - *(If an older trip shows `Awaiting policy review`, contact Operations/Finance Admin to run **Reprice unpriced** once the locality policy is active.)*
3. **Ensure Eligibility for Settlement:**
   - Before your earnings batch can be paid out, confirm:
     1. **Outstanding COD Cash Liability = `₹0.00`** (all collected COD cash remitted and verified).
     2. **Bank Beneficiary = `verified`**.
     3. **Unbatched Earnings > `₹0.00`**.
4. **Receive Payout & Verify UTR:**
   - Finance batches your accrued earnings, approves the batch, and executes the IMPS/NEFT bank transfer.
   - Open **Rider App → Earnings → Settlement & payout history** to view the settled batch amount, status (`succeeded` / `reconciled`), and bank **UTR**.

---

## 2. Merchant Guide

### 2.1 One-Time Onboarding & Bank Setup
1. **Register Settlement Bank Account:**
   - Open **Merchant App → Earnings & Payouts** (or **Workspace → Register Bank Details**).
   - Enter **Account Holder Name**, **Account Number**, **IFSC Code**, and **Bank Name**.
   - Wait for Finance penny-drop verification (`verified`).
2. **Verify Catalog Pricing & GST:**
   - Ensure every product has accurate **Selling Price**, **MRP** (if discounted), **Unit / Pack Label**, **HSN / SAC Code**, **GST Rate**, and **Tax-Inclusive** setting (configured with Admin in **GST Tax Master** / **Merchant Catalog**).
   - Ensure your store **GSTIN** and **FSSAI** details (if applicable) are updated in your Merchant Profile so they print on **ORDER BILL SUMMARY** invoices.

### 2.2 Day-to-Day Order & Settlement Flow
1. **Fulfill Orders:**
   - Open **Merchant App → Orders**: **Accept** new orders → mark **Preparing** → mark **Ready for Pickup**.
   - Verify the Rider's **8-digit Pickup Code** before handing over the order.
2. **Track Earnings, Invoices & Statements:**
   - Open **Merchant App → Earnings & Payouts** (read-only):
     - **Pending payable:** Accrued order earnings awaiting settlement batching.
     - **Net payable snapshots:** Order-by-order net amount after platform commission, 18% GST on commission, GST TCS, and 194-O TDS.
     - **Simulated / reconciled:** Total settled across completed batches.
   - Tap **Statements** at the top to view period-wise statements, or **Invoices & Billing** to view/download **Tax Invoices**, **Bills of Supply**, and **Credit Notes**.
3. **Receive Bank Settlement:**
   - Delivered **UPI** orders (after gateway capture) and delivered **COD** orders (after Rider COD remittance verification) are accrued into payables, batched (manually or via T+1 schedule), approved by Finance, and transferred via IMPS/NEFT with a bank **UTR**.

---

## 3. Operations Admin Guide (Maker)

1. **Merchant & Tax Configuration:**
   - **Finance & Taxation → GST Tax Master → Product GST & HSN** (or **Merchant Registry → View details → Product Catalog**): set and verify **HSN/SAC**, **GST Rate (bps)**, and **Tax-inclusive** flag.
   - **Finance & Taxation → Settlements → Commission policy versions:** create merchant/vertical commission policies (`Draft` → hand off to Finance Checker for approval).
2. **Rider Configuration:**
   - Approve Rider KYC profiles and ensure active `rider_compensation_policies` exist for each service locality.
3. **Bank Beneficiary Intake:**
   - **Settlements → Bank Beneficiary Verification & Penny-Drop:** inspect newly registered Merchant and Rider accounts from the queue and hand off to Finance Checker for verification.
4. **Accrue Payables & Prepare Draft Batches:**
   - **Settlements → Eligible delivered orders:** click **Accrue payable** for delivered UPI/COD orders (or allow the **T+1 Scheduled Settlement Worker** to group payables older than 24 hours automatically).
   - **Settlements → Payable snapshots:** select unallocated payables and click **Create batch** (creates a `draft` batch for Finance Checker review).
   - **Settlements → Rider treasury:** monitor **Rider settlement readiness**. If any historical trips show `unpriced`, click **Reprice unpriced**. Once a rider's **Unremitted COD = `₹0.00`** and **Verified bank = `Verified`**, click **Create batch**.

---

## 4. Finance User Guide (Checker & Statutory Compliance)

> **Access Requirement:** Must hold `finance.read`, `finance.post`, and `finance.configure` grants in `financial_access_grants` and must be a **different Admin user** from the Operations Admin (Maker) who created the batch/policy/beneficiary.

### 4.1 Verify Rider COD Remittances (`Finance & Taxation → COD Finance`)
1. Review all `submitted` claims under **Rider remittances**.
2. Match the Rider's `submission_reference` and `amount` against actual bank/branch deposit receipts.
3. Enter a clear review reason (5–300 chars) and click **Verify** (or **Dispute** / **Reject** if mismatched).
4. Confirm **Reconciliation exceptions** shows *"No reconciliation exceptions detected."*

### 4.2 Verify Bank Beneficiaries (`Finance & Taxation → Settlements`)
1. In **Bank Beneficiary Verification & Penny-Drop**, review `pending_verification` Merchant and Rider entries.
2. Click **Inspect** to verify masked account number, IFSC, and holder name.
3. Click **Verify** to trigger penny-drop validation (`ValidateBeneficiary` via RazorpayX / Cashfree). Confirm status changes to `verified`.

### 4.3 Approve & Execute Merchant Settlements (`Finance & Taxation → Settlements`)
1. **Audit Statutory Breakdown in Payable Snapshots:**
   - Verify **Customer Gross**, **Supply**, **Product GST**, **Commission (+18% GST)**, **TCS / TDS**, and **Net Payable**.
2. **Approve Settlement Batch:**
   - On `draft` batches under **Simulated / Settlement batches**, enter a Finance action reason and click **review** → **approve**.
3. **Execute Bank Payout Transfer:**
   - Click **Create transfer** (links to the Merchant's `verified` beneficiary and allocates liability to `payout_clearing_liability`).
   - Click **Approve transfer** → **Execute** (initiates IMPS/NEFT via RazorpayX / Cashfree).
   - Confirm webhook (`payout.processed`) or click **Reconcile** to record the final bank **`UTR`** and mark the batch `reconciled`.

### 4.4 Approve & Execute Rider Settlements (`Settlements → Rider treasury`)
1. Confirm the Rider's row in **Rider settlement readiness & COD cash isolation** shows:
   - **Unremitted COD:** **`₹0.00`** (green)
   - **Verified bank:** **`Verified`**
   - **Unbatched earnings:** **`> ₹0.00`**
2. Under pending batches, enter an approval reason and click **Approve and reserve**.
3. Click **Create transfer** → **Approve transfer** → **Execute** → **Reconcile** to complete the Rider's bank payout and record the **`UTR`**.

### 4.5 Monthly GST, TCS/TDS & CA Reporting
1. **GSTR-1 & CA Registers (`Finance & Taxation → Accounting & Reports`):**
   - Select **GSTR-1 Table 12 (HSN summary)**, **GST summary**, **GST TCS**, **Income-tax TDS**, **Invoices and credit notes**, **Trial balance**, and **Statutory register-to-ledger reconciliation**.
   - Filter by Financial Year / Date Range and click **Export CSV**.
2. **Challan Reconciliation (`Finance & Taxation → TCS & TDS Withholdings`):**
   - After depositing monthly Section 52 GST TCS and Section 194-O TDS challans on the government portal:
     - Select **GST TCS** or **Income-tax TDS** tab.
     - Enter **Period (`YYYY-MM`)**, **BSR Code**, **Challan / CIN Serial**, and **Deposit Date**.
     - Click **Match Deposited Challan** to stamp the challan reference across all pending ledger entries for that month.
