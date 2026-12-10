# ABASHYAKA — PHASE 8C.9 Admin Customer Experience Management

**Date:** 10 December 2026
**Branch:** `abashyaka-dev-11-experience`
**Predecessor:** Stage 8C.8 (`PHASE8C_8_MY_ACTIVITY.md`)
**Status:** **COMPLETE (backend + admin-web) — live UI login verification blocked by QA OTP gating (bundle + API verified). Production NOT modified. No migration required.**

---

## Scope delivered (Task 9 of the Phase 8C prompt)

Audit first: the admin portal already had Home Feed/Banner management (App UI Control with draft/publish + locality targeting), Offers & Promotions, Reports & Disputes (feedback/moderation), Audit Trail, and Customer Hub. 8C.9 adds the missing CX-specific management surface and explicitly reuses those instead of duplicating them.

### 1. Backend (`backend/cmd/api/admin_experience.go`, all `requireAdmin`)

| Endpoint | Behaviour |
|---|---|
| `GET /admin/experience/overview` | Aggregate-only counts: saved items, follows, collections (active/total), sponsored live now, active aliases, recommendations enabled, preference profiles, opted-out users, 7-day events total + by type |
| `GET /admin/experience/analytics?days=1..30` | Aggregate engagement analytics: daily series (per-type counts + totals), totals by type, top search terms (counts only — no per-customer rows) |
| `GET/POST /admin/experience/collections` | Featured Collections CRUD over the 8C.6 table (validation mirrors DB CHECKs) |
| `PATCH/DELETE /admin/experience/collections/{id}` | Partial updates incl. explicit `city: null` clearing; delete; both write `audit_logs` rows (`experience.collection.*`) |

Privacy invariant: overview/analytics expose **aggregates only** — no user ids, no per-customer histories, no raw browsing rows.

### 2. Admin web — new “Customer Experience” section (`ExperienceAdminView.tsx`)

Sidebar tab (Sparkles icon) with six sub-views wired to the real endpoints:

- **Overview** — stat cards + 7-day events-by-type table.
- **Collections** — create/edit form (title, subtitle, slug, city, sort, image, active) + table with edit/delete (confirm).
- **Recommendations** — five weight inputs (0–100) + engine enable toggle → existing settings endpoints.
- **Sponsored** — create draft (entity type/id, optional business, window) + list with Approve (maker–checker errors surfaced verbatim) and Activate/Deactivate gated on approval.
- **Search Aliases** — create (term/locale/canonical/weight) + activate/deactivate toggles.
- **Engagement Analytics** — 7/14/30-day window, daily bar chart, totals-by-type and top-terms tables.

Existing sections remain the homes for: Home Feed Manager + Banner/Campaign Manager (App UI Control), Offers & Promotions, Reports & Disputes (feedback/moderation), Audit Trail.

### 3. Contract

`api/openapi.yaml` (CRLF preserved, 325 paths): `/admin/experience/overview`, `/admin/experience/analytics`, `/admin/experience/collections`, `/admin/experience/collections/{id}`.

## Tests executed (10 December 2026)

| Check | Result |
|---|---|
| `TestAdminExperience` (overview aggregates from seeded data, analytics series/totals/top-terms + days validation, collections create/list/patch incl. city set/clear/delete, audit row written, bogus-id 404, non-admin 403, unauthenticated 401) | **PASS** |
| Full Go suite | **4 pre-existing HEAD failures only** (unchanged baseline) |
| Admin-web `tsc --noEmit` | **PASS** |
| Admin-web `next build` | **PASS** (all routes prerendered) |
| Live containers | `abashyaka-api` + `abashyaka-admin` rebuilt/redeployed healthy; unauthenticated overview → 401 (route live); admin bundle contains the new Experience view + endpoint paths; `/admin/login` serves 200 |

## Verification limits (honest)

Authenticated browser verification of the new admin section was **not** performed: unlocking the portal requires the scoped QA OTP decision that remains pending since 8B.12 (running dev stack has OTP delivery disabled; no auth weakening/minting permitted). Verification therefore rests on: Go tests with real admin tokens in the harness, TypeScript compile + production build, deployed healthy containers serving the new bundle, and 401 route checks. Recommend a short browser pass (login → Customer Experience → each sub-tab) once QA OTP is available.

## Decisions / assumptions

- **No duplicate managers**: Home Feed/Banners stay in App UI Control, Offers in Offers & Promos, feedback/disputes in Reports & Disputes — 8C.9 adds only the genuinely missing CX surfaces.
- **Collections DELETE is a hard delete** (admin-only, audit-logged); deactivation via `is_active` covers the softer path.
- **Analytics top-terms are aggregate counts** of search submissions (no user linkage), consistent with the “no individual histories” rule.
- **Notification campaigns** remain the existing broadcast-test/FCM infrastructure (8B.10 matrix); a full campaign scheduler is out of this stage’s slice and noted as future work rather than half-built.

## Known limitations / risks

- No production changes; API/admin redeployed to the dev stack only.
- Full campaign scheduling, feedback triage SLAs, and content-moderation queues beyond existing Reports remain future work (documented above, not silently dropped).

## Recommended next task

**Stage 8C.10** — Customer engagement notifications (opt-in follows/offers/price alerts + appointment/service reminders on the existing FCM/SSE infrastructure, with frequency caps, dedup, and quiet hours; transactional vs marketing separation preserved).
