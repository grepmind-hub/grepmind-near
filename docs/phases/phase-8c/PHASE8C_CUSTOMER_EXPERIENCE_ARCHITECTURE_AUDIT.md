# ABASHYAKA — PHASE 8C CUSTOMER EXPERIENCE ARCHITECTURE AUDIT

**Date:** 11 December 2026
**Branch:** `abashyaka-dev-11-experience` (from `abashyaka-dev-10-services` @ `77faf06`)
**Status:** **AUDIT COMPLETE — awaiting founder approval before any implementation (Task 0 gate)**
**Sources:** `Customer_Experience/implementation-prompt.md` + 15 reference PNGs; current source, migrations, and running dev DB inspected read-only.

---

## 0. Baseline verification (Task 0, first paragraph)

| Item | State |
|---|---|
| Branch | `abashyaka-dev-11-experience` @ `77faf06` (Phase 8B complete commit) — matches prompt expectation |
| Phase 8A/8B reports | Read (`docs/phases/phase-8b/*.md`); 8B.12 verdict **PARTIAL** (authenticated live smoke outstanding — carried into §17) |
| Migrations | 001–100 additive chain; 093–100 applied to **development** DB in 8B.12; production untouched |
| Deployed versions | `abashyaka-api/merchant/admin` rebuilt 11 Dec 2026 from `deploy/abashyaka/compose.yaml`; all healthy |
| Authoritative APK | Development-flavor build `ee08f197…55eb5` (motion pack) + `3dab8217…a872` (dark-fix) installed on all 3 role emulators |
| 4 pre-existing Go failures | `TestLocalRetailPickup`, `TestOwnershipAndTenantRoutes`, `TestPlatformCheckoutPartnerSelectionIdempotencyAndStockRestoration`, `TestPlatformFulfillmentIsolationTransitionsRejectionAndNotifications` — unchanged since baseline |

No source was changed, no database mutated, and no APK rebuilt during this audit, per the prompt's Restrictions.

## 1. Existing functionality inventory

### Backend (Go modular monolith, `backend/cmd/api` + `internal/*`)

| Capability | Exists? | Evidence |
|---|---|---|
| Business search w/ distance, category, open-now, availability filters | ✅ strong | `SearchBusinesses` (`internal/discovery/service.go:299`) — PostGIS `ST_DWithin`, category expansion (`category_filter.go:49`), `available_now` via professional profiles |
| Locality-scoped listing search (shops/products/services) | ✅ | `SearchLocalListings` + unified SQL (`local_listings.go:17`) with eligibility CTE (`discoverability`), offset pagination (24/page) |
| Catalog new-arrivals feed (products + services UNION) | ✅ | `ListNewCatalogItems` (`service.go:894`); services branch now prefers `s.image_url` (8B.12 fix) |
| Home UI configuration (sections/categories/slides, draft→publish, revisioned) | ✅ strong | `app_home.go` + migration 052 (`app_home_configuration` singleton, draft/published/previous) |
| Favorites (businesses only) | ⚠️ partial | `ListFavorites`/`ToggleFavorite` (`service.go:1135/1218`); table `favorites` (user,business) — **no product/doctor/service entities, 0 rows in dev** |
| Listing view analytics | ⚠️ partial | `merchant_view_events` (migration 016) + `POST /analytics/businesses/{id}/views` — merchant-facing only; visitor-fingerprint hashed; **no customer engagement events** (search/view/favorite/recommendation-select) |
| Customer preferences | ⚠️ partial | `users.preferred_language` + `notification_preferences` JSONB on `PATCH /me` (`main.go:1854`) — no favorite categories, follow lists, marketing prefs, personalization opt-out |
| Search relevance | ❌ basic | `ILIKE '%q%'` substring on name/description (`service.go:366`, `local_listings.go`); no FTS, no `pg_trgm`, no synonyms, no autocomplete endpoint |
| FTS/trigram indexes | ❌ absent | Dev DB extensions: only `pgcrypto/plpgsql/postgis`. One existing FTS GIN index: `platform_catalog_products_name_idx` (`simple` config, platform catalog only) |
| Notifications | ✅ strong | `internal/notifications` hub (SSE + persistence + dedup), FCM HTTP v1, audited service matrix (8B.10); transactional vs marketing separation exists conceptually via `SendFCM` flags |
| Orders/appointments history APIs | ✅ | customer orders, healthcare appointments (`appointment_history_screen`), service requests (`/customer/requests`) — siloed per vertical, no unified activity API |

### Flutter (customer surfaces)

| Screen | Exists? | Notes |
|---|---|---|
| Home (`home_screen.dart`, 1,788 lines) | ✅ strong | Server-configured sections (`slides/doctors/offers/new/open/services`), dedup across rails, peek-hero cards, shimmer skeletons (Motion Pack 1) |
| Explore (`explore_screen.dart`, 129 lines) | ⚠️ thin | Search field + Categories/Map segmented toggle; Map embeds `NearbyMapScreen` |
| Nearby (`nearby_map_screen.dart`, 2,059 lines) | ✅ strong | Radar canvas, rings+sweep, synchronized list, hard filters |
| Search results (`search_results_screen.dart`, 809) + listing search (`local_listing_search_screen.dart`, 493) | ⚠️ duplicated | Two search experiences; **no debounce timer, no autocomplete, no recent/trending, no stale-request cancellation** (verified: no `Timer`/debounce in either file) |
| Saved (`saved_screen.dart`, 882) | ⚠️ businesses only | Backed by favorites API; no products/doctors/services entities |
| Profile (`profile_screen.dart`, 1,978) | ✅ | Language preference editor exists (`preferred_language`); no personalization/privacy section |
| Category taxonomy | ✅ | 18 top-level (V2.0) + 24 service trades (8B); category rail is server-configured |
| Localization | ⚠️ manual maps | `healthcare_strings.dart` + `service_strings.dart` (8B.11); EN/OR; **no Romanized-Odia search aliases anywhere** |
| Theme/animation | ✅ | `context.abashyaka` palette (light/dark tokens), shimmer package, SkeletonLoader, staggered entrances, reduced-motion respected in new widgets |

## 2. Existing API and UI parity (vs. prompt's proposed inventory)

| Proposed API (reference image) | Equivalent today | Gap |
|---|---|---|
| `GET /experience/home` | `/app-ui/home` (config) + `/catalog/new-arrivals` + `/businesses` + `/offers` (4 calls, client-composed) | No single personalized feed; sections are identity-based, not user-based |
| `GET /search` | `/businesses` + `/discovery/search` (two partial implementations) | No unified cross-entity search; no doctors/services in one response |
| `GET /search/suggestions` | — | **Missing** (autocomplete) |
| `GET /search/trending` | — | **Missing** |
| `GET /experience/recommendations` | — | **Missing** |
| `GET /experience/collections` | — | **Missing** (no collections concept; home sections are fixed keys) |
| `GET/PATCH /customer/preferences` | `PATCH /me` (language + notification prefs only) | Missing: favorite categories, marketing prefs, opt-out, followed businesses |
| `GET /customer/recently-viewed` | — | **Missing** entirely |
| `GET /customer/activity` | — (per-vertical lists) | Missing unified activity |
| `GET /customer/buy-again`, `/book-again` | — | **Missing** |
| `POST /experience/events` | — (merchant view analytics only) | **Missing** customer engagement events |
| `/admin/experience/*` | Admin App-UI home manager exists (`app_home.go`, banner-images) | Partial: no search/recommendation/feed-targeting management |

**Parity summary:** discovery primitives are strong (PostGIS, eligibility-gated listing SQL, server-configured home); everything *personalized* (preferences beyond language, engagement events, recommendations, unified search, recently-viewed, follow) is net-new. Roughly **45%** of the 8C surface exists in reusable form.

## 3. Reusable components

- **Home configuration engine** (`app_home.go` + migration 052): draft→publish with revision history, per-section visibility/limit/hide-empty, categories, slides with destinations — extend the section key set rather than replacing; the proposed "Home Feed Manager" is largely this, plus locality targeting + scheduling.
- **Eligibility-gated listing SQL** (`local_listings.go`): the `discoverability` CTE (approved/synthetic/locality/coverage) is exactly the mandatory-filter pattern universal search needs; reuse the shape.
- **Discovery search** (`SearchBusinesses`): distance/category/open-now/availability filters + `businessCategorySlugs` expansion — extend with trade slugs (done in 8B.12 for services).
- **Catalog union feed** (`ListNewCatalogItems`): products+services UNION with `published_at` ordering — the seed of unified results + trending.
- **Merchant view analytics** (`merchant_view_events`, fingerprint-hashed): pattern for privacy-safe engagement counting; extend to customer events with the Task 12 rules.
- **Notification hub** (`internal/notifications`): SSE + persistence + FCM + dedup + recipient scoping (`authorizeNotificationScope`) — 8B.10 matrix is the policy template for quiet hours/frequency caps.
- **Flutter**: `SkeletonLoader` (shimmer), `_StaggeredEntrance`/`_PressScale` (Motion Pack 1), `PremiumNetworkImage` (cached), `context.abashyaka` palette, `homeFeedProvider` client composition.

## 4. Required additive database changes (proposed, none applied)

| Migration (proposed) | Change | Why |
|---|---|---|
| `101_search_foundation.sql` | `CREATE EXTENSION pg_trgm`; GIN trigram indexes on `businesses(name,description)`, `products(name)`, `services(name)`; generated `search_tsv` (simple config) on the same tables + GIN indexes | Query-plan-first: `ILIKE` seq-scans today; trigram gives typo tolerance without ES |
| `102_search_aliases.sql` | `search_aliases(term, locale, canonical, weight, is_active)` admin-managed | EN/OR/Romanized synonyms (Task 3) without code deploys |
| `103_customer_preferences.sql` | `customer_preferences(user_id PK, favorite_categories text[], personalization_opt_out bool, marketing_opt_in bool, quiet_hours jsonb, updated_at)` (extends existing `users` JSONB prefs — separate table avoids overloading `/me`) | Task 1 |
| `104_engagement_events.sql` | `customer_engagement_events(id, user_id, event_type, entity_type, entity_id, locality_id, created_at)` + retention index; **healthcare entity types excluded from ad targeting by construction** (no inference columns) | Task 1/12; configurable retention via cleanup job |
| `105_recently_viewed.sql` | `customer_recent_views(user_id, entity_type, entity_id, viewed_at, PK(user,entity))` upsert-on-view | Task 7 |
| `106_followed_businesses.sql` | `customer_follows(user_id, business_id, PK)` — distinct from favorites (updates vs saves) | Task 7/10 |
| `107_home_feed_sections.sql` | Extend `app_home_configuration` published JSON with new section keys + `personalization` block (weights, locality targeting, schedules); no schema change needed if kept JSONB | Task 4/9 |
| `108_search_recents_trending.sql` | `customer_search_recents(user_id, term_normalized, last_searched_at)` + materialized trending view/query over events | Task 2 |

All additive; each stage re-audits before apply (the 8B.12 lesson: fixture schema must mirror real columns — the `service_category_slug` incident).

## 5. Search architecture (proposed)

Single orchestrated endpoint `GET /api/v1/search` (new) that **fans out internally** to the existing per-vertical queries (businesses via `SearchBusinesses` logic, listings via `localListingSQL`, doctors via healthcare discovery, services via `ListServices`/new-arrivals shape) and merges into grouped sections (Shops / Products / Services / Doctors) — matching the reference mock exactly. Ranking: exact-name match > prefix > trigram similarity > substring, then distance. Filters: `type, category, city, locality, lat/lng+radius, open_now, available_now, verified_only`. Pagination: cursor (`id`+score) for grouped merge stability.

- **Autocomplete** `GET /search/suggestions?q=`: trigram prefix matches over names + alias expansion + recent searches for the user; target p95 < 200ms (LIMIT 8, indexes above).
- **Typo tolerance**: `pg_trgm` similarity (`word_similarity`) with threshold tuning via tests; verified with synthetic fixtures ("Plumer"→Plumber per the reference image's expectations table).
- **Multilingual (Task 3)**: Unicode NFC normalization in Go; alias table (admin-managed) expands query terms before matching — `daktar→doctor`, `aushadha→pharmacy/medicines`, Odia script terms and common Romanized forms; **no English stemming for Odia** (simple config + aliases, as the reference mandates). Validation fixtures: EN/OR/Romanized queries against seeded trades must return the same canonical entities.
- **Eligibility first**: every branch applies the same gates as today (`approved`, non-synthetic unless QA, locality coverage, published/active) — search never widens visibility.
- **Client**: single `UniversalSearchScreen` replaces both search screens' entry points (old screens kept reachable until parity proven); 250–350ms debounce, stale-request cancellation via Dio CancelToken, recent searches (local + server-synced), trending chips, empty-state suggestions ("Did you mean…", nearby categories).

## 6. Recommendation architecture (proposed)

Deterministic scorer in a new `internal/experience` package (per the backend-architecture reference: dedicated module inside the monolith; Flutter + future Web both call the same API):

```
score = w_pref·prefMatch + w_dist·distanceScore + w_pop·localPopularity
      + w_hist·interactionAffinity + w_rev·reviewQuality
```
Weights live in `recommendation_settings` (admin-editable, §9) with sane cold-start defaults (popularity + distance + availability only). **Hard eligibility gates run before scoring** (approved, synthetic-excluded, locality/coverage, published/active, category-permitted). Sponsored placements (existing `advertisements`/slides with `sponsored` flag) are returned in a separate `sponsored` array — never blended into organic scores (Task 5 requirement). Healthcare: neutral discovery only (specialization/availability), never inferred-condition targeting.

Endpoints: `GET /experience/recommendations?city=&locality=&limit=` (works anonymous with cold-start weights), `GET /experience/home` (sections composed server-side using the same scorer + existing `app_home_configuration`).

## 7. Personalized home architecture (proposed)

Extend — don't replace. `home_screen.dart` already renders server-ordered sections; 8C adds section keys (`recommended`, `trending`, `buy_again`, `book_again`, `recently_viewed`, `collections`) to `homeSections` and teaches the client to render them from the new `/experience/home` payload (falling back to today's four feeds when personalization is off/anonymous). Admin controls reuse `app_home_configuration` (draft→publish already exists) extended with per-section `locality_ids`, schedule windows, and a `personalization` block; opt-out (`customer_preferences.personalization_opt_out`) forces the anonymous composition. Dedup-across-sections carries over from today's client logic (now ideally server-side in `/experience/home`).

## 8. Customer engagement architecture (proposed)

`POST /experience/events` (validated taxonomy: `search_submitted, listing_viewed, product_viewed, service_viewed, category_selected, favorite_added/removed, recommendation_selected, order_completed, booking_completed` — enum-checked, rate-limited, user-scoped; **healthcare views recorded only as neutral `listing_viewed` with entity_type=doctor and excluded from ad-targeting queries**). Retention: configurable `engagement_retention_days` cleanup. Favorites extended to typed entities (`favorites` gains `entity_type/entity_id` alongside legacy business rows — migration adds columns, keeps businessfavorite compatibility). Recently-viewed upserts on detail views. Followed businesses drive Task 10 opt-in notifications with quiet hours + frequency caps enforced server-side in the hub publish path.

## 9. Admin Experience Management (proposed)

New sidebar group in `apps/admin-web` (mirroring Local Services): **Experience Overview** (engagement dashboard per the reference mock — daily actives, searches, success rate; computed from §8 events, aggregate-only, no per-user browsing exposed), **Home Feed Manager** (extends existing App-UI manager), **Banner & Campaign Manager** (existing slides + scheduling/expiry), **Featured Collections** (new CRUD), **Search Management** (alias/synonym CRUD + trending-term curation), **Recommendation Settings** (weight sliders), **Locality Targeting** (per-section), **Offers & Promotions** (existing), **Notification Campaigns** (opt-in sends with caps), **Customer Feedback**, **Engagement Analytics**, **Content Moderation** (reviews/collections approval). Draft→approve→schedule→expiry + audit reuse `app_home_configuration`-style revisioning and maker-checker from compliance flows.

## 10. Proposed API inventory

Adopt the reference inventory verbatim (it maps cleanly): `GET /experience/home`, `GET /search`, `GET /search/suggestions`, `GET /search/trending`, `GET /experience/recommendations`, `GET /experience/collections`, `GET+PATCH /customer/preferences`, `GET /customer/recently-viewed`, `GET /customer/activity`, `GET /customer/buy-again`, `GET /customer/book-again`, `POST /experience/events`, `/admin/experience/*`. All designed for Phase 9A reuse (Task 14): stable DTOs with `entity_type/entity_id`, cursor pagination, `Cache-Control: private` on personalized GETs. Existing routes stay untouched.

## 11. Customer screen inventory

New: `UniversalSearchScreen` (grouped results + autocomplete; replaces both current search entry points), personalized sections on Home (no new screen), `MyActivityScreen` (unified timeline), extended Saved (typed entities + followed), Profile → Privacy & Personalization section (opt-out, clear history), notification preferences. Explore gains trending/collections rails; Nearby gains doctors/professionals layers with honest distance/hours. Every new widget token-based for light **and** dark (the 8B.11/8B.12 dark-mode lessons applied: `context.abashyaka.*` only, verified per screen in both themes).

## 12. Security and privacy requirements

Per-user isolation on every personalized endpoint (ownership from token, never client-supplied IDs); cache keys include user+locality (no cross-account leakage — test required); engagement events enum-validated + rate-limited + size-bounded; search enforces the same visibility/synthetic/coverage gates as discovery; favorites/follows/recently-viewed are account-scoped with clear-history + opt-out honored server-side; healthcare history never feeds ad targeting (enforced by query construction, tested); admin experience endpoints `requireAdmin` + aggregate-only analytics (no per-user browsing exposure); all seven live-money gates stay `f`; no new auth system; no payment changes.

## 13. Performance baseline and targets

**Baseline (measured this audit, dev stack):** categories/businesses/search endpoints respond in tens of ms locally; no p95 instrumentation exists yet — **targets are unproven until measured** (prompt forbids claiming otherwise). Targets adopted from the reference: Home p95 < 500ms, Search p95 < 300ms, Autocomplete p95 < 200ms, warm Home < 1s, cold launch < 3s, search debounce 250–350ms. Plan: add lightweight server timing headers + client frame-time checks during 8C.2/8C.4, measure on `emulator-5554` (Pixel_8 class), report actuals in the 8C.12 acceptance doc.

## 14. Implementation stages 8C.1–8C.12

Adopt the reference stage list: **8C.1** preferences + engagement events · **8C.2** universal search engine · **8C.3** EN/OR/Romanized search · **8C.4** personalized home feed · **8C.5** recommendation engine · **8C.6** Explore/Nearby differentiation · **8C.7** favorites/recently-viewed/follows · **8C.8** Buy Again/Book Again/My Activity · **8C.9** Admin Experience Management · **8C.10** engagement notifications · **8C.11** performance/privacy/accessibility hardening · **8C.12** regression, staging, acceptance. Each stage stops at its gate.

## 15. Test and acceptance plan

Per-stage: Go integration tests against disposable DBs (search fixtures incl. Odia/Romanized queries, eligibility denial, ranking/cold-start, opt-out, cross-account isolation), Flutter widget tests (search debounce/cancel, personalized sections, dark-mode renders), web typecheck/build per stage touching portals. 8C.12: full regression (documenting the 4 pre-existing Go failures separately), three-emulator acceptance on the single consolidated APK, p95 measurements reported honestly, backup/rollback readiness before any staging deployment.

## 16. Required founder decisions

1. **Search scope:** approve pg_trgm + simple-config FTS (no Elasticsearch/AI) — recommended per reference.
2. **Engagement retention:** default retention window (propose 180 days, admin-configurable).
3. **Recommendation weights location:** DB-backed admin settings (recommended) vs env config.
4. **Healthcare boundary:** confirm neutral-discovery-only rule (no condition inference) as a hard product invariant.
5. **Sponsored labeling:** approve separate sponsored slots never blended into organic ranking.
6. **8B.12 closure path:** enable scoped QA OTP on dev stack vs. stand up isolated QA profile (carried from 8B.12).
7. **App name/branch:** `abashyaka-dev-11-experience` confirmed as the working branch.

## 17. Outstanding Phase 8B validation and production blockers (readiness register)

Carried forward unchanged from `PHASE8B_12_ACCEPTANCE.md`: (a) authenticated live smoke + login-dependent device flows pending a QA-OTP decision; (b) migrations 093–100 applied to **development only** — production promotion requires its own approval, backup, and window; (c) product gaps: subcategory management, professional-document registry wiring, verification-gate enforcement, availability breaks/travel buffers, quotation expiry sweep, coverage-at-booking validation, appointment reminders; (d) dev catalog seeded (28 services) but production catalog content remains merchant-onboarded. None of these block 8C analysis; (a) should be scheduled in parallel with 8C.1.

---

**Gate:** This audit is the deliverable. No 8C source, schema, or deployment changes were made. Awaiting founder approval (and decisions §16) before 8C.1.
