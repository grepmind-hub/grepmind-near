'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { api } from '@/lib/api';
import { RefreshCw } from 'lucide-react';

export function WithholdingsTcsTdsView() {
  const [tab, setTab] = useState<'tcs' | 'tds'>('tcs');
  const [tcsData, setTcsData] = useState<{ rules: any[]; entries: any[] }>({ rules: [], entries: [] });
  const [tdsData, setTdsData] = useState<{ rules: any[]; entries: any[] }>({ rules: [], entries: [] });
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [tcsRes, tdsRes] = await Promise.all([
        api.get<{ data: { rules: any[]; entries: any[] } }>('/admin/finance/gst-tcs'),
        api.get<{ data: { rules: any[]; entries: any[] } }>('/admin/finance/income-tax-tds'),
      ]);
      setTcsData(tcsRes.data.data ?? { rules: [], entries: [] });
      setTdsData(tdsRes.data.data ?? { rules: [], entries: [] });
    } catch {
      setError('Could not load GST TCS / Income-tax TDS registers.');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    queueMicrotask(() => { void load(); });
  }, [load]);

  const active = tab === 'tcs' ? tcsData : tdsData;

  return (
    <div className="space-y-6">
      <div className="rounded-2xl border border-[#D7E6E4] bg-white p-6 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <p className="text-xs font-bold uppercase tracking-wider text-[#0F766E]">Finance &amp; Taxation · Stage 3</p>
            <h2 className="mt-1 text-2xl font-bold text-[#172033]">TCS &amp; TDS Withholdings</h2>
            <p className="mt-1 text-sm text-[#475467]">
              Separate effective-dated GST Section 52 TCS and Income-tax Section 393/194-O TDS registers.
            </p>
          </div>
          <button type="button" onClick={() => void load()} disabled={loading} className="inline-flex min-h-11 items-center gap-2 rounded-xl border border-[#D0D5DD] bg-white px-4 text-sm font-semibold text-[#123D36]">
            <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} /> Refresh
          </button>
        </div>
        <div className="mt-4 flex gap-2 border-t border-[#E4E7EC] pt-4">
          <button type="button" onClick={() => setTab('tcs')} className={`min-h-10 rounded-xl px-4 text-sm font-semibold ${tab === 'tcs' ? 'bg-[#00545B] text-white' : 'bg-[#F2F4F7] text-[#344054]'}`}>GST TCS (Section 52)</button>
          <button type="button" onClick={() => setTab('tds')} className={`min-h-10 rounded-xl px-4 text-sm font-semibold ${tab === 'tds' ? 'bg-[#00545B] text-white' : 'bg-[#F2F4F7] text-[#344054]'}`}>Income-tax TDS</button>
        </div>
      </div>

      {error && <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-800">{error}</div>}

      <div className="rounded-2xl border border-[#E4E7EC] bg-white p-5">
        <h3 className="mb-3 text-base font-bold text-[#172033]">Configured Rules ({active.rules.length}) &amp; Ledger Entries ({active.entries.length})</h3>
        <p className="text-sm text-[#667085]">
          {active.rules.length === 0 ? 'No CA-approved withholding rules configured yet.' : `${active.rules.length} rules and ${active.entries.length} entries loaded.`}
        </p>
      </div>
    </div>
  );
}
