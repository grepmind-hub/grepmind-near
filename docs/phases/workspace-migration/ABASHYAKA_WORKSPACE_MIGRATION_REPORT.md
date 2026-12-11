# Abashyaka workspace migration report

Status: **PARTIAL — fresh migration 091 and Admin lint fail.** This is not deployment-cutover approval.

## Source and destination

- Source: `D:\grepmind-near` (`/mnt/d/grepmind-near`), commit `c9f491c8ce5041bd60d8d2dc01d9dfcb023d57ef`.
- Destination: `D:\abashyaka-hub` (`/mnt/d/abashyaka-hub`), branch `abashyaka-dev-14-workspace-migration`. The Git commit can be identified with `git rev-parse HEAD`.
- All 2,018 tracked and 35 nonignored untracked files were copied and initially matched their source SHA-256. The untracked `Customer_Experience/` and `LocalServices/` directories were retained as untracked user material and are not included in the migration commit.
- The copied Git repository has all 40 source refs; the sole extra ref is the migration branch. `git fsck --full --no-reflogs --no-dangling` passed. Stale source worktree and fsmonitor metadata were excluded; no object alternates were present.
- The source's tracked and nonignored untracked files matched the initial hashes in the post-copy check. A subsequent comparison matched 86,889 ignored files and 51 symlinks, with no added or removed ignored paths. `ignored-source-comparison.json` records the ignored-file result. Git metadata and live volume contents were not byte-for-byte checksummed.

## Inventory and exclusions

`MIGRATION_MANIFEST.jsonl` records copied and excluded paths. `source-checksums.jsonl`, `ignored-source-checksums.jsonl.gz`, and `wsl-link-inventory.jsonl` record the baseline. Windows could not inspect 51 generated Node symlinks; WSL confirmed and recorded their targets. No tracked source was excluded. Generated Node, Flutter and Gradle caches, build products, local IDE state, logs and old backup archives were excluded; the original remains available. Required ignored Docker ignore files, the Gradle wrapper, historical QA screenshots and a package manifest were retained. Generated build prerequisites have been unignored in the destination so they can be reviewed and committed.

The four applications, backend, all 108 SQL migration files, deployment configuration, documentation, scripts, assets, lockfiles and CI configuration are retained. The source references `docs/build/BUILD_COMMANDS.md`, which was not present in the tracked source inventory.

## Naming and compatibility

The root README and workspace instructions now identify Abashyaka Hub. Fifteen reviewed QA script/document paths and two Merchant test screenshot paths were redirected to the destination; shell, JavaScript and PowerShell syntax checks passed for the affected scripts. Some historical QA scripts still target fixed container names; their isolation and runtime prerequisites must be reviewed before execution. Legacy-name occurrences remain in active files and historical records. In particular, the Go module `grepmind-near/backend`, Dart/package identifiers, remote URL and data/authentication identifiers are retained pending a dependency-aware review; no blind replacement was made. Historical records and the original workspace remain intact.

## Build and test results

- Go `go build ./...`, `go mod verify`, `go vet ./...` and `go test ./...` passed. The test invocation explicitly removed database DSNs, so database-gated integration tests were not established as passing.
- Flutter `pub get --enforce-lockfile` passed. `flutter analyze --no-pub` returned 84 diagnostics (one unused-field warning, 83 informational diagnostics, no errors) and exit 1; see `flutter-analysis.txt`. `flutter test --no-pub` passed all 249 tests.
- The authoritative development APK build passed with the requested API and authentication defines. Artifact: `apps/mobile/build/app/outputs/flutter-apk/app-development-debug.apk`; size 222239074 bytes; SHA-256 `AC5084347DE89C205FD05F0AAA803F04BB97454E6E264B60B3C910681287AE76`. `aapt` reports `com.abashyaka.app.dev`, version code 1 and version name 1.0.0. No emulator installation was performed. The build emitted deprecated Android API and Kotlin plugin migration warnings.
- Customer, Merchant and Admin web production builds completed inside their respective Docker image builds. Standalone `npm ci --no-audit --no-fund` passed for all three applications. All three typechecks passed; Customer and Merchant lint passed. Admin lint failed on one `react-hooks/set-state-in-effect` error in unchanged `LocalServicesAdminView.tsx` and reported four warnings. Playwright was not run against the default endpoints because they may point at an existing service, and the isolated database is incomplete.
- Emulator installation and authenticated UI acceptance were waived by the user for this migration; no emulator acceptance is claimed.

## Isolated container validation

The saved `compose.migration-validation.yaml` uses a unique project and image tags, no published ports, an internal-only network and tmpfs PostgreSQL/MinIO data. It mounts only the copied destination Nginx configuration read-only. It uses temporary synthetic credentials and no Firebase service-account mount, public route, live volume or Cloudflare tunnel. The isolation configuration was validated without printing credentials.

The API, worker and three web images built successfully. The isolated PostgreSQL, MinIO and API health checks passed; Nginx, worker and all web containers were running. HTTP checks returned 200 for API `/healthz`, Customer `/customer/`, Merchant `/merchant/` and Admin `/admin/login`. The API reached MinIO over the isolated network; PostgreSQL reported PostGIS 3.7. API startup successfully pings PostgreSQL, while `/healthz` itself is a liveness endpoint, not a schema readiness check. The disposable API connection uses the temporary database superuser, so this smoke check does not validate production database privilege restrictions. Seven checked financial and statutory configuration flags in the disposable database were false. No login, transaction, notification delivery, financial reconciliation or full functional smoke was performed.

All migrations through `090` were applied to the disposable database with the established synthetic legacy prerequisites. `091_qa_accounting_policy_and_guard_fix.sql` failed because `public.commercial_commission_policies` does not exist in the preceding migration inventory. Migrations 092–107 were not applied. PostgreSQL later logged a missing healthcare column while running with this incomplete schema. The historical migration was not changed or bypassed; this failure prevents full fresh-database and functional acceptance. Current live containers and volumes were not recreated or attached.

The final Merchant image was rebuilt after the test-only path update as `abashyaka-migration-merchant:c9f491c-qa-path1-20261211`, image ID `sha256:8a839ff9408e2705c6831310bdb01f82484d97cef98ed3e2e1c74deca5c62117`. A separate temporary container on the isolated network returned HTTP 200 for `/merchant/` and was stopped after the check. The remaining unique `abashyaka-migration-*:c9f491c-20261211` image IDs can be verified with `docker image inspect`. Full health and acceptance remain blocked by the migration failure and unexecuted authenticated checks.

## Cutover and rollback

Do not point the existing deployment, Cloudflare routes, Android clients or live data at this workspace on the strength of these checks. Repair and review the fresh-migration chain under a separately scoped migration plan, repeat isolated acceptance, and obtain the separately required deployment approval. The existing original checkout and deployment remain the rollback path. The validation database and object store are temporary and lose their contents when their isolated containers stop.
