# ABASHYAKA — PHASE 8C.6 Explore & Nearby Differentiation

**Date:** 10 December 2026
**Branch:** `abashyaka-dev-11-experience`
**Predecessor:** Stage 8C.5 (`PHASE8C_5_RECOMMENDATIONS.md`)
**Status:** **COMPLETE (backend + Flutter + on-device light/dark verified) — production NOT modified**

---

## Scope delivered (Task 6 of the Phase 8C prompt)

Destinations now differentiate instead of duplicating:

- **Home** — personalized marketplace (8C.4/8C.5, unchanged).
- **Explore** — new businesses, trending content, collections, live offers, category discovery.
- **Nearby** — location-based businesses, professionals (existing Services layer), and **consultation locations** (new Doctors layer) on the map.

### 1. Migration 105 (`backend/migrations/105_experience_collections.sql`, dev-applied only)

- `experience_collections` — admin-curated rows (title/subtitle/category filter slug/city/sort/image/active). Items are **resolved at read time** against currently eligible businesses, so a collection can never leak stale/ineligible listings; zero-count collections are omitted from the feed.
- Seeds: Food & Dining (`food`), Daily Grocery (`grocery`), Home Services (`services`), Health & Care (`doctors`). Admin CRUD arrives with Stage 8C.9.

### 2. `GET /api/v1/experience/explore` (`backend/cmd/api/experience_explore.go`)

Public, aggregate (non-personalized) feed mirroring the Home parameter validation:

| Section | Source | Eligibility |
|---|---|---|
| `trending` | 7-day engagement aggregate (same query + `resolveTrendItem` as Home) | resolved items re-validated |
| `new_businesses` | approved businesses created within 60 days | approved, non-synthetic, city/locality |
| `offers` | published offers inside their window | approved businesses, city/locality |
| `collections` | curated rows; items via top-level slug expansion (mirrors discovery) | count + items resolved live; empty omitted |

`experienceCatalogItem` gained an additive `business_locality` field.

### 3. `GET /api/v1/nearby/doctors` (`backend/internal/discovery/nearby_doctors.go`)

Consultation layer for Nearby: verified + publicly approved, non-suspended doctors at **approved, active** consultation locations hosted at approved businesses with coordinates, ordered by real PostGIS distance (`distance_m`). Coordinates/addresses come from the public premises business only — no doctor residence exists in these tables or is exposed. Fee surfaces only when > 0. Same coordinate/radius validation contract as `/nearby`.

### 4. Flutter — Explore (`explore_screen.dart`, `home_feed_provider.dart`, `categories_screen.dart`)

- `CategoryDirectory` gained an optional `header` slot rendered inside its existing scroll view (pull-to-refresh unaffected).
- Explore passes its feed header when the category search query is empty: **Collections** rail (tap → scoped `SearchResultsScreen`), **Trending near you**, **New businesses**, **Live offers** (tap → business offers tab). Empty sections are hidden entirely; loading uses palette-safe skeletons; errors degrade to a compact retry card above the grid. Item tap routing mirrors Home (doctor → profile, product → catalog detail, else business detail).
- New `exploreFeedProvider` (family by city, watches locality) keeps Explore state isolated from Home per the existing design note.

### 5. Flutter — Nearby doctors layer (`nearby_map_screen.dart`)

- New **Doctors** master filter (filter chip bar + embedded drawer `Place type`): loads consultation locations alongside businesses on every location/radius load and adapts them into lightweight `Business` shims (`doctor:<id>:<businessId>`, category `doctors`, specialization + fee in the subtitle line) so markers, radar canvas, results list, and bottom card reuse existing paths. Marker hue red for doctors; category carousel hidden in this layer; honest empty state (“No verified doctors found within N km.”).
- Card CTA reads **“View doctor”** and tap routing intercepts the shim id → `DoctorProfileScreen`. Distance text comes from the server’s real `distance_m`; nothing is fabricated. Professionals remain the existing Services layer with Book Service CTAs (8B) — unchanged.

### 6. Contract

`api/openapi.yaml` (CRLF preserved, 312 paths): `/experience/explore`, `/nearby/doctors`.

## Tests executed (10 December 2026)

| Check | Result |
|---|---|
| `TestExperienceExplore` (trending seed, 60-day window incl. old-business exclusion, live vs expired offers, collection slug-expansion items, empty collection omitted, locality-without-city 400) | **PASS** |
| `TestNearbyDoctors` (eligible doctor with real distance + fee; unverified/pending/other-city excluded; radius flip; bad coords/radius 400) | **PASS** |
| Regressions `TestExperienceHome`, `TestRecommendationsEngine`, `TestUniversalSearch` | **PASS** |
| Full Go suite | **4 pre-existing HEAD failures + 1 flaky auth concurrency test** (`TestConcurrentOTPRequestsEnforcePersistentPhoneLimit` passes isolated ×2; untouched by this stage) |
| Flutter targeted suites (explore feed, nearby map incl. new Doctors-layer test, categories directory, home) | **16/16 PASS**; analyze clean on touched files |
| Live dev API (public URL, exact device params) | explore: new=6, offers=1, collections Food 2 / Grocery 2 / Home Services 3 (Health & Care honestly omitted — 0 eligible); doctors: 1 row at 2778 m with fee |

## Device verification

APK `3db1c14d…8967` installed on `emulator-5554` (Pixel_8), `emulator-5556` (Merchant_QA), `emulator-5558` (Rider_QA) — Success ×3.

- **Explore (5554, light):** Collections rail (Food & Dining · 2 places, Daily Grocery · 2 places, Home Services), New businesses rail (Demo Fashion, Demo Pharmacy…), Live offers rail (20% OFF badge, “Demo Winter Sale”, business name, ends date). Trending rail honestly absent (no dev engagement events in 7 days).
- **Nearby doctors (5554, light):** Explore → Map → Filters → Place type **Doctors** → Apply: count “1 place · 5 km”; list card “Dr.Dipesh Mohaptra — Cardiologist · ₹500 consultation · 2.8 km · Chhatia” with **View doctor** CTA; tap opens the real doctor profile (rating, experience, clinic location + fee).
- **Dark mode (5554):** Explore collections and doctors list both readable on dark surfaces (palette tokens only). Night mode restored after capture.
- Evidence: `docs/phases/phase-8c/screenshots/8c6-*.png` (7 captures).

**Debugging note (honest):** during on-device verification the Explore header intermittently appeared empty on first captures. Nginx logs proved full 200 payloads were delivered; a temporary debug build confirmed parsed counts (collections 3 / new 6 / offers 1) with sections rendering. Root cause was cold-fetch latency through the tunnel exceeding capture waits on some launches, not a code defect — the final clean build renders all sections (verified above) and widget tests cover the logic with mocked feeds. All debug instrumentation was removed before the final build; analyze is clean.

## Decisions / assumptions

- **Collections resolve at read time** (no materialized membership) — eligibility can never go stale; admin curation UI is deferred to 8C.9 by design.
- **Doctors layer reuses the Business shim pattern** instead of a parallel card/marker system — smallest complete slice, consistent distances/CTAs, doctor taps intercepted to the existing profile screen.
- **Professionals layer unchanged** — the existing Services master filter + 8B pro cards already differentiate trades; renaming it would break tested UI for no functional gain.
- Dev-only seed: one live published offer (“Demo Winter Sale”, 20%) on the Demo Fashion business so the offers rail is demonstrable; trending is intentionally left empty (no fabricated engagement).

## Known limitations / risks

- Migration 105 applied to **development DB only** (backup: `/tmp/opencode/8c6-backup/abashyaka-pre-8c6.dump`); production promotion pending separate approval.
- Collection slug expansion is duplicated locally in `experience_explore.go` (discovery helper is unexported) — must be updated together if the taxonomy changes (noted in code).
- Cosmetic: the floating bottom preview card can lag selection sync immediately after applying the Doctors filter when the doctors fetch lands just after apply (observed once; list/markers correct).
- Doctor display name in dev seed data (“Dr.Dipesh Mohaptra”) is source-data formatting, not a client bug.

## Recommended next task

**Stage 8C.7** — Favorites, recently viewed & follows across entity types (typed saved items for products/businesses/doctors/professionals/services, followed businesses, clear-history), building on the 8C.1 engagement foundation.
