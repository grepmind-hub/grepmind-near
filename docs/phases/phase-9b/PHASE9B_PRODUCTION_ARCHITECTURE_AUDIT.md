# ABASHYAKA — PHASE 9B PRODUCTION ARCHITECTURE AUDIT

**Repository:** `D:\grepmind-near` · **Baseline:** Phase 9A `433f2fc`→`707e721`/`4123d36` post-freeze fixes; 8C freeze `5dfac54`; 8B `77faf06`
**Date:** 10 December 2026 · **Mode:** read-only architecture analysis (no source changes, no load tests, no purchases, no production mutations)
**Decision sought:** founder approval of §16 roadmap before any 9B implementation stage

---

## 1. Complete system architecture

Modular monolith Go API (477 registered routes, chi-free stdlib `http.ServeMux`) + PostgreSQL/PostGIS + MinIO + FCM/SSE hub, fronted by one nginx gateway (host-based vhosts) behind a remotely-managed Cloudflare Tunnel. Clients: Flutter app (64 screens, Riverpod/GoRouter/Dio), customer-web / merchant-web / admin-web (Next.js 16, port 3000/3001/3002). Background work lives **inside** the API process (dispatch loop, accounting worker, engagement reminder ticker, hub goroutines); `cmd/worker` is an empty stub. 28 internal Go packages; 107 migrations; OpenAPI 327 paths.

Current dev topology (Compose, 8 containers on shared `abashyaka` project): postgres (36MB db, 197 tables, 525 indexes), minio (private buckets), api, admin, merchant, customer-web, nginx, cloudflared (+ `qa-otp-inbox` on private profile). Idle footprints measured: api 12MiB, postgres 316MiB, webs 57–89MiB, nginx 15MiB.

## 2. Performance baseline (measured, 8C.11 + this audit)

| Surface | Server-direct p95 | Via tunnel p95 | Target |
|---|---|---|---|
| Home feed | 23ms | 281ms | <500ms ✓ |
| Search | 28ms | 276ms | <300ms ✓ |
| Suggestions | 20ms | 329ms | <200ms (server ✓, tunnel ✗) |
| Explore | 27ms | 327ms | — |

Latency is dominated by tunnel RTT (~250ms floor), not Go/Postgres. EXPLAIN evidence: nearby `ST_DWithin` uses GiST bitmap scan (~1.3ms index time, 94ms total incl. planner noise on 18-row dev data); trigram search is a 0.8ms seq-scan filter at dev scale (48 products) — index usage will matter at 10⁵+ rows and must be re-measured there. Contrast: all palette pairs ≥4.5:1 both modes. Web bundles: customer-web static 904K (largest chunk 224K), admin 1.3M, merchant 852K. Debug APK 244MB (release APK ~200MB on disk from Nov build includes debug artifacts; production signing/splits are a 9B.5 item).

## 3. Backend optimization opportunities (no behavior change)

1. **Timeouts:** `ReadTimeout 15s`, `WriteTimeout 0` (required for SSE), `IdleTimeout 120s` — sound; add `ReadHeaderTimeout` + per-route write deadlines for non-SSE routes.
2. **Pool:** fixed 25 open / 25 idle / 5m lifetime — right-sized for current load; expose `db.Stats()` on a metrics endpoint before scaling (currently unobservable).
3. **Graceful shutdown exists** (SIGINT/SIGTERM → 15s drain) ✓; reminder ticker + dispatch workers take the cancellable context ✓. Hub FCM delivery is fire-and-forget goroutines (`go deliverFCM`) — bounded only by retry count; add a semaphore at scale.
4. **No request IDs / structured latency logging** on most routes (zerolog exists; `request_id` is a static string in meta) — correlation IDs are a 9B.1 prerequisite for any load evidence.
5. **SSE:** per-connection goroutines + 15s heartbeat; broadcast channel 256 with drop-on-saturation (documented). At 2k concurrent SSE this needs load evidence (Task 4 design below) — likely the first scaling wall alongside DB pool.
6. **N+1 patterns to re-check at scale:** home/explore aggregation queries and per-business product fan-outs (web supply counts fetch per-business in a loop client-side — server endpoints preferred).

## 4. Database optimization opportunities

- 525 indexes / 236 never-scanned **on dev data** (expected at 8 businesses / 36MB; do not drop on dev evidence — re-measure idx_scan after a production-like data volume, then prune with 9B evidence).
- Missing-at-scale candidates (verify with EXPLAIN on prod-like volume, do not pre-build): composite `(status, city, category_slug)` on businesses paths; `(customer_user_id, created_at)` already effectively indexed via PKs/FKs in hot tables (verify per query at 9B.2).
- `max_connections=100` vs pool 25×(api) + webs — headroom exists; `shared_buffers=128MB`, `work_mem=4MB` are container defaults to tune per host class in 9B.3.
- Autovacuum/stats: defaults; engagement_events + notifications are append-mostly hot tables — retention jobs needed (no purge exists today).
- Booking concurrency is correctly transactional (slot `FOR UPDATE` + capacity check, 409 on loss) ✓ preserve.
- **Migration promotion 093–107 risk:** all additive (verified per-file at apply time); promote with backup + the rehearsed restore drill (§13), never as a big-bang without the §11 gates.

## 5. Load & scalability testing design (Task 4 — design only, NOT executed)

Tool: **k6** (scripted, thresholds-as-code). Workloads (weights reflect measured mix): home+explore 35%, search+suggestions 20%, business/product browse 15%, nearby/doctors 8%, cart/quote/order 6%, tracking 4%, appointments/bookings 4%, merchant+rider ops 5%, admin 1%, SSE long-lived connections 2%.
Stages: baseline (10 VU, 5m) → ramp (10→50→100→250, 10m steps) → spike (500, 5m) → stress to failure point → endurance (100 VU, 60m). **Stop conditions:** error rate >2% sustained 1m, p95 >2× target for 2m, DB connections >80% pool, CPU >90%, or any 5xx on write paths. Fixtures: synthetic-only users/businesses on an **isolated stack** (tmpfs DB like prior QA), FCM/OTP in QA modes, payments sandbox-disabled, no public hostnames. Metrics: RPS, p50/95/99, error %, container CPU/mem, PG locks/connections, worker backlog (dispatch queue depth), SSE churn. First run target: find the knee between 100–500 VU before any capacity purchase.

## 6. Security findings (Task 6, prioritized)

| # | Finding | Severity | Evidence |
|---|---|---|---|
| S1 | **No security headers** on API or webs (no CSP, HSTS, X-Frame-Options, nosniff, Referrer-Policy) | **High** (fix is config) | Live header dump: only Content-Type/Date present |
| S2 | **Bearer tokens in sessionStorage** on all three webs (XSS = token theft). Refresh tokens also in sessionStorage | **High** | `lib/api.ts` in all webs |
| S3 | **Refresh tokens never rotated server-side beyond expiry** — check `sessions` revocation coverage on logout/role change; admin has MPIN (exists) but no MFA | Medium | auth service inspection |
| S4 | **`CORS_ORIGINS` env is dead config** (no CORS middleware in Go) — works only because every deployment is same-origin; any cross-origin prod shape breaks silently | Medium | grep: zero Go references |
| S5 | MinIO container env exposes full credentials to `mc alias list` output (container-local; standard but noisy in logs) | Low | observed during audit |
| S6 | No CSP ⇒ inline XSS surface is whatever React escapes (good) + payment SDKs future (Phase 7C will need CSP work) | Medium | S1 |
| S7 | Upload paths validate MIME + 10MB cap + serve-through-API for private storefronts ✓; public bucket is `private` ✓ (verified) | OK | media service |
| S8 | RBAC/tenant isolation: every new 8C/9A endpoint is user-scoped with cross-account tests ✓; IDOR-negative tests exist in suites (ownership tests are among the PASS set) | OK | test evidence |
| S9 | Healthcare/personalization privacy: aggregate-only analytics (asserted), opt-out honored, no condition inference ✓ | OK | 8C.9/8C.10 tests |
| S10 | `/healthz` unauthenticated (fine); no `/readyz`/metrics endpoint | Low | main.go:712 |

Dependency posture: `npm audit` (both webs) **0 vulnerabilities**; Go vuln scan not run (tool absent — add `govulncheck` to CI in 9B.8).

## 7. Mobile & Web performance findings (Task 5)

- **Flutter:** image disk cache ✓ (`CachedNetworkImage`), debounce/cancel/sequence guards ✓, skeletons ✓. Gaps: no startup profiling recorded (measure cold/warm start in 9B.5 with a Pixel-class profile), debug APK 244MB (release splits + tree-shaking unverified), radar animates via repaint (now reduced-motion safe).
- **Web:** bundles small (<1.3MB static); images served raw from API/MinIO (no `next/image` optimization on API-hosted URLs, no responsive srcset server-side); **no robots.txt/sitemap** (staging indexation risk — add `noindex` until production decision); metadata present on customer-web root only; dark mode via class toggle is only partially wired (customer-web `dark:` classes exist; toggle control not yet exposed).

## 8. Cloud provider comparison + three costed configurations (Task 7)

Pricing verified live (DigitalOcean pricing page + AWS Price List API, ap-south-1 Mumbai, 730h/mo):

| Option | Region | Compute examples | Managed PG | Object storage | Notes |
|---|---|---|---|---|---|
| **AWS ap-south-1** | Mumbai ✓ | EC2 t3.small $16.35, t4g.medium $16.35, t3.medium $32.70, m6i.large $73.73, m6i.xlarge $147.46 | RDS PG db.t4g.micro $15.33 → medium $61.32 → m6i.large $184.69 | S3 | Best India latency + managed PG w/ PITR; egress pricier |
| **DigitalOcean** | Bangalore (BLR1) ✓ | Droplets from $4/mo | Managed PG from $15/mo | Spaces from $5/mo | Simplest ops, predictable caps, generous transfer |
| **Indian VPS (Hostinger/OVH IN etc.)** | India ✓ | ~₹600–2,500/mo class | self-managed | self-managed | Cheapest; ops burden on founder |
| GCP/Azure | Mumbai/Hyderabad ✓ | comparable to AWS | comparable | comparable | Viable runners-up; no advantage for this stack |

**A. Budget pilot (~$70–110/mo):** 1× DO Droplet 4vCPU/8GB (or AWS t3.medium $33) running the full compose stack + DO Managed PG micro/small ($15–31) + Spaces $5 + backups. Fits current measured footprint (api 12MiB idle, webs <100MiB) with 10× headroom.
**B. Growing regional marketplace (~$250–400/mo):** 2× app droplets (4vCPU/8GB) behind LB ($12) + Managed PG medium ($61) + Spaces + daily backups + uptime monitoring. API stateless (SSE note below).
**C. Scalable production (~$700–1,200/mo):** AWS ap-south-1: ALB + ASG t3.large×2–3 ($65 ea) + RDS m6i.large Multi-AZ ($185×2) + S3 + WAF + CloudWatch. Only justified after load evidence (§5) shows the wall.

Caveat: SSE ties connections to one API process — horizontal API replicas need sticky sessions or a pub/sub bridge; measured first in 9B.2 before choosing C.

## 9. Monitoring & observability design (Task 8)

Current state: `/healthz` only; no metrics endpoint; logs unstructured outside API. Target (solo-dev cost): Prometheus-style `/metrics` on api (request latency histograms by route, DB pool stats, hub/SSE gauge, worker lag) scraped by a tiny Prometheus+Grafana (or DO/Azure managed metrics), structured zerolog JSON with **request correlation IDs** propagated to downstream calls, uptime checks on apex/api/admin/customer hostnames (free tiers), alert thresholds: 5xx >1% 5m, p95 > target×1.5 10m, DB pool waits >0, backup age >26h, cert expiry <14d, funnel anomalies (OTP 503 spike, dispatch backlog). Dashboards: traffic, errors/latency, DB, workers, business funnel. No SaaS lock-in required.

## 10. Backup & disaster recovery (Task 9)

**Existing (verified):** `/opt/abashyaka/scripts/abashyaka-backup.sh` — daily scheduled runs producing pg_dump (custom format) + globals + MinIO tarball + SHA-256 manifest verification; last success **today** (`20261210T203024Z`, 87MB, checksums verified), 7-day retention, status file present. **Gaps:** backups are **on-host only** (no offsite copy — status file says “Pending destination approval”), encryption at rest is disk-level only (script notes AES-256-CBC tooling support, not verified active), no PITR/WAL archiving, MinIO data recovered via tarball (invoice PDFs included ✓ since they live in buckets), RPO = 24h, RTO unmeasured (drill at 8C.12 restored a 2.6MB dump in minutes; full-host recovery untested). **Target architecture:** nightly encrypted dumps → offsite object storage (different provider/account), weekly restore drill to scratch, WAL/PITR only when config B/C justifies it; document RPO 24h→1h and RTO <2h targets explicitly as *proposed* until drilled.

## 11. CI/CD & release management design (Task 10)

Current: `.github/workflows/{ci,deploy,security}.yml` exist from Phase 6 but trigger only on `main/develop` (feature branches 9A/9B never ran them) and the Go job needs a live Postgres service. Design: branch protection on `main` (PR + required checks), CI on every push (go vet+test with disposable PG, flutter analyze+test, web lint/typecheck/build, `govulncheck`, `npm audit`, secret scanning e.g. gitleaks, container build+Trivy scan), **immutable image tags by commit SHA + digest pinning**, staging deploy = manual approval gate with backup-before-deploy + migration preflight (additive-only migrations verified in CI) + health-gated rollout, production = separate founder approval (never automatic), APK release signing kept off-repo with Play-internal tracks later. Rollback = previous image digest + DB restore point (§10).

## 12. Production readiness register (Task 11, consolidated)

| ID | Sev | Item | Blocks |
|---|---|---|---|
| R1 | **P0** | Production promotion of migrations 093–107 (backup + window + drill) | Production |
| R2 | **P0** | Security headers (CSP/HSTS/frame/nosniff/referrer) on webs+api | Production |
| R3 | **P0** | Token storage hardening (HttpOnly cookies or short-lived access-only + rotation audit) | Production |
| R4 | **P0** | Offsite encrypted backups + restore drill at production scale | Production |
| R5 | **P0** | Load evidence (k6 suite §5) — no capacity claim without it | Pilot→scale |
| R6 | P1 | CI on feature branches + govulncheck/secret scanning; baseline 4 Go failures triaged or quarantined with owners | Staging hygiene |
| R7 | P1 | robots/noindex + sitemap policy for staging hostnames | Public exposure |
| R8 | P1 | Observability: `/metrics`, request IDs, dashboards/alerts (§9) | Production ops |
| R9 | P1 | CORS middleware decision (dead env today; same-origin assumption documented or implemented) | Any cross-origin shape |
| R10 | P1 | 8B gaps: subcategory admin/API, pro documents registry, verification-gate enforcement, breaks/travel/capacity, quotation expiry sweep, coverage-at-booking, stuck-request view | 8B completeness |
| R11 | P1 | Authenticated device captures (populated Saved/My Activity/price-alerts) + Admin browser pass | Acceptance polish |
| R12 | P2 | FCM retry/dedup device receipt; reminder delivery device receipt | Notification trust |
| R13 | P2 | Suggestion latency via tunnel (329ms) — transport-bound; revisit if tunnel changes | Perf polish |
| R14 | P2 | `phase8b_dispatch_qa` scratch DB cleanup (dev only) | Hygiene |
| R15 | P2 | Rider `DISPATCH_DISABLED` copy fix | Minor UX |
| R16 | P3 | Worker stub removal or implementation decision; unused-index pruning after prod-volume evidence; dead `waitingDays`-class leftovers sweep | Hygiene |
| R17 | external | Business registration + payment gateway approvals (Phase 7C remains on hold) | Commercial launch |

## 13. Implementation stages 9B.1–9B.12 (proposed, approval-gated per stage)

1. **9B.1 Observability foundations** — request IDs, `/metrics`, structured log fields, dashboards.
2. **9B.2 Load evidence** — k6 suite on isolated stack; find knees (concurrency, SSE, pool).
3. **9B.3 Database tuning** — EXPLAIN-driven indexes/pool/autovacuum on prod-like volume; retention jobs.
4. **9B.4 Security headers + session hardening** — CSP/HSTS/etc, cookie-token migration design, CORS decision.
5. **9B.5 Mobile/web performance** — release APK profiling, image pipeline, Core Web Vitals, noindex/sitemap.
6. **9B.6 Backup hardening** — offsite encrypted backups, restore drill at scale, retention.
7. **9B.7 Cloud provisioning (Config A)** — pilot host + managed PG + object storage; DNS/tunnel activation.
8. **9B.8 CI/CD gates** — branch protection, scanning, immutable images, staging gate.
9. **9B.9 Authenticated acceptance sweep** — healthy-device captures for §12 R11/R12 items.
10. **9B.10 Pilot hardening** — rate-limit tuning from load data, alert thresholds live.
11. **9B.11 Production promotion rehearsal** — full dress rehearsal on staging clone (migrations + rollback).
12. **9B.12 Production go-live gate** — founder decision point; no auto-deploy.

## 14. Required founder decisions

1. Approve Config A/B/C (§8) and authorize provisioning spend.
2. Approve security-headers + cookie-session work (9B.4) before any public hostname beyond current apex/customer.
3. Decide CORS posture (stay same-origin forever vs implement middleware).
4. Decide QA-OTP posture for production (keep disabled; real SMS provider selection is separate external dependency).
5. Approve offsite backup destination + retention (R4) and encryption key custody.
6. Confirm Phase 7C remains on hold through pilot (no payment collection beyond COD/sandbox).

## 15. Measurable production acceptance criteria (proposed)

- Load: sustained mix at 250 VU with p95 within targets (home<500ms, search<300ms, suggestions<200ms server-side), error <0.5%, no pool saturation.
- Reliability: backup restore drill RTO <2h at production volume; PITR or documented RPO ≤24h (pilot) with offsite copy verified by checksum.
- Security: headers present on all public faces (scanner-clean), tokens HttpOnly or risk-accepted in writing, zero critical/high dependency vulns, secrets scan clean in CI.
- Ops: dashboards + alerts firing in drills; deploy rollback demonstrated once on staging.
- Product: §12 P0 items closed; P1 items closed or risk-accepted in writing.

## 16. Stop point

This audit stops here for founder review. No source changes were made during 9B analysis (docs-only), no load was applied to the live stack, no cloud resources were purchased, and production remains untouched. Next step on approval: branch `abashyaka-dev-13-production` from `4007384` and begin 9B.1.
