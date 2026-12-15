'use client';

import { Suspense, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { useParams } from 'next/navigation';
import { BadgeCheck, BadgeIndianRupee, Clock3, MapPin, Search, Store, Truck, Wrench } from 'lucide-react';
import { fetchBusinessDetail, fetchBusinesses, fetchBusinessProducts } from '@/lib/data';
import { curatedBySlug } from '@/lib/categories';
import type { Business, BusinessDetail, Product, Service } from '@/lib/types';
import { BusinessCard } from '@/components/cards';
import { ProductCard } from '@/components/ProductCard';
import { formatINR, useAppUI } from '@/lib/store';

type Tab = 'all' | 'products' | 'services' | 'places';

export default function CategoryPage() {
  return (
    <Suspense fallback={<CategoryFallback />}>
      <CategoryInner />
    </Suspense>
  );
}

function CategoryFallback() {
  return (
    <div className="mx-auto max-w-6xl space-y-4 px-4 py-8" aria-label="Loading category">
      <div className="h-24 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className="h-44 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
        ))}
      </div>
    </div>
  );
}

function CategoryInner() {
  const params = useParams<{ slug: string }>();
  const slug = params.slug;
  const curated = curatedBySlug(slug);
  const { location } = useAppUI();
  const city = location.city;
  const locality = location.locality;

  const [tab, setTab] = useState<Tab>('all');
  const [openOnly, setOpenOnly] = useState(false);
  const [verifiedOnly, setVerifiedOnly] = useState(false);
  const [deliveryOnly, setDeliveryOnly] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [businesses, setBusinesses] = useState<Business[]>([]);
  const [products, setProducts] = useState<Product[]>([]);
  const [services, setServices] = useState<(Service & { businessName: string })[]>([]);
  const [loadedCity, setLoadedCity] = useState(city);

  useEffect(() => {
    let cancelled = false;
    const t = setTimeout(() => {
      void (async () => {
        setLoading(true);
        setError('');
        try {
          const list = await fetchBusinesses({ city, category_slug: slug, limit: 50 });
          if (cancelled) return;
          setBusinesses(list);
          setLoadedCity(city);
          const [prodResults, detailResults] = await Promise.all([
            Promise.allSettled(list.slice(0, 8).map((b) => fetchBusinessProducts(b.id))),
            Promise.allSettled(list.slice(0, 8).map((b) => fetchBusinessDetail(b.id))),
          ]);
          if (cancelled) return;
          const prods: Product[] = [];
          const seen = new Set<string>();
          for (const r of prodResults) {
            if (r.status !== 'fulfilled') continue;
            for (const p of r.value) {
              if (p.is_published === false || p.price == null || p.stock_status === 'out_of_stock') continue;
              if (seen.has(p.id)) continue;
              seen.add(p.id);
              prods.push(p);
            }
          }
          const svcs: (Service & { businessName: string })[] = [];
          detailResults.forEach((r, i) => {
            if (r.status !== 'fulfilled') return;
            for (const s of (r.value as BusinessDetail).services ?? []) {
              if (s.is_active === false) continue;
              svcs.push({ ...s, businessName: list[i]?.name ?? '' });
            }
          });
          setProducts(prods);
          setServices(svcs);
        } catch {
          if (!cancelled) setError('Could not load this category. Please retry.');
        } finally {
          if (!cancelled) setLoading(false);
        }
      })();
    }, 0);
    return () => {
      cancelled = true;
      clearTimeout(t);
    };
  }, [slug, city]);

  const filteredBusinesses = useMemo(
    () =>
      businesses.filter((b) => {
        if (openOnly && !b.is_open_now) return false;
        if (verifiedOnly && b.verification_status !== 'verified') return false;
        if (deliveryOnly && !b.delivery_enabled) return false;
        return true;
      }),
    [businesses, openOnly, verifiedOnly, deliveryOnly],
  );

  const showProducts = tab === 'all' || tab === 'products';
  const showServices = tab === 'all' || tab === 'services';
  const showPlaces = tab === 'all' || tab === 'places';
  const hasAny = products.length + services.length + filteredBusinesses.length > 0;
  const otherCity = city === 'Jajpur' ? 'Cuttack' : 'Jajpur';

  const counts = useMemo(
    () => [
      { id: 'all' as Tab, label: 'All', count: products.length + services.length + filteredBusinesses.length },
      { id: 'products' as Tab, label: 'Products', count: products.length },
      { id: 'services' as Tab, label: 'Services', count: services.length },
      { id: 'places' as Tab, label: 'Places', count: filteredBusinesses.length },
    ],
    [products.length, services.length, filteredBusinesses.length],
  );

  return (
    <div className="mx-auto max-w-6xl px-4 pb-20">
      <section className="glass-teal relative mt-4 overflow-hidden rounded-3xl px-6 py-8 text-white">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4">
          <div>
          <p className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-widest text-teal-100">
            <MapPin size={13} /> {locality}, {city}
          </p>
          <h1 className="mt-1.5 text-2xl font-extrabold sm:text-3xl">{curated?.name ?? slug}</h1>
          <p className="mt-1 text-sm text-teal-100">
            {curated?.blurb ?? 'Local businesses in this category'} ·{' '}
            {loading ? '…' : `${businesses.length} ${businesses.length === 1 ? 'place' : 'places'} · ${products.length} products · ${services.length} services`}
          </p>
            <Link
              href="/search"
              className="mt-4 inline-flex items-center gap-1.5 rounded-full bg-white/15 px-3.5 py-1.5 text-xs font-bold text-white backdrop-blur transition hover:bg-white/25 active:scale-95"
            >
              <Search size={13} /> Or search everything
            </Link>
          </div>
          {(slug === 'cab_auto' || slug === 'transport') && (
            <Link
              href="/transport"
              className="inline-flex items-center gap-2 rounded-full bg-white px-5 py-2.5 text-xs font-extrabold text-teal-deep shadow-lg transition hover:scale-105"
            >
              Open Live Passenger &amp; Goods Vehicles →
            </Link>
          )}
        </div>
      </section>

      <div className="mt-5 flex flex-wrap gap-2" role="tablist" aria-label="Category filters">
        {counts.map((c) => (
          <button
            key={c.id}
            role="tab"
            aria-selected={tab === c.id}
            onClick={() => setTab(c.id)}
            className={`rounded-full px-3.5 py-1.5 text-sm font-bold transition active:scale-95 ${
              tab === c.id
                ? 'metallic-btn text-white'
                : 'border border-teal-100 bg-white text-teal-deep dark:border-slate-700 dark:bg-[#112031] dark:text-teal-100'
            }`}
          >
            {c.label} <span className={tab === c.id ? 'text-teal-100' : 'text-slate-400'}>({c.count})</span>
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

      {error && (
        <p className="mt-6 rounded-card border border-rose-200 bg-rose-50 p-4 text-sm text-rose-700">
          {error}{' '}
          <button className="font-bold underline" onClick={() => window.location.reload()}>
            Retry
          </button>
        </p>
      )}

      {loading ? (
        <div className="mt-6 grid grid-cols-2 gap-3 sm:grid-cols-4" aria-label="Loading">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="h-44 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
          ))}
        </div>
      ) : !hasAny ? (
        <div className="mt-10 rounded-card border border-dashed border-teal-200 bg-white p-8 text-center dark:border-slate-700 dark:bg-[#152232]">
          <p className="text-4xl">🌱</p>
          <p className="mt-3 font-extrabold text-slate-900 dark:text-white">
            Nothing here in {loadedCity} yet
          </p>
          <p className="mx-auto mt-1 max-w-md text-sm text-slate-500 dark:text-slate-400">
            New businesses join {curated?.name ?? 'this category'} every week. In the meantime, explore
            what is live nearby.
          </p>
          <div className="mt-5 flex flex-wrap justify-center gap-2">
            <Link
              href={`/search?category=${encodeURIComponent(slug)}`}
              className="rounded-full bg-teal px-5 py-2.5 text-sm font-bold text-white transition hover:bg-teal-deep active:scale-95"
            >
              Browse {otherCity} instead
            </Link>
            <Link
              href="/"
              className="rounded-full border border-teal-200 px-5 py-2.5 text-sm font-bold text-teal-deep dark:border-slate-700 dark:text-teal-100"
            >
              Back to home
            </Link>
          </div>
        </div>
      ) : (
        <div className="mt-6 space-y-10">
          {showProducts && products.length > 0 && (
            <section>
              <h2 className="mb-3 flex items-center gap-2 text-base font-extrabold text-slate-900 dark:text-white">
                <BadgeIndianRupee size={17} className="text-teal" /> Products you can order now
              </h2>
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
                {products.map((p) => (
                  <ProductCard key={p.id} product={p} businessName={businesses.find((b) => b.id === p.business_id)?.name} />
                ))}
              </div>
            </section>
          )}

          {showServices && services.length > 0 && (
            <section>
              <h2 className="mb-3 flex items-center gap-2 text-base font-extrabold text-slate-900 dark:text-white">
                <Wrench size={17} className="text-teal" /> Services you can book
              </h2>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                {services.map((s) => (
                  <article
                    key={s.id}
                    className="rounded-card border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#152232]"
                  >
                    <p className="font-bold text-slate-900 dark:text-white">{s.name}</p>
                    <p className="text-xs text-slate-500">{s.businessName}</p>
                    {s.description && <p className="mt-1 line-clamp-2 text-sm text-slate-500 dark:text-slate-400">{s.description}</p>}
                    <div className="mt-3 flex items-center justify-between">
                      <span className="text-sm font-extrabold text-teal">
                        {s.indicative_price_min != null
                          ? `${formatINR(s.indicative_price_min)}${s.indicative_price_max != null && s.indicative_price_max !== s.indicative_price_min ? `–${formatINR(s.indicative_price_max)}` : ''}`
                          : 'Price on request'}
                      </span>
                      <Link
                        href={`/businesses/${s.business_id}/book?service=${s.id}`}
                        className="rounded-full bg-teal px-3.5 py-1.5 text-xs font-bold text-white transition hover:bg-teal-deep active:scale-95"
                      >
                        Book service
                      </Link>
                    </div>
                  </article>
                ))}
              </div>
            </section>
          )}

          {showPlaces && filteredBusinesses.length > 0 && (
            <section>
              <h2 className="mb-3 flex items-center gap-2 text-base font-extrabold text-slate-900 dark:text-white">
                <Store size={17} className="text-teal" /> Places in {loadedCity}
              </h2>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                {filteredBusinesses.map((b) => (
                  <BusinessCard key={b.id} business={b} />
                ))}
              </div>
            </section>
          )}
        </div>
      )}
    </div>
  );
}
