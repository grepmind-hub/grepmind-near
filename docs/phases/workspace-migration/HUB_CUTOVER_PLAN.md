# ABASHYAKA HUB — DEVELOPMENT CUTOVER PLAN (clean candidate)

**Date:** 10 December 2026 · **Status:** READY FOR FOUNDER-APPROVED CUTOVER (not executed)
**Source:** `/mnt/d/abashyaka-hub` branch `abashyaka-dev-14-workspace-migration` @ `9b5831f` + AGENTS.md doc fix (this commit)
**Baseline lineage:** `77faf06` (8B) → `5dfac54` (8C freeze) → `9b5831f` (workspace migration) → `6f89169` is **NOT** in this line (dev-15 preserved WIP, excluded)

---

## 1. Candidate identity

| Artifact | Provenance |
|---|---|
| Git commit | `9b5831f` + this doc commit (see §7 addendum) |
| API image | built from hub `backend/` at candidate commit (rebuild at cutover; validate digests before tagging `abashyaka-api:<commit>`) |
| Admin/Merchant/Customer images | built from hub `apps/*-web` at candidate commit |
| APK | `ac5084347de89c205fd05f0aaa803f04bb97454e6e264b60b3c910681287ae76` (222MB, development flavor, built from hub `apps/mobile`) |
| Next.js builds | customer/merchant/admin `next build` PASS from hub tree (10 Dec 2026) |
| Go | `go build ./...` + `go vet ./...` PASS from hub `backend/` |

Excluded by design: migration **108** + payment-summary work lives only on local branch
`abashyaka-dev-15-cod-enhancement` (`6f89169`, marked INCOMPLETE — not approved for deployment).
The earlier “separate local preservation archive” referenced in `WORKSPACE_CLOSURE_REVIEW.md`
was **not found on disk** during this pass; the branch commit above is now the preservation
mechanism (all 28 files: 10 modified + 18 untracked verified accounted for:
1391 insertions staged/committed, working tree returned clean at `9b5831f`).

## 2. Migration compatibility (existing staging/dev DB)

- Live dev DB already has migrations **001–107** applied (incl. 101–107 from 8C). Candidate code = same tree as the currently running dev stack images (grepmind-near `abashyaka-*`), so **no migration run is required for cutover**; schema is identical.
- **Fresh-database caveat (pre-existing repo defect, found during validation):** numbered migrations do **not** replay cleanly from zero — (a) 005 seeds a `fashion` business before the category exists (sanctioned replay script inserts it first), (b) 008 seeds products for a business inserted by the replay script, (c) **091 references `public.commercial_commission_policies`, a table no migration creates** (live table is `commercial_policies` from 059; 091's inserts silently target the missing relation on a fresh DB), (d) 055's product-code backfill assumes seeded merchant codes. The catalog `deploy/abashyaka/system-reference.sql` + `bootstrap-database.py` (schema-dump restore) remains the sanctioned fresh-provision path. **Fix-before-any-fresh-provision:** a small forward migration (108 is taken by the preserved COD branch — use the next free number on the dev-13 line) creating/renaming the commission table reference, or patch 091. Not done here (no code changes in freeze scope).
- Validation DB note: isolated replay used the script's prerequisite inserts + FK-deferred replay for seed files, then verified 0 FK violations, 197-table parity with live (incl. the 091 shim table), and all 8C tables present (`customer_saved_items`, `experience_collections`, `pg_trgm`).

## 3. Backup requirements (before cutover)

1. Fresh full backup via `/opt/abashyaka/scripts/abashyaka-backup.sh` (pg_dump + globals + MinIO tarball + SHA-256 manifest; daily job already producing these — last verified run in `backup-status`).
2. Copy the dump + manifest off-host (current gap: on-host only).
3. Record current image digests (`docker images`) for the running stack as the rollback set.

## 4. Deployment commands (when approved)

```bash
# from /mnt/d/abashyaka-hub on branch abashyaka-dev-14-workspace-migration
docker compose --env-file /opt/abashyaka/secrets/deployment.env \
  -f deploy/abashyaka/compose.yaml \
  --profile api --profile portals --profile merchant --profile customer --profile gateway \
  up -d --build api admin merchant customer nginx
```

No env changes, no Cloudflare changes, no migration run (see §2). QA OTP inbox service stays on its `qaotp` profile as-is.

## 5. Health verification (post-cutover)

1. Containers healthy (`docker ps`): api, postgres, minio, admin, merchant, customer, nginx (+cloudflared untouched).
2. `GET /healthz` on api = `{"status":"ok"}`; public smoke: `/api/v1/categories`, `/experience/home?city=Jajpur`, `/search?q=elec` → 200; protected (`/customer/activity`, `/admin/experience/overview`) → 401 without token, 200 with token (QA OTP path).
3. Webs: `/customer/` title “Abashyaka — Everything Nearby”, `/admin/login`, `/merchant/` 200s via nginx Host routing.
4. Mobile: install APK `ac508434…` on emulators 5554/5556/5558 if a fresh install is desired (same flavor/build as current dev APK `ba469f78…` lineage; contents differ only by workspace provenance).

## 6. Recovery procedure (previous deployment)

1. Stop api/admin/merchant/customer (compose down for those services; keep postgres/minio up unless DB rollback is needed).
2. Check out previous images by digest (recorded in §3.3) and `docker compose up -d` with the same profiles — code rollback is image-level, no rebuild needed.
3. If a DB rollback is ever required (not expected for this cutover — no schema change): restore the §3 backup into `abashyaka` (`pg_restore`/`psql`), restart api, re-run §5.
4. Cloudflare routes/env are untouched by this cutover, so no dashboard rollback exists to perform.

## 7. Git record

- Preservation: local branch `abashyaka-dev-15-cod-enhancement` @ `6f89169` ("INCOMPLETE — not approved for deployment"). Local only; **not pushed**.
- Candidate: `abashyaka-dev-14-workspace-migration` @ `9b5831f` + this plan's doc commit (hash in final report).
- Original workspace `/mnt/d/grepmind-near` untouched by this task (read-only reference source for the two image files' provenance check; no writes made there).

## 8. Validation evidence (isolated hubval run, 10 Dec 2026)

Built from the clean hub tree and run as project `hubval` (renamed containers, loopback-only alternate ports, fresh volumes, live stack untouched):
postgres+minio healthy → migrations replayed (with documented prerequisites) → api/admin/merchant/customer/nginx healthy → `/healthz` ok, categories/home/explore/search 200 with live-shaped payloads, customer/admin/merchant shells serve correct titles, protected routes 401, apex 302 → `/customer/`. Stack torn down after verification; volumes removed by `down -v`? **No** — volumes retained under project `hubval_*` for inspection; drop with `docker compose -p hubval down -v` when no longer needed.

**Cutover decision: GO** (pending founder approval to execute + §3 backup). No staging/production system was modified by this preparation.
