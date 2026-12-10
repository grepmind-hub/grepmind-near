# ABASHYAKA — PHASE 8C.4 Personalized Home Feed

**Date:** 11 December 2026
**Branch:** `abashyaka-dev-11-experience`
**Predecessor:** Stage 8C.3 (`PHASE8C_3_MULTILINGUAL_SEARCH.md`)
**Status:** **COMPLETE — backend + Flutter + tests; no new migration; production NOT modified**

---

## Scope delivered

### 1. Section vocabulary extension (`backend/cmd/api/app_home.go`)

`homeSections` gains `recommended`, `trending`, `buy_again`, `book_again`, `recently_viewed`. Two backwards-compat guards:

- `fillMissingHomeSections` runs on both the public read (`getPublicHome`) and admin write (`updateAdminHome`) paths, appending defaults (visible, limit 10) for any keys missing from older published configs — existing dashboards keep working untouched, and old admin clients can still publish.
- Client fallback section list updated to match.

### 2. Backend (`backend/cmd/api/experience_home.go`)

`GET /api/v1/experience/home?city=&locality=` — optional auth (same pattern as universal search):

| Section | Rule |
|---|---|
| `recommended` | Approved business in locality, ranked: favorite-category match → accepts requests → verified → name. Anonymous = cold-start popularity (no favorites). **Opt-out ⇒ empty.** |
| `trending` | Top entities from engagement events (last 7 days), resolved through current eligibility; aggregate-only (no personal data). |
| `buy_again` | Distinct products from the user's completed/delivered orders, **revalidated** (published, in stock, approved business, current price — never historical price). |
| `book_again` | Distinct services from the user's completed service requests, revalidated (active service + accepting professional). |
| `recently_viewed` | Latest distinct viewed entities (business/product/service/doctor), eligibility-rechecked; **empty when opted out**. |

Buy/book-again intentionally remain available under opt-out (transaction-history utilities, not targeting). The Flutter client dedupes experience items against businesses already shown in Offers/Open rails.

### 3. Flutter

- `HomeFeed` gains the five lists; provider makes one best-effort `/experience/home` call (failure → empty rails, core feed unaffected) and parses through a tolerant `HomeCatalogItem.fromJson` (accepts both legacy `item_type/business_city` and experience `type/city/full_name` shapes; missing `published_at` no longer throws).
- Home renders the five new rails via the existing `_newArrivalsRail` (Motion Pack 1 entrance/press/skeleton included), with doctor results routing to `DoctorProfileScreen`.
- All new UI uses palette tokens (light/dark safe by construction).

### 4. Contract

`api/openapi.yaml`: `/experience/home` documented in the 8C.2/8C.3 additions; no shape changes needed there.

## Tests executed (11 December 2026)

| Check | Result |
|---|---|
| New `TestExperienceHome` (anonymous cold-start + trending + empty personal sections; signed-in buy-again with current price, book-again, recently-viewed; cross-account isolation; opt-out keeps buy-again but empties recommended/recent; out-of-stock revalidation exclusion; locality-without-city 400) | **PASS** |
| Full Go suite (`go test ./cmd/api/`, disposable DSN) | **4 pre-existing HEAD failures only** |
| Flutter targeted suites (navigation, universal search, hub) | **12/12 PASS** |
| `flutter analyze` on touched files | **no errors/warnings** |
| Live dev stack: `GET /experience/home?city=Jajpur` (anonymous) | recommended 6 businesses, personal sections correctly empty |

Bugs caught by tests (all fixed): two-item SELECT/Scan column-count mismatches in buy-again/book-again silently dropping rows; `HomeCatalogItem.fromJson` throwing on experience payloads (missing `item_type`/`published_at`) — now tolerant.

## Decisions / assumptions

- **One additive endpoint, client still composes the classic four rails** from existing feeds — zero risk to the proven home behavior; personalization layers on top.
- **Opt-out semantics**: recommended + recently-viewed are personalization (hidden); buy/book-again are history utilities (kept). Documented in code and here.
- **Trending is aggregate-only** — safe for anonymous users and consistent with the Task 12 privacy rules; healthcare views resolve to neutral doctor cards only.

## Known limitations / risks

- `recommended` ranking is v1-deterministic (favorites → accepts → verified); learned weights arrive with 8C.5.
- Buy-again covers legacy product orders only; platform-order items (variants) join in 8C.8.
- Carried 8B blockers unchanged.

## Recommended next task

**Stage 8C.5** — Smart recommendation engine: configurable weights (`recommendation_settings`), interaction affinity from 8C.1 events, sponsored-slot separation, cold-start rules.
