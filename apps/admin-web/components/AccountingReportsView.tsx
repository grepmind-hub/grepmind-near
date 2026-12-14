'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { api } from '@/lib/api';
import { Download, RefreshCw } from 'lucide-react';

const paise = (m: number) => `₹${(Number(m || 0) / 100).toFixed(2)}`;
type ReportScope = 'non_synthetic' | 'synthetic_only' | 'combined';
type ReportPage = { title: string; headers: string[]; rows: string[][]; total: number; page: number; page_size: number };
const registers = [
  ['gst_summary', 'GST summary'], ['gstr1_hsn_summary', 'GSTR-1 Table 12 (HSN summary)'],
  ['tcs_register', 'GST TCS'], ['tds_register', 'Income-tax TDS'],
  ['invoice_register', 'Invoices and credit notes'], ['chart_of_accounts', 'Chart of accounts'],
  ['trial_balance', 'Trial balance', 'combined'], ['journal_register', 'Journal register', 'combined'],
  ['general_ledger', 'General ledger', 'combined'], ['recognized_income_expense', 'Recognized income and expenses', 'combined'],
  ['statutory_ledger', 'Statutory ledger movements', 'combined'], ['payment_attempts', 'Payment attempts'],
  ['refunds', 'Refund reconciliation', 'qa'], ['accounting_exceptions', 'Accounting exceptions', 'qa'],
  ['cod_obligations', 'COD obligations and posted receipts', 'qa'],
  ['cod_remittance_attribution', 'COD remittance attribution', 'qa'], ['cod_settlement_funding', 'COD settlement funding', 'qa'],
  ['merchant_payables', 'Merchant payables'], ['merchant_settlements', 'Merchant settlement history', 'qa'],
  ['rider_treasury', 'Rider treasury balances', 'qa'], ['rider_treasury_history', 'Rider treasury history', 'qa'],
  ['order_contribution', 'Recorded order contribution'], ['category_contribution', 'Recorded category contribution'],
  ['cod_cash_movements', 'COD rider cash movements', 'qa'],
  ['rider_settlements', 'Rider treasury settlements', 'qa'], ['merchant_recovery_offsets', 'Merchant recovery offsets', 'qa'],
  ['reconciliation_balances', 'Reconciliation balances', 'combined'],
  ['statutory_reconciliation', 'Statutory register-to-ledger reconciliation', 'combined'],
];
const registerFilters: Record<string, readonly string[]> = {
  payment_attempts: ['reference_code', 'payment_method'],
  refunds: ['reference_code'],
  accounting_exceptions: ['reference_code'],
  cod_settlement_funding: ['reference_code', 'rider_user_id', 'settlement_status'],
  cod_cash_movements: ['rider_user_id'],
  rider_settlements: ['rider_user_id', 'settlement_status'],
  rider_treasury_history: ['rider_user_id', 'settlement_status'],
  merchant_payables: ['reference_code', 'payment_method'],
  merchant_settlements: ['settlement_status'],
  order_contribution: ['reference_code', 'category', 'payment_method'],
  category_contribution: ['category', 'payment_method'],
};

export function AccountingReportsView() {
  const [scope, setScope] = useState<ReportScope>('non_synthetic');
  const [summary, setSummary] = useState<Record<string, number>>({});
  const [trialBalance, setTrialBalance] = useState<any[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [register, setRegister] = useState('gst_summary');
  const [financialYear, setFinancialYear] = useState('');
  const [dateFrom, setDateFrom] = useState('');
  const [dateTo, setDateTo] = useState('');
  const [exporting, setExporting] = useState(false);
  const [preview, setPreview] = useState<ReportPage | null>(null);
  const [previewLoading, setPreviewLoading] = useState(false);
  const [business, setBusiness] = useState('');
  const [filter, setFilter] = useState('');
  const [search, setSearch] = useState('');
  const currentOnly = ['chart_of_accounts', 'rider_treasury', 'accounting_exceptions'].includes(register);
  const supportsBusiness = !['chart_of_accounts', 'trial_balance', 'journal_register', 'general_ledger', 'recognized_income_expense', 'statutory_ledger', 'rider_treasury', 'rider_treasury_history', 'cod_cash_movements', 'rider_settlements', 'reconciliation_balances', 'statutory_reconciliation'].includes(register);

  function reportParams() {
    const params = new URLSearchParams({ type: register, scope });
    if (!currentOnly && financialYear.trim()) params.set('financial_year', financialYear.trim());
    if (!currentOnly && dateFrom) params.set('date_from', dateFrom);
    if (!currentOnly && dateTo) params.set('date_to', dateTo);
    if (supportsBusiness && business.trim()) params.set('business_id', business.trim());
    if (registerFilters[register]?.includes(filter) && search.trim()) params.set(filter, search.trim());
    return params;
  }

  async function loadPreview(page = 1) {
    setError('');
    setPreviewLoading(true);
    setPreview(null);
    const params = reportParams();
    params.set('page', String(page));
    try {
      const res = await api.get<{ data: ReportPage }>(`/admin/finance/ca-reports/rows?${params}`);
      setPreview(res.data.data);
    } catch {
      setError('Report unavailable. Verify the scope, dates and business filter.');
    } finally {
      setPreviewLoading(false);
    }
  }

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.get<{ data: { summary: Record<string, number>; trial_balance: any[] } }>(`/admin/finance/ca-reports/summary?scope=${scope}`);
      setSummary(res.data.data?.summary ?? {});
      setTrialBalance(res.data.data?.trial_balance ?? []);
    } catch {
      setError('Could not load CA accounting summary.');
    } finally {
      setLoading(false);
    }
  }, [scope]);

  useEffect(() => {
    queueMicrotask(() => { void load(); });
  }, [load]);

  async function downloadRegister(format: 'csv' | 'xlsx') {
    setError('');
    setExporting(true);
    const params = reportParams();
    try {
      const res = await api.get<Blob>(`/admin/finance/ca-reports/export.${format}?${params}`, { responseType: 'blob' });
      const url = window.URL.createObjectURL(res.data);
      const a = document.createElement('a');
      a.href = url;
      a.download = `abashyaka-${register}-${scope}${scope === 'non_synthetic' ? '' : '-TEST-DATA-NOT-FOR-STATUTORY-FILING'}.${format}`;
      a.click();
      window.URL.revokeObjectURL(url);
    } catch {
      setError('Could not export this register. Check the financial year and date range, or narrow the report period.');
    } finally {
      setExporting(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="rounded-2xl border border-[#D7E6E4] bg-white p-6 shadow-xs flex flex-wrap items-center justify-between gap-4">
        <div>
          <p className="text-xs font-bold uppercase tracking-wider text-[#0F766E]">Finance &amp; Taxation · Stage 3</p>
          <h2 className="mt-1 text-2xl font-bold text-[#172033]">Accounting &amp; CA Reports</h2>
          <p className="mt-1 text-sm text-[#475467]">Double-entry trial balance, GMV, GST/TCS/TDS summaries, and CA-compatible CSV exports.</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <select
            aria-label="Report scope"
            disabled={previewLoading}
            value={scope}
            onChange={(e) => {
              const next = e.target.value as ReportScope;
              const restriction = registers.find(([key]) => key === register)?.[2];
              if ((restriction === 'combined' && next !== 'combined') || (restriction === 'qa' && next === 'non_synthetic')) setRegister('gst_summary');
              setPreview(null);
              setScope(next);
            }}
            className="min-h-10 rounded-xl border border-[#D0D5DD] bg-white px-3 text-xs font-semibold text-[#123D36]"
          >
            <option value="non_synthetic">Non-synthetic (Default)</option>
            <option value="synthetic_only">Synthetic only (QA)</option>
            <option value="combined">Combined (Diagnostic)</option>
          </select>
          <button type="button" onClick={() => void load()} disabled={loading} className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-[#D0D5DD] bg-white px-3.5 text-xs font-semibold text-[#123D36]">
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /> Refresh
          </button>
        </div>
      </div>

      <fieldset className="rounded-2xl border border-[#D7E6E4] bg-white p-4" aria-busy={exporting || previewLoading} disabled={previewLoading}>
        <legend className="px-2 text-sm font-semibold text-[#172033]">View or export a register</legend>
        <div className="flex flex-wrap items-end gap-3 text-sm">
          <label className="grid gap-1">Register
            <select className="min-h-10 rounded-xl border border-[#D0D5DD] px-3" value={register} onChange={(e) => { setRegister(e.target.value); setPreview(null); setFilter(''); setSearch(''); }}>
              {registers.filter(([, , restriction]) => !restriction || (restriction === 'combined' ? scope === 'combined' : scope !== 'non_synthetic'))
                .map(([key, label]) => <option key={key} value={key}>{label}</option>)}
            </select>
          </label>
          {!currentOnly && <label className="grid gap-1">Financial year
            <input className="min-h-10 w-32 rounded-xl border border-[#D0D5DD] px-3" placeholder="YYYY-YY" maxLength={7} value={financialYear} onChange={(e) => { setFinancialYear(e.target.value); setPreview(null); }} />
          </label>}
          {supportsBusiness && <label className="grid gap-1">Business ID
            <input className="min-h-10 rounded-xl border border-[#D0D5DD] px-3" value={business} maxLength={36} onChange={(e) => { setBusiness(e.target.value); setPreview(null); }} />
          </label>}
          {registerFilters[register] && <>
            <label className="grid gap-1">Search by
              <select value={filter} onChange={(e) => { setFilter(e.target.value); setSearch(''); setPreview(null); }} className="min-h-10 rounded-xl border border-[#D0D5DD] px-3">
                <option value="">Choose a field</option>
                {registerFilters[register].map((key) => <option key={key} value={key}>{key.replaceAll('_', ' ')}</option>)}
              </select>
            </label>
            {filter && <label className="grid gap-1">Exact value
              <input value={search} maxLength={100} onChange={(e) => { setSearch(e.target.value); setPreview(null); }} className="min-h-10 rounded-xl border border-[#D0D5DD] px-3" />
            </label>}
          </>}
          <button type="button" onClick={() => void loadPreview()} className="min-h-10 rounded-xl border border-[#D0D5DD] px-3 font-semibold">View report</button>
          {!currentOnly && <><label className="grid gap-1">From
            <input className="min-h-10 rounded-xl border border-[#D0D5DD] px-3" type="date" value={dateFrom} max={dateTo || undefined} onChange={(e) => { setDateFrom(e.target.value); setPreview(null); }} />
          </label>
          <label className="grid gap-1">To
            <input className="min-h-10 rounded-xl border border-[#D0D5DD] px-3" type="date" value={dateTo} min={dateFrom || undefined} onChange={(e) => { setDateTo(e.target.value); setPreview(null); }} />
          </label></>}
          {(['csv', 'xlsx'] as const).map((format) => (
            <button key={format} type="button" disabled={exporting} onClick={() => void downloadRegister(format)} className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-[#00545B] px-3.5 text-xs font-semibold text-white disabled:opacity-60">
              <Download className="h-3.5 w-3.5" aria-hidden="true" /> {format.toUpperCase()}
            </button>
          ))}
        </div>
      </fieldset>

      {previewLoading && <p role="status">Loading report…</p>}
      {preview && <section className="rounded-2xl border border-[#D7E6E4] bg-white p-4">
        <h3 className="font-semibold">{preview.title} · {preview.total} records</h3>
        {preview.rows.length === 0 ? <p className="py-3 text-sm">No records match these filters.</p> : <div className="overflow-x-auto">
          <table className="w-full text-left text-sm"><thead><tr>{preview.headers.map((column) => <th scope="col" className="p-2" key={column}>{column.replaceAll('_', ' ')}</th>)}</tr></thead>
            <tbody>{preview.rows.map((row, i) => <tr key={i} className="border-t">{row.map((value, j) => <td key={j} className="p-2">{value || '—'}</td>)}</tr>)}</tbody>
          </table>
        </div>}
        <div className="mt-3 flex gap-4 text-sm">
          <button type="button" disabled={preview.page <= 1} onClick={() => void loadPreview(preview.page - 1)}>Previous</button>
          <span>Page {preview.page}</span>
          <button type="button" disabled={preview.page * preview.page_size >= preview.total} onClick={() => void loadPreview(preview.page + 1)}>Next</button>
        </div>
      </section>}

      {scope !== 'non_synthetic' && (
        <div className="rounded-xl border border-amber-300 bg-amber-50 px-4 py-3 text-xs font-bold uppercase tracking-wide text-amber-900">
          TEST DATA — NOT FOR STATUTORY FILING
        </div>
      )}

      {error && <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-800">{error}</div>}

      {scope !== 'non_synthetic' && summary.pending_fulfillment_accounting !== undefined && (
        <div className="rounded-xl border border-[#D7E6E4] bg-white px-4 py-3 text-sm text-[#475467]" role="status">
          Fulfillment accounting: {summary.pending_fulfillment_accounting} pending, {summary.merchant_posted_fulfillment_accounting ?? 0} awaiting allocation, {summary.failed_fulfillment_accounting} failed
        </div>
      )}
      {scope !== 'non_synthetic' && summary.verified_refunds_pending_accounting !== undefined && (
        <div className="rounded-xl border border-[#D7E6E4] bg-white px-4 py-3 text-sm text-[#475467]" role="status">
          Verified refunds awaiting accounting: {summary.verified_refunds_pending_accounting}
        </div>
      )}

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {[
          { label: 'GMV (Issued Docs)', val: summary.gmv_minor },
          { label: 'Merchant GST Collected', val: summary.merchant_gst_collected_minor },
          { label: 'Platform / 9(5) Output GST', val: summary.platform_output_gst_minor },
          { label: 'Credit Notes', val: summary.credit_notes_minor },
          { label: 'GST TCS Net', val: summary.gst_tcs_minor },
          { label: 'Income-tax TDS Net', val: summary.income_tax_tds_minor },
          { label: 'Merchant Payable Snapshots', val: summary.merchant_payable_minor },
          { label: 'Commission on Payable Snapshots', val: summary.commission_revenue_minor },
        ].map((card) => (
          <div key={card.label} className="rounded-2xl border border-[#E4E7EC] bg-white p-4">
            <div className="text-xs font-semibold text-[#667085]">{card.label}</div>
            <div className="mt-1 text-xl font-bold text-[#172033]">{card.val === undefined ? 'Unavailable' : paise(card.val)}</div>
          </div>
        ))}
      </div>

      {scope !== 'combined' && <p className="rounded-xl border border-[#E4E7EC] bg-white p-4 text-sm text-[#475467]">
        Posted ledger balances are unavailable for this scope. Historical journals lack authoritative scope attribution.
      </p>}
      {scope === 'combined' && !loading && !error && <div className="rounded-2xl border border-[#E4E7EC] bg-white p-5 overflow-x-auto">
        <h3 className="mb-3 text-base font-bold text-[#172033]">All-time trial balance across all data scopes ({trialBalance.length} accounts)</h3>
        <table className="w-full text-left text-sm">
          <thead className="border-b border-[#E4E7EC] text-xs uppercase text-[#667085]">
            <tr>
              <th className="py-2 pr-3">Account Code</th>
              <th className="py-2 pr-3">Class</th>
              <th className="py-2 pr-3">Debit</th>
              <th className="py-2">Credit</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#F2F4F7]">
            {trialBalance.map((row) => (
              <tr key={row.account_code}>
                <td className="py-2 pr-3 font-mono text-xs font-semibold">{row.account_code}</td>
                <td className="py-2 pr-3 text-[#475467]">{row.account_class}</td>
                <td className="py-2 pr-3">{paise(row.debit_minor)}</td>
                <td className="py-2">{paise(row.credit_minor)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>}
    </div>
  );
}
