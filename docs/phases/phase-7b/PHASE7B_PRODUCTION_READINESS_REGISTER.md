# Phase 7B Production Readiness Register

- **Branch:** `abashyaka-dev-7-security` (from Phase 7A `96bfa0e`)
- **Status:** Conditionally accepted for staging development; **not** full production acceptance.

| # | Requirement | Current Evidence | Remaining Risk | Required Action | Production Acceptance Criteria |
|---|---|---|---|---|---|
| 1 | First unattended scheduled backup | `abashyaka-backup.timer` enabled (`02:00 IST`) | Unattended run not yet observed | Verify `/opt/abashyaka/backup-status/status.json` after 02:00 IST | Unattended run exits `0` with fresh `SHA-256 verified` manifest |
| 2 | Automated authenticated encryption | Manual `openssl enc -aes-256-cbc -pbkdf2` + HMAC test passed | Not yet wired into `abashyaka-backup.sh` | Add key-file authenticated encryption to `abashyaka-backup.sh` | Every scheduled backup produces encrypted + authenticated archives |
| 3 | Independent encryption key recovery | Key-protection procedure documented | No independent recovery copy stored | Store recovery key offline/independently from primary server | Successful decryption using independently stored recovery key |
| 4 | Encrypted offsite recovery copy | `Pending destination approval` | Single-host backup risk | Approve offsite destination and enable encrypted transfer | Encrypted backup verified on offsite target |
| 5 | PostgreSQL WAL archiving & PITR | Daily `pg_dump -Fc` (24h RPO) | 24h RPO; PITR untested | Enable `archive_mode=on` + WAL archive + PITR drill | Demonstrated PITR to selected transaction within 15m RPO |
| 6 | Complete app recovery + PDFs `000003`/`000004` | Separate PG (11s) & MinIO (5s) drills passed | Combined app + PDF retrieval drill not run | Restore PG + MinIO + API together and fetch `000003`/`000004` | Authorized `HTTP 200` PDF, anonymous/cross-tenant `HTTP 401/403` |
| 7 | Auth & authorization negative tests | Go unit/package tests passed | Live cross-tenant negative suite not run | Run full DB-backed auth/RBAC/BOLA negative suite | All cross-tenant & maker-checker negative cases pass |
| 8 | Go, Flutter, Git history & container scans | `admin-web`/`merchant-web` `npm audit` passed (`0` high) | `govulncheck`, `trivy`, secret & Flutter scans pending | Run `govulncheck`, `gitleaks`, `trivy`, `flutter test` | Zero unresolved critical/high vulnerabilities or leaked secrets |
| 9 | Operational failure alert delivery | `status.json` + `alerts[]` live in Admin UI | External notification delivery not wired | Configure webhook/email alert sink | Simulated stale/failed backup triggers external alert |
| 10 | Deployment rollback verification | Previous image tags preserved | Rollback drill not executed | Roll back `abashyaka-api` in disposable env | Clean rollback + `/healthz` `200` without schema downgrade |
| 11 | Historical COD exception `GN-5C2620CF` | Isolated (`failed: existing_merchant_recognition`, draft `3ff9d904` unapproved) | `86` paise GST TCS discrepancy unresolved | Execute approved append-only correction or close as QA-only | Historical ledger reconciled or formally waived |
