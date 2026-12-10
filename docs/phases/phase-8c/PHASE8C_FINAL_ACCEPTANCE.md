# ABASHYAKA — PHASE 8C FINAL ACCEPTANCE (Release Freeze & Handover)

**Repository:** `D:\grepmind-near` · **Branch:** `abashyaka-dev-11-experience` · **Baseline:** `77faf06` (Phase 8B)
**Date:** 10 December 2026 · **Decision:** ACCEPTED for development/staging scope. **Production: NO-GO** (see §8). Phase 7C remains ON HOLD.

This document freezes Phase 8C (stages 8C.1–8C.12) and consolidates the readiness register for everything still outstanding. Stage records: `PHASE8C_1_*.md` … `PHASE8C_12_ACCEPTANCE.md` in this directory.

---

## 1. What shipped (all 12 stages)

| Stage | Deliverable |
|---|---|
| 8C.1 | Preferences + engagement foundation (migrations 101; preferences/events APIs; Profile privacy section) |
| 8C.2 | Universal search (`pg_trgm`+PostGIS; grouped results, suggestions/recents; universal search UI) |
| 8C.3 | EN/OR/Romanized aliases (NFC normalization, admin CRUD, 37 seeds) |
| 8C.4 | Personalized Home (`/experience/home`: recommended/trending/buy-again/book-again/recently-viewed, opt-out aware) |
| 8C.5 | Recommendation engine (configurable weights, cold-start) + sponsored separation with maker–checker |
| 8C.6 | Explore differentiation (trending/collections/offers/new) + Nearby Doctors consultation layer |
| 8C.7 | Typed saved items, follows, recently-viewed management (legacy favorites dual-written) |
| 8C.8 | Buy Again / Book Again / My Activity (revalidated, confirmation-first; invoice viewing) |
| 8C.9 | Admin Customer Experience (overview, collections CRUD, recommendations/sponsored/aliases UIs, aggregate analytics) |
| 8C.10 | Engagement notifications (offer fanout, price alerts, reminder ticker; opt-in/quiet/cap/dedup classification) |
| 8C.11 | Hardening (reduced-motion, large-text rails, EN/OR localization, measured latency/contrast) |
| 8C.12 | Full regression, smoke matrix, rollback drill, emulator acceptance + founder-requested Home polish + Doctors dark-mode fix |

Post-acceptance founder fixes included in the freeze: Home empty-section collapse + slim note + Sponsored/Recently-viewed dedup; Doctor Directory/Profile dark-mode conversion (both device-verified).

## 2. Final regression evidence (final tree, 10 Dec 2026)

| Suite | Result |
|---|---|
| `go vet ./...` | clean |
| `go test ./...` | PASS except **4 pre-existing failures** (below); all 8C tests green |
| Baseline failures (pre-date 8C, unchanged) | `TestLocalRetailPickup`, `TestOwnershipAndTenantRoutes`, `TestPlatformCheckoutPartnerSelectionIdempotencyAndStockRestoration`, `TestPlatformFulfillmentIsolationTransitionsRejectionAndNotifications` |
| `flutter analyze` (full) | 0 errors (83 infos, pre-existing style lints) |
| `flutter test` (full) | **246/246 PASS** (+2 added post-freeze: home dedup, doctors dark) |
| Admin web | `tsc --noEmit` clean; `next build` PASS; lint = baseline (1 pre-existing error in `LocalServicesAdminView`, 4 warnings) — 8C.9 code lint-clean after fixing sync-setState-in-effect findings |
| Merchant web | `tsc` clean; `next build` PASS; lint 0 errors (5 pre-existing warnings) |
| Playwright (live containers) | Merchant workspace **4/4**; Admin customer-hub PASS; Admin 2 failures in untouched fixtures (login-label locator, App UI upload locator vs live container) — environmental, not 8C.9 |
| Live smoke (22 routes) | 8 public 200; 14 protected 401 (incl. all new CX routes) |

**Provenance:** API image `abashyaka-api:latest` `8930a6bb23e3` (built 10 Dec 2026 from final tree); Admin image `abashyaka-admin:latest` `67044dfbb566` (same). APK `app-development-debug.apk` SHA-256 `ba469f789de0c768fefb689b70f1c60e06ac4adff2ff353aef9bb6eae4f73fe6` (built once for the final tree incl. polish + doctors fix; installed on all 3 emulators). No other APK builds were made for the freeze.

## 3. Performance measurements (8C.11, 15 reps)

Server-direct p95: home 23ms, search 28ms, suggestions 20ms, explore 27ms — all inside targets (500/300/200ms). Via public tunnel adds ~250ms baseline (suggestions p95 329ms misses 200ms on transport alone). Contrast: every checked palette pair ≥4.5:1 in both modes.

## 4. Security & financial isolation (verified at freeze)

- **Finance packages untouched by 8C:** `git diff 77faf06` over payments/financialledger/financialaccess/financecompliance/billing/codcash/payouts/merchantfinance/platform*/operations = **0 lines**. No payment intents, settlements, or journal changes introduced. `TestServiceFinancialIsolation` PASS at freeze; all live-money gates remain disabled (QA-only `finance.configure` guard + sandbox flags unchanged).
- **Auth:** requireAuth/requireAdmin on every new customer/admin endpoint; FCM OTP flow untouched; no tokens minted, no auth weakened for testing. Secrets scan of the full diff (keys, tokens, private keys) clean; no dumps/APKs/binaries in the commit (build output ignored; test-run junk reverted/removed).
- **Privacy:** engagement analytics aggregate-only (test asserts no `user_id` in payload); opt-out honored on recommendations/recently-viewed/trending-independent reads; saved/follows/activity strictly user-scoped (cross-account tests); notification copy lock-screen-safe; healthcare discovery remains neutral (no condition inference/targeting).

## 5. Database migration inventory

Applied to **dev only**: 101 preferences/events · 102 search indexes · 103 aliases · 104 recommendation settings/sponsored · 105 collections · 106 saved/follows · 107 notification dedup/price alerts. Additive-only; OpenAPI 304 → 327 paths (CRLF preserved).

## 6. Rollback & backup evidence

Restore points in `/tmp/opencode/`: `8c12-backup/abashyaka-post-8c11.dump` (current), `8c10-backup` (pre-107), `8c7-backup` (pre-106), `8c6-backup` (pre-105). **Drill executed at 8C.12:** pre-105 dump restored to scratch DB → counts/schema verified (18 businesses, 39 users, no 105+ objects) → scratch dropped → live DB untouched. Procedure: stop api/admin → restore chosen dump → redeploy matching revision → re-run smoke matrix. (Pre-8B.12 dump referenced in earlier stage docs is no longer on disk; oldest surviving restore point is pre-105 — noted honestly; take a fresh pre-promotion backup regardless.)

## 7. Outstanding manual validation & readiness register

*Untested capabilities below are **not** classified as passed.*

**Carried from 8B (product gaps, still open):** subcategory admin/API/UI; professional documents registry wiring; verification-gate enforcement; breaks/travel buffers/technician capacity; quotation expiry sweep; coverage-at-booking validation; appointment reminders/stuck-request view (reminders partially addressed by 8C.10 ticker — delivery unverified, see below); 8B.12 authenticated live smoke (QA OTP decision pending).

**8C deferred validations:**
- Populated Saved sections, My Activity buy/book sheets, doctor/product bookmark taps, price-alert toggle landing — blocked by emulator input/network degradation (8C.7–8C.10); covered by Go/widget tests.
- Authenticated Admin browser pass (Customer Experience section) — blocked on scoped QA OTP enablement on the dev stack.
- Healthcare search analytics privacy — aggregate-only by design + test assertion; no per-user exposure found.
- Personalization opt-out enforcement — implemented + tested (8C.4/8C.7/8C.8/8C.10 suites).
- FCM retry/dedup — hub in-memory dedup + DB `dedup_key` claim-check implemented and tested server-side; end-to-end push receipt unverified on device this cycle.
- Appointment reminder delivery — ticker implemented + tested in-process; device receipt unverified.
- Search tunnel latency — suggestions p95 329ms via tunnel (server 20ms); transport-bound.
- Rider `DISPATCH_DISABLED` client-copy fix — still pending (low priority, unchanged).
- Admin Playwright fixture drift (login label, App UI upload locators) — pre-existing, unrelated to 8C.9.

**Production blockers (unchanged):** migrations 093–107 dev-only (promotion needs founder approval + backup + window); production SMS/FCM credentials; scoped QA OTP decision; seven live financial gates remain disabled by design (Phase 7C on hold); lingering scratch DB `phase8b_dispatch_qa` in dev postgres (droppable on request).

## 8. Decisions

- **QA/Staging acceptance: PASS** for the dev/staging scope as evidenced above (with §7 deferrals explicitly open).
- **Production: NO-GO** until §7 blockers are cleared by founder decision. No production system, migration, credential, or route was touched during 8C or this freeze.

## 9. Phase 9A readiness (no website work started)

Reusable CX APIs for the future Next.js Customer Website (all documented in `api/openapi.yaml`): `/experience/home`, `/experience/recommendations`, `/experience/explore`, `/search` + `/search/suggestions`, `/nearby` + `/nearby/doctors`, `/customer/preferences`, `/customer/saved`, `/customer/follows`, `/customer/buy-again`, `/customer/book-again`, `/customer/activity`, `/customer/price-alerts`, `/experience/recently-viewed`, `/notifications` (+read), `/offers`, catalog/business/appointment/service-request endpoints from earlier phases. Presentation logic stays client-side; no separate website backend needed.

**Proposed:** branch `abashyaka-dev-12-customer-web` from this verified 8C release commit. **Not created yet** — pending founder approval to start Phase 9A.

## 10. Git release record

- Commit: `fcb5e47` — feat(experience): complete phase 8c personalized customer experience (107 files, +14,603/−536 vs baseline `77faf06`)
- Branch: `abashyaka-dev-11-experience` → `origin/abashyaka-dev-11-experience` — **verified identical** (`git ls-remote` == local HEAD `fcb5e4715b800c8093191d48c3cfc25e6375771a`); no force-push; baseline branches untouched.
- Working tree clean after commit except the two intentionally untracked founder reference folders (`Customer_Experience/`, `LocalServices/`).
- Excluded from the commit by design: `Customer_Experience/` and `LocalServices/` (founder reference-image folders, intentionally untracked since 8B), Playwright/e2e run artifacts, generated build files (reverted before staging).
