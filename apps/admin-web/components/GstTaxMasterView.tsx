'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { api } from '@/lib/api';
import { Calculator, CheckCircle2, FileSpreadsheet, RefreshCw, ShieldCheck } from 'lucide-react';

type TaxRule = {
  id: string;
  rule_name: string;
  scope_type: string;
  category_slug: string;
  hsn_sac_code: string;
  gst_rate_bps: number;
  cess_bps: number;
  is_tax_inclusive: boolean;
  is_exempt: boolean;
  is_section_9_5: boolean;
  tcs_applicable: boolean;
  liability_owner: string;
  state_code: string;
  status: string;
  ca_reference: string;
};

type HSNSACRow = {
  id: string;
  code: string;
  code_type: string;
  description: string;
  default_gst_bps: number;
  cess_bps: number;
  is_exempt: boolean;
  status: string;
  ca_reference: string;
};

type SimResult = {
  taxable_value_minor: number;
  cgst_minor: number;
  sgst_minor: number;
  igst_minor: number;
  cess_minor: number;
  total_tax_minor: number;
  grand_total_minor: number;
  liability_owner: string;
  tcs_applicable: boolean;
  document_type_hint: string;
  warnings?: string[];
};

type AdminProductTaxRow = {
  id: string;
  business_id: string;
  merchant_name: string;
  category_slug: string;
  name: string;
  price: number;
  gst_rate_bps: number;
  hsn_sac_code: string;
  is_tax_inclusive: boolean;
};

const paise = (minor: number) => `₹${(minor / 100).toFixed(2)}`;

export function GstTaxMasterView() {
  const [tab, setTab] = useState<'rules' | 'hsn' | 'products' | 'section95' | 'simulator'>('rules');
  const [rules, setRules] = useState<TaxRule[]>([]);
  const [hsnRows, setHsnRows] = useState<HSNSACRow[]>([]);
  const [productRows, setProductRows] = useState<AdminProductTaxRow[]>([]);
  const [productQuery, setProductQuery] = useState('');
  const [productDrafts, setProductDrafts] = useState<Record<string, { hsn: string; bps: number; incl: boolean }>>({});
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // Draft Tax Rule state
  const [ruleName, setRuleName] = useState('');
  const [scopeType, setScopeType] = useState('category');
  const [categorySlug, setCategorySlug] = useState('grocery');
  const [scopeRecordID, setScopeRecordID] = useState('');
  const [hsnCode, setHsnCode] = useState('');
  const [gstBps, setGstBps] = useState(500);
  const [gstOptions, setGstOptions] = useState<number[]>([]);
  useEffect(() => {
    const abort = new AbortController();
    fetch('/api/v1/platform/gst-rate-options', { signal: abort.signal })
      .then((response) => response.ok ? response.json() : null)
      .then((body) => { if (body) setGstOptions(body.data); }).catch(() => {});
    return () => abort.abort();
  }, []);
  const [isInclusive, setIsInclusive] = useState(true);
  const [isSection95, setIsSection95] = useState(false);
  const [caRef, setCaRef] = useState('');
  const [ruleHsnFilter, setRuleHsnFilter] = useState('');
  const [hsnRegistryFilter, setHsnRegistryFilter] = useState('');

  // Draft HSN/SAC state
  const [newCode, setNewCode] = useState('');
  const [newCodeType, setNewCodeType] = useState('HSN');
  const [newDesc, setNewDesc] = useState('');
  const [newHsnBps, setNewHsnBps] = useState(500);

  // Simulator state
  const [simAmount, setSimAmount] = useState(10500);
  const [simBps, setSimBps] = useState(500);
  const [simInclusive, setSimInclusive] = useState(true);
  const [simClass, setSimClass] = useState('regular_gst');
  const [simSection95, setSimSection95] = useState(false);
  const [simSupplierState, setSimSupplierState] = useState('21');
  const [simRecipientState, setSimRecipientState] = useState('21');
  const [simResult, setSimResult] = useState<SimResult | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [rRes, hRes, pRes] = await Promise.all([
        api.get<{ data: TaxRule[] }>('/admin/finance/tax-master/rules'),
        api.get<{ data: HSNSACRow[] }>('/admin/finance/tax-master/hsn-sac'),
        api.get<{ data: AdminProductTaxRow[] }>('/admin/products', {
          params: productQuery.trim() ? { q: productQuery.trim() } : {},
        }),
      ]);
      setRules(rRes.data.data ?? []);
      setHsnRows(hRes.data.data ?? []);
      const prods = pRes.data.data ?? [];
      setProductRows(prods);
      const nextDrafts: Record<string, { hsn: string; bps: number; incl: boolean }> = {};
      for (const p of prods) {
        nextDrafts[p.id] = {
          hsn: p.hsn_sac_code || '',
          bps: p.gst_rate_bps ?? 0,
          incl: p.is_tax_inclusive ?? true,
        };
      }
      setProductDrafts(nextDrafts);
    } catch {
      setError('Could not load GST Tax Master records. Ensure finance read permissions are active.');
    } finally {
      setLoading(false);
    }
  }, [productQuery]);

  useEffect(() => {
    queueMicrotask(() => { void load(); });
  }, [load]);

  async function submitRule(e: React.FormEvent) {
    e.preventDefault();
    setNotice('');
    setError('');
    try {
      await api.post('/admin/finance/tax-master/rules', {
        rule_name: ruleName,
        scope_type: scopeType,
        category_slug: scopeType === 'category' ? categorySlug : '',
        product_id: scopeType === 'product' ? scopeRecordID.trim() : '',
        service_id: scopeType === 'service' ? scopeRecordID.trim() : '',
        hsn_sac_code: hsnCode,
        gst_rate_bps: Number(gstBps),
        is_tax_inclusive: isInclusive,
        is_section_9_5: isSection95,
        tcs_applicable: !isSection95,
        tds_applicable: true,
        liability_owner: isSection95 ? 'platform_eco' : 'merchant',
        state_code: '21',
        ca_reference: caRef,
      });
      setRuleName('');
      setNotice('Draft tax rule submitted for maker-checker approval.');
      await load();
    } catch (err: any) {
      setError(err?.response?.data?.error?.message ?? 'Failed to create tax rule.');
    }
  }

  async function decideRule(id: string, decision: 'approved' | 'rejected') {
    setNotice('');
    setError('');
    try {
      await api.post(`/admin/finance/tax-master/rules/${id}/decision`, { decision, reason: 'Admin review' });
      setNotice(`Tax rule ${decision}.`);
      await load();
    } catch (err: any) {
      setError(err?.response?.data?.error?.message ?? 'Failed to update tax rule.');
    }
  }

  async function submitHSN(e: React.FormEvent) {
    e.preventDefault();
    setNotice('');
    setError('');
    try {
      await api.post('/admin/finance/tax-master/hsn-sac', {
        code: newCode,
        code_type: newCodeType,
        description: newDesc,
        default_gst_bps: Number(newHsnBps),
        ca_reference: caRef,
      });
      setNewCode('');
      setNewDesc('');
      setNotice('HSN/SAC entry submitted for approval.');
      await load();
    } catch (err: any) {
      setError(err?.response?.data?.error?.message ?? 'Failed to create HSN/SAC entry.');
    }
  }

  async function runSimulator(e: React.FormEvent) {
    e.preventDefault();
    setError('');
    try {
      const res = await api.post<{ data: SimResult }>('/admin/finance/tax-master/simulate', {
        amount_minor: Number(simAmount),
        gst_rate_bps: Number(simBps),
        is_tax_inclusive: simInclusive,
        is_section_9_5: simSection95,
        merchant_classification: simClass,
        is_restaurant: simSection95,
        supplier_state_code: simSupplierState,
        recipient_state_code: simRecipientState,
      });
      setSimResult(res.data.data);
    } catch (err: any) {
      setError(err?.response?.data?.error?.message ?? 'Tax simulation failed.');
    }
  }

  const visibleRules = tab === 'section95' ? rules.filter((r) => r.is_section_9_5) : rules;

  return (
    <div className="space-y-6">
      <datalist id="tax-master-gst-rates">
        {gstOptions.map((rate) => <option key={rate} value={rate} label={`${rate / 100}%`} />)}
      </datalist>
      <div className="rounded-2xl border border-[#D7E6E4] bg-white p-6 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <p className="text-xs font-bold uppercase tracking-wider text-[#0F766E]">Finance &amp; Taxation · Stage 1</p>
            <h2 className="mt-1 text-2xl font-bold text-[#172033]">GST Tax Master</h2>
            <p className="mt-1 text-sm text-[#475467]">
              Centralized HSN/SAC registry, maker-checker GST rules, Section 9(5) ECO liability, and dry-run tax simulator.
            </p>
          </div>
          <button
            type="button"
            onClick={() => void load()}
            disabled={loading}
            className="inline-flex min-h-11 items-center gap-2 rounded-xl border border-[#D0D5DD] bg-white px-4 text-sm font-semibold text-[#123D36] hover:bg-[#F7F8FA]"
          >
            <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} /> Refresh
          </button>
        </div>

        <div className="mt-5 flex flex-wrap gap-2 border-t border-[#E4E7EC] pt-4">
          {[
            { id: 'rules', label: 'GST Rates & Rules', icon: FileSpreadsheet },
            { id: 'hsn', label: 'HSN / SAC Master', icon: ShieldCheck },
            { id: 'products', label: 'Product GST & HSN', icon: Calculator },
            { id: 'section95', label: 'Section 9(5) & Liability', icon: CheckCircle2 },
            { id: 'simulator', label: 'Dry-Run Simulator', icon: Calculator },
          ].map((item) => {
            const Icon = item.icon;
            const active = tab === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => setTab(item.id as typeof tab)}
                className={`inline-flex min-h-10 items-center gap-2 rounded-xl px-4 text-sm font-semibold transition ${
                  active ? 'bg-[#00545B] text-white' : 'bg-[#F2F4F7] text-[#344054] hover:bg-[#E4E7EC]'
                }`}
              >
                <Icon className="h-4 w-4" />
                {item.label}
              </button>
            );
          })}
        </div>
      </div>

      {error && <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-800">{error}</div>}
      {notice && <div className="rounded-xl border border-teal-200 bg-teal-50 p-4 text-sm text-teal-900">{notice}</div>}

      {(tab === 'rules' || tab === 'section95') && (
        <div className="grid gap-6 lg:grid-cols-3">
          <form onSubmit={submitRule} className="space-y-4 rounded-2xl border border-[#E4E7EC] bg-white p-5">
            <h3 className="text-base font-bold text-[#172033]">Propose Draft Tax Rule</h3>
            <input
              required
              value={ruleName}
              onChange={(e) => setRuleName(e.target.value)}
              placeholder="Rule name (e.g. Packaged Grocery 5%)"
              className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm"
            />
            <div className="grid grid-cols-2 gap-3">
              <select value={scopeType} onChange={(e) => { setScopeType(e.target.value); setScopeRecordID(''); }} className="rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm">
                <option value="category">Category</option>
                <option value="global">Global</option>
                <option value="product">Product</option>
                <option value="service">Service</option>
              </select>
              {scopeType === 'category' && <input
                value={categorySlug}
                onChange={(e) => setCategorySlug(e.target.value)}
                placeholder="Category slug"
                className="rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm"
              />}
              {(scopeType === 'product' || scopeType === 'service') && <input
                aria-label={scopeType === 'product' ? 'Product ID' : 'Service ID'}
                required value={scopeRecordID} onChange={(e) => setScopeRecordID(e.target.value)}
                placeholder={scopeType === 'product' ? 'Product UUID' : 'Service UUID'}
                className="rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm"
              />}
            </div>
            <div className="grid grid-cols-2 gap-3">
              <input
                value={hsnCode}
                onChange={(e) => setHsnCode(e.target.value)}
                placeholder="HSN/SAC (4-8 digits)"
                className="rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm"
              />
              <input
                type="number"
                min={0}
                max={4000}
                list="tax-master-gst-rates"
                value={gstBps}
                onChange={(e) => setGstBps(Number(e.target.value))}
                placeholder="GST bps (500 = 5%)"
                className="rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm"
              />
            </div>
            <input
              value={caRef}
              onChange={(e) => setCaRef(e.target.value)}
              placeholder="CA approval reference"
              className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm"
            />
            <label className="flex items-center gap-2 text-sm text-[#344054]">
              <input type="checkbox" checked={isInclusive} onChange={(e) => setIsInclusive(e.target.checked)} />
              Tax-inclusive pricing
            </label>
            <label className="flex items-center gap-2 text-sm text-[#344054]">
              <input type="checkbox" checked={isSection95} onChange={(e) => setIsSection95(e.target.checked)} />
              Section 9(5) ECO Restaurant Liability
            </label>
            <button type="submit" className="w-full min-h-11 rounded-xl bg-[#00545B] px-4 text-sm font-semibold text-white hover:bg-[#123D36]">
              Submit Draft Rule
            </button>
          </form>

          <div className="lg:col-span-2 rounded-2xl border border-[#E4E7EC] bg-white p-5 overflow-x-auto">
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <h3 className="text-base font-bold text-[#172033]">Configured Rules ({visibleRules.filter((r) => !ruleHsnFilter.trim() || (r.hsn_sac_code ?? '').toLowerCase().includes(ruleHsnFilter.trim().toLowerCase()) || r.rule_name.toLowerCase().includes(ruleHsnFilter.trim().toLowerCase())).length})</h3>
              <input
                value={ruleHsnFilter}
                onChange={(e) => setRuleHsnFilter(e.target.value)}
                placeholder="Filter by HSN / SAC or rule…"
                className="rounded-xl border border-[#D0D5DD] px-3 py-1.5 text-xs"
              />
            </div>
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[#E4E7EC] text-xs uppercase text-[#667085]">
                <tr>
                  <th className="py-2 pr-3">Rule</th>
                  <th className="py-2 pr-3">Scope</th>
                  <th className="py-2 pr-3">HSN/SAC</th>
                  <th className="py-2 pr-3">Rate</th>
                  <th className="py-2 pr-3">Liability</th>
                  <th className="py-2 pr-3">Status</th>
                  <th className="py-2">Action</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F2F4F7]">
                {visibleRules
                  .filter((r) => !ruleHsnFilter.trim() || (r.hsn_sac_code ?? '').toLowerCase().includes(ruleHsnFilter.trim().toLowerCase()) || r.rule_name.toLowerCase().includes(ruleHsnFilter.trim().toLowerCase()))
                  .map((r) => (
                  <tr key={r.id}>
                    <td className="py-2.5 pr-3 font-medium text-[#172033]">{r.rule_name}</td>
                    <td className="py-2.5 pr-3 text-[#475467]">{r.scope_type}{r.category_slug ? `:${r.category_slug}` : ''}</td>
                    <td className="py-2.5 pr-3 font-mono text-xs text-[#344054]">{r.hsn_sac_code || '—'}</td>
                    <td className="py-2.5 pr-3">{(r.gst_rate_bps / 100).toFixed(2)}%</td>
                    <td className="py-2.5 pr-3">{r.is_section_9_5 ? 'ECO 9(5)' : r.liability_owner}</td>
                    <td className="py-2.5 pr-3">
                      <span className="rounded-full bg-[#F2F4F7] px-2.5 py-0.5 text-xs font-semibold text-[#344054]">{r.status}</span>
                    </td>
                    <td className="py-2.5">
                      {(r.status === 'draft' || r.status === 'pending_approval') && (
                        <div className="flex gap-2">
                          <button type="button" onClick={() => void decideRule(r.id, 'approved')} className="text-xs font-semibold text-[#0F766E] hover:underline">Approve</button>
                          <button type="button" onClick={() => void decideRule(r.id, 'rejected')} className="text-xs font-semibold text-rose-700 hover:underline">Reject</button>
                        </div>
                      )}
                    </td>
                  </tr>
                ))}
                {visibleRules.length === 0 && (
                  <tr><td colSpan={6} className="py-6 text-center text-[#667085]">No tax rules recorded yet.</td></tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {tab === 'hsn' && (
        <div className="grid gap-6 lg:grid-cols-3">
          <form onSubmit={submitHSN} className="space-y-4 rounded-2xl border border-[#E4E7EC] bg-white p-5">
            <h3 className="text-base font-bold text-[#172033]">Add HSN / SAC Code</h3>
            <div className="grid grid-cols-2 gap-3">
              <input required value={newCode} onChange={(e) => setNewCode(e.target.value)} placeholder="Code (e.g. 1006)" className="rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm" />
              <select value={newCodeType} onChange={(e) => setNewCodeType(e.target.value)} className="rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm">
                <option value="HSN">HSN</option>
                <option value="SAC">SAC</option>
              </select>
            </div>
            <input required value={newDesc} onChange={(e) => setNewDesc(e.target.value)} placeholder="Description" className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm" />
            <input type="number" min={0} max={4000} value={newHsnBps} onChange={(e) => setNewHsnBps(Number(e.target.value))} placeholder="Default GST bps" className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm" />
            <button type="submit" className="w-full min-h-11 rounded-xl bg-[#00545B] px-4 text-sm font-semibold text-white hover:bg-[#123D36]">
              Submit HSN/SAC
            </button>
          </form>

          <div className="lg:col-span-2 rounded-2xl border border-[#E4E7EC] bg-white p-5 overflow-x-auto">
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <h3 className="text-base font-bold text-[#172033]">HSN / SAC Registry ({hsnRows.filter((h) => !hsnRegistryFilter.trim() || h.code.toLowerCase().includes(hsnRegistryFilter.trim().toLowerCase()) || h.description.toLowerCase().includes(hsnRegistryFilter.trim().toLowerCase())).length})</h3>
              <input
                value={hsnRegistryFilter}
                onChange={(e) => setHsnRegistryFilter(e.target.value)}
                placeholder="Filter by HSN / SAC code or description…"
                className="rounded-xl border border-[#D0D5DD] px-3 py-1.5 text-xs"
              />
            </div>
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[#E4E7EC] text-xs uppercase text-[#667085]">
                <tr>
                  <th className="py-2 pr-3">Code</th>
                  <th className="py-2 pr-3">Type</th>
                  <th className="py-2 pr-3">Description</th>
                  <th className="py-2 pr-3">Default GST</th>
                  <th className="py-2">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F2F4F7]">
                {hsnRows
                  .filter((h) => !hsnRegistryFilter.trim() || h.code.toLowerCase().includes(hsnRegistryFilter.trim().toLowerCase()) || h.description.toLowerCase().includes(hsnRegistryFilter.trim().toLowerCase()))
                  .map((h) => (
                  <tr key={h.id}>
                    <td className="py-2.5 pr-3 font-mono font-semibold text-[#172033]">{h.code}</td>
                    <td className="py-2.5 pr-3">{h.code_type}</td>
                    <td className="py-2.5 pr-3 text-[#475467]">{h.description}</td>
                    <td className="py-2.5 pr-3">{(h.default_gst_bps / 100).toFixed(2)}%</td>
                    <td className="py-2.5"><span className="rounded-full bg-[#F2F4F7] px-2.5 py-0.5 text-xs font-semibold">{h.status}</span></td>
                  </tr>
                ))}
                {hsnRows.length === 0 && (
                  <tr><td colSpan={5} className="py-6 text-center text-[#667085]">No HSN/SAC entries recorded yet.</td></tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* Inline editor for merchant product GST rates, HSN/SAC codes, and tax-inclusive flags */}
      {tab === 'products' && (
        <div className="rounded-2xl border border-[#E4E7EC] bg-white p-5 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h3 className="text-base font-bold text-[#172033]">Merchant Products GST &amp; HSN/SAC ({productRows.length})</h3>
            <div className="flex gap-2">
              <input
                value={productQuery}
                onChange={(e) => setProductQuery(e.target.value)}
                placeholder="Search product, merchant, or HSN…"
                className="rounded-xl border border-[#D0D5DD] px-3 py-1.5 text-sm"
              />
              <button
                type="button"
                onClick={() => void load()}
                className="rounded-xl bg-[#00545B] px-3 py-1.5 text-xs font-semibold text-white hover:bg-[#123D36]"
              >
                Search
              </button>
            </div>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[#E4E7EC] text-xs uppercase text-[#667085]">
                <tr>
                  <th className="py-2 pr-3">Product</th>
                  <th className="py-2 pr-3">Merchant</th>
                  <th className="py-2 pr-3">Price</th>
                  <th className="py-2 pr-3">HSN / SAC</th>
                  <th className="py-2 pr-3">GST (bps)</th>
                  <th className="py-2 pr-3">Inclusive</th>
                  <th className="py-2">Action</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F2F4F7]">
                {productRows.map((p) => {
                  const d = productDrafts[p.id] ?? { hsn: p.hsn_sac_code || '', bps: p.gst_rate_bps ?? 0, incl: p.is_tax_inclusive };
                  return (
                    <tr key={p.id}>
                      <td className="py-2 pr-3 font-medium text-[#172033]">{p.name}</td>
                      <td className="py-2 pr-3 text-xs text-[#475467]">{p.merchant_name}</td>
                      <td className="py-2 pr-3 text-xs">₹{p.price.toFixed(2)}</td>
                      <td className="py-2 pr-3">
                        <input
                          value={d.hsn}
                          onChange={(e) => setProductDrafts((prev) => ({ ...prev, [p.id]: { ...d, hsn: e.target.value } }))}
                          placeholder="e.g. 996331"
                          className="w-28 rounded-lg border border-[#D0D5DD] px-2 py-1 font-mono text-xs"
                        />
                      </td>
                      <td className="py-2 pr-3">
                        <input
                          type="number"
                          min={0}
                          max={4000}
                          list="tax-master-gst-rates"
                          value={d.bps}
                          onChange={(e) => setProductDrafts((prev) => ({ ...prev, [p.id]: { ...d, bps: Number(e.target.value) } }))}
                          className="w-24 rounded-lg border border-[#D0D5DD] px-2 py-1 text-xs"
                        />
                      </td>
                      <td className="py-2 pr-3">
                        <input
                          type="checkbox"
                          checked={d.incl}
                          onChange={(e) => setProductDrafts((prev) => ({ ...prev, [p.id]: { ...d, incl: e.target.checked } }))}
                        />
                      </td>
                      <td className="py-2">
                        <button
                          type="button"
                          onClick={async () => {
                            setError('');
                            setNotice('');
                            try {
                              await api.post(`/admin/products/${p.id}/tax`, {
                                hsn_sac_code: d.hsn.trim() || '996331',
                                gst_rate_bps: d.bps,
                                is_tax_inclusive: d.incl,
                              });
                              setNotice(`Updated GST & HSN/SAC for ${p.name}.`);
                              await load();
                            } catch {
                              setError(`Failed to update GST & HSN/SAC for ${p.name}.`);
                            }
                          }}
                          className="rounded-lg bg-[#00545B] px-3 py-1 text-xs font-semibold text-white hover:bg-[#123D36]"
                        >
                          Save
                        </button>
                      </td>
                    </tr>
                  );
                })}
                {productRows.length === 0 && (
                  <tr><td colSpan={7} className="py-6 text-center text-[#667085]">No products match the current search.</td></tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {tab === 'simulator' && (
        <div className="grid gap-6 lg:grid-cols-2">
          <form onSubmit={runSimulator} className="space-y-4 rounded-2xl border border-[#E4E7EC] bg-white p-5">
            <h3 className="text-base font-bold text-[#172033]">Dry-Run Tax Calculation Simulator (Integer Paise)</h3>
            <div className="grid grid-cols-2 gap-3">
              <label className="text-xs font-semibold text-[#475467]">
                Amount (paise)
                <input type="number" min={0} value={simAmount} onChange={(e) => setSimAmount(Number(e.target.value))} className="mt-1 w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm" />
              </label>
              <label className="text-xs font-semibold text-[#475467]">
                GST Rate (bps)
                <input list="tax-master-gst-rates" type="number" min={0} value={simBps} onChange={(e) => setSimBps(Number(e.target.value))} className="mt-1 w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm" />
              </label>
            </div>
            <div className="grid grid-cols-3 gap-3">
              <label className="text-xs font-semibold text-[#475467]">
                Merchant Class
                <select value={simClass} onChange={(e) => setSimClass(e.target.value)} className="mt-1 w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm">
                  <option value="regular_gst">Regular GST</option>
                  <option value="composition">Composition</option>
                  <option value="unregistered_eligible">Unregistered Eligible</option>
                  <option value="exempt">Exempt</option>
                </select>
              </label>
              <label className="text-xs font-semibold text-[#475467]">
                Supplier State
                <input value={simSupplierState} onChange={(e) => setSimSupplierState(e.target.value)} className="mt-1 w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm" />
              </label>
              <label className="text-xs font-semibold text-[#475467]">
                Recipient State
                <input value={simRecipientState} onChange={(e) => setSimRecipientState(e.target.value)} className="mt-1 w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm" />
              </label>
            </div>
            <div className="flex flex-wrap gap-4">
              <label className="flex items-center gap-2 text-sm text-[#344054]">
                <input type="checkbox" checked={simInclusive} onChange={(e) => setSimInclusive(e.target.checked)} /> Tax-inclusive
              </label>
              <label className="flex items-center gap-2 text-sm text-[#344054]">
                <input type="checkbox" checked={simSection95} onChange={(e) => setSimSection95(e.target.checked)} /> Section 9(5) Restaurant
              </label>
            </div>
            <button type="submit" className="w-full min-h-11 rounded-xl bg-[#00545B] px-4 text-sm font-semibold text-white hover:bg-[#123D36]">
              Simulate Breakdown
            </button>
          </form>

          <div className="rounded-2xl border border-[#E4E7EC] bg-white p-5">
            <h3 className="mb-3 text-base font-bold text-[#172033]">Simulated Output</h3>
            {simResult ? (
              <dl className="space-y-2 text-sm">
                <div className="flex justify-between"><dt className="text-[#667085]">Taxable Value</dt><dd className="font-semibold">{paise(simResult.taxable_value_minor)}</dd></div>
                <div className="flex justify-between"><dt className="text-[#667085]">CGST</dt><dd className="font-semibold">{paise(simResult.cgst_minor)}</dd></div>
                <div className="flex justify-between"><dt className="text-[#667085]">SGST</dt><dd className="font-semibold">{paise(simResult.sgst_minor)}</dd></div>
                <div className="flex justify-between"><dt className="text-[#667085]">IGST</dt><dd className="font-semibold">{paise(simResult.igst_minor)}</dd></div>
                <div className="flex justify-between border-t border-[#E4E7EC] pt-2"><dt className="font-bold">Grand Total</dt><dd className="font-bold text-[#00545B]">{paise(simResult.grand_total_minor)}</dd></div>
                <div className="flex justify-between pt-2"><dt className="text-[#667085]">Liability Owner</dt><dd className="font-semibold">{simResult.liability_owner}</dd></div>
                <div className="flex justify-between"><dt className="text-[#667085]">TCS Applicable</dt><dd className="font-semibold">{simResult.tcs_applicable ? 'Yes' : 'No'}</dd></div>
                <div className="flex justify-between"><dt className="text-[#667085]">Document Type</dt><dd className="font-mono text-xs">{simResult.document_type_hint}</dd></div>
                {simResult.warnings?.map((w, idx) => (
                  <p key={idx} className="mt-2 rounded-lg bg-amber-50 p-2.5 text-xs text-amber-900">{w}</p>
                ))}
              </dl>
            ) : (
              <p className="text-sm text-[#667085]">Run a dry-run simulation to inspect integer-paise CGST/SGST/IGST splits and ECO liability.</p>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
