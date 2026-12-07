# ABASHYAKA — PHASE 8A DOCTORS & HEALTHCARE ARCHITECTURE AUDIT

**Date:** 7 December 2026  
**Baseline Branch:** `abashyaka-dev-8-payment` (`4e2639a`, synced with `origin/abashyaka-dev-8-payment`)  
**Proposed Healthcare Branch:** `abashyaka-dev-9-healthcare` (created from `4e2639a`; no source or DB mutations applied)  
**Latest Database Migration on Baseline:** `091_qa_accounting_policy_and_guard_fix.sql`  
**Live Financial Gates:** `f|f|f|f|f|f|f` (`0 / 7` enabled — Phase 7C PhonePe/UPI remains **ON HOLD**)  
**Status:** **ANALYSIS & ARCHITECTURE AUDIT ONLY — PENDING FOUNDER REVIEW BEFORE IMPLEMENTATION**

---

## 0. Task 0 — Baseline Preservation & Unresolved Security / Release Findings

### 0.1 Git Baseline & Branch Isolation
- **Verified Baseline:** `abashyaka-dev-8-payment` at commit `4e2639a` (*"Phase 7B.1: FCM OTP/notification event matrix, AB- order prefix, Rider Deliveries tabs & details, live Merchant/Rider dashboards"*), matching `origin/abashyaka-dev-8-payment`.
- **Preserved Branches (Untouched):** `abashyaka-dev-6-finance`, `abashyaka-dev-7-security`, `abashyaka-dev-7-customer`, `abashyaka-dev-8-payment`, `main`.
- **Healthcare Branch:** `abashyaka-dev-9-healthcare` branched cleanly from `4e2639a`.
- **Financial Engine & Live Gates:** All existing payment provider code, ledger tables, and the 7 live financial gates (`f|f|f|f|f|f|f`) remain untouched.

### 0.2 Unresolved Phase 7B / 7B.1 Security & Release Findings
Recorded from `docs/phases/phase-7b/PHASE7B_PRODUCTION_READINESS_REGISTER.md`, `docs/phases/phase-7b/PHASE7B_SECURITY_AUDIT.md`, and `docs/phases/phase-7b1/GAP_ANALYSIS_AND_REMEDIATION_PLAN.md`:
1. **Admin MFA (Deferred):** Mandatory Admin MFA for production financial activation is not yet enforced (`PHASE7B_SECURITY_AUDIT.md`).
2. **DB-Backed Auth/RBAC/BOLA Negative Suite:** Go unit tests pass, but the live DB-backed cross-tenant & maker-checker negative suite has not been executed (`PHASE7B_PRODUCTION_READINESS_REGISTER.md` #7).
3. **Security & Secret Scans Pending:** `govulncheck`, `trivy`, `gitleaks`, and full Flutter security scans are pending (`GAP_ANALYSIS_AND_REMEDIATION_PLAN.md` P2).
4. **Backup / DR Hardening:** Unattended `02:00 IST` backup verification, automated authenticated encryption in `abashyaka-backup.sh`, offline recovery key storage, offsite encrypted copy, PostgreSQL WAL archiving (`15m` RPO / PITR), and combined PG+MinIO+API recovery drill (`000003`/`000004`) remain pending (`PHASE7B_PRODUCTION_READINESS_REGISTER.md` #1–6, #9–10).
5. **Staging Finance & Historical Data:** Second Finance principal sign-offs pending for staging drafts (`b6677e59`, `d81cb5fd`, `3751c26a`, `6c63e9ee`); historical COD exception `GN-5C2620CF` (`86` paise TCS discrepancy) isolated but unresolved (`GAP_ANALYSIS_AND_REMEDIATION_PLAN.md` P1).
6. **Release Gate:** No new public functionality may be deployed to production while authentication/security release blockers remain unresolved.

---

## 1. Existing Healthcare Implementation Inventory

| Layer | Existing Asset / File | Current Capability | Gap / Limitation |
|---|---|---|---|
| **DB Categories** | `backend/migrations/001_core_schema.sql`, `054_business_category_taxonomy.sql` | Seeds `'medical'` (`Medical & Pharmacy`), `'medicines'` (`Medicines & Pharmacy`), `'doctors'` (`Doctors & Clinics`). | No specialization master table; no healthcare facility subtype (`pharmacy`, `clinic`, `hospital`, `polyclinic`, `health_camp`). |
| **DB Service Areas** | `backend/migrations/047_service_locations_and_interest_leads.sql` | `platform_delivery_localities.medicines_delivery_enabled` boolean. | No doctor/appointment discovery toggle per locality (uses `merchant_discovery_enabled`). |
| **DB Businesses & Profiles** | `001_core_schema.sql`, `012_merchant_availability.sql`, `089_merchant_premises_registration.sql` | `businesses` (`status`, `verification_status`, `time_zone='Asia/Kolkata'`), `professional_profiles`, `guard_merchant_premises_trigger` duplicate premises guard. | No centralized `doctor_profiles` table; a doctor visiting 3 pharmacies cannot exist as one canonical doctor identity across multiple `businesses`. |
| **DB Booking Engine** | `001_core_schema.sql`, `011_operational_bookings.sql`, `012_merchant_availability.sql` | `services`, `availability_slots`, `business_hours`, `business_availability_exceptions`, `service_requests`, `service_request_events`. | `service_requests` is business-scoped (`business_id`), not doctor+location scoped; no recurring schedule templates; no walk-in queue/token counter; no `checked_in`/`no_show`/`doctor_unavailable` statuses. |
| **Backend Discovery** | `backend/internal/discovery/category_filter.go`, `service.go` | `businessCategorySlugs` expands `medicines`/`medical` -> `["medicines","medical","pharmacy"]` and `doctors` -> `["doctors","doctor","clinic","hospital"]`. | Searches `businesses` only; cannot search doctors by specialization, language, or visiting pharmacy schedule. |
| **Backend Operations** | `backend/internal/operations/merchant_availability.go`, `backend/cmd/api/main.go`, `appointment_reschedule.go` | `FOR UPDATE` slot locking, deadlock-safe UUID-ordered reschedule, `Asia/Kolkata` local-to-UTC conversion, closed-date exception checks. | Slots are manual per-date intervals (`capacity 1..20`); no recurring weekly/alternate-week/monthly schedule generator or cross-location conflict guard. |
| **Backend Compliance** | `057_finance_compliance_and_tax_master.sql` | `compliance_licences` includes `licence_type = 'drug_licence'` with maker-checker `reviewed_by <> created_by`. | No doctor registration authority/number (NMC/OMC/SMC) verification workflow or private credential document ACLs. |
| **Flutter Customer** | `doctor_directory_screen.dart`, `pharmacy_marketplace_screen.dart`, `business_detail_screen.dart`, `booking_scheduler_screen.dart`, `service_request_status_screen.dart` | Basic clinic directory (`Call Clinic`, `View Details`), basic pharmacy list (`Call Store`, `View Store`), generic `BookingSchedulerScreen` & `ServiceRequestStatusScreen`. | `DoctorDirectoryScreen` shows explicit stub banner (*"Doctor consultation schedules are not available in this area yet"*). `PharmacyMarketplaceScreen` filter chips (`Home Delivery`, `24x7 Emergency`, `Ayurvedic & OTC`) are no-ops. No `Doctors available here` on pharmacy details. |
| **Flutter Merchant** | `merchant_workspace_screen.dart`, `merchant_availability_screen.dart`, `merchant_catalog_screen.dart` | Single-business `/merchant/profile` workspace, requests list, manual slot/exception management. | No multi-business switcher; no Visiting Doctors tab, Doctor Schedules, Walk-in Patient Queue, or doctor association requests. |
| **Merchant Web** | `apps/merchant-web/app/page.tsx`, `RequestsManager.tsx`, `AppointmentAvailability.tsx`, `RescheduleAppointment.tsx` | Multi-business switcher, RBAC (`owner`/`manager`/`staff`), manual slots, rescheduling, SSE chime. | No Visiting Doctors, Doctor Association Requests, multi-location schedules, or walk-in queue UI. |
| **Admin Web** | `apps/admin-web/components/AdminPortalClient.tsx`, `VerificationQueueView.tsx`, `AppUIControlView.tsx`, `BusinessComplianceView.tsx` | Business verification, `drug_licence` compliance review, `AppUIControlView` Home section labels (`doctors: 'Doctors near you'`), audit logs. | No Doctor Registry, Doctor Verification, Specialization Master, Doctor-Location Associations, Health Camps, or Appointment Operations view. |
| **Localization** | `apps/mobile/lib/core/theme/abashyaka_typography.dart` | `AbashyakaTypography.odiaScript` (`Locale('or')`) font helper. | No `flutter_localizations`, `.arb` files, or `l10n` codegen; all mobile strings are hardcoded English. |

---

## 2. Current Implementation Percentage (Evidence-Based)

| Domain | Estimated Readiness | Basis / Evidence |
|---|---|---|
| **Core Platform Infrastructure** (Auth, RBAC, Premises Guard, FCM, SSE, Compliance Framework) | **~80%** | `004_business_members.sql`, `057_finance_compliance_and_tax_master.sql`, `089_merchant_premises_registration.sql`, `internal/fcm/service.go`, `internal/notifications/hub.go`. |
| **Generic Appointment & Slot Engine** | **~55%** | `availability_slots` + `service_requests` + `service_request_events` + `merchant_availability.go` (`FOR UPDATE` concurrency & `Asia/Kolkata` timezone), but lacks doctor identity, recurring schedules, cross-location conflict detection, and walk-in queues. |
| **Doctor & Pharmacy Discovery (Customer Mobile)** | **~20%** | `doctor_directory_screen.dart` & `pharmacy_marketplace_screen.dart` exist as basic business-list stubs; `business_detail_screen.dart` handles `isDoctor` generic booking; no specialization grid, no multi-location doctor profile, no pharmacy visiting doctors. |
| **Healthcare Merchant Workflows (Mobile & Web)** | **~15%** | Generic `RequestsManager` / `AppointmentAvailability` exist on Web and Mobile; zero visiting-doctor association, multi-location schedule, or walk-in queue workflows. |
| **Admin Healthcare Governance** | **~10%** | `drug_licence` enum exists in `compliance_licences` and `doctors` label exists in `AppUIControlView`; zero doctor registry, verification, specialization master, or association moderation. |
| **Overall Phase 8A Healthcare Readiness** | **~30%** | Strong reusable foundation (booking transactions, timezone engine, RBAC, maker-checker, FCM/SSE, Metallic Teal UI), but healthcare-specific domain models and UIs are unbuilt. |

---

## 3. Reusable Backend Components

1. **Booking & Concurrency Engine (`backend/internal/operations/merchant_availability.go`, `backend/cmd/api/main.go`, `appointment_reschedule.go`)**:
   - `lockAuthorizedBusiness` (`FOR UPDATE OF b`)
   - `validateSlotWindow` & `localWallTime` (`Asia/Kolkata` DST/wall-clock validation -> UTC storage)
   - Transaction-safe `FOR UPDATE` slot reservation & UUID-ordered deadlock-free rescheduling
   - `service_request_events` immutable status audit trail (`011_operational_bookings.sql`)
2. **Business Registry & Premises Uniqueness (`001_core_schema.sql`, `014_business_claim_requests.sql`, `089_merchant_premises_registration.sql`)**:
   - `businesses` + `business_members` (`owner`, `manager`, `staff`) + `authorizeMerchantBusiness` (`view` / `manage` / `owner`)
   - `guard_merchant_premises_trigger` preventing duplicate clinic/pharmacy registrations at the same premises
   - `businessclaims.Service` for claiming pre-seeded clinics/pharmacies
3. **Maker-Checker & Compliance (`057_finance_compliance_and_tax_master.sql`, `internal/moderation/service.go`, `internal/financialaccess/service.go`)**:
   - `CHECK (reviewed_by IS NULL OR reviewed_by <> created_by)` maker-checker DB constraint pattern
   - `compliance_licences` (already supports `drug_licence`) & `compliance_audit_events` (immutable trigger)
   - `audit_logs` & `reports` moderation tables
4. **FCM & SSE (`internal/fcm/service.go`, `internal/notifications/hub.go`)**:
   - `Hub.Publish` with 10-minute in-memory event ID deduplication, `notifications` table persistence, SSE streaming with 15s heartbeat, and async FCM HTTP v1 delivery
   - `authorizeEventSubscription` and `authorizeNotificationScope`

---

## 4. Existing Database Tables & Proposed Additive Changes

**Rule:** All schema changes are **additive** (`092+` migrations). No existing `customer_orders`, `payments`, `financial_ledger`, or `service_requests` columns/constraints are broken.

### 4.1 Existing Tables Reused
- `users`, `user_roles` (`customer`, `merchant`, `professional`, `admin`, `rider`)
- `businesses`, `business_hours`, `business_availability_exceptions`, `business_members`, `business_claim_requests`, `merchant_application_details`
- `categories`, `services`, `availability_slots`, `service_requests`, `service_request_events`
- `compliance_licences`, `compliance_audit_events`, `reports`, `audit_logs`, `notifications`, `device_registrations`

### 4.2 Proposed Additive Tables & Columns

1. **`specializations` (Admin-managed Specialization Master)**
   - `id UUID PK`, `slug TEXT UNIQUE`, `name_en TEXT NOT NULL`, `name_or TEXT` (Odia), `icon_key TEXT NOT NULL`, `sort_order INT NOT NULL DEFAULT 100`, `is_active BOOLEAN NOT NULL DEFAULT true`, `created_at`, `updated_at`.
   - Replaces hardcoded Flutter specialization lists (per Screenshot 2 note: *"Admin should manage these specializations dynamically rather than hardcode them in Flutter"*).

2. **`doctor_profiles` (Centralized Verified Doctor Registry)**
   - `id UUID PK`, `user_id UUID UNIQUE REFERENCES users(id)` (nullable until claimed/linked, or required for independent doctors), `full_name TEXT NOT NULL`, `profile_photo_url TEXT`, `qualifications TEXT NOT NULL` (e.g., `MBBS, MD`), `primary_specialization_id UUID REFERENCES specializations(id)`, `secondary_specializations JSONB DEFAULT '[]'`, `registration_number TEXT NOT NULL`, `registration_authority TEXT NOT NULL` (e.g., `Odisha Council of Medical Registration`, `NMC`), `registration_year INT`, `normalized_reg_key TEXT GENERATED ALWAYS AS (upper(regexp_replace(registration_authority || '|' || registration_number, '[^[:alnum:]|]+', '', 'g'))) STORED UNIQUE`, `verification_status TEXT NOT NULL CHECK (verification_status IN ('draft','pending_verification','verified','rejected','suspended'))`, `verified_by UUID REFERENCES users(id)`, `verified_at TIMESTAMPTZ`, `experience_years INT CHECK (experience_years >= 0)`, `languages_spoken TEXT[] NOT NULL DEFAULT ARRAY['English','Odia']`, `bio TEXT`, `operational_status TEXT NOT NULL DEFAULT 'active' CHECK (operational_status IN ('active','unavailable','suspended'))`, `is_public_approved BOOLEAN NOT NULL DEFAULT false`, `created_at`, `updated_at`.
   - **Duplicate Prevention:** `UNIQUE (normalized_reg_key)` + advisory lock on registration submission.
   - **Maker-Checker:** `CHECK (verified_by IS NULL OR verified_by <> user_id)`.

3. **`doctor_credentials` (Private Credential Documents — Restricted Access)**
   - `id UUID PK`, `doctor_id UUID NOT NULL REFERENCES doctor_profiles(id) ON DELETE CASCADE`, `document_type TEXT NOT NULL CHECK (document_type IN ('medical_registration','degree_certificate','identity_proof','practice_authorization'))`, `storage_object_key TEXT NOT NULL` (private MinIO bucket, never public URL), `sha256_hash TEXT NOT NULL`, `status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','verified','rejected'))`, `reviewed_by UUID REFERENCES users(id)`, `reviewed_at TIMESTAMPTZ`, `rejection_reason TEXT`, `created_at`.

4. **`doctor_locations` (Multi-Location & Pharmacy Visiting Doctor Associations)**
   - `id UUID PK`, `doctor_id UUID NOT NULL REFERENCES doctor_profiles(id) ON DELETE CASCADE`, `business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE`, `location_type TEXT NOT NULL CHECK (location_type IN ('pharmacy','clinic','hospital','polyclinic','health_camp'))`, `association_status TEXT NOT NULL DEFAULT 'pending_doctor_consent' CHECK (association_status IN ('pending_doctor_consent','pending_admin_approval','approved','rejected','suspended','revoked'))`, `initiated_by_user_id UUID NOT NULL REFERENCES users(id)`, `doctor_authorized_at TIMESTAMPTZ`, `admin_approved_by UUID REFERENCES users(id)`, `admin_approved_at TIMESTAMPTZ`, `consultation_fee_minor INT NOT NULL CHECK (consultation_fee_minor >= 0)` (INR paise, e.g., `30000` = ₹300), `display_notes TEXT`, `is_active BOOLEAN NOT NULL DEFAULT true`, `created_at`, `updated_at`.
   - `UNIQUE (doctor_id, business_id)` (for permanent locations; health camps can have distinct `business_id` or camp event record).

5. **`doctor_schedule_rules` (Multi-Location Recurring & Date-Specific Schedule Templates)**
   - `id UUID PK`, `doctor_location_id UUID NOT NULL REFERENCES doctor_locations(id) ON DELETE CASCADE`, `recurrence_type TEXT NOT NULL CHECK (recurrence_type IN ('weekly','alternate_week','monthly','specific_date'))`, `weekdays SMALLINT[]` (`0..6` for weekly/alternate_week), `week_of_month SMALLINT[]` (`1..5` for monthly), `specific_date DATE`, `anchor_date DATE` (for `alternate_week` parity), `start_time TIME NOT NULL`, `end_time TIME NOT NULL CHECK (end_time > start_time)`, `break_start TIME`, `break_end TIME`, `slot_duration_mins INT NOT NULL CHECK (slot_duration_mins BETWEEN 5 AND 120)`, `max_patients_per_session INT NOT NULL CHECK (max_patients_per_session BETWEEN 1 AND 200)`, `booking_mode TEXT NOT NULL CHECK (booking_mode IN ('appointment_only','walk_in_only','combined'))`, `walk_in_quota INT NOT NULL DEFAULT 0`, `fee_override_minor INT`, `valid_from DATE NOT NULL`, `valid_until DATE`, `is_active BOOLEAN NOT NULL DEFAULT true`, `created_at`, `updated_at`.
   - **Time Zone:** All `TIME` / `DATE` values are interpreted in `businesses.time_zone` (`Asia/Kolkata`).

6. **`doctor_schedule_exceptions` (Holidays, Temporary Unavailability, Doctor Cancellations)**
   - `id UUID PK`, `doctor_id UUID NOT NULL REFERENCES doctor_profiles(id) ON DELETE CASCADE`, `doctor_location_id UUID REFERENCES doctor_locations(id) ON DELETE CASCADE` (nullable = applies to all locations for that doctor on that date), `local_date DATE NOT NULL`, `exception_type TEXT NOT NULL CHECK (exception_type IN ('holiday','doctor_unavailable','cancelled_session','custom_hours'))`, `custom_start TIME`, `custom_end TIME`, `reason TEXT`, `created_by UUID REFERENCES users(id)`, `created_at`.

7. **`health_camps` (Visiting Doctor & Health Camp Discovery)**
   - `id UUID PK`, `title TEXT NOT NULL`, `organizer_business_id UUID REFERENCES businesses(id)`, `locality TEXT NOT NULL`, `city TEXT NOT NULL`, `address_text TEXT NOT NULL`, `location GEOGRAPHY(Point, 4326)`, `starts_at TIMESTAMPTZ NOT NULL`, `ends_at TIMESTAMPTZ NOT NULL`, `status TEXT NOT NULL DEFAULT 'pending_approval' CHECK (status IN ('draft','pending_approval','approved','completed','cancelled'))`, `approved_by UUID REFERENCES users(id)`, `created_at`.

8. **Additive Extensions to `availability_slots` & `service_requests`**
   - `availability_slots`: Add nullable `doctor_id UUID REFERENCES doctor_profiles(id)`, `doctor_location_id UUID REFERENCES doctor_locations(id)`, `schedule_rule_id UUID REFERENCES doctor_schedule_rules(id)`, `booking_mode TEXT DEFAULT 'appointment_only'`. Existing non-healthcare slots keep these `NULL`.
   - `service_requests`:
     - Add nullable `doctor_id UUID REFERENCES doctor_profiles(id)`, `doctor_location_id UUID REFERENCES doctor_locations(id)`, `booking_channel TEXT NOT NULL DEFAULT 'appointment' CHECK (booking_channel IN ('appointment','walk_in'))`, `queue_token_number INT`, `patient_name TEXT`, `patient_age_group TEXT`, `patient_gender TEXT`, `visit_reason TEXT` (short non-diagnostic label, optional), `consultation_fee_minor INT`, `reservation_expires_at TIMESTAMPTZ`.
     - Expand `service_requests.status` CHECK constraint additively to include: `'requested'`, `'accepted'` (confirmed), `'declined'` (rejected), `'rescheduled'`, `'cancelled'`, `'checked_in'`, `'in_progress'` (consultation in progress), `'completed'`, `'no_show'`, `'doctor_unavailable'`.

---

## 5. Doctor & Pharmacy Association Architecture

```mermaid
flowchart LR
    P["Verified Pharmacy Merchant"] -->|"1. Requests association"| DL["doctor_locations\n(status: pending_doctor_consent)"]
    D["Verified Doctor"] -->|"2. Authorizes location & fee"| DL2["doctor_locations\n(status: pending_admin_approval)"]
    A["Admin (Maker-Checker)"] -->|"3. Verifies & publishes"| DL3["doctor_locations\n(status: approved)"]
    DL3 -->|"Visible on"| C1["Doctor Profile -> Consultation Locations"]
    DL3 -->|"Visible on"| C2["Pharmacy Details -> Doctors Available Here"]
```

- **Two-Way Authorization + Admin Gate:**
  1. A verified pharmacy/clinic merchant (`businesses.status = 'approved'`) searches the centralized `doctor_profiles` (by name or registration number) and submits an association request (`initiated_by_user_id`), or an independent verified doctor requests to associate with a verified pharmacy/clinic.
  2. The receiving party (Doctor if pharmacy-initiated; Pharmacy Owner/Manager if doctor-initiated) must explicitly consent (`doctor_authorized_at`).
  3. Admin reviews and approves (`admin_approved_by`) before `doctor_locations` becomes `approved` and publicly visible.
- **Impersonation Guard:** Pharmacy merchants can **never** create, edit, or verify `doctor_profiles` or `doctor_credentials`. They can only view public doctor metadata and manage schedules/appointments scoped to their own `doctor_location_id`.

---

## 6. Multi-Location Scheduling Architecture

- **Canonical Timezone:** Every `businesses` row already carries `time_zone` (default `'Asia/Kolkata'`). All schedule rules store local `TIME` + `DATE` in `Asia/Kolkata` and materialize `availability_slots` as UTC `TIMESTAMPTZ` (reusing `localWallTime` in `merchant_availability.go`).
- **Cross-Location Conflict Detection:**
  - Before creating or updating a `doctor_schedule_rules` row or materializing `availability_slots`, the backend acquires a transaction-scoped advisory lock `pg_advisory_xact_lock(hashtextextended('doctor-schedule:' || doctor_id::text, 0))` and checks for overlapping active rules/slots across **all** `doctor_locations` belonging to that `doctor_id` (including an optional travel buffer between different `business_id`s).
- **Schedule Modes & Discovery Buckets:**
  - Supports `weekly`, `alternate_week` (using `anchor_date` modulo 14 days), `monthly` (`week_of_month`), and `specific_date`, plus `break_start`/`break_end`, `slot_duration_mins`, `max_patients_per_session`, and `booking_mode` (`appointment_only`, `walk_in_only`, `combined`).
  - Discovery API computes customer-facing availability buckets in `Asia/Kolkata`: `available_today`, `available_tomorrow`, `available_this_week`, and `next_scheduled_visit`.
  - **Accuracy Guardrail:** UI copy explicitly states *"Scheduled consultation hours"* / *"Pay at consultation location"*, never representing a static schedule as guaranteed physical presence.

---

## 7. Appointment Lifecycle & Concurrency

```mermaid
stateDiagram-v2
    [*] --> requested: Customer requests slot / Walk-in added
    requested --> accepted: Merchant/Doctor confirms
    requested --> declined: Merchant/Doctor rejects
    requested --> cancelled: Customer cancels
    requested --> doctor_unavailable: Doctor marks unavailable
    accepted --> rescheduled: Merchant/Doctor reschedules
    rescheduled --> accepted: Customer confirms reschedule
    rescheduled --> cancelled: Customer/Merchant cancels
    accepted --> checked_in: Patient arrives at location
    checked_in --> in_progress: Consultation starts
    in_progress --> completed: Consultation finished
    accepted --> no_show: Patient did not arrive
    checked_in --> no_show: Patient left before consult
    accepted --> doctor_unavailable: Emergency/session cancelled
    accepted --> cancelled: Customer/Merchant cancels
```

- **Slot Concurrency & Expiry:**
  - Reuses `SELECT ... FROM availability_slots WHERE id=$1 ... FOR UPDATE` and atomic `booked_count = booked_count + 1` where `booked_count < capacity`.
  - Unique partial index on `service_requests (customer_user_id, slot_id) WHERE status NOT IN ('declined','cancelled','no_show','doctor_unavailable')` prevents duplicate customer bookings for the same slot.
  - Optional short-lived slot hold (`reservation_expires_at`) can be swept by a background ticker if unconfirmed holds are enabled, or direct `requested` reservation with `booked_count` decrement on `declined`/`cancelled`/`doctor_unavailable`.
- **Walk-In Queue:**
  - `booking_channel = 'walk_in'` assigns an atomic per-`(doctor_location_id, local_date)` `queue_token_number` via `FOR UPDATE` on the session/location counter, respecting `walk_in_quota` when `booking_mode = 'combined'`.
- **Privacy & Scope:**
  - Uses authenticated `customer_user_id`. Collects only `patient_name`, `patient_age_group`, `patient_gender` (optional), and brief `visit_reason`. **Zero** medical records, diagnoses, prescriptions, or telemedicine.

---

## 8. Proposed API Inventory (Additive Under `/api/v1`)

### 8.1 Public / Customer Endpoints
- `GET /api/v1/healthcare/specializations` — Active specializations (`specializations`).
- `GET /api/v1/healthcare/doctors` — Search/filter doctors (`city`, `locality`, `specialization`, `availability`=`today|tomorrow|this_week`, `language`, `q`, `lat`, `lng`, `radius_m`).
- `GET /api/v1/healthcare/doctors/{doctorId}` — Public verified doctor profile + approved `consultation_locations` + next visit summary.
- `GET /api/v1/healthcare/doctors/{doctorId}/locations/{locationId}/slots?from=&to=` — Available dates & time slots (`Asia/Kolkata`) + fee + `pay_at_location: true`.
- `GET /api/v1/businesses/{id}/visiting-doctors` — Approved visiting doctors & schedules for a pharmacy/clinic/hospital (`Doctors available here`).
- `GET /api/v1/healthcare/camps` — Approved upcoming health camps by `city`/`locality`.
- `POST /api/v1/healthcare/appointments` (or extended `POST /api/v1/businesses/{id}/requests` with `doctor_id`, `doctor_location_id`, `slot_id`) — Create appointment request (zero payment intent).
- `GET /api/v1/customer/appointments` — Customer appointment history & active bookings.
- `POST /api/v1/customer/appointments/{id}/cancel` & `POST /api/v1/customer/appointments/{id}/confirm-reschedule` (reusing `service_requests` ownership checks).

### 8.2 Merchant / Doctor Workspace Endpoints
- `GET /api/v1/merchant/businesses/{id}/visiting-doctors` — List approved & pending doctor associations.
- `POST /api/v1/merchant/businesses/{id}/doctor-associations` — Pharmacy/clinic requests association with an existing verified doctor.
- `POST /api/v1/merchant/businesses/{id}/doctor-associations/{locId}/respond` — Doctor/merchant accepts or rejects pending association.
- `GET|POST /api/v1/merchant/businesses/{id}/doctor-schedules` — Manage `doctor_schedule_rules` & generate slots with cross-location conflict check.
- `POST /api/v1/merchant/businesses/{id}/doctor-exceptions` — Mark holiday / `doctor_unavailable` / cancelled session.
- `GET /api/v1/merchant/businesses/{id}/appointments` — Filter by `doctor_id`, `date`, `status`, `booking_channel`.
- `POST /api/v1/merchant/businesses/{id}/appointments/walk-in` — Register walk-in patient token.
- `PATCH /api/v1/merchant/businesses/{id}/appointments/{reqId}/status` — Transition (`accepted`, `declined`, `checked_in`, `in_progress`, `completed`, `no_show`, `doctor_unavailable`, `cancelled`).
- `PATCH /api/v1/merchant/businesses/{id}/appointments/{reqId}/reschedule` — Atomic slot swap.
- `GET|POST|PATCH /api/v1/doctor/me/profile` & `GET /api/v1/doctor/me/locations` — Independent/visiting doctor self-service profile, credential upload, and multi-location schedule/appointment view.

### 8.3 Admin Healthcare Endpoints (`requireAdmin`)
- `GET /api/v1/admin/healthcare/overview` — KPIs (verified doctors, pending verifications, active pharmacy-doctor links, today's appointments, camps).
- `GET|POST|PATCH /api/v1/admin/healthcare/specializations` — Dynamic Specialization Master CRUD.
- `GET /api/v1/admin/healthcare/doctors` & `POST /api/v1/admin/healthcare/doctors/{id}/verify` — Maker-checker doctor verification & suspension.
- `GET /api/v1/admin/healthcare/doctors/{id}/credentials/{credId}` — Audited, short-lived access to private credential documents.
- `GET /api/v1/admin/healthcare/associations` & `POST /api/v1/admin/healthcare/associations/{locId}/decision` — Approve/reject/suspend doctor-location links.
- `GET /api/v1/admin/healthcare/appointments` & `GET /api/v1/admin/healthcare/schedules` — Read/moderation oversight.
- `GET|POST|PATCH /api/v1/admin/healthcare/camps` — Health camp creation & approval.
- `GET /api/v1/admin/healthcare/compliance` & `GET /api/v1/admin/healthcare/audit-logs` — Reuses `compliance_licences`, `reports`, and `audit_logs`.

---

## 9. Customer Mobile Screen Inventory (`apps/mobile`)

Preserves the existing Customer `MainNavigator` tab bar (currently **4 tabs**: `Home`, `Explore`, `Orders`, `Profile` in `apps/mobile/lib/main.dart` — note: prompt refers to 5-tab navigation, so existing Customer 4-tab layout will be preserved untouched without adding/removing bottom tabs).

1. **Doctors Near You (`DoctorDirectoryScreen` upgrade)** — Entry from Home `Doctors` tile & Explore; shows specialization grid (from `/healthcare/specializations`), availability filter chips (`Today`, `Tomorrow`, `This Week`), and verified doctor cards.
2. **Doctor Search & Filters** — Filter by specialization, language (English/Odia), location type (`Pharmacy`, `Clinic`, `Hospital`), and locality.
3. **Specialization Selection** — Dynamic 3-column Pearl White grid with Metallic Teal outline icons (matching Screenshot 2).
4. **Doctor Profile (`DoctorProfileScreen`)** — Dark Metallic Teal header with photo, name, qualifications, specialization, `Verified doctor` badge, languages spoken, and `Consultation locations` list (matching Screenshot 3 — Screen 2).
5. **Consultation Locations** — Embedded on Doctor Profile showing each approved pharmacy/clinic/hospital, visiting days, local times (`Asia/Kolkata`), fee (`₹300`), and `View slots >`.
6. **Visiting Doctor Schedules** — Weekly/date schedule breakdown per location with walk-in vs appointment mode badge.
7. **Available Appointment Slots (`DoctorBookingScreen`)** — Date pill strip (`Mon 7`, `Wed 9`...) + 3-column time slot grid + Fee & `Pay at consultation location` / `No online payment required.` card + `Request Appointment` CTA (matching Screenshot 3 — Screen 3).
8. **Appointment Request** — Patient name/age-group confirmation sheet before submitting `POST /api/v1/healthcare/appointments`.
9. **Appointment Confirmation & Status (`AppointmentStatusScreen`)** — Booking reference (`AB-...`), doctor/location/time summary, pay-at-location reminder, SSE/refresh status updates.
10. **Appointment History** — Accessible from `Orders` / `Appointments` hub & Profile, listing upcoming and past appointments.
11. **Appointment Cancellation & Rescheduling** — Cancel button + customer reschedule confirmation (`confirm-reschedule`).
12. **Doctors Available Here (`BusinessDetailScreen` pharmacy extension)** — Pharmacy Details screen displays `Call` / `Directions` cards + `Doctors available here` cards with visiting schedule & `Request Appointment` CTA (matching Screenshot 4 — Screen 4). Both discovery paths (`Home -> Doctors` and `Home -> Medicines -> Pharmacy Details`) converge on the exact same `DoctorProfileScreen` / `DoctorBookingScreen` (Screenshot 5).
13. **Clinic & Hospital Doctor Listings** — `Doctors available here` section on clinic/hospital `BusinessDetailScreen`.
14. **Visiting Doctor & Health Camp Discovery** — Dedicated discovery section/filter for upcoming approved `health_camps` and visiting specialists.

**Localization (English & Odia):** Phase 8A must introduce `flutter_localizations` + `app_en.arb` / `app_or.arb` (pairing with existing `AbashyakaTypography.odiaScript`) for all new healthcare screens, plus dynamic `name_en` / `name_or` from `/healthcare/specializations`.

---

## 10. Merchant Mobile & Merchant Web Screen Inventory

Reuses existing Merchant workspace (`apps/mobile` 5-tab Merchant shell & `apps/merchant-web` single-route SPA) and `business_members` RBAC (`owner`, `manager`, `staff`). No new mobile app or top-level role is introduced.

- **Prerequisite Fix for Merchant Mobile:** Add multi-business switcher (parity with `apps/merchant-web/components/Header.tsx`) and granular `business_members` capability checks (`owner` / `manager` / `staff`) instead of binding only to single `/merchant/profile`.
- **Pharmacy Merchant Workspace (matching Screenshot 1):**
  - Dark Metallic Teal header (`Merchant Workspace`, business name, `Pharmacy & Visiting Doctors`) + 2×2 KPI grid (`Visiting doctors`, `Today's sessions`, `Appointments`, `Completed`) + Pearl White action list:
    1. `Medicine Catalog` (existing catalog)
    2. `Manage Orders` (existing orders)
    3. `Visiting Doctors` (list + request doctor association)
    4. `Doctor Schedules` (recurring/date rules + unavailability)
    5. `Appointments` (confirm, reject, check-in, complete, reschedule, no-show)
    6. `Patient Queue` (live walk-in + appointment check-in queue)
    7. `Earnings & Statements` (existing)
    8. `Tax & Licences` (existing compliance + `drug_licence`)
- **Clinic & Hospital Merchant Workspace:**
  - Doctor management (link/invite doctors), Consultation locations, Doctor schedules, Appointment management, Authorized staff access (`TeamManager`).
- **Independent Doctor Workspace:**
  - Own verified profile & credentials, Approved consultation locations (including pharmacies they visit), Schedule management across locations, Appointment management.

---

## 11. Admin Healthcare Management Design (`apps/admin-web`)

Add a **Healthcare** section to `AdminSidebar.tsx` backed by existing `requireAdmin` + maker-checker patterns:
1. **Healthcare Overview** — Verified doctors, pending verifications, active pharmacy-doctor links, today's appointments, active camps.
2. **Doctor Registry** — Searchable directory of `doctor_profiles` (`active`, `unavailable`, `suspended`).
3. **Healthcare Locations** — Pharmacies, clinics, hospitals, polyclinics from `businesses` with `drug_licence` / premises status.
4. **Doctor Verification** — Maker-checker queue (`verified_by <> user_id`) with audited credential document viewer.
5. **Specialization Master** — CRUD for `specializations` (`name_en`, `name_or`, `icon_key`, `sort_order`, `is_active`).
6. **Doctor-Location Associations** — Approve/reject/suspend `doctor_locations` links between doctors and pharmacies/clinics.
7. **Consultation Schedules** — Read-only oversight & conflict/exception audit across locations.
8. **Appointments** — Operational queue, status inspection, dispute/no-show review.
9. **Health Camps** — Create/approve/cancel community health camps.
10. **Complaints & Reports** — Healthcare-filtered view of `reports`.
11. **Compliance Monitoring** — Expiring `drug_licence` & medical registration alerts.
12. **Audit Trail** — Immutable `audit_logs` & `compliance_audit_events` filtered to healthcare entities.

---

## 12. Proposed UI Previews & Design System Alignment

All Phase 8A mobile screens strictly follow `AbashyakaColors` (`apps/mobile/lib/core/theme/abashyaka_colors.dart`), `AbashyakaPalette.light`, `AbashyakaWaveHeader` / `FluidWavePainter`, and the 5 approved reference screenshots:
- **Header:** Dark Metallic Teal (`#003F46` -> `#00545B`, `darkOceanTeal` / `signatureTeal`) with white typography (`Plus Jakarta Sans` + `odiaScript` fallback) and optional subtle fluid-wave overlay.
- **Canvas & Cards:** Pearl White (`#F3F7F8` / `#F5FAFA`) background with Pure White (`#FFFFFF`) 16px-radius cards and `1px` `silverGlass` (`#DCE8E8`) border.
- **Interactive States:** Selected date/slot chips in solid `signatureTeal` (`#00545B`) with white text; available slots in Pure White with `metallicTeal` (`#007D80`) text; booked/unavailable slots in `softGrey` (`#E8EFF1`) with `secondaryText` (`#607680`); primary CTAs (`Request Appointment`) in full-width `signatureTeal` / `AbashyakaGradients.metallicButton`.
- **Zero-Payment Notice:** Explicit `Pay at consultation location` badge (`#008C95`) + `No online payment required.` subtitle on booking & confirmation cards.

---

## 13. Security & Compliance Requirements

1. **Doctor Impersonation & Duplicate Registration:** Unique `normalized_reg_key` on `doctor_profiles`; only Admin can set `verification_status = 'verified'` and `is_public_approved = true`; pharmacies cannot edit doctor profiles.
2. **Unauthorized Pharmacy-Doctor Association:** Requires explicit doctor consent (`doctor_authorized_at`) + Admin approval before public listing.
3. **Cross-Location & Ownership Isolation:** `service_requests` / appointments enforce `customer_user_id` for customers and `hasBusinessMembership` (for that specific `business_id`) or `doctor_profiles.user_id` (for that doctor) — a pharmacy can **never** see a doctor's appointments at another clinic/pharmacy.
4. **Private Credential Document Access:** Stored in private MinIO bucket; served only via authenticated, audited Admin endpoints (`verified_by` reviewer) or the owning doctor; never exposed on public URLs or in FCM/SSE payloads.
5. **Patient Privacy & Notification Safety:** Minimal patient fields (`patient_name`, `age_group`); **no** diagnoses, prescriptions, or sensitive symptoms in `service_requests`, SSE events, or FCM lock-screen payloads (e.g., FCM body: *"Your appointment request with Dr. A. Mohanty is confirmed for Mon 7, 4:30 PM"*).
6. **FCM & SSE Authorization:** Reuse `Hub.Publish` deduplication and `authorizeEventSubscription` (`customer_user_id`, `business_id` membership, or `doctor_id` ownership). FCM OTP auth (`fcm_test_otp` / live OTP) remains completely untouched.
7. **Regulatory Compliance (Pre-Launch Founder Review):**
   - **NMC / Odisha Council of Medical Registration:** Verify registration numbers before public `Verified doctor` badge.
   - **CDSCO / Drugs & Cosmetics Act:** Keep Schedule H/H1/X prescription medicines out of unverified e-commerce checkout; no online diagnosis, EMR, or telemedicine in Phase 8A.
   - **DPDP Act 2023:** Explicit consent for patient contact/booking data; minimal retention; no unencrypted PII in logs/notifications.

---

## 14. Potential Conflicts with Existing Modules

1. **`BookingSchedulerScreen` Mandatory Address Field:** Currently requires a non-empty service address (`_locationController`) for home services; for in-person doctor/pharmacy consultations, the location is the clinic/pharmacy itself, so address input must be optional/omitted for `doctor_id != null`.
2. **Merchant Mobile Single-Business Assumption:** `merchantProfileProvider` currently assumes 1 user = 1 business (`/merchant/profile`). A user who is both a pharmacy manager and clinic owner (or an independent doctor) needs `/merchant/businesses` switching on Mobile just like `merchant-web`.
3. **Customer Navigation Tab Count:** Prompt references *"five-tab Customer navigation"*, whereas `MainNavigator._pagesForRole('customer')` (`apps/mobile/lib/main.dart`) currently has **4 tabs** (`Home`, `Explore`, `Orders`, `Profile`). Phase 8A must preserve the existing 4-tab Customer shell without adding a 5th tab.
4. **Missing `l10n` Infrastructure:** `apps/mobile` has no `.arb` / `flutter_localizations` setup yet; introducing English + Odia requires adding `flutter_localizations` and `.arb` generation cleanly without breaking existing hardcoded screens.
5. **Payment & Ledger Isolation:** Healthcare `service_requests` must **never** trigger `customer_orders` payment intents, `financial_ledger` postings, or `upi_enabled` checks while Phase 7C is on hold.

---

## 15. Implementation Stages (8A.1 – 8A.10)

| Stage | Scope | Gate / Deliverable |
|---|---|---|
| **8A.1** | Additive DB Migrations (`092+`): `specializations`, `doctor_profiles`, `doctor_credentials`, `doctor_locations`, `doctor_schedule_rules`, `doctor_schedule_exceptions`, `health_camps`, `availability_slots`/`service_requests` extensions | Migration up/down + constraint & trigger tests |
| **8A.2** | Backend Doctor Registry, Credential Upload & Admin Maker-Checker Verification APIs | Go unit/integration tests + BOLA negative tests |
| **8A.3** | Backend Pharmacy-Doctor Association Workflow (request, consent, admin approval) | Cross-tenant & impersonation negative tests |
| **8A.4** | Backend Multi-Location Schedule Engine (`Asia/Kolkata`, recurrence, cross-location conflict lock, exceptions) | Concurrency & overlap test suite |
| **8A.5** | Backend Appointment Lifecycle, Walk-In Queue & FCM/SSE Notifications | `FOR UPDATE` race tests + notification privacy check |
| **8A.6** | Admin Web Healthcare Portal (`apps/admin-web` 12 views + Specialization Master) | Build + Admin Playwright/UI verification |
| **8A.7** | Merchant Web & Merchant Mobile Multi-Business Switcher + Pharmacy/Clinic/Doctor Healthcare Tabs | RBAC & multi-location UI verification |
| **8A.8** | Customer Mobile Localization (`en` / `or`) + Discovery (`Doctors Near You`, `Specializations`, `Pharmacy -> Doctors available here`) | Widget tests + 200% text-scale check |
| **8A.9** | Customer Mobile `DoctorProfileScreen`, `DoctorBookingScreen`, `AppointmentStatusScreen`, History & Health Camps | End-to-end API + UI integration |
| **8A.10** | Full Regression, Multi-Emulator Validation (`Pixel_8`, `Pixel_8_Merchant_QA`, `Pixel_8_Rider_QA` unaffected) & Phase 8A Acceptance | Zero regressions on orders/finance/OTP |

---

## 16. Regression & End-to-End Testing Plan

1. **Backend Go Tests (`go test ./...` & `go vet ./...`):**
   - Concurrent slot booking race test (10 goroutines booking last slot -> 1 succeeds, 9 get `SLOT_FULL`).
   - Cross-location schedule overlap test (doctor cannot book overlapping Tuesday 4–7 PM at two pharmacies).
   - BOLA / Authorization negative tests (Pharmacy A cannot view/modify Pharmacy B's doctor appointments; customer cannot cancel another customer's appointment; pharmacy cannot edit `doctor_profiles`).
   - Zero-payment invariant: healthcare appointment creates **0** rows in `payment_intents` / `financial_ledger`.
2. **Existing Commerce & Auth Regression:**
   - Verify `customer_orders` (Food/Grocery/Retail), `service_requests` (non-healthcare home services), FCM OTP login, and 7 disabled financial gates (`f|f|f|f|f|f|f`) remain 100% unaffected.
3. **Web & Mobile Automated Tests:**
   - `flutter analyze` & `flutter test` (including new widget tests for `DoctorProfileScreen`, `DoctorBookingScreen`, `PharmacyDetails`, `MerchantVisitingDoctors`, and Odia locale rendering).
   - `merchant-web` & `admin-web` TypeScript/Next.js build & E2E smoke tests.
4. **Multi-Emulator Acceptance (per `AGENTS.md`, when implementation reaches 8A.10):**
   - `Pixel_8` (Customer): both discovery paths (`Home -> Doctors` and `Home -> Medicines -> Pharmacy -> Doctors available here`) -> Book -> Reschedule/Cancel.
   - `Pixel_8_Merchant_QA` (Pharmacy/Clinic Merchant): request doctor association -> manage schedule -> accept -> check-in -> complete + walk-in token.
   - Admin Web: verify doctor -> approve specialization -> approve pharmacy-doctor association -> inspect audit trail.

---

## 17. Required Founder Decisions (Before Starting Stage 8A.1)

1. **Customer Navigation Confirmation:** Confirm keeping the existing **4-tab** Customer `MainNavigator` (`Home`, `Explore`, `Orders`, `Profile`) as-is, with `Appointments` housed inside the `Orders` / `Profile` hub (rather than adding a 5th bottom tab).
2. **Doctor Self-Registration vs. Admin-Seeded Onboarding:** Should independent doctors be able to self-register via Mobile/Web (subject to Admin verification), or will initial Odisha pilot doctors be onboarded by Admin/Merchant-invited + claimed?
3. **Appointment Confirmation Mode:** Should pharmacy/clinic appointments default to `requested` (requiring pharmacy/doctor confirmation) or support an optional per-location `auto_confirm` setting?
4. **Cross-Location Travel Buffer:** What minimum gap (e.g., `30 minutes` or `0 minutes`) should the schedule conflict detector enforce between two different `business_id` locations for the same doctor?
5. **Odia Localization Scope for Phase 8A:** Confirm whether `flutter_localizations` + `.arb` (`en` / `or`) should cover **all Phase 8A healthcare screens + dynamic specialization names** in 8A.8, while leaving legacy non-healthcare screens for Phase 8C.
6. **Approval to Begin Stage 8A.1:** Authorize starting Stage 8A.1 (database migrations & backend foundation) on `abashyaka-dev-9-healthcare`.
