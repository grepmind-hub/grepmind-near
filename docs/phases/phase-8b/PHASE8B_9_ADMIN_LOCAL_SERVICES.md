# ABASHYAKA — PHASE 8B.9 Admin Web: Local Services Section + Dashboard

**Date:** 11 December 2026
**Branch:** `abashyaka-dev-10-services`
**Predecessor:** Stage 8B.8 (`PHASE8B_8_MERCHANT_WORKSPACE.md`)
**Status:** **COMPLETE — Go API + OpenAPI + Admin Web UI + tests; no browser/QA acceptance this stage; shared development/production NOT modified**

---

## Scope delivered

### 1. Backend — admin read endpoints (`backend/cmd/api/admin_local_services.go`)

All endpoints are `requireAdmin`-gated (admin role checked in DB on every request):

| Endpoint | Behaviour |
|---|---|
| `GET /api/v1/admin/local-services/overview` | KPI aggregates: total/active/completed/disputed/no-show requests, quotation totals + awaiting-approval count, professional count, review count + average rating, and `requests_by_category` (top 12 by `service_category_slug`, server-side `GROUP BY`). |
| `GET /api/v1/admin/local-services/requests?status=&limit=` | Cross-business request monitor: reference code, business/city, customer name+phone, description, status, trade category, assigned technician, evidence photo count, cancel/dispute reasons. Status filter + bounded limit (1–100, default 50). |
| `GET /api/v1/admin/local-services/quotations?status=&limit=` | Quotation lifecycle monitor: reference, business, version, status, total (minor + currency), lifecycle timestamps. |
| `GET /api/v1/admin/local-services/reviews?limit=` | Review moderation feed: rating, comment, business, reference. **No customer IDs/names** — identity is never exposed in this feed. |
| `GET /api/v1/admin/local-services/professionals?limit=` | Professional registry: provider type, verification status, radius, experience, accepting-requests flag. |

Supporting changes:

- `security_integration_test.go` fixture: `professional_profiles` gains the migration-094 columns (`provider_type`, `skills`, `languages`, `photo_url`, `display_name`, `updated_by`, `capabilities`, `updated_at`) and `service_requests` gains `service_category_slug`, so the new queries run against the fixture schema. The professionals query orders by `updated_at` (the real 094 column), not `created_at`.

### 2. Contract

- `api/openapi.yaml` (CRLF preserved, 300 paths): five new `GET /admin/local-services/*` paths. Existing paths unchanged (category master CRUD from 8B.3 stays the write surface for the Category Master menu).

### 3. Admin Web — Local Services section

New **Local Services** sidebar group (`AdminSidebar.tsx`, following the Healthcare/Finance/Compliance group pattern) with four tabs wired in `AdminPortalClient.tsx`:

| Tab | View (`LocalServicesAdminView.tsx`) |
|---|---|
| Overview | KPI cards (total/active, completed, quotations, professionals), requests-by-category bar chart, **Service Category Master** CRUD (create/edit name, Odia name, icon, description, service modes, pricing models, verification-required flag, active toggle, sort order), professional registry table. |
| Appointments & Jobs | Request monitor with status filter chips (16 statuses), search across ref/business/customer/phone/description, assigned technician + evidence counts, cancel/dispute reasons. |
| Quotations | Lifecycle table with status filters, version, ₹ total, approval/rejection timestamps. |
| Reviews & Ratings | Moderation feed (rating, business, comment, reference) — mirrors the privacy rule that customer identity is not shown. |

All tabs have loading, error+retry and empty states and refresh via the shared axios client (`lib/api.ts`, token interceptor included). New API helpers: `getLocalServices{Overview,Requests,Quotations,Reviews,Professionals}`, `getServiceCategories`, `createServiceCategory`, `updateServiceCategory`, with typed interfaces for every payload.

### 4. Existing admin menus reused (per audit §12 mapping)

Verification Queue (business KYC), Merchant Registry (service businesses), Reports & Disputes (complaints), Audit Trail, and Coverage Management (Service Areas & PINs) already cover their audit rows generically; the 8B.9 section adds the service-specific monitoring on top rather than duplicating them.

---

## Tests executed (11 December 2026)

| Check | Result |
|---|---|
| New `TestAdminLocalServices` (overview aggregates incl. category counts; requests status filter; quotation status filter; reviews feed without customer identity; professionals list incl. provider type; anonymous/merchant/customer denied 401/403) | **PASS** |
| Full Go suite (`go test ./cmd/api/`, disposable DSN) | **4 pre-existing HEAD failures only** (`TestLocalRetailPickup`, `TestOwnershipAndTenantRoutes`, `TestPlatformCheckoutPartnerSelectionIdempotencyAndStockRestoration`, `TestPlatformFulfillmentIsolationTransitionsRejectionAndNotifications`); `TestAdminLocalServices` PASS |
| Admin Web `npm run typecheck` | **PASS** |
| Admin Web `npm run build` | **PASS** (Next.js, all routes prerendered) |
| OpenAPI YAML parse + path count (Python `yaml.safe_load`) | **300 paths**, 5 new paths present, CRLF preserved |

Browser QA against a running stack was not performed this stage; the gate is typecheck/build + UI evidence in code, with live acceptance deferred to 8B.12.

---

## Decisions / assumptions

- **Read-only monitoring** — the audit's admin menus are monitor/review surfaces; writes stay with merchants (quotations) and the existing category CRUD (8B.3). No admin status overrides were added.
- **Category counts group by `service_category_slug` on the request** (denormalized at booking time) instead of joining through `services` — matches the 095 pricing enrichment and stays correct for historical rows.
- **Reviews feed omits customer identity** — moderation needs content, not PII; consistent with the public business-review endpoint rule from 8B.7.
- **Limits are admin-bounded** (1–100, default 50) — operational monitoring lists, not exports.

## Known limitations / risks

- Pre-existing `SLOT_REQUIRED` bug (customer date-picker) still open — not in this stage's scope.
- No live-browser evidence this stage; Playwright specs require a running stack and are deferred to 8B.12 acceptance.
- `requests_by_category` uses `COALESCE(...,'uncategorized')` for legacy rows booked before the slug was denormalized.

## Recommended next task

**Stage 8B.10** — Notifications: FCM matrix (audit image `11`) + SSE events for quotations/requests, with privacy tests. Then 8B.11 localization, 8B.12 E2E acceptance.
