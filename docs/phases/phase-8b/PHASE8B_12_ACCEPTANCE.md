# ABASHYAKA — PHASE 8B.12 E2E Acceptance: Synthetic Scenarios, Migration Apply Policy & Phase 8B Close-Out

**Date:** 11 December 2026
**Branch:** `abashyaka-dev-10-services`
**Predecessor:** Stage 8B.11 (`PHASE8B_11_LOCALIZATION.md`)
**Status:** **PARTIAL — automated acceptance PASS; live authenticated smoke and full device flows blocked (documented below); migrations 093–099 applied to the development database only**

**Post-acceptance fixes (11 Dec 2026, same day):**
1. The deployed Admin Local Services tab failed with `500 Unable to load service requests` on `/admin/local-services/overview`. Root cause: the 8B.9 admin queries referenced `service_category_slug` on `service_requests`, but migration 095 adds that column to **`services`** — the fixture had been (wrongly) given a matching column on `service_requests`, hiding the bug. Fixed by joining `services` via `service_id` in both the overview breakdown and the requests list, removing the phantom fixture column, and re-seeding the test through real `services` rows. `TestAdminLocalServices` passes against the corrected schema; `abashyaka-api` rebuilt/redeployed in place and verified live.
3. The requests list then still 500'd: all 8 legacy dev rows have **NULL `description`**, which failed the scan into a plain `string`. Fixed with `COALESCE` on every nullable text column across all four admin list handlers (requests/quotations/reviews/professionals), plus a NULL-description regression row in the test. Also cleaned a `go vet` warning in the 8B.10 test. API rebuilt/redeployed again (healthy; endpoints return 401 unauthenticated as expected, not 500).
4. **`SLOT_REQUIRED` product bug fixed (11 Dec 2026):** `POST /businesses/{id}/requests` rejected any `requested_for` without a persisted `slot_id` — the exact payload the Flutter date picker sends — blocking real bookings. The handler now accepts a free-form RFC3339 future timestamp (validated: parseable + future, else 400), stores it as the request's `requested_for` with a NULL slot, and leaves slot-capacity reservation untouched for slot-backed bookings. Regression test `TestCreateRequestFreeFormRequestedFor` covers future/past/garbage/absent timestamps. API rebuilt/redeployed in place; full Go suite shows only the 4 pre-existing failures.

Merchant/Admin web containers were also rebuilt/redeployed this day (they had been running pre-8B images from 7 Dec).

---

## 1. Environment & constraints honored

- **No new containers were created.** One incident to record honestly: an initial `docker compose -f docker-compose.yml build api` (root compose, `grepmind_*` names) started a parallel `grepmind_api/postgres/minio` set; it was stopped and removed in the same session, and the running stack was verified untouched and healthy. The actual rebuild used the authoritative deployment compose (`deploy/abashyaka/compose.yaml`, project `abashyaka`) for the `api` service only.
- **No alternate compose files** (`docker-compose.test.yml`/`staging.yml`) were used for any runtime validation. Automated tests ran against the pre-existing disposable test database only.
- **No Cloudflare changes.** The tunnel and the 8 running `abashyaka-*` containers were not recreated (only `abashyaka-api` was rebuilt/redeployed in place, same container name).

### Emulator identity (Windows host ADB)

| Role | AVD | Serial (actual) | APK install | Launch → role screen |
|---|---|---|---|---|
| Customer | `Pixel_8` | `emulator-5554` | PASS | PASS — "Choose Your Role" |
| Merchant | `Pixel_8_Merchant_QA` | `emulator-5558` | PASS | PASS — "Choose Your Role" |
| Rider | `Pixel_8_Rider_QA` | `emulator-5556` | PASS (retry; first attempt missed) | PASS — "Choose Your Role" |

Note: the Customer serial is **5554** this session, not 5560 as in earlier records — recorded as observed, per AGENTS.md.

### APK identity

Built with the authoritative AGENTS.md command (`--flavor development`, `API_BASE_URL=https://api.abashyaka.com`, FCM test OTP enabled):

- APK: `apps/mobile/build/app/outputs/flutter-apk/app-development-debug.apk` (234 MB)
- SHA-256: `64a87ac6681201b4634cc0f7f9db0835a9532a14f7d9881abc51a62cef8202c2`
- Package: `com.abashyaka.app.dev`, versionCode `1`, versionName `1.0.0` — identical on all three emulators (`dumpsys package` verified).
- Screenshots captured on all three devices at the role-selection screen (in this session's evidence, not committed as phase artifacts).

**Authenticated device flows were not completed** — see §4 blockers. No OTPs were weakened, printed, or bypassed; no production identities were used.

---

## 2. Scenario evidence matrix (audit §16)

| # | Scenario | Automated (Go/Flutter) | Live stack | Device |
|---|---|---|---|---|
| 1 | Electrician fixed-price appointment | ✓ categories + create-request suites | schema live (`electrician` seeded) | — |
| 2 | Plumber urgent service request | ✓ lifecycle suite | schema live | — |
| 3 | AC inspection → quotation | ✓ `TestServiceQuotationLifecycle`, `TestMerchantEvidenceAndTechnicianAssignment` | schema live | — |
| 4 | Carpenter custom quotation + revision | ✓ quotation lifecycle (reject→revise) | schema live | — |
| 5 | Beauty salon location appointment | ✓ lifecycle/reschedule suites | schema live | — |
| 6 | Multi-technician agency assignment | ✓ assignment tests (8B.8) | schema live (099) | — |
| 7 | Quotation rejection → revised version | ✓ quotation lifecycle | schema live | widget-tested (8B.8) |
| 8 | Cancellation & rescheduling | ✓ customer actions suite | schema live | — |
| 9 | Concurrent last-slot booking (one success) | ✓ **new `TestConcurrentLastSlotBooking`** — exactly 1×201, 1×conflict, `booked_count=1` | — | — |
| 10 | Completion + customer review | ✓ actions suite (review) + evidence tests | schema live (098/099) | — |
| 11 | Cross-business / cross-customer denial | ✓ security integration suite + quotation access tests | — | — |
| 12 | Financial isolation (zero intents, gates `f`) | ✓ **new `TestServiceFinancialIsolation`** — zero `payment_intents` for the flow's users; live-money gates (payout/statutory/UPI/COD/settlement/real-money) remain disabled | `payment_intents` table exists in dev DB | — |

Widget-level UI evidence: 8B.6–8B.11 suites (234 tests) cover hub/detail/request/status/merchant flows incl. quotation submit, evidence sheet, technician assign, and EN/OR rendering.

---

## 3. Executed checks (11 December 2026)

| Check | Result |
|---|---|
| Migration audit (additive-only grep over 093–099) | No `DROP TABLE`/`DROP COLUMN`/`TRUNCATE`/`DELETE`; only two intended `DROP CONSTRAINT` swaps (095 price consistency, 096 status CHECK widening) |
| Pre-apply `pg_dump` backup of running dev DB | ✓ (`abashyaka-pre-8b12.dump`, 1.4 MB) |
| Apply 093→099 to running **development** DB | **PASS** — 24 active categories seeded; status CHECK now lists all 19 lifecycle/healthcare statuses incl. pre-existing `completed` rows |
| Rebuild + redeploy `abashyaka-api` only (deployment compose) | **PASS** — healthy; `GET /api/v1/services/categories` returns the 24 trades |
| New `TestConcurrentLastSlotBooking` + `TestServiceFinancialIsolation` | **PASS** |
| Full Go suite (`go test ./cmd/api/`, disposable DSN) | **4 pre-existing HEAD failures only** (retail pickup, ownership/tenancy, platform checkout idempotency, platform fulfillment) |
| Flutter targeted suites (localization, 8B.8 merchant, customer actions/status, order history, healthcare 8A) | **35/35 PASS** |
| Full `flutter test` (run at 8B.11) | **234/234 PASS** |
| Merchant Web + Admin Web `typecheck`/`build` (8B.8/8B.9) | **PASS** (unchanged code since) |
| OpenAPI parse | **300 paths**, CRLF preserved |
| APK build + install on 3 emulators + launch screenshots | **PASS** (see §1) |

---

## 4. Blockers (why PARTIAL, not PASS)

1. **Live authenticated smoke (Phase 3)** — the running stack has `QA_OTP_DELIVERY_ENABLED=false`, `SMS_PROVIDER=stub`, `APP_ENV=qa`, and `otp_codes` stores only hashes. Driving the request→quotation→evidence→review flow over HTTP requires either (a) enabling QA OTP delivery on the running stack, or (b) an isolated QA API — both are changes to shared configuration that need a separate approval decision, and neither was done in this stage. Unauthenticated surface checks that *were* possible passed (categories endpoint live).
2. **Authenticated device flows (Phase 4)** — same root cause: reaching Customer Home / Merchant Workspace requires an OTP login, and the scoped QA inbox reader (`scripts/qa/…`, per AUTH-OTP-01/02) is bound to the isolated QA runtime (run-id/capability), which the running stack does not use. Launch + install + role-screen evidence is complete; login-dependent flows are not.
3. **Rider device** — installed and launched for completeness; pure-services acceptance does not require Rider flows (audit §16).

No step weakened OTP verification, minted tokens, used production identities, or fabricated evidence. Per AGENTS.md stop conditions, this stage therefore reports **PARTIAL**.

---

## 5. Migration apply policy (093–099)

**Current state:** applied to the **development** database (`abashyaka-postgres`) on 11 December 2026, after a full `pg_dump` backup and additive-only audit. **Production: not applied. Shared QA: not applied.**

Promotion criteria for any further environment:

1. Fresh `pg_dump` backup (custom format) + restore drill verified before applying.
2. Additive-only re-audit of the migration files (grep for `DROP TABLE/COLUMN`, `TRUNCATE`, `DELETE`, `RENAME`; constraint swaps reviewed against live data — 096's CHECK widening was validated safe here because it only *adds* statuses).
3. Apply in numeric order in a single maintenance window; keep the API container on the previous image until schema checks pass.
4. Verify: seeded reference data counts, CHECK constraint definitions, and one authenticated read per new endpoint.
5. Rollback = restore the pre-apply dump (additive migrations have no safe down-path in place).

The accidental parallel-stack start (see §1) is recorded as a process lesson: identify the compose project from `docker inspect` labels before building anything.

---

## 6. Phase 8B verdict

| Stage | Deliverable | State |
|---|---|---|
| 8B.1 | Audit + founder decisions | Complete |
| 8B.2 | Migrations 093–095 + seeds | Complete; **applied to dev in 8B.12** |
| 8B.3 | Category master APIs | Complete |
| 8B.4 | Lifecycle migration 096 + transitions | Complete; applied 8B.12 |
| 8B.5 | Quotation engine 097 | Complete; applied 8B.12 |
| 8B.6 | Customer mobile hub/detail/request | Complete |
| 8B.7 | Customer tracking/reviews/disputes (098) | Complete; applied 8B.12 |
| 8B.8 | Merchant Android + Web parity (099) | Complete; applied 8B.12 |
| 8B.9 | Admin Web Local Services (14 menus) | Complete |
| 8B.10 | Notification matrix + privacy | Complete |
| 8B.11 | EN/OR localization + regression | Complete |
| 8B.12 | Acceptance | **PARTIAL** (§4) |

**Phase 8B code is complete and automated-acceptance green.** Full acceptance (live authenticated smoke + device flows) remains open pending one decision: enable the scoped QA OTP path on a QA-profile runtime (or accept the automated + launch evidence as the acceptance basis).

## Recommended next task

Decide the QA-runtime path for the outstanding live checks (enable `QA_OTP_DELIVERY_ENABLED` with the scoped inbox on the dev stack, or stand up the isolated QA profile), then close 8B.12 with the authenticated smoke. Separately, the pre-existing `SLOT_REQUIRED` customer-date-picker bug remains the top known product defect — recommend fixing it before any production promotion of 093–099.
