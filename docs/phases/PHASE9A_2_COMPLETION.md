# ABASHYAKA — PHASE 9A.2 Customer Website Completion

**Date:** 10 December 2026
**Branch:** `abashyaka-dev-12-customer-web`
**Predecessor:** `PHASE9A_CUSTOMER_WEBSITE.md` (initial release)
**Status:** **COMPLETE for dev/staging scope — production NO-GO (unchanged blockers)**

## What shipped

### Addresses (CRUD)
- `/addresses` page: list (default badge), create/edit form (label, recipient, line 1, locality, landmark, city Jajpur/Cuttack, state, PIN, phone, default flag), delete with confirm — full `/customer/addresses` CRUD mirroring mobile payloads.
- Checkout delivery now offers **inline address creation** (shared `AddressForm`), auto-selects the default/first saved address after save, and re-quotes on address change. No more “add it in the mobile app” dead end.

### Orders list + tracking
- `/orders`: customer order list (business, reference, date, items summary, total, humanized status).
- `/orders/[id]`: detail with status stepper (placed→accepted→preparing→ready→out-for-delivery→delivered), ETA, store phone, delivery address/notes, voucher code, itemized totals (paid-at-store semantics preserved), status timeline from `status_events`, **invoice PDFs** (generated documents only, via existing `/orders/{id}/documents` + `/billing/documents/{id}/pdf`), cancel (when cancellable), and support message (`POST /orders/{id}/support`).

### Service booking flow
- `/businesses/[id]/book?service=…`: service picker (radio cards with indicative pricing), 14-day date strip, server availability slots grouped Morning/Afternoon/Evening with remaining-capacity hints, saved-address select **or** free-text service address, description, review-and-submit to the existing `POST /businesses/{id}/requests` (slot-aware: `slot_id` + `requested_for` + `service_address` exactly like mobile). Confirmation screen with reference; nothing is auto-submitted and no quotation is reused.
- Entry points: business “Book service” per service card; Profile gains My Orders + Saved addresses tiles.

### Cloudflare hostname routing — documented, not executed
Tunnel configuration is **remotely managed** (`docs/deployment/CLOUDFLARE_APPROVAL_PLAN.md`: dashboard steps, approval required before any DNS/published route). Nothing in-repo manages DNS, and `customer.abashyaka.com` currently does not resolve (verified). Exact founder steps when approved:

1. Cloudflare dashboard → tunnel `abashyaka` (existing remotely managed) → Public Hostnames → Add `customer.abashyaka.com`.
2. Origin `http://nginx:80`, Host header `customer.abashyaka.com` (nginx vhost already added in 9A).
3. No Access policy on the customer hostname (public storefront); keep Admin gated as today.
4. Verify HTTPS from an external network + `/customer/` path isolation; SSE/API paths already route via the same vhost’s `/api/v1/`.

Origin side is fully prepared (vhost + compose service live), so activation is dashboard-only.

## Verification (executed 10 Dec 2026)

| Check | Result |
|---|---|
| `tsc --noEmit` | PASS |
| `eslint` | **clean** (effect setState patterns deferred; profile/address forms included) |
| `next build` | PASS |
| Playwright (live container, 8 specs: 9A entry + 9A.2 addresses/orders/profile/sign-in redirects/search shell) | **8/8 PASS** |
| Deploy | `abashyaka-customer:latest` `c893f62f74b3` healthy; nginx serves the new pages |
| Backend | zero Go changes; zero migrations |

Authenticated end-to-end (login → address create → order placement → tracking) remains blocked by the same scoped QA-OTP decision as 8C.9/9A (dev OTP delivery disabled; no auth weakening). All flows are contract-identical to mobile and covered by API tests; Playwright covers the unauthenticated shells and redirect gates.

## Decisions / assumptions

- Booking without a published slot still submits with `requested_for` absent (business confirms timing), exactly like mobile; slot selection is optional-but-preferred.
- Invoice links use the existing customer PDF route in a new tab (session-held token may require re-auth in some browsers — noted in UI).
- No Cloudflare/DNS changes executed (remotely managed + approval-gated by repo policy).

## Option A executed (10 Dec 2026) — authenticated pass complete

Per founder approval, scoped QA OTP was enabled on the **dev stack only** using the existing AUTH-OTP-01/02 design (no auth weakening):

- Restored the QA inbox helper (`backend/cmd/qa-otp-inbox`, existing reviewed code) as compose service `qa-otp-inbox` (profile `qaotp`): root-owned mode-0700 tmpfs `/run/qa-otp`, writer endpoint for the API, capability-scoped single-use reader published to host loopback `127.0.0.1:18085` only. Private `qaotp` network segment contains just api + inbox.
- API env: `SMS_PROVIDER=qa_http`, `QA_OTP_DELIVERY_ENABLED=true`, `QA_OTP_DELIVERY_URL=http://qa-otp-inbox:8090`; existing allowlist/run-id/writer token reused; runner secret generated into the secrets file (never logged).
- **Bug found & fixed during wiring:** startup `FCM_TEST_OTP_ENABLED=true` unconditionally overrode the qa_http provider (`SetOTPProvider` after `NewService`), causing 503s. Now qa_http takes precedence when explicitly enabled; FCM test path unchanged otherwise.
- **OTP round-trip proven:** request 202 (no code in response) → scoped read 200 → replay 404 (single-use) → verify 200 with tokens → authenticated `/customer/activity|saved|preferences` 200.
- **Browser pass (Playwright, real UI):** login via normal OTP form (code retrieved once through the scoped reader, never printed) → Profile renders → **address created through the real form** (validation requires 6-digit PIN — spec fixed) → Orders + My Activity render. Full suite **9/9 PASS** vs live container (one rerun hit the server's hourly OTP request cap on the probe phone — rate limiting working as designed; confirmed green on a second synthetic identity).
- Apex: nginx vhost for `abashyaka.com`/`www` added (`/` → 302 `/customer/`, verified 302+title via Host header). Public activation still needs the dashboard route (below).
- The temporary host loopback relay used for the reader during verification was stopped afterwards; the inbox container itself stays healthy for future QA runs (start with `--profile qaotp`).

## Recommended next task

**9A.3 / operations:** founder-approved Cloudflare hostname activation (above), then healthy-network device captures for the deferred 8C.7/8C.8 populated screens (now unblocked by the same QA OTP path on mobile via FCM-test or qa_http).
