'use client';

import React, { useEffect, useState } from 'react';
import { Camera, Car, Eye, RefreshCw, ShieldAlert, Truck, Upload, X } from 'lucide-react';
import { api } from '@/lib/api';

interface DriverRow {
  user_id: string;
  full_name: string;
  phone_e164: string;
  photo_url?: string;
  dl_number: string;
  dl_category: string;
  dl_expiry?: string;
  verification_status: string;
  rejection_reason?: string;
  rating_avg: number;
  total_trips: number;
}

interface VehicleRow {
  id: string;
  driver_user_id: string;
  driver_name: string;
  driver_phone: string;
  driver_photo_url?: string;
  category_slug: string;
  category_name: string;
  segment: string;
  registration_number: string;
  make_model: string;
  seat_capacity: number;
  load_capacity_kg: number;
  rc_number: string;
  insurance_policy: string;
  insurance_expiry?: string;
  permit_number: string;
  permit_expiry?: string;
  fitness_expiry?: string;
  puc_expiry?: string;
  front_photo_key?: string;
  side_photo_key?: string;
  interior_photo_key?: string;
  service_localities?: string[];
  coverage_radius_km?: number;
  verification_status: string;
  availability_status: string;
}

interface CategoryRow {
  slug: string;
  segment: 'passenger' | 'goods';
  name: string;
  odia_name: string;
  description: string;
  default_seats: number;
  default_capacity_kg: number;
  sort_order: number;
  is_active: boolean;
}

interface BookingRow {
  id: string;
  reference_code: string;
  segment: string;
  category_name: string;
  vehicle_plate: string;
  driver_name: string;
  pickup_address: string;
  destination_address: string;
  status: string;
  quoted_fare_minor: number;
  created_at: string;
}

interface PolicyConfig {
  location_stale_minutes: number;
  default_radius_km: number;
  expanded_radius_km: number;
  max_radius_km: number;
  quote_expiry_minutes: number;
  booking_enabled: boolean;
}

interface IncidentRow {
  id: string;
  booking_id?: string;
  category: string;
  description: string;
  status: string;
  admin_notes: string;
  created_at: string;
}

async function apiJson<T>(url: string, init?: { method?: string; body?: string }): Promise<T> {
  const path = url.replace(/^\/api\/v1/, '');
  const method = (init?.method ?? 'GET').toUpperCase();
  const data = init?.body ? JSON.parse(init.body) : undefined;
  const res = await api.request<{ data: T }>({ url: path, method, data });
  return res.data.data;
}

async function uploadTransportPhoto(file: File): Promise<string> {
  const fd = new FormData();
  fd.append('purpose', 'transport');
  fd.append('file', file);
  const res = await api.post<{ url: string }>('/media/upload', fd, {
    headers: { 'Content-Type': 'multipart/form-data' },
  });
  return res.data.url;
}

export default function TransportAdminView() {
  const [subTab, setSubTab] = useState<'drivers' | 'vehicles' | 'categories' | 'bookings' | 'incidents' | 'policies'>('drivers');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [drivers, setDrivers] = useState<DriverRow[]>([]);
  const [vehicles, setVehicles] = useState<VehicleRow[]>([]);
  const [categories, setCategories] = useState<CategoryRow[]>([]);
  const [bookings, setBookings] = useState<BookingRow[]>([]);
  const [incidents, setIncidents] = useState<IncidentRow[]>([]);
  const [policy, setPolicy] = useState<PolicyConfig | null>(null);
  const [savingPolicy, setSavingPolicy] = useState(false);

  // Driver, Vehicle & Category View/Edit modals
  const [editingDriver, setEditingDriver] = useState<DriverRow | null>(null);
  const [editingVehicle, setEditingVehicle] = useState<VehicleRow | null>(null);
  const [editingCategory, setEditingCategory] = useState<CategoryRow | null>(null);
  const [savingEdit, setSavingEdit] = useState(false);
  const [uploadingField, setUploadingField] = useState<string | null>(null);

  const loadAll = async () => {
    setLoading(true);
    setError('');
    try {
      const [d, v, c, b, inc, p] = await Promise.all([
        apiJson<DriverRow[]>('/api/v1/admin/transport/drivers'),
        apiJson<VehicleRow[]>('/api/v1/admin/transport/vehicles'),
        apiJson<CategoryRow[]>('/api/v1/admin/transport/categories'),
        apiJson<BookingRow[]>('/api/v1/admin/transport/bookings'),
        apiJson<IncidentRow[]>('/api/v1/admin/transport/incidents'),
        apiJson<PolicyConfig>('/api/v1/admin/transport/policies'),
      ]);
      setDrivers(d);
      setVehicles(v);
      setCategories(c);
      setBookings(b);
      setIncidents(inc);
      setPolicy(p);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to load transport management data');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadAll();
  }, []);

  const verifyDriver = async (userId: string, status: 'approved' | 'rejected' | 'suspended', reason = '') => {
    await apiJson(`/api/v1/admin/transport/drivers/${userId}/verify`, {
      method: 'POST',
      body: JSON.stringify({ status, reason }),
    });
    setEditingDriver(null);
    await loadAll();
  };

  const verifyVehicle = async (id: string, status: 'approved' | 'rejected' | 'suspended') => {
    await apiJson(`/api/v1/admin/transport/vehicles/${id}/verify`, {
      method: 'POST',
      body: JSON.stringify({ status }),
    });
    setEditingVehicle(null);
    await loadAll();
  };

  const saveDriverEdit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editingDriver) return;
    setSavingEdit(true);
    try {
      await apiJson(`/api/v1/admin/transport/drivers/${editingDriver.user_id}`, {
        method: 'PATCH',
        body: JSON.stringify(editingDriver),
      });
      setEditingDriver(null);
      await loadAll();
    } finally {
      setSavingEdit(false);
    }
  };

  const saveVehicleEdit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editingVehicle) return;
    setSavingEdit(true);
    try {
      await apiJson(`/api/v1/admin/transport/vehicles/${editingVehicle.id}`, {
        method: 'PATCH',
        body: JSON.stringify(editingVehicle),
      });
      setEditingVehicle(null);
      await loadAll();
    } finally {
      setSavingEdit(false);
    }
  };

  const toggleCategory = async (cat: CategoryRow) => {
    await apiJson('/api/v1/admin/transport/categories', {
      method: 'POST',
      body: JSON.stringify({ ...cat, is_active: !cat.is_active }),
    });
    await loadAll();
  };

  const saveCategory = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editingCategory) return;
    setSavingEdit(true);
    try {
      await apiJson('/api/v1/admin/transport/categories', {
        method: 'POST',
        body: JSON.stringify(editingCategory),
      });
      setEditingCategory(null);
      await loadAll();
    } finally {
      setSavingEdit(false);
    }
  };

  const updateIncident = async (id: string, status: 'investigating' | 'resolved', admin_notes: string) => {
    await apiJson(`/api/v1/admin/transport/incidents/${id}`, {
      method: 'PATCH',
      body: JSON.stringify({ status, admin_notes }),
    });
    await loadAll();
  };

  const savePolicy = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!policy) return;
    setSavingPolicy(true);
    try {
      await apiJson('/api/v1/admin/transport/policies', {
        method: 'PATCH',
        body: JSON.stringify(policy),
      });
      await loadAll();
    } finally {
      setSavingPolicy(false);
    }
  };

  const handlePhotoFile = async (
    file: File | undefined,
    field: string,
    onDone: (url: string) => void,
  ) => {
    if (!file) return;
    setUploadingField(field);
    try {
      const url = await uploadTransportPhoto(file);
      onDone(url);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Photo upload failed');
    } finally {
      setUploadingField(null);
    }
  };

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-[#E4E7EC] bg-white p-5">
        <div>
          <p className="text-xs font-bold uppercase tracking-wider text-[#0F766E]">
            Transport & Vehicles
          </p>
          <h2 className="text-xl font-black text-[#101828]">
            Passenger Cab/Auto & Goods Transport Management
          </h2>
          <p className="text-sm text-[#475467]">
            Inspect & edit requester info, upload driver/vehicle photos, verify compliance, and manage categories & policies.
          </p>
        </div>
        <button
          onClick={loadAll}
          className="inline-flex items-center gap-2 rounded-xl border border-[#D0D5DD] px-3.5 py-2 text-xs font-bold text-[#344054] hover:bg-[#F9FAFB]"
        >
          <RefreshCw className="h-4 w-4" /> Refresh
        </button>
      </div>

      <div className="flex flex-wrap gap-2">
        {[
          { id: 'drivers', label: `Drivers (${drivers.length})` },
          { id: 'vehicles', label: `Vehicles (${vehicles.length})` },
          { id: 'categories', label: `Categories (${categories.length})` },
          { id: 'bookings', label: `Bookings (${bookings.length})` },
          { id: 'incidents', label: `Safety Incidents (${incidents.length})` },
          { id: 'policies', label: 'Transport Policies' },
        ].map((t) => (
          <button
            key={t.id}
            onClick={() => setSubTab(t.id as typeof subTab)}
            className={`rounded-xl px-4 py-2 text-xs font-bold border ${
              subTab === t.id
                ? 'bg-[#123D36] text-white border-[#123D36]'
                : 'bg-white text-[#344054] border-[#E4E7EC]'
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>

      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-800">
          {error}
        </div>
      )}

      {loading ? (
        <div className="rounded-2xl border border-[#E4E7EC] bg-white p-8 text-center text-sm text-[#475467]">
          Loading transport data...
        </div>
      ) : subTab === 'drivers' ? (
        <div className="overflow-x-auto rounded-2xl border border-[#E4E7EC] bg-white">
          <table className="w-full text-left text-sm">
            <thead className="border-b bg-[#F9FAFB] text-xs font-bold text-[#475467]">
              <tr>
                <th className="p-3">Driver</th>
                <th className="p-3">Driving Licence</th>
                <th className="p-3">Rating / Trips</th>
                <th className="p-3">Status</th>
                <th className="p-3">Actions</th>
              </tr>
            </thead>
            <tbody>
              {drivers.map((d) => (
                <tr key={d.user_id} className="border-b last:border-0">
                  <td className="p-3 flex items-center gap-3">
                    {d.photo_url ? (
                      <img src={d.photo_url} alt={d.full_name} className="h-10 w-10 rounded-full object-cover border" />
                    ) : (
                      <div className="h-10 w-10 rounded-full bg-[#F2F4F7] flex items-center justify-center text-xs font-bold text-[#475467]">
                        {d.full_name.slice(0, 2).toUpperCase()}
                      </div>
                    )}
                    <div>
                      <div className="font-bold text-[#101828]">{d.full_name}</div>
                      <div className="text-xs text-[#475467]">{d.phone_e164}</div>
                    </div>
                  </td>
                  <td className="p-3 text-xs">
                    {d.dl_number} ({d.dl_category || 'N/A'})
                    {d.dl_expiry && <div className="text-[#475467]">Exp: {d.dl_expiry}</div>}
                  </td>
                  <td className="p-3 text-xs">
                    ★ {d.rating_avg.toFixed(1)} · {d.total_trips} trips
                  </td>
                  <td className="p-3">
                    <span className="rounded-full bg-[#F2F4F7] px-2.5 py-1 text-xs font-bold capitalize">
                      {d.verification_status}
                    </span>
                  </td>
                  <td className="p-3">
                    <button
                      onClick={() => setEditingDriver({ ...d })}
                      className="inline-flex items-center gap-1.5 rounded-lg bg-[#123D36] px-3 py-1.5 text-xs font-bold text-white hover:bg-[#0F766E]"
                    >
                      <Eye className="h-3.5 w-3.5" /> Review & Verify
                    </button>
                  </td>
                </tr>
              ))}
              {drivers.length === 0 && (
                <tr>
                  <td colSpan={5} className="p-6 text-center text-[#475467]">
                    No transport drivers registered yet.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      ) : subTab === 'vehicles' ? (
        <div className="overflow-x-auto rounded-2xl border border-[#E4E7EC] bg-white">
          <table className="w-full text-left text-sm">
            <thead className="border-b bg-[#F9FAFB] text-xs font-bold text-[#475467]">
              <tr>
                <th className="p-3">Vehicle</th>
                <th className="p-3">Driver</th>
                <th className="p-3">Docs (RC / Ins / Permit)</th>
                <th className="p-3">Verification / Live</th>
                <th className="p-3">Actions</th>
              </tr>
            </thead>
            <tbody>
              {vehicles.map((v) => (
                <tr key={v.id} className="border-b last:border-0">
                  <td className="p-3">
                    <div className="flex items-center gap-3">
                      {v.front_photo_key ? (
                        <img src={v.front_photo_key} alt={v.registration_number} className="h-10 w-14 rounded-lg object-cover border" />
                      ) : null}
                      <div>
                        <div className="font-bold text-[#101828] flex items-center gap-1.5">
                          {v.segment === 'goods' ? <Truck className="h-4 w-4 text-[#0F766E]" /> : <Car className="h-4 w-4 text-[#0F766E]" />}
                          {v.registration_number}
                        </div>
                        <div className="text-xs text-[#475467]">
                          {v.category_name} · {v.make_model || 'N/A'} ·{' '}
                          {v.segment === 'goods' ? `${v.load_capacity_kg} kg` : `${v.seat_capacity} seats`}
                        </div>
                      </div>
                    </div>
                  </td>
                  <td className="p-3 text-xs">
                    <div className="font-semibold">{v.driver_name}</div>
                    <div className="text-[#475467]">{v.driver_phone}</div>
                  </td>
                  <td className="p-3 text-xs text-[#475467]">
                    RC: {v.rc_number || '—'} · Ins: {v.insurance_policy || '—'} · Permit: {v.permit_number || '—'}
                  </td>
                  <td className="p-3 text-xs">
                    <span className="font-bold capitalize">{v.verification_status}</span> ·{' '}
                    <span className="text-[#0F766E] font-semibold">{v.availability_status}</span>
                  </td>
                  <td className="p-3">
                    <button
                      onClick={() => setEditingVehicle({ ...v })}
                      className="inline-flex items-center gap-1.5 rounded-lg bg-[#123D36] px-3 py-1.5 text-xs font-bold text-white hover:bg-[#0F766E]"
                    >
                      <Eye className="h-3.5 w-3.5" /> Review & Verify
                    </button>
                  </td>
                </tr>
              ))}
              {vehicles.length === 0 && (
                <tr>
                  <td colSpan={5} className="p-6 text-center text-[#475467]">
                    No vehicles registered yet.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      ) : subTab === 'categories' ? (
        <div className="space-y-4">
          <div className="flex justify-end">
            <button
              onClick={() =>
                setEditingCategory({
                  slug: '',
                  segment: 'passenger',
                  name: '',
                  odia_name: '',
                  description: '',
                  default_seats: 4,
                  default_capacity_kg: 0,
                  sort_order: 70,
                  is_active: true,
                })
              }
              className="rounded-xl bg-[#123D36] px-4 py-2 text-xs font-bold text-white"
            >
              + Add Vehicle Category
            </button>
          </div>
          <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3">
            {categories.map((c) => (
              <div key={c.slug} className="rounded-2xl border border-[#E4E7EC] bg-white p-4 space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-bold uppercase text-[#0F766E]">{c.segment}</span>
                  <div className="flex items-center gap-2">
                    <button
                      onClick={() => setEditingCategory({ ...c })}
                      className="rounded-lg border px-2 py-0.5 text-xs font-bold text-[#344054]"
                    >
                      Edit
                    </button>
                    <button
                      onClick={() => toggleCategory(c)}
                      className={`rounded-full px-2.5 py-0.5 text-xs font-bold ${
                        c.is_active ? 'bg-emerald-100 text-emerald-800' : 'bg-gray-100 text-gray-600'
                      }`}
                    >
                      {c.is_active ? 'Active' : 'Inactive'}
                    </button>
                  </div>
                </div>
                <div className="font-bold text-[#101828]">
                  {c.name} {c.odia_name && <span className="text-xs text-[#475467]">({c.odia_name})</span>}
                </div>
                <p className="text-xs text-[#475467]">{c.description}</p>
                <div className="text-xs font-semibold text-[#344054]">
                  {c.segment === 'goods' ? `Default load: ${c.default_capacity_kg} kg` : `Default seats: ${c.default_seats}`}
                </div>
              </div>
            ))}
          </div>
        </div>
      ) : subTab === 'bookings' ? (
        <div className="overflow-x-auto rounded-2xl border border-[#E4E7EC] bg-white">
          <table className="w-full text-left text-sm">
            <thead className="border-b bg-[#F9FAFB] text-xs font-bold text-[#475467]">
              <tr>
                <th className="p-3">Reference</th>
                <th className="p-3">Vehicle / Driver</th>
                <th className="p-3">Route</th>
                <th className="p-3">Quote</th>
                <th className="p-3">Status</th>
              </tr>
            </thead>
            <tbody>
              {bookings.map((b) => (
                <tr key={b.id} className="border-b last:border-0">
                  <td className="p-3 text-xs font-bold">
                    {b.reference_code}
                    <div className="text-[#475467] uppercase">{b.segment}</div>
                  </td>
                  <td className="p-3 text-xs">
                    {b.category_name} ({b.vehicle_plate})
                    <div className="text-[#475467]">{b.driver_name}</div>
                  </td>
                  <td className="p-3 text-xs">
                    {b.pickup_address} → {b.destination_address}
                  </td>
                  <td className="p-3 text-xs font-bold">
                    {b.quoted_fare_minor > 0 ? `₹${(b.quoted_fare_minor / 100).toFixed(0)}` : '—'}
                  </td>
                  <td className="p-3 text-xs font-bold uppercase">{b.status}</td>
                </tr>
              ))}
              {bookings.length === 0 && (
                <tr>
                  <td colSpan={5} className="p-6 text-center text-[#475467]">
                    No transport bookings yet.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      ) : subTab === 'incidents' ? (
        <div className="overflow-x-auto rounded-2xl border border-[#E4E7EC] bg-white">
          <table className="w-full text-left text-sm">
            <thead className="border-b bg-[#F9FAFB] text-xs font-bold text-[#475467]">
              <tr>
                <th className="p-3">Category</th>
                <th className="p-3">Description</th>
                <th className="p-3">Status</th>
                <th className="p-3">Actions</th>
              </tr>
            </thead>
            <tbody>
              {incidents.map((inc) => (
                <tr key={inc.id} className="border-b last:border-0">
                  <td className="p-3 text-xs font-bold">{inc.category}</td>
                  <td className="p-3 text-xs">{inc.description}</td>
                  <td className="p-3 text-xs font-bold uppercase">{inc.status}</td>
                  <td className="p-3 flex gap-2">
                    <button
                      onClick={() => updateIncident(inc.id, 'investigating', inc.admin_notes || 'Under Admin review')}
                      className="rounded-lg border px-2.5 py-1 text-xs font-bold"
                    >
                      Investigate
                    </button>
                    <button
                      onClick={() => updateIncident(inc.id, 'resolved', inc.admin_notes || 'Resolved by Admin')}
                      className="rounded-lg bg-emerald-600 px-2.5 py-1 text-xs font-bold text-white"
                    >
                      Resolve
                    </button>
                  </td>
                </tr>
              ))}
              {incidents.length === 0 && (
                <tr>
                  <td colSpan={4} className="p-6 text-center text-[#475467]">
                    No safety incidents reported.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      ) : (
        policy && (
          <form onSubmit={savePolicy} className="max-w-xl space-y-4 rounded-2xl border border-[#E4E7EC] bg-white p-6">
            <h3 className="font-bold text-[#101828] flex items-center gap-2">
              <ShieldAlert className="h-4 w-4 text-[#0F766E]" /> Availability & Discovery Policies
            </h3>
            <div className="grid gap-4 sm:grid-cols-2 text-xs">
              <label className="space-y-1">
                <span className="font-semibold">Location Stale Timeout (mins)</span>
                <input
                  type="number"
                  min={1}
                  value={policy.location_stale_minutes}
                  onChange={(e) => setPolicy({ ...policy, location_stale_minutes: Number(e.target.value) })}
                  className="w-full rounded-lg border p-2"
                />
              </label>
              <label className="space-y-1">
                <span className="font-semibold">Default Radius (km)</span>
                <input
                  type="number"
                  min={1}
                  value={policy.default_radius_km}
                  onChange={(e) => setPolicy({ ...policy, default_radius_km: Number(e.target.value) })}
                  className="w-full rounded-lg border p-2"
                />
              </label>
              <label className="space-y-1">
                <span className="font-semibold">Expanded Radius (km)</span>
                <input
                  type="number"
                  min={1}
                  value={policy.expanded_radius_km}
                  onChange={(e) => setPolicy({ ...policy, expanded_radius_km: Number(e.target.value) })}
                  className="w-full rounded-lg border p-2"
                />
              </label>
              <label className="space-y-1">
                <span className="font-semibold">Max Search Radius (km)</span>
                <input
                  type="number"
                  min={1}
                  value={policy.max_radius_km}
                  onChange={(e) => setPolicy({ ...policy, max_radius_km: Number(e.target.value) })}
                  className="w-full rounded-lg border p-2"
                />
              </label>
              <label className="space-y-1">
                <span className="font-semibold">Quote Expiry (mins)</span>
                <input
                  type="number"
                  min={5}
                  value={policy.quote_expiry_minutes}
                  onChange={(e) => setPolicy({ ...policy, quote_expiry_minutes: Number(e.target.value) })}
                  className="w-full rounded-lg border p-2"
                />
              </label>
            </div>
            <label className="flex items-center gap-2 text-xs font-semibold">
              <input
                type="checkbox"
                checked={policy.booking_enabled}
                onChange={(e) => setPolicy({ ...policy, booking_enabled: e.target.checked })}
              />
              Transport Booking Enabled
            </label>
            <button
              type="submit"
              disabled={savingPolicy}
              className="rounded-xl bg-[#123D36] px-4 py-2 text-xs font-bold text-white"
            >
              {savingPolicy ? 'Saving...' : 'Save Policies'}
            </button>
          </form>
        )
      )}

      {/* Driver View & Edit Modal */}
      {editingDriver && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <div className="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl bg-white p-6 space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="text-lg font-black text-[#101828]">Driver Details & Verification</h3>
              <button onClick={() => setEditingDriver(null)}><X className="h-5 w-5" /></button>
            </div>
            <div className="flex items-center gap-4">
              {editingDriver.photo_url ? (
                <img src={editingDriver.photo_url} alt={editingDriver.full_name} className="h-20 w-20 rounded-xl object-cover border" />
              ) : (
                <div className="h-20 w-20 rounded-xl bg-[#F2F4F7] flex items-center justify-center text-xs text-[#475467]">No Photo</div>
              )}
              <div className="flex flex-wrap gap-2">
                <label className="cursor-pointer inline-flex items-center gap-1 rounded-lg border px-3 py-1.5 text-xs font-bold">
                  <Upload className="h-3.5 w-3.5" /> {uploadingField === 'driver_photo' ? 'Uploading...' : 'Gallery'}
                  <input type="file" accept="image/*" className="hidden" onChange={(e) => handlePhotoFile(e.target.files?.[0], 'driver_photo', (url) => setEditingDriver({ ...editingDriver, photo_url: url }))} />
                </label>
                <label className="cursor-pointer inline-flex items-center gap-1 rounded-lg border px-3 py-1.5 text-xs font-bold">
                  <Camera className="h-3.5 w-3.5" /> Camera
                  <input type="file" accept="image/*" capture="user" className="hidden" onChange={(e) => handlePhotoFile(e.target.files?.[0], 'driver_photo', (url) => setEditingDriver({ ...editingDriver, photo_url: url }))} />
                </label>
              </div>
            </div>
            <form onSubmit={saveDriverEdit} className="space-y-3 text-xs">
              <label className="block"><span className="font-semibold">Full Name</span><input value={editingDriver.full_name} onChange={(e) => setEditingDriver({ ...editingDriver, full_name: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label className="block"><span className="font-semibold">Phone</span><input value={editingDriver.phone_e164} onChange={(e) => setEditingDriver({ ...editingDriver, phone_e164: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <div className="grid grid-cols-2 gap-3">
                <label className="block"><span className="font-semibold">DL Number</span><input value={editingDriver.dl_number} onChange={(e) => setEditingDriver({ ...editingDriver, dl_number: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
                <label className="block"><span className="font-semibold">DL Category</span><input value={editingDriver.dl_category} onChange={(e) => setEditingDriver({ ...editingDriver, dl_category: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              </div>
              <label className="block"><span className="font-semibold">DL Expiry (YYYY-MM-DD)</span><input value={editingDriver.dl_expiry ?? ''} onChange={(e) => setEditingDriver({ ...editingDriver, dl_expiry: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <div className="flex flex-wrap gap-2 pt-2">
                <button type="submit" disabled={savingEdit} className="rounded-xl bg-[#123D36] px-4 py-2 font-bold text-white">{savingEdit ? 'Saving...' : 'Save Changes'}</button>
                <button type="button" onClick={() => verifyDriver(editingDriver.user_id, 'approved')} className="rounded-xl bg-emerald-600 px-4 py-2 font-bold text-white">Approve</button>
                <button type="button" onClick={() => verifyDriver(editingDriver.user_id, 'rejected', 'Documents incomplete')} className="rounded-xl border border-rose-300 px-4 py-2 font-bold text-rose-700">Reject</button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Vehicle View & Edit Modal */}
      {editingVehicle && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <div className="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-2xl bg-white p-6 space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="text-lg font-black text-[#101828]">Vehicle Details, Photos & Verification</h3>
              <button onClick={() => setEditingVehicle(null)}><X className="h-5 w-5" /></button>
            </div>
            <div className="grid grid-cols-3 gap-3 text-xs">
              {[
                { label: 'Front Photo', key: 'front_photo_key' as const },
                { label: 'Side Photo', key: 'side_photo_key' as const },
                { label: 'Interior Photo', key: 'interior_photo_key' as const },
              ].map((slot) => (
                <div key={slot.key} className="rounded-xl border p-2.5 space-y-2">
                  <div className="font-bold">{slot.label}</div>
                  {editingVehicle[slot.key] ? (
                    <img src={editingVehicle[slot.key]} alt={slot.label} className="h-24 w-full rounded-lg object-cover border" />
                  ) : (
                    <div className="h-24 w-full rounded-lg bg-[#F2F4F7] flex items-center justify-center text-[#475467]">No Photo</div>
                  )}
                  <div className="flex gap-1.5">
                    <label className="cursor-pointer flex-1 text-center rounded-lg border py-1 font-bold">
                      {uploadingField === slot.key ? '...' : 'Gallery'}
                      <input type="file" accept="image/*" className="hidden" onChange={(e) => handlePhotoFile(e.target.files?.[0], slot.key, (url) => setEditingVehicle({ ...editingVehicle, [slot.key]: url }))} />
                    </label>
                    <label className="cursor-pointer flex-1 text-center rounded-lg border py-1 font-bold">
                      Camera
                      <input type="file" accept="image/*" capture="environment" className="hidden" onChange={(e) => handlePhotoFile(e.target.files?.[0], slot.key, (url) => setEditingVehicle({ ...editingVehicle, [slot.key]: url }))} />
                    </label>
                  </div>
                </div>
              ))}
            </div>
            <form onSubmit={saveVehicleEdit} className="grid grid-cols-2 gap-3 text-xs">
              <label><span className="font-semibold">Registration #</span><input value={editingVehicle.registration_number} onChange={(e) => setEditingVehicle({ ...editingVehicle, registration_number: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Make / Model</span><input value={editingVehicle.make_model} onChange={(e) => setEditingVehicle({ ...editingVehicle, make_model: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Seats</span><input type="number" value={editingVehicle.seat_capacity} onChange={(e) => setEditingVehicle({ ...editingVehicle, seat_capacity: Number(e.target.value) })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Load Capacity (kg)</span><input type="number" value={editingVehicle.load_capacity_kg} onChange={(e) => setEditingVehicle({ ...editingVehicle, load_capacity_kg: Number(e.target.value) })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">RC Number</span><input value={editingVehicle.rc_number} onChange={(e) => setEditingVehicle({ ...editingVehicle, rc_number: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Insurance Policy</span><input value={editingVehicle.insurance_policy} onChange={(e) => setEditingVehicle({ ...editingVehicle, insurance_policy: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Insurance Expiry</span><input value={editingVehicle.insurance_expiry ?? ''} onChange={(e) => setEditingVehicle({ ...editingVehicle, insurance_expiry: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Permit Number</span><input value={editingVehicle.permit_number} onChange={(e) => setEditingVehicle({ ...editingVehicle, permit_number: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Permit Expiry (YYYY-MM-DD)</span><input value={editingVehicle.permit_expiry ?? ''} onChange={(e) => setEditingVehicle({ ...editingVehicle, permit_expiry: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Fitness Expiry (YYYY-MM-DD)</span><input value={editingVehicle.fitness_expiry ?? ''} onChange={(e) => setEditingVehicle({ ...editingVehicle, fitness_expiry: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">PUC Expiry (YYYY-MM-DD)</span><input value={editingVehicle.puc_expiry ?? ''} onChange={(e) => setEditingVehicle({ ...editingVehicle, puc_expiry: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Coverage Radius (km)</span><input type="number" value={editingVehicle.coverage_radius_km ?? 10} onChange={(e) => setEditingVehicle({ ...editingVehicle, coverage_radius_km: Number(e.target.value) })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <div className="col-span-2 rounded-xl bg-[#F9FAFB] p-3 text-xs text-[#475467]">
                <strong>Driver:</strong> {editingVehicle.driver_name} ({editingVehicle.driver_phone}) ·{' '}
                <strong>Localities:</strong> {(editingVehicle.service_localities ?? []).join(', ') || 'All nearby'}
              </div>
              <div className="col-span-2 flex flex-wrap gap-2 pt-2">
                <button type="submit" disabled={savingEdit} className="rounded-xl bg-[#123D36] px-4 py-2 font-bold text-white">{savingEdit ? 'Saving...' : 'Save Changes'}</button>
                <button type="button" onClick={() => verifyVehicle(editingVehicle.id, 'approved')} className="rounded-xl bg-emerald-600 px-4 py-2 font-bold text-white">Approve Vehicle</button>
                <button type="button" onClick={() => verifyVehicle(editingVehicle.id, 'rejected')} className="rounded-xl border border-rose-300 px-4 py-2 font-bold text-rose-700">Reject</button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Add / Edit Vehicle Category Modal */}
      {editingCategory && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <div className="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl bg-white p-6 space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="text-lg font-black text-[#101828]">Vehicle Category Configuration</h3>
              <button onClick={() => setEditingCategory(null)}><X className="h-5 w-5" /></button>
            </div>
            <form onSubmit={saveCategory} className="grid grid-cols-2 gap-3 text-xs">
              <label><span className="font-semibold">Slug *</span><input required value={editingCategory.slug} onChange={(e) => setEditingCategory({ ...editingCategory, slug: e.target.value })} placeholder="e.g. tempo_traveller" className="mt-1 w-full rounded-lg border p-2" /></label>
              <label>
                <span className="font-semibold">Segment *</span>
                <select value={editingCategory.segment} onChange={(e) => setEditingCategory({ ...editingCategory, segment: e.target.value as 'passenger' | 'goods' })} className="mt-1 w-full rounded-lg border p-2">
                  <option value="passenger">Passenger</option>
                  <option value="goods">Goods</option>
                </select>
              </label>
              <label><span className="font-semibold">Name *</span><input required value={editingCategory.name} onChange={(e) => setEditingCategory({ ...editingCategory, name: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Odia Name</span><input value={editingCategory.odia_name} onChange={(e) => setEditingCategory({ ...editingCategory, odia_name: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label className="col-span-2"><span className="font-semibold">Description</span><input value={editingCategory.description} onChange={(e) => setEditingCategory({ ...editingCategory, description: e.target.value })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Default Seats</span><input type="number" value={editingCategory.default_seats} onChange={(e) => setEditingCategory({ ...editingCategory, default_seats: Number(e.target.value) })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Default Capacity (kg)</span><input type="number" value={editingCategory.default_capacity_kg} onChange={(e) => setEditingCategory({ ...editingCategory, default_capacity_kg: Number(e.target.value) })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label><span className="font-semibold">Sort Order</span><input type="number" value={editingCategory.sort_order} onChange={(e) => setEditingCategory({ ...editingCategory, sort_order: Number(e.target.value) })} className="mt-1 w-full rounded-lg border p-2" /></label>
              <label className="flex items-center gap-2 pt-5 font-semibold"><input type="checkbox" checked={editingCategory.is_active} onChange={(e) => setEditingCategory({ ...editingCategory, is_active: e.target.checked })} /> Active</label>
              <div className="col-span-2 pt-2">
                <button type="submit" disabled={savingEdit} className="rounded-xl bg-[#123D36] px-4 py-2 font-bold text-white">{savingEdit ? 'Saving...' : 'Save Category'}</button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
