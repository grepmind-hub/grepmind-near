# Phase 7B Security Audit

- **Branch:** `abashyaka-dev-7-security` (from `96bfa0e`)
- **Migration:** `091`
- **Live Financial Gates:** All 7 disabled (`f|f|f|f|f|f|f`)

## 1. Authentication & Session Security
- **Mobile OTP:** Firebase FCM test/live OTP with expiry, attempt limits, and replay protection.
- **JWT & Sessions:** Signed access/refresh tokens with rotation and revocation on logout.
- **Admin Web:** Email/password authentication with strong hashing, session expiration, and RBAC (`requireAdmin` + `financialledger.AuthorizeReadTx`).
- **Recommendation (Deferred):** Mandatory Admin MFA for production financial activation.

## 2. Authorization & Tenant Isolation
- Customer orders, invoices, and private PDFs enforce `customer_user_id` ownership.
- Merchant workspace enforces `business_id` membership; Rider workspace enforces `rider_user_id` assignment.
- Finance operations enforce `financial_access_grants` and two-person maker-checker separation (`SELF_APPROVAL_FORBIDDEN` / `HTTP 403`).

## 3. Infrastructure & Secrets
- **Network Isolation:** `abashyaka-postgres` and `abashyaka-minio` are on internal Docker networks (`abashyaka_data`), not exposed on public interfaces.
- **Ingress:** `abashyaka-cloudflared` -> `abashyaka-nginx` -> `abashyaka-api` / `abashyaka-admin` / `abashyaka-merchant` / `abashyaka-customer-web`.
- **Secrets:** FCM service account mounted read-only from `/opt/abashyaka/secrets/firebase/service-account.json`; no production secrets embedded in `app-development-debug.apk`.
