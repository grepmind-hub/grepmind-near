'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { api } from '@/lib/api';
import { RefreshCw } from 'lucide-react';

export type ComplianceSection =
  | 'platform-legal'
  | 'gst-tcs'
  | 'fssai'
  | 'trademark-licences'
  | 'merchant-tax'
  | 'merchant-licences'
  | 'verification-queue'
  | 'monitoring';

const SECTION_META: Record<ComplianceSection, { title: string; subtitle: string }> = {
  'platform-legal': { title: 'Platform Legal Profile', subtitle: 'Versioned Abashyaka legal entity, PAN, TAN, and registered office.' },
  'gst-tcs': { title: 'GST & TCS Registration', subtitle: 'Regular GSTIN and e-commerce operator (ECO) TCS registrations.' },
  fssai: { title: 'FSSAI Management', subtitle: 'Central e-commerce food licence and premises-level FSSAI oversight.' },
  'trademark-licences': { title: 'Trademark & Licences', subtitle: 'Trademark certificates, trade licences, and incorporation records.' },
  'merchant-tax': { title: 'Merchant Tax Profiles', subtitle: 'Regular GST, Composition, Unregistered Eligible, and separate Restaurant classification.' },
  'merchant-licences': { title: 'Merchant Licence Registry', subtitle: 'Merchant FSSAI, trade, and category-specific compliance licences.' },
  'verification-queue': { title: 'Compliance Verification Queue', subtitle: 'Pending maker-checker approvals across registrations, tax profiles, and licences.' },
  monitoring: { title: 'Compliance Monitoring', subtitle: 'Expiry alerts (30-day window) and immutable compliance audit trail.' },
};

export function BusinessComplianceView({ section }: { section: ComplianceSection }) {
  const [rows, setRows] = useState<Record<string, any>[]>([]);
  const [auditRows, setAuditRows] = useState<Record<string, any>[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // Quick draft form for Platform Legal Profile
  const [legalName, setLegalName] = useState('');
  const [tradeName, setTradeName] = useState('');
  const [address, setAddress] = useState('');
  const [stateCode, setStateCode] = useState('21');

  const meta = SECTION_META[section];

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      if (section === 'platform-legal') {
        const res = await api.get<{ data: Record<string, any>[] }>('/admin/compliance/platform-legal-profiles');
        setRows(res.data.data ?? []);
      } else if (section === 'gst-tcs') {
        const res = await api.get<{ data: Record<string, any>[] }>('/admin/compliance/platform-registrations');
        setRows((res.data.data ?? []).filter((r) => r.registration_type === 'gst_regular' || r.registration_type === 'gst_tcs'));
      } else if (section === 'fssai') {
        const res = await api.get<{ data: Record<string, any>[] }>('/admin/compliance/licences');
        setRows((res.data.data ?? []).filter((r) => String(r.licence_type || '').startsWith('fssai')));
      } else if (section === 'trademark-licences') {
        const res = await api.get<{ data: Record<string, any>[] }>('/admin/compliance/platform-registrations');
        setRows((res.data.data ?? []).filter((r) => r.registration_type !== 'gst_regular' && r.registration_type !== 'gst_tcs'));
      } else if (section === 'merchant-tax') {
        const res = await api.get<{ data: Record<string, any>[] }>('/admin/compliance/merchant-tax-profiles');
        setRows(res.data.data ?? []);
      } else if (section === 'merchant-licences') {
        const res = await api.get<{ data: Record<string, any>[] }>('/admin/compliance/licences');
        setRows((res.data.data ?? []).filter((r) => r.owner_type === 'merchant'));
      } else if (section === 'verification-queue') {
        const [tp, lic] = await Promise.all([
          api.get<{ data: Record<string, any>[] }>('/admin/compliance/merchant-tax-profiles'),
          api.get<{ data: Record<string, any>[] }>('/admin/compliance/licences'),
        ]);
        const pendingTax = (tp.data.data ?? []).filter((r) => r.status === 'pending_verification').map((r) => ({ ...r, _kind: 'tax_profile' }));
        const pendingLic = (lic.data.data ?? []).filter((r) => r.status === 'pending_verification').map((r) => ({ ...r, _kind: 'licence' }));
        setRows([...pendingTax, ...pendingLic]);
      } else {
        const [exp, aud] = await Promise.all([
          api.get<{ data: Record<string, any>[] }>('/admin/compliance/licences?expiring_within_days=30'),
          api.get<{ data: Record<string, any>[] }>('/admin/compliance/audit-events'),
        ]);
        setRows(exp.data.data ?? []);
        setAuditRows(aud.data.data ?? []);
      }
    } catch {
      setError('Could not load compliance records.');
    } finally {
      setLoading(false);
    }
  }, [section]);

  useEffect(() => {
    queueMicrotask(() => { void load(); });
  }, [load]);

  async function createLegalProfile(e: React.FormEvent) {
    e.preventDefault();
    setNotice('');
    setError('');
    try {
      await api.post('/admin/compliance/platform-legal-profiles', {
        legal_name: legalName,
        trade_name: tradeName,
        entity_type: 'private_limited',
        registered_address: address,
        state_code: stateCode,
      });
      setLegalName('');
      setTradeName('');
      setAddress('');
      setNotice('Platform legal profile draft submitted for maker-checker approval.');
      await load();
    } catch (err: any) {
      setError(err?.response?.data?.error?.message ?? 'Failed to save platform legal profile.');
    }
  }

  async function decideRecord(row: Record<string, any>, decision: 'approved' | 'rejected') {
    setNotice('');
    setError('');
    try {
      let endpoint = '';
      if (section === 'platform-legal') {
        endpoint = `/admin/compliance/platform-legal-profiles/${row.id}/decision`;
      } else if (section === 'gst-tcs' || section === 'trademark-licences') {
        endpoint = `/admin/compliance/platform-registrations/${row.id}/decision`;
      } else if (section === 'merchant-tax' || row._kind === 'tax_profile') {
        endpoint = `/admin/compliance/merchant-tax-profiles/${row.id}/decision`;
      } else {
        endpoint = `/admin/compliance/licences/${row.id}/decision`;
      }
      await api.post(endpoint, { decision, reason: `Admin ${decision}` });
      setNotice(`Record ${decision}.`);
      await load();
    } catch (err: any) {
      setError(err?.response?.data?.error?.message ?? `Failed to mark record ${decision}.`);
    }
  }

  return (
    <div className="space-y-6">
      <div className="rounded-2xl border border-[#D7E6E4] bg-white p-6 shadow-xs flex flex-wrap items-center justify-between gap-4">
        <div>
          <p className="text-xs font-bold uppercase tracking-wider text-[#0F766E]">Business Compliance · Stage 1</p>
          <h2 className="mt-1 text-2xl font-bold text-[#172033]">{meta.title}</h2>
          <p className="mt-1 text-sm text-[#475467]">{meta.subtitle}</p>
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

      {error && <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-800">{error}</div>}
      {notice && <div className="rounded-xl border border-teal-200 bg-teal-50 p-4 text-sm text-teal-900">{notice}</div>}

      {section === 'platform-legal' && (
        <form onSubmit={createLegalProfile} className="grid gap-3 rounded-2xl border border-[#E4E7EC] bg-white p-5 md:grid-cols-4">
          <input required value={legalName} onChange={(e) => setLegalName(e.target.value)} placeholder="Legal entity name" className="rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm" />
          <input required value={tradeName} onChange={(e) => setTradeName(e.target.value)} placeholder="Trade name" className="rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm" />
          <input required value={address} onChange={(e) => setAddress(e.target.value)} placeholder="Registered address" className="rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm" />
          <div className="flex gap-2">
            <input required value={stateCode} onChange={(e) => setStateCode(e.target.value)} placeholder="State (21)" className="w-24 rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm" />
            <button type="submit" className="flex-1 min-h-11 rounded-xl bg-[#00545B] px-4 text-sm font-semibold text-white hover:bg-[#123D36]">Save Draft</button>
          </div>
        </form>
      )}

      <div className="rounded-2xl border border-[#E4E7EC] bg-white p-5 overflow-x-auto">
        <h3 className="mb-3 text-base font-bold text-[#172033]">Records ({rows.length})</h3>
        <table className="w-full text-left text-sm">
          <thead className="border-b border-[#E4E7EC] text-xs uppercase text-[#667085]">
            <tr>
              <th className="py-2 pr-3">Name / Number</th>
              <th className="py-2 pr-3">Classification / Type</th>
              <th className="py-2 pr-3">State / Expiry</th>
              <th className="py-2 pr-3">Status</th>
              <th className="py-2">Action</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#F2F4F7]">
            {rows.map((row) => {
              const pending = row.status === 'draft' || row.status === 'pending_approval' || row.status === 'pending_verification';
              return (
                <tr key={row.id}>
                  <td className="py-2.5 pr-3 font-medium text-[#172033]">
                    {row.legal_name || row.business_name || row.registration_number || row.licence_number || row.id}
                  </td>
                  <td className="py-2.5 pr-3 text-[#475467]">
                    {row.gst_classification || row.registration_type || row.licence_type || row.entity_type}
                    {row.is_restaurant ? ' · Restaurant' : ''}
                  </td>
                  <td className="py-2.5 pr-3 text-[#475467]">{row.state_code || row.expires_at || '—'}</td>
                  <td className="py-2.5 pr-3">
                    <span className="rounded-full bg-[#F2F4F7] px-2.5 py-0.5 text-xs font-semibold text-[#344054]">{row.status}</span>
                  </td>
                  <td className="py-2.5">
                    {pending && (
                      <div className="flex gap-2">
                        <button type="button" onClick={() => void decideRecord(row, 'approved')} className="text-xs font-semibold text-[#0F766E] hover:underline">Approve</button>
                        <button type="button" onClick={() => void decideRecord(row, 'rejected')} className="text-xs font-semibold text-rose-700 hover:underline">Reject</button>
                      </div>
                    )}
                  </td>
                </tr>
              );
            })}
            {rows.length === 0 && (
              <tr><td colSpan={5} className="py-6 text-center text-[#667085]">No records found for this compliance section.</td></tr>
            )}
          </tbody>
        </table>
      </div>

      {section === 'monitoring' && (
        <div className="rounded-2xl border border-[#E4E7EC] bg-white p-5">
          <h3 className="mb-3 text-base font-bold text-[#172033]">Immutable Compliance Audit Trail ({auditRows.length})</h3>
          <div className="space-y-2 text-sm">
            {auditRows.map((a) => (
              <div key={a.id} className="flex flex-wrap justify-between rounded-xl border border-[#F2F4F7] bg-[#F9FAFB] px-3.5 py-2">
                <span className="font-medium text-[#172033]">{a.entity_type} · {a.action}</span>
                <span className="text-xs text-[#667085]">{a.reason || a.entity_id}</span>
              </div>
            ))}
            {auditRows.length === 0 && <p className="text-[#667085]">No compliance audit events recorded yet.</p>}
          </div>
        </div>
      )}
    </div>
  );
}
