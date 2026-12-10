# ABASHYAKA — PHASE 8C.3 Multilingual Search (Aliases, Normalization, Acronyms)

**Date:** 11 December 2026
**Branch:** `abashyaka-dev-11-experience`
**Predecessor:** Stage 8C.2 (`PHASE8C_2_UNIVERSAL_SEARCH.md`)
**Status:** **COMPLETE — backend + tests; migration 103 applied to development DB only; production NOT modified**

---

## Scope delivered

### 1. Migration 103 (`backend/migrations/103_search_aliases.sql`)

`search_aliases` table (term, locale `en|or|romanized`, canonical, weight 1–200, is_active) with a case-insensitive unique index on `(lower(term), canonical)`, seeded with **37 aliases**: acronyms (`ac→air conditioner/conditioner`, `tv→television`, `fridge→refrigerator`), healthcare (`ଡାକ୍ତର/daktar→doctor`, `ଔଷଧ/aushadha/chemist→pharmacy/medicines`), trades (`ବିଦ୍ୟୁତ୍ ମିସ୍ତ୍ରୀ/bijuli mistri→electrician`, `ନଳ ମିସ୍ତ୍ରୀ/nala mistri→plumber`, `କାଠ ମିସ୍ତ୍ରୀ/katha mistri→carpenter`), grocery (`kirana/sabji/ଶାଗ→grocery`), movers. Grants: read to API role; full write for admin handlers.

### 2. Normalization + expansion (`backend/cmd/api/search_aliases.go`)

- `normalizeSearchText`: **Unicode NFC** (`golang.org/x/text/unicode/norm`, already a dependency) + lowercase + whitespace collapse. Applied to every incoming query and every stored term/canonical — no English stemming is used for Odia (trigram similarity + aliases carry it, per the prompt).
- `expandSearchTerms`: whole-query alias first, then per-token aliases; deduped, weight-ordered, capped at 6 expansions. Expansion query bug fixed during testing: `SELECT DISTINCT ... ORDER BY weight` violates Postgres DISTINCT rules — now `GROUP BY canonical` with `max(weight)`.
- **Wiring** (the key semantic fix): expansions are **OR-ed into** each branch's primary match predicate (substring / `word_similarity > 0.35`), never AND-ed — expansions widen results. Businesses also match expansions against description. Ranking still keyed on the primary term.
- **Class-keyword rule** (doctors): when the expanded query names the class itself (`doctor`), the name predicate is dropped so *all eligible* verified doctors return ranked — "ଡାକ୍ତର" must find doctors even though no doctor's name contains the word. Expansion args are only bound when the clause is emitted (arg-count discipline).

### 3. Admin alias management

`GET/POST /admin/search/aliases`, `PATCH /admin/search/aliases/{id}` (`requireAdmin`): list with `?q=` filter, create with locale/length/weight validation + duplicate → 409, partial patch with locale validation, 404 on missing. Terms/canonicals normalized on write.

### 4. Contract

`api/openapi.yaml` (CRLF preserved, 306 paths): `/admin/search/aliases` (GET/POST) and `/admin/search/aliases/{id}` (PATCH).

## Tests executed (11 December 2026)

| Check | Result |
|---|---|
| New `TestMultilingualSearchAliases` (acronym AC→conditioner products; Odia script ଡାକ୍ତର→doctors; Romanized `daktar`→doctors, `aushadha`→pharmacy business; multiword `bijuli mistri`; decomposed-Unicode query matches via NFC; admin CRUD incl. customer/merchant 401-403 denial, duplicate 409, bad-locale 400, patch) | **PASS** |
| `TestUniversalSearch` (8C.2 regression) | **PASS** |
| Full Go suite (`go test ./cmd/api/`, disposable DSN) | **4 pre-existing HEAD failures only** |
| `go vet ./cmd/api/` | clean |
| Live dev stack: `GET /search?q=AC&city=Jajpur` | businesses 1 · products 1 · services 4 |
| Live dev stack: `GET /search?q=ଡାକ୍ତର` | doctors 1 ✓ |

Bugs caught by tests (all fixed): DISTINCT/ORDER-BY violation silently swallowing expansions; expansion clauses AND-ed instead of OR-ed (narrowing instead of widening); unused expansion args causing `expected N arguments` when the class-keyword path skipped the predicate.

## Decisions / assumptions

- **Alias table over hardcoding**: founders/admins tune vocabulary without deploys; seeds cover the prompt's examples plus the 24 trades' common forms. Weight orders expansion priority when many aliases match.
- **NFC at the boundary**: queries and stored terms are both normalized; Postgres `lower()` handles case, Go handles composition — decomposed user input matches composed storage.
- **Class-keyword semantics** apply only where the canonical *is* the entity class (doctor); other branches rely on substring/similarity against names.

## Known limitations / risks

- Alias matching is whole-token/whole-phrase — misspellings resolvable only via trigram similarity on the canonical terms (acceptable v1).
- Odia stemming remains intentionally absent (per prompt); recall depends on alias coverage — admin additions via the new CRUD.
- Carried 8B blockers unchanged (authenticated live smoke; production promotion).

## Recommended next task

**Stage 8C.4** — Personalized home feed: server-composed `/experience/home` reusing `app_home_configuration`, with `recommended/trending/buy-again/book-again/recently-viewed` sections and cold-start fallback.
