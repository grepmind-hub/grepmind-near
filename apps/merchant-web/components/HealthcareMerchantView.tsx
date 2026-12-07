'use client';

import React, { useEffect, useState } from 'react';

interface Props {
  businessId: string;
  businessName: string;
  editable: boolean;
}

type SubTab = 'doctors' | 'schedules' | 'appointments' | 'walkin';

async function merchantFetch(path: string, init?: RequestInit) {
  const token = typeof window !== 'undefined' ? localStorage.getItem('grepmind_merchant_token') : null;
  const res = await fetch(`/api/v1${path}`, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(init?.headers ?? {}),
    },
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(body?.error?.message ?? 'Request failed');
  }
  return body;
}

const WEEKDAY_LABELS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

export default function HealthcareMerchantView({ businessId, businessName, editable }: Props) {
  const [subTab, setSubTab] = useState<SubTab>('doctors');
  const [doctors, setDoctors] = useState<any[]>([]);
  const [schedules, setSchedules] = useState<any[]>([]);
  const [appointments, setAppointments] = useState<any[]>([]);
  const [searchQuery, setSearchQuery] = useState('');
  const [searchResults, setSearchResults] = useState<any[]>([]);
  const [feeInr, setFeeInr] = useState('300');
  const [specs, setSpecs] = useState<any[]>([]);
  const [newDocName, setNewDocName] = useState('');
  const [newDocQual, setNewDocQual] = useState('MBBS, MD');
  const [newDocSpecId, setNewDocSpecId] = useState('');
  const [newDocRegNum, setNewDocRegNum] = useState('');
  const [newDocRegAuth, setNewDocRegAuth] = useState('Odisha Council of Medical Registration');
  const [newDocBio, setNewDocBio] = useState('');
  const [newDocPhoto, setNewDocPhoto] = useState<File | null>(null);
  const [editingDoc, setEditingDoc] = useState<any | null>(null);
  const [editDocName, setEditDocName] = useState('');
  const [editDocQual, setEditDocQual] = useState('');
  const [editDocRegNum, setEditDocRegNum] = useState('');
  const [editDocRegAuth, setEditDocRegAuth] = useState('');
  const [editDocBio, setEditDocBio] = useState('');
  const [editDocFeeInr, setEditDocFeeInr] = useState('300');
  const [uploadingDoctorId, setUploadingDoctorId] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  // Schedule form
  const [schedLocId, setSchedLocId] = useState('');
  const [recType, setRecType] = useState('weekly');
  const [selectedDays, setSelectedDays] = useState<number[]>([1, 3]);
  const [startTime, setStartTime] = useState('16:00');
  const [endTime, setEndTime] = useState('19:00');
  const [slotDuration, setSlotDuration] = useState('15');
  const [bookingMode, setBookingMode] = useState('combined');

  // Walk-in form
  const [walkLocId, setWalkLocId] = useState('');
  const [walkName, setWalkName] = useState('');
  const [walkAge, setWalkAge] = useState('Adult');

  async function loadAll() {
    setError(null);
    try {
      const [vd, sc, ap, sp] = await Promise.all([
        merchantFetch(`/merchant/businesses/${businessId}/visiting-doctors`),
        merchantFetch(`/merchant/businesses/${businessId}/doctor-schedules`),
        merchantFetch(`/merchant/businesses/${businessId}/appointments`),
        merchantFetch(`/healthcare/specializations`),
      ]);
      const specList = sp.data ?? [];
      setSpecs(specList);
      if (!newDocSpecId && specList.length > 0) setNewDocSpecId(specList[0].id);
      const docList = vd.data ?? [];
      setDoctors(docList);
      const approved = docList.filter((d: any) => d.association_status === 'approved');
      if (!schedLocId && approved.length > 0) setSchedLocId(approved[0].location_id);
      if (!walkLocId && approved.length > 0) setWalkLocId(approved[0].location_id);
      setSchedules(sc.data ?? []);
      setAppointments(ap.data ?? []);
    } catch (e: any) {
      setError(e.message);
    }
  }

  useEffect(() => {
    const timer = setTimeout(() => {
      void loadAll();
    }, 0);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [businessId]);

  async function handleSearchDoctors() {
    setError(null);
    try {
      const res = await merchantFetch(`/merchant/businesses/${businessId}/doctors/search?q=${encodeURIComponent(searchQuery)}`);
      setSearchResults(res.data ?? []);
    } catch (e: any) {
      setError(e.message);
    }
  }

  async function handleRequestAssociation(doctorId: string) {
    setMessage(null);
    setError(null);
    try {
      const feeMinor = Math.max(0, Math.round(Number(feeInr || '0') * 100));
      await merchantFetch(`/merchant/businesses/${businessId}/doctor-associations`, {
        method: 'POST',
        body: JSON.stringify({ doctor_id: doctorId, location_type: 'pharmacy', consultation_fee_minor: feeMinor }),
      });
      setMessage('Association request sent for doctor authorization.');
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  async function uploadMerchantDoctorPhoto(doctorId: string, file: File) {
    const token = typeof window !== 'undefined' ? localStorage.getItem('grepmind_merchant_token') : null;
    const form = new FormData();
    form.append('file', file);
    const res = await fetch(`/api/v1/merchant/businesses/${businessId}/doctors/${doctorId}/photo`, {
      method: 'POST',
      headers: token ? { Authorization: `Bearer ${token}` } : {},
      body: form,
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(body?.error?.message ?? 'Photo upload failed');
  }

  async function handleAddNewDoctor(e: React.FormEvent) {
    e.preventDefault();
    setMessage(null);
    setError(null);
    try {
      const feeMinor = Math.max(0, Math.round(Number(feeInr || '0') * 100));
      const res = await merchantFetch(`/merchant/businesses/${businessId}/doctors`, {
        method: 'POST',
        body: JSON.stringify({
          full_name: newDocName,
          qualifications: newDocQual,
          primary_specialization_id: newDocSpecId,
          registration_number: newDocRegNum,
          registration_authority: newDocRegAuth,
          bio: newDocBio,
          location_type: 'pharmacy',
          consultation_fee_minor: feeMinor,
        }),
      });
      const createdDocId = res?.data?.doctor_id;
      if (createdDocId && newDocPhoto) {
        await uploadMerchantDoctorPhoto(createdDocId, newDocPhoto);
      }
      setNewDocName('');
      setNewDocRegNum('');
      setNewDocBio('');
      setNewDocPhoto(null);
      setMessage('Doctor submitted for Admin verification & location approval.');
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  function openEditMerchantDoctor(d: any) {
    setEditingDoc(d);
    setEditDocName(d.doctor_name ?? '');
    setEditDocQual(d.qualifications ?? '');
    setEditDocRegNum(d.registration_number ?? '');
    setEditDocRegAuth(d.registration_authority ?? '');
    setEditDocBio(d.bio ?? '');
    setEditDocFeeInr(String(Math.round((d.consultation_fee_minor ?? 0) / 100)));
  }

  async function handleSaveMerchantDoctor(e: React.FormEvent) {
    e.preventDefault();
    if (!editingDoc) return;
    setMessage(null);
    setError(null);
    try {
      const isVerified = editingDoc.verification_status === 'verified';
      const payload: Record<string, any> = {
        bio: editDocBio,
        consultation_fee_minor: Math.max(0, Math.round(Number(editDocFeeInr || '0') * 100)),
      };
      if (!isVerified) {
        payload.full_name = editDocName;
        payload.qualifications = editDocQual;
        payload.registration_number = editDocRegNum;
        payload.registration_authority = editDocRegAuth;
      }
      await merchantFetch(`/merchant/businesses/${businessId}/doctors/${editingDoc.doctor_id}`, {
        method: 'PATCH',
        body: JSON.stringify(payload),
      });
      setEditingDoc(null);
      setMessage('Doctor profile updated.');
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  async function handleMerchantPhotoChange(doctorId: string, file: File | null) {
    if (!file) return;
    setUploadingDoctorId(doctorId);
    setMessage(null);
    setError(null);
    try {
      await uploadMerchantDoctorPhoto(doctorId, file);
      setMessage('Doctor photo uploaded.');
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    } finally {
      setUploadingDoctorId(null);
    }
  }

  async function handleDeleteMerchantDoctor(doctorId: string, name: string) {
    if (!window.confirm(`Remove "${name}" from ${businessName}?`)) return;
    setMessage(null);
    setError(null);
    try {
      await merchantFetch(`/merchant/businesses/${businessId}/doctors/${doctorId}`, { method: 'DELETE' });
      setMessage('Doctor removed from business.');
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  async function handleCreateSchedule(e: React.FormEvent) {
    e.preventDefault();
    setMessage(null);
    setError(null);
    try {
      const res = await merchantFetch(`/merchant/businesses/${businessId}/doctor-schedules`, {
        method: 'POST',
        body: JSON.stringify({
          doctor_location_id: schedLocId,
          recurrence_type: recType,
          weekdays: selectedDays,
          start_time: startTime,
          end_time: endTime,
          slot_duration_mins: Number(slotDuration || '15'),
          booking_mode: bookingMode,
        }),
      });
      setMessage(`Schedule saved and ${res.data?.slots_created ?? 0} Asia/Kolkata slots materialized.`);
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  async function handleStatusChange(reqId: string, status: string) {
    setMessage(null);
    setError(null);
    try {
      await merchantFetch(`/merchant/businesses/${businessId}/appointments/${reqId}/status`, {
        method: 'PATCH',
        body: JSON.stringify({ status }),
      });
      setMessage(`Appointment updated to ${status.replace('_', ' ')}.`);
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  async function handleWalkIn(e: React.FormEvent) {
    e.preventDefault();
    setMessage(null);
    setError(null);
    try {
      const res = await merchantFetch(`/merchant/businesses/${businessId}/appointments/walk-in`, {
        method: 'POST',
        body: JSON.stringify({
          doctor_location_id: walkLocId,
          patient_name: walkName,
          patient_age_group: walkAge,
        }),
      });
      setWalkName('');
      setMessage(`Walk-in token #${res.data?.queue_token_number ?? ''} issued.`);
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  const approvedDoctors = doctors.filter((d) => d.association_status === 'approved');
  const completedCount = appointments.filter((a) => a.status === 'completed').length;

  return (
    <div className="space-y-6">
      {/* Dark Metallic Teal Header matching Screenshot 1 */}
      <div className="rounded-2xl bg-[#00545B] p-6 text-white shadow-sm">
        <p className="text-xs font-semibold uppercase tracking-wider text-[#B8EFEB]">Pharmacy &amp; Visiting Doctors</p>
        <h2 className="mt-1 text-2xl font-bold">{businessName}</h2>
        <div className="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-4">
          {[
            ['Visiting doctors', approvedDoctors.length],
            ['Active schedules', schedules.filter((s) => s.is_active).length],
            ['Appointments', appointments.length],
            ['Completed', completedCount],
          ].map(([label, val]) => (
            <div key={String(label)} className="rounded-xl bg-white/95 p-3.5 text-[#102A33]">
              <p className="text-xs font-medium text-[#607680]">{label}</p>
              <p className="mt-1 text-2xl font-bold text-[#00545B]">{val}</p>
            </div>
          ))}
        </div>
      </div>

      {message && <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">{message}</div>}
      {error && <div className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">{error}</div>}

      <div className="flex flex-wrap gap-2">
        {(
          [
            ['doctors', 'Visiting Doctors'],
            ['schedules', 'Doctor Schedules'],
            ['appointments', 'Appointments'],
            ['walkin', 'Patient Queue (Walk-in)'],
          ] as [SubTab, string][]
        ).map(([id, label]) => (
          <button
            key={id}
            onClick={() => setSubTab(id)}
            className={`rounded-xl px-4 py-2 text-sm font-semibold ${
              subTab === id ? 'bg-[#00545B] text-white' : 'border border-slate-200 bg-white text-slate-700'
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      {subTab === 'doctors' && (
        <div className="space-y-4">
          {editable && (
            <div className="rounded-2xl border border-slate-200 bg-white p-5 space-y-3">
              <p className="text-sm font-semibold text-slate-900">Invite Verified Doctor to {businessName}</p>
              <div className="flex flex-wrap gap-2">
                <input placeholder="Search by doctor name or reg. no." value={searchQuery} onChange={(e) => setSearchQuery(e.target.value)} className="flex-1 rounded-xl border border-slate-200 px-3 py-2 text-sm" />
                <input placeholder="Fee (₹)" value={feeInr} onChange={(e) => setFeeInr(e.target.value)} className="w-28 rounded-xl border border-slate-200 px-3 py-2 text-sm" />
                <button onClick={() => void handleSearchDoctors()} className="rounded-xl bg-[#00545B] px-4 py-2 text-sm font-semibold text-white">Search</button>
              </div>
              {searchResults.length > 0 && (
                <div className="divide-y divide-slate-100 rounded-xl border border-slate-200">
                  {searchResults.map((d) => (
                    <div key={d.id} className="flex items-center justify-between p-3 text-sm">
                      <div>
                        <p className="font-semibold text-slate-900">{d.full_name} · {d.qualifications}</p>
                        <p className="text-xs text-slate-500">{d.specialization_name_en} · Reg: {d.registration_number}</p>
                      </div>
                      <button onClick={() => void handleRequestAssociation(d.id)} className="rounded-lg bg-teal-700 px-3 py-1.5 text-xs font-semibold text-white">Request Link</button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}

          {editable && (
            <form onSubmit={handleAddNewDoctor} className="rounded-2xl border border-slate-200 bg-white p-5 space-y-3">
              <p className="text-sm font-semibold text-slate-900">Add New Doctor Profile (Pending Admin Verification)</p>
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
                <input required placeholder="Doctor Full Name" value={newDocName} onChange={(e) => setNewDocName(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
                <input required placeholder="Qualifications (e.g. MBBS, MD)" value={newDocQual} onChange={(e) => setNewDocQual(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
                <select value={newDocSpecId} onChange={(e) => setNewDocSpecId(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm">
                  {specs.map((s) => (
                    <option key={s.id} value={s.id}>{s.name_en}</option>
                  ))}
                </select>
                <input required placeholder="Registration Number" value={newDocRegNum} onChange={(e) => setNewDocRegNum(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
                <input required placeholder="Registration Authority" value={newDocRegAuth} onChange={(e) => setNewDocRegAuth(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
                <input placeholder="Fee (₹)" value={feeInr} onChange={(e) => setFeeInr(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
                <input placeholder="Short Bio / Notes" value={newDocBio} onChange={(e) => setNewDocBio(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm sm:col-span-2" />
                <input type="file" accept="image/png,image/jpeg,image/webp" onChange={(e) => setNewDocPhoto(e.target.files?.[0] ?? null)} className="rounded-xl border border-slate-200 px-3 py-1.5 text-xs" />
              </div>
              <button type="submit" className="rounded-xl bg-[#00545B] px-4 py-2 text-sm font-semibold text-white">Add Doctor</button>
            </form>
          )}

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {doctors.map((d) => (
              <div key={d.location_id} className="rounded-2xl border border-slate-200 bg-white p-4 space-y-2">
                <div className="flex items-start justify-between gap-2">
                  <div className="flex items-center gap-3">
                    {d.profile_photo_url ? (
                      <img src={d.profile_photo_url} alt={d.doctor_name} className="h-10 w-10 rounded-full object-cover border border-slate-200" />
                    ) : (
                      <div className="flex h-10 w-10 items-center justify-center rounded-full bg-teal-50 text-xs font-bold text-[#00545B]">
                        {(d.doctor_name ?? 'D').slice(0, 2).toUpperCase()}
                      </div>
                    )}
                    <div>
                      <p className="font-semibold text-slate-900">{d.doctor_name}</p>
                      <p className="text-xs text-slate-600">{d.specialization_name_en} · {d.qualifications}</p>
                    </div>
                  </div>
                  <span className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${d.association_status === 'approved' ? 'bg-emerald-50 text-emerald-700' : 'bg-amber-50 text-amber-800'}`}>
                    {d.association_status}
                  </span>
                </div>
                <p className="text-sm font-semibold text-[#00545B]">₹{Math.round((d.consultation_fee_minor ?? 0) / 100)} · Pay at location</p>
                {editable && (
                  <div className="flex flex-wrap gap-2 pt-1">
                    {d.created_by_me && (
                      <>
                        <button onClick={() => openEditMerchantDoctor(d)} className="rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-semibold text-slate-700">Edit</button>
                        <label className="cursor-pointer rounded-lg border border-teal-200 bg-teal-50 px-2.5 py-1 text-xs font-semibold text-[#00545B]">
                          {uploadingDoctorId === d.doctor_id ? 'Uploading…' : 'Photo'}
                          <input type="file" accept="image/png,image/jpeg,image/webp" className="hidden" onChange={(e) => void handleMerchantPhotoChange(d.doctor_id, e.target.files?.[0] ?? null)} />
                        </label>
                      </>
                    )}
                    <button onClick={() => void handleDeleteMerchantDoctor(d.doctor_id, d.doctor_name)} className="rounded-lg border border-rose-200 px-2.5 py-1 text-xs font-semibold text-rose-700">Remove</button>
                  </div>
                )}
              </div>
            ))}
          </div>

          {editingDoc && (
            <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
              <form onSubmit={handleSaveMerchantDoctor} className="w-full max-w-md space-y-3 rounded-2xl bg-white p-6 shadow-xl">
                <h3 className="text-lg font-bold text-slate-900">Edit Doctor Profile</h3>
                {editingDoc.verification_status === 'verified' && (
                  <p className="text-xs text-amber-700">Verified credentials are locked by Admin; you can update bio and consultation fee.</p>
                )}
                <input disabled={editingDoc.verification_status === 'verified'} required placeholder="Full Name" value={editDocName} onChange={(e) => setEditDocName(e.target.value)} className="w-full rounded-xl border border-slate-200 px-3 py-2 text-sm disabled:bg-slate-100" />
                <input disabled={editingDoc.verification_status === 'verified'} required placeholder="Qualifications" value={editDocQual} onChange={(e) => setEditDocQual(e.target.value)} className="w-full rounded-xl border border-slate-200 px-3 py-2 text-sm disabled:bg-slate-100" />
                <input disabled={editingDoc.verification_status === 'verified'} required placeholder="Registration Number" value={editDocRegNum} onChange={(e) => setEditDocRegNum(e.target.value)} className="w-full rounded-xl border border-slate-200 px-3 py-2 text-sm disabled:bg-slate-100" />
                <input disabled={editingDoc.verification_status === 'verified'} required placeholder="Registration Authority" value={editDocRegAuth} onChange={(e) => setEditDocRegAuth(e.target.value)} className="w-full rounded-xl border border-slate-200 px-3 py-2 text-sm disabled:bg-slate-100" />
                <input type="number" min="0" placeholder="Fee (₹)" value={editDocFeeInr} onChange={(e) => setEditDocFeeInr(e.target.value)} className="w-full rounded-xl border border-slate-200 px-3 py-2 text-sm" />
                <textarea rows={2} placeholder="Bio / notes" value={editDocBio} onChange={(e) => setEditDocBio(e.target.value)} className="w-full rounded-xl border border-slate-200 px-3 py-2 text-sm" />
                <div className="flex justify-end gap-2 pt-2">
                  <button type="button" onClick={() => setEditingDoc(null)} className="rounded-xl border border-slate-200 px-4 py-2 text-sm font-semibold text-slate-700">Cancel</button>
                  <button type="submit" className="rounded-xl bg-[#00545B] px-4 py-2 text-sm font-semibold text-white">Save</button>
                </div>
              </form>
            </div>
          )}
        </div>
      )}

      {subTab === 'schedules' && (
        <div className="space-y-4">
          {editable && approvedDoctors.length > 0 && (
            <form onSubmit={handleCreateSchedule} className="space-y-3 rounded-2xl border border-slate-200 bg-white p-5">
              <p className="text-sm font-semibold text-slate-900">Add Schedule Rule (Asia/Kolkata · Cross-Location Conflict Protected)</p>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <select value={schedLocId} onChange={(e) => setSchedLocId(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm">
                  {approvedDoctors.map((d) => (
                    <option key={d.location_id} value={d.location_id}>{d.doctor_name}</option>
                  ))}
                </select>
                <select value={recType} onChange={(e) => setRecType(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm">
                  <option value="weekly">Weekly</option>
                  <option value="alternate_week">Alternate Week</option>
                  <option value="monthly">Monthly</option>
                  <option value="specific_date">Specific Date</option>
                </select>
                <select value={bookingMode} onChange={(e) => setBookingMode(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm">
                  <option value="combined">Combined (Appointment + Walk-in)</option>
                  <option value="appointment_only">Appointment Only</option>
                  <option value="walk_in_only">Walk-in Only</option>
                </select>
              </div>
              <div className="flex flex-wrap gap-2">
                {WEEKDAY_LABELS.map((lbl, idx) => {
                  const active = selectedDays.includes(idx);
                  return (
                    <button
                      type="button"
                      key={lbl}
                      onClick={() => setSelectedDays((prev) => (prev.includes(idx) ? prev.filter((x) => x !== idx) : [...prev, idx]))}
                      className={`rounded-lg px-3 py-1.5 text-xs font-semibold ${active ? 'bg-[#00545B] text-white' : 'bg-slate-100 text-slate-700'}`}
                    >
                      {lbl}
                    </button>
                  );
                })}
              </div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-4">
                <input type="time" value={startTime} onChange={(e) => setStartTime(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
                <input type="time" value={endTime} onChange={(e) => setEndTime(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
                <input type="number" min={5} max={120} value={slotDuration} onChange={(e) => setSlotDuration(e.target.value)} placeholder="Slot mins" className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
                <button type="submit" className="rounded-xl bg-[#00545B] px-4 py-2 text-sm font-semibold text-white">Save &amp; Generate Slots</button>
              </div>
            </form>
          )}
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {schedules.map((s) => (
              <div key={s.id} className="rounded-2xl border border-slate-200 bg-white p-4 text-sm">
                <p className="font-semibold text-slate-900">{s.doctor_name}</p>
                <p className="text-xs text-teal-700">{s.recurrence_type} · {s.start_time} – {s.end_time} IST · {s.slot_duration_mins} min slots</p>
                <p className="mt-1 text-xs text-slate-500">Mode: {s.booking_mode}</p>
              </div>
            ))}
          </div>
        </div>
      )}

      {subTab === 'appointments' && (
        <div className="space-y-3">
          {appointments.map((ap) => (
            <div key={ap.id} className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white p-4 text-sm">
              <div>
                <p className="font-semibold text-slate-900">
                  {ap.queue_token_number ? `#${ap.queue_token_number} · ` : ''}{ap.patient_name || 'Patient'} — {ap.doctor_name}
                </p>
                <p className="text-xs text-slate-600">{ap.local_date_label || 'Walk-in'} · {ap.booking_channel} · Status: <strong>{ap.status}</strong></p>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {ap.status === 'requested' && (
                  <>
                    <button onClick={() => void handleStatusChange(ap.id, 'accepted')} className="rounded-lg bg-[#00545B] px-3 py-1 text-xs font-semibold text-white">Confirm</button>
                    <button onClick={() => void handleStatusChange(ap.id, 'declined')} className="rounded-lg border border-rose-200 px-3 py-1 text-xs font-semibold text-rose-700">Reject</button>
                  </>
                )}
                {ap.status === 'accepted' && (
                  <>
                    <button onClick={() => void handleStatusChange(ap.id, 'checked_in')} className="rounded-lg bg-teal-700 px-3 py-1 text-xs font-semibold text-white">Check In</button>
                    <button onClick={() => void handleStatusChange(ap.id, 'no_show')} className="rounded-lg border border-slate-200 px-3 py-1 text-xs font-semibold text-slate-700">No-Show</button>
                  </>
                )}
                {ap.status === 'checked_in' && (
                  <button onClick={() => void handleStatusChange(ap.id, 'in_progress')} className="rounded-lg bg-teal-700 px-3 py-1 text-xs font-semibold text-white">Start Consult</button>
                )}
                {ap.status === 'in_progress' && (
                  <button onClick={() => void handleStatusChange(ap.id, 'completed')} className="rounded-lg bg-emerald-700 px-3 py-1 text-xs font-semibold text-white">Complete</button>
                )}
              </div>
            </div>
          ))}
        </div>
      )}

      {subTab === 'walkin' && (
        <form onSubmit={handleWalkIn} className="grid grid-cols-1 gap-3 rounded-2xl border border-slate-200 bg-white p-5 sm:grid-cols-4">
          <select value={walkLocId} onChange={(e) => setWalkLocId(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm">
            {approvedDoctors.map((d) => (
              <option key={d.location_id} value={d.location_id}>{d.doctor_name}</option>
            ))}
          </select>
          <input required placeholder="Walk-in Patient Name" value={walkName} onChange={(e) => setWalkName(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
          <select value={walkAge} onChange={(e) => setWalkAge(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm">
            <option value="Child">Child</option>
            <option value="Adult">Adult</option>
            <option value="Senior">Senior</option>
          </select>
          <button type="submit" className="rounded-xl bg-[#00545B] px-4 py-2 text-sm font-semibold text-white">Issue Walk-in Token</button>
        </form>
      )}
    </div>
  );
}
