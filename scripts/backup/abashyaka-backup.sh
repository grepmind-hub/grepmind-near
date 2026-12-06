#!/usr/bin/env bash
set -euo pipefail

BACKUP_ROOT="${BACKUP_ROOT:-/opt/abashyaka/backups}"
RETENTION_DAYS="${RETENTION_DAYS:-7}"
LOCK_FILE="${LOCK_FILE:-/tmp/abashyaka-backup.lock}"
TS="$(date -u +%Y%m%dT%H%M%SZ)"
TMP_DEST="${BACKUP_ROOT}/.${TS}.tmp"
DEST="${BACKUP_ROOT}/${TS}"

mkdir -p "${BACKUP_ROOT}"
exec 9>"${LOCK_FILE}"
flock -n 9 || { echo "Backup already running"; exit 1; }

cleanup() {
    rm -rf "${TMP_DEST}"
}
trap cleanup EXIT

mkdir -p "${TMP_DEST}"
chmod 700 "${TMP_DEST}"

docker exec abashyaka-postgres pg_dumpall -U postgres --globals-only > "${TMP_DEST}/postgres_globals.sql"
docker exec abashyaka-postgres pg_dump -U postgres -Fc abashyaka > "${TMP_DEST}/abashyaka.dump"
docker cp abashyaka-minio:/data "${TMP_DEST}/minio_data"
tar -czf "${TMP_DEST}/minio_data.tar.gz" -C "${TMP_DEST}" minio_data
rm -rf "${TMP_DEST}/minio_data"

cat > "${TMP_DEST}/manifest.json" <<EOF
{"timestamp":"${TS}","migration":"091","postgres_dump":"abashyaka.dump","minio_archive":"minio_data.tar.gz"}
EOF

(cd "${TMP_DEST}" && sha256sum postgres_globals.sql abashyaka.dump minio_data.tar.gz manifest.json > SHA256SUMS)
(cd "${TMP_DEST}" && sha256sum -c SHA256SUMS >/dev/null)
chmod 600 "${TMP_DEST}"/*

mv "${TMP_DEST}" "${DEST}"

# Prune backups older than RETENTION_DAYS while always keeping at least 1 known-good backup.
COUNT="$(find "${BACKUP_ROOT}" -mindepth 1 -maxdepth 1 -type d ! -name '.*' | wc -l)"
if [ "${COUNT}" -gt 1 ]; then
    find "${BACKUP_ROOT}" -mindepth 1 -maxdepth 1 -type d ! -name '.*' -mtime +"${RETENTION_DAYS}" -exec rm -rf {} +
fi

echo "Backup completed: ${DEST}"
