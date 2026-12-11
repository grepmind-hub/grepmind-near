# Isolated QA replay for migration 091

`../replay_migrations_091_qa.py` is an **isolated QA-only** replay tool for the pinned 001–107 baseline. It does not apply migrations to an existing development or production database and does not alter the historical 091 file. The policy enrollment in the original 091 is not reproduced; any synthetic policy must be separately provisioned with an approval reference.

The tool verifies the inventory and SHA-256 of every numbered migration, the historical 091 and its replacement before connecting. It rejects additional, missing or modified migrations. It accepts only the pinned PostGIS image in a specifically named and labeled, unprivileged, tmpfs-backed container with no binds, published ports or external networks. The database must be named `m091_replay_qa`, use a separate strong password, and contain no prior application or replay state. The cluster must contain no other non-template application databases or custom roles.

One PostgreSQL session holds an advisory lock for the entire replay. A private QA audit schema records the original and replacement hashes in the **same transaction** as the replacement guard. A separate `complete` receipt is recorded after migration 107. If replay fails, inspect the disposable database and create a new isolated cluster; do not rerun against partial state or treat the presence of the 091 receipt alone as completion. Do not silently mark 091 applied elsewhere.

For a dedicated QA container, create a new internal Docker network and a mode-0600 temporary environment file outside the repository containing `POSTGRES_DB=m091_replay_qa`, `POSTGRES_USER=postgres`, and a unique `POSTGRES_PASSWORD` of at least 32 characters. Do not reuse shared or production credentials. Start the **locally available** image `sha256:598aed6d6c562b21e071701e6f8ac3092eece7ae332418347025f9e38bcb351f` with:

- A unique container name beginning `abashyaka-m091-replay-`.
- Label `abashyaka.qa.purpose=migration091-replay`.
- The internal network and a tmpfs at `/var/lib/postgresql/data`.
- The temporary environment file, no host port, bind mount, named volume, extra capability or privileged mode.

Once PostgreSQL initialization is complete, from WSL run:

```bash
python3 scripts/qa/replay_migrations_091_qa.py --container abashyaka-m091-replay-<your-qa-name>
python3 -B -m unittest discover -s scripts/qa -p 'test_replay_migrations_091_qa.py' -v
```

Review receipts with a read-only query against the QA container's `abashyaka_qa_replay_audit.receipts`; expect versions `091` and `complete`. The runner deliberately stops if migration 108 or any other inventory change is present; extending its pinned baseline requires separate review and validation.

The [repair plan and prior isolated acceptance](../../../docs/phases/workspace-migration/repair-091/REPAIR_091_PLAN_AND_VALIDATION.md) describe the candidate, current blockers and scope. An approved QA replay is not approval to cut over development or production.
