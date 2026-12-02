'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { api } from '@/lib/api';
import { Download, RefreshCw } from 'lucide-react';

const paise = (m: number) => `₹${(Number(m || 0) / 100).toFixed(2)}`;
type ReportScope = 'non_synthetic' | 'synthetic_only' | 'combined';

export function AccountingReportsView() {
  const [scope, setScope] = useState<ReportScope>('non_synthetic');
  const [summary, setSummary] = useState<Record<string, number>>({});
  const [trialBalance, setTrialBalance] = useState<any[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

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

  async function downloadCSV(type: 'gst_summary' | 'tcs_register' | 'tds_register') {
    try {
      const res = await api.get(`/admin/finance/ca-reports/export.csv?type=${type}&scope=${scope}`, { responseType: 'blob' });
      const url = window.URL.createObjectURL(new Blob([res.data], { type: 'text/csv' }));
      const a = document.createElement('a');
      a.href = url;
      a.download = `abashyaka-${type}-${scope}.csv`;
      a.click();
      window.URL.revokeObjectURL(url);
    } catch {
      setError('CSV export failed.');
    }
  }

  async function downloadXLSX() {
    try {
      const res = await api.get(`/admin/finance/ca-reports/export.xlsx?type=gst_summary&scope=${scope}`, { responseType: 'blob' });
      const url = window.URL.createObjectURL(new Blob([res.data], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }));
      const a = document.createElement('a');
      a.href = url;
      a.download = `abashyaka-gst_summary-${scope}.xlsx`;
      a.click();
      window.URL.revokeObjectURL(url);
    } catch {
      setError('XLSX export failed.');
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
            value={scope}
            onChange={(e) => setScope(e.target.value as ReportScope)}
            className="min-h-10 rounded-xl border border-[#D0D5DD] bg-white px-3 text-xs font-semibold text-[#123D36]"
          >
            <option value="non_synthetic">Non-synthetic (Default)</option>
            <option value="synthetic_only">Synthetic only (QA)</option>
            <option value="combined">Combined (Diagnostic)</option>
          </select>
          <button type="button" onClick={() => void downloadCSV('gst_summary')} className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-[#00545B] px-3.5 text-xs font-semibold text-white"><Download className="h-3.5 w-3.5" /> GST CSV</button>
          <button type="button" onClick={() => void downloadXLSX()} className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-[#123D36] px-3.5 text-xs font-semibold text-white"><Download className="h-3.5 w-3.5" /> XLSX</button>
          <button type="button" onClick={() => void downloadCSV('tcs_register')} className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-[#D0D5DD] bg-white px-3.5 text-xs font-semibold text-[#123D36]"><Download className="h-3.5 w-3.5" /> TCS CSV</button>
          <button type="button" onClick={() => void downloadCSV('tds_register')} className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-[#D0D5DD] bg-white px-3.5 text-xs font-semibold text-[#123D36]"><Download className="h-3.5 w-3.5" /> TDS CSV</button>
          <button type="button" onClick={() => void load()} disabled={loading} className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-[#D0D5DD] bg-white px-3.5 text-xs font-semibold text-[#123D36]">
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /> Refresh
          </button>
        </div>
      </div>

      {scope !== 'non_synthetic' && (
        <div className="rounded-xl border border-amber-300 bg-amber-50 px-4 py-3 text-xs font-bold uppercase tracking-wide text-amber-900">
          TEST DATA — NOT FOR STATUTORY FILING
        </div>
      )}

      {error && <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-800">{error}</div>}

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {[
          { label: 'GMV (Issued Docs)', val: summary.gmv_minor },
          { label: 'Merchant GST Collected', val: summary.merchant_gst_collected_minor },
          { label: 'Platform / 9(5) Output GST', val: summary.platform_output_gst_minor },
          { label: 'Credit Notes', val: summary.credit_notes_minor },
          { label: 'GST TCS Net', val: summary.gst_tcs_minor },
          { label: 'Income-tax TDS Net', val: summary.income_tax_tds_minor },
          { label: 'Merchant Payables', val: summary.merchant_payable_minor },
          { label: 'Commission Revenue', val: summary.commission_revenue_minor },
        ].map((card) => (
          <div key={card.label} className="rounded-2xl border border-[#E4E7EC] bg-white p-4">
            <div className="text-xs font-semibold text-[#667085]">{card.label}</div>
            <div className="mt-1 text-xl font-bold text-[#172033]">{paise(card.val ?? 0)}</div>
          </div>
        ))}
      </div>

      <div className="rounded-2xl border border-[#E4E7EC] bg-white p-5 overflow-x-auto">
        <h3 className="mb-3 text-base font-bold text-[#172033]">General Ledger Trial Balance ({trialBalance.length} accounts)</h3>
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
      </div>
    </div>
  );
}
