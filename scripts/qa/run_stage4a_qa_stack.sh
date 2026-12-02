#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PID_DIR="/tmp/qa4a_pids"
mkdir -p "$PID_DIR"

NET="qa4a-net"
PG="qa4a-postgres"
MINIO="qa4a-minio"

stop_stack() {
  set +e
  for pf in "$PID_DIR"/*.pid; do
    [ -f "$pf" ] && kill "$(cat "$pf")" 2>/dev/null || true
    rm -f "$pf"
  done
  docker rm -f "$PG" "$MINIO" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
  echo "QA4A_STACK_STOPPED"
}

if [[ "${1:-up}" == "down" ]]; then
  stop_stack
  exit 0
fi

stop_stack >/dev/null 2>&1 || true
docker network create "$NET" >/dev/null

echo "=== 1. Starting isolated qa4a-postgres (15432) & qa4a-minio (19000) ==="
docker run -d --name "$PG" --network "$NET" -p 127.0.0.1:15432:5432 \
  -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=qa4apass -e POSTGRES_DB=abashyaka_qa4a \
  postgis/postgis:16-3.4 >/dev/null

docker run -d --name "$MINIO" --network "$NET" -p 127.0.0.1:19000:9000 -p 127.0.0.1:19001:9001 \
  -e MINIO_ROOT_USER=qa4aminio -e MINIO_ROOT_PASSWORD=qa4aminiopass \
  elestio/minio:latest server /data --console-address ":9001" >/dev/null

for _ in $(seq 1 90); do
  ready_count="$(docker logs "$PG" 2>&1 | grep -c 'database system is ready to accept connections' || true)"
  if [[ "$ready_count" -ge 2 ]] && docker exec "$PG" pg_isready -U postgres -d abashyaka_qa4a >/dev/null 2>&1; then break; fi
  sleep 1
done
for _ in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:19000/minio/health/live >/dev/null 2>&1; then break; fi
  sleep 1
done

echo "=== 2. Applying migrations 001-059 ==="
docker exec "$PG" psql -v ON_ERROR_STOP=1 -U postgres -d abashyaka_qa4a \
  -c "DO \$\$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN CREATE ROLE abashyaka_api NOLOGIN; END IF; END \$\$;" >/dev/null

for f in "$REPO_ROOT"/backend/migrations/[0-9][0-9][0-9]_*.sql; do
  name="$(basename "$f")"
  if [[ "$name" == "005_admin_analytics_and_kyc.sql" ]]; then
    docker exec "$PG" psql -v ON_ERROR_STOP=1 -U postgres -d abashyaka_qa4a \
      -c "INSERT INTO categories(slug,name,sort_order) VALUES ('fashion','Fashion (legacy migration prerequisite)',11) ON CONFLICT DO NOTHING" >/dev/null
  fi
  if [[ "$name" == "008_hospitality_and_food_delivery.sql" ]]; then
    docker exec "$PG" psql -v ON_ERROR_STOP=1 -U postgres -d abashyaka_qa4a \
      -c "INSERT INTO users(id,phone_e164,display_name) VALUES ('8f3f0000-0000-4000-8000-000000000001','+919000000001','QA legacy migration owner') ON CONFLICT DO NOTHING; INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,locality,city,postal_code,location) VALUES ('cfb375d3-543b-4bb8-8f1d-11a10659661c','8f3f0000-0000-4000-8000-000000000001','QA legacy Spice Garden','qa-legacy-spice-garden','restaurant','Disposable migration bootstrap','QA locality','Bhubaneswar','751001',ST_SetSRID(ST_MakePoint(85.8,20.3)::geography,4326)) ON CONFLICT (id) DO NOTHING" >/dev/null
  fi
  docker exec -i "$PG" psql -q -U postgres -d abashyaka_qa4a -v ON_ERROR_STOP=1 < "$f" >/dev/null
done

echo "=== 3. Building & starting qa-otp-inbox (18081) & qa4a-api (18080) ==="
cd "$REPO_ROOT/backend"
go build -o /tmp/qa4a-otp-inbox ./cmd/qa-otp-inbox
go build -o /tmp/qa4a-api ./cmd/api

export APP_ENV=qa
export QA_OTP_RUN_ID="stage4a-isolated-qa-run-001"
export QA_OTP_ALLOWLIST="+910000000000,+919990000402,+919990000403,+919990000404,+919990000405"
export QA_OTP_WRITER_TOKEN="qa4a-writer-secret-token-stage4a-32bytes-only"
export QA_OTP_WRITER_SECRET="$QA_OTP_WRITER_TOKEN"
export QA_OTP_RUNNER_ID="stage4a-runner"
export QA_OTP_RUNNER_SECRET="qa4a-runner-secret-token-stage4a-32bytes-only"
export QA_OTP_READER_ENABLED=true
export QA_OTP_INBOX_DIR="/tmp/qa4a_otp_inbox"
export QA_OTP_LISTEN_ADDR="127.0.0.1:18081"
mkdir -p "$QA_OTP_INBOX_DIR"

nohup /tmp/qa4a-otp-inbox > /tmp/qa4a_otp_inbox.log 2>&1 &
echo $! > "$PID_DIR/otp_inbox.pid"
for _ in $(seq 1 20); do
  if curl -fsS http://127.0.0.1:18081/healthz >/dev/null 2>&1; then break; fi
  sleep 1
done

export PORT=18080
export DB_HOST=127.0.0.1
export DB_PORT=15432
export DB_NAME=abashyaka_qa4a
export DB_USER=postgres
export DB_PASSWORD=qa4apass
export DB_SSLMODE=disable
export JWT_SECRET="qa4a-jwt-secret-stage4a-isolated-only-32bytes"
export PAYOUT_ENCRYPTION_KEY="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
export PAYOUT_LOOKUP_KEY="fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
export SMS_PROVIDER=stub
export OTP_PROVIDER=qa_http
export QA_OTP_DELIVERY_ENABLED=true
export QA_OTP_DELIVERY_URL="http://127.0.0.1:18081/internal/v1/deliver"
export FCM_TEST_OTP_ENABLED=false
export PAYMENT_SANDBOX_ENABLED=true
export SANDBOX_COD_ENABLED=true
export RIDER_DISPATCH_ENABLED=true
export RIDER_EARNINGS_ALLOW_SYNTHETIC=true
export RIDER_EARNINGS_POSTING_ENABLED=true
export RIDER_EARNINGS_POLICY_APPROVED=true
export MINIO_ENDPOINT="127.0.0.1:19000"
export MINIO_ACCESS_KEY="qa4aminio"
export MINIO_SECRET_KEY="qa4aminiopass"
export MINIO_USE_SSL="false"
export BILLING_MINIO_BUCKET="abashyaka-qa-billing"
export S3_ENDPOINT="http://127.0.0.1:19000"
export S3_BUCKET="abashyaka-qa-public"
export S3_PRIVATE_BUCKET="abashyaka-qa-billing"
export S3_ACCESS_KEY="qa4aminio"
export S3_SECRET_KEY="qa4aminiopass"
export CORS_ORIGINS="http://localhost:13000,http://127.0.0.1:13000,http://localhost:13001,http://127.0.0.1:13001"

nohup /tmp/qa4a-api > /tmp/qa4a_api.log 2>&1 &
echo $! > "$PID_DIR/api.pid"

for _ in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:18080/health >/dev/null 2>&1 || curl -fsS http://127.0.0.1:18080/api/v1/health >/dev/null 2>&1; then
    echo "qa4a-api healthy at http://127.0.0.1:18080"
    break
  fi
  sleep 1
done

if ! curl -fsS http://127.0.0.1:18080/health >/dev/null 2>&1; then
  echo "qa4a-api failed to become healthy:" >&2
  tail -n 30 /tmp/qa4a_api.log >&2
  exit 1
fi
