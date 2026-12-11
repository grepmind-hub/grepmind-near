# Abashyaka Hub

Abashyaka is a local business and service discovery platform. This workspace contains the Flutter multi-role Android application, Go backend, Customer Web, Merchant Web and Admin Web.

## Workspace

- Windows: `D:\abashyaka-hub`
- WSL: `/mnt/d/abashyaka-hub`
- The original `D:\grepmind-near` workspace remains preserved. Migration does not cut over the existing development deployment.
- Migration evidence and remaining validation are recorded in `docs/phases/workspace-migration/`.

## Components

- `apps/mobile`: Flutter Android application.
- `apps/customer-web`, `apps/merchant-web`, `apps/admin-web`: Next.js applications.
- `backend`: Go API, worker and versioned PostgreSQL migrations.
- `api/openapi.yaml`: HTTP contract.
- `deploy`, `scripts` and `docs`: deployment, QA and project documentation.

## Build commands

Run commands from WSL with the existing development toolchains. Resolve dependencies using the checked-in lockfiles.

```bash
cd /mnt/d/abashyaka-hub/backend
go build ./...
go test ./...
```

```bash
cd /mnt/d/abashyaka-hub/apps/mobile
/home/grepmind/projects/flutter-setup/develop/flutter/bin/flutter pub get --enforce-lockfile
/home/grepmind/projects/flutter-setup/develop/flutter/bin/flutter build apk --debug --no-pub --flavor development --dart-define=API_BASE_URL=https://api.abashyaka.com --dart-define=FCM_TEST_OTP_ENABLED=true --dart-define=GOOGLE_SERVER_CLIENT_ID=666331814501-v2vtkg0t27b5ld6edavtqkm8dlkr94l3.apps.googleusercontent.com
```

For each web application, run `npm ci`, `npm run lint`, `npm run typecheck` and `npm run build` from its directory. Review the migration report and Compose configuration before starting containers; the existing deployment and its volumes must not be replaced by validation.
