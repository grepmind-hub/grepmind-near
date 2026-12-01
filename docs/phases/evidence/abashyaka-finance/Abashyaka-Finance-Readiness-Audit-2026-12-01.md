# Abashyaka finance and business compliance readiness audit

**Audit date** 1 December 2026 • **Pilot** Kuanpal, Cuttack, Odisha • **Status** PARTIALLY READY

## A. Executive summary

**Go for design and isolated implementation after founder approval. No-go for live checkout tax, statutory invoice issuance, real-money customer payments, COD cash handling, merchant settlements or rider payouts.**

Abashyaka already has a merchant-selected checkout quote, a separate platform-catalog quote, a double-entry ledger, sandbox payment and refund handling, COD accountability, merchant payable snapshots and rider earnings. These are the foundations to keep. The missing layer is an approved definition of who supplies each item or service, who owes tax, what document must be issued, who can receive funds and what must be reported.

The direct merchant quote explicitly returns `tax_status: not_configured` and zero separately calculated tax. The local QA database contains `products.gst_rate_bps`, but the quote calculation does not consume it. A checkout screen with a zero tax line therefore provides no evidence of GST exemption. The deployed QA database has sandbox UPI and COD enabled and live UPI, COD, merchant settlement, payout and real-money flags disabled.

**First priority:** restrict access to bank beneficiary records and their verification action, fail closed on missing production keys, and approve the merchant eligibility and tax matrix before designing statutory checkout.

## B. Verified architecture and evidence

**Snapshot.** The active checkout is `D:\grepmind-near` (`/mnt/d/grepmind-near`), branch `abashyaka-dev-5-codex-rearch-product`, HEAD `649cb5228d192867006c5d73d32d95d4394164ec`. The working tree already had extensive tracked and untracked changes. Findings refer to inspected working-source files unless marked as deployed evidence. They do not identify the Git commit used to build each container.

| Area | Working-source evidence | Verified capability |
|---|---|---|
| Backend and API | `backend/cmd/api/main.go`, `api/openapi.yaml`, `backend/pkg/config` | Go modular monolith. HTTP routes use `/api/v1`. Runtime registrations were checked in `main.go`. |
| Deployment | `deploy/abashyaka/compose.yaml`, `deploy/abashyaka/nginx.conf` | Docker API, Admin and Merchant Next.js, Nginx, Cloudflare tunnel, PostgreSQL with PostGIS and MinIO. Running images observed: API `merchant-credentials-short`, Admin `merchant-host-link`, Merchant `abashyaka-brand`. |
| Merchant access and KYC | `backend/cmd/api/merchant_onboarding.go`, `backend/internal/moderation/business_application.go`, `MerchantApplicationDrawer.tsx`, migrations 004, 005, 014, 049, 056 | Business memberships, applications, listing review and claims. Migration 049 stores application details as JSONB. Web credentials and listing approval do not establish tax or bank eligibility. |
| Catalog | `backend/internal/discovery/grocery_products.go`, `backend/internal/platformcatalog`, migrations 021, 024, 050, 053, 055 | Merchant listings and packs coexist with the legacy platform variant and partner mapping model. Public Food, Grocery and Retail discovery API routes exist. |
| Cart and order | `backend/internal/operations/checkout.go` `CreateCheckoutQuote`, `operations/service.go` `CreateOrder`, `platformcommerce/service.go` `Quote` and `Submit`, migrations 019, 020, 023, 024, 043 | Seller-bound quotes, expiry, idempotency and stock checks. Merchant checkout uses the business in the route. Legacy platform checkout selects an eligible mapped partner during quote and rejects a changed partner or price at submit. This is not evidence that every customer order is routed to the nearest merchant. |
| Delivery and notifications | `backend/internal/platformfulfillment/service.go`, `deliverydispatch`, `riderearnings/service.go` `RecordCompletionTx`, `notifications/hub.go`, `fcm`, migrations 026–029, 043, 044 | Fulfillment is scoped by business. Dispatch tracks rider execution and completion. SSE and FCM can support expiry and document notifications after authorization and recipient rules are added. |
| Payments and COD | `backend/internal/payments/sandbox_service.go` `CreateSandboxSession`, `ReceiveSandboxWebhook`, `refunds.go`, `backend/internal/codcash`, migrations 031–034, 038, 043 | QA payment intents, attempts, verified events, refunds, reconciliation queue, COD obligations, collections and remittances. |
| Ledger and settlement | `backend/internal/financialledger/service.go`, `merchantfinance/service.go` `Accrue`, `CreateSettlement`, `TransitionSettlement`, `Reconcile`, `payouts`, migrations 030, 035, 037, 039–040 | Balanced journals, immutable posted entries, scoped finance grants, merchant commission and payable snapshots, simulated batches, bank beneficiaries and rider batches. |
| Customer, Merchant and Rider | `apps/mobile/lib/core/screens`, `apps/merchant-web/app/page.tsx`, `MerchantFinanceView.tsx` | Flutter role workspaces and separate Merchant Web. No standalone Customer Web app found under `apps/`. |
| Admin | `apps/admin-web/components/AdminSidebar.tsx`, `AdminPortalClient.tsx`, `FinanceOverview.tsx`, `MerchantSettlementFinanceView.tsx`, `CODFinanceView.tsx`, `AdminPaymentTracking.tsx`, `AdminReconciliationQueue.tsx` | Finance overview, tracking, reconciliation, COD and settlement views. Main workspace uses tab selection. Payment detail has an existing `/dashboard/payment-tracking/[reference]` route. |

Read-only PostgreSQL catalog inspection confirmed PostGIS, checkout and platform quote tables, payment and refund tables, COD tables, merchant payable and batch tables, bank beneficiaries, payout transfers, rider earning entries, financial journals and product GST bps. The invoice, tax-master and licence registries proposed below were not found in the inspected schema or source. Applied migration history and production infrastructure were not independently certified.

## C. Module readiness

| Module | Readiness and reusable base | Gap, dependency and risk | Complexity |
|---|---|---|---|
| Platform legal profile | Missing. Existing admin audit and media infrastructure are reusable. | State-wise entity, GSTIN, TCS registration, PAN/TAN, FSSAI, trademark, trade/company documents, approval and expiry. Pending certificates from founder. Private access and version history. | Medium |
| Merchant KYC and tax profile | Partial. Business application, approval and membership exist. | Structured effective-dated legal name, entity type, PAN checks, GSTIN/scheme/state, enrolment details, turnover declarations, agreement version, activity classification and provider merchant reference. Do not infer restaurant status from GSTIN. | High |
| Licences | Partial. Rider private document workflow is a reusable reference. | Platform and merchant licence owner, authority, dates, category/premises coverage, private evidence, review, cure period and reminders. Enforce regulated category eligibility server-side. | Medium–high |
| GST, HSN/SAC and catalog | Partial. Product bps in migration 050. | No authority, effective date, exemption/cess distinction, tax inclusion, state split, liability owner or approved rule engine. Separate supplier eligibility from product classification. | High |
| Cart and pricing | Partial. Both quote paths bind a seller, expires and revalidate. | Tax breakdown, liability and invoice issuer snapshots, discount funder/allocation, platform fee and audited rounding. Align on minor units before extending legacy decimal money boundaries. | High |
| Billing and fee management | Missing for statutory issuance. Orders and payment records are reusable. | Customer receipt, supplier invoices/bills, commission/registration/subscription/ad invoices, credit/debit notes, issuance event, FY numbering, PDF and private access. CA approves document types and issuer per supply. | High |
| UPI, refunds and reconciliation | Sandbox foundation. HMAC event verification, attempts, refunds and review tools. | Provider contract, live adapter, independent status verification, chargebacks, provider reports, bank match and partial line-level correction. | High |
| COD | Sandbox foundation. Collection, cash liability and remittance exist. | Real cash policy, staff/branch custody, variance/loss treatment, refunds, bank deposit and close controls. | High |
| Merchant payables and settlement | Simulation foundation. Policy snapshots, deductions/adjustments, batches, reconciliation exceptions. | GST components, separately accrued statutory liabilities, commission GST, discount funding, chargebacks, provider fees, reserve/hold release, bank references and failed transfer recovery. | High |
| Rider earnings and payouts | QA foundation. Completion earnings, COD liability gate, beneficiary and settlement records. | Real bank/provider validation, payout policy, taxes, incentives/tips/cancellation policy, retry and bank reconciliation. Keep rider earnings and COD custody separate. | High |
| GST TCS and income-tax TDS | Missing dedicated rules, registers and settlement lines. | Distinct bases and timing, exemptions, merchant PAN/entity/year totals, returns adjustments, remittance and statements. CA approval required. | High |
| Accounting and CA reporting | Partial. Ledger and operational finance dashboards. | Period close, accounting dimensions, fiscal reporting, invoices/notes, statutory analysis, bank/PSP matching, export schema and retention. | High |
| Security and approvals | Partial. Root protections, financial grants and approval workflow, audit triggers. | Beneficiary authorization, key management, approved tax rule promotion, private document authorization, retention and restore evidence. | High |

## D. Database gap analysis

| Classification | Structures | Required design |
|---|---|---|
| Reuse | `financial_accounts`, `financial_journals`, `financial_postings`, `financial_audit_events`, `financial_access_grants`, `financial_access_grant_requests` (030, 037) | Post balanced journals by immutable source event. Use reversals and period/issuer/liability dimensions. Keep statutory withholdings in liability accounts. |
| Extend | `businesses`, `products`, product packs, legacy platform variants, `checkout_quotes`, `platform_checkout_quotes`, `customer_orders`, `customer_order_items` | Add compatible links to approved profiles and immutable line/component snapshots. Exact integer paise, currency, seller/issuer, place of supply, classifications, effective rule IDs and rounding. Snapshot source determines how historical QA orders are labelled. |
| Extend | `payment_intents`, `payment_attempts`, `payment_provider_events`, `payment_refunds`, `payment_reconciliation_events`, COD tables (031–034, 038) | Provider/account-scoped external uniqueness, event processing outcome, accounting source IDs, verified refs, line refund allocations, return evidence and safe cumulative refund limits. |
| Extend | `merchant_commission_policies`, `merchant_payable_snapshots`, `merchant_payable_adjustments`, merchant and rider settlement batches, `bank_beneficiaries`, `payout_transfers` (035, 039–040) | Component-based payable breakdown. Bind approved batch to beneficiary version and currency. Lock approval/execution against active payout, COD obligations and duplicate payable allocation. |
| Create | Platform legal entity and registration versions, merchant tax profile versions, licence records and document versions, compliance review decisions | FK to platform entity or business/premises. Unique active registration per type/state where applicable. Non-overlapping approved periods, bounded status transitions, private object IDs and append-only review events. |
| Create | Tax classifications (HSN/SAC), tax rule versions, tax mappings and line snapshots | Scoped category/product/service precedence, exclusion constraint on equivalent overlapping approved rules, maker/checker FK and references. Snapshot checkout and order state atomically. |
| Create | Billing documents, lines, links to source/adjusted invoice and fiscal sequence counters | Unique issuer/series/financial year/document number and source event/idempotency key. Lock sequence while issuing immutable document. A refund can link to a credit note without changing its issued original. |
| Create | GST TCS and income-tax TDS entries, tax remittances, export runs and provider/bank statement import records | Immutable entries by legal entity, merchant, supply, period, rule version and adjustment type. Atomic threshold accumulation per assessed merchant/year where required. Source row and file-hash dedupe, exception resolution and export lineage. |
| Not required | Separate ledger, duplicate order system, separate generic money service or fifth Finance application role | Reuse the Go monolith and current audit, authentication and roles. |

Use additive migrations after the agreed branch baseline, dry-run up/down operability as applicable on disposable and restored snapshots, verify indexes and grant boundaries, and preserve order history. Flag rollbacks should stop new activity while allowing reconciliation and lawful retention of issued documents. Never retroactively recalculate historic tax from a current product rate.

## E. API gaps

Paths below are relative to `/api/v1`. Existing routes were checked in `backend/cmd/api/main.go`. Proposed additions require updating `api/openapi.yaml`.

| Workflow | Reuse | Proposed extension |
|---|---|---|
| Quote and submit | `POST /businesses/{id}/orders/quote`, `POST /businesses/{id}/orders`, `POST /platform/orders/quote`, `POST /platform/orders` | Return tax and charge components, legal seller, document type hints, eligibility and stale-quote reasons. Lock quote version at order creation. |
| Payment and refund | `POST /orders/{id}/payment-intents`, `POST /orders/{id}/payment-sessions`, `GET /orders/{id}/payment`, `GET/POST /orders/{id}/refunds`, `POST /payments/webhooks/{provider}` | Extend provider adapter, independent status lookup, typed immutable event dedupe and line-aware partial refund using the existing order/refund flow. |
| Finance and payouts | `/admin/finance/{commission-policies,payables,settlements,reconciliation-exceptions}`, `/admin/payments/reconciliation-queue`, `GET /rider/settlements`, `GET /merchant/businesses/{businessId}/finance/settlements` | Extend summaries, component-level reasons and provider/bank reconciliation. Scope existing beneficiary endpoints before enabling provider operations. |
| Compliance | Existing merchant application, business approval and admin audit | `/admin/compliance/{platform-registrations,merchant-tax-profiles,licences,verifications,expiries}`; scoped merchant read/submission under `/merchant/businesses/{id}/compliance`. Review and publication are explicit commands. |
| Tax and fees | Existing product GST field and commission policies | `/admin/finance/{tax-rules,hsn-sac,tax-mappings,fee-policies}`; add draft, independent decision, scheduled publication, and quote simulation with statutory references. |
| Billing and reports | Existing order history, payment events and ledger | `GET /orders/{id}/documents`, authorized temporary document download, merchant document register, Admin invoice/credit-note registry, `/admin/finance/{gst-tcs,income-tax-tds,ledger,reports}`. Generate statutory documents by authorized supply/adjustment events. |

## F. Proposed Admin Portal navigation

Keep the workspace at `/dashboard` and the existing payment detail links. Use nested workspace pages for bookmarkable lists and tabs for related data. Permission names below are proposed unless already present. Apply the existing Abashyaka theme and server-side checks on every read, export and write.

| Group | Proposed route | Tabs and access |
|---|---|---|
| Finance & Taxation | `/dashboard/finance` | Overview, current finance access controls and audit summary. Finance read grant. |
|  | `/dashboard/finance/tax-master` | GST Rates, HSN/SAC, Category/Product/Service Mapping, Tax Liability and Section 9(5), Rule History, Preview. Separate tax read, draft and approve grants. |
|  | `/dashboard/finance/policies` | Commission Master, Registration Fees, Subscriptions, Ads and other fees. Separate policy draft and approve grants. |
|  | `/dashboard/finance/billing` | Invoice Registry, Credit Notes, Debit Notes and document issue failures. Billing read and issue/adjust grants. |
|  | `/dashboard/finance/payments` | Payment Transactions, Refunds and Reconciliation, linking to existing payment detail. Finance read and reconciliation action grants. |
|  | `/dashboard/finance/settlements` | Merchant Settlements, Rider Payouts, COD and holds. Distinct beneficiary, approval, execution and reconciliation permissions. |
|  | `/dashboard/finance/withholdings` | GST TCS and Income-tax TDS rules, registers, adjustments, statements and remittance references. Separate draft, approve, post and export permissions. |
|  | `/dashboard/finance/accounts` | Financial Ledger, Accounting/CA Reports and Finance Audit Trail. Existing `finance.post` for authorized posting. Separate read/export permissions. |
| Business Compliance | `/dashboard/compliance/platform` | Legal Profile, regular GST Registrations, TCS Registrations, FSSAI, Trademark and Business Licences. Compliance read, draft and approve. |
|  | `/dashboard/compliance/merchants` | Merchant Tax Profiles, Licence Registry and Verification queue. Document read and review permissions scoped independently. |
|  | `/dashboard/compliance/monitoring` | Expiry Monitoring, Compliance Calendar and Audit Trail. Compliance read; overrides require bounded scope, reason, expiry and approval. |

GST Master rule editor should include draft review, signed CA reference, effective dates, scheduled activation, historic versions, inclusive/exclusive pricing, supplier/ECO liability, tax components and withholding eligibility. Bulk import should stage and validate rows with overlap and coverage diagnostics before approval. Export and audit should include rule/version and approver. Signed-in finance staff should use the existing access-grant controls with additional permissions for tax and compliance.

## G. Merchant, Customer and Rider surfaces

- **Merchant Android.** Add tax profile, licence verification and renewal under Profile/Business. Use `merchant_earnings_screen.dart` and `merchant_finance_provider.dart` for commission, deductions and settlement facts. Add scoped statement and business document downloads. Bank detail changes use verified beneficiary controls with owner authorization and independent review.
- **Merchant Web.** Reuse `MerchantFinanceView.tsx`, existing Business/Profile navigation and `CatalogManager.tsx`. Include tax classification suggestions and approval status. Merchant item edits should not publish a tax rule or override Abashyaka liability.
- **Customer Android.** `checkout_review_screen.dart` should show seller, delivery and platform charges, any approved tax breakdown and updated quote confirmation. `order_tracking_screen.dart` and `order_payment_card.dart` should expose receipt, eligible invoice/notes and refund status. Share only the authorized document. Show appropriate food licence information on seller and order surfaces after approval.
- **Rider Android.** Extend `rider_earnings_screen.dart` with own earnings/payout statement and holds. Keep COD remittance in its own workflow with ownership, balance and reconciliation evidence. No assumption of a Rider Web or Customer Web surface.

## H. Payment, invoice and settlement design

```mermaid
flowchart LR
  A[Merchant and approved supply rules] --> B[Seller-bound checkout quote]
  B --> C[Order and immutable price and tax snapshot]
  C --> D[Provider-verified UPI or authorized COD workflow]
  C --> E[Supply event issues applicable billing documents]
  D --> F[Ledger and reconciliation]
  E --> F
  F --> G[Merchant payable or rider earning]
  G --> H[Eligibility, holds and independent approval]
  H --> I[Approved provider settlement]
  I --> J[Provider report and bank match]
  K[Cancellation or returns] --> L[Refund and credit note when required]
  L --> F
```

**Routing.** Keep the selected merchant, verified profile, invoice issuer and rule versions in the quote before payment. A changed seller or changed regulated eligibility requires a fresh quote and customer confirmation before payment. After capture, cancel or return through the governed flow and issue adjustments where applicable before the customer authorizes a replacement order.

**Documents.** Issuance follows the CA-approved supply and document event, including COD when applicable. An order can create separate merchant goods, ECO restaurant and platform service documents. Keep a payment receipt distinct from a tax invoice. The register and issued snapshot are authoritative. Generate PDFs asynchronously with idempotent jobs, private MinIO storage, authorized downloads and audit. Optional email/FCM should only notify or link to the authenticated flow.

**Payments and settlements.** Use the existing intent/attempt/refund model, verifying provider order, exact amount, currency and state server-side. Duplicate and delayed callbacks must converge on one accounting effect. Reconcile merchant payable from captured funds/COD, fees, commission, taxes, authorised deductions, discounts, refunds, chargebacks and holds. Keep gateway settlement and bank confirmation visible as separate states. Use a provider-approved marketplace contract, beneficiary onboarding and refund funding model. Obtain written confirmation before assuming PhonePe checkout supports split payouts, small unregistered merchants or marketplace netting. [RBI payment aggregator directions](https://www.rbi.org.in/Scripts/BS_ViewMasDirections.aspx?id=12896)

**Accounting outputs.** Start with role-scoped CSV/XLSX exports backed by period snapshots for merchant sales, GMV, operating revenue/commission and GST, rider/merchant payables, HSN/SAC and CGST/SGST/IGST, restaurant Section 9(5), TCS/TDS, refunds, invoices/credit notes, PSP/bank/settlement reconciliations, profitability and FY summaries. Include reconciliation status and drill-back to source. Have the CA validate GSTR-1, GSTR-3B and GSTR-8 mapping plus TDS statements and schema revisions before making any filing compatibility claim.

## I. Security and financial integrity findings

| Severity | Finding and source evidence | Release requirement |
|---|---|---|
| Critical for launch | Statutory checkout is absent. `operations/checkout.go:468–491` returns zero tax and `not_configured`; migration 050 only adds an optional product rate. | Approved rules, immutable line snapshots, invoice issuer determination and parity between cart, order, capture and invoicing. |
| High | Admin bank beneficiary read and verify routes at `backend/cmd/api/main.go:888–893` use `requireAuth`. `GetBeneficiary` and `VerifyBeneficiary` in `backend/internal/payouts/beneficiaries.go` have no corresponding finance role or ownership gate. The read returns masked bank/account-holder data. Verify can call the configured provider. Source review only. | Require explicit role/permissions in route and service, record actor and reason, restrict state transitions, test assigned and denied roles in isolated QA. |
| High | `getEncryptionKeys` and `getLookupKey` in `payouts/beneficiaries.go` select deterministic QA fallbacks when keys are missing. These helpers do not enforce a QA environment themselves. | Fail closed outside isolated QA, segregate keys by environment, rotate/version managed keys and prove restore/decryption controls before handling real bank data. |
| High | Production provider, onboarding and settlement readiness unverified. `main.go:238–244` selects QA or disabled payout providers. Deployed flags confirm live activity disabled. | Approved provider contract, recovery runbook, named maker/checker and bank reconciliation acceptance. |
| High | Generic merchant approval and product rates are not a statutory eligibility gate. No verified effective licence/profile restriction at quote and order submission. | Location/category and supplier eligibility must fail closed for regulated orders. Review transitions and override authority under audit. |
| Medium | `operations/service.go:220–251, 566–602` has legacy float money fields and hospitality multiplication. Current quote/payment/ledger minor-unit primitives are the safer basis. | Audit conversion boundaries and rounding before using any legacy display fields for capture, tax or ledger. Test fractional amounts and split totals. |
| Medium | Rider KYC private-bucket and document content checks exist in `backend/internal/riders/service.go`. Invoice and merchant licence privacy, signed links, retention and restore behavior remain unverified. | Private objects, scoped grants and download audit, content validation, retention schedule, encrypted backups and restore drill. |
| Medium | Admin and Merchant UI checks do not substitute for authenticated role acceptances. Several older database harnesses stop at schema versions below what current tests require. | Run one current-schema isolated matrix and repeat affected Android, Web and ledger checks before rollout. |
| Low | Deployed tags do not prove build provenance. Source includes extensive uncommitted work. | Capture immutable image digest, commit, migration ledger and feature flag inventory for release approval. |

Existing foundation controls include balanced journal enforcement and append-only posted records (030), payment identity and event uniqueness (031–032), refund and cancellation guards (033, 038, 043), scoped finance grant workflow (037), and protected payout event records (039). Replicate the controls in new workflows with targeted authorization, replay, concurrent posting and backup recovery tests.

## J. Test execution

| Check and command | Actual result |
|---|---|
| Backend from `backend`: `env -u DATABASE_URL -u TEST_DATABASE_URL -u INTEGRATION_DATABASE_URL go test ./...` | Passed as invoked. DB-gated tests require additional DSN configuration. |
| Current-schema disposable PostGIS: migrated 001–056 using the tracked Phase 4D bootstrap pattern plus the `abashyaka_api` role. With disposable `TEST_DATABASE_DSN`: `go test -p 1 -count=1 ./internal/payments ./internal/codcash ./internal/merchantfinance ./internal/financialledger ./internal/financialaccess ./internal/payouts ./internal/riderearnings ./internal/platformfulfillment` | Payments, COD, financial access, payout package tests, rider earnings package tests and platform fulfillment passed. Ledger and merchant finance failed their default-off assertions after another package changed shared fixture flags. |
| Current-schema clean reruns: `go test -count=1 ./internal/merchantfinance` and `go test -count=1 ./internal/financialledger`, each with a separate fresh schema clone | Both passed. The shared-fixture run is still a recorded failure. The first scratch bootstrap also stopped at migration 044 before the required database role was provisioned. No production or shared migrations ran. |
| `bash scripts/qa/phase4d_merchant_settlement_simulation.sh` | Passed. Isolated migrations through 037, backend checks, targeted dispatch recovery, merchant finance and grant workflow. |
| `bash scripts/qa/phase4b_c_checkout_refunds.sh`; `bash scripts/qa/phase4c_cod_cash_accountability.sh` | Both failed. Old 033 schema lacked COD and newer order fields for the current suite and also showed a dispatch alert assertion failure. The 034 harness stopped at Admin MPIN HTTP 500 before its targeted COD run. Current-schema payment and COD results are above. |
| Flutter from `apps/mobile`: `flutter test --no-pub test/payment_workflow_test.dart test/merchant_earnings_screen_test.dart test/rider_earnings_test.dart test/rider_cod_cash_test.dart` | 13 tests passed using the existing WSL Flutter SDK. |
| Flutter from `apps/mobile`: `flutter analyze --no-pub` | Exit 1 with 143 diagnostics. No analyzer clean pass. |
| Admin and Merchant Web from each app: `npm.cmd run typecheck -- --incremental false` | Both passed. |
| Admin and Merchant Web from each app: `npm.cmd run lint` | Admin failed with 9 errors and 2 warnings. Merchant failed because its `next lint` script is unsupported by the installed Next.js CLI. |
| Admin Playwright: `npx.cmd --no-install playwright test --config=playwright.codex.local.config.ts finance-overview.spec.ts --grep 'shows server records'` against the QA Admin URL with browser API fixtures | 1 passed. |
| Merchant Playwright: `npx.cmd --no-install playwright test --config=playwright.codex.qa.config.ts platform-orders.spec.ts` against the QA Merchant URL with browser API fixtures | 2 passed. |
| Live QA PostgreSQL schema and flags: `psql` transaction with `BEGIN READ ONLY`, catalog/flag selects and `ROLLBACK` | Confirmed deployed structures and feature gates above. No customer, merchant bank or transaction rows were queried. |
| Android role acceptance, authenticated cross-surface lifecycle and live funds | `adb devices -l` returned no attached devices. No APK built or installed. Authenticated Customer/Merchant/Rider acceptance and same-order live reconciliation remain unverified. No provider live credentials, actual funds, production deployments or production data were used. |

Historical isolated QA records are indexed in `docs/phases/README.md` and include `PHASE_4B_C_FLUTTER_SANDBOX_CHECKOUT_AND_REFUNDS.md`, `PHASE_4C_COD_CASH_ACCOUNTABILITY.md`, `PHASE_4D_MERCHANT_PAYABLES_AND_SETTLEMENT_SIMULATION.md` and `PHASE_4E_COMMERCE_INTEGRATION.md`. `docs/project-audit/MERCHANT_BILLING_SPECIFICATION.md` is a planning document for billing, not implementation evidence.

## K. Decisions required before implementation or release

| Owner | Decision / evidence |
|---|---|
| Founder | Confirm merchant-owned inventory, ordering entry points, single merchant per cart, Kuanpal pilot categories, commercial fees, discount funders, fulfilment/return promises, COD custody ownership and approval of this roadmap. Provide verified registration details when available. |
| Chartered Accountant | Approve supplier/issuer/liability matrix, exempt or composition handling, place of supply, inclusive/exclusive pricing, rounding, invoice/credit note events and numbering, fees/discount bases, TCS/TDS classification and export templates. Sign an effective-dated test matrix. |
| Payment gateway/provider | In writing, confirm marketplace merchant onboarding, eligibility with/without GSTIN, regulatory KYC, split/settlement model, payout cadence, disputes, partial refund/chargeback funding and report/bank references. |
| Legal/licensing adviser | Confirm entity disclosures, food licence scope and seller licence display, trade and category restrictions, merchant terms, compliance expiry action and retention/access policy. |

**Regulatory anchors for the CA.** CBIC assigns GST and invoice issuance for covered ECO restaurant service to the operator, including covered supplies from unregistered restaurants. Section 52 TCS is excluded for that specific 9(5) flow. Other supplies in the same order must be classified independently. [CBIC Circular 167/23/2021-GST](https://cbic-gst.gov.in/pdf/Circular-167-17-12-2021-GST.pdf)

Eligible unregistered goods suppliers and composition goods suppliers have distinct ECO checks. Validate enrolment and permitted geography for the former and the composition-specific TCS/reporting obligations for the latter. GST TCS rules must reflect the relevant jurisdiction and effective-date notifications. [Notification 34/2023](https://www.gstcouncil.gov.in/sites/default/files/2024-05/gst-ct-34-2023.pdf) · [Notification 37/2023](https://gstcouncil.gov.in/node/4392) · [Notification 36/2023](https://www.gstcouncil.gov.in/node/4391) · [Notification 15/2024](https://gstcouncil.gov.in/node/5015)

Use current and historical legal references for income-tax rules. For ECO withholding, Section 393(1), Table 8(v) under the Income-tax Act, 2025 is the current design reference. Preserve legacy Section 194-O for applicable historic periods. Direct consideration and threshold rules require CA-specific validation. [Income Tax Department Section 393](https://wmstatic-prd.incometaxindia.gov.in/web/guest/w/section-393-5) · [Income Tax Department TDS compliance FAQ](https://www.incometax.gov.in/iec/foportal/help/all-topics/e-filing-services/%20tds%20compliance-faq)

FSSAI guidance covers e-commerce entities facilitating food transactions and seller licence/registration display. Confirm platform Central licence and premises-level seller eligibility with the adviser before live Food onboarding. [FSSAI licensing direction](https://www.fssai.gov.in/upload/uploadfiles/files/L-and-R%20oper%20content_merged.pdf#page=5)

## L. Phased rollout

| Stage | Scope and dependency | Acceptance |
|---|---|---|
| 0. Policy and security | Founder approval, CA/licensing worksheets, provider due diligence, beneficiary RBAC and fail-closed keys. | Signed rule matrix, two-person approval policy, denied access tests and predictable QA key/config behavior. |
| 1. Compliance and tax master | Add versioned registration, merchant profile, licences, product/service mappings, audit, private documents and dry-run tax previews. | Test approved/unapproved, expiry boundary, renewal history, intra/interstate, overlapping rule rejection and denied role access. |
| 2. Checkout snapshots and billing | Quoted seller/liability, exact price breakdown, statutory supply events and document registry. Roll out behind isolated flags. | All quote/order/payment amounts match; correct issuer and document for regular, composition, exempt, restaurant and mixed-rate cases. Concurrent sequence, retry and private download tests. |
| 3. Sandbox payments and reporting | Use existing ledger, provider event pipeline, refunds, COD and finance pages. Add scoped deductions, reports and bank/provider match. | A–T coverage, balanced postings, no duplicate effect on retries, exports reconciled against ledger and validated by CA. |
| 4. Pilot activation decision | Regulator/provider evidence, isolated Android all-role and Web acceptance, reconciliation, backup restore and staged migration sign-off. | Founder explicitly approves bounded live activation, recovery and incident process. Merchant and rider payout toggles have separate release gates. |

### Scenario acceptance matrix

These are source-based readiness assessments. The test column describes acceptance still required, except for individual sandbox checks explicitly recorded in J.

| ID | Scenario | Reusable support and gap | Required acceptance |
|---|---|---|---|
| A | Regular GST grocery | Seller quote and products; no approved invoice/tax rules. | Tax snapshot, jurisdiction split, seller invoice and ledger match. |
| B | Eligible unregistered grocery | Business approval only; no enrolment or effective restrictions. | Enrolled/expired, permitted state, rejected interstate and reporting. |
| C | Composition goods | Seller and payable model; no scheme workflow. | Approved interstate block, correctly classified document and applicable TCS. |
| D | GST-registered restaurant | Food quote and fulfillment; no 9(5) issuer logic. | Covered restaurant ECO document, correct tax, Section 52 exclusion. |
| E | Unregistered restaurant | Food workflow; no covered supplier classification. | Same covered issuer path independent of merchant GSTIN and verified food licence. |
| F | Exempt supply | Zero tax placeholder cannot classify exemption. | Exemption reference, correct document and separate reporting. |
| G | Mixed-rate grocery | Multiple quoted items; no per-line GST. | Inclusive/exclusive rates, mixed rounding, sums and corrections. |
| H | Registration fee/subscription | Merchant onboarding; no billing lifecycle. | Separate policy, invoice, payment retry and cancellation. |
| I | Commission and GST | Commission snapshots; no commission GST document. | Invoice, revenue/tax liability and separate settlement deduction. |
| J | Full cancellation/refund | Cancellation and sandbox refund guards. | Pre/post capture states, full ledger reversal, adjustment document where needed. |
| K | Partial refund/credit note | Refund workflow; no statutory line allocation and notes. | Cumulative line/amount limit, components, issued credit note and rerun. |
| L | COD reconciliation | QA obligation, collection, remittance. | No duplicate collection, dispute/variance, deposited cash/ledger reconciliation. |
| M | Failed payment then retry | Payment attempts and sandbox state handling. | New attempt on retry, stale/late event, exactly one verified capture. |
| N | Duplicate webhook | Provider event table and signature validation. | Duplicate and concurrent replay, same effect, mismatched amounts rejected. |
| O | Duplicate settlement | Simulation batches and payout state models. | Concurrent overlapping and identical batches, one payable, one transfer. |
| P | Merchant tax profile changes | Business-bound quotes; no statutory profile versions. | Historic orders remain linked to original seller profile; re-quote open carts. |
| Q | GST rate changes | Editable product bps; no approved versions/snapshots. | Midnight/effective dates, immutable issued orders, new quote uses new rate. |
| R | Licence expiry | Approval and rider document patterns. | Expiry blocks new in-scope orders and supports audited renewal/overrides. |
| S | Seller reassignment | Legacy submit returns `QUOTE_STALE` on partner changes. | Tax-aware stale quote, reconsent and post-capture refund/adjustment first. |
| T | Platform vs merchant discounts | Direct quote reports zero discount. | Per-line funding and statutory base, price/tax and merchant payout reconcile. |

## M. Decision

**Recommended approval scope is Stage 0.** Reuse the existing checkout, financial ledger, payment, COD and settlement modules. Begin implementation after founder approval and signed policy decisions for the selected slice. Keep the public QA environment synthetic while closing the beneficiary-access and production key gaps. Production activation requires independent CA/licence/provider decisions and current authenticated role and reconciliation evidence.
