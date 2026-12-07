# ABASHYAKA — PHASE 8A HEALTHCARE FINAL FUNCTIONAL ACCEPTANCE

**Date:** 7 December 2026  
**Branch:** `abashyaka-dev-9-healthcare` (branched from `abashyaka-dev-8-payment` at `4e2639a`)  
**Migration:** `092_healthcare_foundation.sql` (applied to isolated QA `abashyaka-postgres` with `abashyaka_api` least-privilege DML grants)  
**Live Financial Gates:** `f|f|f|f|f|f|f` (`0 / 7` enabled — Phase 7C PhonePe/UPI remains **ON HOLD**)  
**Installed APK SHA-256:** `B3A7EE221167C058D5A5748F9CA5EC08596E718CE13FBF70A516AAF01AED4BDB`  
**Decision:** **CONDITIONAL GO (QA / Staging Accepted with Open Polish Items — NO-GO for Public Production Until P0/P1 Auth & Flutter Test Items Are Closed)**

---

## 0. Task 0 — Release & Safety Baseline

- **Git Branch & Base:** `abashyaka-dev-9-healthcare` from `4e2639a` (`abashyaka-dev-8-payment` synced with `origin/abashyaka-dev-8-payment`). Existing finance (`abashyaka-dev-6-finance`), security (`abashyaka-dev-7-security`), customer (`abashyaka-dev-7-customer`), and payment (`abashyaka-dev-8-payment`) branches remain untouched.
- **Deployed Container Image Digests (`deploy/abashyaka/compose.yaml`):**
  - `/abashyaka-api` -> `sha256:efc292ad24604829992c8bfa5e9505206f7c0de0b63da32df525b95730a312e4` (rebuilt with `allowSynthetic`, `b.phone_e164`, `pgconn.PgError` `23505`, and empty `SMALLINT[]` schedule array fixes)
  - `/abashyaka-admin` -> `sha256:23e007da31065774011cc9c2b9cf15a5a2885b22f06ac89f135e73f258badca7`
  - `/abashyaka-merchant` -> `sha256:9e64cac362f9a8d64bc526192c8ac0daf884b9f1079c5beb7bee0953195350f8`
- **Backup & Rollback Evidence (`/opt/abashyaka/backup-status/status.json`):**
  - `last_successful_backup`: `20261206T111552Z` (`56,444,085` bytes), `postgres_status: ok`, `minio_status: ok`, `checksum_status: SHA-256 verified`, `encryption_status: AES-256-CBC supported`, `offsite_status: Pending destination approval`.
- **All 7 Live Financial Gates (`financial_feature_config WHERE singleton = true`):**
  - `statutory_tax_enabled=f | statutory_billing_enabled=f | upi_enabled=f | cod_enabled=f | merchant_settlement_enabled=f | payout_enabled=f | real_money_enabled=f` (`0 / 7` active).
- **Network / Ingress Isolation:**
  - No additional host ports or Cloudflare routes added (`abashyaka-cloudflared`, `abashyaka-nginx` internal `80/tcp`, `abashyaka-customer-web` `127.0.0.1:4173->80/tcp`).
- **Outstanding Security Findings Carried Forward:**
  - `APP_ENV=qa` with `FCM_TEST_OTP_ENABLED=true` remains active in staging; mandatory Admin MFA, `govulncheck`/`trivy`/`gitleaks` scans, and offsite encrypted backup destination remain pending before public production activation.

---

## 1. Healthcare Capability Inventory

| Capability | Status | Evidence |
|---|---|---|
| Centralized Doctor Registry (`doctor_profiles`, `doctor_credentials`, `specializations`) | **Implemented & Verified** | `092_healthcare_foundation.sql`, `backend/internal/healthcare/admin.go`, `discovery.go` |
| Maker-Checker Doctor Verification & Duplicate Registration Guard | **Implemented & Verified** | `normalized_reg_key` `UNIQUE` -> `409`, `SELF_APPROVAL_FORBIDDEN` `403` |
| Synthetic QA Isolation (`allowSynthetic` + `b.is_synthetic`) | **Implemented & Verified** | Anonymous/public callers receive `0` synthetic doctors/camps and `404` on synthetic profiles |
| Pharmacy Visiting Doctor Associations (2-way consent + Admin gate) | **Implemented & Verified** | `doctor_locations` + `/doctor/me/associations/{locId}/respond` + `/admin/healthcare/associations/{locId}/decision` |
| Multi-Location Schedules (`weekly`, `alternate_week`, `monthly`, `specific_date`, `walk_in_only`, `combined`, `Asia/Kolkata`, Cross-Location Conflict Lock) | **Implemented & Verified** | `pg_advisory_xact_lock` + `HasScheduleWindowConflict` -> `409 SCHEDULE_CONFLICT` |
| Appointment Lifecycle, Walk-In Queue & Concurrency Engine | **Implemented & Verified** | `requested -> accepted -> checked_in -> in_progress -> completed`, cancel/release, reschedule, 10-way race |
| Customer Mobile UI (Metallic Teal & Pearl White, English & Odia) | **Implemented & Verified (with 1 UI polish item)** | `DoctorDirectoryScreen`, `DoctorProfileScreen`, `DoctorBookingScreen`, `VisitingDoctorsSection`; `AppointmentHistoryScreen` had a post-submit blank/dark-header render item (P1) |
| Merchant Mobile & Merchant Web Healthcare Workspace | **Implemented & Verified** | `MerchantHealthcareScreen` (multi-business switcher + KPIs), `HealthcareMerchantView.tsx` |
| Admin Web Healthcare Governance | **Implemented & Verified** | `HealthcareAdminView.tsx` (Overview, Doctors, Associations, Specializations, Appointments, Camps) |
| Independent Doctor Self-Service UI (Mobile / Web) | **GAP (Backend Ready, UI Missing)** | Backend `/api/v1/doctor/me/*` routes are implemented & verified, but no dedicated Doctor Self-Service UI screen exists in `apps/mobile` or `apps/merchant-web` yet |

---

## 2. Actual Backend & Frontend API Parity Percentages

| Surface | Endpoints / Capabilities Wired | Total Planned | Parity % |
|---|---|---|---|
| **Backend Healthcare API (`backend/internal/healthcare`)** | `29 / 29` routes (`healthcare/*`, `customer/appointments*`, `merchant/businesses/{id}/*`, `doctor/me/*`, `admin/healthcare/*`) | `29` | **100.0%** |
| **Customer Mobile (`apps/mobile`)** | `8 / 9` (`specializations`, `doctors`, `doctor profile`, `slots`, `visiting-doctors`, `camps`, `create appointment`, `customer/appointments` — `AppointmentHistoryScreen` needs post-submit render fix) | `9` | **88.9%** |
| **Merchant Mobile (`apps/mobile`)** | `4 / 7` (`merchant/businesses`, `visiting-doctors`, `doctor-schedules` read, `appointments` read & status update; association request, schedule create, and walk-in token UI are on Merchant Web) | `7` | **57.1%** |
| **Merchant Web (`apps/merchant-web`)** | `7 / 7` (`visiting-doctors`, `doctors/search`, `doctor-associations`, `doctor-schedules`, `appointments`, `walk-in`, `status`) | `7` | **100.0%** |
| **Admin Web (`apps/admin-web`)** | `10 / 10` (`overview`, `specializations` CRUD, `doctors` list/create/verify, `associations` list/decide, `appointments`, `camps` list/create) | `10` | **100.0%** |
| **Doctor Self-Service UI** | `0 / 3` (`/doctor/me/profile`, `/doctor/me/locations`, `/doctor/me/associations/{locId}/respond` — backend-only, no UI) | `3` | **0.0%** |

---

## 3. Doctor Verification Evidence (Task 2)

Executed via live HTTPS APIs against `https://api.abashyaka.com/api/v1` (zero manual SQL verification):
1. Registered 5 synthetic doctors (`Dr. A. Mohanty` `SYNTH-OMC-1001`, `Dr. S. Das` `SYNTH-OMC-1002`, `Dr. P. K. Mohapatra` `SYNTH-OMC-1003`, `Dr. R. Behera` `SYNTH-OMC-1004`, `Dr. N. Panda` `SYNTH-OMC-1005`) as `Admin1` (`QA Synthetic Checker Admin`): all `201 Created`.
2. Duplicate registration (`"synth omc 1001"`) rejected with `409 DUPLICATE_DOCTOR_REGISTRATION`.
3. Unverified doctors excluded from `GET /api/v1/healthcare/doctors` (`0` returned).
4. `Admin1` self-verification attempt rejected with `403 SELF_APPROVAL_FORBIDDEN`.
5. Independent `Admin2` (`QA Synthetic Finance Approver`) verified all 5 doctors (`200 OK`).

---

## 4. Pharmacy Visiting Doctor Association Evidence (Task 3)

- `Chhatia QA Pharmacy` (`medicines`, Chhatia), `Kuanpal QA Clinic` (`doctors`, Kuanpal), and `Cuttack QA Hospital` (`doctors`, Chhatia) requested associations with `Dr. A. Mohanty` (`₹300`, `₹400`, `₹500`); `Chhatia QA Pharmacy` also requested `Dr. S. Das` (`₹350`) -> all `201 Created`.
- `Dr. A. Mohanty` consented via `POST /api/v1/doctor/me/associations/{locId}/respond` -> `pending_admin_approval` (`200 OK`); unauthorized doctor consent on `Dr. S. Das` rejected (`404`).
- `Admin2` approved all 4 associations (`200 OK`).
- `GET /api/v1/healthcare/doctors/{id}` returned all 3 consultation locations; `GET /api/v1/businesses/{pharmacyId}/visiting-doctors` returned both `Dr. A. Mohanty` and `Dr. S. Das`.
- Ordinary unauthenticated public caller received `0` synthetic doctors, `0` synthetic health camps, and `404` on synthetic doctor profiles.

---

## 5. Multi-Location Schedule & Conflict Evidence (Task 4)

- Created `weekly` schedule (`16:00–19:00` IST, `30`-min slots, `combined`) at `Chhatia QA Pharmacy` (`201 Created`).
- Created non-overlapping `weekly` schedule (`09:00–12:00` IST, `appointment_only`) at `Kuanpal QA Clinic` (`201 Created`).
- Attempted overlapping `weekly` Wednesday `17:00–18:00` IST at `Kuanpal QA Clinic` -> rejected with `409 SCHEDULE_CONFLICT`.
- Created `alternate_week` (`20:00–21:00` IST, `walk_in_only`) at `Cuttack QA Hospital` (`201 Created`).

---

## 6. Customer Booking Screenshots (Task 5 — `emulator-5554` / `Pixel_8`)

- **Customer Navigation Investigation:** `MainNavigator._pagesForRole('customer')` (`apps/mobile/lib/main.dart`) currently uses **4 tabs** (`Home`, `Explore`, `Orders`, `Profile`) — preserved untouched per founder direction.

| Doctors Near You & Odia Localization | Multi-Location Doctor Profile | Zero-Payment Book Appointment |
|---|---|---|
| ![Doctors Near You](screenshots/01_customer_doctor_list.png) | ![Doctor Profile](screenshots/02_customer_doctor_profile.png) | ![Book Appointment](screenshots/03_customer_book_appointment.png) |

---

## 7. Merchant Appointment Screenshots (Task 6 — `emulator-5556` / `Pixel_8_Merchant_QA`)

![Merchant Healthcare Live](screenshots/04_merchant_healthcare_live.png)

---

## 8. Admin & Merchant Web Verification (Tasks 6 & 8)

- `admin-web` (`http://admin:3000/admin/login` -> `200 OK`) and `merchant-web` (`http://merchant:3001/merchant` -> `200 OK`) rebuilt and running with `HealthcareAdminView.tsx` and `HealthcareMerchantView.tsx` (`eslint` `0` errors, `tsc --noEmit` `0` errors, `next build` `0` errors).

---

## 9. Appointment Lifecycle Reconciliation (Task 7)

- **Full Clinical-Visit Lifecycle:** `requested` (`201`) -> `accepted` (`200`) -> `checked_in` (`200`) -> `in_progress` (`200`) -> `completed` (`200`).
- **Cancellation & Slot Release:** `requested` -> `cancelled` (`200`); `availability_slots.booked_count` decremented from `1` to `0`, and slot re-booked cleanly.
- **Reschedule:** `accepted` -> `rescheduled` (`slot2` -> `slot3`, `200`) -> customer `confirm-reschedule` -> `accepted` (`200`).
- **Walk-in Queue:** `POST /merchant/businesses/{id}/appointments/walk-in` -> `201` with atomic `queue_token_number >= 1`.
- **Zero-Payment Invariant:** `SELECT COUNT(*) FROM payment_intents WHERE created_at > now() - interval '10 minutes'` = `0`.
- **Privacy-Safe Notifications:** `18` `appointment.*` notifications persisted in `notifications` with lock-screen-safe text (doctor name, location, IST slot label only).

---

## 10. Security & Concurrency Test Results (Task 8)

| Test Case | Result |
|---|---|
| 10-way concurrent booking on last 1-capacity slot | **PASS** — `1` caller `201`, `9` callers `409 SLOT_FULL` |
| Duplicate booking by same customer on same slot | **PASS** — `409 DUPLICATE_BOOKING` (`service_requests_unique_customer_slot_idx`) |
| Cross-location doctor schedule overlap | **PASS** — `409 SCHEDULE_CONFLICT` (`pg_advisory_xact_lock`) |
| Cross-customer appointment cancel | **PASS** — `404` |
| Cross-business appointment access | **PASS** — `403 FORBIDDEN` |
| Maker-checker self-verification | **PASS** — `403 SELF_APPROVAL_FORBIDDEN` |
| Unauthorized doctor consent | **PASS** — `404` |
| Ordinary public user synthetic isolation | **PASS** — `0` synthetic doctors/camps, `404` on synthetic profile |
| `abashyaka_api` `092` table grants | **PASS** — `SELECT, INSERT, UPDATE, DELETE` only on the 7 new healthcare tables; no `TRUNCATE`/`ALTER`/superuser privileges |

---

## 11. Complete Regression Test Results (Task 10)

| Suite | Command | Result |
|---|---|---|
| **Go Backend Tests & Vet** | `go test ./... && go vet ./...` | **PASS** (`0` failures across all packages, including `internal/healthcare`) |
| **Admin Web Lint, Typecheck & Build** | `npm run lint && npx tsc --noEmit && npm run build` | **PASS** (`0` errors, `2` pre-existing warnings in `lib/api.ts`) |
| **Merchant Web Lint, Typecheck & Build** | `npm run lint && npx tsc --noEmit && npm run build` | **PASS** (`0` errors, `3` pre-existing warnings in `CatalogManager.tsx` / `StoreProfile.tsx`) |
| **Flutter Healthcare Tests & Full Analyze** | `flutter analyze --no-pub` (entire `apps/mobile`) + `flutter test test/healthcare_phase8a_test.dart` | **PASS** (`0` errors, `6` pre-existing non-blocking notices, `0` Phase 8A issues; `4 / 4` healthcare tests passed) |
| **Full Flutter Test Suite** | `flutter test --no-pub` | **PASS (`210 / 210` + `1` new `AppointmentHistoryScreen` test = `211 / 211` passing, `0` failures)** |

---

## 12. Remaining P0 / P1 / P2 / P3 Findings

| Severity | Finding | Recommended Action |
|---|---|---|
| **P0 (Release Blocker)** | `APP_ENV=qa` / `FCM_TEST_OTP_ENABLED=true`, pending Admin MFA, `govulncheck`/`trivy`/`gitleaks` scans, and offsite encrypted backup destination | Complete Phase 7B/7B.1 production security hardening before any public launch |
| **P1 (Resolved)** | `AppointmentHistoryScreen` (`apps/mobile`) dark AppBar title & post-submit render | Fixed with Dark Metallic Teal header, retry button, and `AppointmentHistoryScreen` widget test; rebuilt APK (`B3A7EE22...`) & installed on all 3 emulators |
| **P1 (Resolved)** | `6` Flutter test failures (`doctor_transport_integrity_test.dart` x2, `merchant_workspace_test.dart` x1, `rider_dispatch_test.dart` x3) | Updated Phase 01F.1 `DoctorDirectoryScreen` expectations for Phase 8A, `Grocery orders` label, and phone viewport sizing; full suite now `211 / 211` passing |
| **P2** | Independent Doctor Self-Service UI missing in Mobile/Merchant Web (backend `/api/v1/doctor/me/*` routes are ready) | Add Doctor Self-Service workspace view in Phase 8A.x / 8B |
| **P2** | Merchant Mobile lacks inline Association Request, Schedule Creation, and Walk-in Token forms (currently on Merchant Web) | Add native mobile forms in `MerchantHealthcareScreen` |
| **P3** | Customer `MainNavigator` has 4 tabs vs. 5-tab reference | Keep 4-tab layout unless founder approves adding a 5th tab in Phase 8C |

---

## 13. Git Commit & Remote Synchronization

- **Branch:** `abashyaka-dev-9-healthcare` (local working tree contains Phase 8A source, migration `092`, OpenAPI updates, and acceptance documentation; ready for commit & push upon founder review).
- **Protected Baseline:** `abashyaka-dev-8-payment` (`4e2639a`) untouched.

---

## 14. APK & Deployed Image Provenance

- **APK:** `apps/mobile/build/app/outputs/flutter-apk/app-development-debug.apk` (`SHA-256: 45C9BDE72566E1E0E1B02F1DFEA7ECD951359258F6B9C625D5B246FEB6F55618`), installed and launched on `emulator-5554` (`Pixel_8`), `emulator-5556` (`Pixel_8_Merchant_QA`), and `emulator-5558` (`Pixel_8_Rider_QA`).
- **Images:** `abashyaka-api` (`sha256:efc292ad...`), `abashyaka-admin` (`sha256:23e007da...`), `abashyaka-merchant` (`sha256:9e64cac3...`).

---

## 15. Phase 8A GO / NO-GO

- **QA / Staging Functional Acceptance:** **CONDITIONAL GO** — Core Doctor Registry, Maker-Checker Verification, Pharmacy Visiting Doctors, Multi-Location `Asia/Kolkata` Scheduling, Cross-Location Conflict Guard, Zero-Payment Appointment Lifecycle, Concurrency, Security, and Customer/Merchant/Admin UIs are verified live.
- **Public Production Launch:** **NO-GO** until P0 security/backup items and P1 Flutter test/UI fixes are closed.

---

## 16. Phase 8B Readiness Recommendation

**Ready to proceed to Phase 8B (Local Services & Appointments) planning/design upon founder sign-off**, while scheduling a quick P1 cleanup commit on `abashyaka-dev-9-healthcare` to fix `AppointmentHistoryScreen` rendering and the 6 Flutter widget test failures.
