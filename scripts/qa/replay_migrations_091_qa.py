#!/usr/bin/env python3
"""Replay the pinned 001–107 baseline into an explicitly isolated fresh QA DB."""
import argparse
import hashlib
import json
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
MIGRATIONS = ROOT / 'backend' / 'migrations'
SUPPORT = ROOT / 'scripts' / 'qa' / 'migration-replay-091'
BASELINE_HASH = '353398fcde99c5237443a7cfa9fd7ad588b65081c3099ab1b9df91ecb1712ec3'
ORIGINAL_HASH = 'c4f5f9efa734e4fb5752e49320dc9559409d8fed49a812ce9a7809d0052e9668'
CANDIDATE_HASH = 'bbfc2878931645966aa4aeb47d692661103f14974a332d71c29a0ba812528288'
IMAGE_ID = 'sha256:598aed6d6c562b21e071701e6f8ac3092eece7ae332418347025f9e38bcb351f'
DATABASE = 'm091_replay_qa'
LABEL = 'migration091-replay'

class Refusal(Exception):
    pass

def digest(data):
    return hashlib.sha256(data).hexdigest()

def load_inputs():
    manifest = (SUPPORT / 'replay_baseline_001_107.json').read_bytes()
    if digest(manifest) != BASELINE_HASH:
        raise Refusal('Pinned inventory checksum differs.')
    expected = json.loads(manifest)
    paths = sorted(MIGRATIONS.glob('[0-9][0-9][0-9]_*.sql'))
    if len(paths) != 107 or [int(p.name[:3]) for p in paths] != list(range(1, 108)):
        raise Refusal('Expected exactly one migration for each version 001–107.')
    if {p.name for p in paths} != set(expected):
        raise Refusal('Migration filenames differ from the pinned inventory.')
    files = []
    for path in paths:
        data = path.read_bytes()
        if digest(data) != expected[path.name]:
            raise Refusal('Migration checksum differs: ' + path.name)
        files.append((path.name, data.decode('utf-8')))
    original = next(data for name, data in files if name.startswith('091_'))
    candidate = (SUPPORT / '091_replay_candidate.sql').read_bytes()
    if digest(original.encode('utf-8')) != ORIGINAL_HASH or digest(candidate) != CANDIDATE_HASH:
        raise Refusal('Original or replacement 091 checksum differs.')
    return files, candidate.decode('utf-8')

def inspect_qa(container):
    if not re.fullmatch(r'abashyaka-m091-replay-[a-z0-9][a-z0-9-]{0,50}', container):
        raise Refusal('Container name is not reserved for this QA replay.')
    info = json.loads(subprocess.check_output(['docker', 'inspect', container], stderr=subprocess.DEVNULL))[0]
    cfg, host = info['Config'], info['HostConfig']
    env = dict(x.split('=', 1) for x in cfg.get('Env', []) if '=' in x)
    if cfg.get('Labels', {}).get('abashyaka.qa.purpose') != LABEL or info['Image'] != IMAGE_ID:
        raise Refusal('Container label or image is not the approved QA replay target.')
    if env.get('POSTGRES_DB') != DATABASE or env.get('POSTGRES_USER') != 'postgres' or len(env.get('POSTGRES_PASSWORD', '')) < 32 or env.get('POSTGRES_HOST_AUTH_METHOD', '').lower() == 'trust':
        raise Refusal('Container database identity or authentication is unsafe.')
    if ('/var/lib/postgresql/data' not in (host.get('Tmpfs') or {}) or info.get('Mounts') or host.get('PortBindings')
        or host.get('Privileged') or host.get('CapAdd') or host.get('Devices')
        or host.get('PidMode') == 'host' or host.get('IpcMode') == 'host' or host.get('NetworkMode') == 'host'):
        raise Refusal('Container storage, ports or privileges are not isolated.')
    networks = info.get('NetworkSettings', {}).get('Networks') or {}
    if not networks:
        raise Refusal('Container network could not be verified.')
    for details in networks.values():
        network_id = details.get('NetworkID', '')
        if not re.fullmatch(r'[0-9a-f]{64}', network_id):
            raise Refusal('Container network identity could not be verified.')
        net = json.loads(subprocess.check_output(['docker', 'network', 'inspect', network_id], stderr=subprocess.DEVNULL))[0]
        if not net.get('Internal'):
            raise Refusal('All attached networks must be internal.')
    if info['State']['Status'] != 'running':
        raise Refusal('QA container is not running.')
    container_id = info.get('Id', '')
    if not re.fullmatch(r'[0-9a-f]{64}', container_id):
        raise Refusal('Container identity could not be verified.')
    return container_id

PREFLIGHT = r"""
\set ON_ERROR_STOP on
BEGIN;
SELECT pg_advisory_lock(910091,107);
DO $qa_preflight$
BEGIN
  IF current_database() <> 'm091_replay_qa' THEN RAISE EXCEPTION 'unexpected database'; END IF;
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname <> 'postgres' AND rolname NOT LIKE 'pg\_%' ESCAPE '\') THEN RAISE EXCEPTION 'cluster is not fresh'; END IF;
  IF EXISTS (SELECT 1 FROM pg_database WHERE NOT datistemplate AND datname NOT IN ('postgres',current_database())) THEN RAISE EXCEPTION 'cluster is not fresh'; END IF;
  IF (SELECT count(*) FROM pg_extension WHERE extname IN ('plpgsql','postgis','postgis_topology')) <> 3
     OR EXISTS (SELECT 1 FROM pg_extension WHERE extname NOT IN ('plpgsql','postgis','postgis_topology')) THEN
    RAISE EXCEPTION 'database contains unexpected extensions'; END IF;
  IF EXISTS (SELECT 1 FROM pg_namespace WHERE nspname='abashyaka_qa_replay_audit') THEN RAISE EXCEPTION 'replay history already exists'; END IF;
  IF EXISTS (
    SELECT 1 FROM pg_namespace n WHERE n.nspname <> 'public' AND n.nspname <> 'information_schema'
      AND n.nspname NOT LIKE 'pg\_%' ESCAPE '\'
      AND NOT (n.nspname='topology' AND EXISTS (SELECT 1 FROM pg_extension e WHERE e.extname='postgis_topology' AND e.extnamespace=n.oid))
      AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid='pg_namespace'::regclass AND d.objid=n.oid AND d.deptype='e')
  ) THEN RAISE EXCEPTION 'database contains non-extension schemas'; END IF;
  IF EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
    WHERE n.nspname IN ('public','topology') AND c.relkind IN ('r','p','v','m','S','f')
      AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid='pg_class'::regclass AND d.objid=c.oid AND d.deptype='e')
  ) THEN RAISE EXCEPTION 'database contains non-extension relations'; END IF;
  IF EXISTS (
    SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
    WHERE n.nspname IN ('public','topology') AND NOT EXISTS
      (SELECT 1 FROM pg_depend d WHERE d.classid='pg_proc'::regclass AND d.objid=p.oid AND d.deptype='e')
  ) THEN RAISE EXCEPTION 'database contains non-extension routines'; END IF;
  IF EXISTS (
    SELECT 1 FROM pg_type t JOIN pg_namespace n ON n.oid=t.typnamespace
    WHERE n.nspname IN ('public','topology') AND t.typtype IN ('d','e','r','m') AND NOT EXISTS
      (SELECT 1 FROM pg_depend d WHERE d.classid='pg_type'::regclass AND d.objid=t.oid AND d.deptype='e')
  ) THEN RAISE EXCEPTION 'database contains non-extension types'; END IF;
  IF EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
    WHERE n.nspname IN ('public','topology') AND c.relkind='c' AND NOT EXISTS
      (SELECT 1 FROM pg_depend d WHERE d.classid='pg_type'::regclass AND d.objid=c.reltype AND d.deptype='e')
  ) THEN RAISE EXCEPTION 'database contains non-extension composite types'; END IF;
  IF EXISTS (
    SELECT 1 FROM pg_operator o JOIN pg_namespace n ON n.oid=o.oprnamespace
    WHERE n.nspname IN ('public','topology') AND NOT EXISTS
      (SELECT 1 FROM pg_depend d WHERE d.classid='pg_operator'::regclass AND d.objid=o.oid AND d.deptype='e')
  ) OR EXISTS (
    SELECT 1 FROM pg_collation c JOIN pg_namespace n ON n.oid=c.collnamespace
    WHERE n.nspname IN ('public','topology') AND NOT EXISTS
      (SELECT 1 FROM pg_depend d WHERE d.classid='pg_collation'::regclass AND d.objid=c.oid AND d.deptype='e')
  ) OR EXISTS (SELECT 1 FROM pg_event_trigger) OR EXISTS (SELECT 1 FROM pg_largeobject_metadata)
  THEN RAISE EXCEPTION 'database contains non-extension objects'; END IF;
END $qa_preflight$;
CREATE ROLE abashyaka_api NOLOGIN;
CREATE SCHEMA abashyaka_qa_replay_audit;
REVOKE ALL ON SCHEMA abashyaka_qa_replay_audit FROM PUBLIC;
CREATE TABLE abashyaka_qa_replay_audit.receipts (
  version text PRIMARY KEY, original_sha256 text NOT NULL, replay_sha256 text NOT NULL,
  applied_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
COMMIT;
"""
FASHION = "INSERT INTO categories(slug,name,sort_order) VALUES ('fashion','Fashion QA prerequisite',11) ON CONFLICT DO NOTHING;\n"
BUSINESS = """INSERT INTO users(id,phone_e164,display_name) VALUES ('8f3f0000-0000-4000-8000-000000000001','+919000000001','QA legacy migration owner') ON CONFLICT DO NOTHING;
INSERT INTO businesses(id,owner_user_id,name,slug,category_slug,address_text,locality,city,postal_code,location) VALUES ('cfb375d3-543b-4bb8-8f1d-11a10659661c','8f3f0000-0000-4000-8000-000000000001','QA legacy Spice Garden','qa-legacy-spice-garden','restaurant','Disposable migration bootstrap','QA locality','Bhubaneswar','751001',ST_SetSRID(ST_MakePoint(85.8,20.3)::geography,4326)) ON CONFLICT (id) DO NOTHING;\n"""

def build_script(files, candidate):
    suffix = '\nCOMMIT;\n'
    if not candidate.endswith(suffix) or not candidate.startswith('-- Isolated validation candidate only;'):
        raise Refusal('Replacement transaction shape differs.')
    receipt = ("\nINSERT INTO abashyaka_qa_replay_audit.receipts(version,original_sha256,replay_sha256) VALUES "
               "('091','" + ORIGINAL_HASH + "','" + CANDIDATE_HASH + "');\nCOMMIT;\n")
    parts = [PREFLIGHT]
    for name, sql in files:
        if name.startswith('005_'): parts.append(FASHION)
        if name.startswith('008_'): parts.append(BUSINESS)
        parts.append('\\echo Applying ' + name + '\n')
        parts.append(candidate[:-len(suffix)] + receipt if name.startswith('091_') else sql + '\n')
    parts.append("INSERT INTO abashyaka_qa_replay_audit.receipts(version,original_sha256,replay_sha256) VALUES ('complete','" + BASELINE_HASH + "','" + BASELINE_HASH + "');\n")
    parts.append('SELECT pg_advisory_unlock(910091,107);\n')
    return ''.join(parts)

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--container', required=True, help='Dedicated labeled tmpfs PostgreSQL QA container')
    args = parser.parse_args()
    try:
        files, candidate = load_inputs()
        container_id = inspect_qa(args.container)
        script = build_script(files, candidate)
        result = subprocess.run(['docker', 'exec', '-i', container_id, 'psql', '-X', '-q', '-v', 'ON_ERROR_STOP=1', '-U', 'postgres', '-d', DATABASE], input=script, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        if result.returncode:
            existing = ('cluster is not fresh', 'replay history already exists', 'database contains non-extension', 'database contains unexpected extensions')
            if any(message in result.stderr for message in existing):
                print('Replay refused: the QA database or cluster already contains state.', file=sys.stderr)
                return 2
            completed = re.findall(r'^Applying ([0-9]{3}_[A-Za-z0-9_]+\.sql)$', result.stdout, re.MULTILINE)
            phase = completed[-1] if completed else 'preflight'
            print('Replay failed at ' + phase + '; do not assume the disposable database is complete.', file=sys.stderr)
            print('PostgreSQL exit status:', result.returncode, file=sys.stderr)
            return 1
        print('PASS: pinned 001–107 QA replay completed; 091 and completion receipts recorded.')
        return 0
    except (Refusal, OSError, ValueError, KeyError, TypeError, AttributeError, subprocess.SubprocessError) as exc:
        print('Replay refused:', type(exc).__name__ + (': ' + str(exc) if isinstance(exc, Refusal) else ''), file=sys.stderr)
        return 2

if __name__ == '__main__':
    raise SystemExit(main())
