# ABASHYAKA — PHASE 9A Customer Website (Initial Release)

**Date:** 10 December 2026
**Branch:** `abashyaka-dev-12-customer-web` (from 8C freeze `5dfac54`)
**Status:** **COMPLETE for dev/staging scope — production NO-GO (unchanged blockers)**

## What shipped

A new Next.js customer website at `apps/customer-web` (same stack/patterns as merchant-web and admin-web), reusing **all** existing APIs — no separate website backend, no new Go endpoints, no migrations.

- **Routing (dev stack):** compose service `customer` (profile `customer`, port 3002, basePath `/customer`) + nginx vhost `customer.abashyaka.com` (+ `/customer/` on the api host), same-origin `/api/v1` rewrites. No Cloudflare route changes (tunnel config untouched; public hostname routing is a separate founder/cloudflare step).
- **Auth decision:** Bearer tokens in `sessionStorage` (`customer_access_token`) with the admin-web-style refresh interceptor — identical contract to mobile/admin. No cookies, no CORS changes needed (same-origin via nginx/rewrite in every deployment shape). Login is the existing OTP flow (request → verify, `challenge_id` supported); codes are never displayed or logged.
- **Home:** teal gradient hero with location selectors (city/locality persisted in sessionStorage, default Jajpur/Chhatia), debounced search box with live suggestions (300ms), quick-search chips, category tiles (live `/categories` with fallback), then personalized rails in mobile order — Collections, Recommended, Trending, Live offers, New near you, Buy again, Book again, Recently viewed, Sponsored (sponsored deduped against recently-viewed, mirroring the 8C.12 polish; labelled pill retained).
- **Search:** grouped universal search (places/products/services/doctors) with group tabs, category mode, loading/empty/error+retry states — starts a category or text search without intermediate screens (reference acceptance).
- **Business detail:** cover hero with verified/open badges, rating, call action; About (description + hours), Products (add-to-cart with sold-out handling), Services (indicative pricing), Offers tabs; `?product=` deep-link highlight from rails.
- **Doctor detail:** verified profile header, qualifications/experience/languages, consultation locations with fees/schedules/phone.
- **Cart + checkout-ready flow:** single-store session cart (mirrors mobile), quantity controls, fulfillment/address selection (saved addresses via `/customer/addresses` when signed in), fresh quote (`POST /businesses/{id}/orders/quote`) with itemized minor-unit totals, fresh product revalidation before submit, order placement with `Idempotency-Key` header and cash-on-delivery (no online payment — Phase 7C still on hold), confirmation with order reference.
- **Account:** Profile (privacy toggles wired to `/customer/preferences`: personalization opt-out, marketing opt-in, quiet-hours preset; quick re-order from buy-again; sign-out clears cart+tokens), My Activity (buy-again/book-again/timeline with invoice presence), Saved (typed groups with inline unsave), Notifications inbox (list + mark-read), Login (OTP).

## Verification (executed 10 Dec 2026)

| Check | Result |
|---|---|
| `tsc --noEmit` | PASS |
| `next build` | PASS (all routes; `useSearchParams` Suspense boundaries added for search/business pages) |
| `eslint` | **clean** (0 problems — effect setState patterns deferred via timers per the repo lint rule) |
| Playwright vs live container (4 specs) | **4/4 PASS** (home, search shell, login OTP surface without demo credentials, cart empty state) after fixing basePath-relative navigations + strict-mode locators |
| Deploy | `abashyaka-customer` image `9f1b0dd6a4ad` healthy; nginx serves `/customer/` (title verified); API untouched |
| Backend | zero Go changes; zero migrations |

## Decisions / assumptions

- **basePath `/customer`** + vhost `customer.abashyaka.com` mirrors merchant exactly; root-path serving can be added later without code changes.
- **Session storage tokens** (not cookies): consistent with admin/merchant webs; XSS posture unchanged from existing portals.
- **No service-request creation flow on web yet** (Book Again links to business detail; full booking mirrors mobile ServiceRequestScreen — natural 9A.2 candidate). No online payment (COD only, Phase 7C hold).
- Address creation is mobile-app-based for now (web lists/selects existing addresses; checkout works takeaway without signing in only until quote/order, which require auth server-side).

## Known limitations / risks

- Authenticated end-to-end (OTP login → order) not driven in browser this stage: dev stack OTP delivery remains gated (scoped QA-OTP decision pending since 8B.12) and SMS is unconfigured — the same blocker as admin verification. Flows are contract-identical to mobile and covered by API tests.
- Public DNS/tunnel for `customer.abashyaka.com` is **not** configured (nginx vhost exists; Cloudflare routing untouched per restrictions).
- The replaced legacy container `abashyaka-customer-web:google` (Dec 3 experiment) was removed to free the name; its image remains in `docker images` if ever needed.

## Recommended next task

**9A.2** — authenticated checkout completion (address CRUD on web, order tracking page, service booking flow) once QA OTP is available; plus Cloudflare hostname routing when approved.
