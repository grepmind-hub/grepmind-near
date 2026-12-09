# ABASHYAKA — PHASE 8B.5 Service Quotation Engine

**Date:** 7 December 2026  
**Branch:** `abashyaka-dev-10-services`  
**Predecessor:** Stage 8B.4 (`PHASE8B_4_SERVICE_REQUEST_LIFECYCLE.md`)  
**Status:** **COMPLETE — migration + APIs + tests; shared development/production NOT modified**

---

## Scope delivered

### 1. Migration `097_service_quotations.sql`
| Object | Purpose |
|---|---|
| `service_quotations` | Versioned header: status `draft\|submitted\|approved\|rejected\|expired\|superseded`, validity, duration, tax disclosure, `total_minor`, payment disclosure, `approved_snapshot` JSONB, actor timestamps |
| `service_quotation_items` | Lines: `visit_charge\|labour\|material\|spare_part\|optional_service\|other\|tax`; qty × unit = amount CHECK |
| Partial unique index | **One live** draft/submitted/approved quotation per request |
| Trigger | Syncs header `total_minor` from items |
| CHECK | `status='approved'` requires `approved_snapshot IS NOT NULL` |
| Grants | `abashyaka_api` SELECT/INSERT/UPDATE (+ DELETE on items) |

### 2. API surface (`backend/cmd/api/service_quotations.go`)
| Route | Actor | Behaviour |
|---|---|---|
| `POST /requests/{id}/quotations` | Merchant (manage) | Create draft or `submit:true`; supersedes prior approved; 409 if live draft/submitted exists |
| `PATCH /quotations/{id}` | Merchant | Edit **draft only** |
| `POST /quotations/{id}/submit` | Merchant | draft → submitted |
| `POST /quotations/{id}/approve` | Customer only | submitted → approved; **immutable line snapshot**; idempotent under `FOR UPDATE` |
| `POST /requests/{id}/quotations` reject path `POST /quotations/{id}/reject` | Customer only | submitted → rejected + optional reason |
| `GET /requests/{id}/quotations` | Customer or merchant member | All versions newest-first |
| `GET /merchant/quotations` | Merchant | Workspace list (+ optional status filter) |

**Lifecycle side-effects:** submit/approve/reject advance parent request via `validServiceRequestTransition` when allowed (`quotation_submitted` / `quotation_approved` / `quotation_rejected`) and append `service_request_events`.

**Task 11 financial isolation:** approval **never** creates payment intents or settlement rows; response carries `payment_disclosure` = direct-pay copy.

### 3. OpenAPI
- New paths for all quotation routes; `ServiceQuotation` + `CreateServiceQuotationRequest` schemas
- Cancel endpoint documents optional `reason`

---

## Tests executed (7 December 2026)

| Check | Result |
|---|---|
| Disposable DB: 001→007→011→096→**097** apply | **PASS** |
| Trigger total sync 14900+20000+35000 = **69900** | **PASS** |
| Second draft blocked by unique active index | **PASS** |
| Bad line type / amount mismatch CHECK rejects | **PASS** |
| Approve without snapshot CHECK rejects | **PASS** |
| Approve with snapshot succeeds | **PASS** |
| `go build ./...` | **PASS** |
| `TestValidateQuotationLines` | **PASS** |
| `TestServiceQuotationLifecycle` (DB: 403 customer create, 201 create+submit, 409 duplicate, 403 merchant approve, 403 customer patch, approve 200, double-approve 409, snapshot, list) | **PASS** |
| `go test ./...` (no DSN) | **all packages PASS** |
| With DSN | same **4 pre-existing HEAD failures** only; quotation tests PASS |

Disposable DBs dropped. Shared `abashyaka` untouched.

---

## Files created/modified

| File | Action |
|---|---|
| `backend/migrations/097_service_quotations.sql` | **New** |
| `backend/cmd/api/service_quotations.go` | **New** |
| `backend/cmd/api/service_quotations_test.go` | **New** |
| `backend/cmd/api/main.go` | Route registration |
| `api/openapi.yaml` | Quotation paths + schemas |
| `docs/phases/phase-8b/PHASE8B_5_QUOTATION_ENGINE.md` | This record |

---

## Gate status

| Gate | Result |
|---|---|
| Quotation schema + constraint/trigger tests | **PASS** |
| CRUD + submit/approve/reject APIs with authz | **PASS** |
| Versioning / single-live / snapshot rules | **PASS** |
| No payment intents on approval | **PASS** (by design; no payment code path) |
| OpenAPI documented | **PASS** |
| Ready for **8B.6** (Customer Mobile hub/detail/address/photo) | **YES — pending founder go-ahead** |
