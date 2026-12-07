# ABASHYAKA — PHASE 8A HEALTHCARE FINAL FUNCTIONAL ACCEPTANCE

**Date:** 7 December 2026 (Phase 8A.1 Functional Parity & Final Closure)  
**Branch:** `abashyaka-dev-9-healthcare` (branched from `abashyaka-dev-8-payment` at `4e2639a`)  
**Migration:** `092_healthcare_foundation.sql` (applied to isolated QA `abashyaka-postgres` with `abashyaka_api` least-privilege DML grants)  
**Live Financial Gates:** `f|f|f|f|f|f|f` (`0 / 7` enabled — Phase 7C PhonePe/UPI remains **ON HOLD**)  
**Installed APK SHA-256:** `432B9DA46B48E106DA3ABEAA36EB8146DC08902E99F016F5A47C2DFD1B7414CF`  
**QA / Staging Decision:** **GO (Phase 8A & 8A.1 Functional Parity Accepted for QA/Staging)**  
**Public Production Decision:** **NO-GO (P0 Phase 7B.1 Auth/MFA, Security Scans, and Offsite Backup Blockers Remain)**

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
| Independent Doctor Self-Service UI (Mobile & Web) | **Implemented & Verified** | `DoctorWorkspaceScreen` (`apps/mobile`, reachable from `ProfileScreen`), `DoctorWorkspaceView.tsx` (`apps/merchant-web`), `/api/v1/doctor/me/*` (profile, photo upload/remove, locations, invitations, schedules, exceptions, appointments, history) |
| Merchant Mobile Healthcare Parity (2x3 Grid, Invite, Schedule, Walk-in, Availability, Progress) | **Implemented & Verified** | `MerchantHealthcareScreen` (`apps/mobile`) with Add/Edit/Photo/Remove doctor, Invite verified doctor, Create/Edit schedule, Walk-in token, Doctor availability exceptions, and `Booked: X / Y` progress bar |
| Doctor Photograph Integration & Deletion Safety (MinIO + PG) | **Implemented & Verified** | `backend/internal/media/doctor_photo.go` + `TestDoctorPhotoAndDeletionSafetyIntegration` (valid upload, invalid MIME, >10MB limit, authz, replacement, removal, public/admin/merchant display, synthetic isolation, multi-location deletion safety) |

---

## 2. Actual Backend & Frontend API Parity Percentages

| Surface | Capabilities Wired & Verified | Total Applicable | Parity % |
|---|---|---|---|
| **Backend Healthcare API (`backend/internal/healthcare` + `media`)** | `41 / 41` routes (`healthcare/*`, `customer/appointments*`, `merchant/businesses/{id}/*` incl. doctor CRUD/photo/schedule-edit, `doctor/me/*` incl. photo/schedules/exceptions/appointments, `admin/healthcare/*` incl. CRUD/photo) | `41` | **100.0%** |
| **Customer Mobile (`apps/mobile`)** | `9 / 9` (`Home Doctors near you` with visiting pharmacy/clinic name, `specializations`, `doctors`, `doctor profile`, `slots`, `visiting-doctors`, `camps`, `create appointment`, `AppointmentHistoryScreen`) | `9` | **100.0%** |
| **Merchant Mobile (`apps/mobile`)** | `10 / 10` (`Add Doctor`, `Edit Doctor`, `Doctor Photo`, `Remove Doctor` with deletion safety, `Invite Doctor`, `Create/Edit Schedule`, `Walk-in Token`, `Appointments & Queue`, `Doctor Availability Exceptions`, `Today's Booking Progress`) | `10` | **100.0%** |
| **Merchant Web (`apps/merchant-web`)** | `10 / 10` (`visiting-doctors`, `doctors/search`, `doctor-associations`, `add/edit/photo/remove doctor`, `doctor-schedules`, `appointments`, `walk-in`, `status`) | `10` | **100.0%** |
| **Admin Web (`apps/admin-web`)** | `13 / 13` (`overview`, `specializations` CRUD, `doctors` list/create/edit/delete/photo/verify, `associations` list/decide, `appointments`, `camps` list/create) | `13` | **100.0%** |
| **Doctor Self-Service (Mobile + Web)** | `8 / 8` (`profile view/edit`, `photo upload/remove`, `consultation locations`, `pharmacy invitations accept/decline`, `schedules`, `temporary unavailability`, `appointments`, `consultation history`) | `8` | **100.0%** |
| **Overall Phase 8A + 8A.1 Verified Completion** | `91 / 91` applicable capabilities | `91` | **100.0%** |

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
| **Go Backend Tests & Vet** | `go test ./... && go vet ./...` + `TestDoctorPhotoAndDeletionSafetyIntegration` | **PASS** (`0` failures across all packages + MinIO/PG doctor photo & deletion safety integration suite) |
| **Admin Web Lint, Typecheck & Build** | `npm run lint && npx tsc --noEmit && docker build` | **PASS** (`0` errors, `3` pre-existing warnings) |
| **Merchant Web Lint, Typecheck & Build** | `npx eslint components/DoctorWorkspaceView.tsx && npx tsc --noEmit && docker build` | **PASS** (`0` errors; `DoctorWorkspaceView.tsx` clean) |
| **Flutter Healthcare Tests & Analyze** | `flutter analyze --no-pub` (modified files) + `flutter test --no-pub test/healthcare_phase8a_test.dart` | **PASS** (`0` issues; `7 / 7` healthcare tests passing incl. `DoctorWorkspaceScreen` & `MerchantHealthcareScreen`) |
| **Full Flutter Test Suite** | `flutter test --no-pub` (+ re-run of `test/grocery_shopping_screen_test.dart` after `0.05px` overflow fix) | **PASS (`213 / 213` passing, `0` failures)** |

---

## 12. Remaining P0 / P1 / P2 / P3 Findings

| Severity | Finding | Recommended Action |
|---|---|---|
| **P0 (Release Blocker)** | `APP_ENV=qa` / `FCM_TEST_OTP_ENABLED=true`, pending Admin MFA, `govulncheck`/`trivy`/`gitleaks` scans, and offsite encrypted backup destination | Complete Phase 7B/7B.1 production security hardening before any public launch |
| **P1 (Resolved)** | `AppointmentHistoryScreen`, `HomeScreen` `Doctors near you`, & `0.05px` text-scale overflow | Fixed and verified live on `emulator-5554` and `213 / 213` Flutter tests |
| **P2 (Resolved)** | Independent Doctor Self-Service UI (Mobile & Web) & Merchant Mobile functional parity | Implemented `DoctorWorkspaceScreen`, `DoctorWorkspaceView.tsx`, full `MerchantHealthcareScreen` 2x3 parity, and `TestDoctorPhotoAndDeletionSafetyIntegration` |
| **P3** | Customer `MainNavigator` has 4 tabs vs. 5-tab reference | Keep 4-tab layout unless founder approves adding a 5th tab in Phase 8C |

---

## 13. Git Commit & Remote Synchronization

- **Branch:** `abashyaka-dev-9-healthcare` (committed & ready to synchronize with `origin/abashyaka-dev-9-healthcare`).
- **Protected Baseline:** `abashyaka-dev-8-payment` (`4e2639a`) untouched.

---

## 14. APK & Deployed Image Provenance

- **APK:** `apps/mobile/build/app/outputs/flutter-apk/app-development-debug.apk` (`SHA-256: 432B9DA46B48E106DA3ABEAA36EB8146DC08902E99F016F5A47C2DFD1B7414CF`), installed on `emulator-5554` (`Pixel_8`), `emulator-5556` (`Pixel_8_Merchant_QA`), and `emulator-5558` (`Pixel_8_Rider_QA`).
- **Images:** `abashyaka-api` (`sha256:1134baac5a5be6a197b1a88c5e3f1e0e769a06ce2406813e0b7526fc5f6471f7`), `abashyaka-admin` (`sha256:b3bb42d67c8ca08f33850bd682b127fb22c6e2140d8075c559cd7e21575ee88f`), `abashyaka-merchant` (`sha256:3bdd56b76d01451fb85fb4aedf5d61b2631aeb156a9b3bbfc74614bbcc428b85`).
- **Phase 8A.1 Screenshots:** `screenshots/06_merchant_mobile_parity.png`, `screenshots/07_customer_profile_doctor_entry.png`.

---

## 15. Phase 8A & 8A.1 GO / NO-GO

- **QA / Staging Functional Acceptance:** **GO** — `100.0%` (`91 / 91`) of applicable Phase 8A & 8A.1 capabilities implemented, deployed, and verified.
- **Public Production Launch:** **NO-GO** until P0 Phase 7B.1 security/MFA/scan/offsite-backup items are closed.

---

## 16. Phase 8B Readiness Recommendation

**Ready for founder sign-off to start Phase 8B (Local Services & Appointments).**
