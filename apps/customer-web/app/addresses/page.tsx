'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { MapPin, Pencil, Plus, Trash2 } from 'lucide-react';
import { api, apiErrorMessage, envelopeData, getAccessToken } from '@/lib/api';
import { addressToForm, emptyAddressForm, type AddressFormValues, type CustomerAddress } from '@/lib/address';
import { useAppUI } from '@/lib/store';

const fieldCls =
  'w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm outline-none focus:border-teal dark:border-slate-700 dark:bg-[#0B1320] dark:text-white';
const labelCls = 'mb-1 block text-xs font-semibold text-slate-500';

export default function AddressesPage() {
  const router = useRouter();
  const { t, toast } = useAppUI();
  const [items, setItems] = useState<CustomerAddress[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [editing, setEditing] = useState<CustomerAddress | null>(null);
  const [showForm, setShowForm] = useState(false);

  async function load() {
    setLoading(true);
    setError('');
    try {
      const res = await api.get('/customer/addresses');
      setItems(envelopeData<CustomerAddress[]>(res as never) ?? []);
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not load your addresses.'));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    if (!getAccessToken()) {
      router.replace('/login');
      return;
    }
    const t = setTimeout(() => void load(), 0);
    return () => clearTimeout(t);
  }, [router]);

  async function remove(id: string) {
    if (!window.confirm('Delete this address?')) return;
    try {
      await api.delete(`/customer/addresses/${id}`);
      toast(t('Address deleted', 'ଠିକଣା ଡିଲିଟ୍ ହୋଇଛି'), 'info');
      await load();
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not delete this address.'));
    }
  }

  return (
    <div className="mx-auto max-w-3xl px-4 pb-20 pt-6">
      <div className="glass-teal relative overflow-hidden rounded-3xl p-6 text-white">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3.5">
            <span className="flex h-12 w-12 items-center justify-center rounded-2xl bg-white/15 backdrop-blur-md">
              <MapPin size={24} />
            </span>
            <div>
              <h1 className="text-2xl font-extrabold tracking-tight">{t('Saved addresses', 'ସେଭ୍ ଠିକଣା')}</h1>
              <p className="text-xs text-teal-100/90">
                {t('Manage delivery locations, PIN codes and contact details', 'ଡେଲିଭରି ଠିକଣା ଏବଂ ପିନ୍ କୋଡ୍ ପରିଚାଳନା କରନ୍ତୁ')}
              </p>
            </div>
          </div>
          <button
            className="inline-flex items-center gap-1.5 rounded-full bg-white px-4 py-2 text-xs font-extrabold text-teal-deep shadow-md transition hover:scale-105"
            onClick={() => {
              setEditing(null);
              setShowForm((v) => !v);
            }}
          >
            <Plus size={15} /> {t('Add address', 'ନୂଆ ଠିକଣା')}
          </button>
        </div>
      </div>

      {error && <p className="mt-4 rounded-card border border-rose-200 bg-rose-50 p-3 text-sm text-rose-700">{error}</p>}

      {showForm && (
        <AddressForm
          initial={editing ? addressToForm(editing) : emptyAddressForm}
          editingId={editing?.id}
          onCancel={() => setShowForm(false)}
          onSaved={() => {
            setShowForm(false);
            setEditing(null);
            void load();
          }}
        />
      )}

      {loading ? (
        <div className="mt-6 space-y-3" aria-label="Loading">
          {[0, 1].map((i) => (
            <div key={i} className="h-24 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
          ))}
        </div>
      ) : items.length === 0 ? (
        <p className="mt-10 text-center text-sm text-slate-500">
          No saved addresses yet. Add your home or work address for faster checkout and service bookings.
        </p>
      ) : (
        <div className="mt-6 space-y-3">
          {items.map((a) => (
            <article
              key={a.id}
              className="card-lift flex items-start gap-3 rounded-2xl border border-teal-100/80 bg-white p-4 dark:border-slate-800 dark:bg-[#112031]"
            >
              <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-teal-50 text-teal dark:bg-[#12323B]">
                <MapPin size={18} />
              </span>
              <div className="min-w-0 flex-1">
                <p className="flex flex-wrap items-center gap-2 font-bold text-slate-900 dark:text-white">
                  {a.label}
                  {a.is_default && (
                    <span className="rounded-full bg-teal-50 px-2 py-0.5 text-[11px] font-bold text-teal-deep dark:bg-[#12323B] dark:text-teal-100">
                      Default
                    </span>
                  )}
                </p>
                <p className="mt-0.5 text-sm text-slate-500 dark:text-slate-400">
                  {[a.recipient_name, a.address_line1, a.locality, a.city, a.postal_code].filter(Boolean).join(' · ')}
                </p>
                <p className="text-xs text-slate-400">{a.contact_phone}</p>
              </div>
              <div className="flex shrink-0 gap-1">
                <button
                  aria-label="Edit address"
                  className="rounded-full border border-slate-200 p-2 text-slate-600 hover:text-teal dark:border-slate-700 dark:text-slate-300"
                  onClick={() => {
                    setEditing(a);
                    setShowForm(true);
                  }}
                >
                  <Pencil size={15} />
                </button>
                <button
                  aria-label="Delete address"
                  className="rounded-full border border-slate-200 p-2 text-slate-600 hover:text-rose-600 dark:border-slate-700 dark:text-slate-300"
                  onClick={() => void remove(a.id)}
                >
                  <Trash2 size={15} />
                </button>
              </div>
            </article>
          ))}
        </div>
      )}

      <p className="mt-8 text-center text-sm">
        <Link href="/profile" className="font-semibold text-teal hover:underline">
          ← Back to profile
        </Link>
      </p>
    </div>
  );
}

export function AddressForm({
  initial,
  editingId,
  onCancel,
  onSaved,
}: {
  initial: AddressFormValues;
  editingId?: string;
  onCancel: () => void;
  onSaved: () => void;
}) {
  const [form, setForm] = useState<AddressFormValues>(initial);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    const t = setTimeout(() => setForm(initial), 0);
    return () => clearTimeout(t);
  }, [initial]);

  async function save() {
    setSaving(true);
    setError('');
    const payload = {
      label: form.label.trim(),
      recipient_name: form.recipient_name.trim(),
      address_line1: form.address_line1.trim(),
      locality: form.locality.trim(),
      landmark: form.landmark.trim(),
      city: form.city.trim(),
      state: form.state.trim(),
      postal_code: form.postal_code.trim(),
      contact_phone: form.contact_phone.trim(),
      is_default: form.is_default,
    };
    try {
      if (editingId) {
        await api.put(`/customer/addresses/${editingId}`, payload);
      } else {
        await api.post('/customer/addresses', payload);
      }
      onSaved();
    } catch (err) {
      setError(apiErrorMessage(err, 'Address could not be saved. Check your details and try again.'));
    } finally {
      setSaving(false);
    }
  }

  const set = (key: keyof AddressFormValues) => (value: string | boolean) =>
    setForm((prev) => ({ ...prev, [key]: value }));

  return (
    <form
      className="mt-6 space-y-3 rounded-card border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#152232]"
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
    >
      <h2 className="font-extrabold text-slate-900 dark:text-white">{editingId ? 'Edit address' : 'Add address'}</h2>
      {error && <p className="rounded-lg bg-rose-50 px-3 py-2 text-sm text-rose-700">{error}</p>}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label>
          <span className={labelCls}>Label</span>
          <input className={fieldCls} value={form.label} onChange={(e) => set('label')(e.target.value)} required />
        </label>
        <label>
          <span className={labelCls}>Recipient name</span>
          <input className={fieldCls} value={form.recipient_name} onChange={(e) => set('recipient_name')(e.target.value)} required />
        </label>
        <label className="sm:col-span-2">
          <span className={labelCls}>Address line 1</span>
          <input className={fieldCls} value={form.address_line1} onChange={(e) => set('address_line1')(e.target.value)} required />
        </label>
        <label>
          <span className={labelCls}>Locality</span>
          <input className={fieldCls} value={form.locality} onChange={(e) => set('locality')(e.target.value)} required />
        </label>
        <label>
          <span className={labelCls}>Landmark (optional)</span>
          <input className={fieldCls} value={form.landmark} onChange={(e) => set('landmark')(e.target.value)} />
        </label>
        <label>
          <span className={labelCls}>City</span>
          <select className={fieldCls} value={form.city} onChange={(e) => set('city')(e.target.value)}>
            <option>Jajpur</option>
            <option>Cuttack</option>
          </select>
        </label>
        <label>
          <span className={labelCls}>State</span>
          <input className={fieldCls} value={form.state} onChange={(e) => set('state')(e.target.value)} />
        </label>
        <label>
          <span className={labelCls}>PIN code</span>
          <input className={fieldCls} value={form.postal_code} onChange={(e) => set('postal_code')(e.target.value)} inputMode="numeric" />
        </label>
        <label>
          <span className={labelCls}>Contact phone</span>
          <input className={fieldCls} value={form.contact_phone} onChange={(e) => set('contact_phone')(e.target.value)} inputMode="tel" required />
        </label>
      </div>
      <label className="flex items-center gap-2 text-sm font-semibold text-slate-700 dark:text-slate-200">
        <input type="checkbox" checked={form.is_default} onChange={(e) => set('is_default')(e.target.checked)} className="h-4 w-4 accent-[#0F766E]" />
        Set as default address
      </label>
      <div className="flex gap-2">
        <button
          type="submit"
          disabled={saving}
          className="rounded-full bg-teal px-5 py-2.5 text-sm font-bold text-white hover:bg-teal-deep disabled:opacity-50"
        >
          {saving ? 'Saving…' : 'Save address'}
        </button>
        <button type="button" className="rounded-full border border-slate-300 px-5 py-2.5 text-sm font-bold text-slate-600 dark:border-slate-700 dark:text-slate-300" onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}
