# ABASHYAKA — BRANDING, FCM NOTIFICATIONS & RIDER WORKFLOW AUDIT

**Repository:** `D:\grepmind-near`  
**Branch:** `abashyaka-dev-8-payment`  
**Mode:** ANALYSIS ONLY (no source code, database, Firebase, or APK changes made)  

---

## 1. Understanding of Founder Requirements
1. **Complete Abashyaka Branding:** Identify all user-facing `Grepmind` / `Grepmind Near` / `GrepMind` variations across mobile, web, backend messages, and notifications while preserving internal Go module (`grepmind-near`), Flutter package (`grepmind_mobile`), DB names, and historical `GN-` order/invoice records.
2. **Customer FCM Reduction:** Reduce normal customer push notifications to **4 key events** (`Order Placed`, `Partner Accepted`, `Verified Payment Confirmation`, `Order Delivered`), while retaining exceptional alerts (`rejected`, `cancelled`, `payment failed`, `refund`, `delivery failed`, `OTP`) and keeping all intermediate statuses on SSE/API.
3. **Merchant & Rider Rich Notifications:** Include readable order numbers, item counts/amounts/payment status (Merchant), and pickup/locality/earnings/COD collection (Rider) without exposing customer phone numbers, full addresses, or OTPs on lock screens.
4. **Rider Order Number & Completed History:** Fix missing readable order numbers in Rider workspace and missing completed delivery history.
5. **Security & Financial Integrity:** Preserve all 7 disabled live financial gates (`f|f|f|f|f|f|f`), UPI payment-before-acceptance rule, COD unpaid-until-collected rule, and historical exception `GN-5C2620CF`.

---

## 2. Old Branding Reference Inventory
- **Mobile (`apps/mobile/lib/`):** `package:grepmind_mobile/...` is an internal Dart package identifier (keep to avoid breaking imports). User-facing notification channels (`notification_channels.dart`) and `strings.xml` already use `Abashyaka` / generic names.
- **Backend (`backend/internal/`):** `"grepmind-near/backend/..."` is the internal Go module path (do not rename).
- **Order Number Prefix (`GN-` vs `AB-`):** Historical orders (`GN-62DD2476`, `GN-B188A695`, `GN-5C2620CF`) and invoices (`MRC-INV/2026-27/000003`, `000004`) must be preserved. Switching new orders to `AB-` is optional and requires founder decision (no compatibility break if order number is treated as an opaque string, but regex/search filters expecting `GN-` must be checked).

---

## 3. Existing Notification Architecture
- **Backend Hub:** `backend/internal/notifications/hub.go` (`Hub.Publish` persists to DB, deduplicates by `event.ID` in-memory, broadcasts to SSE subscribers, and dispatches FCM to all active devices in `regs` via `fcmSvc.Send`).
- **FCM OTP Isolation:** `backend/internal/auth/fcm_otp_provider.go` sends OTPs directly via `fcmSvc.Send` on the `verification` channel, isolated from order/delivery `Hub.Publish`.
- **Flutter Client:** `apps/mobile/lib/core/notifications/notification_manager.dart` listens to `FirebaseMessaging.onMessage` and `FirebaseMessaging.onMessageOpenedApp`, displaying local notifications via `flutter_local_notifications`.

---

## 4. Current vs. Proposed Notification Event Matrix

| Event | Current Customer FCM | Proposed Customer FCM | SSE / API |
|---|---|---|---|
| Order Placed | Yes | **Yes (1/4)** | Yes |
| Payment Verified (UPI) | Yes | **Yes (2/4)** | Yes |
| Partner Accepted | Yes | **Yes (3/4)** | Yes |
| Preparing / Ready / Rider Assigned / Picked Up / Out for Delivery | Yes (each `delivery.status` at `deliverydispatch/service.go:1071,1081` publishes FCM!) | **No (SSE/API only)** | Yes |
| Order Delivered | Yes | **Yes (4/4)** | Yes |
| Rejected / Cancelled / Payment Failed / Refund / Delivery Failed / OTP | Yes | **Yes (Exceptional)** | Yes |

---

## 5. Actual Duplicate Notification Root Causes
1. **Every intermediate delivery state publishes FCM:** `backend/internal/deliverydispatch/service.go:1071,1081` calls `s.hub.Publish` for `Rider assigned` and every `delivery.status` transition, causing multiple customer pushes per order.
2. **All active devices receive FCM:** `Hub.Publish` (`hub.go:219`) loops over all `regs` for `event.UserID`—if old installation tokens are not revoked on logout/role-switch, a device can receive duplicate or cross-role pushes.
3. **Foreground `onMessage` + Local Notification:** `notification_manager.dart:206,363` shows a local notification for every foreground FCM message.

---

## 6. Merchant Notification Analysis
- New order notifications should include readable `order_number`, item count, total amount, and verified payment method/status (`UPI — Verified` or `COD`), and tap-navigate directly to the Merchant order detail screen.
- Unpaid UPI orders must never trigger Merchant acceptance notifications.

---

## 7. Rider Assignment Notification Analysis
- **Root Cause:** `backend/internal/deliverydispatch/service.go:348` publishes `delivery.offer` with only `{"offer_id", "job_id", "expires_at"}` — missing `order_number`, `pickup_business_name`, `delivery_locality`, `payment_method`, `cod_amount_minor`, and `estimated_earnings_minor`.
- **Privacy:** Lock-screen notification text must omit customer phone numbers, full residential addresses, and delivery OTPs.

---

## 8. Rider Order Number Root Cause (Task 5)
- **Backend:** `order_number` has **0 occurrences** in `backend/internal/deliverydispatch/service.go`. Rider offer and active assignment DTOs only return `job_id` / `order_id` (UUIDs).
- **Frontend:** `apps/mobile/lib/core/screens/rider_workspace_screen.dart` has **0 occurrences** of `order_number` / `orderNumber`.
- **Fix:** Join `order_number` in `deliverydispatch` SQL queries/DTOs (preserving UUIDs) and render `#<order_number>` in Rider offer, active delivery, and history cards.

---

## 9. Rider Completed Delivery History Root Cause (Task 6)
- **Backend:** `backend/cmd/api/main.go` exposes `GET /api/v1/rider/offers` and `GET /api/v1/rider/assignments/active`, but **no `GET /api/v1/rider/deliveries/history` (or `/assignments/history`) endpoint exists**. Completed deliveries drop off `/assignments/active` and are only visible as raw ledger rows in `/rider/earnings`.
- **Fix:** Add read-only `GET /api/v1/rider/deliveries/history` (filtered by authenticated rider ID, returning `order_number`, merchant name, payment method, status, and earnings) and add a `Completed` / `History` tab in `rider_workspace_screen.dart`.

---

## 10. Affected Backend & Frontend Files
- `backend/internal/notifications/hub.go` (central notification policy & event filtering)
- `backend/internal/deliverydispatch/service.go` (`order_number` in offers/assignments, `delivery.offer` payload, history query)
- `backend/cmd/api/main.go` (`GET /api/v1/rider/deliveries/history` route)
- `apps/mobile/lib/core/notifications/notification_manager.dart` (tap routing & deduplication)
- `apps/mobile/lib/core/screens/rider_workspace_screen.dart` (`order_number` display & completed delivery history tab)

---

## 11. Security & Financial Regression Risks
- **Security:** `Hub.Publish` must enforce recipient role/ownership and revoke stale FCM tokens on logout/role switch. FCM failures are non-blocking (`log.Printf` only) and do not fail order/payment/delivery transactions.
- **Financial:** All 7 live financial gates remain `false` (`f|f|f|f|f|f|f`); `GN-5C2620CF` and historical `GN-` records remain untouched.

---

## 12. Priority Findings
- **Critical:** Recipient isolation & stale token revocation on logout/role-switch; preserving UPI payment-before-acceptance and COD unpaid-until-collected.
- **High:** Customer 4-event FCM policy; Merchant & Rider rich payloads; Rider `order_number` visibility; Rider completed delivery history endpoint & UI.
- **Medium:** `AB-` prefix evaluation (optional).

---

## 13. Proposed Implementation Sequence & Deployment Impact
1. Backend: Centralize Customer 4-event FCM policy in `hub.go` / `deliverydispatch/service.go`, enrich Merchant/Rider payloads, add `order_number` to Rider DTOs, and add `GET /api/v1/rider/deliveries/history`.
2. Frontend: Update `rider_workspace_screen.dart` (`order_number` + `History` tab) and `notification_manager.dart` tap routing.
3. **Deployment:** Requires **backend staging redeploy** and **1 consolidated APK rebuild** after founder approval.

---

## 14. Decisions Requiring Founder Approval
1. Approve Customer 4-event normal FCM policy + exceptional alerts.
2. Approve `GET /api/v1/rider/deliveries/history` + `order_number` in Rider DTOs/UI.
3. Decide whether new orders should switch from `GN-` to `AB-` prefix (optional).
