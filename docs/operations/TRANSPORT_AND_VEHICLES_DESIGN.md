# Abashyaka — Transport & Vehicles (Local Cab, Auto & Goods Transport) Design & Implementation Specification

**Target Branch:** `abashyaka-dev-16-production`  
**Modules:** `backend/internal/transport`, `backend/migrations/110_transport_vehicles.sql`, `apps/mobile`, `apps/admin-web`  
**Scope:** Releases 1 & 2 (Discovery, Availability, Registration/Verification, Booking, Fare Quotation, OTP Start, Completion, Ratings, Admin Management)

---

## 1. Overview & Architecture Principles

Abashyaka **Transport & Vehicles** connects customers in small towns, villages, and semi-urban areas (such as Chhatia and Kuanpal, Odisha) directly with nearby verified **Passenger** (Auto, E-Rickshaw, Mini Cab, Sedan, SUV/MUV, Traveller) and **Goods** (Goods Auto, Mini Truck, Pickup Van, Light Truck, Tractor & Trolley, Heavy Truck) drivers.

### Core Architectural Rules
1. **Unified Engine, Separate Eligibility:** One shared Go module (`internal/transport`), PostGIS discovery engine, booking lifecycle, and Flutter Driver Workspace serve both **Passenger Ride** and **Goods Transport**, while keeping vehicle permits and driver eligibility strictly separate.
2. **Delivery Riders ≠ Transport Drivers:** Delivery `riders` (food/grocery/retail) are **never** automatically approved as passenger or goods transport drivers. Drivers onboard into `transport_drivers` and `transport_vehicles` with Admin approval.
3. **No Separate App or Location DB:** Uses the existing Flutter app (role-switching architecture), Go modular monolith, PostgreSQL + PostGIS (`ST_DWithin` / `ST_Distance`), Firebase FCM, and private MinIO object storage.
4. **Privacy & Compliance First:** Private KYC/vehicle documents (DL, RC, Insurance, Permit, Fitness, PUC) are stored privately and never exposed on Customer screens. Vehicle registration numbers are masked in discovery (`OD 04 •••• 2841`) and unmasked only after booking confirmation.
5. **Direct Payment Initially:** Customers pay drivers directly. Automated fare estimation, live trip tracking, transport commissions, and online ride payments are deferred to Release 3 after legal/CA sign-off (Odisha aggregator licensing & Section 9(5) GST).

---

## 2. Category & Vehicle Taxonomy (Admin-Configurable)

- **Customer Home Category:** `Cab & Auto` (`cab_auto` slug preserved for backward compatibility) is presented as **Transport & Vehicles** (Odia: `ଯାତାୟାତ ଓ ପରିବହନ`).
- **Landing Choice:**
  - **Passenger Ride** — Auto, Cab, SUV & Traveller (*Find a ride*)
  - **Goods Transport** — Pickup, Mini Truck & Cargo (*Find a vehicle*)
- **Admin-Configurable Vehicle Categories (`transport_vehicle_categories`):**
  - **Passenger:** `auto_rickshaw` (Auto Rickshaw, 3 seats), `e_rickshaw` (E-Rickshaw, 4 seats), `mini_cab` (Mini Cab, 4 seats), `sedan` (Sedan, 4 seats), `suv_muv` (SUV / MUV, 7 seats), `traveller` (Traveller, 14 seats).
  - **Goods:** `goods_auto` (Goods Auto, 500 kg), `mini_truck` (Mini Truck, 750 kg), `pickup_van` (Pickup Van, 1500 kg), `light_truck` (Light Truck, 3500 kg), `tractor_trolley` (Tractor & Trolley, 5000 kg), `heavy_truck` (Heavy Truck, 10000 kg).

---

## 3. Database Schema (`110_transport_vehicles.sql`)

| Table | Purpose | Key Columns |
|---|---|---|
| `transport_vehicle_categories` | Admin-configurable vehicle types | `slug` (PK), `segment` (`passenger`\|`goods`), `name`, `odia_name`, `description`, `default_seats`, `default_capacity_kg`, `sort_order`, `is_active` |
| `transport_drivers` | Driver profile & DL compliance | `user_id` (PK), `full_name`, `phone_e164`, `photo_url`, `dl_number`, `dl_category`, `dl_expiry`, `verification_status` (`pending`\|`approved`\|`rejected`\|`suspended`), `approved_by`, `approved_at`, `rejection_reason`, `rating_avg`, `total_trips`, `is_synthetic` |
| `transport_vehicles` | Vehicle details, docs & live availability | `id` (PK), `driver_user_id` (FK), `category_slug` (FK), `segment`, `registration_number`, `make_model`, `seat_capacity`, `load_capacity_kg`, `rc_number`, `rc_doc_key`, `insurance_policy`, `insurance_expiry`, `insurance_doc_key`, `permit_number`, `permit_expiry`, `permit_doc_key`, `fitness_expiry`, `fitness_doc_key`, `puc_expiry`, `puc_doc_key`, `front_photo_key`, `side_photo_key`, `interior_photo_key`, `trip_types`, `service_localities`, `coverage_radius_km`, `verification_status`, `availability_status` (`available`\|`busy`\|`ride_reserved`\|`offline`\|`location_expired`), `last_location` (`geography(Point,4326)`), `last_location_at`, `is_active` |
| `transport_bookings` | Passenger & Goods booking + quote + OTP lifecycle | `id` (PK), `reference_code`, `customer_user_id`, `driver_user_id`, `vehicle_id`, `segment`, `category_slug`, `pickup_address`, `pickup_locality`, `pickup_location`, `destination_address`, `destination_location`, `requested_time`, `passenger_count`, `goods_type`, `approx_weight_kg`, `load_dimensions`, `goods_photo_keys`, `loading_assistance`, `unloading_assistance`, `notes`, `status` (`requested`\|`quoted`\|`confirmed`\|`arrived`\|`in_progress`\|`completed`\|`cancelled`\|`declined`), `quoted_fare_minor`, `quotation_notes`, `quoted_at`, `confirmed_at`, `pickup_otp_hash`, `started_at`, `completed_at`, `cancelled_by`, `cancellation_reason`, `customer_rating`, `customer_review` |
| `transport_policies` | Singleton Admin-tunable runtime policies | `id` (`default`), `location_stale_minutes` (default 15), `default_radius_km` (3), `expanded_radius_km` (5), `max_radius_km` (15), `quote_expiry_minutes` (30), `booking_enabled` (true) |
| `transport_safety_incidents` | Safety complaints & Admin resolution | `id` (PK), `booking_id`, `reporter_user_id`, `driver_user_id`, `category`, `description`, `status` (`open`\|`investigating`\|`resolved`), `admin_notes` |

---

## 4. Availability & PostGIS Discovery Rules

### Driver Availability State Machine
- **Available (`available`)**: Listed in Customer nearby discovery if `last_location_at` is within `location_stale_minutes`, driver & vehicle are `approved`, and DL/insurance are not expired.
- **Busy (`busy`)**: Driver tapped **Mark Busy** (e.g., phone booking); hidden from discovery.
- **Ride Reserved (`ride_reserved`)**: Automatically set when a Customer confirms a fare quotation; hidden until trip completes or is cancelled.
- **Offline (`offline`)**: Driver switched offline; hidden.
- **Location Expired (`location_expired`)**: Automatically treated as unavailable by discovery queries when `last_location_at < now() - location_stale_minutes` (and swept by backend status updates).

### Nearby Discovery Filter (`GET /api/v1/transport/vehicles/nearby`)
Query parameters: `segment` (`passenger`\|`goods`), `category_slug` (optional), `lat`, `lng`, `radius_km` (progressive 3 → 5 → 10 km, capped by Admin `max_radius_km`).  
Orders by `ST_Distance(v.last_location, customer_point)` ascending.

---

## 5. Booking Lifecycle (Releases 1 + 2)

1. **Call Driver:** Customer taps `Call driver` (`tel:` URI) and speaks directly with driver. Driver can toggle **Mark Busy** so other customers do not double-book.
2. **In-App Request & Fare Quotation:**
   - Customer submits `POST /api/v1/transport/bookings` (`requested`) → FCM push sent to Driver.
   - Driver submits fare quotation `POST /api/v1/transport/driver/bookings/{id}/quote` (`quoted`, `quoted_fare_minor`) or `decline` (`declined`) → FCM push sent to Customer.
   - Customer confirms `POST /api/v1/transport/bookings/{id}/confirm` → inside a DB transaction, verifies no overlapping `confirmed`/`in_progress` booking exists for the vehicle, transitions booking to `confirmed`, sets vehicle `availability_status = 'ride_reserved'`, and generates a 4-digit **Pickup Code** (returned to Customer, SHA-256 hashed in `pickup_otp_hash`).
   - Driver marks arrived (`POST .../arrive`) and starts trip with Customer's 4-digit code (`POST .../start` → `in_progress`).
   - Driver completes trip (`POST .../complete` → `completed`), restoring vehicle to `available` (or `busy`).
   - Customer submits rating (`POST /api/v1/transport/bookings/{id}/rate`), updating `transport_drivers.rating_avg` and `total_trips`.

---

## 6. API Surface (`/api/v1/transport/...`)

- **Public / Customer:**
  - `GET /api/v1/transport/categories?segment=passenger|goods`
  - `GET /api/v1/transport/vehicles/nearby?segment=...&lat=...&lng=...&radius_km=...&category_slug=...`
  - `POST /api/v1/transport/bookings`
  - `GET /api/v1/transport/bookings`
  - `POST /api/v1/transport/bookings/{id}/confirm`
  - `POST /api/v1/transport/bookings/{id}/cancel`
  - `POST /api/v1/transport/bookings/{id}/rate`
  - `POST /api/v1/transport/bookings/{id}/incident`
- **Driver Workspace:**
  - `GET /api/v1/transport/driver/profile`
  - `POST /api/v1/transport/driver/onboard` (driver + vehicle registration)
  - `POST /api/v1/transport/driver/vehicles` (add vehicle)
  - `PATCH /api/v1/transport/driver/availability` (selected vehicle `available|busy|offline`, `lat`, `lng`)
  - `GET /api/v1/transport/driver/bookings`
  - `POST /api/v1/transport/driver/bookings/{id}/quote`
  - `POST /api/v1/transport/driver/bookings/{id}/decline`
  - `POST /api/v1/transport/driver/bookings/{id}/arrive`
  - `POST /api/v1/transport/driver/bookings/{id}/start`
  - `POST /api/v1/transport/driver/bookings/{id}/complete`
- **Admin Portal (`/api/v1/admin/transport/...`):**
  - `GET/POST/PATCH /api/v1/admin/transport/categories`
  - `GET /api/v1/admin/transport/drivers`, `POST /api/v1/admin/transport/drivers/{userId}/verify` (`approved|rejected|suspended`)
  - `GET /api/v1/admin/transport/vehicles`, `POST /api/v1/admin/transport/vehicles/{id}/verify`
  - `GET /api/v1/admin/transport/bookings`
  - `GET/PATCH /api/v1/admin/transport/policies`
  - `GET/PATCH /api/v1/admin/transport/incidents`
