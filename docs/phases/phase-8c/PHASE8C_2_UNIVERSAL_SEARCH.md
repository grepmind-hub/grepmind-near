# ABASHYAKA — PHASE 8C.2 Universal Search Engine

**Date:** 11 December 2026
**Branch:** `abashyaka-dev-11-experience`
**Predecessor:** Stage 8C.1 (`PHASE8C_1_PREFERENCES_ENGAGEMENT.md`)
**Status:** **COMPLETE — backend + Flutter + tests; migration 102 applied to development DB only; production NOT modified**

---

## Scope delivered

### 1. Migration 102 (`backend/migrations/102_search_foundation.sql`)

`CREATE EXTENSION pg_trgm` + GIN trigram indexes on `businesses(name,description)`, `products(name)`, `services(name)`, `doctor_profiles(full_name)`, `categories(name)`, `service_categories(name)`. Applied to the dev DB; at dev scale the planner still prefers seq scans (correctly).

### 2. Backend (`backend/cmd/api/universal_search.go`)

| Endpoint | Behaviour |
|---|---|
| `GET /api/v1/search` | One grouped response (`businesses/products/services/doctors`) with per-branch eligibility identical to the dedicated discovery endpoints (approved + published/active + non-synthetic + locality/city/category/distance/open-now/available filters). Ranking: exact > prefix > trigram > substring, then similarity, then name. **Optional auth**: anonymous cold-start works; signed-in searches are recorded (`search_submitted`, term as `entity_id`) for recents/trending. Match predicate = `ILIKE` substring **or** `word_similarity > 0.35` (whole-string similarity misses mid-name words — found via live testing). |
| `GET /search/suggestions` | Autocomplete: per-branch name matches (substring/word-similarity, similarity-ordered, ≤8) merged with the signed-in user's 5 most recent searches. Min query length 2 for DB suggestions. |

Doctors branch applies the healthcare gates verbatim (`verified` + `is_public_approved` + approved/active associations) — unverified doctors never appear. Note: `SELECT DISTINCT` + rank ORDER BY expressions required selecting the rank/sim columns (Postgres 42P10) — fixed by aliasing them into the select list.

### 3. Flutter (`universal_search_screen.dart`)

- **Debounced autocomplete** (300ms) with `CancelToken` stale-request cancellation; suggestions show recents (history icon) above matches (search icon + kind subtitle).
- **Grouped results** with filter chips (All/Products/Shops/Services/Doctors), shimmer loading, error+retry, empty state with guidance.
- **Navigation**: business → `BusinessDetailScreen`, product → detail with `catalogProductId`, service → host business detail, doctor → `DoctorProfileScreen`.
- **Entry points wired**: Home search submit → UniversalSearchScreen (previously LocalListingSearch); hub free-text search → UniversalSearchScreen (trade taps keep the category-scoped results screen). Old screens remain reachable, not deleted.
- All surfaces use `context.abashyaka.*` palette tokens (light **and** dark verified by token construction; hub dark-mode fix from 8B.12 applies here too).
- Hub `search_submitted` events now record the typed term (so recents/trending read real queries, not slugs).

### 4. Contract

`api/openapi.yaml` (CRLF preserved, 304 paths): `/search`, `/search/suggestions`, `/customer/preferences` (GET+PATCH), `/experience/events`.

## Tests executed (11 December 2026)

| Check | Result |
|---|---|
| New `TestUniversalSearch` (grouped AC results; draft product hidden; typo `Conditoner`→Conditioner found; verified doctor visible / unverified hidden; anonymous 200; empty-query empties; oversized-q/bad-lat 400; suggestions incl. service kind; short-query no-DB path) | **PASS** |
| Full Go suite (`go test ./cmd/api/`, disposable DSN) | **4 pre-existing HEAD failures only** |
| Flutter targeted suites (universal search 4, hub, localization, navigation) | **17/17 PASS** |
| `flutter analyze` on touched files | **no errors/warnings** |
| Live dev stack: `GET /search?q=AC&city=Jajpur` | businesses 1 · products 1 · services 3 (seeded DEMO services) |
| Live typo check | `word_similarity('Conditoner','Air Conditioner 1.5 Ton') = 0.64` — tolerance verified at SQL level; no such product exists in dev DB, correctly empty |

## Decisions / assumptions

- **Orchestrated fan-out, not a new index**: one endpoint merges the four existing eligibility-correct queries; no duplicated discovery logic.
- **word_similarity over `%`**: whole-string similarity misses mid-name words ("…Conditioner…"); word-level matches the reference expectation ("Plumer → Plumber").
- **Recents ride the 8C.1 event stream** (`search_submitted` with the term in `entity_id`) — no separate recents table needed at v1 scale.
- **2-char acronym queries** ("AC" → "Air Conditioning" *products*) need alias expansion — explicitly deferred to 8C.3 (synonym table), where "ac" can map to air-conditioner terms.

## Known limitations / risks

- No FTS config for Odia (by design — 8C.3 alias approach instead).
- Sponsored/trending inserts arrive in 8C.4/8C.5; suggestions are organic-only today.
- Carried 8B blockers unchanged (authenticated live smoke; production promotion).

## Recommended next task

**Stage 8C.3** — Multilingual search: admin-managed alias/synonym table (EN/OD/Romanized), Unicode normalization, acronym expansion ("AC"→air conditioner), verified with synthetic fixtures.
