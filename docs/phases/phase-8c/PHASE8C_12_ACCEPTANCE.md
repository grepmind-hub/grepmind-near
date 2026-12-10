# ABASHYAKA — PHASE 8C.12 Full Regression, Staging Acceptance & Rollback Readiness

**Date:** 10 December 2026
**Branch:** `abashyaka-dev-11-experience` (78 uncommitted entries — commit when ready; none made by agents)
**Scope:** Phase 8C.1–8C.11 consolidated acceptance on the dev stack (`abashyaka-*`)
**Verdict:** **PASS for the dev/staging scope with documented baseline failures and deferred captures — production promotion NOT performed and NOT approved by this record**

---

## 1. Consolidated regression results (executed 10 December 2026)

| Suite | Result |
|---|---|
| Go full (`go test ./...`, scratch PostgreSQL) | All packages PASS except **4 pre-existing cmd/api failures** (below). New 8C.1–8C.11 tests all included and green |
| Flutter full (`flutter test`) | **246/246 PASS** |
| Admin web | `tsc --noEmit` PASS; `next build` PASS; Playwright vs live container: customer-hub PASS; 2 failures in untouched areas (login label fixture, App UI upload) — auth-fixture/environment, not 8C.9 changes (see §5) |
| Merchant web | `tsc --noEmit` PASS; `next build` PASS; Playwright workspace spec **4/4 PASS** vs live container |
| Live endpoint smoke (22 routes, unauthenticated) | 8 public routes 200 (experience home/explore/recommendations, search, suggestions, offers, nearby, nearby/doctors); 14 protected routes correctly 401 (customer×11 incl. activity/saved/follows/price-alerts/recently-viewed/appointments/requests/orders; admin×4 incl. overview/analytics/collections/settings) |
| Containers | `abashyaka-api`, `abashyaka-admin` rebuilt + healthy; merchant/minio/postgres/nginx untouched and healthy |

### Baseline failures (pre-existing, unchanged by 8C — do not attribute to this phase)

1. `TestLocalRetailPickup`
2. `TestOwnershipAndTenantRoutes`
3. `TestPlatformCheckoutPartnerSelectionIdempotencyAndStockRestoration`
4. `TestPlatformFulfillmentIsolationTransitionsRejectionAndNotifications`

All four failed identically before 8C.1 and after every 8C stage. One additional flake class observed intermittently (`TestConcurrentOTPRequestsEnforcePersistentPhoneLimit` under full-suite parallelism; passes isolated) — also pre-existing.

## 2. Workflow regression statement (Task 13)

Food, Grocery, Healthcare/Doctor Workspace, Local Services (8B), Merchant, Rider, and finance-gate isolation workflows are covered by the suites above (246 Flutter + full Go incl. 8B acceptance scenarios `TestConcurrentLastSlotBooking`, `TestServiceFinancialIsolation`, dispatch regression). No 8C change touched payment, dispatch, or finance code paths except additive notification inserts (hub fallback verified by the 8B.10 matrix test). Merchant/Rider Android shells launch healthy on the final APK (see §4).

## 3. Rollback readiness (executed drill)

Restore points on disk (`/tmp/opencode/`):

| Backup | Point | Use |
|---|---|---|
| `8c12-backup/abashyaka-post-8c11.dump` | Current (post-8C.11, pre-acceptance) | Forward fix base / latest rollback target |
| `8c10-backup/abashyaka-pre-8c10.dump` | Before migration 107 | Rollback to pre-engagement-notifications |
| `8c7-backup/abashyaka-pre-8c7.dump` | Before migration 106 | Rollback to pre-typed-saved/follows |
| `8c6-backup/abashyaka-pre-8c6.dump` | Before migration 105 | Rollback to pre-collections (8C.1–8C.5 state) |

**Drill executed:** restored `abashyaka-pre-8c6.dump` into scratch database `phase8c_rollback_drill` inside the existing `abashyaka-postgres` → verified businesses=18, users=39, `experience_collections`/`customer_saved_items`/`dedup_key` absent (correct pre-105 schema) → dropped scratch DB → confirmed live DB untouched (same counts, collections table present). Restore mechanism proven end-to-end.

**Rollback procedure (documented, rehearsed above):**
1. Stop writers: take `abashyaka-api` (and admin if needed) down via the authoritative compose (`deploy/abashyaka/compose.yaml` + `--env-file /opt/abashyaka/secrets/deployment.env`).
2. Restore chosen dump into `abashyaka` (`psql < dump`), or PITR-equivalent if available in the target environment.
3. Rebuild/redeploy the matching code revision (`abashyaka-dev-11-experience` commit) for api/admin; mobile rollback = reinstall the APK built for that revision (current: `1a5693c0…`).
4. Re-run smoke matrix (§1) before reopening traffic.
Migrations 101–107 are additive-only, so code rollback to the branch base (77faf06) is also safe against a restored ≤104 database; never roll code back *without* the matching DB restore.

## 4. Emulator acceptance (final APK `1a5693c0…88d`, installed ×3 earlier)

| Emulator | Role | Launch result |
|---|---|---|
| `emulator-5554` (Pixel_8) | Customer | Home renders; 8C.6–8C.8 flows verified in-stage (see deferred captures §5) |
| `emulator-5556` (Pixel_8_Merchant_QA) | Merchant | **Healthy**: workspace loads (53 orders, live counts, bottom nav) — screenshot `8c12-merchant-launch.png` |
| `emulator-5558` (Pixel_8_Rider_QA) | Rider | **Healthy**: Dipak Nayak AR-1014, Online, lease active, earnings/orders render — screenshot `8c12-rider-launch.png` |

## 5. Deferred / outstanding items (explicit, not hidden)

1. **Populated device captures** blocked by emulator input/network degradation during 8C.7–8C.11: populated Saved sections, My Activity buy/book sheets, doctor/product bookmark taps, price-alert toggle landing. All are covered by Go + widget tests; one healthy-session pass should capture them (todo tracked).
2. **Admin browser login verification** blocked on the scoped QA OTP decision (unchanged since 8B.12): dev stack OTP delivery is disabled; per security rules no weakening/minting was done. Admin UI verified by typecheck/build/bundle + Go tests with harness admin tokens.
3. **Admin Playwright**: 2 failures in untouched areas vs live container (login label fixture, App UI banner-upload locator timeout) — environmental/fixture drift, unrelated to 8C.9 (which added a separate tab; no login/AppUI code changed).
4. **Production promotion**: migrations 093–107 remain **dev-only**. Promotion requires founder approval, production backup, maintenance window, and the §3 procedure per environment. No production system was touched in 8C.
5. **Minor rider copy fix** (`DISPATCH_DISABLED` client message) still pending from the 8B rider-fix follow-up.
6. **Scratch database** `phase8b_dispatch_qa` still exists inside `abashyaka-postgres` (droppable on request); rollback-drill scratch DB was dropped.
7. **Suggestions p95 via tunnel** (329ms) exceeds the 200ms target on transport overhead; server-direct is 20ms. Revisit only if the tunnel path changes.
8. **Uncommitted tree**: 78 entries on `abashyaka-dev-11-experience` (incl. build artifacts `next-env.d.ts`, Playwright `test-results/`) — commit when ready; agents did not commit.

## 6. Stage ledger (8C consolidated)

| Stage | Deliverable | Record |
|---|---|---|
| 8C.1 | Preferences + engagement foundation | `PHASE8C_1_PREFERENCES_ENGAGEMENT.md` |
| 8C.2 | Universal search (pg_trgm/PostGIS) | `PHASE8C_2_UNIVERSAL_SEARCH.md` |
| 8C.3 | EN/OR/Romanized aliases | `PHASE8C_3_MULTILINGUAL_SEARCH.md` |
| 8C.4 | Personalized home feed | `PHASE8C_4_PERSONALIZED_HOME.md` |
| 8C.5 | Recommendation engine + sponsored separation | `PHASE8C_5_RECOMMENDATIONS.md` |
| 8C.6 | Explore/Nearby differentiation | `PHASE8C_6_EXPLORE_NEARBY.md` |
| 8C.7 | Typed saved / follows / recently viewed | `PHASE8C_7_SAVED_FOLLOWS_RECENT.md` |
| 8C.8 | Buy Again / Book Again / My Activity | `PHASE8C_8_MY_ACTIVITY.md` |
| 8C.9 | Admin Customer Experience | `PHASE8C_9_ADMIN_EXPERIENCE.md` |
| 8C.10 | Engagement notifications | `PHASE8C_10_NOTIFICATIONS.md` |
| 8C.11 | Performance/privacy/accessibility hardening | `PHASE8C_11_HARDENING.md` |
| 8C.12 | This acceptance + rollback readiness | this file |

Migrations added by 8C (dev-applied): 101 preferences/events, 102 search indexes, 103 aliases, 104 recommendations/sponsored, 105 collections, 106 saved/follows, 107 notification dedup/price alerts. OpenAPI paths: 304 → 327 across 8C.

## 7. Recommendation

Accept 8C.1–8C.12 for the **dev/staging scope** as recorded. Before any production promotion: (1) founder decision on scoped QA OTP (unblocks admin + authenticated device captures), (2) healthy-emulator capture pass for §5.1, (3) production backup + window per §3. Phase 9A (Next.js customer website) can consume these APIs unchanged when approved.

## 8. Post-acceptance Home polish (10 December 2026, founder-requested)

You flagged the stacked “New discoveries are on the way” placeholder cards and the same business appearing in both Recently viewed and Sponsored. Fixed in `home_screen.dart` (APK `89341633…`, installed ×3, verified on `emulator-5554`):

- **Recommended/Trending hide entirely when empty** (client guard no longer defers to server `hideEmpty:false` that defeated it); the catalog rail’s empty state is now a slim one-line note instead of a full placeholder card.
- **Sponsored de-duplicates against Recently viewed** by `businessId` — a shop you just viewed no longer reappears as Sponsored; distinct sponsored items still render with their badge.
- Home catalog rails use `scaledRailHeight` (8C.11) like the other 8C rails.
- Regression tests added in `home_screen_test.dart` (hide-empty + dedup + distinct-sponsored renders); full home suite green. Screenshot: `8c12-home-polish-light.png`.

## 9. Post-acceptance Doctors dark-mode fix (10 December 2026, founder-reported)

`DoctorDirectoryScreen` (and Doctor Profile body) were hard-coded light (`pearlWhite` scaffold, white cards, fixed ink colors) and ignored dark mode. Converted to `context.abashyaka.*` palette tokens: scaffold `canvas`, search field + cards `card`, borders `border`, headings/names `textPrimary`, subtitles `textSecondary`, accents `accent`/`accentSurface`; the teal gradient header, selected-chip teal fill, and white-on-teal text are intentionally unchanged (correct in both modes). New dark-mode widget test in `doctor_transport_integrity_test.dart` asserts the dark canvas background and primary text color. Verified on `emulator-5554` in night mode (APK `ba469f78…`): dark slate background, readable tiles/cards — screenshot `8c12-doctors-directory-dark.png`; night mode restored after capture.
