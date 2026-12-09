# ABASHYAKA — PHASE 8B.4 Service Request Lifecycle Expansion

**Date:** 7 December 2026  
**Branch:** `abashyaka-dev-10-services`  
**Predecessor:** Stage 8B.3 (`PHASE8B_3_CATEGORY_SERVICE_APIS.md`)  
**Status:** **COMPLETE — migration + backend lifecycle; shared development/production NOT modified**

---

## Scope delivered

### 1. Migration `096_service_request_lifecycle.sql`
- Expanded `service_requests.status` CHECK to Phase 8B vocabulary while **preserving** legacy + healthcare statuses:
  - New: `rejected`, `scheduled`, `professional_travelling`, `arrived`, `inspection_completed`, `quotation_submitted`, `quotation_approved`, `quotation_rejected`, `disputed`
  - Kept: `requested`, `accepted`, `declined`, `rescheduled`, `cancelled`, `in_progress`, `completed`, `no_show`, `checked_in`, `doctor_unavailable`
- Additive columns: `reference_code` (unique partial index), `problem_media_urls` JSONB array, `service_address` JSONB object, `cancel_reason`, `disputed_at`, `dispute_reason`
- Index: `(business_id, status, updated_at DESC)`
- Grants guarded so `service_request_events` is only granted when that table exists (011 dependency)

### 2. Transition map (`validServiceRequestTransition`)
Expanded conditional lifecycle per prompt Task 5 / audit §7.2. **Preserved existing test contract:**
- `accepted → rescheduled` still **false** (dedicated reschedule endpoint)
- `rescheduled → accepted` still **false**
- `completed → accepted` still **false**

### 3. Merchant status path (audit defect fix)
- `merchantRequestStatus` now **inserts `service_request_events`** inside the same transaction (was previously skipped)
- Allowed merchant statuses expanded to the operational Phase 8B set
- Slot release on `declined`/`rejected`/`cancelled`
- `disputed` sets `disputed_at`
- Accept/decline wrappers continue to share this path

### 4. Customer create / get / cancel
- **Create:** optional `problem_media_urls` (max 6, length-capped) + `service_address`; generates readable **`AB-SVC-XXXXXXXX`** reference (UUID PK preserved); returns `reference_code`
- **Get:** returns `reference_code`, `problem_media_urls`, `service_address`
- **Cancel:** optional `reason` persisted to `cancel_reason` (≤240); cancelable states expanded to pre-on-site work (requested → quotation_approved incl. travelling/arrived); events now include `actor_user_id`

### 5. Test fixture
- Isolated `service_requests` DDL in `security_integration_test.go` includes new columns

---

## Tests executed (7 December 2026)

| Check | Result |
|---|---|
| Disposable DB: apply 001 → 007 → 011 → **096** with `ON_ERROR_STOP` | **PASS** |
| Disposable DB: all 9 new status values accepted by CHECK | **PASS** (UPDATE 1 ×8 + final row) |
| Disposable DB: `status='teleport'` rejected by CHECK | **PASS** |
| `go build ./...` | **PASS** |
| `TestServiceRequestRescheduleUsesDedicatedWorkflow` (regression) | **PASS** |
| `TestServiceRequestPhase8BLifecycleTransitions` (new allowed/denied matrix) | **PASS** |
| `go test ./...` (no DSN) | **all packages PASS** |
| With `GREPMIND_TEST_DATABASE_URL` | same **4 pre-existing** failures as HEAD (`TestLocalRetailPickup`, `TestOwnershipAndTenantRoutes`, `TestPlatformCheckoutPartner…`, `TestPlatformFulfillmentIsolation…`); new lifecycle + category tests **PASS** |

Disposable DB `phase8b_096_check` dropped after validation. Shared `abashyaka` untouched.

---

## Files created/modified

| File | Action |
|---|---|
| `backend/migrations/096_service_request_lifecycle.sql` | **New** |
| `backend/cmd/api/main.go` | Transition map, merchant events, create/get/cancel enrichment |
| `backend/cmd/api/appointment_reschedule_test.go` | Regression + Phase 8B transition matrix |
| `backend/cmd/api/security_integration_test.go` | Fixture columns |

---

## Gate status

| Gate | Result |
|---|---|
| Additive lifecycle migration + constraint tests | **PASS** |
| Reference codes on create | **PASS** |
| Merchant status → events audit write | **PASS** |
| Existing reschedule contract preserved | **PASS** |
| Full Go suite (no new failures vs HEAD) | **PASS** |
| Ready for **8B.5** (quotation engine 097 + APIs) | **YES — pending founder go-ahead** |
