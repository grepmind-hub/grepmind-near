# ABASHYAKA HUB — DEVELOPMENT CUTOVER FINAL REPORT

**Date:** 10 December 2026 · **Verdict:** **PASS** (controlled dev cutover executed and validated; production remains NO-GO)

## Exact deployed commit

- Workspace: `/mnt/d/abashyaka-hub`, branch `abashyaka-dev-14-workspace-migration`
- Deployed candidate: `785226b` — content-identical to approved `da87794` (the delta is a CRLF
  normalization of `AGENTS.md` only, verified line-by-line; no code differs)
- This report is committed on top as a doc-only commit (hash in the accompanying message;
  **not pushed** — push requires separate approval)
- Excluded enhancement preserved separately: `abashyaka-dev-15-cod-enhancement` @ `6f89169`
  (migration 108 + payment-summary WIP, 28 files, marked INCOMPLETE — not deployed)

## Previous → new images (digests recorded pre-cutover)

| Service | Previous image | New image (hub build) |
|---|---|---|
| api | `abashyaka-api:latest` `d9513dc065cd` | rebuilt from hub `backend/` at cutover |
| admin | `67044dfbb566` | rebuilt from hub `apps/admin-web` |
| merchant | `f0b170b52f2a` | rebuilt from hub `apps/merchant-web` |
| customer | `f6c34a286e46` | rebuilt from hub `apps/customer-web` |
| postgres / minio / nginx base | unchanged containers (20h+ uptime, same volumes/networks) | — |
| qa-otp-inbox | unchanged (recreated identically by compose) | — |

Previous image tags remain in the local registry for immediate image-level rollback (§6 of cutover plan).

## Backup verification evidence

- Script: `/opt/abashyaka/scripts/abashyaka-backup.sh` (with writable lock override)
- Result: `/opt/abashyaka/backups/20261212T061247Z/` — **84MB**, `SHA256SUMS` verified
  (`postgres_globals.sql`, `abashyaka.dump`, `minio_data.tar.gz`, `manifest.json` all OK),
  ownership normalized to root:root 0700. Status file records the same timestamp.
- Offsite copy: still pending founder destination approval (pre-existing gap, §10 R4).

## Container health (post-cutover)

All 8 containers healthy: api, postgres (untouched, 20h uptime), minio (untouched), admin,
merchant, customer-web, nginx, qa-otp-inbox (+ cloudflared untouched). Volumes
`abashyaka_postgres`/`abashyaka_minio` and networks `abashyaka_data/app/edge/qaotp` preserved —
no replacement volumes created despite the workspace path change (project identity comes from
the compose file `name: abashyaka`, verified before starting).

## Public & protected endpoint results

| Check | Result |
|---|---|
| `https://api.abashyaka.com/healthz` | 200 `{"status":"ok"}` |
| `https://abashyaka.com/customer/` | 200 (apex 302 → `/customer/`) |
| `https://customer.abashyaka.com/customer/` | NOT routed yet (dashboard step pending founder) |
| `https://merchant.abashyaka.com/merchant/` | 200 |
| `https://admin.abashyaka.com/admin/login` | 200 |
| Public APIs (categories/home/explore/search) | 200 |
| Protected unauthenticated (activity/saved/price-alerts/admin overview) | 401 |

## Database migration version & data preservation

- Live DB schema verified at cutover: migrations through **107** present
  (`price_alerts`, `customer_saved_items`, `experience_collections`, `dedup_key` all confirmed);
  **no migration was executed during cutover** (candidate schema == live schema).
- Data preserved: businesses=18, users=39, products=48 — identical before/after; media via
  untouched MinIO volume.
- Fresh-database replay defects (recorded for 9B register, **not fixed here**):
  005 seeds a `fashion` business before the category exists; 008 assumes a prerequisite
  business; **091 references `commercial_commission_policies`, a table no migration creates**
  (live table is `commercial_policies` from 059); 055 backfill assumes merchant codes exist.
  The sanctioned fresh-provision path remains `system-reference.sql` + `bootstrap-database.py`;
  a forward fix migration is required before any from-scratch production provisioning.

## Financial gate status

All seven live gates disabled on the running API (verified in container env):
`SANDBOX_COD_ENABLED=false`, `PAYMENT_SANDBOX_ENABLED=false`,
`RIDER_EARNINGS_POSTING_ENABLED=false`, `RIDER_EARNINGS_POLICY_APPROVED=false`,
`RIDER_EARNINGS_ALLOW_SYNTHETIC=false` (+ QA-only guards unchanged). No payment intents,
settlements, or journals were created by the cutover. Phase 7C remains on hold.

## Authentication (existing approved QA behavior preserved)

Scoped QA OTP (Option A) re-verified on the cutover stack end-to-end:
request 202 (no code in response) → scoped inbox read 200 (single-use; replay 404) →
verify 200 with tokens → authenticated `/customer/activity|saved|preferences|orders|addresses`
all 200. FCM test channel remains configured (`FCM_TEST_OTP_ENABLED=true`) but qa_http takes
precedence when explicitly enabled (9A.2 fix retained in hub tree).

## Mobile validation

Candidate APK `ac5084347de89c205fd05f0aaa803f04bb97454e6e264b60b3c910681287ae76`
(222MB, development flavor, same application ID + `API_BASE_URL=https://api.abashyaka.com`)
installed on emulator-5554 (Pixel_8 / Customer), emulator-5556 (Pixel_8_Merchant_QA),
emulator-5558 (Pixel_8_Rider_QA) — Success ×3. All three launch healthy with live data
(Customer Home Jajpur; Merchant workspace with 53 orders; Rider AR-1014 Online with lease).
No rebuild was performed for cutover beyond the candidate build in preparation.

## Original workspace preservation

`/mnt/d/grepmind-near` untouched: same branch `abashyaka-dev-12-customer-web`, only the two
intentionally-untracked reference folders (`Customer_Experience/`, `LocalServices/`) present.
No writes were made there during cutover preparation or execution.

## Remaining known limitations

- `customer.abashyaka.com` public hostname still needs the Cloudflare dashboard route
  (apex works meanwhile); tunnel config untouched per restrictions.
- Fresh-provision migration defects (§above) — fix in 9B before any new-environment build.
- Backups on-host only until an offsite destination is approved (R4).
- Authenticated *device* captures for populated Saved/My Activity remain deferred
  (emulator input degradation); web authenticated flows are proven (Playwright 9/9 in 9A.2 series).

## Final decision

**Development cutover: PASS.** The dev deployment now runs the Abashyaka Hub candidate
(`785226b` + this report) with data, configuration, routes, and financial gates preserved.
Production remains **NO-GO** per the 9B register (P0 items open).
