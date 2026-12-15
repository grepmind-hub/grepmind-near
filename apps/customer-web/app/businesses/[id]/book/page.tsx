'use client';

import { useEffect, useMemo, useState } from 'react';
import { useParams, useRouter, useSearchParams } from 'next/navigation';
import Link from 'next/link';
import { api, apiErrorMessage, envelopeData, getAccessToken } from '@/lib/api';
import { fetchBusinessDetail, revalidateServiceability } from '@/lib/data';
import type { BusinessDetail } from '@/lib/types';
import type { CustomerAddress } from '@/lib/address';
import type { Service } from '@/lib/types';
import { formatINR, useAppUI } from '@/lib/store';

type Slot = {
  id: string;
  starts_at: string;
  ends_at: string;
  local_date: string;
  local_starts_at: string;
  local_ends_at: string;
  remaining_capacity: number;
  time_zone?: string;
};

function todayISO(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

function addDaysISO(base: string, days: number): string {
  const d = new Date(`${base}T12:00:00`);
  d.setDate(d.getDate() + days);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

function fmtSlotTime(hhmm: string): string {
  const [hRaw, m] = hhmm.split(':').map(Number);
  const period = hRaw >= 12 ? 'PM' : 'AM';
  const h = hRaw % 12 === 0 ? 12 : hRaw % 12;
  return `${h}:${String(m ?? 0).padStart(2, '0')} ${period}`;
}

function fmtDay(iso: string): string {
  return new Date(`${iso}T12:00:00`).toLocaleDateString('en-IN', { weekday: 'short', day: 'numeric', month: 'short' });
}

export default function BookServicePage() {
  const params = useParams<{ id: string }>();
  const router = useRouter();
  const search = useSearchParams();
  const preselectService = search.get('service') ?? '';
  const businessId = params.id;
  const { location } = useAppUI();

  const [business, setBusiness] = useState<BusinessDetail | null>(null);
  const [services, setServices] = useState<Service[]>([]);
  const [serviceId, setServiceId] = useState(preselectService);
  const [date, setDate] = useState(todayISO());
  const [slots, setSlots] = useState<Slot[]>([]);
  const [slotId, setSlotId] = useState('');
  const [addresses, setAddresses] = useState<CustomerAddress[]>([]);
  const [addressId, setAddressId] = useState('');
  const [freeAddress, setFreeAddress] = useState('');
  const [description, setDescription] = useState('');
  const [loading, setLoading] = useState(true);
  const [slotsLoading, setSlotsLoading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [createdId, setCreatedId] = useState('');

  useEffect(() => {
    if (!getAccessToken()) {
      router.replace('/login');
      return;
    }
    let cancelled = false;
    const t = setTimeout(() => {
      void (async () => {
        try {
          const detail = await fetchBusinessDetail(businessId);
          if (cancelled) return;
          setBusiness(detail);
          const svcs = detail.services ?? [];
          setServices(svcs);
          if (svcs.length > 0 && !preselectService) setServiceId(svcs[0].id);
        } catch {
          if (!cancelled) setError('Could not load this business.');
        } finally {
          if (!cancelled) setLoading(false);
        }
        if (getAccessToken()) {
          try {
            const res = await api.get('/customer/addresses');
            const rows = envelopeData<CustomerAddress[]>(res as never) ?? [];
            if (!cancelled) {
              setAddresses(rows);
              setAddressId(rows.find((a) => a.is_default)?.id ?? rows[0]?.id ?? '');
            }
          } catch {
            // free-text address still available
          }
        }
      })();
    }, 0);
    return () => {
      cancelled = true;
      clearTimeout(t);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [businessId]);

  async function loadSlots(day: string) {
    setSlotsLoading(true);
    setSlotId('');
    try {
      const from = new Date(`${day}T00:00:00Z`).toISOString();
      const to = new Date(`${addDaysISO(day, 1)}T00:00:00Z`).toISOString();
      const res = await api.get(`/businesses/${businessId}/availability`, {
        params: { from, to },
      });
      const rows = envelopeData<Slot[]>(res as never) ?? [];
      setSlots(rows.filter((s) => s.local_date === day));
    } catch {
      setSlots([]);
    } finally {
      setSlotsLoading(false);
    }
  }

  useEffect(() => {
    const t = setTimeout(() => void loadSlots(date), 0);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [date, businessId]);

  const selectedService = useMemo(
    () => services.find((s) => s.id === serviceId) ?? null,
    [services, serviceId],
  );
  const selectedSlot = useMemo(() => slots.find((s) => s.id === slotId) ?? null, [slots, slotId]);
  const selectedAddress = useMemo(
    () => addresses.find((a) => a.id === addressId) ?? null,
    [addresses, addressId],
  );

  const days = useMemo(() => Array.from({ length: 14 }, (_, i) => addDaysISO(todayISO(), i)), []);
  const periods = useMemo(() => {
    const groups: Record<string, Slot[]> = { Morning: [], Afternoon: [], Evening: [] };
    for (const slot of slots) {
      const hour = Number(slot.local_starts_at.split(':')[0] ?? 0);
      if (hour < 12) groups.Morning.push(slot);
      else if (hour < 16) groups.Afternoon.push(slot);
      else groups.Evening.push(slot);
    }
    return groups;
  }, [slots]);

  async function submit() {
    if (!getAccessToken()) {
      setError('Please sign in to book a service.');
      return;
    }
    if (description.trim() === '') {
      setError('Please describe what you need help with.');
      return;
    }
    const serviceAddress = selectedAddress
      ? {
          label: selectedAddress.label,
          recipient_name: selectedAddress.recipient_name,
          address_line1: selectedAddress.address_line1,
          locality: selectedAddress.locality,
          city: selectedAddress.city,
          postal_code: selectedAddress.postal_code,
          address_id: selectedAddress.id,
        }
      : freeAddress.trim()
        ? { address_line1: freeAddress.trim() }
        : undefined;
    setSubmitting(true);
    setError('');
    try {
      const checkPin = selectedAddress?.postal_code?.trim() || location.pinCode?.trim();
      if (checkPin && /^\d{6}$/.test(checkPin)) {
        const svc = await revalidateServiceability({
          pin_code: checkPin,
          ...(location.localityId ? { locality_id: location.localityId } : {}),
        });
        if (svc.status !== 'active') {
          setError(
            svc.message ||
              `Service booking is not active in PIN ${checkPin}. Please select a covered location.`,
          );
          setSubmitting(false);
          return;
        }
      }
      const res = await api.post(`/businesses/${businessId}/requests`, {
        service_id: serviceId || undefined,
        ...(slotId ? { slot_id: slotId } : {}),
        description: [
          selectedService ? `Appointment booking for ${selectedService.name}` : 'Service booking',
          description.trim(),
        ]
          .filter(Boolean)
          .join('\n'),
        requested_for: selectedSlot?.starts_at,
        ...(serviceAddress ? { service_address: serviceAddress } : {}),
      });
      const data = envelopeData<{ id: string }>(res as never);
      if (!data?.id) throw new Error('Missing request id');
      setCreatedId(data.id);
    } catch (err) {
      setError(apiErrorMessage(err, 'Unable to book. Check your connection and sign in, then try again.'));
    } finally {
      setSubmitting(false);
    }
  }

  if (createdId) {
    return (
      <div className="mx-auto max-w-xl px-4 py-16 text-center">
        <p className="text-5xl">✅</p>
        <h1 className="mt-4 text-2xl font-extrabold text-slate-900 dark:text-white">Booking received</h1>
        <p className="mt-2 text-sm text-slate-500 dark:text-slate-300">
          {business?.name ?? 'The business'} will confirm your request shortly. Track it any time in My Activity.
        </p>
        <p className="mt-2 text-xs text-slate-400">
          Reference <span className="font-mono font-bold">{createdId.slice(0, 8).toUpperCase()}</span>
        </p>
        <div className="mt-6 flex justify-center gap-2">
          <Link href="/activity" className="rounded-full bg-teal px-5 py-2.5 text-sm font-bold text-white hover:bg-teal-deep">
            View My Activity
          </Link>
          <Link href={`/businesses/${businessId}`} className="rounded-full border border-teal-200 px-5 py-2.5 text-sm font-bold text-teal-deep dark:border-slate-700 dark:text-teal-100">
            Back to business
          </Link>
        </div>
      </div>
    );
  }

  if (loading) {
    return (
      <div className="mx-auto max-w-3xl space-y-3 px-4 py-8" aria-label="Loading">
        {[0, 1, 2].map((i) => (
          <div key={i} className="h-28 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
        ))}
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-3xl px-4 py-6">
      <Link href={`/businesses/${businessId}`} className="text-sm font-bold text-teal hover:underline">
        ← Back to {business?.name ?? 'business'}
      </Link>
      <h1 className="mt-2 text-2xl font-extrabold text-slate-900 dark:text-white">Book a service</h1>
      {business && <p className="text-sm text-slate-500">{business.name}</p>}
      {error && <p className="mt-4 rounded-card border border-rose-200 bg-rose-50 p-3 text-sm text-rose-700">{error}</p>}

      <section className="mt-6 rounded-card border border-teal-100 bg-white p-5 dark:border-slate-800 dark:bg-[#152232]">
        <h2 className="font-extrabold text-slate-900 dark:text-white">1 · Choose a service</h2>
        {services.length === 0 ? (
          <p className="mt-2 text-sm text-slate-500">No services listed right now — describe what you need below.</p>
        ) : (
          <div className="mt-3 space-y-2">
            {services.map((s) => (
              <label
                key={s.id}
                className={`flex cursor-pointer items-center justify-between gap-3 rounded-xl border px-3 py-2.5 ${
                  serviceId === s.id
                    ? 'border-teal bg-teal-50 dark:bg-[#12323B]'
                    : 'border-slate-200 dark:border-slate-700'
                }`}
              >
                <span className="flex items-center gap-2.5">
                  <input
                    type="radio"
                    name="service"
                    className="h-4 w-4 accent-[#0F766E]"
                    checked={serviceId === s.id}
                    onChange={() => setServiceId(s.id)}
                  />
                  <span>
                    <span className="block text-sm font-bold text-slate-900 dark:text-white">{s.name}</span>
                    {s.description && <span className="block text-xs text-slate-500">{s.description}</span>}
                  </span>
                </span>
                <span className="shrink-0 text-sm font-extrabold text-teal">
                  {s.indicative_price_min != null
                    ? `${formatINR(s.indicative_price_min)}${s.indicative_price_max != null && s.indicative_price_max !== s.indicative_price_min ? `–${formatINR(s.indicative_price_max)}` : ''}`
                    : ''}
                </span>
              </label>
            ))}
          </div>
        )}
      </section>

      <section className="mt-4 rounded-card border border-teal-100 bg-white p-5 dark:border-slate-800 dark:bg-[#152232]">
        <h2 className="font-extrabold text-slate-900 dark:text-white">2 · Pick a slot</h2>
        <div className="no-scrollbar mt-3 flex gap-2 overflow-x-auto pb-1" role="tablist" aria-label="Booking dates">
          {days.map((d) => (
            <button
              key={d}
              role="tab"
              aria-selected={date === d}
              onClick={() => setDate(d)}
              className={`shrink-0 rounded-full px-3.5 py-2 text-xs font-bold ${
                date === d
                  ? 'bg-teal text-white'
                  : 'border border-teal-100 text-teal-deep dark:border-slate-700 dark:text-teal-100'
              }`}
            >
              {fmtDay(d)}
            </button>
          ))}
        </div>
        {slotsLoading ? (
          <p className="mt-3 text-sm text-slate-400">Checking availability…</p>
        ) : slots.length === 0 ? (
          <p className="mt-3 text-sm text-slate-500">
            No slots published for this date yet. The business will confirm a time from your preferred date after you
            submit — or pick another date.
          </p>
        ) : (
          <div className="mt-3 space-y-4">
            {Object.entries(periods).map(
              ([period, list]) =>
                list.length > 0 && (
                  <div key={period}>
                    <h3 className="text-xs font-bold uppercase tracking-wide text-slate-400">{period}</h3>
                    <div className="mt-2 flex flex-wrap gap-2">
                      {list.map((slot) => (
                        <button
                          key={slot.id}
                          onClick={() => setSlotId(slot.id)}
                          aria-pressed={slotId === slot.id}
                          className={`rounded-full px-3.5 py-2 text-sm font-bold ${
                            slotId === slot.id
                              ? 'bg-teal text-white'
                              : 'border border-teal-100 text-teal-deep dark:border-slate-700 dark:text-teal-100'
                          }`}
                        >
                          {fmtSlotTime(slot.local_starts_at)}
                          {slot.remaining_capacity <= 2 ? ` · ${slot.remaining_capacity} left` : ''}
                        </button>
                      ))}
                    </div>
                  </div>
                ),
            )}
          </div>
        )}
        {!selectedSlot && slots.length === 0 && (
          <p className="mt-2 text-xs text-slate-400">Without a slot, the business confirms timing from your description.</p>
        )}
      </section>

      <section className="mt-4 rounded-card border border-teal-100 bg-white p-5 dark:border-slate-800 dark:bg-[#152232]">
        <h2 className="font-extrabold text-slate-900 dark:text-white">3 · Where &amp; what</h2>
        {addresses.length > 0 ? (
          <label className="mt-3 block">
            <span className="mb-1 block text-xs font-semibold text-slate-500">Service address</span>
            <select
              className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-[#0B1320] dark:text-white"
              value={addressId}
              onChange={(e) => setAddressId(e.target.value)}
            >
              <option value="">Enter address below instead</option>
              {addresses.map((a) => (
                <option key={a.id} value={a.id}>
                  {[a.label, a.address_line1, a.locality, a.city].filter(Boolean).join(' · ')}
                </option>
              ))}
            </select>
          </label>
        ) : (
          <label className="mt-3 block">
            <span className="mb-1 block text-xs font-semibold text-slate-500">Address where service is needed</span>
            <input
              className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-[#0B1320] dark:text-white"
              value={freeAddress}
              onChange={(e) => setFreeAddress(e.target.value)}
              placeholder="House no, street, locality…"
            />
            <span className="mt-1 block text-xs text-slate-400">
              Tip: save addresses under Profile → Saved addresses for one-tap reuse.
            </span>
          </label>
        )}
        <label className="mt-3 block">
          <span className="mb-1 block text-xs font-semibold text-slate-500">Describe what you need</span>
          <textarea
            className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-[#0B1320] dark:text-white"
            rows={3}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder="e.g. AC not cooling, needs general service this week…"
            required
          />
        </label>
      </section>

      <button
        className="mt-6 w-full rounded-full bg-teal py-3 text-sm font-extrabold text-white hover:bg-teal-deep disabled:cursor-not-allowed disabled:bg-slate-300"
        disabled={submitting}
        onClick={() => void submit()}
      >
        {submitting ? 'Sending booking…' : 'Confirm booking request'}
      </button>
      <p className="mt-2 text-center text-xs text-slate-400">
        The business confirms pricing and timing in a fresh quotation — nothing is charged to book.
      </p>
    </div>
  );
}
