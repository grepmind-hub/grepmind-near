'use client';

import { useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { Sparkles, TrendingUp, Clock3, Tag, History, BadgeCheck } from 'lucide-react';
import {
  fetchCategories,
  fetchExplore,
  fetchHomeFeed,
  fetchSuggestions,
  getLocation,
} from '@/lib/data';
import type { Category, CatalogItem, ExploreFeed, HomeFeed } from '@/lib/types';
import { BusinessCard, ItemCard, OfferCard, Rail, SectionHeading } from './cards';

const FALLBACK_CATEGORIES: Category[] = [
  { slug: 'food', name: 'Food & Dining' },
  { slug: 'grocery', name: 'Grocery' },
  { slug: 'doctors', name: 'Doctors' },
  { slug: 'services', name: 'Services' },
  { slug: 'shops', name: 'Shops & Retail' },
  { slug: 'medicines', name: 'Pharmacy' },
];

const categoryIcons: Record<string, string> = {
  food: '🍽️',
  restaurant: '🍽️',
  grocery: '🛒',
  doctors: '🩺',
  doctor: '🩺',
  services: '🔧',
  service: '🔧',
  shops: '🛍️',
  retail: '🛍️',
  medicines: '💊',
  medical: '💊',
  pharmacy: '💊',
  cab_auto: '🚕',
  transport: '🚕',
  hotels_stays: '🏨',
  salon: '💇',
  beauty_salon: '💇',
  fitness_wellness: '🏋️',
  electronics: '📱',
  fashion: '👗',
  hardware: '🔨',
  construction: '🏗️',
  automobile: '🚗',
  education: '🎓',
  electrician: '⚡',
  carpenter: '🪚',
  tailor: '✂️',
  general: '🧺',
  plumber: '🔩',
  painting: '🎨',
  home_painting_decor: '🎨',
  home_decor: '🪔',
  cleaning: '🧹',
  home_cleaning: '🧹',
  ac_mechanic: '❄️',
  ac_repair: '❄️',
  events: '🎉',
  events_catering: '🎉',
  agriculture: '🌾',
  furniture: '🛋️',
  home_furniture: '🛋️',
  mobile_repair: '📱',
  computer_laptop_repair: '💻',
  pest_control: '🐜',
  packers_movers: '🚚',
  laundry: '👕',
  cctv_installation: '📹',
  solar_installation: '☀️',
  inverter_battery: '🔋',
  vehicle_repair: '🔧',
  gardening: '🌱',
  welder_fabrication: '🔥',
  mason_construction: '🧱',
};

export default function HomeView() {
  const [feed, setFeed] = useState<HomeFeed | null>(null);
  const [explore, setExplore] = useState<ExploreFeed | null>(null);
  const [categories, setCategories] = useState<Category[]>(FALLBACK_CATEGORIES);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [query, setQuery] = useState('');
  const [suggestions, setSuggestions] = useState<{ text: string; kind: string }[]>([]);
  const [showSug, setShowSug] = useState(false);

  useEffect(() => {
    const { city, locality } = getLocation();
    let cancelled = false;
    const timer = setTimeout(() => {
    void (async () => {
      setLoading(true);
      try {
        const [cats, home, exp] = await Promise.allSettled([
          fetchCategories(),
          fetchHomeFeed(city, locality),
          fetchExplore(city, locality),
        ]);
        if (cancelled) return;
        if (cats.status === 'fulfilled' && cats.value.length > 0) setCategories(cats.value);
        if (home.status === 'fulfilled') setFeed(home.value);
        if (exp.status === 'fulfilled') setExplore(exp.value);
        if (home.status === 'rejected' && cats.status === 'rejected') {
          setError('Could not load nearby content. Please retry.');
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    }, 0);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, []);

  useEffect(() => {
    const q = query.trim();
    if (q.length < 2) {
      const clear = setTimeout(() => setSuggestions([]), 0);
      return () => clearTimeout(clear);
    }
    const t = setTimeout(async () => {
      try {
        const { city } = getLocation();
        setSuggestions(await fetchSuggestions(q, city));
      } catch {
        setSuggestions([]);
      }
    }, 300);
    return () => clearTimeout(t);
  }, [query]);

  const deduped = useMemo(() => {
    if (!feed) return null;
    const recentBiz = new Set(feed.recentlyViewed.map((i) => i.business_id));
    const sponsored = feed.sponsored.filter((i) => !recentBiz.has(i.business_id));
    return { ...feed, sponsored };
  }, [feed]);

  const { city, locality } = getLocation();

  return (
    <div className="mx-auto max-w-6xl px-4 pb-16">
      {/* Hero search */}
      <section className="relative left-1/2 mb-6 w-screen -translate-x-1/2 overflow-hidden bg-gradient-to-br from-teal-ocean via-teal-deep to-primary px-4 pb-10 pt-8 text-white">
        <div className="mx-auto max-w-3xl text-center">
          <p className="text-xs font-bold uppercase tracking-widest text-teal-200">
            {locality}, {city}
          </p>
          <h1 className="mt-2 text-3xl font-extrabold leading-tight sm:text-4xl">
            Everything nearby, one tap away
          </h1>
          <p className="mt-2 text-sm text-teal-100">
            Shops, services, doctors and offers around you — discover and book locally.
          </p>
          <form
            className="relative mx-auto mt-6 flex max-w-xl items-center rounded-full bg-white p-1.5 shadow-lg"
            onSubmit={(e) => e.preventDefault()}
          >
            <input
              aria-label="Search products, services and places"
              className="w-full bg-transparent px-3 text-sm text-slate-800 outline-none placeholder:text-slate-400"
              placeholder="Search for “dry wash”, doctors, groceries…"
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                setShowSug(true);
              }}
              onFocus={() => setShowSug(true)}
              onBlur={() => setTimeout(() => setShowSug(false), 150)}
            />
            <Link
              href={query.trim() ? `/search?q=${encodeURIComponent(query.trim())}` : '/search'}
              className="shrink-0 rounded-full bg-teal px-4 py-2 text-sm font-bold text-white hover:bg-teal-deep"
            >
              Search
            </Link>
            {showSug && suggestions.length > 0 && (
              <ul className="absolute left-0 right-0 top-full z-30 mt-2 overflow-hidden rounded-2xl border border-slate-200 bg-white text-left shadow-xl">
                {suggestions.slice(0, 6).map((s) => (
                  <li key={`${s.kind}-${s.text}`}>
                    <Link
                      href={`/search?q=${encodeURIComponent(s.text)}`}
                      className="flex items-center gap-2 px-4 py-2.5 text-sm text-slate-700 hover:bg-teal-50"
                    >
                      <span className="text-slate-400">🔍</span>
                      <span className="flex-1">{s.text}</span>
                      <span className="text-[11px] font-semibold uppercase text-slate-400">{s.kind}</span>
                    </Link>
                  </li>
                ))}
              </ul>
            )}
          </form>
          <div className="mt-3 flex flex-wrap justify-center gap-2 text-xs">
            {['Electrician', 'Doctor', 'Grocery', 'AC repair'].map((term) => (
              <Link
                key={term}
                href={`/search?q=${encodeURIComponent(term)}`}
                className="rounded-full border border-white/40 px-3 py-1 font-semibold text-white hover:bg-white/10"
              >
                {term}
              </Link>
            ))}
          </div>
        </div>
      </section>

      {/* Categories */}
      <section aria-label="Categories" className="mb-8">
        <div className="grid grid-cols-3 gap-3 sm:grid-cols-6">
          {categories.slice(0, 12).map((c) => (
            <Link
              key={c.slug}
              href={`/search?category=${encodeURIComponent(c.slug)}`}
              className="flex flex-col items-center gap-1.5 rounded-card border border-teal-100 bg-white p-4 text-center shadow-sm transition hover:shadow-md dark:border-slate-800 dark:bg-[#152232]"
            >
              <span className="text-[28px] leading-none">{categoryIcons[c.slug] ?? '🏪'}</span>
              <span className="text-xs font-bold text-slate-800 dark:text-slate-100">{c.name}</span>
            </Link>
          ))}
        </div>
      </section>

      {loading && !feed && (
        <div className="space-y-3" aria-label="Loading">
          {[0, 1, 2].map((i) => (
            <div key={i} className="h-40 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
          ))}
        </div>
      )}

      {error && (
        <div className="mb-6 rounded-card border border-rose-200 bg-rose-50 p-4 text-sm text-rose-700">
          {error}{' '}
          <button className="font-bold underline" onClick={() => window.location.reload()}>
            Retry
          </button>
        </div>
      )}

      {deduped && (
        <div className="space-y-10">
          {explore && explore.collections.length > 0 && (
            <section>
              <SectionHeading title="Collections" subtitle="Curated for your neighborhood" />
              <Rail>
                {explore.collections.map((c) => (
                  <Link
                    key={c.id}
                    href={`/search?category=${encodeURIComponent(c.category_slug)}`}
                    className="w-52 shrink-0 rounded-card bg-teal-50 p-4 dark:bg-[#12323B]"
                  >
                    <p className="font-extrabold text-slate-900 dark:text-white">{c.title}</p>
                    <p className="mt-1 line-clamp-2 text-xs text-slate-500 dark:text-slate-300">{c.subtitle}</p>
                    <p className="mt-3 text-xs font-bold text-teal">
                      {c.item_count} {c.item_count === 1 ? 'place' : 'places'}
                    </p>
                  </Link>
                ))}
              </Rail>
            </section>
          )}

          {deduped.recommended.length > 0 && (
            <section>
              <SectionHeading title="Recommended for you" subtitle="Picked for your locality and interests" href="/search" />
              <Rail>
                {deduped.recommended.map((item) => (
                  <ItemCard key={`rec-${item.id}`} item={item} />
                ))}
              </Rail>
            </section>
          )}

          {deduped.trending.length > 0 && (
            <section>
              <SectionHeading title="Trending nearby" subtitle="Popular with neighbours this week" href="/search" />
              <Rail>
                {deduped.trending.map((item) => (
                  <ItemCard key={`trend-${item.id}`} item={item} />
                ))}
              </Rail>
            </section>
          )}

          {deduped.offers.length > 0 && (
            <section id="offers">
              <SectionHeading title="Live offers" subtitle="Current deals near you" />
              <Rail>
                {deduped.offers.map((o) => (
                  <OfferCard key={o.id} offer={o} />
                ))}
              </Rail>
            </section>
          )}

          {deduped.newArrivals.length > 0 && (
            <section>
              <SectionHeading title="New near you" subtitle="Fresh products and services from local businesses" href="/search" />
              <Rail>
                {deduped.newArrivals.map((item) => (
                  <ItemCard key={`new-${item.id}`} item={item} />
                ))}
              </Rail>
            </section>
          )}

          {deduped.buyAgain.length > 0 && (
            <section>
              <SectionHeading title="Buy again" subtitle="Your previous orders, at current prices" href="/activity" />
              <Rail>
                {deduped.buyAgain.map((item) => (
                  <ItemCard key={`buy-${item.id}`} item={item} />
                ))}
              </Rail>
            </section>
          )}

          {deduped.bookAgain.length > 0 && (
            <section>
              <SectionHeading title="Book again" subtitle="Repeat a service you completed before" href="/activity" />
              <Rail>
                {deduped.bookAgain.map((item) => (
                  <ItemCard key={`book-${item.id}`} item={item} />
                ))}
              </Rail>
            </section>
          )}

          {deduped.recentlyViewed.length > 0 && (
            <section>
              <SectionHeading title="Recently viewed" subtitle="Continue exploring" />
              <Rail>
                {deduped.recentlyViewed.map((item) => (
                  <ItemCard key={`recent-${item.id}`} item={item} />
                ))}
              </Rail>
            </section>
          )}

          {deduped.sponsored.length > 0 && (
            <section>
              <SectionHeading title="Sponsored" subtitle="Promoted by local businesses" />
              <Rail>
                {deduped.sponsored.map((item) => (
                  <ItemCard key={`spon-${item.id}`} item={item} />
                ))}
              </Rail>
            </section>
          )}

          <QuickLinks />
        </div>
      )}
    </div>
  );
}

function QuickLinks() {
  const links = [
    { href: '/search?category=doctors', icon: '🩺', title: 'Doctors near you', sub: 'Clinics & health facilities' },
    { href: '/search?category=services', icon: '🔧', title: 'Local professionals', sub: 'Trades accepting requests' },
    { href: '/saved', icon: '🔖', title: 'Saved places', sub: 'Your bookmarked shops & pros' },
    { href: '/activity', icon: '🧾', title: 'My Activity', sub: 'Buy again, book again, history' },
  ];
  return (
    <section>
      <SectionHeading title="Explore more" />
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {links.map((l) => (
          <Link
            key={l.href}
            href={l.href}
            className="rounded-card border border-teal-100 bg-white p-4 shadow-sm transition hover:shadow-md dark:border-slate-800 dark:bg-[#152232]"
          >
            <span className="text-2xl">{l.icon}</span>
            <p className="mt-2 text-sm font-bold text-slate-900 dark:text-white">{l.title}</p>
            <p className="text-xs text-slate-500 dark:text-slate-400">{l.sub}</p>
          </Link>
        ))}
      </div>
      <p className="mt-6 flex items-center gap-2 text-xs text-slate-400">
        <Sparkles size={14} className="text-teal" />
        Personalized rails update from your searches, saves and orders.
        <TrendingUp size={14} className="text-teal" />
        <Clock3 size={14} className="hidden" />
        <Tag size={14} className="hidden" />
        <History size={14} className="hidden" />
        <BadgeCheck size={14} className="hidden" />
      </p>
    </section>
  );
}
