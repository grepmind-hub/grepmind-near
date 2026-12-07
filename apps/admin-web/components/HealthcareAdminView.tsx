'use client';

import React, { useEffect, useState } from 'react';
import { api } from '@/lib/api';

type SubTab = 'overview' | 'doctors' | 'specializations' | 'associations' | 'appointments' | 'camps';

export default function HealthcareAdminView() {
  const [subTab, setSubTab] = useState<SubTab>('overview');
  const [overview, setOverview] = useState<Record<string, number>>({});
  const [doctors, setDoctors] = useState<any[]>([]);
  const [specs, setSpecs] = useState<any[]>([]);
  const [associations, setAssociations] = useState<any[]>([]);
  const [appointments, setAppointments] = useState<any[]>([]);
  const [camps, setCamps] = useState<any[]>([]);
  const [loading, setLoading] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  // Forms
  const [docName, setDocName] = useState('');
  const [docQual, setDocQual] = useState('MBBS, MD');
  const [docSpecId, setDocSpecId] = useState('');
  const [docRegNum, setDocRegNum] = useState('');
  const [docRegAuth, setDocRegAuth] = useState('Odisha Council of Medical Registration');

  const [specSlug, setSpecSlug] = useState('');
  const [specEn, setSpecEn] = useState('');
  const [specOr, setSpecOr] = useState('');

  const [campTitle, setCampTitle] = useState('');
  const [campLocality, setCampLocality] = useState('Chhatia');
  const [campCity, setCampCity] = useState('Jajpur');
  const [campAddress, setCampAddress] = useState('');
  const [campSpecs, setCampSpecs] = useState('General Physician, Child Specialist');

  async function loadAll() {
    setLoading(true);
    setError(null);
    try {
      const [ov, sp, dr, assoc, appts, cmp] = await Promise.all([
        api.get('/admin/healthcare/overview'),
        api.get('/admin/healthcare/specializations'),
        api.get('/admin/healthcare/doctors'),
        api.get('/admin/healthcare/associations'),
        api.get('/admin/healthcare/appointments'),
        api.get('/admin/healthcare/camps'),
      ]);
      setOverview(ov.data?.data ?? {});
      const specList = sp.data?.data ?? [];
      setSpecs(specList);
      if (!docSpecId && specList.length > 0) setDocSpecId(specList[0].id);
      setDoctors(dr.data?.data ?? []);
      setAssociations(assoc.data?.data ?? []);
      setAppointments(appts.data?.data ?? []);
      setCamps(cmp.data?.data ?? []);
    } catch (e: any) {
      setError(e?.response?.data?.error?.message ?? 'Unable to load healthcare data.');
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    const timer = setTimeout(() => {
      void loadAll();
    }, 0);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function handleCreateDoctor(e: React.FormEvent) {
    e.preventDefault();
    setMessage(null);
    setError(null);
    try {
      await api.post('/admin/healthcare/doctors', {
        full_name: docName,
        qualifications: docQual,
        primary_specialization_id: docSpecId,
        registration_number: docRegNum,
        registration_authority: docRegAuth,
      });
      setDocName('');
      setDocRegNum('');
      setMessage('Doctor registered and queued for maker-checker verification.');
      await loadAll();
    } catch (e: any) {
      setError(e?.response?.data?.error?.message ?? 'Failed to register doctor.');
    }
  }

  async function handleVerifyDoctor(id: string, decision: 'approve' | 'reject' | 'suspend') {
    setMessage(null);
    setError(null);
    try {
      await api.post(`/admin/healthcare/doctors/${id}/verify`, { decision });
      setMessage(`Doctor status updated (${decision}).`);
      await loadAll();
    } catch (e: any) {
      setError(e?.response?.data?.error?.message ?? 'Verification action failed.');
    }
  }

  async function handleCreateSpec(e: React.FormEvent) {
    e.preventDefault();
    setMessage(null);
    setError(null);
    try {
      await api.post('/admin/healthcare/specializations', {
        slug: specSlug,
        name_en: specEn,
        name_or: specOr,
      });
      setSpecSlug('');
      setSpecEn('');
      setSpecOr('');
      setMessage('Specialization added.');
      await loadAll();
    } catch (e: any) {
      setError(e?.response?.data?.error?.message ?? 'Failed to add specialization.');
    }
  }

  async function handleToggleSpec(id: string, isActive: boolean) {
    try {
      await api.patch(`/admin/healthcare/specializations/${id}`, { is_active: !isActive });
      await loadAll();
    } catch (e: any) {
      setError(e?.response?.data?.error?.message ?? 'Failed to update specialization.');
    }
  }

  async function handleDecideAssociation(locId: string, decision: 'approve' | 'reject' | 'suspend') {
    setMessage(null);
    setError(null);
    try {
      await api.post(`/admin/healthcare/associations/${locId}/decision`, { decision });
      setMessage(`Association ${decision}d.`);
      await loadAll();
    } catch (e: any) {
      setError(e?.response?.data?.error?.message ?? 'Failed to update association.');
    }
  }

  async function handleCreateCamp(e: React.FormEvent) {
    e.preventDefault();
    setMessage(null);
    setError(null);
    const start = new Date(Date.now() + 24 * 3600 * 1000);
    const end = new Date(start.getTime() + 6 * 3600 * 1000);
    try {
      await api.post('/admin/healthcare/camps', {
        title: campTitle,
        locality: campLocality,
        city: campCity,
        address_text: campAddress,
        specialties_summary: campSpecs,
        is_free: true,
        starts_at: start.toISOString(),
        ends_at: end.toISOString(),
      });
      setCampTitle('');
      setCampAddress('');
      setMessage('Health camp published.');
      await loadAll();
    } catch (e: any) {
      setError(e?.response?.data?.error?.message ?? 'Failed to create health camp.');
    }
  }

  const tabs: { id: SubTab; label: string }[] = [
    { id: 'overview', label: 'Overview' },
    { id: 'doctors', label: `Doctors (${doctors.length})` },
    { id: 'associations', label: `Location Links (${associations.length})` },
    { id: 'specializations', label: `Specializations (${specs.length})` },
    { id: 'appointments', label: `Appointments (${appointments.length})` },
    { id: 'camps', label: `Health Camps (${camps.length})` },
  ];

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider text-teal-700">Phase 8A · Healthcare Governance</p>
          <h2 className="text-2xl font-bold text-slate-900">Doctors, Visiting Pharmacies &amp; Appointments</h2>
          <p className="text-sm text-slate-600">Zero-payment consultation booking. Pay-at-location only; all 7 financial gates remain disabled.</p>
        </div>
        <button onClick={() => void loadAll()} className="rounded-xl border border-slate-200 bg-white px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50">
          {loading ? 'Refreshing...' : 'Refresh'}
        </button>
      </div>

      {message && <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">{message}</div>}
      {error && <div className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">{error}</div>}

      <div className="flex flex-wrap gap-2 border-b border-slate-200 pb-3">
        {tabs.map((t) => (
          <button
            key={t.id}
            onClick={() => setSubTab(t.id)}
            className={`rounded-xl px-4 py-2 text-sm font-semibold transition ${
              subTab === t.id ? 'bg-teal-800 text-white' : 'bg-white text-slate-700 border border-slate-200 hover:bg-slate-50'
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>

      {subTab === 'overview' && (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {[
            ['Verified Doctors', overview.verified_doctors ?? 0],
            ['Pending Verification', overview.pending_doctors ?? 0],
            ['Active Pharmacy/Clinic Links', overview.active_associations ?? 0],
            ['Pending Association Approvals', overview.pending_associations ?? 0],
            ["Today's Appointments (IST)", overview.today_appointments ?? 0],
            ['Active Health Camps', overview.active_health_camps ?? 0],
          ].map(([label, value]) => (
            <div key={String(label)} className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
              <p className="text-xs font-medium uppercase tracking-wide text-slate-500">{label}</p>
              <p className="mt-2 text-3xl font-bold text-teal-800">{value}</p>
            </div>
          ))}
        </div>
      )}

      {subTab === 'doctors' && (
        <div className="space-y-6">
          <form onSubmit={handleCreateDoctor} className="grid grid-cols-1 gap-3 rounded-2xl border border-slate-200 bg-white p-5 sm:grid-cols-2 lg:grid-cols-3">
            <input required placeholder="Doctor Full Name (e.g. Dr. A. Mohanty)" value={docName} onChange={(e) => setDocName(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <input required placeholder="Qualifications (e.g. MBBS, MD)" value={docQual} onChange={(e) => setDocQual(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <select value={docSpecId} onChange={(e) => setDocSpecId(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm">
              {specs.map((s) => (
                <option key={s.id} value={s.id}>{s.name_en}</option>
              ))}
            </select>
            <input required placeholder="Registration Number (e.g. 24891-OMC)" value={docRegNum} onChange={(e) => setDocRegNum(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <input required placeholder="Registration Authority" value={docRegAuth} onChange={(e) => setDocRegAuth(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <button type="submit" className="rounded-xl bg-teal-800 px-4 py-2 text-sm font-semibold text-white hover:bg-teal-900">Register Doctor</button>
          </form>

          <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-white">
            <table className="min-w-full divide-y divide-slate-200 text-sm">
              <thead className="bg-slate-50 text-left text-xs font-semibold uppercase text-slate-600">
                <tr>
                  <th className="px-4 py-3">Doctor</th>
                  <th className="px-4 py-3">Specialization</th>
                  <th className="px-4 py-3">Registration</th>
                  <th className="px-4 py-3">Status</th>
                  <th className="px-4 py-3">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {doctors.map((d) => (
                  <tr key={d.id}>
                    <td className="px-4 py-3 font-medium text-slate-900">{d.full_name} <span className="block text-xs text-slate-500">{d.qualifications}</span></td>
                    <td className="px-4 py-3 text-slate-700">{d.specialization_name_en}</td>
                    <td className="px-4 py-3 text-slate-700">{d.registration_number}<span className="block text-xs text-slate-500">{d.registration_authority}</span></td>
                    <td className="px-4 py-3">
                      <span className={`rounded-full px-2.5 py-1 text-xs font-semibold ${d.verification_status === 'verified' ? 'bg-emerald-50 text-emerald-700' : 'bg-amber-50 text-amber-800'}`}>
                        {d.verification_status}
                      </span>
                    </td>
                    <td className="px-4 py-3 space-x-2">
                      {d.verification_status !== 'verified' && (
                        <button onClick={() => void handleVerifyDoctor(d.id, 'approve')} className="rounded-lg bg-teal-700 px-3 py-1 text-xs font-semibold text-white">Verify</button>
                      )}
                      {d.verification_status !== 'suspended' && (
                        <button onClick={() => void handleVerifyDoctor(d.id, 'suspend')} className="rounded-lg border border-rose-200 px-3 py-1 text-xs font-semibold text-rose-700">Suspend</button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {subTab === 'associations' && (
        <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-white">
          <table className="min-w-full divide-y divide-slate-200 text-sm">
            <thead className="bg-slate-50 text-left text-xs font-semibold uppercase text-slate-600">
              <tr>
                <th className="px-4 py-3">Doctor</th>
                <th className="px-4 py-3">Location / Business</th>
                <th className="px-4 py-3">Type</th>
                <th className="px-4 py-3">Fee</th>
                <th className="px-4 py-3">Status</th>
                <th className="px-4 py-3">Decision</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {associations.map((a) => (
                <tr key={a.location_id}>
                  <td className="px-4 py-3 font-medium text-slate-900">{a.doctor_name}</td>
                  <td className="px-4 py-3 text-slate-700">{a.business_name} <span className="block text-xs text-slate-500">{a.locality}, {a.city}</span></td>
                  <td className="px-4 py-3 capitalize text-slate-700">{a.location_type}</td>
                  <td className="px-4 py-3 text-slate-700">₹{Math.round((a.consultation_fee_minor ?? 0) / 100)}</td>
                  <td className="px-4 py-3"><span className="rounded-full bg-slate-100 px-2.5 py-1 text-xs font-semibold text-slate-700">{a.association_status}</span></td>
                  <td className="px-4 py-3 space-x-2">
                    <button onClick={() => void handleDecideAssociation(a.location_id, 'approve')} className="rounded-lg bg-teal-700 px-3 py-1 text-xs font-semibold text-white">Approve</button>
                    <button onClick={() => void handleDecideAssociation(a.location_id, 'reject')} className="rounded-lg border border-rose-200 px-3 py-1 text-xs font-semibold text-rose-700">Reject</button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {subTab === 'specializations' && (
        <div className="space-y-4">
          <form onSubmit={handleCreateSpec} className="grid grid-cols-1 gap-3 rounded-2xl border border-slate-200 bg-white p-5 sm:grid-cols-4">
            <input required placeholder="Slug (e.g. pediatrician)" value={specSlug} onChange={(e) => setSpecSlug(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <input required placeholder="English Name" value={specEn} onChange={(e) => setSpecEn(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <input placeholder="Odia Name (ଓଡ଼ିଆ)" value={specOr} onChange={(e) => setSpecOr(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <button type="submit" className="rounded-xl bg-teal-800 px-4 py-2 text-sm font-semibold text-white">Add Specialization</button>
          </form>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            {specs.map((s) => (
              <div key={s.id} className="flex items-center justify-between rounded-2xl border border-slate-200 bg-white p-4">
                <div>
                  <p className="font-semibold text-slate-900">{s.name_en}</p>
                  <p className="text-xs text-slate-500">{s.name_or || s.slug}</p>
                </div>
                <button onClick={() => void handleToggleSpec(s.id, s.is_active)} className={`rounded-lg px-3 py-1 text-xs font-semibold ${s.is_active ? 'bg-emerald-50 text-emerald-700' : 'bg-slate-100 text-slate-600'}`}>
                  {s.is_active ? 'Active' : 'Hidden'}
                </button>
              </div>
            ))}
          </div>
        </div>
      )}

      {subTab === 'appointments' && (
        <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-white">
          <table className="min-w-full divide-y divide-slate-200 text-sm">
            <thead className="bg-slate-50 text-left text-xs font-semibold uppercase text-slate-600">
              <tr>
                <th className="px-4 py-3">Doctor</th>
                <th className="px-4 py-3">Location</th>
                <th className="px-4 py-3">Channel</th>
                <th className="px-4 py-3">Fee</th>
                <th className="px-4 py-3">Status</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {appointments.map((ap) => (
                <tr key={ap.id}>
                  <td className="px-4 py-3 font-medium text-slate-900">{ap.doctor_name}</td>
                  <td className="px-4 py-3 text-slate-700">{ap.business_name} ({ap.locality})</td>
                  <td className="px-4 py-3 capitalize text-slate-700">{ap.booking_channel}</td>
                  <td className="px-4 py-3 text-slate-700">₹{Math.round((ap.consultation_fee_minor ?? 0) / 100)}</td>
                  <td className="px-4 py-3"><span className="rounded-full bg-slate-100 px-2.5 py-1 text-xs font-semibold text-slate-700">{ap.status}</span></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {subTab === 'camps' && (
        <div className="space-y-4">
          <form onSubmit={handleCreateCamp} className="grid grid-cols-1 gap-3 rounded-2xl border border-slate-200 bg-white p-5 sm:grid-cols-2 lg:grid-cols-3">
            <input required placeholder="Camp Title" value={campTitle} onChange={(e) => setCampTitle(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <input required placeholder="Locality (e.g. Chhatia)" value={campLocality} onChange={(e) => setCampLocality(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <input required placeholder="City (e.g. Jajpur)" value={campCity} onChange={(e) => setCampCity(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <input required placeholder="Address" value={campAddress} onChange={(e) => setCampAddress(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <input placeholder="Specialties" value={campSpecs} onChange={(e) => setCampSpecs(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <button type="submit" className="rounded-xl bg-teal-800 px-4 py-2 text-sm font-semibold text-white">Publish Health Camp</button>
          </form>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {camps.map((c) => (
              <div key={c.id} className="rounded-2xl border border-slate-200 bg-white p-4">
                <p className="font-semibold text-slate-900">{c.title}</p>
                <p className="text-xs text-slate-600">{c.address_text} · {c.locality}, {c.city}</p>
                <p className="mt-1 text-xs font-medium text-teal-700">{c.specialties_summary}</p>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
