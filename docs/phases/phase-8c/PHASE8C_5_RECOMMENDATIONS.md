# ABASHYAKA — PHASE 8C.5 Smart Recommendation Engine

**Date:** 11 December 2026
**Branch:** `abashyaka-dev-11-experience`
**Predecessor:** Stage 8C.4 (`PHASE8C_4_PERSONALIZED_HOME.md`)
**Status:** **COMPLETE (backend + Flutter + on-device light/dark verified) — production NOT modified**

---

## Scope delivered

### 1. Migration 104 (`backend/migrations/104_recommendation_settings_sponsored.sql`)

- `recommendation_settings` — singleton: `weights JSONB` (preference/distance/popularity/affinity/review), `enabled` kill-switch, `updated_by` audit.
- `sponsored_placements` — entity ref + window + `is_active`; **maker-checker by construction**: DB CHECKs enforce `approved_by <> created_by` and `is_active ⇒ approved_by IS NOT NULL`.

### 2. Scorer (`backend/internal/experience/scorer.go`, pure + unit-tested)

Deterministic weighted ranking over five signals, each normalized to [0,1]: favorite-category match (binary), distance decay (1 at 0m → 0 at 10km), popularity (log-normed completed orders+requests per business), interaction affinity (log-normed user events), review quality (avg/5, only when reviews exist). Eligibility always runs in SQL first; the scorer only ranks. Anonymous/opted-out requests zero the preference+affinity contributions (cold-start renormalizes naturally). Ties break by name for determinism.

### 3. Endpoints (`backend/cmd/api/experience_recommendations.go`)

| Endpoint | Behaviour |
|---|---|
| `GET /api/v1/experience/recommendations` | **Organic** ranked businesses (`score` included, `sponsored:false`) from a 50-candidate eligible pool (locality/distance pre-filtered in SQL) + **sponsored** resolved separately (`sponsored:true`). Optional auth; opt-out neutralizes preference/affinity. Engine disabled ⇒ organic empty, sponsored unaffected. |
| `GET /experience/home` (extended) | `recommended` now produced by the scorer (same item shape as before); new `sponsored` array appended (flagged items). |

Candidate signals are fetched in SQL: popularity (completed orders + completed service requests per business), review average (`avg(rating::double precision)` — numeric→float64 scan fails silently otherwise, fixed), per-user affinity (events on the business or its category), PostGIS distance when coordinates supplied.

### 4. Admin (`requireAdmin`)

- `GET/PATCH /admin/experience/recommendation-settings` — weights validated 0–100 each; audit `updated_by`.
- `GET/POST /admin/experience/sponsored`, `PATCH /admin/experience/sponsored/{id}` — create lands as inactive draft; **approve requires a different admin** (handler 409 `MAKER_CHECKER` + DB CHECK backstop); activation requires approval.

### 5. Flutter

- `HomeFeed.sponsored` + `HomeCatalogItem.sponsored` parsed from `/experience/home`.
- New **Sponsored** rail on Home (section key `sponsored`, same card system); sponsored cards show a neutral **"Sponsored"** pill badge instead of NEW PRODUCT/SERVICE, always visually distinct from organic items.
- Server `homeSections` gains `sponsored` with fill-missing normalization (existing configs unaffected).

### 6. Contract

`api/openapi.yaml` (CRLF preserved, 310 paths): `/experience/recommendations`, `/admin/experience/recommendation-settings`, `/admin/experience/sponsored` (+`/{id}`).

## Tests executed (11 December 2026)

| Check | Result |
|---|---|
| Scorer unit tests (favorite wins, cold-start ignores affinity/prefs, distance decay, review tiebreak, zero-weights name order, empty=0) | **6/6 PASS** |
| `TestRecommendationsEngine` (favorite business outranks popularity decoy; opt-out neutralizes; sponsored draft hidden → creator self-approve 409 → second-admin approve+activate → sponsored array only with flag, never in organic; non-admin denied; weight validation; kill-switch empties organic but keeps sponsored) | **PASS** |
| `TestExperienceHome` + `TestUniversalSearch` regressions | **PASS** |
| Full Go suite | **4 pre-existing HEAD failures only** |
| Flutter targeted suites (navigation, universal search) | **7/7 PASS**; analyze clean on touched files |
| Live dev stack | `GET /experience/recommendations?city=Jajpur` → organic ranked with scores; `/experience/home` sponsored item flagged `sponsored:true` |

Bugs caught by tests (all fixed): `DISTINCT`+ORDER-BY-weight violation silently zeroing expansions (same class as 8C.3); `avg(numeric)` scan into float64 dropping rows; SELECT/Scan column-count mismatch in candidates; `SELECTED` locality column dropped from scan targets.

## Device verification

- APK `799ea70fd9bf8d62…` installed on `emulator-5554` (Pixel_8, Customer), `emulator-5556` (Merchant_QA), `emulator-5558` (Rider_QA): **Success** on all three.
- **Customer Home (5554), light mode:** Sponsored rail renders as its own section below Recently Viewed; sponsored cards carry a dark **"Sponsored"** pill badge (replacing NEW PRODUCT/SERVICE); the seeded Demo Fashion business appears flagged in the Sponsored rail — `docs/phases/phase-8c/screenshots/8c5-sponsored-rail-light.png`.
- **Dark mode (5554, `cmd uimode night yes`):** rail, heading, badge, and card text all readable on dark surfaces — `docs/phases/phase-8c/screenshots/8c5-sponsored-rail-dark.png`. Night mode restored after capture.
- Organic rails (Best for you / Trending Near You / Recently Viewed) remain visually separate from the Sponsored rail; no sponsored item appears inside organic rails.

## Decisions / assumptions

- **Sponsored never enters ranking** — separate array end-to-end (API → client rail → badge), satisfying Task 5's separation requirement structurally, not by flag discipline alone.
- **Maker-checker at both layers** (handler message + DB CHECK) — mirrors the finance compliance pattern.
- **Kill-switch semantics**: `enabled=false` empties organic (sections hide) but sponsored placements keep serving (they're contracted inventory, not ranking output).

## Known limitations / risks

- Affinity counts raw events (no recency decay) — acceptable v1; decay is a weight-tuning change.
- Review signal covers service businesses only (product reviews don't exist yet) — signal-absent candidates simply lose that component.
- Sponsored rail renders only when the admin-enabled `sponsored` section is present in Home config (fill-missing defaults it on).

## Recommended next task

**Stage 8C.6** — Explore and Nearby differentiation (trending/collections on Explore; professionals + consultation layers on Nearby with honest distance/hours).
