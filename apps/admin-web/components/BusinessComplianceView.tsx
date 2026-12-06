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
  'gst-tcs': { title: 'Public Platform Registrations', subtitle: 'GST, TCS and central FSSAI registrations linked to an approved legal profile.' },
  fssai: { title: 'FSSAI Management', subtitle: 'Central e-commerce food licence and premises-level FSSAI oversight.' },
  'trademark-licences': { title: 'Trademark & Licences', subtitle: 'Trademark certificates, trade licences, and incorporation records.' },
  'merchant-tax': { title: 'Merchant Tax Profiles', subtitle: 'Regular GST, Composition, Unregistered Eligible, and separate Restaurant classification.' },
  'merchant-licences': { title: 'Merchant Licence Registry', subtitle: 'Merchant FSSAI, trade, and category-specific compliance licences.' },
  'verification-queue': { title: 'Compliance Verification Queue', subtitle: 'Pending maker-checker approvals across registrations, tax profiles, and licences.' },
  monitoring: { title: 'Compliance Monitoring', subtitle: 'Expiry alerts (30-day window) and immutable compliance audit trail.' },
};

const fieldClass = 'mt-1 w-full rounded-xl border border-[#D0D5DD] px-3 py-2.5 text-sm';
const publicFields = [
  ['brand_name', 'Brand name', 'text'], ['corporate_address', 'Corporate office', 'text'],
  ['website', 'Website', 'url'], ['support_phone', 'Support phone (+country code)', 'tel'],
  ['support_email', 'Support email', 'email'], ['grievance_phone', 'Grievance phone (+country code)', 'tel'],
  ['grievance_email', 'Grievance email', 'email'], ['terms_url', 'Terms and Conditions URL', 'url'],
  ['privacy_url', 'Privacy Policy URL', 'url'], ['refund_policy_url', 'Refund and Cancellation Policy URL', 'url'],
];
const entityTypes = [
  ['proprietorship', 'Proprietorship'], ['partnership', 'Partnership'], ['llp', 'LLP'],
  ['private_limited', 'Private limited'], ['public_limited', 'Public limited'], ['opc', 'One person company'],
  ['trust', 'Trust'], ['other', 'Other'],
];

export function BusinessComplianceView({ section }: { section: ComplianceSection }) {
  const [rows, setRows] = useState<Record<string, any>[]>([]);
  const [auditRows, setAuditRows] = useState<Record<string, any>[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const [saving, setSaving] = useState(false);
  const [approvedProfiles, setApprovedProfiles] = useState<Record<string, any>[]>([]);

  const meta = SECTION_META[section];
  const [publicProfile, setPublicProfile] = useState<Record<string, any> | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      if (section === 'platform-legal') {
        const res = await api.get<{ data: Record<string, any>[] }>('/admin/compliance/platform-legal-profiles');
        setRows(res.data.data ?? []);
        const published = await fetch('/api/v1/platform/business-profile', { cache: 'no-store' });
        setPublicProfile(published.ok ? (await published.json()).data : null);
      } else if (section === 'gst-tcs') {
        const [res, profiles] = await Promise.all([
          api.get<{ data: Record<string, any>[] }>('/admin/compliance/platform-registrations'),
          api.get<{ data: Record<string, any>[] }>('/admin/compliance/platform-legal-profiles'),
        ]);
        setApprovedProfiles((profiles.data.data ?? []).filter((profile) => profile.status === 'approved'));
        setRows((res.data.data ?? []).filter((r) => ['gst_regular', 'gst_tcs', 'fssai_central'].includes(r.registration_type)));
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

  async function createDraft(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const values = Object.fromEntries(new FormData(form));
    const endpoint = section === 'platform-legal' ? 'platform-legal-profiles' :
      section === 'gst-tcs' ? 'platform-registrations' : 'licences';
    setNotice('');
    setError('');
    setSaving(true);
    try {
      const payload = section === 'platform-legal'
        ? { ...values, synthetic: values.synthetic === 'on', public_details: Object.fromEntries(publicFields.map(([key]) => [key, values[key] ?? ''])) }
        : section === 'fssai' ? { ...values, owner_type: 'platform' } : values;
      await api.post(`/admin/compliance/${endpoint}`, payload);
      form.reset();
      setNotice('Submitted for independent approval.');
      await load();
    } catch (err: any) {
      setError(err?.response?.data?.error?.message ?? 'Failed to submit the record.');
    } finally {
      setSaving(false);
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

      {section === 'platform-legal' && publicProfile && <section aria-label="Published platform information" className="rounded-2xl border border-[#E4E7EC] bg-white p-5 text-sm">
        <h3 className="font-semibold text-[#172033]">Published platform information</h3>
        {publicProfile.synthetic && <p className="font-semibold text-amber-900">TEST DATA · Synthetic profile</p>}
        <dl className="mt-2 space-y-1">
          <dt className="font-medium">Legal entity</dt><dd>{publicProfile.legal_name}</dd>
          <dt className="font-medium">Trade name</dt><dd>{publicProfile.trade_name}</dd>
          <dt className="font-medium">Registered address</dt><dd>{publicProfile.registered_address}</dd>
          {publicFields.map(([key, label]) => publicProfile.public_details?.[key] && <React.Fragment key={key}><dt className="font-medium">{label}</dt><dd>{publicProfile.public_details[key]}</dd></React.Fragment>)}
          <dt className="font-medium">Approved version</dt><dd>{publicProfile.version}</dd>
        </dl>
      </section>}

      {['platform-legal', 'gst-tcs', 'fssai'].includes(section) && (
        <form key={section} onSubmit={createDraft} className="rounded-2xl border border-[#E4E7EC] bg-white p-5">
          <fieldset disabled={saving} className="grid gap-3 text-sm md:grid-cols-3">
            {section === 'platform-legal' ? <>
              <label>Legal entity name<input className={fieldClass} name="legal_name" required minLength={2} maxLength={200} /></label>
              <label>Trade name<input className={fieldClass} name="trade_name" required minLength={2} maxLength={200} /></label>
              <label>Entity type<select className={fieldClass} name="entity_type" required defaultValue="">
                <option value="" disabled>Select entity type</option>
                {entityTypes.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
              </select></label>
              <label className="md:col-span-2">Registered address<textarea className={fieldClass} name="registered_address" required minLength={5} maxLength={500} /></label>
              <label>State code<input className={fieldClass} name="state_code" required pattern="[0-9]{2}" maxLength={2} inputMode="numeric" /></label>
              <label>PAN<input className={fieldClass} name="pan" pattern="[A-Za-z]{5}[0-9]{4}[A-Za-z]" maxLength={10} /></label>
              <label>TAN<input className={fieldClass} name="tan" pattern="[A-Za-z]{4}[0-9]{5}[A-Za-z]" maxLength={10} /></label>
              <label>CIN or LLPIN<input className={fieldClass} name="cin_or_llpin" maxLength={80} /></label>
              <label>CA reference<input className={fieldClass} name="ca_reference" maxLength={200} /></label>
              {publicFields.map(([key, label, type]) => <label key={key}>{label}<input className={fieldClass} name={key} type={type} maxLength={500} /></label>)}
              <label><input type="checkbox" name="synthetic" /> Synthetic profile (isolated QA only)</label>
            </> : <>
              {section === 'gst-tcs' ? <>
                <label>Approved legal profile<select className={fieldClass} name="legal_profile_id" required defaultValue="">
                  <option value="" disabled>Select approved profile</option>
                  {approvedProfiles.map((profile) => <option key={profile.id} value={profile.id}>{profile.legal_name}</option>)}
                </select></label>
                <label>Registration type<select className={fieldClass} name="registration_type">
                  <option value="gst_regular">GST registration</option><option value="gst_tcs">GST TCS registration</option>
                  <option value="fssai_central">Public central FSSAI licence</option>
                </select></label>
                <label>Registration number<input className={fieldClass} name="registration_number" required /></label>
                <label>State code<input className={fieldClass} name="state_code" pattern="[0-9]{2}" maxLength={2} inputMode="numeric" /></label>
              </> : <>
                <label>Licence type<select className={fieldClass} name="licence_type">
                  <option value="fssai_central">Central licence</option><option value="fssai_state">State licence</option>
                  <option value="fssai_registration">FSSAI registration</option>
                </select></label>
                <label>Licence number<input className={fieldClass} name="licence_number" required /></label>
              </>}
              <label>Issuing authority<input className={fieldClass} name="issuing_authority" required /></label>
              <label>Issued on<input className={fieldClass} type="date" name="issued_at" /></label>
              <label>Expires on<input className={fieldClass} type="date" name="expires_at" /></label>
            </>}
            <div className="md:col-span-3">
              <button type="submit" disabled={section === 'gst-tcs' && approvedProfiles.length === 0}
                className="min-h-11 rounded-xl bg-[#00545B] px-4 text-sm font-semibold text-white hover:bg-[#123D36] disabled:opacity-50">
                {saving ? 'Submitting…' : 'Submit for approval'}
              </button>
            </div>
          </fieldset>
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
