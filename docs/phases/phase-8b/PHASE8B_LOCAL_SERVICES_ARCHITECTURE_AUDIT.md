# ABASHYAKA — PHASE 8B LOCAL SERVICES & APPOINTMENTS ARCHITECTURE AUDIT

**Date:** 7 December 2026  
**Baseline Branch:** `abashyaka-dev-10-services` (already exists at `0d00efc`, on top of Phase 8A.1 closure `ecafa5f`)  
**Reference Materials:** `LocalServices/Local_Services_implementation_prompt.md` + 19 design images (`01`–`12`, Customer Mobile screens 1–4, Merchant capabilities, Proposed Admin dashboard, reuse existing capabilities)  
**Latest Database Migration in Repository:** `092_healthcare_foundation.sql`  
**Live Financial Gates:** `f|f|f|f|f|f|f` (`0 / 7` enabled — Phase 7C remains **ON HOLD**)  
**Status:** **FOUNDER-APPROVED (7 December 2026) — recommendations in §18 accepted; stage 8B.1 decisions closed; implementation may proceed stage-by-stage per §15**  
**Approval record:** Founder approved all §18 recommendations without modification (category children of `services`, dual pricing fields, full quotation versioning, 16-state lifecycle, customer reschedule in scope, FCM matrix as image `11`, technicians in 8B if QA #6 required, Home rail → ServicePro, push branch after sign-off, keep `LocalServices/` untracked).

> **Restrictions observed:** No source code changes, no database mutations, no APK rebuild, no staging deployment, no payment architecture changes. This document is the Task 0 + Task 14 deliverable.

---

## 0. Task 0 — Baseline Preservation & Unresolved Security / Release Findings

### 0.1 Git Baseline & Branch Isolation

- **Verified Baseline:** current branch `abashyaka-dev-10-services` at `0d00efc` (*"helathcare changes by antigravity"*), whose parent is `ecafa5f` (*"feat(phase-8a.1): complete Doctor Self-Service, Merchant Mobile parity, photo integration & final closure"*).
- **Branch already exists** as proposed by the implementation prompt (`abashyaka-dev-10-services`); no new branch creation required.
- **Not yet pushed:** `git status -sb` shows no upstream tracking for this branch; remote listing does not include `origin/abashyaka-dev-10-services`.
- **Working tree:** clean except untracked `LocalServices/` (reference screenshots + prompt; not part of the product source).
- **Preserved branches (untouched):** `abashyaka-dev-9-healthcare`, `abashyaka-dev-8-payment`, `abashyaka-dev-7-*`, `abashyaka-dev-6-finance`, `main`.
- **Financial engine & live gates:** all payment provider code, ledger tables, and the 7 live financial gates (`f|f|f|f|f|f|f`) remain untouched.

### 0.2 Phase 8A / 8A.1 Acceptance Verification

Source: `docs/phases/phase-8a/PHASE8A_FINAL_ACCEPTANCE.md` and `PHASE8A_HEALTHCARE_ARCHITECTURE_AUDIT.md`.

| Claim | Documented evidence | Independent source check (this audit) |
|---|---|---|
| 8A + 8A.1 functional parity 91/91 (100%) | Acceptance §2, §16 | Healthcare module present (`backend/internal/healthcare/*`, 7 tables in `092`, merchant/admin/doctor UIs) — **consistent** |
| Migration 092 applied to isolated QA DB | Acceptance header | File exists in repo; shared/production apply state not changed by this audit |
| APK SHA-256 `432B9DA46B48E106DA3ABEAA36EB8146DC08902E99F016F5A47C2DFD1B7414CF` | Acceptance §14 | Historical record only; no rebuild performed |
| Live gates 0/7 | Acceptance header; `LIVE_FINANCIAL_GATES_GUIDE.md` | Payment intents remain order-scoped only (`payments/service.go:217`) — **consistent** |
| QA/Staging GO; Public Production NO-GO | Acceptance §8, §16 | P0 blockers (Admin MFA, secret scans, offsite backup) remain open — **carried forward** |
| Prompt note: "8A.1 source not independently inspected" | Prompt line 424 | This audit inspected source; no contradiction found with acceptance claims at inventory level |

### 0.3 Unresolved Phase 7B / 7B.1 / 8A Security & Release Findings (Carried Forward)

1. **Admin MFA (Deferred):** mandatory for production financial activation — not enforced.
2. **DB-backed auth/RBAC/BOLA negative suite:** Go unit tests pass; live DB-backed cross-tenant suite not executed.
3. **Security scans pending:** `govulncheck`, `trivy`, `gitleaks`, Flutter security scans.
4. **Backup/DR hardening:** offsite encrypted copy destination approval pending (`offsite_status: Pending destination approval`), WAL/PITR, recovery drill.
5. **Public production release gate:** no new public functionality to production while auth/security blockers remain.
6. **Phase 7C ON HOLD / 7D in progress:** payment gateway and business registration approvals pending — Phase 8B must not depend on them.

---

## 1. Existing Local Service Implementation Inventory

| Layer | Existing Asset / File | Current Capability | Gap / Limitation |
|---|---|---|---|
| **DB Categories** | `001_core_schema.sql:59-68`, `054_business_category_taxonomy.sql` | Flat `categories` (slug PK, name, icon_name, description, is_active, sort_order); 18 top-level V2.0 slugs incl. `services` | No subcategories, no per-category service modes, no verification-requirement config; 24 trade categories not present as managed master |
| **DB Service Catalog** | `001_core_schema.sql:137-155` (`services`), `009`, `015` | Per-business services with `indicative_price_min/max NUMERIC(12,2)`, activation flags; merchant CRUD | Prices in rupees decimals (not integer paise); no pricing-model enum (fixed/visit/hourly/unit); no exclusions/duration fields |
| **DB Professionals** | `001_core_schema.sql:127-131` (`professional_profiles`), `049` application JSONB | radius_m, experience_years, service_description, accepts_requests; enterprise_type `service_pro`; operating modes | No skills, no languages (non-doctor), no photograph field on profile, no generic KYC document table (only `doctor_credentials`) |
| **DB Booking Engine** | `001` (`availability_slots`, `service_requests`), `011` (`service_request_events`), `012` (exceptions) | Slot capacity + `booked_count` CHECK; request statuses; immutable events (partial writers); day exceptions | No travel buffer, no technician-level capacity, no human-readable request reference, statuses short of Phase 8B lifecycle (16 states) |
| **DB Quotation** | — | **None** | Entire quotation engine missing (tables, versions, snapshots) |
| **DB Coverage** | `001` geography + GIST, `047` (`service_radius_km`, `local_services_enabled`) | PostGIS `ST_DWithin` radius search; merchant coverage GET/PUT | Locality toggle exists; no per-category coverage rules |
| **Backend Discovery** | `internal/discovery/service.go` | `GET /categories`, `GET /businesses`, `GET /nearby`, `GET /businesses/{id}/services` (`:671-715`) | ListCategories returns only slug/name/icon/description/sort (`:246-249`) |
| **Backend Requests** | `cmd/api/main.go:1388-1391`, `:2184-2296` | Create/get/list/cancel; merchant PATCH status with `FOR UPDATE` + `validServiceRequestTransition`; slot release | Transition map only `requested/accepted/declined/in_progress/rescheduled/cancelled/completed` (`:2288-2296`); merchant status path **does not insert** `service_request_events`; no FCM on generic events |
| **Backend Availability** | `operations/merchant_availability.go`, `main.go:1332-1344` | Public + merchant availability, slot CRUD, exceptions; `FOR UPDATE` reservation (`:3404-3423`) | No travel buffer; no multi-technician capacity; healthcare recurrence lives only in `092` doctor tables |
| **Backend Quotation** | — | **None** (`quotation` = 0 matches in Go/SQL/OpenAPI) | Greenfield |
| **Backend Notifications** | `internal/notifications/hub.go`, `internal/fcm/service.go`, `007` | SSE + `notifications` persistence + FCM HTTP v1; healthcare `SendFCM` matrix | Generic `service_request.*` events lack `SendFCM`; no quotation events |
| **Backend Payments** | `internal/payments/service.go:189-217` | Intents only for `customer_orders`; feature flags default false | Correctly isolated — preserve; no service payment routes |
| **Flutter Customer** | `service_pro_screen.dart`, `service_request_screen.dart`, `service_request_status_screen.dart`, `booking_scheduler_screen.dart`, `search_results_screen.dart`, `nearby_map_screen.dart`, `order_history_screen.dart` | Profile, minimal request form, 4s-poll tracker, slot scheduler, search, map, history | See §9 matrix: 7 EXISTING / 7 PARTIAL / 4 MISSING of 18 required screens; no photo upload, no quotation UI, no service detail, reviews non-persistent |
| **Flutter Merchant** | `merchant_workspace_screen.dart`, `merchant_availability_screen.dart`, `merchant_catalog_screen.dart` | Request inbox (accept/decline/start/complete/reschedule), slots/exceptions, service CRUD | No quotation creation, no technician assignment, no completion evidence upload |
| **Merchant Web** | `RequestsManager.tsx`, `HoursCoverageManager.tsx`, `AppointmentAvailability.tsx`, `CatalogManager.tsx` | Requests lifecycle, hours/coverage, slots, catalog | No quotation UI; no local-services dashboard metrics |
| **Admin Web** | `ServiceAreasView.tsx:638`, `CustomerHubView.tsx`, `GraphicalMetricsView.tsx` | `local_services_enabled` toggle; read-only request activity; request trend charts | None of the 14 required Local Services menus exist |
| **OpenAPI** | `api/openapi.yaml` | Documented: `/businesses/{id}/services`, `/merchant/requests*`, `/requests/{id}/cancel`, availability, healthcare block, `/categories` | Drift: documents `/service-requests*` (not implemented); `/merchant/requests/{id}/accept|decline` documented but **no routes**; `/merchant/services` CRUD **undocumented**; zero quotation paths |
| **Localization** | `core/l10n/healthcare_strings.dart`, `AbashyakaTypography.odiaScript` | Hand-rolled EN/OR map pattern + Odia font helper + `preferred_language` | No `.arb` / `flutter_localizations`; Odia coverage healthcare-scoped only |

---

## 2. Current Implementation Percentage (Evidence-Based)

Mapped to Phase 8B prompt tasks (Task 1–13).

| Prompt Task | Domain | Readiness | Basis |
|---|---|---|---|
| Task 1 | Dynamic service category master (24 trades, admin-managed) | **~25%** | Flat categories + icons exist; no subcategory/mode/verification config; 24 trades absent |
| Task 2 | Service professional registration (4 provider types) | **~55%** | Merchant registration, `service_pro` enterprise type, RBAC, verification lifecycle; missing skills/languages/photos/KYC docs/duplicate-guard nuance |
| Task 3 | Service catalog & pricing (9 pricing/service modes) | **~45%** | `services` CRUD exists; no pricing-model enum, paise, exclusions, duration, urgent flag |
| Task 4 | Availability & coverage | **~60%** | Slots + exceptions + PostGIS + FOR UPDATE; no travel buffers, technician capacity, customer pro-selection API |
| Task 5 | Service request engine (16-state lifecycle, references, photos) | **~40%** | Core statuses + events + transitions; missing ~8 statuses, reference codes, photo attachments, dispute path, full event writes |
| Task 6 | Quotation engine | **~0%** | Confirmed absent end-to-end |
| Task 7 | Customer Mobile (18 screens) | **~50%** | 7 existing / 7 partial / 4 missing (§9) |
| Task 8 | Merchant Mobile + Web parity | **~55%** | Strong request/catalog/availability base; no quotations, technicians, completion evidence |
| Task 9 | Admin Local Services section (14 menus) | **~10%** | Only coverage toggle + read-only hub activity |
| Task 10 | Notifications & real-time | **~65%** | FCM/SSE infra + healthcare matrix; generic service FCM + quotation events missing |
| Task 11 | Financial isolation | **~95%** | Already isolated; only needs ongoing enforcement + disclosure copy |
| Task 12 | Security & concurrency | **~70%** | Ownership, FOR UPDATE, maker-checker patterns; missing quotation integrity, photo ACL, review persistence, expanded negative tests |
| **Overall Phase 8B readiness** | | **~45%** | Solid shared foundation (registry, slots, requests, PostGIS, FCM/SSE, RBAC, V2.0 UI); quotation engine, category master depth, lifecycle expansion, and Admin section are the large net-new areas |

---

## 3. Reusable Backend Components

1. **Booking & Concurrency Engine** — `backend/internal/operations/merchant_availability.go`, `backend/cmd/api/main.go`, `appointment_reschedule.go`
   - `lockAuthorizedBusiness` (`FOR UPDATE OF b`), `validateSlotWindow` / `localWallTime` (Asia/Kolkata wall-clock → UTC)
   - Transaction-safe slot reservation (`main.go:3404-3423`), UUID-ordered deadlock-free reschedule
   - `service_request_events` immutable audit trail (`011_operational_bookings.sql:43-51`)
   - Healthcare recurrence + conflict lock patterns (`092_healthcare_foundation.sql`, `healthcare/appointments.go:67-110`, `pg_advisory_xact_lock`)

2. **Business Registry, KYC & RBAC** — `businesses`, `business_members` (`owner|manager|staff`), `professional_profiles`, `businessclaims`, application JSONB (`049`)
   - `hasBusinessMembership` / `authorizeMerchantBusiness` (`main.go:3722-3733`)
   - Verification lifecycle `unverified|pending|verified|rejected` + admin approve/reject/verify
   - Premises uniqueness trigger (`089`) — reuse for duplicate professional-registration guard

3. **Maker-Checker & Compliance** — `057` (`CHECK (reviewed_by IS NULL OR reviewed_by <> created_by)`), `compliance_licences`, `compliance_audit_events`, `audit_logs`, `reports`
   - Extend licence types for regulated trades (electrical licence, pesticide, CCTV, solar) without new frameworks

4. **FCM & SSE** — `internal/fcm/service.go`, `internal/notifications/hub.go`
   - `Hub.Publish` with 10-min event-ID dedup, `notifications` persistence, 15s SSE heartbeat, async FCM HTTP v1
   - `authorizeEventSubscription` / `authorizeNotificationScope` (`main.go:3745-3773`)
   - Privacy-safe copy patterns: `FormatPrivacySafeAppointmentNotification` (`healthcare/service.go:149-177`)

5. **Discovery & Coverage** — `internal/discovery/service.go`, PostGIS `ST_DWithin`, `GET /nearby`, merchant coverage API (`main.go:2994-3049`), `047` service locations

6. **Customer Address Book** — `customer_addresses` + form/list screens (currently checkout-only) — wire into service flows

7. **Media Upload** — `POST /media/upload` + MinIO + `ApiClient.uploadMedia` (`api_client.dart:129-145`) — ready for problem photos / completion evidence

8. **V2.0 UI Kit** — `AbashyakaPremiumHeader`, `FluidWaveBackground`, `MetallicButton`, `PremiumCard`, `ServiceProCard`, theme tokens — all service screens already aligned

---

## 4. Required Database Changes (Additive-Only, Proposed `093+`)

> Rule from Phase 8A: **additive migrations only**; no rewrites of history; apply to isolated QA first.

| Migration (proposed) | Change | Purpose |
|---|---|---|
| `093_service_category_master` | Extend `categories` (or new `service_categories` child table keyed to `services` parent): `parent_slug`, `service_modes TEXT[]`, `verification_required BOOLEAN`, `pricing_models TEXT[]`, `is_trade BOOLEAN`; seed 24 trade rows | Task 1 dynamic master; keeps V2.0 18 top-level intact |
| `094_service_professional_profile` | Additive columns on `professional_profiles` / `businesses`: `skills TEXT[]`, `languages TEXT[]`, `photo_url`, `provider_type` (`independent|shop|agency|appointment_based`); optional `service_business_kyc_documents` table (private, ACL) | Task 2 |
| `095_service_catalog_pricing` | On `services`: `pricing_model` CHECK (`fixed|visit_charge|hourly|unit|quotation|appointment`), `price_minor BIGINT` (nullable alongside legacy NUMERIC), `duration_mins`, `exclusions`, `is_urgent_available`, `service_mode` (`doorstep|workshop|business_location`) | Task 3 — dual-write/compat, no destructive price migration without founder decision |
| `096_service_request_lifecycle` | Expand `service_requests.status` CHECK toward 16 states; add `reference_code TEXT UNIQUE` (human-readable, e.g. `AB-SVC-…`); `problem_media_urls JSONB`; structured `service_address` fields; fix events coverage via application code + backfill policy | Task 5 |
| `097_service_quotations` | New: `service_quotations`, `service_quotation_items`, `service_quotation_versions` (or versioned rows) with status `draft|submitted|approved|rejected|expired|superseded`; FK to `service_requests`; immutable approved snapshot | Task 6 — greenfield |
| `098_service_technicians` | Optional: `business_technicians` + assignment column on requests/slots for agency capacity | Task 4 agency support |
| `099_service_reviews_reports` | Persistent `service_reviews` (request-scoped, one-per-customer) and service `reports`/disputes path reusing `reports` moderation | Tasks 7 items 17–18 |

**Explicitly NOT migrated:** payment intents on service requests, commission fields, settlement links (Task 11 / Phase 7C hold).

---

## 5. Proposed Service Category Architecture

```mermaid
flowchart TD
    A[18 Top-Level V2.0 Categories] --> B[services slug]
    B --> C[Admin-managed Service Category Master]
    C --> D[24 initial trade categories]
    C --> E[Future admin-added categories]
    D --> F[Subcategories optional]
    C --> G[Per-category config: icons, service modes, pricing models, verification required, active]
    G --> H[Flutter loads via GET /categories and GET /services/categories - no hardcoding]
```

- **Rule preserved:** never promote Electrician/Plumber/… to top-level categories (V2.0 taxonomy §implementation rules).
- Admin CRUD: create/update/deactivate, icon key, sort, verification flag — maker-checker for regulated trades.
- Flutter: extend `categoriesProvider` merge pattern (`app_provider.dart:960-1035`); remove reliance on static trade slug maps over time (`category_listings_data.dart` normalization stays as compat).

---

## 6. Professional Registration & Provider Types Architecture

| Provider type | Registration path | Capability flags (Merchant workspace) |
|---|---|---|
| Independent professional | Existing `POST /merchant/businesses` + `enterprise_type=service_pro`, `operating_mode=home_only` | catalog, pricing, hours, radius, accept/reject, quotations, history; technicians N/A; staff optional |
| Service shop / repair centre | Same + `store_only` / `both`, premises guard | + workshop repair mode, storefront appointments |
| Multi-technician agency | Same + owner invites `business_members` (manager/staff) + `business_technicians` (098) | + technician assignment & per-tech capacity |
| Appointment-based business | Same + `appointment_based` flag, heavy `availability_slots` usage | + location appointments (salon/tailoring) |

- **No new top-level auth role** — capability-based access inside Merchant RBAC (prompt Task 2).
- Duplicate prevention: premises trigger + application-level check on identical trade+phone+locality, allowing legitimate multi-business ownership (unique per business row, not per user).
- KYC documents: private MinIO keys, admin-only read, never in lock-screen or public API.

---

## 7. Scheduling, Coverage & Request Lifecycle Architecture

### 7.1 Booking models (from reference image `3-Five-service-booking-models.png`)

| Model | Example | Workflow | Inspection/Quotation? |
|---|---|---|---|
| Fixed-price | AC general service | Select service → book | No |
| Inspection-based | Fridge not cooling | Book inspection → quotation | Yes |
| Custom quotation | House painting | Submit requirement → estimate | Yes |
| Location appointment | Salon haircut | Select date/time | No |
| Urgent request | Water leak | Request nearby available pro | Optional; availability ≠ guaranteed arrival |

Conditional lifecycle: **inspection/quotation branches only when service or category requires it.**

### 7.2 Proposed request state machine

```mermaid
stateDiagram-v2
    [*] --> requested
    requested --> accepted
    requested --> rejected
    requested --> cancelled
    accepted --> scheduled
    accepted --> rejected
    scheduled --> professional_travelling
    professional_travelling --> arrived
    arrived --> inspection_completed
    inspection_completed --> quotation_submitted
    quotation_submitted --> quotation_approved
    quotation_submitted --> quotation_rejected
    quotation_rejected --> quotation_submitted
    scheduled --> in_progress
    quotation_approved --> in_progress
    inspection_completed --> in_progress
    in_progress --> completed
    accepted --> no_show
    scheduled --> no_show
    requested --> rescheduled
    accepted --> rescheduled
    scheduled --> rescheduled
    rescheduled --> accepted
    completed --> disputed
    completed --> [*]
    cancelled --> [*]
    rejected --> [*]
```

- Implementation: expand CHECK incrementally (096); keep healthcare-specific statuses (`checked_in`, `doctor_unavailable`) orthogonal.
- **Fix:** merchant status PATCH must append `service_request_events` (currently skipped — `main.go:2184-2286`).
- **Fix:** remove or implement dead `en_route` UI stage (map to `professional_travelling`).
- References: generate `reference_code` on insert (pattern from `customer_orders.reference_code`); preserve UUID PKs.
- Customer problem photos: `problem_media_urls` via existing media upload; access only request participants + admin.

### 7.3 Coverage & pro selection

- Discovery: existing PostGIS + `service_radius_km` + category filter.
- Nearby matching (image `10`): radius slider, “available for booking only”, rank by distance/rating/price-from; **customer selects professional** — no auto-assignment (prompt Task 4).
- Double-booking: reuse `FOR UPDATE` + capacity CHECK; agency layer adds technician assignment authorization.

---

## 8. Quotation Engine Design (Net-New)

### 8.1 Data model (097)

- **service_quotations**: id, request_id FK, business_id, version, status (`draft|submitted|approved|rejected|expired|superseded`), validity_expires_at, estimated_duration_mins, tax_disclosure_text, total_minor, created_by (member), approved_by (customer user id), approved_at.
- **service_quotation_items**: line type (`visit_charge|labour|material|spare_part|optional_service|other|tax`), description, amount_minor, qty, optional flag.
- Approved quotation → immutable snapshot row (or JSONB `approved_snapshot`) preserved for dispute/completion comparison.

### 8.2 Rules (from prompt Task 6 + images `4-screen-4`, `7`)

1. Professional creates/submits; customer approves/rejects from tracking screen.
2. Material price increase or scope change → **new version** + fresh customer approval; old version `superseded`.
3. No duplicate approval (idempotent transition under `FOR UPDATE`).
4. Unauthorized edits denied (only owning business members; only non-terminal versions).
5. **No payment intents, no settlement obligations** on approval (Task 11).
6. Fixed-price services may skip quotations entirely (conditional lifecycle).
7. Direct-pay disclosure text rendered on quotation (“Payment method: directly to professional”).

### 8.3 API sketch (documented in §9 of prompt → full list in §10 below)

`POST /requests/{id}/quotations`, `PATCH /quotations/{id}`, `POST /quotations/{id}/submit`, `POST /quotations/{id}/approve|reject`, `GET /requests/{id}/quotations`, merchant list `GET /merchant/quotations`.

### 8.4 UI

- Customer: quotation section in `ServiceRequestStatusScreen` (replace `'Indicative Estimate: Not provided'`); Approve/Decline actions (matches Screen 4 reference).
- Merchant: Create/revise quotation form (Web + Android) with line items and validity.
- Admin: read-only quotations monitor (menu in §12).

---

## 9. Customer Mobile Screen Inventory (18 Required)

| # | Screen | Status | Target implementation approach |
|---|---|---|---|
| 1 | Local Services Home | PARTIAL | New hub screen or Explore services segment: header (location), search, promo, popular services grid, professionals-near-you rail — reuses `homeFeedProvider` services bucket + `categoriesProvider` |
| 2 | Dynamic service category grid | EXISTING | Extend `CategoryDirectory` + `categoryDestination('services')` to open services hub with 24-trade sub-grid from API |
| 3 | Service search & filters | EXISTING | Keep `SearchResultsScreen`; **add error state rendering** (provider error currently ignored) |
| 4 | Nearby professionals | EXISTING | `NearbyMapScreen` services filters; add availability toggle + price-from on cards per reference |
| 5 | Professional profile | EXISTING | Extend `ServiceProScreen`: skills, languages, photo, provider type badge, persistent reviews |
| 6 | Service catalog | PARTIAL | Per-pro catalog exists; add pricing model labels (Fixed / From ₹ / Visit ₹ / Quotation) |
| 7 | Service details | MISSING | New lightweight `ServiceDetailScreen` (description, inclusions/exclusions, duration, CTA) |
| 8 | Address selection | PARTIAL | Wire `customer_addresses` picker into booking/request; keep free-text as fallback |
| 9 | Problem description + photo upload | PARTIAL | Add `image_picker` + `uploadMedia` to request form; DB column 096 |
| 10 | Date & time selection | EXISTING | Keep `BookingSchedulerScreen` 14-day + period slots |
| 11 | Request confirmation | EXISTING | Keep success sheet; add pre-submit review summary (address, service, price model) |
| 12 | Quotation review & approval | MISSING | New UI section/API in status screen (§8.4) |
| 13 | Live service tracking | EXISTING | Fix `en_route` stage; optionally add SSE for `service_request.*` alongside 4s poll |
| 14 | Service history | EXISTING | `OrderHistoryScreen` `/customer/requests` — add reference codes + quotation totals |
| 15 | Cancellation & rescheduling | PARTIAL | Send cancel reason to API; add customer-initiated reschedule endpoint/UI |
| 16 | Completion confirmation | PARTIAL | Completion summary with actual amount vs quotation; “rate pro” handoff |
| 17 | Reviews & ratings | PARTIAL | Replace in-memory `_customReviews` with `POST /requests/{id}/review` + GET on profile |
| 18 | Complaint & dispute | MISSING | `POST /requests/{id}/support` mirroring orders support; wire placeholder modal |

**Score: 7 EXISTING · 7 PARTIAL · 4 MISSING.**  
Localization: add `core/l10n/services_strings.dart` mirroring `healthcare_strings.dart` (EN/OR); Odia font via `AbashyakaTypography.odiaScript`.  
Navigation: keep `Navigator.push` (no GoRouter migration in this phase).

---

## 10. Proposed API Inventory

### Customer
- `GET /services/categories` (or enriched `GET /categories?depth=service_trades`)
- `GET /businesses?service_category_slug=&available_now=&radius_m=` (existing + filters)
- `GET /businesses/{id}/services` (existing; + pricing model fields)
- `GET /businesses/{id}/services/{serviceId}` (new detail)
- `POST /businesses/{id}/requests` (existing; + address object, media URLs, urgency)
- `GET /requests/{id}`, `GET /customer/requests` (existing)
- `POST /requests/{id}/cancel` (existing; + reason), `POST /requests/{id}/reschedule` (new)
- `GET /requests/{id}/quotations`, `POST /requests/{id}/quotations/{qid}/approve|reject` (new)
- `POST /requests/{id}/review`, `GET /businesses/{id}/reviews` (new)
- `POST /requests/{id}/support` (new)

### Merchant
- `GET/POST/PATCH/DELETE /merchant/services` (**document in OpenAPI** — already implemented)
- `GET /merchant/requests`, `PATCH /merchant/requests/{id}/status` (existing; fix event writes)
- `PATCH /merchant/businesses/{bizId}/requests/{id}/reschedule` (existing)
- `POST /requests/{id}/quotations`, `PATCH /quotations/{id}`, `POST /quotations/{id}/submit` (new)
- `POST /requests/{id}/technicians/{techId}/assign` (new, agencies)
- `POST /requests/{id}/completion-evidence` (new, media)
- Availability/slots/exceptions/coverage (existing)

### Admin
- `GET/POST/PATCH /admin/services/categories` (new master CRUD)
- `GET /admin/services/overview` (KPIs), `GET /admin/services/professionals`, `GET /admin/services/businesses`
- `GET /admin/services/verification-queue`, verify/approve/reject (reuse business verify)
- `GET /admin/services/quotations`, `GET /admin/services/jobs`, `GET /admin/services/complaints`
- `GET /admin/services/reviews` (moderate), `GET /admin/audit-logs?domain=services`

### Contract hygiene (must-fix)
- Reconcile OpenAPI `/service-requests*` vs live `/requests*`; remove or implement documented `accept|decline` routes; add `/merchant/services`; add quotation paths; keep healthcare block untouched.

---

## 11. Merchant Mobile & Web Screen Inventory

| Capability | Android (`apps/mobile`) | Web (`apps/merchant-web`) | Gap |
|---|---|---|---|
| Professional dashboard | `merchant_workspace_screen.dart` stats + recent requests | `overview` tab | Add pending quotations KPI (image `6`) |
| Service catalog & pricing | `merchant_catalog_screen.dart` services CRUD | `CatalogManager.tsx` | Pricing model fields (095) |
| Incoming requests accept/reject | Workspace requests tab | `RequestsManager.tsx` | Event write fix (backend) |
| Appointment scheduling | Reschedule sheet + `merchant_availability_screen.dart` | `AppointmentAvailability.tsx` | OK |
| Availability & hours | `merchant_hours_coverage_screen.dart` | `HoursCoverageManager.tsx` | OK |
| Coverage area | Embedded radius | Same | OK |
| **Create/revise quotation** | **MISSING** | **MISSING** | Net-new both platforms (Task 8 parity from day one) |
| Technician assignment | **MISSING** | **MISSING** | Agency only (098) |
| Job status + completion evidence | Start/Complete exist | Status exists | Add photo evidence upload |
| Completed history / reviews / complaints | Partial (history via customer? merchant list) | Partial | New views |
| Profile & verification | Registration + KYC flows | Store profile | Add skills/languages/photo |

States required on every API screen: loading, empty, error+retry, refresh, business-switch (Web).

---

## 12. Admin Portal Design (Task 9)

New section **“Local Services”** in `AdminSidebar.tsx` / `AdminPortalClient.tsx` (mirror Healthcare tab pattern):

| Admin menu | Purpose | Backend basis |
|---|---|---|
| Services Overview | Requests, appointments, completed jobs KPIs + category bar chart (Proposed Admin dashboard image) | aggregates |
| Service Category Master | Dynamic categories/subcategories CRUD | 093 |
| Professional Registry | Individual providers | `professional_profiles` + businesses |
| Service Business Registry | Shops/workshops/agencies | `businesses.enterprise_type` |
| Verification Queue | Identity, skills, licences | verify endpoints + KYC docs |
| Service Catalog | Review listings | `/merchant/services` admin read |
| Coverage Management | Locality + radius | `047` + coverage |
| Appointments | Monitor bookings | availability/requests |
| Quotations | Monitor lifecycle | 097 |
| Active Service Jobs | Operational tracking | live statuses |
| Complaints & Disputes | Customer support | `reports` |
| Reviews & Ratings | Moderation | 099 |
| Compliance Monitoring | Licences/verification | `compliance_licences` |
| Audit Trail | Sensitive changes | `audit_logs` |

Reuse maker-checker; prevent self-approval of own professional credentials.

---

## 13. Security & Compliance Requirements (Task 12)

| Control | Implementation basis |
|---|---|
| Professional identity & business ownership | `business_members` + `authorizeMerchantBusiness` |
| Cross-business / cross-customer denial | existing request scoping + new quotation/review/support handlers must re-check |
| Technician assignment authorization | only agency owner/manager; audit event |
| Duplicate request protection | idempotency key or unique active request per customer+service+slot window |
| Concurrent appointment reservation | existing `FOR UPDATE` + capacity CHECK |
| Schedule conflicts | slot window validation + healthcare-style advisory lock for multi-tech |
| Coverage validation | PostGIS `ST_DWithin` before accept |
| Quotation version integrity | status machine + immutable approved snapshot; `updated_at` compare |
| Customer approval enforcement | approve only by `customer_user_id` of request; single-use |
| Private photo access | MinIO keys; authorize on GET by participant/admin; no public listing |
| Secure upload | existing MIME/size limits on `/media/upload` |
| Review manipulation | one review per completed request; no self-review; server-side rating only |
| Notification recipient auth | `authorizeNotificationScope`; lock-screen: no phone, full address, photos, OTPs |
| Synthetic QA isolation | reuse QA fixtures; no production identities |
| Audit trail | `audit_logs` + `service_request_events` + quotation status events |
| Regulated trades | category `verification_required` gates “verified” badge; never mark unverified as verified |
| Financial isolation | no payment intents on requests/quotations; 7 gates stay `f`; direct-pay disclosure only |

---

## 14. Potential Conflicts with Existing Modules

1. **Taxonomy 18 vs 24:** prompt’s 24 categories must be children of `services`, not new top-level slugs — else breaks V2.0 docs, Flutter defaults, and admin UI controls.
2. **OpenAPI drift** on request paths and phantom accept/decline routes — fix before client generation or external consumers.
3. **`en_route` dead stage** in Flutter tracker vs DB statuses.
4. **Paise vs rupees:** `services.indicative_price_*` NUMERIC vs platform/healthcare `*_minor` — dual-read strategy required if Task 3 paise rule enforced.
5. **Status CHECK expansion** must stay backward compatible with healthcare additions in 092 and commerce-adjacent history.
6. **Events gap:** merchant transitions without `service_request_events` undermine dispute/audit expectations.
7. **Reviews:** current UI implies persistence that does not exist — shipping quotation UI without review API would repeat the gap.
8. **Home rail routing:** Home services rail opens `BusinessDetailScreen`, not `ServiceProScreen` (`home_screen.dart:383-389`) — inconsistent entry.
9. **Notification policy:** adding FCM for every operational step would violate commerce/healthcare “SSE for intermediate steps” policy — adopt image `11` matrix strictly.
10. **No fifth role:** professionals stay Merchant-capability users (prompt Task 2).

---

## 15. Implementation Stages 8B.1 – 8B.12

| Stage | Scope | Gate / Deliverable |
|---|---|---|
| **8B.1** | Founder decisions closed (§18); branch push of baseline; this audit accepted | Signed decision list |
| **8B.2** | Additive migrations 093–095 (category master, professional fields, pricing models) + seeds for 24 trades | QA DB apply + constraint tests |
| **8B.3** | Backend: category master admin CRUD, enriched public category/service responses, OpenAPI hygiene | Go tests + contract check |
| **8B.4** | Migrations 096 (lifecycle, reference codes, media, address) + transition map expansion + event-write fix | Concurrency/negative tests |
| **8B.5** | Quotation engine 097 + APIs + security tests | Quote lifecycle suite PASS |
| **8B.6** | Customer Mobile: services hub, service detail, address + photo, pre-submit review | Widget tests + analyzer |
| **8B.7** | Customer Mobile: quotation UI, tracking fixes, cancel/reschedule, completion, reviews, disputes | Screen tests |
| **8B.8** | Merchant Android + Web: quotations, evidence, technicians (098 if in scope), dashboard KPIs | Parity checklist both platforms |
| **8B.9** | Admin Web: 14-menu Local Services section + dashboard | Admin typecheck/build + UI evidence |
| **8B.10** | Notifications: FCM matrix (image `11`) + SSE events for quotations/requests; privacy tests | Notification policy tests |
| **8B.11** | Localization EN/OR for new/changed service strings; regression of healthcare/commerce flows | `flutter test` full suite |
| **8B.12** | E2E acceptance (§16), multi-emulator QA, migration apply policy, phase report | Phase 8B acceptance document |

Each stage stops at its gate; no automatic skip-ahead (AGENTS.md phase rules).

---

## 16. Regression & End-to-End Test Plan

### Automated regression (every stage touching code)
- Go: `go test ./...` (full suite)
- Flutter: `flutter test` (baseline 213 at 8A.1 — expect growth; no removals)
- Merchant Web / Admin Web: typecheck + `next build` + existing Playwright specs
- OpenAPI: lint/contract diff
- Focused new tests: quotation state machine, transition map, reference code uniqueness, category master RBAC, review one-per-request, photo ACL denial, cancel reason persistence

### Synthetic QA scenarios (Task 13)
1. Electrician fixed-price appointment  
2. Plumber urgent service request  
3. AC repair inspection → quotation  
4. Carpenter custom quotation + revision after scope change  
5. Beauty salon location appointment  
6. Multi-technician agency assignment  
7. Customer quotation rejection → revised version  
8. Cancellation and rescheduling  
9. Concurrent last-slot booking (expect one success)  
10. Completion + customer review  
11. Cross-business and cross-customer authorization denial  
12. Financial isolation (zero `payment_intents` for service flows; gates remain `f×7`)

### Surfaces per scenario (mobile-first acceptance)
Customer Android (`Pixel_8` / `emulator-5560` per AGENTS.md mapping — **re-verify serials at runtime**), Merchant Android (`Pixel_8_Merchant_QA`), Rider only if delivery-adjacent (not required for pure services), Merchant Web, Admin Web, PostgreSQL reconciliation for request/quotation rows.

No separate QA APK or new Cloudflare routes (prompt Task 13).

---

## 17. Estimated Development Effort

| Stage cluster | Rough effort (engineer-days) |
|---|---|
| 8B.1–8B.3 decisions, migrations, category APIs | 4–6 |
| 8B.4–8B.5 lifecycle + quotation engine | 8–12 |
| 8B.6–8B.7 Customer Mobile (12 screens touched) | 10–14 |
| 8B.8 Merchant Mobile + Web parity | 8–10 |
| 8B.9 Admin section | 5–7 |
| 8B.10–8B.11 notifications + localization + regression | 4–6 |
| 8B.12 E2E + acceptance | 4–6 |
| **Total** | **~43–61 engineer-days** (single-stream; parallelization possible across backend/admin after 8B.5) |

---

## 18. Required Founder Decisions (Before 8B.2)

| # | Decision | Recommendation |
|---|---|---|
| 1 | Category model: 24 trades as admin-managed **children of `services`** vs new top-level categories | **Children of `services`** (preserves V2.0) |
| 2 | Pricing unit: stay NUMERIC rupees vs adopt integer paise on `services` | Dual-field `price_minor` additive; display layer converts; migrate fully only if CA/founder requires |
| 3 | Quotation engine scope: full versioning in 8B vs MVP (single revision) | **Full versioning in 8B.5** — prompt requires supersede/snapshot |
| 4 | Lifecycle: adopt all 16 prompt states vs phased subset | Adopt all in 096; map UI stages incrementally |
| 5 | Customer-initiated reschedule in scope? | **Yes** (prompt Task 7 item 15) |
| 6 | FCM matrix (image `11`) approved as-is? | **Yes** — intermediate steps SSE-only |
| 7 | Technician/agency tables (098) in 8B or defer? | Include if agency scenario (QA #6) is must-have for 8B acceptance |
| 8 | Home services rail → ServicePro vs BusinessDetail | Switch to `ServiceProScreen` when `shouldOpenServiceProfile` |
| 9 | Branch push / remote for `abashyaka-dev-10-services` | Push after 8B.1 sign-off |
| 10 | LocalServices/ folder | Keep untracked or move under `docs/design/` — not shipped as app assets |

---

## Appendix A — Reference Image → Implementation Map

| Image | Implementation target |
|---|---|
| `01-Local-service-categories` | Task 1 category master + services hub grid |
| `2-Types-of-service-providers` | Task 2 `provider_type` + registration copy |
| `3-Five-service-booking-models` | §7.1 conditional lifecycle + pricing models |
| `4-…screen-1` Local Services Home | Stage 8B.6 hub |
| `4-…screen-2` Professional Profile | Extend `ServiceProScreen` |
| `4-…screen-3` Book a Service | Address + datetime + photos + direct-pay notice |
| `4-…screen-4` Tracking + Quotation | Status screen quotation section |
| `5-Service-request-lifecycle` | §7.2 state diagram |
| `6-Merchant-and-Professional-Workspace` | Merchant dashboard KPIs + manage list |
| `7-Quotation-management-engine` | §8 engine + line items UI |
| `8-Admin Portal` | §12 14 menus |
| `9. Backend architecture` | §3 reuse map |
| `10. Nearby professional selection` | Matching filters + customer choice |
| `11. FCM notification policy` | Task 10 matrix |
| `12. Payment and revenue model` | Task 11 direct-pay only |
| `Merchant capabilities.png` | §11 parity matrix |
| `Proposed Admin dashboard.png` | Admin overview KPIs + category chart |
| `reuse existing capabilities.png` | §3 component list + healthcare separation note |

## Appendix B — Evidence Index (key paths)

- Prompt: `LocalServices/Local_Services_implementation_prompt.md`
- 8A baseline: `docs/phases/phase-8a/PHASE8A_FINAL_ACCEPTANCE.md`, `PHASE8A_HEALTHCARE_ARCHITECTURE_AUDIT.md`
- Financial gates: `docs/phases/LIVE_FINANCIAL_GATES_GUIDE.md`
- Notification policy: `docs/phases/phase-7b1/BRANDING_NOTIFICATION_RIDER_AUDIT.md`
- Request engine: `backend/cmd/api/main.go` (`:1388-1391`, `:2184-2296`, `:3404-3449`)
- Schema: `backend/migrations/001_core_schema.sql`, `007`, `011`, `012`, `054`, `092`
- Flutter screens: `apps/mobile/lib/core/screens/service_*.dart`, `booking_scheduler_screen.dart`
- Design system: `docs/design/ABASHYAKA_MOBILE_AGENT_GUIDE.md`, `ABASHYAKA_CATEGORY_TAXONOMY_V2.0.md`

---

**End of audit.**  
**Approval:** Founder approved all §18 recommendations on 7 December 2026 (8B.1 closed).  
**Next:** stage **8B.2** — additive migrations `093`–`095` + 24-trade seed, isolated QA apply policy still in force. Shared development/production databases remain untouched until a separate approved migration run.
