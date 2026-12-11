# COD customer payment evidence access — design for founder review

## Isolated implementation update

Founder approved the atomic COD projection for implementation and isolated QA only. Migration `108_customer_payment_evidence_access.sql` creates a dedicated non-login writer, customer-safe column grants, and deferred obligation/collection triggers. The collection trigger derives a positive status from matching order, obligation, collection, posted journal, verified delivery event, consumed customer code and released Rider assignment. Incomplete standalone collection leaves `confirmation_pending`; an unexpected projection SQL error aborts the enclosing transaction. No legacy payment status, ledger rule, remittance state or historical record is rewritten. Missing projection data falls back to pending. Cancellation alone does not establish that no payment was collected.

An isolated 001–107 replay passed before 108 was added; 108 was applied separately to that internal tmpfs QA cluster. Existing synthetic UPI and mixed COD lifecycle tests passed on separate clones. A restricted QA **login** inheriting `abashyaka_api` could read customer-safe projection fields; attempted projection insert/update/delete/truncate, source-reference read, writer-role assumption, trigger alteration, raw collection read and trigger-function execution were denied. An unrelated login was denied the projection. Seven live financial/statutory gates remained false. The isolated role retained some pre-existing fixture-granted ledger privileges, so these checks do not establish production grants or prove that every underlying financial writer is inaccessible. The standalone COD service test passed and its incomplete delivery projection remained pending.

Acceptance remains **PARTIAL**: full restricted-login end-to-end financial writes, complete negative scenario matrix, exhaustive grant/default privilege and PUBLIC review, authenticated browser and three-role emulator acceptance remain open. A due or cancelled display must not be treated as proof of no collection without authoritative evidence. Rollback and same-order PDF evidence are recorded in the final migration acceptance record when available. Shared/production migration and deployment are not authorized. The accepted shared-role limitation remains: a database user with the application role can read customer-safe projection rows across accounts; authenticated API ownership checks protect the exposed customer API, not independent DB tenant isolation.

## Founder review update: simpler projection alternative

**Original recommendation: pursue one small, atomic COD projection rather than the signed-proof approach.** The founder subsequently approved isolated implementation, described above. The material below records the earlier design review; the HMAC SQL retained later is historical analysis and is **not approved**. No staging migration or deployment is authorized.

### Existing capabilities

- `codcash.RecordCollectionTx` locks the obligation, order, job and active Rider assignment, verifies a consumed delivery code, posts a synthetic COD journal and inserts the order-linked collection. `deliverydispatch/execution.go` calls it in the **same transaction** as code consumption and the delivered state/event and assignment release. Migration 034 enforces immutable collection records, unique obligation/job links and matching amount/currency; its after-insert trigger moves the obligation from `due` to `collected`. These are existing protections for the current **synthetic QA** workflow, not approval for real cash.
- `/orders/{id}/cod-status` checks customer ownership in the API and reads the obligation and collection; it is a useful precedent but still needs restricted-table access and exposes internal identifiers. It is not the requested batched customer-safe order projection. The existing order API retains legacy `payment_status=not_collected` for COD.
- Migration 087 grants `abashyaka_api` access to `ca_report_cod_collection_evidence`, an accounting view of synthetic collection ID, order ID, Rider ID and journal ID. It is not itself a customer-safe summary: it lacks the verified amount/state and complete evidence checks, exposes internal identifiers to the shared role, and does not establish independent customer authorization. Do not repurpose it as proof that a customer paid.
- Migration 069's `qa_fulfillment_accounting_events` is a durable, order-unique, retryable QA accounting intake; migrations 070/080/081 use restricted accounting functions. It concerns fulfillment/accounting processing, not a general-purpose customer payment read model. A separately retried projection built solely from that QA worker would lag collection and would not cover every payment method or historical order. UPI's sandbox verification records a provider event and posted journal before updating the legacy order status; that existing UPI behavior should remain unchanged in this COD slice.

### Minimal projection and writer boundary

Propose one row per eligible COD order: `order_id`, `payment_method`, `customer_status`, `amount_due_minor`, nullable `verified_collected_minor`, nullable `outstanding_minor`, `currency`, and `updated_at`. Retain a source collection/event reference and projection version **internally**, not in Customer API responses. Existing immutable financial records remain authoritative; the projection is a derived cache and must not authorize settlement or change `customer_orders.payment_status`. Only full COD collection is supported by the current model; do not infer partial collection, reversal or cash payment from a remittance.

For new orders, a protected database writer may create a due projection from the guarded obligation. For collection, prefer a **deferred constraint trigger in the existing handover transaction**: its dedicated non-login, non-superuser owner validates the inserted immutable collection, matching order/obligation amount and currency, posted collection journal, customer code consumption, Rider/job linkage, and final verified delivery event and released assignment. It then atomically updates the projection from the authoritative records. This timing matters: `RecordCollectionTx` inserts the collection **before** the delivered event and assignment release, so checking those final facts at an ordinary immediate collection-insert trigger is too early. A deferred trigger must be tested with the existing standalone `RecordCollectionTx` tests and all production paths; if the full final evidence is absent, it must never write `cash_collected`. Whether it safely leaves a pending projection or fails the transaction must be decided and regression-tested before implementation; a new trigger must not unexpectedly block an otherwise valid existing workflow.

The application role gets **read access to customer-safe projection columns only**, no direct INSERT, UPDATE, DELETE, TRUNCATE or trigger/function alteration privileges. The writer is reachable only through approved database-owned triggers, has a fixed trusted search path, qualified names and minimal grants, and is not a role the application can assume. A trigger function must not accept caller-supplied status or amount as authority; it derives them from guarded source rows. `PUBLIC` and inherited privileges, ownership, role memberships, default privileges and table/column grants must be checked on the actual target before any deployment. Previous isolated evidence showed missing reads for several raw evidence tables, but it is **not** an effective-grants audit of current staging.

API handlers must continue to authenticate the request and constrain order reads to the authenticated customer before joining this projection, with one batched join for history and a bounded result size. This is **API-level ownership enforcement**. Because the database uses a shared application role and the projection is selectable by that role, this design does **not** provide independent database tenant isolation against arbitrary SQL executed under that role: such a caller could read customer-safe rows across accounts. Verify that this tradeoff is accepted and that no sensitive source references are exposed. Financial write authorization remains with the existing guarded collection/journal workflow and the dedicated projection writer, not the customer-facing read role. A compromised application or existing source-table privileges can still be a broader threat; evaluate the effective privileges and source trigger guards rather than claiming the projection alone solves that threat.

Missing projection or evidence must render `confirmation_pending` with unknown amounts, never assume a paid state. An eligible due row can show `due_on_delivery` only while its obligation/order remain consistent. A cancellation with no collection can show `no_payment_collected` through an owned-order status check; a delivered order with no verified collection, conflicting source, unexpected update, stale version, unsupported correction or detected inconsistency shows pending/review. Reconcile the projection against authoritative order, obligation, collection and journal evidence through a restricted internal reconciliation process; never silently repair historical financial records. For stale data, status timestamps alone cannot prove current correctness: correction/reversal pathways must atomically invalidate or update the projection, and until such a supported pathway exists or reconciliation confirms it, show review rather than a positive status.

Collection uniqueness and event/obligation references make duplicate delivery processing idempotent; a repeated event must not create a second projection effect. COD collection reversals and disputes are not established as supported customer collection states in the current source: mixed-order tests explicitly reject COD refund. Rider remittance `disputed` is a separate Rider-level review, **not** proof that an order collection is disputed. Any future approved collection reversal/correction needs a distinct authorized append-only source event, a protected atomic projection transition to review/corrected status, and tests; do not invent one now. Keep UPI on its existing server-verified payment path until separately designed and validated; do not regress or infer UPI success from COD evidence.

### Migration and illustrative schema

No suitable complete projection was found in the inspected source; a new versioned migration, tentatively `108_customer_payment_evidence_access.sql`, would be required for a protected durable table and writer triggers. **This is a recommendation, not migration authorization.** The SQL below is only an illustrative data shape, not a complete or deployable migration: exact ownership, source constraints, RLS/effective-grant checks, definer trigger bodies, idempotency, failure handling and rollback must be written and reviewed before implementation. In particular, granting SELECT without first proving the table's contents and owner are safe is not approval to execute this SQL.

```sql
CREATE TABLE public.customer_cod_payment_projection (
  order_id uuid PRIMARY KEY REFERENCES public.customer_orders(id) ON DELETE RESTRICT,
  payment_method text NOT NULL CHECK (payment_method = 'cash_on_delivery'),
  customer_status text NOT NULL CHECK (customer_status IN
    ('due_on_delivery', 'cash_collected', 'confirmation_pending', 'under_review')),
  amount_due_minor bigint NOT NULL CHECK (amount_due_minor > 0),
  verified_collected_minor bigint CHECK (verified_collected_minor >= 0),
  outstanding_minor bigint CHECK (outstanding_minor >= 0),
  currency char(3) NOT NULL CHECK (currency = 'INR'),
  source_collection_id uuid UNIQUE REFERENCES public.cod_collections(id) ON DELETE RESTRICT,
  projection_version integer NOT NULL CHECK (projection_version > 0),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((customer_status = 'cash_collected' AND source_collection_id IS NOT NULL
          AND verified_collected_minor IS NOT NULL AND outstanding_minor IS NOT NULL
          AND verified_collected_minor = amount_due_minor AND outstanding_minor = 0)
      OR (customer_status <> 'cash_collected' AND source_collection_id IS NULL
          AND verified_collected_minor IS NULL AND outstanding_minor IS NULL))
);
```

This deliberately uses NULL for unverified amounts; due amounts and cancellation presentation must be derived by the API without converting unknown evidence into zero. The table check is necessary but **not sufficient**: it cannot prove a referenced collection's order, journal, verification, amount or currency. Only an appropriately restricted source-derived writer plus evidence guards, protected ownership and tests can support the positive status. Historical orders need no backfill to function: absent projection means pending; any future backfill must be a separately approved, idempotent, evidence-derived process with counts and discrepancy reporting, not updates to historical financial records.

### Comparison and focused acceptance

| Choice | Benefit | Important limitation |
| --- | --- | --- |
| Existing accounting view | No new table | Exposes internal fields and lacks the complete customer-safe status/evidence contract. |
| Atomic guarded projection | Small customer read model; no signing-key infrastructure; same transaction as source | Shared DB role can read safe fields across tenants; requires migration, protected trigger owner and tested source transitions. |
| Transaction-bound HMAC function | Can bind function reads to a signed customer identity | Introduces signer/verifier secrets, provisioning, clock/pool behavior and unresolved timing/security review. Not approved. |

After founder approval, inspect actual target catalog grants and RLS read-only; implement the smallest migration and writer only in isolated QA first. With a real restricted application login (not superuser), test verified COD collection, pending/missing evidence, mismatch, duplicate delivery and unauthorized Rider, owner/cross-customer API denial, direct projection DML denial including inherited/PUBLIC privileges, unrelated roles, rollback atomicity, list batching and legacy/historical orders. Exercise the existing UPI verified/pending/refund tests without changing its behavior. Test that a Rider remittance—including a disputed one—cannot change the customer projection, and that the projection never bypasses settlement eligibility. Test planned future correction/reversal as fail-closed until an authorized source path exists; add idempotency and reconciliation tests before enabling one. Keep all seven live financial gates disabled and use synthetic accounts, no real cash, and no SQL fabrication of financial records. Finally perform the scoped browser, emulator and same-order invoice checklist in `STABILIZATION_AND_CUTOVER_PLAN.md`; do not treat a passing projection test as end-to-end acceptance.

If the actual deployed source permissions, trigger ordering, safe failure behavior or ownership cannot be demonstrated, do not implement the projection. Retain the signed-proof option below for further security review rather than weakening financial controls. No staging deployment or cutover is authorized by this recommendation.

---

## Earlier signed-proof analysis (not approved)

**Decision: design only; NOT approved for implementation or deployment.** No database privileges, migration files, staging data, containers, financial records or original-workspace files were changed by this audit. The uncommitted payment-summary work remains a draft. The SQL below is a review candidate, not an executable deployment instruction: its signing protocol and migration privileges need security review and isolated tests first.

## Root cause and current boundary

The customer order handlers in `backend/internal/operations/service.go` filter `o.customer_user_id` using the authenticated application identity. The database pool uses a shared application role rather than a customer-specific PostgreSQL login. The draft then runs one bounded batch query in `payment_summary.go`, but the restricted role cannot read every joined evidence table. On an evidence-query error the draft logs a generic message and emits `confirmation_pending` with unknown collection/outstanding amounts. It preserves the legacy `customer_orders.payment_status`; it does not establish a verified collection for that role.

Prior isolated QA catalog checks recorded `abashyaka_api` SELECT on `customer_orders`, `financial_journals`, `payment_intents`, `payment_attempts` and `payment_provider_events`, but not on `cod_obligations`, `cod_collections`, `delivery_jobs`, `delivery_assignments` or `delivery_verification_codes`. These were observations of a disposable test database after fixture-specific setup, not proof of current staging grants. The draft also reads `delivery_execution_events` and `payment_refunds`; their effective grants were not recorded and remain unknown. Existing memberships and PUBLIC-derived privileges in the actual target database are likewise **unverified**. Migration 064 defines a separate non-login `abashyaka_accounting_writer` and guards against API membership; migrations 064–087 contain restricted functions. Migration 080's `qa_verified_cod_receipt(uuid,uuid)` is a synthetic accounting-writer helper, not an owner-authorized Customer API, and cannot simply be granted to the shared API role. No checked-in `ENABLE/FORCE ROW LEVEL SECURITY` or `CREATE POLICY` was found in migrations or backend source; that search is not a catalog audit of a running database.

The source inventory indicates `customer_orders` (id, customer_user_id, payment_method, status, currency, grand_total); `cod_obligations` (id, order_id, customer_user_id, state, amount_minor, currency); `cod_collections` (id, obligation_id, order_id, job_id, assignment_id, rider_user_id, amount_minor, currency, environment, financial_journal_id); `delivery_jobs` (id, order_id, execution_state); `delivery_assignments` (id, job_id, rider_user_id, state); `delivery_verification_codes` (job_id, purpose, issued_by, consumed_at, invalidated_at); `delivery_execution_events` (job_id, event_type, actor_type, actor_user_id, from_state, to_state); and `financial_journals` (id, status, source_type, source_id, source_event, currency). UPI additionally uses payment intents, attempts, provider events and refunds. No remittance, settlement, phone number, OTP, merchant banking or unrelated journal data is required for COD presentation.

## Alternatives and recommendation

Broad table grants expose raw records and are rejected. Column-level grants reduce fields but still expose other customers' rows to the shared role. A restricted view has the same shared-role row-identity problem without a trustworthy identity input. A caller-set PostgreSQL session variable is forgeable by the shared role and is not a trusted boundary. Per-customer database logins or a new identity service would be a larger architectural change. Reusing the existing QA accounting function would also disclose evidence across customers and grants execution to an inappropriate role.

Recommend a narrowly scoped, read-only, bounded `SECURITY DEFINER` function owned by a dedicated non-login, non-superuser, non-bypass-RLS role, with column-level SELECT only. Because every request uses the same database login, the function must verify a short-lived proof signed by the trusted API **after** normal JWT/session authentication and ownership checks. The API signs the exact customer UUID, ordered order UUID array, expiry and current PostgreSQL transaction ID; the database verifies the proof using a separately provisioned verifier secret inaccessible to the application DB role. The API must obtain `txid_current()` and call the function on the **same explicit transaction and pooled connection**. Tokens are internal only, never logged or returned to clients. Binding a proof to its transaction limits reuse on another connection or transaction; repeat reads in the same transaction remain possible. Compromise of the API process or signing key can forge proofs: this design does not protect against a compromised trusted API or database superuser. The existing API role's other direct privileges may already allow unrelated reads; this function cannot retroactively create a database-wide tenant boundary. An independent review of effective grants, logging, key custody, expiration, comparison timing and operational recovery is mandatory.

The following exact SQL is a **draft for a proposed** `108_customer_payment_evidence_access.sql`. It intentionally provisions no key and returns no records until a separately approved secure process populates the secret table. It returns COD evidence only; retain and separately validate the existing UPI verification path. The API must calculate the same byte sequence without revealing the key. A signed customer identifier is trusted only because the API verifies authentication and authorization **before** signing; it is not a client-supplied identity. No credential provisioning, rotation or migration execution is authorized by this report.

```sql
BEGIN;
DO $preflight$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'abashyaka_api')
     OR EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'abashyaka_payment_evidence_owner')
     OR pg_catalog.has_schema_privilege('abashyaka_api', 'public', 'CREATE')
     OR NOT EXISTS (SELECT 1 FROM pg_catalog.pg_extension e
                     JOIN pg_catalog.pg_namespace n ON n.oid=e.extnamespace
                    WHERE e.extname='pgcrypto' AND n.nspname='public') THEN
    RAISE EXCEPTION 'payment evidence preflight failed';
  END IF;
END $preflight$;

CREATE ROLE abashyaka_payment_evidence_owner NOLOGIN NOINHERIT
  NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
CREATE SCHEMA payment_evidence_private AUTHORIZATION abashyaka_payment_evidence_owner;
REVOKE ALL ON SCHEMA payment_evidence_private FROM PUBLIC, abashyaka_api;
CREATE TABLE payment_evidence_private.signing_key (
  singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
  secret bytea NOT NULL CHECK (pg_catalog.octet_length(secret) >= 32)
);
ALTER TABLE payment_evidence_private.signing_key OWNER TO abashyaka_payment_evidence_owner;
REVOKE ALL ON payment_evidence_private.signing_key FROM PUBLIC, abashyaka_api;
GRANT USAGE ON SCHEMA public TO abashyaka_payment_evidence_owner;
GRANT SELECT (id, customer_user_id, payment_method, status, currency, grand_total)
  ON public.customer_orders TO abashyaka_payment_evidence_owner;
GRANT SELECT (id, order_id, customer_user_id, state, amount_minor, currency)
  ON public.cod_obligations TO abashyaka_payment_evidence_owner;
GRANT SELECT (id, obligation_id, order_id, job_id, assignment_id, rider_user_id,
              amount_minor, currency, environment, financial_journal_id)
  ON public.cod_collections TO abashyaka_payment_evidence_owner;
GRANT SELECT (id, order_id, execution_state) ON public.delivery_jobs TO abashyaka_payment_evidence_owner;
GRANT SELECT (id, job_id, rider_user_id, state) ON public.delivery_assignments TO abashyaka_payment_evidence_owner;
GRANT SELECT (job_id, purpose, issued_by, consumed_at, invalidated_at)
  ON public.delivery_verification_codes TO abashyaka_payment_evidence_owner;
GRANT SELECT (job_id, event_type, actor_type, actor_user_id, from_state, to_state)
  ON public.delivery_execution_events TO abashyaka_payment_evidence_owner;
GRANT SELECT (id, status, source_type, source_id, source_event, currency)
  ON public.financial_journals TO abashyaka_payment_evidence_owner;

CREATE FUNCTION public.customer_cod_evidence_v1(
  p_customer uuid, p_orders uuid[], p_expires bigint, p_txid bigint, p_mac bytea
) RETURNS TABLE (
  order_id uuid, order_status text, currency text, amount_due_minor bigint,
  obligation_present boolean, obligation_state text, obligation_amount_minor bigint,
  obligation_currency text, collection_present boolean, verified_collection boolean
) LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $fn$
DECLARE k bytea; payload bytea; matched bigint;
BEGIN
  IF p_customer IS NULL OR p_orders IS NULL OR p_expires IS NULL OR p_txid IS NULL
     OR p_mac IS NULL OR cardinality(p_orders) NOT BETWEEN 1 AND 50
     OR array_ndims(p_orders) <> 1 OR array_position(p_orders, NULL) IS NOT NULL
     OR octet_length(p_mac) <> 32 OR p_txid <> txid_current()
     OR p_expires <= extract(epoch FROM clock_timestamp())::bigint
     OR p_expires > extract(epoch FROM clock_timestamp())::bigint + 60 THEN
    RAISE EXCEPTION 'payment evidence not authorized' USING ERRCODE='42501';
  END IF;
  SELECT secret INTO k FROM payment_evidence_private.signing_key WHERE singleton;
  IF k IS NULL THEN
    RAISE EXCEPTION 'payment evidence not authorized' USING ERRCODE='42501';
  END IF;
  payload := convert_to('cod-v1|' || p_customer::text || '|' || p_expires::text || '|'
             || p_txid::text || '|' || array_to_string(p_orders, ','), 'UTF8');
  IF public.hmac(payload, k, 'sha256') <> p_mac THEN
    RAISE EXCEPTION 'payment evidence not authorized' USING ERRCODE='42501';
  END IF;
  SELECT count(*) INTO matched FROM public.customer_orders o
   WHERE o.customer_user_id=p_customer AND o.payment_method='cash_on_delivery'
     AND o.id=ANY(p_orders);
  IF matched <> cardinality(p_orders) THEN
    RAISE EXCEPTION 'payment evidence not authorized' USING ERRCODE='42501';
  END IF;
  RETURN QUERY
  SELECT o.id, o.status::text, o.currency::text, round(o.grand_total*100)::bigint,
         ob.id IS NOT NULL, ob.state::text, ob.amount_minor, ob.currency::text,
         c.id IS NOT NULL,
         COALESCE(ob.state='collected' AND ob.customer_user_id=o.customer_user_id
          AND ob.amount_minor=round(o.grand_total*100)::bigint AND ob.currency=o.currency
          AND c.order_id=o.id AND c.obligation_id=ob.id AND c.amount_minor=ob.amount_minor
          AND c.currency=ob.currency AND c.environment='synthetic_qa'
          AND j.status='posted' AND j.source_type='sandbox_cod_collection'
          AND j.source_id=ob.id::text AND j.source_event='collected' AND j.currency=c.currency
          AND EXISTS (SELECT 1 FROM public.delivery_jobs dj
            JOIN public.delivery_assignments da ON da.id=c.assignment_id AND da.job_id=dj.id
              AND da.rider_user_id=c.rider_user_id AND da.state='released'
            JOIN public.delivery_verification_codes v ON v.job_id=dj.id AND v.purpose='delivery'
              AND v.issued_by=o.customer_user_id AND v.consumed_at IS NOT NULL AND v.invalidated_at IS NULL
            JOIN public.delivery_execution_events de ON de.job_id=dj.id
              AND de.event_type='customer_otp_verified' AND de.actor_type='rider'
              AND de.actor_user_id=c.rider_user_id AND de.from_state='en_route' AND de.to_state='delivered'
           WHERE dj.id=c.job_id AND dj.order_id=o.id AND dj.execution_state='delivered'), false)
    FROM public.customer_orders o
    LEFT JOIN public.cod_obligations ob ON ob.order_id=o.id
    LEFT JOIN public.cod_collections c ON c.obligation_id=ob.id
    LEFT JOIN public.financial_journals j ON j.id=c.financial_journal_id
   WHERE o.customer_user_id=p_customer AND o.payment_method='cash_on_delivery'
     AND o.id=ANY(p_orders);
END $fn$;
ALTER FUNCTION public.customer_cod_evidence_v1(uuid,uuid[],bigint,bigint,bytea)
  OWNER TO abashyaka_payment_evidence_owner;
REVOKE ALL ON FUNCTION public.customer_cod_evidence_v1(uuid,uuid[],bigint,bigint,bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.customer_cod_evidence_v1(uuid,uuid[],bigint,bigint,bytea) TO abashyaka_api;
DO $verify$
BEGIN
  IF pg_catalog.pg_has_role('abashyaka_api','abashyaka_payment_evidence_owner','MEMBER')
     OR pg_catalog.has_table_privilege('abashyaka_api','payment_evidence_private.signing_key','SELECT')
     OR EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname='abashyaka_payment_evidence_owner'
                AND (rolcanlogin OR rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls)) THEN
    RAISE EXCEPTION 'unsafe payment evidence privileges';
  END IF;
END $verify$;
COMMIT;
```

**Review caveats:** The verifier secret and API signer do not yet exist. PostgreSQL `bytea` equality is not established here as constant-time; a timing-resistant verifier or explicit risk acceptance is required before adoption. A signing key retained by the API increases secret-management scope. Pgcrypto schema ownership and trusted `public.hmac` resolution must be verified; the candidate only checks the extension schema and API CREATE access, not every possible role able to replace that function. The migration executor must be authorized to create roles, transfer ownership and grant the listed columns; PUBLIC or inherited rights can defeat least privilege unless checked comprehensively. The candidate does not verify balanced journal postings, nor does it resolve UPI refunds or same-order financial reconciliation; it provides collection evidence only. It has not been executed, syntax-checked against PostgreSQL or load-tested. Use of `txid_current()` and expiry across clock skew, transaction poolers and serialization requires proof. A safe constant-time MAC check and approved signer/key provisioning are prerequisites, not implementation details to assume away.

## Negative and isolated acceptance plan

Restore a verified synthetic QA archive only into a new internal-only isolated database, or use the already approved 001–107 QA replay on a fresh isolated cluster; never restore to staging. Apply an independently approved candidate only there. Create a real restricted login inheriting `abashyaka_api`, connect with that login (not PostgreSQL superuser), and use approved synthetic identities and policies. An admin may prepare isolated fixtures; acceptance calls and privilege assertions must execute as the restricted login.

1. Assert direct SELECT of protected COD/delivery evidence and key table fails; owner is NOLOGIN/NOSUPERUSER/NOBYPASSRLS and not inherited by API; no new INSERT/UPDATE/DELETE/TRUNCATE privileges exist. Inspect PUBLIC and unrelated roles' schema/function access and role memberships, including inherited grants and column privileges; unrelated callers cannot execute the function. Verify RLS/forced-RLS catalog state and effective policies in this target.
2. Use the real API authentication and transaction-bound signer. Verify owner-authorized single and 50-order batches, empty/51/duplicate/null IDs, foreign customer/tenant and mixed-owner batches, missing order, altered ID array/customer/expiry/transaction, expired/future/tampered proof, missing key, cross-transaction replay and pooled-connection reuse. Invalid batches fail closed and leak neither row existence nor financial values. Review timing and error uniformity.
3. Exercise real COD due, verified handover, missing/invalid delivery proof, incorrect amount/currency, mismatched collection/job/assignment, duplicate collection and cancelled order. Only an order-linked valid collection may map to `cash_collected`; missing/inconsistent evidence is pending/review. Verify aggregate remittances and their dispute/replay cannot change customer status, and payment summary cannot bypass merchant eligibility.
4. Independently run UPI pending, verified capture, reconciliation and refund regressions without changing UPI semantics. Confirm all seven live financial gates are off. Confirm no direct SQL payment status or financial record fabrication and no real money. Run customer ownership/tenant and response-schema tests plus representative list-query bounds/performance tests.
5. Complete same-order UPI/COD service lifecycle, balanced linked journals, Rider-level cash/remittance reconciliation, exact invoice snapshots and owner/cross-account/anonymous private PDF tests. Follow the founder-assisted browser and role-emulator checklist in `STABILIZATION_AND_CUTOVER_PLAN.md`. Preserve QA evidence and logs without proofs, keys, OTPs or personal data.

## Rollback and work preservation

Before an approved implementation, record the exact pre-change grants, function/schema absence, roles and deployment version. For isolated rollback, disable the API signer and return to the existing pending fallback first; in a separately approved maintenance transaction revoke function execution, drop this exact function and private schema, revoke the exact grants introduced by the migration, and drop the dedicated role only after verifying it owns no other objects and has no dependencies. Never blindly revoke privileges that predated the migration or drop an existing/shared role. Securely decommission the key only under the approved credential lifecycle; rollback does not alter financial rows or migration history. A forward-only rollback migration and tested backup/restore procedure are required before any shared deployment.

The existing payment-summary source/OpenAPI/mobile/web changes remain uncommitted for review. The user's removed reference files were not restored or staged. `Customer_Experience/` and `LocalServices/` remain present in `D:\grepmind-near`; that workspace was not modified. No migration 108 was created or applied. Founder review must resolve the trusted-signer approach and caveats before implementation.
