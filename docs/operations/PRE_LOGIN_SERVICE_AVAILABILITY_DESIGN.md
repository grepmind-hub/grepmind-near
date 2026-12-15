# Abashyaka — Pre-Login Customer Service Availability Design & Implementation

**Target Branch:** `abashyaka-dev-16-production`  
**Modules:** `backend/migrations/111_prelogin_service_availability.sql`, `backend/internal/platformcatalog`, `backend/cmd/api`, `apps/mobile`, `apps/admin-web`

---

## 1. Customer Flow

```text
Splash Screen
   ↓
Welcome / Get Started (IntroductionScreen)
   ↓
Screen 01: Check Service Availability (PreLoginLocationScreen)
   ├── Enter 6-digit PIN code
   ├── Use my current location (GPS)
   └── Choose locality manually (from Admin-configured localities)
   ↓
Backend PostGIS & Service Area Validation (POST /api/v1/service-availability/check)
   ├── Active & Covered ──────────────► Screen 02: Great! We are in your area
   │                                    (Enabled categories, Change location, Continue to Login / Create Account)
   │
   ├── Partially Covered PIN Code ────► Prompt customer to select exact Locality/Village within that PIN
   │
   ├── Coming Soon / Outside Area ────► Screen 03: Service Not Available Yet ("We're on our way!")
   │                                    (Bilingual EN/OR message, Notify Me with explicit consent, Try another PIN/location)
   │
   └── Network / API Failure ─────────► Temporary Connection Error state with Retry (never mislabeled as unsupported)
```

### Existing Customers, Partners & Role Separation
- **Partner Login Link:** Below the pre-login location screen, authorized **Merchants, Riders, Doctors, and Transport Drivers** have a **Partner Login** shortcut straight to `OnboardingScreen` regardless of customer service area coverage.
- **Existing Customers:** Already-authenticated users bypass pre-login gating and retain full access to historical orders, invoices, and support even if their area later becomes inactive.
- **Server-Side Revalidation:** Coverage is revalidated server-side during customer onboarding, location changes, checkout, and booking.

---

## 2. Database Schema (`111_prelogin_service_availability.sql`)

### Additions to `platform_delivery_localities`
Reuses the existing Admin-managed `platform_delivery_localities` & `platform_districts` tables:
- `launch_status TEXT NOT NULL DEFAULT 'active' CHECK (launch_status IN ('active', 'coming_soon', 'inactive'))`
- `customer_registration_enabled BOOLEAN NOT NULL DEFAULT true`
- `state_name TEXT NOT NULL DEFAULT 'Odisha'`

### New Table: `service_area_interest` (Notify Me)
- `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
- `pin_code TEXT NOT NULL DEFAULT ''`
- `district_name TEXT NOT NULL DEFAULT ''`
- `locality_name TEXT NOT NULL DEFAULT ''`
- `latitude DOUBLE PRECISION`, `longitude DOUBLE PRECISION`
- `fcm_token TEXT NOT NULL DEFAULT ''`
- `phone_e164 TEXT NOT NULL DEFAULT ''`
- `consent_given BOOLEAN NOT NULL DEFAULT false`
- `consent_timestamp TIMESTAMPTZ`
- `dedup_key TEXT NOT NULL UNIQUE` (prevents duplicate Notify Me registrations for the same area + device/phone)
- `notified_at TIMESTAMPTZ`
- `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`

---

## 3. Backend APIs (`/api/v1/service-availability/...` & Admin)

1. **`GET /api/v1/service-availability/localities`** (Public):
   - Returns Admin-configured localities (`active` and `coming_soon`) with `id`, `name`, `district`, `state_name`, `pin_codes`, `latitude`, `longitude`, `service_radius_km`, `launch_status`, `customer_registration_enabled`, and enabled category flags (`food_delivery_enabled`, `grocery_delivery_enabled`, `medicines_delivery_enabled`, `local_services_enabled`, `transport_enabled`, `merchant_discovery_enabled`).
2. **`POST /api/v1/service-availability/check`** (Public):
   - Accepts `{ "pin_code": "754023", "locality_id": "...", "lat": 20.6, "lng": 86.0 }`.
   - **Rule 1 (Locality ID):** Validates the specific locality's `launch_status` and `customer_registration_enabled`.
   - **Rule 2 (6-digit PIN Code):** Matches `pin_code = ANY(pin_codes)`.
     - If multiple localities match the PIN code and some are active/coming_soon or have different coverage, returns `status: "partial"` with `matching_localities` so the user selects their exact locality/village.
     - If one active locality matches (`launch_status = 'active'` and `is_active = true`), returns `status: "active"` + enabled categories.
     - If `coming_soon`, returns `status: "coming_soon"`.
     - If none match, returns `status: "unavailable"`.
   - **Rule 3 (GPS `lat`/`lng`):** Uses PostGIS `ST_DWithin(ST_SetSRID(ST_MakePoint(l.longitude, l.latitude), 4326)::geography, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography, l.service_radius_km * 1000.0)` ordered by `ST_Distance` ascending.
   - Never hardcodes PIN codes or launch dates in Go or Flutter.
3. **`POST /api/v1/service-availability/notify-me`** (Public):
   - Requires `consent_given: true` and at least `fcm_token` or `phone_e164`.
   - Inserts/upserts idempotently on `dedup_key` into `service_area_interest` without creating a user account or sending an OTP.
4. **Admin Portal (`ServiceAreasView.tsx` + `/api/v1/admin/service-locations` & `/api/v1/admin/service-area-interest`):**
   - Adds `launch_status` (`active` / `coming_soon` / `inactive`), `customer_registration_enabled`, `state_name`, and **Interested Users (Notify Me)** demand summary by PIN code / district / locality.

---

## 4. Flutter UI (Metallic Teal + Pearl White, Dark/Light Mode, EN/OR)

- **`PreLoginAvailabilityScreen` (`apps/mobile/lib/features/onboarding/pre_login_availability_screen.dart`)**:
  - **Step 1 (Choose Location):** Bilingual header (`Abashyaka | ଆବଶ୍ୟକ`), 6-digit PIN code input, **Use my current location** (GPS), **Choose locality / village** picker, service category preview chips (`Local Stores`, `Food & Dining`, `Daily Needs`, `Transport`), and **Partner Login** link at bottom.
  - **Step 2a (Service Available):** Green verified pin, `"Great! We are in your area."`, selected `Locality, District, State – PIN` with `Change`, only **enabled** service categories for that locality, and **Continue to Login** / **Create New Account** buttons (which save the validated `AppLocation` into `appLocationProvider` and navigate to `OnboardingScreen`).
  - **Step 2b (Service Not Available Yet / Coming Soon):** Warm, welcoming illustration (`We're on our way!` / `ଆମେ ଶୀଘ୍ର ଆପଣଙ୍କ ଅଞ୍ଚଳକୁ ଆସିବୁ।`), no negative error styling, no hardcoded launch dates, **Notify Me** (explicit consent checkbox + optional phone + FCM token registration), and **Try another PIN / location**.
  - **Partial PIN State:** Clean modal/list to pick the exact village/locality within that PIN code.
  - **Temporary Connection Failure State:** Friendly retry banner (never falsely tells the user their area is unsupported).
- **Post-Login Filtering:** `HomeScreen` / `CategoriesNotifier` filters visible service categories using the selected locality's enabled flags from backend.
