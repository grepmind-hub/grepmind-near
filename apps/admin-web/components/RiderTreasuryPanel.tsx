'use client';

import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { api } from '@/lib/api';

type Source = { id: string; label: string; bank_reference: string };
type Fund = { id: string; evidence_reference: string; amount_minor: number; verified_by: string | null;
  verified_minor: number; reserved_minor: number; executed_minor: number; available_minor: number };
type Reservation = { batch_id: string; fund_id: string; amount_minor: number; funding_status: string;
  release_requested_by: string | null; release_reason: string | null; settlement_status: string; transfer_id: string | null };
type RiderSummary = {
  rider_user_id: string;
  rider_name: string;
  unbatched_earnings_minor: number;
  unremitted_cod_minor: number;
  has_verified_beneficiary: boolean;
};
type Treasury = { sources: Source[]; funds: Fund[]; reservations: Reservation[];
  pending_batches: { id: string; net_payout_minor: number; status: string }[];
  rider_summaries?: RiderSummary[];
  can_configure: boolean; can_post: boolean };
const field = 'min-h-10 rounded-lg border px-2 text-sm';
const button = 'min-h-10 rounded-lg border px-3 text-sm font-semibold text-[#00545B] disabled:opacity-50';
const money = (minor: number) => `₹${(minor / 100).toFixed(2)}`;
const endpoint = '/admin/finance/rider-treasury';

export function RiderTreasuryPanel() {
  const [data, setData] = useState<Treasury | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [workflow, setWorkflow] = useState('');
  const load = useCallback(async () => {
    setError('');
    try {
      const response = await api.get<{ data: Treasury }>(endpoint);
      setData(response.data.data);
    } catch {
      setError('Treasury data is unavailable.');
    }
  }, []);
  useEffect(() => { queueMicrotask(() => void load()); }, [load]);

  async function submit(e: FormEvent<HTMLFormElement>, action: string, target?: string) {
    e.preventDefault();
    const form = e.currentTarget;
    const fields = new FormData(form);
    const amount = fields.get('amount_minor');
    setBusy(true);
    setError('');
    setWorkflow('');
    try {
      await api.post(`${endpoint}/${action}`, {
        target_id: target || fields.get('target_id') || undefined,
        reason: fields.get('reason'), reference: fields.get('reference'), amount_minor: amount ? Number(amount) : undefined,
      });
      form.reset();
      await load();
    } catch (err) {
      const response = (err as { response?: { data?: { error?: { message?: string } } } }).response;
      setError(response?.data?.error?.message || 'Could not complete the treasury operation.');
    } finally {
      setBusy(false);
    }
  }

  async function transition(path: string, reason: string, extra?: Record<string, string>) {
    setBusy(true); setError(''); setWorkflow('');
    try {
      const result = await api.post<{ data?: { transfer_id?: string } }>(`/admin/finance/${path}`, { reason, ...extra });
      setWorkflow(result.data?.data?.transfer_id ? `Transfer ${result.data.data.transfer_id} created.` : 'Settlement action recorded.');
    } catch (err) {
      const response = (err as { response?: { status?: number; data?: { error?: { message?: string } } } }).response;
      setError(response?.status === 504 ? 'Simulation requires reconciliation. Use Reconcile.' :
        response?.data?.error?.message || 'Settlement action failed.');
    } finally {
      setBusy(false);
    }
    try {
      const response = await api.get<{ data: Treasury }>(endpoint);
      setData(response.data.data);
    } catch {
      setError('Treasury data is unavailable.');
    }
  }

  const actionForm = (action: string, target: string, label: string) => (
    <form className="flex flex-wrap items-center gap-2" onSubmit={(e) => void submit(e, action, target)}>
      <input className={field} name="reason" aria-label={`${label} reason`} placeholder="Reason" required minLength={5} maxLength={100} />
      <button className={button} disabled={busy}>{label}</button>
    </form>
  );
  return (
    <section className="space-y-4 rounded-2xl border border-[#E4E7EC] bg-white p-5" aria-labelledby="rider-treasury">
      <div className="flex items-center justify-between gap-3">
        <h3 id="rider-treasury" className="font-bold">Rider treasury (Synthetic QA)</h3>
        <button type="button" className={button} disabled={busy} onClick={() => void load()}>Refresh</button>
      </div>
      {error && <p role="alert" className="text-sm text-rose-700">{error}</p>}
      {workflow && <p role="status" className="text-sm">{workflow}</p>}
      {!data && !error && <p role="status">Loading treasury…</p>}
      {data?.can_configure && <div className="grid gap-3 lg:grid-cols-2">
        <form className="grid gap-2" onSubmit={(e) => void submit(e, 'source')}>
          <label className="grid gap-1">Synthetic bank reference<input className={field} name="reference" required pattern="QA-BANK-[A-Za-z0-9_\-]{3,64}" placeholder="QA-BANK-reference" /></label>
          <label className="grid gap-1">Treasury source label<input className={field} name="reason" required minLength={5} maxLength={100} /></label>
          <button className={button} disabled={busy}>Register source</button>
        </form>
        <form className="grid gap-2" onSubmit={(e) => void submit(e, 'register')}>
          <label className="grid gap-1">Treasury source<select className={field} name="target_id" required defaultValue="">
            <option value="" disabled>Select source</option>
            {data.sources.map((s) => <option key={s.id} value={s.id}>{s.label} · {s.bank_reference}</option>)}
          </select></label>
          <label className="grid gap-1">Synthetic funding evidence<input className={field} name="reference" required pattern="QA-FUND-[A-Za-z0-9_\-]{3,64}" placeholder="QA-FUND-reference" /></label>
          <label className="grid gap-1">Amount in paise<input className={field} name="amount_minor" required type="number" min={1} max={1000000000000} /></label>
          <label className="grid gap-1">Registration reason<input className={field} name="reason" required minLength={5} maxLength={100} /></label>
          <button className={button} disabled={busy || data.sources.length === 0}>Register funding</button>
        </form>
      </div>}
      {data && <div className="space-y-3">
        <h4 className="font-semibold">Treasury sources</h4>
        {data.sources.length === 0 && <p className="text-sm">No treasury sources.</p>}
        {data.sources.map((source) => <p key={source.id} className="text-sm">{source.label} · {source.bank_reference}</p>)}
        <h4 className="font-semibold">Funding evidence</h4>
        {data.funds.length === 0 && <p className="text-sm">No funding records.</p>}
        {data.funds.map((fund) => <div key={fund.id} className="space-y-2 rounded-lg border p-3 text-sm">
          <p className="font-medium">{fund.evidence_reference} · {fund.verified_by ? 'Verified' : 'Pending verification'} · {money(fund.amount_minor)}</p>
          <p>Verified {money(fund.verified_minor)} · Available {money(fund.available_minor)} · Reserved {money(fund.reserved_minor)} · Executed {money(fund.executed_minor)}</p>
          {data.can_configure && !fund.verified_by && actionForm('verify', fund.id, 'Verify funding')}
        </div>)}
        <h4 className="font-semibold">Rider settlement readiness &amp; COD cash isolation</h4>
        <div className="overflow-x-auto rounded-lg border">
          <table className="w-full text-left text-xs">
            <thead className="border-b bg-slate-50 text-[#667085]">
              <tr>
                <th className="p-2">Rider</th>
                <th className="p-2">Unbatched earnings</th>
                <th className="p-2">Unremitted COD</th>
                <th className="p-2">Verified bank</th>
                <th className="p-2">Action</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {(data.rider_summaries ?? []).map((rs) => {
                const blockedByCod = rs.unremitted_cod_minor > 0;
                const canCreate = data.can_post && !blockedByCod && rs.unbatched_earnings_minor > 0 && rs.has_verified_beneficiary;
                return (
                  <tr key={rs.rider_user_id}>
                    <td className="p-2 font-medium">{rs.rider_name}</td>
                    <td className="p-2">{money(rs.unbatched_earnings_minor)}</td>
                    <td className={`p-2 font-semibold ${blockedByCod ? 'text-rose-700' : 'text-emerald-700'}`}>
                      {money(rs.unremitted_cod_minor)}
                      {blockedByCod && <span className="block text-[10px] font-normal">Remittance required before settlement</span>}
                    </td>
                    <td className="p-2">{rs.has_verified_beneficiary ? 'Verified' : 'Pending / missing'}</td>
                    <td className="p-2 flex flex-wrap gap-1.5">
                      <button
                        type="button"
                        disabled={busy || !canCreate}
                        onClick={() => void transition(
                          `riders/${rs.rider_user_id}/settlement-batches`,
                          'Create rider settlement batch from Admin treasury',
                          {
                            period_start: new Date(Date.now() - 30 * 86400000).toISOString().slice(0, 10),
                            period_end: new Date().toISOString().slice(0, 10),
                          },
                        )}
                        className={button}
                      >
                        Create batch
                      </button>
                      {data.can_post && (
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => void transition(`riders/${rs.rider_user_id}/reprice-unpriced`, 'Retroactively price unpriced rider deliveries')}
                          className={button}
                        >
                          Reprice unpriced
                        </button>
                      )}
                    </td>
                  </tr>
                );
              })}
              {(data.rider_summaries ?? []).length === 0 && (
                <tr><td colSpan={5} className="p-3 text-center text-[#667085]">No approved riders found.</td></tr>
              )}
            </tbody>
          </table>
        </div>
        <h4 className="font-semibold">Reservations and release history</h4>
        {data.can_post && data.pending_batches.map((batch) => <div key={batch.id} className="rounded-lg border p-3 text-sm">
          <p className="break-all">{batch.id} · {money(batch.net_payout_minor)} · {batch.status}</p>
          <form className="mt-2 flex flex-wrap gap-2" onSubmit={(event) => {
            event.preventDefault();
            void transition(`rider-settlements/${batch.id}/approve`, String(new FormData(event.currentTarget).get('reason')));
          }}>
            <input className={field} name="reason" aria-label="Settlement approval reason" placeholder="Reason" required minLength={5} maxLength={100} />
            <button className={button} disabled={busy}>Approve and reserve</button>
          </form>
        </div>)}
        {data.reservations.length === 0 && <p className="text-sm">No reservations.</p>}
        {data.reservations.map((r, i) => <div key={`${r.batch_id}:${r.fund_id}`} className="space-y-2 rounded-lg border p-3 text-sm">
          <p className="break-all font-medium">{r.batch_id}</p>
          <p>{money(r.amount_minor)} · {r.funding_status} · Settlement {r.settlement_status}</p>
          {r.release_reason && <p>Release reason · {r.release_reason}</p>}
          {data.can_post && r.transfer_id && r.settlement_status === 'succeeded' &&
            data.reservations.findIndex((entry) => entry.batch_id === r.batch_id) === i &&
            <button type="button" className={button} disabled={busy}
              onClick={() => void transition(`payout-transfers/${r.transfer_id}/reconcile`, 'Reconcile simulated treasury settlement')}>Reconcile</button>}
          {data.can_post && r.funding_status === 'reserved' && r.settlement_status === 'approved' &&
            data.reservations.findIndex((entry) => entry.batch_id === r.batch_id) === i &&
            <div className="flex flex-wrap gap-2">
              {!r.transfer_id ? <>
                {actionForm(r.release_requested_by ? 'approve-release' : 'request-release', r.batch_id, r.release_requested_by ? 'Approve release' : 'Request release')}
                {!r.release_requested_by && <button type="button" className={button} disabled={busy}
                  onClick={() => void transition(`rider-settlements/${r.batch_id}/payout-transfer`, 'Create synthetic treasury transfer')}>Create transfer</button>}
              </> : [['approve', 'Approve transfer'], ['execute', 'Simulate'], ['reconcile', 'Reconcile']].map(([action, label]) =>
                <button key={action} type="button" className={button} disabled={busy}
                  onClick={() => void transition(`payout-transfers/${r.transfer_id}/${action}`, 'Independent synthetic treasury settlement')}>{label}</button>)}
            </div>}
        </div>)}
      </div>}
    </section>
  );
}
