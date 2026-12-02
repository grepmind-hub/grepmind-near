'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { api } from '@/lib/api';
import { RefreshCw } from 'lucide-react';

type PolicyRow = {
  id: string;
  policy_name: string;
  policy_type: string;
  category_slug: string;
  flat_amount_minor: number;
  rate_bps: number;
  gst_rate_bps: number;
  status: string;
};

export function CommercialPoliciesView() {
  const [rows, setRows] = useState<PolicyRow[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const [name, setName] = useState('');
  const [policyType, setPolicyType] = useState('commission_category');
  const [categorySlug, setCategorySlug] = useState('grocery');
  const [flatMinor, setFlatMinor] = useState(0);
  const [rateBps, setRateBps] = useState(500);
  const [gstBps, setGstBps] = useState(1800);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.get<{ data: PolicyRow[] }>('/admin/finance/commercial-policies');
      setRows(res.data.data ?? []);
    } catch {
      setError('Could not load commercial policies.');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    queueMicrotask(() => { void load(); });
  }, [load]);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError('');
    setNotice('');
    try {
      await api.post('/admin/finance/commercial-policies', {
        policy_name: name,
        policy_type: policyType,
        category_slug: categorySlug,
        flat_amount_minor: Number(flatMinor),
        rate_bps: Number(rateBps),
        gst_rate_bps: Number(gstBps),
      });
      setName('');
      setNotice('Draft commercial policy submitted for maker-checker approval.');
      await load();
    } catch (err: any) {
      setError(err?.response?.data?.error?.message ?? 'Failed to create commercial policy.');
    }
  }

  async function decide(id: string, decision: 'approved' | 'rejected') {
    setError('');
    setNotice('');
    try {
      await api.post(`/admin/finance/commercial-policies/${id}/decision`, { decision, reason: `Admin ${decision}` });
      setNotice(`Policy ${decision}.`);
      await load();
    } catch (err: any) {
      setError(err?.response?.data?.error?.message ?? `Failed to ${decision} policy.`);
    }
  }

  return (
    <div className="space-y-6">
      <div className="rounded-2xl border border-[#D7E6E4] bg-white p-6 shadow-xs flex flex-wrap items-center justify-between gap-4">
        <div>
          <p className="text-xs font-bold uppercase tracking-wider text-[#0F766E]">Finance &amp; Taxation · Stage 3</p>
          <h2 className="mt-1 text-2xl font-bold text-[#172033]">Commercial Policies</h2>
          <p className="mt-1 text-sm text-[#475467]">
            Commissions, registration fees, subscriptions, delivery/platform/handling fees, and ad charges (integer paise &amp; bps).
          </p>
        </div>
        <button type="button" onClick={() => void load()} disabled={loading} className="inline-flex min-h-11 items-center gap-2 rounded-xl border border-[#D0D5DD] bg-white px-4 text-sm font-semibold text-[#123D36]">
          <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} /> Refresh
        </button>
      </div>

      {error && <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-800">{error}</div>}
      {notice && <div className="rounded-xl border border-teal-200 bg-teal-50 p-4 text-sm text-teal-900">{notice}</div>}

      <div className="grid gap-6 lg:grid-cols-3">
        <form onSubmit={submit} className="space-y-3 rounded-2xl border border-[#E4E7EC] bg-white p-5">
          <h3 className="text-base font-bold text-[#172033]">Propose Commercial Policy</h3>
          <input required value={name} onChange={(e) => setName(e.target.value)} placeholder="Policy name" className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm" />
          <select value={policyType} onChange={(e) => setPolicyType(e.target.value)} className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm">
            <option value="commission_category">Category Commission</option>
            <option value="commission_merchant_override">Merchant Commission Override</option>
            <option value="merchant_registration_fee">Registration Fee</option>
            <option value="subscription_monthly">Monthly Subscription</option>
            <option value="subscription_annual">Annual Subscription</option>
            <option value="delivery_pricing">Delivery Pricing</option>
            <option value="platform_fee">Platform Fee</option>
            <option value="handling_fee">Handling Fee</option>
            <option value="advertisement_fee">Advertisement Fee</option>
            <option value="featured_listing_fee">Featured Listing Fee</option>
          </select>
          <input value={categorySlug} onChange={(e) => setCategorySlug(e.target.value)} placeholder="Category slug (optional)" className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm" />
          <div className="grid grid-cols-3 gap-2">
            <input type="number" min={0} value={flatMinor} onChange={(e) => setFlatMinor(Number(e.target.value))} placeholder="Flat paise" className="rounded-xl border border-[#D0D5DD] px-2.5 py-2 text-sm" />
            <input type="number" min={0} value={rateBps} onChange={(e) => setRateBps(Number(e.target.value))} placeholder="Rate bps" className="rounded-xl border border-[#D0D5DD] px-2.5 py-2 text-sm" />
            <input type="number" min={0} value={gstBps} onChange={(e) => setGstBps(Number(e.target.value))} placeholder="GST bps" className="rounded-xl border border-[#D0D5DD] px-2.5 py-2 text-sm" />
          </div>
          <button type="submit" className="w-full min-h-11 rounded-xl bg-[#00545B] px-4 text-sm font-semibold text-white hover:bg-[#123D36]">Submit Draft Policy</button>
        </form>

        <div className="lg:col-span-2 rounded-2xl border border-[#E4E7EC] bg-white p-5 overflow-x-auto">
          <h3 className="mb-3 text-base font-bold text-[#172033]">Commercial Policies ({rows.length})</h3>
          <table className="w-full text-left text-sm">
            <thead className="border-b border-[#E4E7EC] text-xs uppercase text-[#667085]">
              <tr>
                <th className="py-2 pr-3">Policy</th>
                <th className="py-2 pr-3">Type</th>
                <th className="py-2 pr-3">Amount / Rate</th>
                <th className="py-2 pr-3">Status</th>
                <th className="py-2">Action</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F2F4F7]">
              {rows.map((r) => (
                <tr key={r.id}>
                  <td className="py-2.5 pr-3 font-medium text-[#172033]">{r.policy_name}</td>
                  <td className="py-2.5 pr-3 text-[#475467]">{r.policy_type}</td>
                  <td className="py-2.5 pr-3">₹{(r.flat_amount_minor / 100).toFixed(2)} + {(r.rate_bps / 100).toFixed(2)}%</td>
                  <td className="py-2.5 pr-3"><span className="rounded-full bg-[#F2F4F7] px-2.5 py-0.5 text-xs font-semibold">{r.status}</span></td>
                  <td className="py-2.5">
                    {(r.status === 'draft' || r.status === 'pending_approval') && (
                      <div className="flex gap-2">
                        <button type="button" onClick={() => void decide(r.id, 'approved')} className="text-xs font-semibold text-[#0F766E] hover:underline">Approve</button>
                        <button type="button" onClick={() => void decide(r.id, 'rejected')} className="text-xs font-semibold text-rose-700 hover:underline">Reject</button>
                      </div>
                    )}
                  </td>
                </tr>
              ))}
              {rows.length === 0 && <tr><td colSpan={5} className="py-6 text-center text-[#667085]">No commercial policies configured yet.</td></tr>}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
