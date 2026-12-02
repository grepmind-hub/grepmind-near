# ABASHYAKA — FINANCE, GST, BILLING, PAYMENT, SETTLEMENT & BUSINESS COMPLIANCE READINESS AUDIT

## 1. Role

You are acting as the senior software architect, Go backend engineer, PostgreSQL database architect, Flutter engineer, Next.js engineer, financial systems architect, security auditor and QA lead for the existing Abashyaka application.

Your responsibility is to conduct a comprehensive evidence-based readiness audit of the existing codebase before implementing the proposed Finance, GST, Billing, Payments, Merchant Settlements and Business Compliance system.

## 2. Project context

Project: Abashyaka

Previous technical project name: Grepmind Near

Domain: abashyaka.com

Initial market: Odisha, India

Pilot location: Kuanpal, Cuttack

Known repository locations:

- Windows: D:\grepmind-near
- WSL: /mnt/d/grepmind-near

Discover the actual active repository, current branch, working directory and deployment configuration before proceeding.

Existing expected architecture:

- Flutter mobile application
- Customer, Merchant and Rider workspaces
- Go modular monolith backend
- PostgreSQL with PostGIS
- Next.js Admin Portal
- Next.js Merchant Portal
- Customer Web frontend, if already implemented
- MinIO object storage
- Firebase Cloud Messaging
- SSE notifications
- JWT authentication and RBAC
- Docker Compose
- Nginx reverse proxy
- Cloudflare
- Existing centralized Food and Grocery product catalog
- Nearest eligible merchant order fulfilment

Do not assume that all previously planned functionality has been implemented. Verify actual repository evidence.

## 3. Confirmed business direction

The founder has discussed the initial business registration plan with the Chartered Accountant.

Planned registrations:

1. Abashyaka business entity registration.
2. Regular GST registration.
3. E-commerce operator GST TCS registration.
4. Trademark registration.
5. FSSAI Central e-commerce licence.

The final registration numbers and certificates are pending.

Abashyaka will initially operate as a merchant-owned inventory marketplace.

Abashyaka will manage the centralized catalog, customer experience, order routing, delivery coordination, applicable payment orchestration and platform commissions.

Local merchants will own inventory and fulfil orders.

The platform must support:

- Regular GST-registered merchants.
- Eligible unregistered goods merchants.
- Composition scheme merchants.
- Restaurant merchants with GST registration.
- Restaurant merchants without GST registration.
- Exempt goods and service suppliers.
- Category-specific compliance restrictions.

All statutory rates, tax classifications, tax bases and liability rules must remain configurable and subject to CA approval.

Do not treat proposed tax rates or illustrative financial calculations as final legal policy.

## 4. Audit-only execution rules

This is a READINESS AUDIT, not an implementation task.

During this audit:

- Do not implement new production features.
- Do not create database migrations.
- Do not modify existing business logic.
- Do not change authentication or authorization.
- Do not install new dependencies without approval.
- Do not modify production data.
- Do not run destructive database commands.
- Do not reset, clean or overwrite existing repository changes.
- Do not deploy containers or application releases.
- Do not commit or push changes.
- Do not expose credentials, tokens, private keys or personal information.
- Do not fabricate test results.
- Do not create duplicate financial modules.

Read-only repository inspection, safe database schema inspection and non-destructive tests are permitted.

Use the existing local development environment where available.

Report any execution restrictions, unavailable services, missing credentials or environmental blockers.

## 5. Phase A — Repository and architecture discovery

Inspect and report:

- Active Git branch.
- Latest commit.
- Git working tree status.
- Repository structure.
- Existing backend modules.
- Flutter application structure.
- Admin Portal structure.
- Merchant Portal structure.
- Customer Web structure, if present.
- Database migrations.
- Database schema.
- Existing API routes.
- OpenAPI documentation, if available.
- Environment configuration.
- Docker Compose services.
- Current deployment architecture.
- Existing test coverage.

Identify existing modules related to:

- Merchants.
- Merchant onboarding.
- KYC.
- Business verification.
- Catalog.
- Pricing.
- Cart.
- Checkout.
- Orders.
- Delivery.
- Payments.
- Refunds.
- Subscriptions.
- Commission.
- Invoices.
- Accounting.
- Notifications.
- Audit logging.

For every identified module, provide exact file paths and relevant functions, tables and API endpoints.

## 6. Phase B — Business Compliance Center audit

Verify whether the current codebase supports a centralized legal profile for the Abashyaka platform.

Inspect support for:

- Registered legal entity name.
- Registered office address.
- Business PAN.
- TAN.
- Regular GSTIN.
- GST registration state.
- E-commerce TCS registration.
- FSSAI Central licence.
- Trademark application and registration.
- Trade licences.
- Company registration documents.
- Licence issue dates.
- Licence validity.
- Renewal dates.
- Document attachments.
- Verification status.
- Approval history.
- Compliance status.
- State-wise registrations.
- Audit logs.

Determine whether these fields already exist in platform settings, configuration tables or another reusable module.

Identify missing capabilities and recommend whether to extend an existing module or introduce a dedicated compliance module.

Production registration numbers must never be hardcoded.

Support draft, pending verification, approved, expired and suspended states where appropriate.

## 7. Phase C — Merchant KYC and Tax Profile audit

Inspect the complete merchant registration, onboarding, KYC, verification and approval workflow.

Verify support for:

- Legal business name.
- Trade name.
- Business entity type.
- PAN.
- GSTIN.
- GST registration classification.
- Composition scheme status.
- Unregistered goods supplier enrolment number.
- Turnover declaration.
- State of registration.
- Business address.
- FSSAI registration or licence.
- Trade licence.
- Category-specific licences.
- Bank account verification.
- Payment gateway sub-merchant identifier.
- Merchant agreement acceptance.
- Document verification.
- Tax profile approval.
- Tax profile effective dates.
- Historical changes.

Determine whether the system can distinguish:

1. Regular GST merchant.
2. Composition merchant.
3. Eligible unregistered goods merchant.
4. Restaurant merchant with GST.
5. Restaurant merchant without GST.
6. Exempt supplier.
7. Other service provider.

Restaurant classification must be separate from GST registration status.

Verify whether merchant tax eligibility can be evaluated per transaction and per category.

Check whether merchants can be restricted from interstate transactions or regulated activities when required.

Verify merchant isolation by business_id and protection against unauthorized access to financial or KYC documents.

## 8. Phase D — Catalog and GST Tax Master audit

Inspect the existing centralized Food and Grocery catalog and all other category structures.

Verify whether products or services support:

- HSN code.
- SAC code.
- Tax category.
- Product GST rate.
- Service GST rate.
- Tax-inclusive pricing.
- Tax-exclusive pricing.
- Maximum Retail Price.
- Unit of measurement.
- Product classification.
- Exempt or nil-rated treatment.
- Effective tax rate dates.
- Merchant-specific tax treatment.
- Applicable state.
- Tax rule version.
- Tax liability owner.
- Section 9(5) applicability.
- GST TCS applicability.
- Applicable cess or special tax treatment.

Determine whether the current pricing engine can calculate:

- CGST.
- SGST.
- IGST.
- Tax-inclusive price extraction.
- Tax-exclusive price calculation.
- Item-level taxes.
- Order-level taxes.
- Discount allocation.
- Delivery charges.
- Handling fees.
- Merchant commissions.
- GST on platform services.
- Applicable tax rounding.

Verify whether existing money calculations use integer paise, fixed-precision decimal or floating-point values.

Identify all unsafe floating-point money calculations.

The future GST Tax Master must be centrally managed in the Admin Portal.

Tax rates must not be hardcoded into Flutter or Next.js.

Existing orders must retain immutable tax calculation snapshots even when future tax rates change.

## 9. Phase E — Order, cart and checkout audit

Inspect the existing customer order lifecycle from cart creation through delivery completion.

Verify:

- Centralized catalog ownership.
- Actual seller identification.
- Merchant assignment timing.
- Cart pricing.
- Checkout quotation.
- Tax calculation timing.
- Order price snapshots.
- Delivery fee calculation.
- Platform fee calculation.
- Discounts and coupons.
- Merchant-funded discounts.
- Platform-funded discounts.
- Payment amount calculation.
- Stock reservation.
- Merchant order acceptance.
- Cancellation.
- Partial fulfilment.
- Full and partial refunds.
- Rider assignment.
- Delivery completion.

Special attention:

Abashyaka uses nearest eligible merchant fulfilment.

Determine whether the merchant is identified before final checkout pricing and payment authorization.

Different merchants may have different GST classifications, selling prices and invoice responsibilities.

Identify whether the current merchant assignment workflow can guarantee correct tax calculation before the customer pays.

If merchant reassignment occurs after payment, identify the required controls for repricing, tax correction, invoice cancellation, credit notes and customer consent.

Do not recommend silent changes to customer payment amounts.

## 10. Phase F — Finance and Billing Engine audit

Search for all existing billing, invoice, accounting and financial ledger functionality.

Verify support for:

- Customer order receipts.
- Merchant tax invoices.
- Merchant commercial bills.
- Composition bills of supply.
- Section 9(5) restaurant invoices.
- Platform service invoices.
- Commission invoices.
- Merchant registration invoices.
- Subscription invoices.
- Advertisement invoices.
- Credit notes.
- Debit notes, where applicable.
- Refund documentation.
- Financial-year invoice numbering.
- Supplier-specific invoice sequences.
- Invoice immutability.
- Invoice cancellation controls.
- PDF generation.
- MinIO document storage.
- Invoice downloads.
- Email delivery.
- Flutter native sharing.
- FCM invoice notifications.

Inspect whether invoice generation is incorrectly dependent only on successful online payment.

Invoice lifecycle must also support COD and applicable statutory supply/invoicing events.

Check whether a single customer order can generate multiple supplier-specific invoices.

Verify that a payment receipt is not incorrectly treated as a GST tax invoice.

Inspect existing financial records for:

- Transaction integrity.
- Double-entry accounting capability.
- Debit and credit balances.
- Merchant liabilities.
- Rider liabilities.
- Platform revenue.
- Tax liabilities.
- Refund liabilities.
- Idempotency.
- Immutable audit history.

Recommend a reusable financial ledger architecture that fits the existing Go modular monolith.

## 11. Phase G — Payment gateway readiness audit

Inspect all existing payment-related code and configurations.

Verify whether the following are already implemented:

- Payment provider abstraction.
- PhonePe integration.
- Sandbox payment configuration.
- Payment initiation.
- Payment status verification.
- Server-side payment amount validation.
- Payment webhooks.
- Webhook authentication.
- Duplicate webhook protection.
- Idempotency.
- Failed payments.
- Expired payments.
- Pending payments.
- Refund initiation.
- Refund verification.
- Partial refunds.
- Payment reconciliation.
- COD.
- Payment transaction history.

Identify whether the existing system is using mock payments, test payments or actual gateway integrations.

Do not assume that PhonePe standard payment collection supports marketplace split settlements.

Determine which capabilities require confirmation from the payment provider:

- Marketplace approval.
- Sub-merchant onboarding.
- Merchant KYC.
- Split settlements.
- Commission deductions.
- Settlement schedules.
- Refund funding.
- Bank reconciliation.
- Support for eligible merchants without GSTIN.

Recommend a compliant provider-approved settlement architecture.

Do not propose collecting and redistributing third-party funds through personal bank accounts or unauthorized payment arrangements.

## 12. Phase H — Merchant settlement audit

Inspect whether the current merchant financial system supports:

- Gross order value.
- Product selling value.
- Product GST.
- Merchant commission.
- GST on commission.
- Merchant subscription adjustments.
- GST TCS.
- Income-tax TDS.
- Merchant-funded discounts.
- Refund adjustments.
- Chargebacks.
- Net merchant payable.
- Settlement eligibility.
- Settlement hold.
- Settlement approval.
- Settlement batching.
- Provider payout reference.
- Bank transaction reference.
- Failed settlement recovery.
- Settlement statements.
- Merchant balance reconciliation.

Verify that GST TCS and income-tax TDS are recorded separately.

Verify that statutory deductions are not incorrectly classified as platform revenue.

Determine whether merchant settlement calculations can support all required merchant tax profiles.

Inspect whether settlement eligibility is linked to order completion, refund policy and payment provider requirements.

Check protection against duplicate merchant payouts.

## 13. Phase I — Rider payout audit

Inspect the existing rider and delivery modules.

Verify support for:

- Delivery assignment.
- Delivery distance.
- Base rider earnings.
- Distance-based earnings.
- Incentives.
- Tips.
- Cancellation compensation.
- COD cash collection.
- Cash reconciliation.
- Rider payable balance.
- Payout approval.
- Payout batches.
- Payout references.
- Applicable tax deductions.
- Rider earnings statements.
- Rider bank verification.

Determine whether the existing delivery lifecycle can reliably trigger rider earnings without duplicate payments.

## 14. Phase J — GST TCS and income-tax TDS audit

Inspect existing support for statutory tax deductions.

Verify whether the system can maintain:

- Applicable tax rate.
- Effective date.
- Statutory calculation base.
- Merchant eligibility.
- Merchant legal entity type.
- PAN verification.
- Annual transaction accumulation.
- Applicable exemptions.
- Applicable thresholds.
- Intrastate and interstate treatment.
- Section 9(5) exclusions.
- Unregistered merchant exemptions.
- Return and refund adjustments.
- Financial-year reporting.
- Monthly reporting.
- Statutory payment references.
- Tax certificates and merchant statements.

Do not hardcode illustrative rates or thresholds as permanent business logic.

The CA must approve the final statutory tax rule matrix.

Identify all missing data required for accurate GST TCS and income-tax TDS calculations.

## 15. Phase K — Accounting and CA Reports audit

Inspect all existing reporting, dashboard, CSV and export functionality.

Determine whether the platform can produce:

- Gross order value report.
- Platform revenue report.
- Merchant sales report.
- Merchant payable report.
- Rider payable report.
- Commission report.
- Subscription revenue report.
- Advertising revenue report.
- GST liability report.
- Section 9(5) GST report.
- GST TCS report.
- Income-tax TDS report.
- HSN/SAC summary.
- CGST/SGST/IGST summary.
- Invoice register.
- Credit note register.
- Refund report.
- Payment gateway reconciliation.
- Settlement reconciliation.
- Bank reconciliation.
- Profitability report.
- Financial-year summaries.
- CA-compatible CSV and Excel exports.

Determine whether the existing database can provide the information needed for applicable GSTR-1, GSTR-3B, GSTR-8 and income-tax deduction reporting.

Recommend an export-first approach before direct government portal integration.

Do not claim statutory return filing compatibility without validating the applicable schema and requirements.

## 16. Phase L — Licence Management audit

Inspect existing document management, MinIO storage and merchant verification modules.

Verify support for:

- Platform licences.
- Merchant licences.
- Licence type.
- Licence number.
- Issuing authority.
- Issue date.
- Expiry date.
- Document upload.
- Private document storage.
- Document version history.
- Verification status.
- Rejection reason.
- Renewal reminders.
- Expired licence detection.
- Category-specific licence requirements.
- Automatic transaction restrictions.
- Admin overrides with audit logs.

Verify whether FCM and SSE can be reused for licence expiry and compliance notifications.

Identify how existing merchant approval and category eligibility rules can be extended without duplicating authorization logic.

## 17. Phase M — Admin Portal architecture audit

Inspect the current Admin Portal navigation, layout, routing, RBAC, UI components and existing financial screens.

Recommend the best location for two dedicated modules:

### Finance & Taxation

Proposed pages:

- Finance Overview.
- GST Tax Master.
- HSN/SAC Master.
- Tax Liability Rules.
- Commission Master.
- Fee Management.
- Invoice Registry.
- Credit Notes.
- Payment Transactions.
- Merchant Settlements.
- Rider Payouts.
- GST TCS Management.
- Income-tax TDS Management.
- Payment Reconciliation.
- Financial Ledger.
- Accounting and CA Reports.
- Finance Audit Trail.

### Business Compliance

Proposed pages:

- Platform Legal Profile.
- GST Registrations.
- TCS Registrations.
- FSSAI Management.
- Trademark Registry.
- Business Licences.
- Merchant Tax Profiles.
- Merchant Licence Registry.
- Compliance Verification.
- Expiry Monitoring.
- Compliance Calendar.
- Compliance Audit Trail.

Determine which pages should be independent routes and which should be tabs within a shared workspace.

Avoid unnecessarily increasing the number of screens.

Recommend route paths based on existing Admin Portal routing conventions.

All pages must follow the existing Abashyaka Metallic Teal and Pearl White design system.

## 18. Phase N — GST Tax Master administration requirements

Propose the detailed UI and backend architecture for centralized GST management.

The Admin Portal must support:

- Tax rule registry.
- HSN/SAC registry.
- Category-to-tax mapping.
- Product-to-tax mapping.
- Service-to-tax mapping.
- GST rate configuration.
- CGST/SGST/IGST treatment.
- Tax-inclusive and tax-exclusive pricing.
- Supplier liability.
- Section 9(5) rules.
- GST TCS applicability.
- Income-tax TDS configuration.
- Effective dates.
- Rule versioning.
- Draft rules.
- Approval workflow.
- Scheduled activation.
- Expired rule history.
- Supporting statutory references.
- CA approval references.
- Tax calculation preview.
- Sample transaction simulation.
- Bulk import.
- Export.
- Audit history.

A tax rule must never be silently changed for completed orders.

Recommend maker-checker approval for sensitive tax and payout configuration.

Identify whether existing Admin RBAC can support dedicated finance and compliance permissions.

## 19. Phase O — Merchant Portal and Flutter application audit

Inspect existing Merchant Portal and Merchant mobile workspace.

Recommend where to add:

- Tax profile.
- Business licences.
- Document renewal.
- Earnings dashboard.
- Commission statements.
- Settlement history.
- Invoice downloads.
- TCS/TDS statements.
- Bank account verification.
- Financial reports.

Inspect the Flutter Customer application and Customer Web frontend.

Recommend where to add:

- Checkout GST breakdown.
- Delivery and platform fee breakdown.
- Seller information.
- GST invoice availability.
- Order receipt.
- Download invoice.
- Share invoice.
- Refund status.
- Credit note download.
- Applicable business and FSSAI information.

Inspect the Rider workspace for earnings and payout statements.

Reuse existing navigation and shared UI components wherever possible.

## 20. Phase P — Security and financial integrity audit

Review:

- Root superadmin protection.
- Admin RBAC.
- Merchant isolation.
- Rider isolation.
- Customer invoice authorization.
- Finance administrator permissions.
- Compliance reviewer permissions.
- Maker-checker approvals.
- Bank account change controls.
- Payment webhook security.
- Secret management.
- Private MinIO documents.
- Signed download URLs.
- Sensitive KYC document protection.
- Audit logging.
- Transaction atomicity.
- Concurrent payment processing.
- Duplicate invoice prevention.
- Duplicate settlement prevention.
- Refund integrity.
- Ledger consistency.
- Financial data retention.
- Backup and recovery.
- Unauthorized tax rate modifications.

Identify critical, high, medium and low-risk findings.

Financial configuration and payout actions must be protected by server-side authorization.

## 21. Phase Q — Database readiness and migration planning

Inspect all existing PostgreSQL tables and migrations.

Identify whether reusable structures already exist for:

- Platform legal profiles.
- Platform registrations.
- Merchant tax profiles.
- Tax categories.
- HSN/SAC codes.
- Tax rates.
- Tax rules.
- Order tax snapshots.
- Invoices.
- Invoice items.
- Invoice sequences.
- Credit notes.
- Payment transactions.
- Payment webhook events.
- Financial ledger.
- Merchant settlements.
- Rider payouts.
- GST TCS records.
- Income-tax TDS records.
- Licence documents.
- Compliance verification.
- Financial audit logs.

Do not create these tables automatically.

For each proposed table, classify it as:

- REUSE EXISTING.
- EXTEND EXISTING.
- CREATE NEW.
- NOT REQUIRED.

Provide proposed relationships, constraints, unique indexes and transaction boundaries.

Preserve existing migration numbering and database compatibility.

## 22. Phase R — API readiness audit

Inventory existing API endpoints and identify gaps.

Evaluate API requirements for:

- Platform compliance.
- Merchant tax profiles.
- GST Tax Master.
- HSN/SAC management.
- Tax calculation preview.
- Checkout quotation.
- Payment initiation.
- Payment verification.
- Webhooks.
- Refunds.
- Invoice generation.
- Invoice downloads.
- Merchant settlement.
- Rider payouts.
- GST TCS.
- Income-tax TDS.
- Financial reports.
- Licence management.
- Compliance approvals.

Use the existing /api/v1 conventions.

Do not create duplicate endpoints.

Identify reusable middleware, validation, authorization and response formats.

## 23. Phase S — Existing test and environment validation

Discover and run relevant non-destructive existing tests where the environment permits.

Check:

- Go backend unit tests.
- PostgreSQL integration tests.
- Flutter analyzer.
- Flutter unit tests.
- Admin Portal lint and type checks.
- Merchant Portal lint and type checks.
- Customer Web checks, if present.
- Existing Playwright tests.
- Existing payment and order workflow tests.

Use the actual repository commands rather than assuming commands.

Report:

- Exact command executed.
- Tests passed.
- Tests failed.
- Tests skipped.
- Environment blockers.
- Existing failures unrelated to the proposed work.

Do not report PASS for tests that were not executed.

## 24. Required financial scenario validation

Determine whether the existing architecture can support the following scenarios.

Scenario A: Regular GST grocery merchant.

Scenario B: Eligible unregistered grocery merchant.

Scenario C: Composition goods merchant.

Scenario D: Restaurant with GST registration under applicable Section 9(5).

Scenario E: Restaurant without GST registration under applicable Section 9(5).

Scenario F: Exempt product order.

Scenario G: Mixed GST rate grocery order.

Scenario H: Merchant registration fee and subscription payment.

Scenario I: Merchant commission with applicable GST.

Scenario J: Full order cancellation and refund.

Scenario K: Partial refund and credit note.

Scenario L: COD order and cash reconciliation.

Scenario M: Failed payment followed by successful retry.

Scenario N: Duplicate payment webhook.

Scenario O: Duplicate settlement attempt.

Scenario P: Merchant tax profile change after historical orders.

Scenario Q: GST rate change after historical orders.

Scenario R: Merchant licence expiry.

Scenario S: Merchant reassignment after checkout quotation.

Scenario T: Platform-funded and merchant-funded discounts.

For each scenario, report current support, missing functionality, affected modules and required tests.

## 25. Required final audit report

Produce a structured report containing the following sections.

### A. Executive summary

Overall readiness status:

- READY.
- PARTIALLY READY.
- NOT READY.
- BLOCKED.

Explain the evidence supporting the status.

### B. Existing architecture inventory

List verified modules, files, tables, API routes and frontend pages.

### C. Module readiness matrix

For every proposed module provide:

- Current status.
- Existing reusable functionality.
- Missing functionality.
- Dependencies.
- Security concerns.
- Implementation complexity.
- Evidence.

### D. Database gap analysis

Existing tables, required extensions and proposed new tables.

### E. API gap analysis

Existing reusable APIs and required new or extended APIs.

### F. Admin Portal navigation proposal

Provide exact proposed menu hierarchy, routes, page grouping and permissions.

Explicitly identify where GST rates, HSN/SAC codes, tax liability rules, TCS, TDS and platform registrations will be managed.

### G. Merchant Portal and Flutter changes

Identify affected screens and reusable components.

### H. Payment and settlement architecture

Identify the recommended architecture and external provider dependencies.

### I. Security and financial integrity findings

Classify findings by severity.

### J. Test execution report

Provide actual results and evidence.

### K. External decisions required

Separate decisions required from:

- Founder.
- Chartered Accountant.
- Payment gateway provider.
- Legal or licensing adviser.

### L. Phased implementation roadmap

Provide an ordered roadmap with dependencies, acceptance criteria and migration strategy.

### M. Final go/no-go recommendation

State whether implementation can begin safely.

Identify blockers that must be resolved first.

Do not begin implementation until the founder approves the audit report and phased roadmap.

## 26. Evidence requirements

Every important conclusion must include actual repository evidence.

Use exact file paths, function names, migration numbers, database table names, API endpoints and test results.

Do not provide generic architecture recommendations without checking the existing implementation.

Mark unavailable or unverified information explicitly.

Preserve all existing Abashyaka functionality.

Start with repository discovery and perform the complete readiness audit now.