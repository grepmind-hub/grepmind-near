# ABASHYAKA — PHASE 8C.1 Customer Preferences + Engagement Foundation

**Date:** 11 December 2026
**Branch:** `abashyaka-dev-11-experience`
**Predecessor:** Phase 8C audit (`PHASE8C_CUSTOMER_EXPERIENCE_ARCHITECTURE_AUDIT.md`)
**Status:** **COMPLETE — backend + Flutter + tests; migration 101 applied to development DB only; production NOT modified**

---

## Scope delivered

### 1. Migration 101 (`backend/migrations/101_customer_preferences_engagement.sql`)

Additive tables:

- **`customer_preferences`** — `user_id` PK, `favorite_categories TEXT[]` (≤32), `personalization_opt_out`, `marketing_opt_in`, `quiet_hours JSONB` (`{start,end}` only). Language and transactional notification toggles stay single-sourced on `users` (`preferred_language`, `notification_preferences`).
- **`customer_engagement_events`** — closed-enum `event_type` (10 values: `search_submitted, listing_viewed, product_viewed, service_viewed, category_selected, favorite_added/removed, recommendation_selected, order_completed, booking_completed`), closed `entity_type` (`business/product/service/doctor/consultation_location/category`), bounded `entity_id`, optional validated `locality_id`, retention index on `created_at`.

### 2. Backend APIs (`backend/cmd/api/customer_experience.go`)

| Endpoint | Behaviour |
|---|---|
| `GET /api/v1/customer/preferences` | Lazy defaults (empty favorites, opt-out=false, marketing=false) merged with the `users` row language/notification prefs. Arrays scanned via `pq.Array` (pgx stdlib cannot scan `text[]` into `[]string` — caught by test). |
| `PATCH /api/v1/customer/preferences` | Strict validation (unknown fields rejected; ≤32 favorites, 1–80 chars each; quiet-hours keys restricted; language `en|or`; notification keys must match the existing 3-key contract). Lazy-creates the row; only present fields update (`COALESCE` pattern, nil-safe via explicit `interface{}` args — pointer args silently bound NULL). Language/notification changes also write the `users` row (same rules as `PATCH /me`). |
| `POST /api/v1/experience/events` | Closed-taxonomy validation, UUID-checked locality, per-user in-process rate limit (60/min → 429), identity from bearer token only. Healthcare entities can only be recorded as neutral discovery (`doctor`/`consultation_location`) — no inference columns exist by construction. |

### 3. Flutter (`customer_preferences.dart`, profile, hub, favorites)

- **Model/provider:** `CustomerPreferences` (typed, `fromJson`, `copyWith`, patch-only `toPatchJson`) + `CustomerPreferencesNotifier` (best-effort load; patch returns success for snackbar feedback).
- **`EngagementRecorder.record(...)`** — fire-and-forget; failures swallowed so analytics never break UX.
- **Wired emission sites (8C.1):** `favorite_added/removed` in `FavoritesNotifier.toggle`; `search_submitted` (entity `category`) in the Local Services hub's `_openSearch`. Remaining events wire at their feature stages (8C.2+).
- **Profile → Privacy & data:** new **Personalization** card (recommendations opt-out switch, marketing opt-in switch, quiet-hours 22:00–07:00 quick-set) and **Favorite categories** chip card (from `categoriesProvider`, persisted via PATCH). All new UI uses `context.abashyaka.*` palette tokens — light **and** dark safe, per the 8B.12 lesson. (Pre-existing AppTheme usages elsewhere in that screen left untouched.)

### 4. Fixture correction

`security_integration_test.go` `services` DDL gained `image_url TEXT` (migration 100 mirror) — my 8B.12 `ListServices` change selected it, breaking `TestMerchantCategoryTaxonomyInLaunchAreas` against the stale fixture. Same class of fixture/schema drift as the 8B.9 admin bug; fixed at the fixture.

## Tests executed (11 December 2026)

| Check | Result |
|---|---|
| New `TestCustomerPreferencesAndEngagement` (defaults; PATCH persistence incl. users-row language; 6 validation rejections; cross-account isolation; valid/invalid event taxonomy; anonymous 401; per-user attribution; rate-limit 429 flood) | **PASS** |
| `TestMerchantCategoryTaxonomyInLaunchAreas` (fixture fix regression) | **PASS** |
| Full Go suite (`go test ./cmd/api/`, disposable DSN) | **4 pre-existing HEAD failures only** |
| Flutter targeted suites (profile, localization, hub) | **17/17 PASS** |
| `flutter analyze` on touched files | **no errors/warnings** |
| Migration 101 applied to **development** DB | **PASS** (both tables present) |

Two implementation bugs found by the tests (both fixed): nil-map dereference in the language-update branch, and pointer-typed COALESCE args binding NULL (favorites/opt-out silently dropped while DB row proved correct — diagnosed via direct DB probe).

## Decisions / assumptions

- **Preferences table + users-row split**: language/transactional prefs keep their existing home (`/me` contract unchanged); the new table carries only the experience layer. GET merges both views.
- **Healthcare firewall by construction**: engagement taxonomy has no condition/symptom fields; doctor/location views are neutral discovery events, and downstream stages must not target ads from them (enforced at query level in 8C.5).
- **Rate limit is process-local** (consistent with existing OTP limiter); multi-replica deployments would need a shared store — noted, out of scope for the monolith.
- **Retention**: `engagement_retention_default` constant (180 days) declared; scheduled purge job lands with 8C.10/8C.11 hardening.

## Known limitations / risks

- Engagement events are emitted from only two client sites so far (favorites, hub search); full taxonomy coverage arrives with 8C.2–8C.8 call sites.
- Quiet-hours picker is a quick-set preset (22:00–07:00); full time-range editing is a follow-up.
- Carried 8B blockers unchanged: authenticated live smoke pending QA-OTP decision; production promotion of 093–101 not yet approved.

## Recommended next task

**Stage 8C.2** — Universal search engine (pg_trgm + FTS indexes after query-plan checks, grouped results, autocomplete, filters) per the audit §5.
