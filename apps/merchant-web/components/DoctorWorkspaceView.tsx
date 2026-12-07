'use client';

import React, { useEffect, useState } from 'react';

type DocTab = 'profile' | 'locations' | 'invitations' | 'schedules' | 'appointments' | 'history';

async function docFetch(path: string, init?: RequestInit) {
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

export default function DoctorWorkspaceView() {
  const [tab, setTab] = useState<DocTab>('profile');
  const [loading, setLoading] = useState(true);
  const [profile, setProfile] = useState<any | null>(null);
  const [locations, setLocations] = useState<any[]>([]);
  const [schedules, setSchedules] = useState<any[]>([]);
  const [appointments, setAppointments] = useState<any[]>([]);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  // Profile edit form
  const [bio, setBio] = useState('');
  const [expYears, setExpYears] = useState('');
  const [languages, setLanguages] = useState('English, Odia');
  const [opStatus, setOpStatus] = useState('active');

  // Schedule form
  const [locId, setLocId] = useState('');
  const [recType, setRecType] = useState('weekly');
  const [weekdays, setWeekdays] = useState<number[]>([1, 3, 5]);
  const [startTime, setStartTime] = useState('16:00');
  const [endTime, setEndTime] = useState('19:00');
  const [duration, setDuration] = useState('15');
  const [bookingMode, setBookingMode] = useState('combined');

  // Unavailability form
  const [unavailDate, setUnavailDate] = useState('');
  const [unavailReason, setUnavailReason] = useState('');

  async function loadAll() {
    setLoading(true);
    setError(null);
    try {
      const [pr, lo, sc, ap] = await Promise.all([
        docFetch('/doctor/me/profile'),
        docFetch('/doctor/me/locations'),
        docFetch('/doctor/me/schedules'),
        docFetch('/doctor/me/appointments'),
      ]);
      const p = pr.data;
      setProfile(p);
      setBio(p?.bio ?? '');
      setExpYears(p?.experience_years ? String(p.experience_years) : '');
      setLanguages((p?.languages_spoken ?? ['English', 'Odia']).join(', '));
      setOpStatus(p?.operational_status ?? 'active');

      const locList = lo.data ?? [];
      setLocations(locList);
      const firstApproved = locList.find((l: any) => l.association_status === 'approved');
      if (!locId && firstApproved) setLocId(firstApproved.location_id);

      setSchedules(sc.data ?? []);
      setAppointments(ap.data ?? []);
    } catch (e: any) {
      setError(e.message);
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

  async function handleSaveProfile(e: React.FormEvent) {
    e.preventDefault();
    setMessage(null);
    setError(null);
    try {
      const langs = languages
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean);
      await docFetch('/doctor/me/profile', {
        method: 'PATCH',
        body: JSON.stringify({
          bio,
          operational_status: opStatus,
          ...(expYears ? { experience_years: Number(expYears) } : {}),
          ...(langs.length > 0 ? { languages_spoken: langs } : {}),
        }),
      });
      setMessage('Doctor profile updated.');
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  async function handlePhotoUpload(file: File | null) {
    if (!file) return;
    setMessage(null);
    setError(null);
    try {
      const token = typeof window !== 'undefined' ? localStorage.getItem('grepmind_merchant_token') : null;
      const form = new FormData();
      form.append('file', file);
      const res = await fetch('/api/v1/doctor/me/photo', {
        method: 'POST',
        headers: token ? { Authorization: `Bearer ${token}` } : {},
        body: form,
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body?.error?.message ?? 'Photo upload failed');
      setMessage('Profile photo uploaded.');
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  async function handleRemovePhoto() {
    setMessage(null);
    setError(null);
    try {
      await docFetch('/doctor/me/photo', { method: 'DELETE' });
      setMessage('Profile photo removed.');
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  async function handleRespondInvite(locationId: string, action: 'accept' | 'reject') {
    setMessage(null);
    setError(null);
    try {
      await docFetch(`/doctor/me/associations/${locationId}/respond`, {
        method: 'POST',
        body: JSON.stringify({ action }),
      });
      setMessage(action === 'accept' ? 'Invitation accepted (queued for Admin approval).' : 'Invitation declined.');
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
      const res = await docFetch('/doctor/me/schedules', {
        method: 'POST',
        body: JSON.stringify({
          doctor_location_id: locId,
          recurrence_type: recType,
          weekdays,
          start_time: startTime,
          end_time: endTime,
          slot_duration_mins: Number(duration || '15'),
          booking_mode: bookingMode,
        }),
      });
      setMessage(`Schedule saved (${res.data?.slots_created ?? 0} Asia/Kolkata slots created).`);
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  async function handleMarkUnavailable(e: React.FormEvent) {
    e.preventDefault();
    setMessage(null);
    setError(null);
    try {
      await docFetch('/doctor/me/schedule-exceptions', {
        method: 'POST',
        body: JSON.stringify({
          doctor_location_id: locId,
          exception_date: unavailDate,
          exception_type: 'unavailable',
          reason: unavailReason,
        }),
      });
      setMessage('Temporary unavailability recorded.');
      setUnavailReason('');
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  async function handleApptStatus(reqId: string, status: string) {
    setMessage(null);
    setError(null);
    try {
      await docFetch(`/doctor/me/appointments/${reqId}/status`, {
        method: 'PATCH',
        body: JSON.stringify({ status }),
      });
      setMessage(`Appointment updated to ${status}.`);
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  }

  if (loading) {
    return <div className="rounded-2xl border border-slate-200 bg-white p-6 text-sm text-slate-600">Loading Doctor Workspace…</div>;
  }

  if (!profile) {
    return (
      <div className="rounded-2xl border border-slate-200 bg-white p-6 space-y-2">
        <h3 className="text-base font-bold text-slate-900">Doctor Self-Service Workspace</h3>
        <p className="text-sm text-slate-600">{error ?? 'No doctor profile is linked to this phone account.'}</p>
      </div>
    );
  }

  const pendingInvites = locations.filter((l) => l.association_status === 'pending_doctor_consent');
  const approvedLocs = locations.filter((l) => l.association_status === 'approved');
  const activeAppts = appointments.filter((a) => ['requested', 'accepted', 'checked_in', 'in_progress', 'rescheduled'].includes(a.status));
  const historyAppts = appointments.filter((a) => !['requested', 'accepted', 'checked_in', 'in_progress', 'rescheduled'].includes(a.status));

  return (
    <div className="space-y-6">
      <div className="rounded-2xl bg-[#00545B] p-6 text-white shadow-sm">
        <div className="flex items-center gap-4">
          {profile.profile_photo_url ? (
            <img src={profile.profile_photo_url} alt={profile.full_name} className="h-14 w-14 rounded-full object-cover border-2 border-white/40" />
          ) : (
            <div className="flex h-14 w-14 items-center justify-center rounded-full bg-white/15 text-lg font-bold">
              {(profile.full_name ?? 'D').slice(0, 2).toUpperCase()}
            </div>
          )}
          <div>
            <p className="text-xs font-semibold uppercase tracking-wider text-[#B8EFEB]">Doctor Self-Service Workspace</p>
            <h2 className="text-2xl font-bold">{profile.full_name}</h2>
            <p className="text-xs text-[#EAF7F7]">
              {profile.qualifications} · Reg: {profile.registration_number} ({profile.verification_status})
            </p>
          </div>
        </div>
        <div className="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-4">
          {[
            ['Active appointments', activeAppts.length],
            ['Consultation locations', approvedLocs.length],
            ['Pending invitations', pendingInvites.length],
            ['Completed', appointments.filter((a) => a.status === 'completed').length],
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
            ['profile', 'My Profile'],
            ['locations', 'Locations'],
            ['invitations', `Invitations (${pendingInvites.length})`],
            ['schedules', 'Schedules & Leave'],
            ['appointments', `Appointments (${activeAppts.length})`],
            ['history', `History (${historyAppts.length})`],
          ] as [DocTab, string][]
        ).map(([id, label]) => (
          <button
            key={id}
            onClick={() => setTab(id)}
            className={`rounded-xl px-4 py-2 text-sm font-semibold ${
              tab === id ? 'bg-[#00545B] text-white' : 'border border-slate-200 bg-white text-slate-700'
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      {tab === 'profile' && (
        <form onSubmit={handleSaveProfile} className="rounded-2xl border border-slate-200 bg-white p-5 space-y-4">
          <div className="flex flex-wrap items-center gap-3">
            <label className="cursor-pointer rounded-xl border border-teal-200 bg-teal-50 px-4 py-2 text-xs font-semibold text-[#00545B]">
              Upload Photo
              <input type="file" accept="image/png,image/jpeg,image/webp" className="hidden" onChange={(e) => void handlePhotoUpload(e.target.files?.[0] ?? null)} />
            </label>
            {profile.profile_photo_url && (
              <button type="button" onClick={() => void handleRemovePhoto()} className="rounded-xl border border-rose-200 px-4 py-2 text-xs font-semibold text-rose-700">
                Remove Photo
              </button>
            )}
            <span className="text-xs text-amber-700">Verified credentials ({profile.registration_number}) are locked to Admin review.</span>
          </div>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <select value={opStatus} onChange={(e) => setOpStatus(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm">
              <option value="active">Active</option>
              <option value="unavailable">Temporarily Unavailable</option>
            </select>
            <input type="number" min="0" placeholder="Experience (years)" value={expYears} onChange={(e) => setExpYears(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            <input placeholder="Languages (English, Odia)" value={languages} onChange={(e) => setLanguages(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
          </div>
          <textarea rows={3} placeholder="Bio" value={bio} onChange={(e) => setBio(e.target.value)} className="w-full rounded-xl border border-slate-200 px-3 py-2 text-sm" />
          <button type="submit" className="rounded-xl bg-[#00545B] px-5 py-2 text-sm font-semibold text-white">Save Profile</button>
        </form>
      )}

      {tab === 'locations' && (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {locations.map((l) => (
            <div key={l.location_id} className="rounded-2xl border border-slate-200 bg-white p-4">
              <p className="font-semibold text-slate-900">{l.business_name}</p>
              <p className="text-xs text-slate-600">{l.locality}, {l.city} · {l.location_type}</p>
              <p className="mt-1 text-xs font-semibold text-[#00545B]">{l.association_status} · ₹{Math.round((l.consultation_fee_minor ?? 0) / 100)}</p>
            </div>
          ))}
        </div>
      )}

      {tab === 'invitations' && (
        <div className="space-y-3">
          {pendingInvites.length === 0 ? (
            <div className="rounded-2xl border border-slate-200 bg-white p-6 text-sm text-slate-500">No pending pharmacy invitations.</div>
          ) : (
            pendingInvites.map((inv) => (
              <div key={inv.location_id} className="flex items-center justify-between rounded-2xl border border-slate-200 bg-white p-4">
                <div>
                  <p className="font-semibold text-slate-900">{inv.business_name}</p>
                  <p className="text-xs text-slate-600">{inv.locality}, {inv.city} · ₹{Math.round((inv.consultation_fee_minor ?? 0) / 100)}</p>
                </div>
                <div className="flex gap-2">
                  <button onClick={() => void handleRespondInvite(inv.location_id, 'accept')} className="rounded-lg bg-[#00545B] px-3 py-1.5 text-xs font-semibold text-white">Accept</button>
                  <button onClick={() => void handleRespondInvite(inv.location_id, 'reject')} className="rounded-lg border border-rose-200 px-3 py-1.5 text-xs font-semibold text-rose-700">Decline</button>
                </div>
              </div>
            ))
          )}
        </div>
      )}

      {tab === 'schedules' && (
        <div className="space-y-4">
          <form onSubmit={handleCreateSchedule} className="rounded-2xl border border-slate-200 bg-white p-5 space-y-3">
            <p className="text-sm font-semibold text-slate-900">Create Schedule Rule (Asia/Kolkata)</p>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
              <select value={locId} onChange={(e) => setLocId(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm">
                {approvedLocs.map((l) => (
                  <option key={l.location_id} value={l.location_id}>{l.business_name}</option>
                ))}
              </select>
              <select value={recType} onChange={(e) => setRecType(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm">
                <option value="weekly">Weekly</option>
                <option value="alternate_week">Alternate Week</option>
                <option value="monthly">Monthly</option>
              </select>
              <select value={bookingMode} onChange={(e) => setBookingMode(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm">
                <option value="combined">Combined</option>
                <option value="appointment_only">Appointment Only</option>
                <option value="walk_in_only">Walk-in Only</option>
              </select>
            </div>
            <div className="flex flex-wrap gap-1.5">
              {WEEKDAY_LABELS.map((lbl, idx) => (
                <button
                  type="button"
                  key={lbl}
                  onClick={() => setWeekdays((prev) => (prev.includes(idx) ? prev.filter((x) => x !== idx) : [...prev, idx]))}
                  className={`rounded-lg px-3 py-1 text-xs font-semibold ${weekdays.includes(idx) ? 'bg-[#00545B] text-white' : 'border border-slate-200 text-slate-700'}`}
                >
                  {lbl}
                </button>
              ))}
            </div>
            <div className="grid grid-cols-3 gap-2">
              <input value={startTime} onChange={(e) => setStartTime(e.target.value)} placeholder="16:00" className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
              <input value={endTime} onChange={(e) => setEndTime(e.target.value)} placeholder="19:00" className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
              <input value={duration} onChange={(e) => setDuration(e.target.value)} placeholder="15" className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
            </div>
            <button type="submit" className="rounded-xl bg-[#00545B] px-4 py-2 text-sm font-semibold text-white">Save Schedule</button>
          </form>

          <form onSubmit={handleMarkUnavailable} className="rounded-2xl border border-slate-200 bg-white p-5 space-y-3">
            <p className="text-sm font-semibold text-slate-900">Temporary Unavailability</p>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
              <input type="date" required value={unavailDate} onChange={(e) => setUnavailDate(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm" />
              <input placeholder="Reason" value={unavailReason} onChange={(e) => setUnavailReason(e.target.value)} className="rounded-xl border border-slate-200 px-3 py-2 text-sm sm:col-span-2" />
            </div>
            <button type="submit" className="rounded-xl border border-rose-200 px-4 py-2 text-sm font-semibold text-rose-700">Mark Unavailable</button>
          </form>

          <div className="space-y-2">
            {schedules.map((s) => (
              <div key={s.id} className="rounded-xl border border-slate-200 bg-white p-4 text-sm">
                <p className="font-semibold text-slate-900">{s.business_name}</p>
                <p className="text-xs text-slate-600">{s.recurrence_type} · {s.start_time}–{s.end_time} IST · {s.booking_mode}</p>
              </div>
            ))}
          </div>
        </div>
      )}

      {tab === 'appointments' && (
        <div className="space-y-2">
          {activeAppts.map((a) => (
            <div key={a.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white p-4 text-sm">
              <div>
                <p className="font-semibold text-slate-900">{a.patient_name || 'Patient'} · {a.business_name}</p>
                <p className="text-xs text-slate-600">{a.local_date_label ?? 'Walk-in'} · {a.status}</p>
              </div>
              <div className="flex gap-2">
                {a.status === 'requested' && (
                  <>
                    <button onClick={() => void handleApptStatus(a.id, 'accepted')} className="rounded-lg bg-[#00545B] px-3 py-1 text-xs font-semibold text-white">Accept</button>
                    <button onClick={() => void handleApptStatus(a.id, 'rejected')} className="rounded-lg border border-rose-200 px-3 py-1 text-xs font-semibold text-rose-700">Reject</button>
                  </>
                )}
                {(a.status === 'accepted' || a.status === 'rescheduled') && (
                  <button onClick={() => void handleApptStatus(a.id, 'checked_in')} className="rounded-lg bg-teal-700 px-3 py-1 text-xs font-semibold text-white">Check In</button>
                )}
                {a.status === 'checked_in' && (
                  <button onClick={() => void handleApptStatus(a.id, 'in_progress')} className="rounded-lg bg-teal-700 px-3 py-1 text-xs font-semibold text-white">Start</button>
                )}
                {a.status === 'in_progress' && (
                  <button onClick={() => void handleApptStatus(a.id, 'completed')} className="rounded-lg bg-emerald-700 px-3 py-1 text-xs font-semibold text-white">Complete</button>
                )}
              </div>
            </div>
          ))}
        </div>
      )}

      {tab === 'history' && (
        <div className="space-y-2">
          {historyAppts.map((a) => (
            <div key={a.id} className="rounded-xl border border-slate-200 bg-white p-4 text-sm">
              <p className="font-semibold text-slate-900">{a.patient_name || 'Patient'} · {a.business_name}</p>
              <p className="text-xs text-slate-600">{a.local_date_label ?? 'Walk-in'} · {a.status}</p>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
