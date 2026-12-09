# ABASHYAKA — PHASE 8B.2 Service Category Master & Catalog Foundations

**Date:** 7 December 2026  
**Branch:** `abashyaka-dev-10-services`  
**Predecessor:** `PHASE8B_LOCAL_SERVICES_ARCHITECTURE_AUDIT.md` (founder-approved §18 recommendations)  
**Status:** **COMPLETE for isolated validation — shared development/production NOT modified**

---

## Scope delivered

| Migration | Contents |
|---|---|
| `093_service_category_master.sql` | `service_categories` (children of `services` only), `service_subcategories`, seed of **24** Task-1 trades with service modes, pricing models, verification flags, EN names + Odia name columns; `abashyaka_api` grants |
| `094_service_professional_profile.sql` | `professional_profiles`: `provider_type` (independent/shop/agency/appointment_based), `skills`, `languages`, `photo_url`, `display_name`, `capabilities` JSONB; private `service_professional_documents`; `business_technicians` for agencies |
| `095_service_catalog_pricing.sql` | `services`: `pricing_model`, `price_minor`, `price_type`, `service_mode`, `duration_mins`, `exclusions`, `is_urgent_available`, `service_category_slug` FK; dual-unit consistency CHECK; indexes |

**Explicitly unchanged:** 18-slug V2.0 taxonomy rows, `GET /categories` shape, payment/finance tables, healthcare tables, existing request statuses.

---

## Validation executed (7 December 2026)

1. Disposable DB `phase8b_migration_check` created on `abashyaka-postgres` (PostGIS enabled).
2. Applied `001_core_schema.sql`, then `093`, `094`, `095` with `ON_ERROR_STOP=1` — **all exit 0**.
3. Assertions:
   - `service_categories` count = **24**; electrician modes `doorstep,urgent`
   - Columns present: `provider_type`, `skills`, `capabilities`, `price_minor`
   - Tables present: `service_professional_documents`, `business_technicians`
   - **Negative:** invalid `pricing_model` → check violation PASS  
   - **Negative:** invalid `provider_type` → check violation PASS  
   - **Negative:** price unit mismatch (`1.00` vs `10000` minor) → check violation PASS  
   - **Negative:** `parent_slug <> 'services'` → check violation PASS  
   - **Negative:** unknown `service_category_slug` → FK violation PASS  
   - **Positive:** matching `100.00` / `10000` + link to `electrician` → accepted PASS  
4. Idempotent re-apply of 093–095 → all `IF NOT EXISTS` skip notices, seed remains 24.
5. Disposable DB **dropped**.
6. Shared `abashyaka` DB checked: `service_categories` **absent** (`shared_has_service_categories=0`).

---

## Not done (by design)

- No apply to shared development/production (`abashyaka`) — requires separate approved migration run.
- No Go/Flutter API changes (stage 8B.3+).
- No APK build.
- No commit/push (not requested).

---

## Gate status

| Gate | Result |
|---|---|
| 8B.2 migrations written additive-only | **PASS** |
| Constraint/negative tests on disposable DB | **PASS** |
| Shared DB untouched | **PASS** |
| Ready for 8B.3 (category/service API + OpenAPI hygiene) | **YES — pending founder go-ahead** |
