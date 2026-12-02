'use client';

import { useEffect, useState, type FormEvent } from 'react';
import { merchantApi } from '../lib/api';

type Slot = { id: string; starts_at: string; local_starts_at: string; local_ends_at: string; capacity: number; booked_count: number; status: string };
type Schedule = { time_zone: string; slots: Slot[]; exceptions: { is_closed: boolean; opens_at?: string; closes_at?: string; note?: string }[] };

export function AppointmentAvailability({ businessId, editable }: { businessId: string; editable: boolean }) {
  const [date, setDate] = useState(() => new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Kolkata' }).format(new Date()));
  const [schedule, setSchedule] = useState<Schedule>();
  const [editing, setEditing] = useState<Slot>();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const [revision, setRevision] = useState(0);
  const [exceptionMode, setExceptionMode] = useState('regular');
  const [nowMs, setNowMs] = useState(0);
  useEffect(() => { queueMicrotask(() => setNowMs(Date.now())); }, [schedule]);
  const base = `/merchant/businesses/${encodeURIComponent(businessId)}`;
  useEffect(() => {
    if (!date) return;
    const controller = new AbortController();
    void merchantApi<Schedule>(`${base}/availability?from=${encodeURIComponent(date)}&to=${encodeURIComponent(date)}`, { signal: controller.signal })
      .then(data => {
        if (controller.signal.aborted) return;
        setSchedule(data);
        const exception = data.exceptions[0];
        setExceptionMode(exception?.is_closed ? 'closed' : exception?.opens_at ? 'custom' : 'regular');
      })
      .catch(reason => { if (!controller.signal.aborted) setError(reason.message || 'Could not load appointment availability.'); });
    return () => controller.abort();
  }, [base, date, revision]);

  async function save(path: string, method: string, data: unknown) {
    setPending(true); setError('');
    try {
      await merchantApi(path, { method, body: JSON.stringify(data) });
      setEditing(undefined);
      setRevision(value => value + 1);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not save availability.');
    } finally { setPending(false); }
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const path = `${base}/availability-slots${editing ? '/' + encodeURIComponent(editing.id) : ''}`;
    void save(path, editing ? 'PATCH' : 'POST', {
      date, starts_at: form.get('start'), ends_at: form.get('end'), capacity: Number(form.get('capacity')),
    });
  }

  return (
    <section className="space-y-4 rounded-2xl bg-surface p-5 shadow-card">
      <h2 className="font-semibold">Appointment availability</h2>
      <label className="block text-sm">Date {schedule?.time_zone && `(${schedule.time_zone})`}
        <input className="ml-2 rounded border border-borderMuted p-2" type="date" value={date} disabled={pending}
          onChange={event => { setDate(event.target.value); setSchedule(undefined); setEditing(undefined); setError(''); }} />
      </label>
      {error && <p role="alert" className="text-sm text-rose-700">{error}</p>}
      {!schedule && date && !error && <p role="status" className="text-sm">Loading appointment availability…</p>}
      {schedule?.exceptions.map((exception, index) => <p key={index} className="text-sm text-slateText-secondary">
        {exception.is_closed ? 'Closed for the day' : `Special hours ${exception.opens_at}–${exception.closes_at}`}
        {exception.note && ` · ${exception.note}`}
      </p>)}
      {schedule?.slots.length === 0 && <p className="text-sm text-slateText-secondary">No appointment slots for this day.</p>}
      <ul className="divide-y divide-borderMuted">
        {schedule?.slots.map(slot => (
          <li key={slot.id} className="flex flex-wrap items-center justify-between gap-3 py-2 text-sm">
            <span>{slot.local_starts_at}–{slot.local_ends_at} · {slot.booked_count}/{slot.capacity} booked · {slot.status}</span>
            {editable && slot.booked_count === 0 && new Date(slot.starts_at).getTime() > nowMs && (
              <div className="flex gap-3">
                <button type="button" disabled={pending} className="font-semibold text-primary" onClick={() => setEditing(slot)}>Edit</button>
                <button type="button" disabled={pending} className="font-semibold text-primary"
                  onClick={() => void save(`${base}/availability-slots/${encodeURIComponent(slot.id)}`, 'PATCH', { status: slot.status === 'open' ? 'closed' : 'open' })}>
                  {slot.status === 'open' ? 'Close slot' : 'Reopen slot'}
                </button>
              </div>
            )}
          </li>
        ))}
      </ul>
      {editable && schedule && <form key={editing?.id ?? date} onSubmit={submit} className="flex flex-wrap items-end gap-3 text-sm">
        <label>Start<input name="start" className="block rounded border border-borderMuted p-2" type="time" required defaultValue={editing?.local_starts_at} /></label>
        <label>End<input name="end" className="block rounded border border-borderMuted p-2" type="time" required defaultValue={editing?.local_ends_at} /></label>
        <label>Capacity<input name="capacity" className="block w-24 rounded border border-borderMuted p-2" type="number" min={1} max={20} defaultValue={editing?.capacity ?? 1} required /></label>
        <button type="submit" disabled={pending} className="rounded bg-primary px-3 py-2 font-semibold text-white">{editing ? 'Save slot' : 'Add slot'}</button>
        {editing && <button type="button" className="px-3 py-2" onClick={() => setEditing(undefined)}>Cancel</button>}
      </form>}
      {editable && schedule && <form key={date} className="space-y-2 border-t border-borderMuted pt-3 text-sm" onSubmit={event => {
        event.preventDefault();
        const fields = new FormData(event.currentTarget);
        if (exceptionMode === 'closed' && !window.confirm('Close this day and its unbooked slots?')) return;
        void save(`${base}/availability-exceptions`, 'PUT', {
          date, is_closed: exceptionMode === 'closed',
          opens_at: exceptionMode === 'custom' ? fields.get('opens') : null,
          closes_at: exceptionMode === 'custom' ? fields.get('closes') : null,
          note: String(fields.get('note') ?? ''),
        });
      }}>
        <h3 className="font-semibold">Date-specific hours</h3>
        <label>Schedule for this date <select className="rounded border p-2" value={exceptionMode} onChange={e => setExceptionMode(e.target.value)}>
          <option value="regular">Regular hours</option><option value="custom">Custom hours</option><option value="closed">Closed</option>
        </select></label>
        {exceptionMode === 'custom' && <div className="flex gap-3">
          <label>Opens <input name="opens" type="time" required defaultValue={schedule.exceptions[0]?.opens_at?.slice(0, 5)} /></label>
          <label>Closes <input name="closes" type="time" required defaultValue={schedule.exceptions[0]?.closes_at?.slice(0, 5)} /></label>
        </div>}
        <label className="block">Note<input className="ml-2 rounded border p-2" name="note" maxLength={240} defaultValue={schedule.exceptions[0]?.note} /></label>
        <button disabled={pending} className="rounded border border-borderMuted px-3 py-2 font-semibold">Save date-specific hours</button>
      </form>}
    </section>
  );
}
