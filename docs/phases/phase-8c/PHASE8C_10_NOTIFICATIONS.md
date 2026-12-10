# ABASHYAKA — PHASE 8C.10 Customer Engagement Notifications

**Date:** 10 December 2026
**Branch:** `abashyaka-dev-11-experience`
**Predecessor:** Stage 8C.9 (`PHASE8C_9_ADMIN_EXPERIENCE.md`)
**Status:** **COMPLETE (backend + Flutter) — device tap verification PARTIAL (emulator input/network degradation). Production NOT modified.**

---

## Scope delivered (Task 10 of the Phase 8C prompt)

Engagement notifications on the existing FCM/SSE hub, with three explicitly classified delivery classes:

| Class | Triggers | Gates |
|---|---|---|
| **Promotional** | Offer published → followers of the business; opted-in customers (marketing) | Personalization opt-out blocks all; marketing flag required for non-followers; quiet hours suppress; daily cap (default 2, `ENGAGEMENT_PROMO_DAILY_CAP`); dedup per offer |
| **User-requested** | Price drops below subscription baseline | Immediate; bypasses marketing/quiet/cap by design (explicit subscription) |
| **Reminders** | Appointments & service bookings starting in 18–30h (5-min ticker scan) | Delayed while in quiet hours (wide window guarantees a later non-quiet tick); dedup per booking |

Transactional commerce/service notifications (8A four-event policy, 8B.10 matrix) are untouched and remain separate. FCM OTP auth untouched. All copy is privacy-safe (business/product names only; no patient names, addresses, or booking details on lock screens).

### 1. Migration 107 (dev-applied only)

- `notifications.dedup_key` + partial unique index `(user_id, dedup_key) WHERE dedup_key IS NOT NULL` — restart-safe dedup on top of the hub’s in-memory event-ID dedup.
- `price_alerts` (user, product, baseline price, active flag).

### 2. Backend (`engagement_notifications.go` + hub/moderation hooks)

- **Engine**: preference loading (opt-out/marketing/quiet hours `HH:MM` in Asia/Kolkata), quiet-window evaluation incl. overnight wrap, daily promo cap counting, claim-check before publish, publish via `hub.Publish` (SSE + FCM on the existing `orders` channel, `SendFCM`).
- **Offer fanout**: `moderation.ApproveOffer` gained an optional `offerPublishedPublisher` hook (wired in `main.go`) fired after the pending→published transition; fanout targets followers ∪ marketing opt-ins (followers win dedup), applying opt-out/quiet/cap gates per user.
- **Price alerts**: `POST/GET/DELETE /customer/price-alerts` (baseline = current price at subscription; 404 when product unavailable). `merchantUpdateProduct` now calls `checkPriceDropAlerts` after commit when price changed — subscribers below whose baseline the new price falls are notified once per distinct dropped price.
- **Reminder ticker**: `startEngagementReminders` goroutine (30s initial delay, 5-min interval) scanning `service_requests` in the 18–30h window (appointments = `doctor_id IS NOT NULL`), skipping quiet-hours users per tick.
- **Hub**: `Event.DedupKey` persisted with `ON CONFLICT DO NOTHING`; plain-insert fallback for pre-107 schemas (caught by the 8B.10 matrix test during this stage — fixed and re-verified).

### 3. Flutter

- `PriceAlertToggleButton` (bell) in `customer_activity_provider.dart`: reflects server subscription state (`GET /customer/price-alerts`), sign-in guard, toggle via POST/DELETE.
- ProductDetail AppBar now: bookmark (8C.7) → **price-alert bell** → share; alert state loads on open.
- Delivery surfaces already existed and needed no changes: Home notifications sheet (bell + list from `inAppNotificationsProvider`), Notification Settings in Profile (personalization opt-out, marketing opt-in, quiet-hours preset — all 8C.1). Engagement rows flow into the same `notifications` store/SSE, so they appear in the sheet and via FCM tray automatically.

### 4. Contract

`api/openapi.yaml` (CRLF preserved, 327 paths): `/customer/price-alerts`, `/customer/price-alerts/{productId}`.

## Tests executed (10 December 2026)

| Check | Result |
|---|---|
| `TestEngagementNotifications` (follower notified; quiet-hours marketing user suppressed; opted-out user suppressed; per-offer dedup; daily cap=1 blocks second offer; price-alert create/list/drop/dedup-at-same-price/second-drop/delete-stops; bogus product 404; appointment reminder fires once + dedup; quiet-hours service reminder delayed) | **PASS** |
| Regression `TestMerchantStageWalkEmitsMatrixEvents` + `TestServiceRequestNotificationMatrix` (hub insert change) | **PASS** (after fallback fix) |
| Full Go suite | **4 pre-existing HEAD failures only** |
| Flutter analyze (touched files) | clean |
| Live API | price-alerts route 401 unauthenticated (registered); migration 107 applied to dev |

## Device verification — PARTIAL (emulator degradation, continued)

APK `1f8d6437…f7c` installed on all three emulators (5554/5556/5558).

**Verified on 5554:** ProductDetail renders the new bell between bookmark and share (screenshot); business detail Follow state persisted from 8C.7 flows; navigation to product flows works intermittently.

**Blocked:** bell tap → `price_alerts` row and `product_viewed` emission could not be landed in this session — synthetic taps on this emulator execute late/out-of-order (screens change between capture and hierarchy dump), the same degradation documented in 8C.7/8C.8. The toggle’s exact endpoint behavior is covered by the Go test above (create/list/drop/dedup/delete), and the button component follows the identical pattern as the device-proven 8C.7 follow toggle.

Evidence: `docs/phases/phase-8c/screenshots/8c10-*.png`. Recommend one healthy-session pass: open product → tap bell → confirm row in `price_alerts` + filled bell; drop price via merchant → notification in Home sheet.

## Decisions / assumptions

- **Classification over uniformity**: promotional vs user-requested vs essential tested differently on purpose (documented in code). Quiet hours delay reminders instead of dropping them — a dropped reminder is worse than a late one.
- **Cap = 2/day default**, env-tunable without deploy.
- **No per-user timezone field exists**; quiet hours evaluate in Asia/Kolkata (platform operating region) — documented in code.
- **Hub fallback insert** keeps older schemas working during rollout (caught by regression test).
- Locality targeting for marketing broadcasts is not implemented (no server-side user locality stored); followed-business targeting is the precise mechanism.

## Known limitations / risks

- Migration 107 dev-only (backup `/tmp/opencode/8c10-backup/abashyaka-pre-8c10.dump`).
- Reminder ticker assumes a single API instance for claim-check races (DB unique index still prevents duplicate rows; worst case is a duplicate push after restart inside the window).
- Device tap verification outstanding (above), tracked with the 8C.7/8C.8 deferred items.

## Recommended next task

**Stage 8C.11** — Performance, privacy & accessibility hardening (skeleton/lazy-loading/cursor pagination audit, debounce/cancellation checks, measured p95 for home/search/autocomplete, reduced-motion + contrast + large-text pass, EN/OR localization completeness for new 8C surfaces).
