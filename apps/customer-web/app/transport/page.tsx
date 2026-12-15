'use client';

import { useCallback, useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import {
  BadgeCheck,
  Car,
  CheckCircle2,
  Loader2,
  MapPin,
  Navigation,
  Package,
  Phone,
  RefreshCw,
  ShieldCheck,
  Truck,
  Users,
  X,
} from 'lucide-react';
import { api, apiErrorMessage, envelopeData, getAccessToken } from '@/lib/api';
import { revalidateServiceability } from '@/lib/data';
import { useAppUI } from '@/lib/store';

type NearbyVehicle = {
  vehicle_id: string;
  driver_id: string;
  driver_name: string;
  driver_phone?: string;
  vehicle_mode: 'passenger' | 'goods';
  vehicle_category: string;
  registration_number: string;
  model_name?: string;
  seating_capacity?: number;
  load_capacity_kg?: number;
  distance_km?: number;
  locality_name?: string;
  availability_status: string;
};

type TransportBooking = {
  id: string;
  booking_mode: 'passenger' | 'goods';
  vehicle_category: string;
  pickup_address: string;
  destination_address: string;
  status: string;
  quoted_fare_inr?: number;
  driver_name?: string;
  driver_phone?: string;
  vehicle_registration?: string;
  created_at: string;
};

const PASSENGER_FILTERS = [
  { key: '', label: 'All Vehicles' },
  { key: 'auto_rickshaw', label: 'Auto Rickshaw' },
  { key: 'e_rickshaw', label: 'E-Rickshaw' },
  { key: 'mini_cab', label: 'Mini Cab' },
  { key: 'sedan', label: 'Sedan' },
  { key: 'suv_muv', label: 'SUV / MUV' },
  { key: 'traveller', label: 'Traveller' },
];

const GOODS_FILTERS = [
  { key: '', label: 'All Cargo' },
  { key: 'goods_auto', label: 'Goods Auto' },
  { key: 'mini_truck', label: 'Mini Truck' },
  { key: 'pickup_van', label: 'Pickup Van' },
  { key: 'light_truck', label: 'Light Truck' },
  { key: 'tractor_trolley', label: 'Tractor & Trolley' },
  { key: 'heavy_truck', label: 'Heavy Truck' },
];

export default function TransportPage() {
  const router = useRouter();
  const { location, setLocationModalOpen, toast, t } = useAppUI();
  const [mode, setMode] = useState<'passenger' | 'goods'>('passenger');
  const [categoryFilter, setCategoryFilter] = useState('');
  const [vehicles, setVehicles] = useState<NearbyVehicle[]>([]);
  const [myBookings, setMyBookings] = useState<TransportBooking[]>([]);
  const [loading, setLoading] = useState(true);
  const [bookingVehicle, setBookingVehicle] = useState<NearbyVehicle | null>(null);

  const [pickup, setPickup] = useState('');
  const [destination, setDestination] = useState('');
  const [passengers, setPassengers] = useState(2);
  const [goodsType, setGoodsType] = useState('Household & Furniture');
  const [goodsWeight, setGoodsWeight] = useState('');
  const [notes, setNotes] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const loadVehicles = useCallback(async () => {
    setLoading(true);
    try {
      let lat: number | undefined;
      let lng: number | undefined;
      if (typeof navigator !== 'undefined' && navigator.geolocation) {
        await new Promise<void>((resolve) => {
          navigator.geolocation.getCurrentPosition(
            (pos) => {
              lat = pos.coords.latitude;
              lng = pos.coords.longitude;
              resolve();
            },
            () => resolve(),
            { enableHighAccuracy: false, timeout: 3000 },
          );
        });
      }
      if (lat == null || lng == null) {
        let locId = location.localityId;
        if (!locId) {
          const locRes = await api.get('/serviceability/locations', { params: { active_only: 'true' } });
          const districts = envelopeData<Array<{ name: string; localities: Array<{ id: string; name: string }> }>>(locRes as never) ?? [];
          for (const d of districts) {
            const match = (d.localities ?? []).find((l) => l.name.toLowerCase() === location.locality.toLowerCase());
            if (match) {
              locId = match.id;
              break;
            }
          }
          if (!locId) locId = districts[0]?.localities?.[0]?.id;
        }
        if (locId || location.pinCode) {
          const svc = await revalidateServiceability({
            ...(locId ? { locality_id: locId } : {}),
            ...(location.pinCode ? { pin_code: location.pinCode } : {}),
          }) as { latitude?: number; longitude?: number };
          lat = svc.latitude;
          lng = svc.longitude;
        }
      }
      if (lat == null || lng == null) {
        setVehicles([]);
        return;
      }
      const res = await api.get('/transport/vehicles/nearby', {
        params: {
          segment: mode,
          lat,
          lng,
          radius_km: 10,
          ...(categoryFilter ? { category_slug: categoryFilter } : {}),
        },
      });
      const data = envelopeData<NearbyVehicle[]>(res as never);
      setVehicles(Array.isArray(data) ? data : []);
    } catch {
      setVehicles([]);
    } finally {
      setLoading(false);
    }
  }, [mode, categoryFilter, location.localityId, location.locality, location.pinCode]);

  const loadBookings = useCallback(async () => {
    if (!getAccessToken()) return;
    try {
      const res = await api.get('/transport/bookings');
      const data = envelopeData<TransportBooking[]>(res as never);
      if (Array.isArray(data)) setMyBookings(data);
    } catch {
      // ignore unauthenticated
    }
  }, []);

  useEffect(() => {
    const timer = setTimeout(() => {
      void loadVehicles();
      void loadBookings();
    }, 0);
    return () => clearTimeout(timer);
  }, [loadVehicles, loadBookings]);

  async function submitBooking(e: React.FormEvent) {
    e.preventDefault();
    if (!bookingVehicle) return;
    if (!getAccessToken()) {
      toast(t('Please sign in first to request a ride or vehicle.', 'ଦୟାକରି ପ୍ରଥମେ ଲଗଇନ୍ କରନ୍ତୁ।'), 'error');
      return;
    }
    setSubmitting(true);
    try {
      if (location.localityId || (location.pinCode && /^\d{6}$/.test(location.pinCode))) {
        const svc = await revalidateServiceability({
          ...(location.localityId ? { locality_id: location.localityId } : {}),
          ...(location.pinCode ? { pin_code: location.pinCode } : {}),
        });
        if (svc.status !== 'active') {
          toast(
            svc.message || t('Transport service is not active in your selected area.', 'ଆପଣଙ୍କ ଅଞ୍ଚଳରେ ଏହି ସେବା ସକ୍ରିୟ ନାହିଁ।'),
            'error',
          );
          setSubmitting(false);
          return;
        }
      }
      await api.post('/transport/bookings', {
        vehicle_id: bookingVehicle.vehicle_id,
        booking_mode: mode,
        pickup_address: pickup.trim() || `${location.locality}, ${location.city}`,
        destination_address: destination.trim(),
        ...(mode === 'passenger'
          ? { passenger_count: passengers }
          : { goods_type: goodsType, approximate_weight_kg: Number(goodsWeight) || undefined }),
        notes: notes.trim(),
      });
      toast(
        t('Request sent! The driver will confirm or quote a fare.', 'ଅନୁରୋଧ ପଠାଗଲା! ଡ୍ରାଇଭର ଭଡ଼ା ଜଣାଇବେ।'),
        'success',
      );
      setBookingVehicle(null);
      setDestination('');
      setNotes('');
      await loadBookings();
    } catch (err) {
      toast(apiErrorMessage(err, t('Could not submit request.', 'ଅନୁରୋଧ ପଠାଯାଇପାରିଲା ନାହିଁ।')), 'error');
    } finally {
      setSubmitting(false);
    }
  }

  async function respondToQuote(bookingId: string, accept: boolean) {
    try {
      await api.post(`/transport/bookings/${bookingId}/${accept ? 'confirm' : 'cancel'}`, {});
      toast(
        accept ? t('Fare confirmed! Driver is reserved.', 'ଭଡ଼ା ନିଶ୍ଚିତ ହୋଇଛି!') : t('Booking cancelled.', 'ବାତିଲ୍ ହୋଇଛି।'),
        'info',
      );
      await loadBookings();
      await loadVehicles();
    } catch (err) {
      toast(apiErrorMessage(err, 'Action failed'), 'error');
    }
  }

  const filters = mode === 'passenger' ? PASSENGER_FILTERS : GOODS_FILTERS;

  return (
    <div className="mx-auto max-w-6xl px-4 pb-20 pt-6">
      {/* Animated Metallic Teal Hero */}
      <section className="glass-teal relative overflow-hidden rounded-3xl p-6 text-white sm:p-8">
        <div className="pointer-events-none absolute -right-10 -top-10 h-48 w-48 rounded-full bg-white/10 blur-2xl" />
        <div className="relative flex flex-col gap-5 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <span className="inline-flex items-center gap-1.5 rounded-full bg-white/15 px-3 py-1 text-xs font-bold text-teal-100 backdrop-blur-md">
              <ShieldCheck size={14} /> {t('Verified Local Drivers · Direct Coordination', 'ଯାଞ୍ଚକୃତ ସ୍ଥାନୀୟ ଡ୍ରାଇଭର')}
            </span>
            <h1 className="mt-2.5 text-2xl font-extrabold tracking-tight sm:text-3xl">
              {t('Transport & Vehicles', 'ଯାତାୟାତ ଓ ପରିବହନ')}
            </h1>
            <p className="mt-1 max-w-xl text-sm text-teal-100/90">
              {t(
                'Discover available Autos, Cabs, SUVs and Goods Vehicles near you. Call drivers directly or request a fare quote.',
                'ଆପଣଙ୍କ ନିକଟରେ ଉପଲବ୍ଧ ଅଟୋ, କ୍ୟାବ୍ ଏବଂ ମାଲବାହୀ ଗାଡ଼ି ଖୋଜନ୍ତୁ।',
              )}
            </p>
          </div>
          <button
            type="button"
            onClick={() => setLocationModalOpen(true)}
            className="inline-flex items-center gap-2 self-start rounded-2xl border border-white/25 bg-white/15 px-4 py-2.5 text-xs font-bold text-white backdrop-blur-md transition hover:bg-white/25"
          >
            <MapPin size={15} />
            <span>
              {location.locality}, {location.city}
            </span>
          </button>
        </div>

        {/* Mode Switcher */}
        <div className="relative mt-6 inline-flex rounded-2xl bg-black/20 p-1 backdrop-blur-md">
          <button
            type="button"
            onClick={() => {
              setMode('passenger');
              setCategoryFilter('');
            }}
            className={`inline-flex items-center gap-2 rounded-xl px-4 py-2 text-xs font-extrabold transition ${
              mode === 'passenger' ? 'bg-white text-teal-deep shadow' : 'text-teal-100 hover:text-white'
            }`}
          >
            <Car size={15} /> {t('Passenger Ride', 'ଯାତ୍ରୀ ଗାଡ଼ି')}
          </button>
          <button
            type="button"
            onClick={() => {
              setMode('goods');
              setCategoryFilter('');
            }}
            className={`inline-flex items-center gap-2 rounded-xl px-4 py-2 text-xs font-extrabold transition ${
              mode === 'goods' ? 'bg-white text-teal-deep shadow' : 'text-teal-100 hover:text-white'
            }`}
          >
            <Truck size={15} /> {t('Goods Transport', 'ମାଲ ପରିବହନ')}
          </button>
        </div>
      </section>

      {/* Vehicle Type Chips */}
      <div className="mt-5 flex items-center gap-2 overflow-x-auto pb-2 no-scrollbar">
        {filters.map((f) => {
          const active = categoryFilter === f.key;
          return (
            <button
              key={f.key || 'all'}
              type="button"
              onClick={() => setCategoryFilter(f.key)}
              className={`shrink-0 rounded-full border px-4 py-2 text-xs font-bold transition ${
                active
                  ? 'border-teal bg-teal text-white shadow-sm'
                  : 'border-teal-100 bg-white text-slate-700 hover:border-teal/40 dark:border-slate-700 dark:bg-[#112031] dark:text-slate-200'
              }`}
            >
              {f.label}
            </button>
          );
        })}
        <button
          type="button"
          onClick={() => void loadVehicles()}
          className="ml-auto inline-flex shrink-0 items-center gap-1.5 rounded-full border border-slate-200 bg-white px-3.5 py-2 text-xs font-bold text-slate-600 hover:border-teal dark:border-slate-700 dark:bg-[#112031] dark:text-slate-300"
        >
          <RefreshCw size={13} /> Refresh
        </button>
      </div>

      {/* Available Vehicles Grid */}
      <section className="mt-4">
        {loading ? (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {[0, 1, 2].map((i) => (
              <div key={i} className="h-44 animate-pulse rounded-2xl bg-teal-50 dark:bg-slate-800" />
            ))}
          </div>
        ) : vehicles.length === 0 ? (
          <div className="rounded-3xl border border-teal-100 bg-white p-10 text-center dark:border-slate-800 dark:bg-[#112031]">
            <div className="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl bg-teal-50 text-teal dark:bg-teal/15">
              {mode === 'passenger' ? <Car size={26} /> : <Truck size={26} />}
            </div>
            <h2 className="mt-3 text-base font-extrabold text-slate-900 dark:text-white">
              {t('No available vehicles right now', 'ଏବେ କୌଣସି ଗାଡ଼ି ଉପଲବ୍ଧ ନାହିଁ')}
            </h2>
            <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
              {t(
                'Drivers in your area may be on a trip or offline. Check back shortly or switch vehicle type.',
                'ଆପଣଙ୍କ ଅଞ୍ଚଳର ଡ୍ରାଇଭରମାନେ ଏବେ ବ୍ୟସ୍ତ ଥାଇପାରନ୍ତି। କିଛି ସମୟ ପରେ ଚେଷ୍ଟା କରନ୍ତୁ।',
              )}
            </p>
          </div>
        ) : (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {vehicles.map((v) => (
              <div
                key={v.vehicle_id}
                className="card-lift flex flex-col justify-between rounded-2xl border border-teal-100/80 bg-white p-4 dark:border-slate-800 dark:bg-[#112031]"
              >
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-bold text-emerald-700 dark:bg-emerald-950/50 dark:text-emerald-300">
                        <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" /> Available
                      </span>
                      <h3 className="mt-2 text-base font-extrabold text-slate-900 dark:text-white">
                        {v.model_name || v.vehicle_category.replace(/_/g, ' ')}
                      </h3>
                      <p className="text-xs font-semibold text-teal dark:text-teal-300">
                        {v.registration_number}
                      </p>
                    </div>
                    <span className="flex h-11 w-11 items-center justify-center rounded-2xl bg-teal-50 text-teal-deep dark:bg-teal/20 dark:text-teal-200">
                      {mode === 'passenger' ? <Car size={22} /> : <Truck size={22} />}
                    </span>
                  </div>

                  <div className="mt-3 space-y-1 text-xs text-slate-600 dark:text-slate-300">
                    <p className="flex items-center gap-1.5 font-semibold">
                      <BadgeCheck size={14} className="text-teal" /> {v.driver_name}
                    </p>
                    <p className="flex items-center gap-1.5">
                      {mode === 'passenger' ? (
                        <>
                          <Users size={13} className="text-slate-400" /> {v.seating_capacity ?? 3} seats
                        </>
                      ) : (
                        <>
                          <Package size={13} className="text-slate-400" /> Load capacity: {v.load_capacity_kg ?? 750} kg
                        </>
                      )}
                      {v.distance_km != null ? ` · ${v.distance_km.toFixed(1)} km away` : ''}
                    </p>
                  </div>
                </div>

                <div className="mt-4 flex gap-2 border-t border-slate-100 pt-3 dark:border-slate-800">
                  {v.driver_phone && (
                    <a
                      href={`tel:${v.driver_phone}`}
                      className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-teal/30 bg-teal-50/70 py-2 text-xs font-bold text-teal-deep transition hover:bg-teal-50 dark:border-teal/40 dark:bg-teal/15 dark:text-teal-100"
                    >
                      <Phone size={14} /> {t('Call Driver', 'କଲ୍ କରନ୍ତୁ')}
                    </a>
                  )}
                  <button
                    type="button"
                    onClick={() => {
                      if (!getAccessToken()) {
                        toast(t('Please sign in to request a ride or vehicle.', 'ଦୟାକରି ପ୍ରଥମେ ସାଇନ୍ ଇନ୍ କରନ୍ତୁ।'), 'info');
                        router.push('/login');
                        return;
                      }
                      setPickup(`${location.locality}, ${location.city}`);
                      setBookingVehicle(v);
                    }}
                    className="metallic-btn inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl py-2 text-xs font-bold text-white"
                  >
                    <Navigation size={14} /> {mode === 'passenger' ? t('Request Ride', 'ରାଇଡ୍ ମାଗନ୍ତୁ') : t('Book Vehicle', 'ଗାଡ଼ି ବୁକ୍')}
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* My Transport Requests */}
      {myBookings.length > 0 && (
        <section className="mt-10">
          <h2 className="text-lg font-extrabold text-slate-900 dark:text-white">
            {t('Your Transport Requests', 'ଆପଣଙ୍କ ଯାତାୟାତ ଅନୁରୋଧ')}
          </h2>
          <div className="mt-3 grid gap-3 sm:grid-cols-2">
            {myBookings.map((b) => (
              <div
                key={b.id}
                className="rounded-2xl border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#112031]"
              >
                <div className="flex items-center justify-between">
                  <span className="text-xs font-extrabold uppercase tracking-wide text-teal">
                    {b.booking_mode} · {b.vehicle_category.replace(/_/g, ' ')}
                  </span>
                  <span className="rounded-full bg-slate-100 px-2.5 py-0.5 text-[11px] font-bold text-slate-700 dark:bg-slate-800 dark:text-slate-200">
                    {b.status.replace(/_/g, ' ')}
                  </span>
                </div>
                <p className="mt-2 text-sm font-bold text-slate-900 dark:text-white">
                  {b.pickup_address} → {b.destination_address}
                </p>
                {b.driver_name && (
                  <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
                    Driver: {b.driver_name} {b.vehicle_registration ? `(${b.vehicle_registration})` : ''}
                  </p>
                )}
                {b.quoted_fare_inr != null && (
                  <p className="mt-2 text-sm font-extrabold text-teal">
                    Quoted Fare: ₹{b.quoted_fare_inr}
                  </p>
                )}
                {b.status === 'fare_quoted' && (
                  <div className="mt-3 flex gap-2">
                    <button
                      type="button"
                      onClick={() => void respondToQuote(b.id, true)}
                      className="inline-flex items-center gap-1 rounded-full bg-teal px-4 py-1.5 text-xs font-bold text-white"
                    >
                      <CheckCircle2 size={13} /> Accept Fare
                    </button>
                    <button
                      type="button"
                      onClick={() => void respondToQuote(b.id, false)}
                      className="rounded-full border border-rose-200 px-4 py-1.5 text-xs font-bold text-rose-600"
                    >
                      Decline
                    </button>
                  </div>
                )}
              </div>
            ))}
          </div>
        </section>
      )}

      {/* Request Modal */}
      {bookingVehicle && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-sm"
          onClick={() => setBookingVehicle(null)}
        >
          <form
            className="animate-scale-in w-full max-w-md rounded-3xl border border-teal-100 bg-white p-6 shadow-2xl dark:border-slate-700 dark:bg-[#0F1E2E]"
            onClick={(e) => e.stopPropagation()}
            onSubmit={(e) => void submitBooking(e)}
          >
            <div className="flex items-center justify-between">
              <h2 className="text-lg font-extrabold text-slate-900 dark:text-white">
                {mode === 'passenger' ? 'Request Ride' : 'Request Goods Vehicle'}
              </h2>
              <button
                type="button"
                onClick={() => setBookingVehicle(null)}
                className="rounded-full p-1.5 text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
              >
                <X size={18} />
              </button>
            </div>
            <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
              {bookingVehicle.driver_name} · {bookingVehicle.registration_number}
            </p>

            <div className="mt-4 space-y-3">
              <label className="block">
                <span className="mb-1 block text-xs font-bold text-slate-600 dark:text-slate-300">Pickup location</span>
                <input
                  required
                  value={pickup}
                  onChange={(e) => setPickup(e.target.value)}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-[#09131E] dark:text-white"
                />
              </label>
              <label className="block">
                <span className="mb-1 block text-xs font-bold text-slate-600 dark:text-slate-300">Destination (any place)</span>
                <input
                  required
                  placeholder="e.g. Chandikhol, Cuttack Badambadi..."
                  value={destination}
                  onChange={(e) => setDestination(e.target.value)}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-[#09131E] dark:text-white"
                />
              </label>
              {mode === 'passenger' ? (
                <label className="block">
                  <span className="mb-1 block text-xs font-bold text-slate-600 dark:text-slate-300">Passengers</span>
                  <input
                    type="number"
                    min={1}
                    max={25}
                    value={passengers}
                    onChange={(e) => setPassengers(Number(e.target.value) || 1)}
                    className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-[#09131E] dark:text-white"
                  />
                </label>
              ) : (
                <div className="grid grid-cols-2 gap-2">
                  <label className="block">
                    <span className="mb-1 block text-xs font-bold text-slate-600 dark:text-slate-300">Goods type</span>
                    <input
                      value={goodsType}
                      onChange={(e) => setGoodsType(e.target.value)}
                      className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-[#09131E] dark:text-white"
                    />
                  </label>
                  <label className="block">
                    <span className="mb-1 block text-xs font-bold text-slate-600 dark:text-slate-300">Approx. kg</span>
                    <input
                      type="number"
                      placeholder="e.g. 300"
                      value={goodsWeight}
                      onChange={(e) => setGoodsWeight(e.target.value)}
                      className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-[#09131E] dark:text-white"
                    />
                  </label>
                </div>
              )}
              <label className="block">
                <span className="mb-1 block text-xs font-bold text-slate-600 dark:text-slate-300">Notes (optional)</span>
                <input
                  placeholder="Any landmark or timing note..."
                  value={notes}
                  onChange={(e) => setNotes(e.target.value)}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-[#09131E] dark:text-white"
                />
              </label>
            </div>

            <button
              type="submit"
              disabled={submitting}
              className="metallic-btn mt-5 w-full rounded-full py-3 text-sm font-extrabold text-white disabled:opacity-50"
            >
              {submitting ? <Loader2 size={16} className="mx-auto animate-spin" /> : 'Send Request for Fare Quote'}
            </button>
          </form>
        </div>
      )}
    </div>
  );
}
