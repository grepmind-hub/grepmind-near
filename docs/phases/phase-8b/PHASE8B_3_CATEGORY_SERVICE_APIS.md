# ABASHYAKA — PHASE 8B.3 Category/Service APIs & OpenAPI Hygiene

**Date:** 7 December 2026  
**Branch:** `abashyaka-dev-10-services`  
**Predecessor:** Stage 8B.2 (`PHASE8B_2_SERVICE_CATALOG_FOUNDATIONS.md`)  
**Status:** **COMPLETE — backend + OpenAPI; shared development/production NOT modified**

---

## Scope delivered

### 1. Public + Admin service category APIs
| Route | Auth | Behaviour |
|---|---|---|
| `GET /api/v1/services/categories` | Public | Active `service_categories` ordered by sort; `include_inactive=true` optional |
| `GET /api/v1/admin/services/categories` | Admin | Same list (honours `include_inactive`) |
| `POST /api/v1/admin/services/categories` | Admin | Create child of `services`; slug/name validation; 409 on duplicate |
| `PATCH /api/v1/admin/services/categories/{id}` | Admin | Partial update; 404 if missing |

Implementation: `backend/cmd/api/service_categories.go`  
Routes: `backend/cmd/api/main.go` (near `GET /categories`)

### 2. Enriched service catalog responses
- `discovery.ServiceOffering` extended: `price_minor`, `pricing_model`, `price_type`, `service_mode`, `duration_mins`, `exclusions`, `urgent_available`, `service_category_slug`
- `ListServices` (public) and `merchantListServices` select new columns
- `merchantCreateService` / `merchantUpdateService` accept + validate new fields
- Validators: `isValidPricingModel`, `isValidPriceType`, `isValidServiceMode`

### 3. Merchant accept/decline wrappers (OpenAPI parity)
- `POST /api/v1/merchant/requests/{id}/accept` → status `accepted`
- `POST /api/v1/merchant/requests/{id}/decline` → status `declined`
- Shared path: `merchantRequestStatusWithFixedStatus` → existing transition machine (no new state logic)

### 4. OpenAPI hygiene (`api/openapi.yaml`)
- **Added:** `/services/categories`, `/admin/services/categories` (+ PATCH by id), `/merchant/services` GET/POST/PATCH/DELETE
- **Added:** `ServiceCategory` schema; extended `Service` schema with Phase 8B pricing fields
- **Fixed path drift:** replaced legacy `/service-requests*` docs with live routes `/businesses/{id}/requests`, `/customer/requests`, `/requests/{id}`, `/requests/{id}/cancel`
- **Fixed pre-existing duplicate `components.schemas` key** (HEAD had two `schemas:` maps — Redocly parse error); merged into one
- Preserved CRLF line endings to minimise diff noise

### 5. Test fixture
- `security_integration_test.go` `services` DDL includes Phase 8B columns from migration 095

---

## Tests executed (7 December 2026)

| Command | Result |
|---|---|
| `go build ./...` | **PASS** |
| `go test ./cmd/api -run 'TestValidateServiceCategory\|TestServiceCategorySlug\|TestServicePricing'` | **PASS** (unit) |
| `GREPMIND_TEST_DATABASE_URL=... go test ./cmd/api -run 'TestServiceCategory...'` | **PASS** (admin CRUD + public list + authz 401/403/409) |
| `go test ./...` (no DSN) | **PASS** all packages |
| `GREPMIND_TEST_DATABASE_URL=... go test ./...` | 4 `cmd/api` failures: `TestLocalRetailPickup`, `TestOwnershipAndTenantRoutes`, `TestPlatformCheckoutPartnerSelection…`, `TestPlatformFulfillmentIsolation…` |

**Pre-existing failure proof:** same 4 tests fail on stashed HEAD (without 8B.3 changes) against the same disposable DB — **not introduced by this stage**. All other packages **ok** with DSN.

OpenAPI: YAML parse clean; no duplicate keys. Redocly still reports a large set of **pre-existing** struct warnings/errors across unrelated paths (finance grant descriptions etc.) — not introduced by this stage’s paths (new paths do not appear in error excerpts).

DB used: disposable `phase8b_go_test` on `abashyaka-postgres` (role `phase8b_test`); shared `abashyaka` untouched.

---

## Files created/modified

| File | Action |
|---|---|
| `backend/cmd/api/service_categories.go` | **New** |
| `backend/cmd/api/service_categories_test.go` | **New** |
| `backend/cmd/api/main.go` | Routes + accept/decline + merchant service create/update fields |
| `backend/internal/discovery/service.go` | `ServiceOffering` + `ListServices` enrichment |
| `backend/cmd/api/security_integration_test.go` | Fixture `services` columns |
| `api/openapi.yaml` | New paths/schemas, path-drift fix, duplicate schemas merge |

---

## Gate status

| Gate | Result |
|---|---|
| Public + admin service category APIs | **PASS** |
| Enriched service responses + merchant CRUD fields | **PASS** |
| Accept/decline contract implemented | **PASS** |
| OpenAPI live-path alignment + merchant services documented | **PASS** |
| New unit + DB integration tests | **PASS** |
| Full Go suite (no regressions from this stage) | **PASS** (4 pre-existing DB failures documented) |
| Shared DB / production untouched | **PASS** |
| Ready for **8B.4** (lifecycle expansion + reference codes + event-write fix) | **YES — pending founder go-ahead** |
