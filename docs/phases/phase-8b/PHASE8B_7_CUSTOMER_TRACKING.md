# ABASHYAKA — PHASE 8B.7 Customer Tracking: Quotation Review, Reschedule, Completion, Reviews & Disputes

**Date:** 8 December 2026
**Branch:** `abashyaka-dev-10-services`
**Predecessor:** Stage 8B.6 (`PHASE8B_6_CUSTOMER_MOBILE.md`)
**Status:** **COMPLETE — Go API + OpenAPI + Flutter UI + widget tests; no APK built, no emulator acceptance; shared development/production NOT modified**

---

## Scope delivered

### 1. Backend — new customer action APIs (`backend/cmd/api/service_request_actions.go`)

| Endpoint | Behaviour |
|---|---|
| `POST /api/v1/requests/{id}/reschedule` | Customer-initiated proposal. Statuses `requested`/`accepted`/`scheduled` → `rescheduled`. Slot path swaps capacity under UUID-order locking with closed-date validation; free-form `requested_for` (RFC3339) only when the request has no `slot_id` (409 otherwise). Emits an immutable `rescheduled` event. |
| `POST /api/v1/requests/{id}/review` | Status must be `completed`; `rating` 1–5; `comment` ≤1000 chars; one review per request (`UNIQUE(request_id)` → 409 on duplicate). |
| `GET /api/v1/businesses/{id}/reviews` | Public review list (`requireAuth`): `rating`/`comment`/`created_at` only — no customer PII. Returns `meta.count` and `meta.average_rating`. |
| `POST /api/v1/requests/{id}/support` | `{reason(5–1000), dispute?}`. Always files a row in the existing `reports` table (`target_type='service_request'`). `dispute=true` additionally requires status `in_progress`/`completed` (409 otherwise), sets `status='disputed'` and records a `disputed` event. |

### 2. Backend — detail/list enrichment (`backend/cmd/api/main.go`)

- `GET /requests/{id}` now includes `reschedule_initiated_by` (`customer`/`merchant`) derived from the latest `rescheduled` event actor, so the customer UI hides *Confirm new time* for their own proposals.
- `GET /customer/requests` rows now include `reference_code` and `quotation_total_minor` (approved quotation preferred, else submitted, else 0).

### 3. Migration 098 (`backend/migrations/098_service_request_reviews.sql`)

Additive `service_request_reviews` table: `request_id UUID UNIQUE`, `business_id`, `customer_user_id`, `rating SMALLINT CHECK (1–5)`, `comment TEXT CHECK (length ≤ 1000)`, indexes on `business_id`/`customer_user_id`, customer grants. **Validated only on a disposable scratch DB (`phase8b_mig098`, dropped after verification); NOT applied to shared development/production.**

### 4. Contract & fixtures

- `api/openapi.yaml`: 4 new paths + `ServiceRequest` fields (`reference_code`, `quotation_total_minor`, `reschedule_initiated_by`) + `ServiceRequestReview` schema. YAML parse validated (293 paths).
- `security_integration_test.go` fixture DDL extended with `service_quotations`/`service_quotation_items`/`service_request_reviews` so the `/customer/requests` ownership test still runs.

### 5. Flutter — `service_request_status_screen.dart` rewrite (Screen 18)

| Capability | Detail |
|---|---|
| 16-state pipeline timeline | Conditional quotation steps (`Quotation Submitted`/`Quotation Approved`), legacy `en_route` alias, terminal statuses `{completed, cancelled, declined, rejected, no_show}` stop the 4s poll |
| Quotation review | Itemised lines, version, total, payment disclosure, rejection reason; `quotation_approve` → `POST /quotations/{id}/approve`; `quotation_reject` → reason sheet → `quotation_reject_confirm` → `POST /quotations/{id}/reject` |
| Cancel | Now sends `{'reason': reason}` with the existing modal reasons |
| Customer reschedule | `customer_reschedule` → free-form date+time pickers (`reschedule_pick_time`) when no `slot_id`, or 14-day slot sheet (`reschedule_date_*`/`reschedule_slot_*`/`reschedule_confirm_slot`) when a slot exists; posts `/requests/{id}/reschedule`; customer-initiated proposals set `reschedule_initiated_by=customer` and hide `customer_confirm_reschedule` |
| Completion card | `completed` shows *Confirm Completion* with `open_review` + `open_support` |
| Review sheet | `review_star_1..5`, `review_comment`, `review_submit` → `POST /requests/{id}/review`; duplicate → 409 snackbar |
| Report/dispute sheet | `support_reason`, `support_dispute_toggle` (only for `in_progress`/`completed`), `support_submit` → `POST /requests/{id}/support` |
| Reference display | `Reference {code}` on the status card |
| Tracking fix | Live status fetch now keys off `requestId ?? request.id`, so opening the tracker from order history (request object only) polls and enriches correctly |

### 6. Flutter — other screens & model

- `ServiceRequest` model: new `referenceCode`, `quotationTotalMinor` fields (fromJson + props).
- `order_history_screen.dart`: request tiles show `#REF` in the subtitle and the quotation total (`₹450`) as trailing value.
- `service_pro_screen.dart` (Screen 13): Customer Reviews card wired to `GET /businesses/{id}/reviews` — loading state, real rating/comment/date list, empty fallback; count uses live review count once loaded.

### 7. Bug fix found by tests

`Route.didPop` completes the `popped` future **immediately**, so the original `.whenComplete(controller.dispose)` on the three bottom sheets disposed `TextEditingController`s while the sheet was still animating out (crash: *A TextEditingController was used after being disposed*). Replaced with a `_SheetControllerScope` widget that disposes the controller only when the sheet route unmounts (after exit animation).

---

## Tests executed (8 December 2026)

| Check | Result |
|---|---|
| New `test/service_request_actions_test.dart` (quotation approve POST, decline-with-reason POST, completed→review POST, completed→dispute POST with `dispute:true`, customer reschedule via date+time pickers with `requested_for` payload and hidden confirm button) | **5/5 PASS** |
| New order-history test (reference code + quotation total rendering) in `test/order_history_test.dart` | **6/6 PASS** (file total) |
| Regression `test/service_request_status_test.dart` (incl. large-text cancel scroll, declined pipeline, 4s poll stop) | **7/7 PASS** — one test updated to `ensureVisible` the Cancel button because 8B.7 added a Reschedule action that shifted the bottom row; assertions unchanged |
| Full `flutter test` suite | **224/224 PASS** (218 after 8B.6 + 5 + 1 new) |
| `flutter analyze` on all 7 touched files | **No issues found** |
| `dart format` on touched files | Applied |
| `go test ./cmd/api/ -run 'TestCustomerRescheduleReviewAndSupport\|TestCustomerRequestsHistoryFields'` (disposable DSN) | **PASS** (`ok ... 4.732s`) |
| Full Go suite (earlier this stage, same DSN) | same **4 pre-existing HEAD failures** only; all Phase 8B packages PASS |

No APK built in this stage; no emulator/OTP validation performed. Android acceptance deferred to a device-build stage.

---

## Decisions / assumptions

- **Disputes reuse `reports`** rather than a new table — the admin dispute centre already consumes it; `target_type='service_request'` links the row, and the request itself moves to `disputed`.
- **Reviews are per-request, not per-business-aggregate**: `service_request_reviews.business_id` feeds the business review list; one review per completed request.
- **Free-form reschedule only when no `slot_id`** — slot-backed bookings must swap capacity, never bypass it (409 otherwise), preserving 8B.4 capacity rules.
- **`reschedule_initiated_by` comes from event actor** — no schema change; the merchant accept path (`rescheduled→scheduled`) remains 8B.8.
- **Quotation totals in history** prefer approved, fall back to submitted, else 0 — never fabricate an amount.

## Known limitations / risks

- Pre-existing bug (out of scope, NOT fixed): `POST /requests` rejects `requested_for` without `slot_id` (`SLOT_REQUIRED`) while `ServiceRequestScreen`'s date picker sends one — noted as a follow-up for 8B.8/8B.9 review.
- Review submission and dispute filing exercised only against mocked Dio; live API + merchant/admin follow-ups are later stages.
- `GET /businesses/{id}/reviews` requires auth; logged-out shells show the empty state rather than failing loudly.
- Migration 098 remains **unapplied** to shared development/production, consistent with all Phase 8B migrations to date.

## Recommended next task

**Stage 8B.8** — Merchant Android workspace: quotation authoring/submit, reschedule accept/reject, stage advancement (`scheduled`→…→`completed`), no-show, and review visibility.
