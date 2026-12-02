'use client';

import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { RefreshCw } from 'lucide-react';
import { merchantApi } from '../lib/api';

type TaxProfile = {
  id: string;
  legal_business_name: string;
  gst_classification: string;
  is_restaurant: boolean;
  gstin: string;
  state_code: string;
  status: string;
  rejection_reason?: string;
};

type LicenceRow = {
  id: string;
  licence_type: string;
  licence_number: string;
  issuing_authority: string;
  expires_at?: string;
  status: string;
};

type BillingDoc = {
  id: string;
  document_number: string;
  document_type: string;
  issuer_type: string;
  grand_total_minor: number;
  total_tax_minor: number;
  financial_year: string;
  status: string;
};

export function MerchantComplianceView({ businessId, canEdit }: { businessId: string; canEdit: boolean }) {
  const [profiles, setProfiles] = useState<TaxProfile[]>([]);
  const [licences, setLicences] = useState<LicenceRow[]>([]);
  const [docs, setDocs] = useState<BillingDoc[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const [legalName, setLegalName] = useState('');
  const [gstClass, setGstClass] = useState('unregistered_eligible');
  const [isRestaurant, setIsRestaurant] = useState(false);
  const [gstin, setGstin] = useState('');
  const [stateCode, setStateCode] = useState('21');

  const [licType, setLicType] = useState('fssai_registration');
  const [licNumber, setLicNumber] = useState('');
  const [licAuthority, setLicAuthority] = useState('FSSAI');
  const [licExpiry, setLicExpiry] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [tp, lic, bDocs] = await Promise.all([
        merchantApi<TaxProfile[]>(`/merchant/businesses/${encodeURIComponent(businessId)}/compliance/tax-profiles`),
        merchantApi<LicenceRow[]>(`/merchant/businesses/${encodeURIComponent(businessId)}/compliance/licences`),
        merchantApi<BillingDoc[]>(`/merchant/businesses/${encodeURIComponent(businessId)}/billing/documents`),
      ]);
      setProfiles(tp ?? []);
      setLicences(lic ?? []);
      setDocs(bDocs ?? []);
    } catch (e: any) {
      setError(e?.message || 'Compliance records could not be loaded.');
    } finally {
      setLoading(false);
    }
  }, [businessId]);

  useEffect(() => {
    queueMicrotask(() => { void load(); });
  }, [load]);

  async function submitTaxProfile(e: FormEvent) {
    e.preventDefault();
    setError('');
    setNotice('');
    try {
      await merchantApi(`/merchant/businesses/${encodeURIComponent(businessId)}/compliance/tax-profiles`, {
        method: 'POST',
        body: JSON.stringify({
          legal_business_name: legalName,
          trade_name: legalName,
          entity_type: 'proprietorship',
          gst_classification: gstClass,
          is_restaurant: isRestaurant,
          gstin: gstin.trim(),
          state_code: stateCode.trim(),
        }),
      });
      setLegalName('');
      setGstin('');
      setNotice('Tax profile submitted for Abashyaka Admin verification.');
      await load();
    } catch (e: any) {
      setError(e?.message || 'Failed to submit tax profile.');
    }
  }

  async function submitLicence(e: FormEvent) {
    e.preventDefault();
    setError('');
    setNotice('');
    try {
      await merchantApi(`/merchant/businesses/${encodeURIComponent(businessId)}/compliance/licences`, {
        method: 'POST',
        body: JSON.stringify({
          owner_type: 'merchant',
          licence_type: licType,
          licence_number: licNumber,
          issuing_authority: licAuthority,
          expires_at: licExpiry,
        }),
      });
      setLicNumber('');
      setNotice('Licence submitted for verification.');
      await load();
    } catch (e: any) {
      setError(e?.message || 'Failed to submit licence.');
    }
  }

  return (
    <section aria-label="Merchant tax and licence compliance" className="space-y-6">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="text-xs font-bold uppercase tracking-[.14em] text-teal-700">Compliance · Stage 1</p>
          <h2 className="mt-1 text-2xl font-bold">Tax profile &amp; business licences</h2>
          <p className="mt-1 text-sm text-slateText-secondary">
            Submissions are reviewed by Abashyaka Admin. Merchant entries cannot publish tax rules or override statutory liability.
          </p>
        </div>
        <button
          type="button"
          onClick={() => void load()}
          disabled={loading}
          className="inline-flex min-h-11 items-center gap-2 rounded-xl border border-borderMuted bg-white px-4 text-sm font-semibold"
        >
          <RefreshCw size={16} className={loading ? 'animate-spin' : ''} /> Refresh
        </button>
      </header>

      {error && <p role="alert" className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-sm text-rose-800">{error}</p>}
      {notice && <p role="status" className="rounded-xl border border-teal-200 bg-teal-50 p-3 text-sm text-teal-900">{notice}</p>}

      <div className="grid gap-6 lg:grid-cols-2">
        <div className="rounded-2xl border border-borderMuted bg-surface p-5 space-y-4">
          <h3 className="text-base font-bold">Tax Profiles ({profiles.length})</h3>
          {canEdit && (
            <form onSubmit={submitTaxProfile} className="space-y-3 border-b border-borderMuted pb-4">
              <input required value={legalName} onChange={(e) => setLegalName(e.target.value)} placeholder="Legal business name" className="w-full rounded-xl border border-borderMuted px-3 py-2 text-sm" />
              <div className="grid grid-cols-2 gap-2">
                <select value={gstClass} onChange={(e) => setGstClass(e.target.value)} className="rounded-xl border border-borderMuted px-3 py-2 text-sm">
                  <option value="regular_gst">Regular GST</option>
                  <option value="composition">Composition</option>
                  <option value="unregistered_eligible">Unregistered Eligible</option>
                  <option value="exempt">Exempt</option>
                </select>
                <input value={stateCode} onChange={(e) => setStateCode(e.target.value)} placeholder="State code (21)" className="rounded-xl border border-borderMuted px-3 py-2 text-sm" />
              </div>
              <input value={gstin} onChange={(e) => setGstin(e.target.value)} placeholder="GSTIN (required for Regular/Composition)" className="w-full rounded-xl border border-borderMuted px-3 py-2 text-sm" />
              <label className="flex items-center gap-2 text-sm">
                <input type="checkbox" checked={isRestaurant} onChange={(e) => setIsRestaurant(e.target.checked)} />
                Restaurant / Food service establishment
              </label>
              <button type="submit" className="min-h-10 rounded-xl bg-primary px-4 text-sm font-semibold text-white">Submit Tax Profile</button>
            </form>
          )}
          <ul className="divide-y divide-borderMuted text-sm">
            {profiles.map((p) => (
              <li key={p.id} className="py-2 flex justify-between gap-3">
                <div>
                  <div className="font-semibold">{p.legal_business_name}</div>
                  <div className="text-xs text-slateText-secondary">{p.gst_classification}{p.is_restaurant ? ' · Restaurant' : ''}{p.gstin ? ` · ${p.gstin}` : ''}</div>
                </div>
                <span className="self-start rounded-full bg-slate-100 px-2.5 py-0.5 text-xs font-semibold">{p.status}</span>
              </li>
            ))}
            {profiles.length === 0 && <li className="py-4 text-slateText-secondary">No tax profiles submitted yet.</li>}
          </ul>
        </div>

        <div className="rounded-2xl border border-borderMuted bg-surface p-5 space-y-4">
          <h3 className="text-base font-bold">Business Licences ({licences.length})</h3>
          {canEdit && (
            <form onSubmit={submitLicence} className="space-y-3 border-b border-borderMuted pb-4">
              <div className="grid grid-cols-2 gap-2">
                <select value={licType} onChange={(e) => setLicType(e.target.value)} className="rounded-xl border border-borderMuted px-3 py-2 text-sm">
                  <option value="fssai_registration">FSSAI Registration</option>
                  <option value="fssai_state">FSSAI State Licence</option>
                  <option value="trade_licence">Trade Licence</option>
                  <option value="drug_licence">Drug Licence</option>
                </select>
                <input required value={licAuthority} onChange={(e) => setLicAuthority(e.target.value)} placeholder="Issuing authority" className="rounded-xl border border-borderMuted px-3 py-2 text-sm" />
              </div>
              <div className="grid grid-cols-2 gap-2">
                <input required value={licNumber} onChange={(e) => setLicNumber(e.target.value)} placeholder="Licence number" className="rounded-xl border border-borderMuted px-3 py-2 text-sm" />
                <input type="date" value={licExpiry} onChange={(e) => setLicExpiry(e.target.value)} className="rounded-xl border border-borderMuted px-3 py-2 text-sm" />
              </div>
              <button type="submit" className="min-h-10 rounded-xl bg-primary px-4 text-sm font-semibold text-white">Submit Licence</button>
            </form>
          )}
          <ul className="divide-y divide-borderMuted text-sm">
            {licences.map((l) => (
              <li key={l.id} className="py-2 flex justify-between gap-3">
                <div>
                  <div className="font-semibold">{l.licence_type} · {l.licence_number}</div>
                  <div className="text-xs text-slateText-secondary">{l.issuing_authority}{l.expires_at ? ` · Expires ${l.expires_at}` : ''}</div>
                </div>
                <span className="self-start rounded-full bg-slate-100 px-2.5 py-0.5 text-xs font-semibold">{l.status}</span>
              </li>
            ))}
            {licences.length === 0 && <li className="py-4 text-slateText-secondary">No licences submitted yet.</li>}
          </ul>
        </div>
      </div>

      <div className="rounded-2xl border border-borderMuted bg-surface p-5 space-y-3">
        <h3 className="text-base font-bold">Order Billing Documents ({docs.length})</h3>
        <ul className="divide-y divide-borderMuted text-sm">
          {docs.map((d) => (
            <li key={d.id} className="py-2 flex flex-wrap justify-between gap-3">
              <div>
                <div className="font-mono text-xs font-semibold">{d.document_number}</div>
                <div className="text-xs text-slateText-secondary">{d.document_type} · {d.issuer_type} · FY {d.financial_year}</div>
              </div>
              <div className="flex items-center gap-3">
                <div className="text-right">
                  <div className="font-semibold">₹{(d.grand_total_minor / 100).toFixed(2)}</div>
                  <div className="text-xs text-slateText-secondary">Tax ₹{(d.total_tax_minor / 100).toFixed(2)}</div>
                </div>
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      const token = typeof window !== 'undefined' ? localStorage.getItem('grepmind_merchant_token') : null;
                      const res = await fetch(`/api/v1/merchant/businesses/${businessId}/billing/documents/${d.id}/pdf`, {
                        headers: token ? { Authorization: `Bearer ${token}` } : {},
                      });
                      if (!res.ok) throw new Error('PDF download failed');
                      const blob = await res.blob();
                      const url = window.URL.createObjectURL(blob);
                      const a = document.createElement('a');
                      a.href = url;
                      a.download = `${d.document_number.replaceAll('/', '-')}.pdf`;
                      a.click();
                      window.URL.revokeObjectURL(url);
                    } catch {
                      setError('Billing document PDF download failed.');
                    }
                  }}
                  className="rounded-lg border border-borderMuted px-2.5 py-1.5 text-xs font-semibold text-primary hover:bg-canvas"
                >
                  Download PDF
                </button>
              </div>
            </li>
          ))}
          {docs.length === 0 && <li className="py-4 text-slateText-secondary">No issued billing documents for this store yet.</li>}
        </ul>
      </div>
    </section>
  );
}
