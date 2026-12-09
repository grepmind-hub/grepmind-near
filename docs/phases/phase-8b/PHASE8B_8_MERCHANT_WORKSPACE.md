# ABASHYAKA — PHASE 8B.8 Merchant Workspace: Quotations, Completion Evidence, Technicians & Parity

**Date:** 11 December 2026
**Branch:** `abashyaka-dev-10-services`
**Predecessor:** Stage 8B.7 (`PHASE8B_7_CUSTOMER_TRACKING.md`)
**Status:** **COMPLETE — Go API + OpenAPI + Flutter (Android) + Merchant Web + tests; no APK built, no emulator acceptance; shared development/production NOT modified**

---

## Scope delivered

### 1. Backend — completion evidence & technician assignment (`backend/cmd/api/service_request_evidence.go`)

| Endpoint | Behaviour |
|---|---|
| `POST /api/v1/merchant/requests/{id}/completion-evidence` | Body `{"urls":[...]}` — 1–6 HTTPS URLs, each ≤500 chars (others → 400). **Replace** semantics (atomic array overwrite). Allowed only while status is `in_progress` or `completed` (else 409 `INVALID_STATE`). Foreign/missing request → 404 without existence leak. |
| `POST /api/v1/merchant/requests/{id}/assign` | Body `{"member_id"}` — assignee must be the business owner or an active `business_members` row (else 400). Cancelled/declined/rejected → 409. Returns `assigned_member_id/name/phone`. |
| `DELETE /api/v1/merchant/requests/{id}/assign` | Clears `assigned_member_id`; idempotent when already unassigned; 404 only when the request does not exist in the caller's business. |

Authorization via the new `merchantRequestMemberScope` — any **active member or owner** (same access as merchant request status updates, resolved via `resolveMerchantBusiness` with optional `?business_id=` override), rather than the `manage` capability used for catalog writes. This lets the working technician (staff) record evidence and take assignments, matching `merchantRequestStatus`.

### 2. Backend — migration 099 (`backend/migrations/099_service_request_evidence_and_assignment.sql`)

Additive columns on `service_requests`: `completion_evidence_urls JSONB NOT NULL DEFAULT '[]'::jsonb`, `assigned_member_id UUID REFERENCES users(id) ON DELETE SET NULL`, plus conditional grants. **Validated only against the disposable test DB; NOT applied to shared development/production.**

### 3. Backend — merchant list enrichment (`backend/cmd/api/main.go`)

`GET /merchant/requests` rows now include `reference_code`, `quotation_total_minor` (int64; 0 when none — latest quotation version via LATERAL join), `quotation_status`, `assigned_member_id`, `assigned_member_name`, and `completion_evidence_urls`, so both merchant clients render the same metadata customers see. Also applies `COALESCE` to `display_name`/`description` — the previous scan silently appended partially-filled items when either was NULL.

### 4. Contract & fixtures

- `api/openapi.yaml` (CRLF preserved, 295 paths): new `POST /merchant/requests/{id}/completion-evidence` and `POST|DELETE /merchant/requests/{id}/assign` paths; status enum on the merchant status endpoint extended to the full lifecycle; `ServiceRequest` schema gains `quotation_status`, `assigned_member_id`, `assigned_member_name`, `completion_evidence_urls`.
- `security_integration_test.go` fixture DDL: `service_requests` gains the two 099 columns; `business_members` gains `created_at`/`updated_at` (real schema, migration 004) — without them `resolveMerchantBusiness` ordered by a missing column and **every** member default-scope resolution failed in fixture tests (pre-existing fixture gap, now fixed).

### 5. Flutter — Merchant Android (`merchant_workspace_screen.dart`, second half of `app_provider.dart`)

| Capability | Detail |
|---|---|
| Action matrix (`_requestActionButtons`) | Full per-status set with stable keys: requested (Accept/Decline), accepted/scheduled (On the way/Start work/Reschedule/No-show), rescheduled (**Accept new time** → `scheduled`, Propose another, Cancel), professional_travelling (Arrived/No-show), arrived (Inspection done/Start work/No-show), inspection_completed (**Create quotation**/Start work), quotation_submitted (chip + View quote), quotation_approved (Start work), quotation_rejected (**Revise quotation**/Reschedule), in_progress (**Mark complete** → evidence sheet). `Assign technician` is added to all working statuses (`accepted`…`in_progress`). |
| Meta chips (`_requestMetaChip`) | `Ref …`, `Quote ₹…`, `Tech: …`, `Evidence N` on every card that has them. |
| Dashboard KPIs | Service-category row: **Needs quote** (`inspection_completed` + `quotation_rejected`) and **Awaiting approval** (`quotation_submitted`), keys `merchant_kpi_needs_quote` / `merchant_kpi_awaiting_approval`. Commerce dashboard unchanged. |
| Quotation sheet (`_showQuotationSheet`/`_saveQuotation`) | Loads `GET /requests/{id}/quotations`; drafts edit in place (PATCH + submit), `submitted`/`approved` are view-only, `rejected` revises by POSTing a new version. Line editor (type/description/qty/₹/unit/optional/remove/add), estimated duration, notes, live total, fixed payment disclosure. Sheet pops only on successful save; snackbar announces outcome. |
| Completion sheet (`_showCompletionSheet`) | `ImagePicker.pickMultiImage` → `uploadMedia(purpose:'completion_evidence')` per photo → `POST …/completion-evidence` → status `completed` → reload. Confirm disabled until ≥1 photo uploaded. |
| Technician sheet (`_showTechnicianSheet`) | `GET /merchant/businesses/{id}/members`; per-member Assign (POST `{member_id}`) with current assignee highlighted, plus Unassign (DELETE). Reloads requests after every change. |
| Model (`app_provider.dart`) | `MerchantServiceRequest` gains `referenceCode`, `quotationTotalMinor`, `quotationStatus`, `assignedMemberId`, `assignedMemberName`, `completionEvidenceUrls` + `copyWith`; `updateRequestStatus` now preserves all fields instead of reconstructing a stripped copy. |

### 6. Merchant Web — parity (`apps/merchant-web`)

Same action matrix, badges, quotation editor, evidence modal and technician picker as Android (minus image picker — file input instead):

| File | Change |
|---|---|
| `lib/types.ts` | `ServiceRequest.status` extended to the full lifecycle union; new optional fields (`referenceCode`, `quotationTotalMinor`, `quotationStatus`, `assignedMemberId`, `assignedMemberName`, `completionEvidenceUrls`); new `QuotationLineInput`/`QuotationPayload` types. |
| `lib/api.ts` | `fetchRequestQuotations`, `createServiceQuotation`, `updateServiceQuotation`, `submitServiceQuotation`, `postCompletionEvidence`, `assignServiceTechnician`, `unassignServiceTechnician`, `fetchMerchantMembers` (all with `?business_id=` where the backend resolves branch scope). |
| `components/QuotationForm.tsx` (new) | Same draft/submitted/approved/rejected lifecycle as Flutter; add/remove lines, duration, notes, total in ₹ + minor units, fixed payment disclosure, Save draft / Submit to customer / read-only views. |
| `components/RequestsManager.tsx` | Full status badges (16 statuses) + filter chips; the complete action matrix (stage advancement, Accept new time, No-show, Start Service, Create/Revise/View quotation, Mark complete → evidence modal, Assign technician → picker modal); ref/quote/tech/evidence meta chips; reschedule toggle extended to `scheduled`. |
| `app/page.tsx` | `mappedRequests` carries the 8B.8 fields; RequestsManager receives `team` and `onChanged` (refresh snapshot) so quotation saves, evidence completions and assignments reflect immediately. |
| `components/OverviewCards.tsx` | Adds **Needs quote** and **Awaiting approval** KPI cards (6-stat grid) with the same definitions as Android. |

---

## Parity checklist (8B.8 gate)

| Capability | Android | Merchant Web | Backend |
|---|---|---|---|
| Accept / Decline request | ✓ | ✓ | ✓ `POST …/accept`\|`decline`, PATCH status |
| Reschedule proposal + accept customer proposal | ✓ | ✓ (accept); proposal via RescheduleAppointment | ✓ |
| Stage advancement (travel/arrive/inspect/start) | ✓ | ✓ | ✓ transition map |
| No-show | ✓ | ✓ | ✓ |
| Create quotation (draft save) | ✓ | ✓ | ✓ `POST /requests/{id}/quotations` |
| Edit draft + submit | ✓ (PATCH + submit) | ✓ (PATCH + submit) | ✓ |
| Revise after rejection (new version) | ✓ | ✓ | ✓ |
| View submitted/approved quotation | ✓ (read-only) | ✓ (read-only) | ✓ `GET /requests/{id}/quotations` |
| Completion evidence (photos) | ✓ image picker → upload → POST evidence → complete | ✓ file input → upload → POST evidence → complete | ✓ (8B.8) |
| Technician assignment | ✓ picker + unassign | ✓ picker + unassign | ✓ (8B.8) |
| Dashboard KPIs (Needs quote / Awaiting approval) | ✓ | ✓ | derived client-side from list fields |
| Ref / quote total / tech / evidence visibility | ✓ meta chips | ✓ meta chips | ✓ enriched list (8B.8) |

---

## Tests executed (11 December 2026)

| Check | Result |
|---|---|
| New `test/merchant_workspace_stage8b8_test.dart` (ref/quote meta + Inspection done transition recorded; rescheduled "Accept new time" → `scheduled`; quotation sheet POSTs `submit:true` with entered line and pops; completion sheet opens with disabled confirm; technician sheet POSTs `member_id`) | **5/5 PASS** |
| Regression `test/merchant_workspace_test.dart` | **2/2 PASS** |
| Full `flutter test` suite | **229/229 PASS** (224 after 8B.7 + 5 new) |
| `flutter analyze` on `merchant_workspace_screen.dart` + `app_provider.dart` + new test file | **no errors/warnings** (infos only: pre-existing `prefer_const_constructors` etc.) |
| `dart format` on touched Dart files | Applied |
| `go test ./cmd/api/ -run 'TestMerchantEvidenceAndTechnicianAssignment\|TestServiceQuotationLifecycle\|TestCustomerRescheduleReviewAndSupport'` (disposable DSN) | **PASS** (`ok … 4.869s`) |
| Full Go suite (`go test ./cmd/api/`, same DSN) | **4 pre-existing HEAD failures only** (`TestLocalRetailPickup`, `TestOwnershipAndTenantRoutes`, `TestPlatformCheckoutPartnerSelectionIdempotencyAndStockRestoration`, `TestPlatformFulfillmentIsolationTransitionsRejectionAndNotifications`); everything else PASS |
| Merchant Web `npm run typecheck` | **PASS** |
| Merchant Web `npm run build` | **PASS** (Next.js 16.4.6, Turbopack) |
| OpenAPI YAML parse + path count (Python `yaml.safe_load`) | **295 paths**, new paths present, CRLF preserved |

No APK built in this stage; no emulator/OTP validation performed. Android acceptance deferred to the device-build stage (8B.12).

---

## Decisions / assumptions

- **Evidence/assignment use member scope, not `manage`** — the technician doing the job is often `staff`; restricting to owner/manager would block the actual worker from recording evidence or accepting an assignment. Status transitions already use the member scope, so this is consistent.
- **Evidence is replace-semantics** — re-uploading replaces the whole array atomically, so a merchant can correct a mistaken photo set; capped at 6 URLs, HTTPS only.
- **Assignment records a user id, not a new technician entity** — the audit's "technicians (098 if in scope)" slot was consumed by 8B.7 reviews; owners and active `business_members` (the existing team model) are the assignable pool, avoiding a parallel roster.
- **Quotation revise = new version after rejection** — PATCH only applies to drafts (backend); rejected quotations must never be mutated, so the UI POSTs a fresh version, matching the backend's versioned history.
- **KPI definitions are client-derived** — the merchant list already carries status + quotation fields; no new aggregate endpoint was needed for two counts.

## Known limitations / risks

- Pre-existing bug (out of scope, NOT fixed): `POST /requests` rejects `requested_for` without `slot_id` (`SLOT_REQUIRED`) while `ServiceRequestScreen`'s date picker sends one — still a follow-up candidate for 8B.9/8B.12 review.
- Widget tests intercept Dio at the transport layer; the completion-evidence photo flow is asserted at the UI boundary (confirm disabled without photos) rather than with a real picker/upload — end-to-end photo capture needs device validation in 8B.12.
- Merchant Web Playwright e2e specs were not run in this stage (they require a live stack); typecheck + production build are green.
- Migration 099 remains **unapplied** to shared development/production, consistent with all Phase 8B migrations to date. Applying it is part of the 8B.12 deployment policy, not this stage.

## Recommended next task

**Stage 8B.9** — Admin Web: 14-menu Local Services section + dashboard (audit §11/§15), then 8B.10 notifications (FCM matrix + SSE for quotations/requests), 8B.11 localization, 8B.12 acceptance.
