# ABASHYAKA — PHASE 8B.10 Notifications: FCM Matrix + SSE Events for Requests & Quotations

**Date:** 11 December 2026
**Branch:** `abashyaka-dev-10-services`
**Predecessor:** Stage 8B.9 (`PHASE8B_9_ADMIN_LOCAL_SERVICES.md`)
**Status:** **COMPLETE — backend policy + events + privacy tests + OpenAPI; no client changes needed in this stage; no migration; shared development/production NOT modified**

---

## Scope delivered

### 1. Audited notification matrix (`backend/cmd/api/service_request_notifications.go`)

A single server-side policy table mirrors the audit image-`11` matrix (intermediate operational steps stay SSE-only; milestones push):

| Recipient | FCM | Statuses |
|---|---|---|
| Customer | **Push** | `accepted`, `declined`, `rejected`, `scheduled`, `rescheduled`, `quotation_submitted`, `completed`, `cancelled`, `no_show`, `disputed` |
| Customer | SSE-only | `requested`, `professional_travelling`, `arrived`, `inspection_completed`, `quotation_approved`, `quotation_rejected`, `in_progress`, healthcare-only statuses |
| Merchant | **Push** | `rescheduled` (customer proposed a new time), `disputed` |
| Merchant | SSE-only | everything else (including quotation approval — in-app refresh surfaces it) |

`publishServiceRequestStatus` emits **both** a customer-addressed event (when the request has an owner) and a merchant-addressed event per transition, with:

- **Stable event IDs** — `service_request.status_updated:{request}:{status}:cust|biz:{status}` — so the hub's 10-minute dedup suppresses double delivery (e.g. retry storms).
- **Privacy-safe copy** via `formatPrivacySafeServiceRequestNotification` (modelled on the healthcare pattern): title/body mention only the service stage — never phone numbers, street addresses, descriptions, or photo URLs.
- **Minimal payloads** — `{request_id, business_id, status, updated_at}` only.

### 2. Wiring: merchant status endpoint (`backend/cmd/api/main.go`)

- The status transaction now also reads `customer_user_id` in the same `FOR UPDATE` select, so the post-commit publisher can address the customer event without a second query.
- The previously raw inline publish (no `UserID`, no `SendFCM`, copy echoing the raw status string) is replaced by `publishServiceRequestStatus`, so **every** merchant-driven transition (including `/accept` and `/decline`, which route through the same handler) fans out per the matrix.

### 3. Pre-existing events audited (no changes needed)

| Family | Emission point | Policy already correct? |
|---|---|---|
| `service_request.created` | create handler | SSE + persisted; merchant workspace audio alert. FCM off by default (new work surfaces in-app); payload carries the customer description to the **merchant's own** subscribed workspace only — no lock-screen copy. Retained. |
| `service_request.rescheduled` | merchant reschedule (`appointment_reschedule.go`) | Customer-addressed; copy is generic. FCM flag left off — the `rescheduled` customer-push now arrives via the status matrix when the merchant confirms (`scheduled`). Retained. |
| `service_request.reschedule_requested` | customer reschedule (`service_request_actions.go`) | Merchant-addressed, generic copy. Retained (matrix `rescheduled` merchant-push complements it). |
| `service_request.reschedule_confirmed` | customer confirm | Merchant-addressed, generic. Retained. |
| `service_request.disputed` | customer support/dispute | Merchant-addressed. Retained. |
| `service_quotation.created` | create (8B.5) | Customer FCM only when `submit:true`. Retained. |
| `service_quotation.submitted` | submit (8B.5) | Customer FCM on. Retained. |
| `service_quotation.approved` | approve (8B.5) | Merchant SSE-only (channel `merchant_operations`, `SendFCM:false`). Retained. |
| `service_quotation.rejected` | reject (8B.5) | Merchant SSE. Retained. |

No changes to commerce/healthcare policies and no changes to FCM OTP authentication, per Task 10 constraints.

### 4. Contract

- `api/openapi.yaml` (CRLF preserved, 300 paths): the pre-existing `GET /events` description now documents all ten Phase 8B event families and the audited push policy. (An initial duplicate `/events` block from this stage was caught by path-count validation and removed before proceeding.)

---

## Tests executed (11 December 2026)

| Check | Result |
|---|---|
| `TestServiceRequestNotificationMatrix` — customer milestone FCM on; intermediate steps off; merchant FCM only for `rescheduled`/`disputed` | **PASS** |
| `TestFormatPrivacySafeServiceRequestNotification` — every lifecycle status's title+body contains no phone/address/description/photo markers and is non-empty | **PASS** |
| `TestMerchantStageWalkEmitsMatrixEvents` — drives requested→accepted→scheduled→professional_travelling→arrived→inspection_completed→in_progress→completed over HTTP; asserts 14 persisted notification rows (7 customer + 7 merchant), customer rows for every step, payload keys limited to `{request_id,business_id,status,updated_at}`, and no description/phone leakage in title/body/payload | **PASS** |
| `go vet ./cmd/api/` | **clean** |
| Full Go suite (`go test ./cmd/api/`, disposable DSN) | **4 pre-existing HEAD failures only** (`TestLocalRetailPickup`, `TestOwnershipAndTenantRoutes`, `TestPlatformCheckoutPartnerSelectionIdempotencyAndStockRestoration`, `TestPlatformFulfillmentIsolationTransitionsRejectionAndNotifications`) |
| OpenAPI YAML parse + path count (Python `yaml.safe_load`) | **300 paths**, exactly one `/events`, CRLF preserved |

---

## Decisions / assumptions

- **Status events fan out to both audiences from one emission point** — the merchant PATCH endpoint is the single chokepoint for all lifecycle transitions (accept/decline included), so the matrix lives in one function instead of being re-implemented per caller.
- **`service_request.created` stays SSE-only** — it is merchant-workspace surfacing (audio alert + list refresh), not a customer lock-screen event; the customer's milestone push starts at `accepted`.
- **Merchant FCM is deliberately narrow** — `rescheduled` and `disputed` are the only merchant actions that demand out-of-band attention; everything else is in-app/SSE, matching the commerce/healthcare "keep intermediate noise low" policy.
- **Stable IDs include the status slug** — retrying the same transition (idempotent PATCH) cannot double-push within the hub's 10-minute window.

## Known limitations / risks

- Pre-existing `SLOT_REQUIRED` bug (customer date-picker) still open — not in this stage's scope.
- Push delivery against real FCM devices is not exercised here (no device tokens in tests); delivery is asserted at the hub/persistence boundary. Device-side verification belongs to 8B.12 acceptance.
- `service_request.created` payload still includes the customer's free-text description for the merchant workspace subscription — it never reaches a lock screen (no FCM), but if a future change enables FCM on that event type, the description must be stripped first.

## Recommended next task

**Stage 8B.11** — Localization EN/OR for new/changed service strings; regression of healthcare/commerce flows. Then 8B.12 E2E acceptance.
