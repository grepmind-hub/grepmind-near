# Backup and Retention Policy

## 1. Objectives
- **Target RPO:** 15 minutes (with continuous WAL archiving enabled on production).
- **Target RTO:** 2 hours.

## 2. Scope
- **PostgreSQL (`abashyaka-postgres`):** Full custom-format dump (`pg_dump -Fc abashyaka`), global roles (`pg_dumpall --globals-only`), and migration registry (`001–091`).
- **MinIO (`abashyaka-minio`):** Product images, merchant media, private invoice PDFs, credit notes, and compliance documents.

## 3. Schedule & Retention
- **Daily:** Automated coordinated PostgreSQL + MinIO backup via `scripts/backup/abashyaka-backup.sh` (systemd timer).
- **Pre-Deployment:** Mandatory coordinated backup before any schema migration or container release.
- **Retention:** 7 daily, 4 weekly, 3 monthly; never delete the last known-good backup.
- **Integrity:** Every backup generates a `SHA256SUMS` manifest and verifies checksums before pruning.
