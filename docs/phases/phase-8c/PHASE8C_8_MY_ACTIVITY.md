# ABASHYAKA — PHASE 8C.8 Buy Again / Book Again / My Activity

**Date:** 10 December 2026
**Branch:** `abashyaka-dev-11-experience`
**Predecessor:** Stage 8C.7 (`PHASE8C_7_SAVED_FOLLOWS_RECENT.md`)
**Status:** **COMPLETE (backend + Flutter) — device verification PARTIAL (emulator network degradation blocked populated capture; see Device verification). Production NOT modified. No migration required.**

---

## Scope delivered (Task 8 of the Phase 8C prompt)

Customer convenience surfaces unified behind one **My Activity** screen (new Profile entry), with revalidated repeat-purchase flows that always require fresh confirmation and never auto-submit or reuse expired quotations.

### 1. Backend (`backend/cmd/api/customer_activity.go`, all `requireAuth`, no migration)

| Endpoint | Behaviour |
|---|---|
| `GET /customer/buy-again` | Products from completed/delivered orders, **revalidated at read time**: currently published, in stock (`stock_status ≠ out_of_stock`, quantity > 0 when finite), approved non-synthetic partner; shows **current** price |
| `GET /customer/book-again` | Services from completed requests requiring the service still active **and** the professional still `accepts_requests`; current indicative price range |
| `GET /customer/activity?limit=` | Unified timeline (limit 1–100, default 30): orders + non-doctor service requests + doctor appointments (`doctor_id IS NOT NULL`), newest first; order rows carry `has_invoice` when a **generated** billing PDF exists |

Invoice access reuses the pre-existing routes (verified already registered): `GET /orders/{id}/documents` (customer-scoped list) + `GET /billing/documents/{id}/pdf`. No billing changes needed.

### 2. Flutter (`my_activity_screen.dart`, `customer_activity_provider.dart`, Profile entry)

- **Buy again** rail → confirmation sheet that **re-fetches the fresh product** (`GET /businesses/{id}/products`) and revalidates publication/price/stock before enabling Add-to-cart; quantity stepper bounded by finite stock; total at current price. Add goes through the existing `cartProvider` (same validations as product screens); failures surface the standard unavailable message. Nothing auto-submits.
- **Book again** rail → confirmation sheet (current indicative range; explicit note that pricing is re-confirmed in a fresh quotation) → pushes the existing `ServiceRequestScreen` prefilled with the service — a brand-new request; expired quotations are never touched.
- **Recent activity** timeline: kind icon chip, title/subtitle/reference/date, amount (orders/appointments), humanized status pill; tap routes to existing screens (OrderTracking, ServiceRequestStatus, AppointmentHistory). Orders with `has_invoice` show **View invoice** → customer documents → existing `BillingPdfViewerScreen`.
- Loading skeletons (palette-safe), honest empty state, error state with Retry, pull-to-refresh. Profile gains a **My Activity** tile between My Orders & Bookings and My Appointments.
- Existing surfaces unchanged and reused: order history/tracking, appointment history, saved addresses, cart/checkout, support endpoints from 8B.

### 3. Contract

`api/openapi.yaml` (CRLF preserved, 321 paths): `/customer/activity`, `/customer/buy-again`, `/customer/book-again`. (Invoice routes were already documented.)

## Tests executed (10 December 2026)

| Check | Result |
|---|---|
| `TestCustomerActivityBuyBookAgain` (buy-again current-price after post-purchase change + out-of-stock exclusion; book-again non-accepting professional exclusion; timeline union kinds + invoice flag + desc ordering; cross-account isolation; limit validation 400; unauthenticated 401) | **PASS** |
| Regressions (8C.1–8C.7 Go tests incl. saved/follows, home, recommendations, search, explore, nearby doctors) | **PASS** |
| Full Go suite | **4 pre-existing HEAD failures only** (unchanged baseline) |
| Flutter widget tests: new `my_activity_test` (buy/book/timeline rendering + invoice affordance; empty state), saved/home/explore/nearby/business-detail suites | **PASS (22/22 in batch)**; analyze clean on touched files |
| Live API smoke (container): unauthenticated `GET /customer/activity` → 401 (route registered, auth enforced) | **PASS** |

Bug caught by tests: fixture `service_requests` lacked doctor columns — test now adds them idempotently (test-only).

## Device verification — PARTIAL (emulator network degradation)

APK `83fb80a1…e27` built and installed on `emulator-5554` (Pixel_8), `emulator-5556`, `emulator-5558` — Success ×3.

**Verified on 5554:**
- Profile → **My Activity** tile present in place (screenshot).
- My Activity opens with correct header; **loading skeletons** render correctly; after Dio timeouts the intended **error state with Retry** renders (screenshot) — i.e., all local UI states behave per spec.
- Retry re-fires loads (skeleton returns).

**Blocked this session (honest):** populated sections could not be captured. New tunnel connections from the emulator consistently stall (30s Dio timeouts, zero activity-endpoint lines in nginx logs) while pre-existing pooled connections (home polling) keep working — the same degradation pattern documented in 8C.7. Buy/book-again confirmation sheets and invoice viewing therefore remain device-unverified this round; they are covered by the Go tests (endpoint/revalidation logic), widget tests (rendering), and code-level wiring to existing cart/request/viewer flows. Dark-mode capture also skipped for the same reason (construction is palette-token-only throughout the new screen).

Evidence: `docs/phases/phase-8c/screenshots/8c8-*.png` (profile entry, loading, error states). Recommend a short re-verification on a healthy emulator/network: open My Activity with a user who has a completed order + generated invoice, confirm Buy Again sheet → cart, Book Again → request screen, Invoice → PDF viewer.

## Decisions / assumptions

- **Dedicated endpoints instead of reusing Home sections** in the new screen: explicit contracts, independently testable revalidation, and the Home rails remain untouched.
- **Fresh-fetch inside the Buy Again sheet** (not just trusting the list payload): price/stock are revalidated at confirmation time, satisfying “validate current price/inventory/partner/coverage” at the moment of action; cart insertion reuses the standard cart validations as a final guard.
- **Book Again never reuses quotations**: it only prefills a new `ServiceRequestScreen`; pricing/availability are re-derived by the normal request flow.
- **Invoice flag = generated PDF exists** (not merely issued): the button only appears when the viewer can succeed.
- Device session user has no completed orders in dev, so even on a healthy network the populated sections need either seeded history for that account or a QA account with history (see re-verification note).

## Known limitations / risks

- No migration; nothing production-related changed. API redeployed to dev stack only.
- Timeline `amount` for orders uses `grand_total` (major units, consistent with product prices); appointment amounts derive from `consultation_fee_minor`.
- Populated-device verification outstanding (above) — tracked as follow-up along with the 8C.7 populated-Saved capture.

## Recommended next task

**Stage 8C.9** — Admin Customer Experience Management (Experience Overview, Home Feed Manager polish, Featured Collections admin over the 8C.6 table, search/recommendation settings surface, engagement analytics) inside the existing Admin portal.
