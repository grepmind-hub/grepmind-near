'use client';

import { Suspense, useEffect, useState } from 'react';
import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { BadgeCheck, Clock3, Search, Stethoscope, Truck } from 'lucide-react';
import { fetchBusinesses, getLocation, searchUniversal } from '@/lib/data';
import type { Business } from '@/lib/types';
import { BusinessCard, ItemCard } from '@/components/cards';
import { useAppUI } from '@/lib/store';

const GROUPS = [
  { id: '', label: 'All' },
  { id: 'businesses', label: 'Places' },
  { id: 'products', label: 'Products' },
  { id: 'services', label: 'Services' },
  { id: 'doctors', label: 'Doctors' },
] as const;

export default function SearchPage() {
  return (
    <Suspense fallback={<SearchFallback />}>
      <SearchInner />
    </Suspense>
  );
}

function SearchFallback() {
  return (
    <div className="mx-auto max-w-6xl px-4 py-6" aria-label="Loading search">
      <div className="h-10 w-48 animate-pulse rounded bg-teal-50 dark:bg-slate-800" />
      <div className="mt-4 h-11 animate-pulse rounded-full bg-teal-50 dark:bg-slate-800" />
      <div className="mt-6 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {[0, 1, 2].map((i) => (
          <div key={i} className="h-44 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
        ))}
      </div>
    </div>
  );
}

function SearchInner() {
  const params = useSearchParams();
  const { t } = useAppUI();
  const initialQ = params.get('q') ?? '';
  const initialCategory = params.get('category') ?? '';
  const [query, setQuery] = useState(initialQ);
  const [group, setGroup] = useState<string>(initialCategory ? 'businesses' : '');
  const [category, setCategory] = useState(initialCategory);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [businesses, setBusinesses] = useState<Business[]>([]);
  const [products, setProducts] = useState<Awaited<ReturnType<typeof searchUniversal>>['products']>([]);
  const [services, setServices] = useState<Awaited<ReturnType<typeof searchUniversal>>['services']>([]);
  const [doctors, setDoctors] = useState<Awaited<ReturnType<typeof searchUniversal>>['doctors']>([]);
  const [searched, setSearched] = useState(false);
  const [openOnly, setOpenOnly] = useState(false);
  const [verifiedOnly, setVerifiedOnly] = useState(false);
  const [deliveryOnly, setDeliveryOnly] = useState(false);

  async function run(q: string, grp: string, cat: string) {
    const { city, locality } = getLocation();
    setLoading(true);
    setError('');
    try {
      if (q.trim() === '' && cat === '') {
        const list = await fetchBusinesses({ city, locality, limit: 24 });
        setBusinesses(list);
        setProducts([]);
        setServices([]);
        setDoctors([]);
      } else if (cat !== '' && q.trim() === '') {
        const list = await fetchBusinesses({ city, locality, category_slug: cat, limit: 24 });
        setBusinesses(list);
        setProducts([]);
        setServices([]);
        setDoctors([]);
      } else {
        const results = await searchUniversal(q.trim(), {
          city,
          locality,
          group: grp === '' ? undefined : grp,
          limit: 24,
        });
        setBusinesses(results.businesses);
        setProducts(results.products);
        setServices(results.services);
        setDoctors(results.doctors);
      }
      setSearched(true);
    } catch {
      setError('Search failed. Please retry.');
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    const t = setTimeout(
      () => void run(initialQ, initialCategory ? 'businesses' : '', initialCategory),
      0,
    );
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (!searched) return;
    const t = setTimeout(() => void run(query, group, category), 300);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [query, group, category]);

  const filteredBusinesses = businesses.filter((b) => {
    if (openOnly && !b.is_open_now) return false;
    if (verifiedOnly && b.verification_status !== 'verified') return false;
    if (deliveryOnly && !b.delivery_enabled) return false;
    return true;
  });

  const showBusinesses = group === '' || group === 'businesses';
  const showProducts = group === '' || group === 'products';
  const showServices = group === '' || group === 'services';
  const showDoctors = group === '' || group === 'doctors';
  const hasAny =
    filteredBusinesses.length + products.length + services.length + doctors.length > 0;

  return (
    <div className="mx-auto max-w-6xl px-4 py-6 pb-20">
      <h1 className="text-2xl font-extrabold tracking-tight text-slate-900 dark:text-white">{t('Search', 'ଖୋଜନ୍ତୁ')}</h1>
      <form
        className="mt-4 flex items-center gap-2 rounded-full border border-teal-100 bg-white p-1.5 shadow-md dark:border-slate-700 dark:bg-[#112031]"
        onSubmit={(e) => {
          e.preventDefault();
          void run(query, group, category);
        }}
      >
        <Search size={18} className="ml-3 shrink-0 text-teal" />
        <input
          aria-label="Search"
          className="w-full bg-transparent text-sm text-slate-800 outline-none dark:text-white"
          placeholder="Search products, services, doctors, places…"
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            if (e.target.value.trim() !== '') setCategory('');
          }}
        />
        <button className="metallic-btn shrink-0 rounded-full px-5 py-2 text-sm font-bold text-white">
          {t('Search', 'ଖୋଜନ୍ତୁ')}
        </button>
      </form>

      <div className="mt-4 flex flex-wrap items-center gap-2" role="tablist" aria-label="Result groups">
        {GROUPS.map((g) => (
          <button
            key={g.id || 'all'}
            role="tab"
            aria-selected={group === g.id}
            onClick={() => setGroup(g.id)}
            className={`rounded-full px-3.5 py-1.5 text-sm font-bold transition ${
              group === g.id ? 'metallic-btn text-white' : 'border border-teal-100 bg-white text-teal-deep dark:border-slate-700 dark:bg-[#112031] dark:text-teal-200'
            }`}
          >
            {g.label}
          </button>
        ))}

        <div className="ml-auto flex flex-wrap gap-1.5">
          <button
            type="button"
            onClick={() => setOpenOnly((v) => !v)}
            className={`inline-flex items-center gap-1 rounded-full border px-3 py-1 text-xs font-bold transition ${
              openOnly
                ? 'border-emerald-500 bg-emerald-50 text-emerald-700 dark:bg-emerald-950/50 dark:text-emerald-300'
                : 'border-slate-200 bg-white text-slate-600 dark:border-slate-700 dark:bg-[#112031] dark:text-slate-300'
            }`}
          >
            <Clock3 size={12} /> Open now
          </button>
          <button
            type="button"
            onClick={() => setVerifiedOnly((v) => !v)}
            className={`inline-flex items-center gap-1 rounded-full border px-3 py-1 text-xs font-bold transition ${
              verifiedOnly
                ? 'border-teal bg-teal-50 text-teal-deep dark:bg-teal/20 dark:text-teal-200'
                : 'border-slate-200 bg-white text-slate-600 dark:border-slate-700 dark:bg-[#112031] dark:text-slate-300'
            }`}
          >
            <BadgeCheck size={12} /> Verified
          </button>
          <button
            type="button"
            onClick={() => setDeliveryOnly((v) => !v)}
            className={`inline-flex items-center gap-1 rounded-full border px-3 py-1 text-xs font-bold transition ${
              deliveryOnly
                ? 'border-teal bg-teal-50 text-teal-deep dark:bg-teal/20 dark:text-teal-200'
                : 'border-slate-200 bg-white text-slate-600 dark:border-slate-700 dark:bg-[#112031] dark:text-slate-300'
            }`}
          >
            <Truck size={12} /> Delivery
          </button>
        </div>
      </div>

      {loading && <p className="mt-8 text-sm text-slate-500">Searching…</p>}
      {error && (
        <p className="mt-8 rounded-card border border-rose-200 bg-rose-50 p-4 text-sm text-rose-700">
          {error}{' '}
          <button className="font-bold underline" onClick={() => void run(query, group, category)}>
            Retry
          </button>
        </p>
      )}

      {!loading && searched && !hasAny && !error && (
        <div className="mt-10 text-center">
          <Search size={36} className="mx-auto text-teal/50" />
          <p className="mt-3 font-bold text-slate-800 dark:text-white">No results found</p>
          <p className="mt-1 text-sm text-slate-500">Try a different spelling, clear filters, or pick a nearby locality.</p>
        </div>
      )}

      {showBusinesses && filteredBusinesses.length > 0 && (
        <section className="mt-8">
          <h2 className="mb-3 text-base font-extrabold text-slate-900 dark:text-white">Places</h2>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {filteredBusinesses.map((b) => (
              <BusinessCard key={b.id} business={b} />
            ))}
          </div>
        </section>
      )}

      {showProducts && products.length > 0 && (
        <section className="mt-8">
          <h2 className="mb-3 text-base font-extrabold text-slate-900 dark:text-white">Products</h2>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
            {products.map((p) => (
              <ItemCard key={p.id} item={p} />
            ))}
          </div>
        </section>
      )}

      {showServices && services.length > 0 && (
        <section className="mt-8">
          <h2 className="mb-3 text-base font-extrabold text-slate-900 dark:text-white">Services</h2>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
            {services.map((s) => (
              <ItemCard key={s.id} item={s} />
            ))}
          </div>
        </section>
      )}

      {showDoctors && doctors.length > 0 && (
        <section className="mt-8">
          <h2 className="mb-3 flex items-center gap-2 text-base font-extrabold text-slate-900 dark:text-white">
            <Stethoscope size={18} className="text-teal" /> Doctors
          </h2>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {doctors.map((d) => (
              <Link
                key={d.id}
                href={`/doctors/${d.id}`}
                className="rounded-card border border-teal-100 bg-white p-4 shadow-sm hover:shadow-md dark:border-slate-800 dark:bg-[#152232]"
              >
                <p className="font-bold text-slate-900 dark:text-white">{d.full_name}</p>
                <p className="text-sm text-slate-500 dark:text-slate-400">
                  {d.specialization} · {d.qualifications}
                </p>
                <p className="mt-1 text-xs font-semibold text-teal">{d.location_count} consultation location{d.location_count === 1 ? '' : 's'}</p>
              </Link>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
