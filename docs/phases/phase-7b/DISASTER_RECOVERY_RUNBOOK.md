# Disaster Recovery Runbook

## 1. Pre-Recovery Checks
- Do **not** restore over an active database without taking a safety snapshot first.
- Verify backup `SHA256SUMS` before restoration.

## 2. Scenarios
1. **PostgreSQL Corruption / Accidental Deletion:**
   - Stop `abashyaka-api`.
   - Restore globals (`psql -U postgres -f globals.sql`) and database (`pg_restore -U postgres -d abashyaka --clean --if-exists <backup>.dump`).
   - Verify trial balance (`SUM(debit) == SUM(credit)`) and migration `091` state.
2. **MinIO Data Loss:**
   - Restore `/data` from `abashyaka_minio_<ts>.tar.gz` into `abashyaka-minio` volume and verify private PDF retrieval (`HTTP 200` authorized, `HTTP 401/403` anonymous/cross-tenant).
3. **Failed Database Migration / API Deployment:**
   - Do **not** blindly downgrade migrations. Roll back `abashyaka-api` to the last known-good image (`abashyaka-api:phase7a-health`) or restore the pre-deployment PostgreSQL snapshot.
4. **Server Replacement / Disk Exhaustion / Compromised Credentials / Cloudflare Failure:**
   - Provision Ubuntu + Docker, restore `/opt/abashyaka/secrets/`, restore PostgreSQL + MinIO, start containers, rotate compromised keys, and verify `https://api.abashyaka.com/healthz` and `GET /api/v1/admin/finance/system-health`.
