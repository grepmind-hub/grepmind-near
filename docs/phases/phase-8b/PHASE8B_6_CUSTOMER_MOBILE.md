# ABASHYAKA — PHASE 8B.6 Customer Mobile: Local Services Hub, Detail & Request

**Date:** 8 December 2026
**Branch:** `abashyaka-dev-10-services`
**Predecessor:** Stage 8B.5 (`PHASE8B_5_QUOTATION_ENGINE.md`)
**Status:** **COMPLETE — Flutter UI + widget tests; no APK built, no emulator acceptance; shared development/production NOT modified**

---

## Scope delivered

### 1. Service model Phase 8B fields (`apps/mobile/lib/core/models/business.dart`)
| Field | Purpose |
|---|---|
| `priceMinor` / `pricingModel` / `priceType` | Dual pricing (minor units + `fixed`/`starting_from`/`visit_charge`/`quotation`/`hourly`) |
| `serviceMode` / `durationMins` / `exclusions` | `doorstep`/`in_store`/`remote`, duration, exclusions copy |
| `urgentAvailable` / `serviceCategorySlug` | Urgency badge, 24-trade category link |
| `priceText` | ₹ formatting from `priceMinor`; `Price on request` for quotation model |
| `pricingModelLabel` / `isQuotationBased` | `Fixed price`, `Starting from`, `Visit charge`, `Custom quotation` |

### 2. New screens
| Screen | Behaviour |
|---|---|
| `local_services_hub_screen.dart` | **Local Services hub** — trade category chips from `GET /services/categories`, professional cards via `businessesProvider.search(categorySlug: 'services')`, search bar → existing `SearchResultsScreen`, empty/loading/error states |
| `service_detail_screen.dart` | Pricing chips, quotation banner ("priced after inspection… itemised quotation… Pay directly to the professional"), duration/mode/exclusions, category-aware CTAs (`Request Service` → `ServiceRequestScreen`, `Book` → `BookingSchedulerScreen`; quotation → `Get quotation`), catalog refresh via `businessDetailProvider` without dropping widget-provided service on failure |

### 3. Service request screen rewrite (`service_request_screen.dart`)
| Capability | Detail |
|---|---|
| Service address picker | Reuses `CustomerAddressesScreen(selectAddress: true)` + manual free-text fallback; submits structured `service_address` |
| Problem photographs | `image_picker` up to **6** images → `POST /media/upload` (`purpose: service_request`) → `problem_media_urls` on submit |
| Pre-submit review step | `_showReview` summary (business, service, description, address, photos) with back-to-form before final `POST /businesses/{id}/requests`; CTA keyed `service_request_cta`, description field keyed `service_request_description` |
| Requested-for scheduling | Optional `requested_for` ISO timestamp preserved |

### 4. Routing
- `categoryDestination('services')` → `LocalServicesHubScreen` (was previously unmapped/generic).

---

## Tests executed (8 December 2026)

| Check | Result |
|---|---|
| `flutter test test/local_services_hub_test.dart` (hub renders, fixed-price detail CTAs, quotation `Get quotation` + banner, request review flow incl. empty-description snackbar, Service model parse) | **5/5 PASS** |
| Regression: `categories_directory_test`, `search_results_screen_test`, `service_request_status_test`, `booking_scheduler_test`, `business_detail_screen_test`, `business_actions_test` | **20/20 PASS** |
| Full `flutter test` suite | **218/218 PASS** (baseline 213 + 5 new) |
| `flutter analyze` on all 6 touched files | **No issues found** |
| `dart format` on touched files | Applied |
| `go test ./...` with disposable DSN | same **4 pre-existing HEAD failures** only (`TestLocalRetailPickup`, `TestOwnershipAndTenantRoutes`, `TestPlatformCheckoutPartnerSelectionIdempotencyAndStockRestoration`, `TestPlatformFulfillmentIsolationTransitionsRejectionAndNotifications`); all Phase 8B packages PASS |

No APK built in this stage; no emulator/OTP validation performed. Android acceptance deferred to the stage that requires a device build.

---

## Decisions / assumptions

- Hub professionals come from the shared `businesses` search (services category) rather than a new endpoint — no backend change needed for 8B.6.
- Photo upload reuses the existing `POST /media/upload` contract (OpenAPI already documents it); no media backend changes.
- Quotation banner copy mirrors founder-approved Task 11 direct-pay disclosure; no payment-intent UI exists by design.
- `?serviceAddress` null-aware element applied per `dart fix` (Dart 3.8) so a null address omits the key entirely.

## Known limitations / risks

- Live address picker, photo upload, and review→submit path not yet exercised against a running API on a device (widget tests use mocked Dio).
- Hub professional list depends on businesses being indexed with `categorySlug: services`; empty state covers the gap.
- Pre-submit review does not yet cover reschedule/cancel flows (stage 8B.7).

## Recommended next task

**Stage 8B.7** — Customer quotation approval UI (list/approve/reject on `ServiceRequestStatusScreen`), tracking fixes for the new lifecycle states, cancel/reschedule with reasons, completion confirmation, review submission, and dispute initiation.
