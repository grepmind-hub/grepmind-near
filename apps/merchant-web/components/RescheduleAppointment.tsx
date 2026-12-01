'use client';

import { useEffect, useState, type FormEvent } from 'react';
import { merchantApi } from '../lib/api';
import type { ServiceRequest } from '../lib/types';

type Slot = {
  id: string; starts_at: string; local_starts_at: string; local_ends_at: string;
  remaining_capacity: number; status: string;
};

export function RescheduleAppointment({ request, onComplete }: {
  request: ServiceRequest; onComplete: () => Promise<void>;
}) {
  const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Kolkata' }).format(new Date());
  const [date, setDate] = useState(today);
  const [slots, setSlots] = useState<Slot[]>();
  const [slotId, setSlotId] = useState('');
  const [error, setError] = useState('');
  const [pending, setPending] = useState(false);
  const base = `/merchant/businesses/${encodeURIComponent(request.businessId)}`;
  useEffect(() => {
    if (!date) return;
    const controller = new AbortController();
    void merchantApi<{ slots: Slot[] }>(`${base}/availability?from=${encodeURIComponent(date)}&to=${encodeURIComponent(date)}`, {
      signal: controller.signal,
    }).then(result => {
      if (controller.signal.aborted) return;
      setSlots(result.slots.filter(slot => slot.id !== request.slotId && slot.status === 'open' &&
        slot.remaining_capacity > 0 && Date.parse(slot.starts_at) > Date.now()));
    }).catch(reason => { if (!controller.signal.aborted) setError(reason.message); });
    return () => controller.abort();
  }, [base, date, request.slotId]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!slotId || pending) return;
    setPending(true); setError('');
    try {
      await merchantApi(`${base}/requests/${encodeURIComponent(request.id)}/reschedule`, {
        method: 'PATCH', body: JSON.stringify({ slot_id: slotId }),
      });
      await onComplete();
    } catch (reason) { setError(reason instanceof Error ? reason.message : 'Unable to move the appointment.'); }
    finally { setPending(false); }
  }

  return (
    <form className="space-y-2 rounded-lg border border-borderMuted p-3 text-sm" onSubmit={submit}>
      <label className="block">Replacement date <input type="date" min={today} value={date} disabled={pending}
        onChange={e => { setDate(e.target.value); setSlots(undefined); setSlotId(''); setError(''); }} /></label>
      {date && slots === undefined && !error && <p role="status">Loading available slots…</p>}
      {slots?.length === 0 && <p>No available replacement slots.</p>}
      {!!slots?.length && <label className="block">Replacement slot <select value={slotId} disabled={pending} required onChange={e => setSlotId(e.target.value)}>
        <option value="">Choose a slot</option>
        {slots.map(slot => <option key={slot.id} value={slot.id}>{slot.local_starts_at}–{slot.local_ends_at}</option>)}
      </select></label>}
      {error && <p role="alert" className="text-rose-700">{error}</p>}
      <button disabled={!slotId || pending} className="rounded bg-primary px-2 py-1 font-semibold text-white disabled:opacity-60">Send replacement time</button>
    </form>
  );
}
