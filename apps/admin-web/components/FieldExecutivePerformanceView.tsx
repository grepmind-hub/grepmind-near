'use client';

import { useEffect, useState } from 'react';
import { Download, Printer } from 'lucide-react';
import { api } from '@/lib/api';
import { exportAdminCsv } from '@/lib/admin-export';

type Executive = {
  id: string;
  executive_code: string;
  display_name: string;
  is_active: boolean;
  merchants_pending: number;
  merchants_approved: number;
  riders_pending: number;
  riders_approved: number;
};

const columns = ['Executive ID', 'Field Executive', 'Designation', 'Merchants pending', 'Merchants approved', 'Riders pending', 'Riders approved'];
const incentiveNote = 'No Field Executive commission or incentive records are available.';

function rowValues(row: Executive) {
  return [row.executive_code, row.display_name, row.is_active ? 'Active' : 'Revoked', row.merchants_pending, row.merchants_approved, row.riders_pending, row.riders_approved];
}

export function FieldExecutivePerformanceView({ initialExecutiveId = '' }: { initialExecutiveId?: string }) {
  const [executiveId, setExecutiveId] = useState(initialExecutiveId);
  const [draft, setDraft] = useState({ from: '', to: '' });
  const [range, setRange] = useState(draft);
  const [rows, setRows] = useState<Executive[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [printError, setPrintError] = useState(false);
  const visible = executiveId ? rows.filter((row) => row.id === executiveId) : rows;

  useEffect(() => {
    const controller = new AbortController();
    void api.get<{ data: Executive[] }>('/admin/field-executives/performance', { params: range, signal: controller.signal })
      .then(({ data }) => {
        if (!controller.signal.aborted) setRows(data.data);
      })
      .catch(() => {
        if (!controller.signal.aborted) setError('Unable to load Field Executive performance. Apply the date filter to retry.');
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [range]);

  return (
    <section className="field-performance space-y-5 text-slate-900">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold">Field Executive performance</h1>
          <p className="mt-1 text-sm text-slate-600">Current application statuses for Merchant and Rider records created during the selected dates (IST).</p>
        </div>
        <div className="field-performance-controls flex flex-wrap gap-2">
          <button type="button" disabled={loading || !!error || !visible.length} onClick={() => exportAdminCsv('field-executive-performance.csv', [...columns, 'From (IST)', 'To (IST)', 'Commission / incentive'], visible.map((row) => [...rowValues(row), range.from, range.to, 'Unavailable']))} className="inline-flex min-h-10 items-center gap-2 rounded-xl border bg-white px-3 text-sm font-semibold disabled:opacity-50"><Download size={16} /> Export CSV</button>
          <button type="button" disabled={loading || !!error || !visible.length} onClick={() => {
            setPrintError(false);
            try { window.print(); } catch { setPrintError(true); }
          }} className="inline-flex min-h-10 items-center gap-2 rounded-xl border bg-white px-3 text-sm font-semibold disabled:opacity-50"><Printer size={16} /> Print / Save PDF</button>
        </div>
      </header>
      <form className="field-performance-controls flex flex-wrap items-end gap-3 rounded-2xl border bg-white p-4 text-sm" onSubmit={(event) => {
        event.preventDefault();
        if (draft.from && draft.to && draft.from > draft.to) return;
        setError('');
        setLoading(true);
        setRange({ ...draft });
      }}>
        <label className="grid gap-1">From date<input type="date" value={draft.from} max={draft.to || undefined} onChange={(event) => setDraft({ ...draft, from: event.target.value })} className="min-h-10 rounded-lg border px-2" /></label>
        <label className="grid gap-1">To date<input type="date" value={draft.to} min={draft.from || undefined} onChange={(event) => setDraft({ ...draft, to: event.target.value })} className="min-h-10 rounded-lg border px-2" /></label>
        <label className="grid gap-1">Field Executive
          <select value={executiveId} onChange={(event) => setExecutiveId(event.target.value)} className="min-h-10 rounded-lg border px-2">
            <option value="">All executives</option>
            {executiveId && !rows.some((row) => row.id === executiveId) && <option value={executiveId}>Selected executive</option>}
            {rows.map((row) => <option key={row.id} value={row.id}>{row.executive_code} · {row.display_name}</option>)}
          </select>
        </label>
        <button className="min-h-10 rounded-lg bg-[#123D36] px-4 font-semibold text-white">Apply dates</button>
      </form>
      <p className="text-sm text-slate-600">{range.from || range.to ? `Application dates (IST) · ${range.from || 'Any start date'} to ${range.to || 'Any end date'}` : 'Application dates · All time'}</p>
      {printError && <p role="alert" className="field-performance-controls text-sm text-rose-700">The print dialog could not be opened.</p>}
      {loading ? <p role="status">Loading performance…</p> : error ? <p role="alert" className="text-sm text-rose-800">{error}</p> : visible.length === 0 ? <p>No Field Executives in this view.</p> : (
        <div className="overflow-x-auto rounded-2xl border bg-white">
          <table className="w-full text-left text-sm">
            <thead className="bg-slate-50"><tr>{columns.map((label) => <th key={label} scope="col" className="px-4 py-3">{label}</th>)}</tr></thead>
            <tbody className="divide-y">{visible.map((row) => <tr key={row.id}>{rowValues(row).map((value, index) => <td key={columns[index]} className="px-4 py-3">{value}</td>)}</tr>)}</tbody>
          </table>
        </div>
      )}
      <p className="text-sm text-slate-600">{incentiveNote}</p>
    </section>
  );
}
