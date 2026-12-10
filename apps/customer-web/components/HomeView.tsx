'use client';

import { useEffect, useMemo, useRef, useState } from 'react';
import Link from 'next/link';
import {
  Sparkles,
  TrendingUp,
  Clock3,
  Tag,
  History,
  BadgeCheck,
  UtensilsCrossed,
  ShoppingCart,
  Stethoscope,
  Wrench,
  ShoppingBag,
  Pill,
  Car,
  BedDouble,
  Scissors,
  Dumbbell,
  Cpu,
  Shirt,
  Hammer,
  GraduationCap,
  Sofa,
  PartyPopper,
  Sprout,
  HardHat,
  Zap,
  PaintRoller,
  Snowflake,
  Bug,
  Truck,
  Shirt as ShirtIcon,
  Camera,
  Sun,
  BatteryCharging,
  Leaf,
  MonitorSmartphone,
  Wrench as WrenchIcon,
  Store,
  type LucideIcon,
} from 'lucide-react';
import {
  fetchCategories,
  fetchExplore,
  fetchHomeConfiguration,
  fetchHomeFeed,
  fetchSuggestions,
  getLocation,
} from '@/lib/data';
import type { Category, CatalogItem, ExploreFeed, HomeFeed, HomeSlide } from '@/lib/types';
import { BusinessCard, ItemCard, OfferCard, Rail, SectionHeading } from './cards';
import BannerCarousel from './BannerCarousel';

const FALLBACK_CATEGORIES: Category[] = [
  { slug: 'food', name: 'Food & Dining' },
  { slug: 'grocery', name: 'Grocery' },
  { slug: 'doctors', name: 'Doctors' },
  { slug: 'services', name: 'Services' },
  { slug: 'shops', name: 'Shops & Retail' },
  { slug: 'medicines', name: 'Pharmacy' },
];

const SHOP_SLUGS = new Set([
  'food',
  'restaurant',
  'cafe',
  'bakery',
  'grocery',
  'kirana',
  'supermarket',
  'shops',
  'retail',
  'general',
  'tailor',
  'tailoring',
  'stationery',
  'gifting',
  'electronics',
  'fashion',
  'home_furniture',
  'furniture',
  'hotels_stays',
  'hotel',
  'stays',
  'medicines',
  'medical',
  'pharmacy',
]);

const PRO_SLUGS = new Set([
  'doctors',
  'doctor',
  'clinic',
  'hospital',
  'services',
  'service',
  'electrician',
  'plumber',
  'carpenter',
  'home_painting_decor',
  'painting',
  'ac_mechanic',
  'ac_repair',
  'refrigerator_repair',
  'washing_machine_repair',
  'tv_electronics_repair',
  'ro_water_purifier',
  'computer_laptop_repair',
  'mobile_repair',
  'cleaning',
  'home_cleaning',
  'pest_control',
  'mason_construction',
  'welder_fabrication',
  'laundry',
  'cctv_installation',
  'inverter_battery',
  'solar_installation',
  'vehicle_repair',
  'gardening',
  'packers_movers',
  'cab_auto',
  'transport',
  'fitness_wellness',
  'beauty_salon',
  'salon',
  'automobile',
  'construction',
  'education',
  'events',
  'events_catering',
  'agriculture',
]);

const categoryIcons: Record<string, LucideIcon> = {
  food: UtensilsCrossed,
  restaurant: UtensilsCrossed,
  grocery: ShoppingCart,
  doctors: Stethoscope,
  doctor: Stethoscope,
  clinic: Stethoscope,
  hospital: Stethoscope,
  services: Wrench,
  service: Wrench,
  shops: ShoppingBag,
  retail: ShoppingBag,
  medicines: Pill,
  medical: Pill,
  pharmacy: Pill,
  cab_auto: Car,
  transport: Car,
  hotels_stays: BedDouble,
  hotel: BedDouble,
  salon: Scissors,
  beauty_salon: Scissors,
  fitness_wellness: Dumbbell,
  fitness: Dumbbell,
  electronics: Cpu,
  fashion: Shirt,
  electrical: Zap,
  electrician: Zap,
  hardware: Hammer,
  construction: HardHat,
  automobile: Car,
  education: GraduationCap,
  home_furniture: Sofa,
  furniture: Sofa,
  events: PartyPopper,
  events_catering: PartyPopper,
  agriculture: Sprout,
  painting: PaintRoller,
  home_painting_decor: PaintRoller,
  ac_mechanic: Snowflake,
  ac_repair: Snowflake,
  cleaning: Sparkles,
  home_cleaning: Sparkles,
  pest_control: Bug,
  packers_movers: Truck,
  laundry: ShirtIcon,
  cctv_installation: Camera,
  solar_installation: Sun,
  inverter_battery: BatteryCharging,
  gardening: Leaf,
  computer_laptop_repair: MonitorSmartphone,
  mobile_repair: Cpu,
  carpenter: Hammer,
  plumber: WrenchIcon,
  tailor: Scissors,
  general: Store,
};

function isProfessional(slug: string): boolean {
  return PRO_SLUGS.has(slug);
}

function isShop(slug: string): boolean {
  return SHOP_SLUGS.has(slug);
}

export default function HomeView() {
  const [feed, setFeed] = useState<HomeFeed | null>(null);
  const [explore, setExplore] = useState<ExploreFeed | null>(null);
  const [slides, setSlides] = useState<HomeSlide[]>([]);
  const [categories, setCategories] = useState<Category[]>(FALLBACK_CATEGORIES);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [query, setQuery] = useState('');
  const [suggestions, setSuggestions] = useState<{ text: string; kind: string }[]>([]);
  const [showSug, setShowSug] = useState(false);
  const revealRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const { city, locality } = getLocation();
    let cancelled = false;
    (async () => {
      setLoading(true);
      try {
        const [cats, home, exp, cfg] = await Promise.allSettled([
          fetchCategories(),
          fetchHomeFeed(city, locality),
          fetchExplore(city, locality),
          fetchHomeConfiguration(),
        ]);
        if (cancelled) return;
        if (cats.status === 'fulfilled' && cats.value.length > 0) setCategories(cats.value);
        if (home.status === 'fulfilled') setFeed(home.value);
        if (exp.status === 'fulfilled') setExplore(exp.value);
        if (cfg.status === 'fulfilled') setSlides(cfg.value.slides ?? []);
        if (home.status === 'rejected' && cats.status === 'rejected') {
          setError('Could not load nearby content. Please retry.');
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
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

  // Staggered reveal for below-hero sections.
  useEffect(() => {
    const root = revealRef.current;
    if (!root) return;
    const targets = root.querySelectorAll<HTMLElement>('[data-reveal]');
    if (typeof IntersectionObserver === 'undefined') {
      targets.forEach((el) => el.classList.add('reveal'));
      return;
    }
    const reduced =
      typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (reduced) {
      targets.forEach((el) => el.classList.add('reveal'));
      return;
    }
    const io = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            const el = entry.target as HTMLElement;
            el.style.animationDelay = `${Math.min(8, Number(el.dataset.revealIndex ?? 0)) * 70}ms`;
            el.classList.add('reveal');
            io.unobserve(el);
          }
        }
      },
      { threshold: 0.08 },
    );
    targets.forEach((el, i) => {
      el.dataset.revealIndex = String(i);
      io.observe(el);
    });
    return () => io.disconnect();
  }, [feed, explore]);

  const deduped = useMemo(() => {
    if (!feed) return null;
    const recentBiz = new Set(feed.recentlyViewed.map((i) => i.business_id));
    const sponsored = feed.sponsored.filter((i) => !recentBiz.has(i.business_id));
    return { ...feed, sponsored };
  }, [feed]);

  const shopCategories = useMemo(
    () => categories.filter((c) => isShop(c.slug)),
    [categories],
  );
  const proCategories = useMemo(
    () => categories.filter((c) => isProfessional(c.slug)),
    [categories],
  );
  const otherCategories = useMemo(
    () => categories.filter((c) => !isShop(c.slug) && !isProfessional(c.slug)),
    [categories],
  );

  const { city, locality } = getLocation();

  return (
    <div className="mx-auto max-w-6xl px-4 pb-16">
      {/* Fluid-wave hero (brand art + pearl overlay waves) */}
      <section className="relative left-1/2 mb-0 w-screen -translate-x-1/2 overflow-hidden px-4 pb-24 pt-8 text-white">
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src="/customer/home_background.webp"
          alt=""
          aria-hidden
          className="absolute inset-0 h-full w-full object-cover"
        />
        <div className="absolute inset-0 bg-gradient-to-b from-teal-deep/70 via-teal-deep/40 to-teal-deep/20" />
        <WaveDivider className="absolute bottom-0 left-0 text-surface dark:text-deep" />
        <div className="relative mx-auto max-w-3xl text-center">
          <p className="text-xs font-bold uppercase tracking-widest text-teal-100">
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
              className="shrink-0 rounded-full bg-teal px-4 py-2 text-sm font-bold text-white transition hover:bg-teal-deep active:scale-95"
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
                className="rounded-full border border-white/50 bg-white/10 px-3 py-1 font-semibold text-white backdrop-blur transition hover:bg-white/25 active:scale-95"
              >
                {term}
              </Link>
            ))}
          </div>
        </div>
      </section>

      <div ref={revealRef}>
        {/* Banner carousel (admin-published slides) */}
        {slides.length > 0 && (
          <section data-reveal className="mt-6">
            <BannerCarousel slides={slides} />
          </section>
        )}

        {/* Categories: Shops (products) vs Professionals (services) */}
        {(shopCategories.length > 0 || proCategories.length > 0) && (
          <div className="space-y-8">
            {shopCategories.length > 0 && (
              <section data-reveal aria-label="Shop by category">
                <div className="mb-3 flex items-end justify-between gap-3">
                  <div>
                    <h2 className="text-lg font-extrabold text-slate-900 dark:text-white">Shop by category</h2>
                    <p className="text-xs text-slate-500 dark:text-slate-400">Products from stores near you</p>
                  </div>
                  <Link href="/search?category=shops" className="shrink-0 text-sm font-bold text-teal hover:underline">
                    See all →
                  </Link>
                </div>
                <CategoryGrid items={shopCategories} tone="shop" />
              </section>
            )}
            {proCategories.length > 0 && (
              <section data-reveal aria-label="Book a professional">
                <div className="mb-3 flex items-end justify-between gap-3">
                  <div>
                    <h2 className="text-lg font-extrabold text-slate-900 dark:text-white">Book a professional</h2>
                    <p className="text-xs text-slate-500 dark:text-slate-400">Verified local pros &amp; doctors, at your doorstep</p>
                  </div>
                  <Link href="/search?category=services" className="shrink-0 text-sm font-bold text-teal hover:underline">
                    See all →
                  </Link>
                </div>
                <CategoryGrid items={proCategories} tone="pro" />
              </section>
            )}
            {otherCategories.length > 0 && (shopCategories.length > 0 || proCategories.length > 0) && (
              <CategoryGrid items={otherCategories} tone="shop" />
            )}
          </div>
        )}

        {loading && !feed && (
          <div className="mt-8 space-y-3" aria-label="Loading">
            {[0, 1, 2].map((i) => (
              <div key={i} className="h-44 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
            ))}
          </div>
        )}

        {error && (
          <div className="mb-6 mt-6 rounded-card border border-rose-200 bg-rose-50 p-4 text-sm text-rose-700">
            {error}{' '}
            <button className="font-bold underline" onClick={() => window.location.reload()}>
              Retry
            </button>
          </div>
        )}

        {deduped && (
          <div className="mt-8 space-y-10">
            {explore && explore.collections.length > 0 && (
              <section data-reveal>
                <SectionHeading title="Collections" subtitle="Curated for your neighborhood" />
                <Rail>
                  {explore.collections.map((c) => (
                    <Link
                      key={c.id}
                      href={`/search?category=${encodeURIComponent(c.category_slug)}`}
                      className="group w-52 shrink-0 rounded-card bg-gradient-to-br from-teal-50 to-white p-4 shadow-sm transition hover:-translate-y-0.5 hover:shadow-md dark:from-[#12323B] dark:to-[#152232]"
                    >
                      <p className="font-extrabold text-slate-900 group-hover:text-teal dark:text-white">{c.title}</p>
                      <p className="mt-1 line-clamp-2 text-xs leading-relaxed text-slate-500 dark:text-slate-300">{c.subtitle}</p>
                      <p className="mt-3 text-xs font-bold text-teal">
                        {c.item_count} {c.item_count === 1 ? 'place' : 'places'} →
                      </p>
                    </Link>
                  ))}
                </Rail>
              </section>
            )}

            {deduped.recommended.length > 0 && (
              <section data-reveal>
                <SectionHeading title="Recommended for you" subtitle="Picked for your locality and interests" href="/search" />
                <Rail>
                  {deduped.recommended.map((item) => (
                    <ItemCard key={`rec-${item.id}`} item={item} />
                  ))}
                </Rail>
              </section>
            )}

            {deduped.trending.length > 0 && (
              <section data-reveal>
                <SectionHeading title="Trending nearby" subtitle="Popular with neighbours this week" href="/search" />
                <Rail>
                  {deduped.trending.map((item) => (
                    <ItemCard key={`trend-${item.id}`} item={item} />
                  ))}
                </Rail>
              </section>
            )}

            {deduped.offers.length > 0 && (
              <section data-reveal id="offers">
                <SectionHeading title="Live offers" subtitle="Current deals near you" />
                <Rail>
                  {deduped.offers.map((o) => (
                    <OfferCard key={o.id} offer={o} />
                  ))}
                </Rail>
              </section>
            )}

            {deduped.newArrivals.length > 0 && (
              <section data-reveal>
                <SectionHeading title="New near you" subtitle="Fresh products and services from local businesses" href="/search" />
                <Rail>
                  {deduped.newArrivals.map((item) => (
                    <ItemCard key={`new-${item.id}`} item={item} />
                  ))}
                </Rail>
              </section>
            )}

            {deduped.buyAgain.length > 0 && (
              <section data-reveal>
                <SectionHeading title="Buy again" subtitle="Your previous orders, at current prices" href="/activity" />
                <Rail>
                  {deduped.buyAgain.map((item) => (
                    <ItemCard key={`buy-${item.id}`} item={item} />
                  ))}
                </Rail>
              </section>
            )}

            {deduped.bookAgain.length > 0 && (
              <section data-reveal>
                <SectionHeading title="Book again" subtitle="Repeat a service you completed before" href="/activity" />
                <Rail>
                  {deduped.bookAgain.map((item) => (
                    <ItemCard key={`book-${item.id}`} item={item} />
                  ))}
                </Rail>
              </section>
            )}

            {deduped.recentlyViewed.length > 0 && (
              <section data-reveal>
                <SectionHeading title="Recently viewed" subtitle="Continue exploring" />
                <Rail>
                  {deduped.recentlyViewed.map((item) => (
                    <ItemCard key={`recent-${item.id}`} item={item} />
                  ))}
                </Rail>
              </section>
            )}

            {deduped.sponsored.length > 0 && (
              <section data-reveal>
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
    </div>
  );
}

function CategoryGrid({ items, tone }: { items: Category[]; tone: 'shop' | 'pro' }) {
  return (
    <div className="grid grid-cols-3 gap-3 sm:grid-cols-4 lg:grid-cols-6">
      {items.slice(0, 12).map((c) => {
        const Icon = categoryIcons[c.slug] ?? (tone === 'pro' ? Wrench : Store);
        return (
          <Link
            key={c.slug}
            href={`/search?category=${encodeURIComponent(c.slug)}`}
            className="group flex flex-col items-center gap-2 rounded-card border border-teal-100 bg-white p-4 text-center shadow-sm transition duration-200 hover:-translate-y-0.5 hover:border-teal hover:shadow-md active:scale-95 dark:border-slate-800 dark:bg-[#152232]"
          >
            <span
              className={`flex h-12 w-12 items-center justify-center rounded-full transition group-hover:scale-110 ${
                tone === 'pro'
                  ? 'bg-teal-50 text-teal-deep dark:bg-[#12323B] dark:text-teal-200'
                  : 'bg-teal-50 text-teal dark:bg-[#12323B] dark:text-teal-200'
              }`}
            >
              <Icon size={22} />
            </span>
            <span className="text-xs font-bold leading-tight text-slate-800 group-hover:text-teal dark:text-slate-100">{c.name}</span>
            <span className="text-[10px] font-semibold uppercase tracking-wide text-slate-400">
              {tone === 'pro' ? 'Book now' : 'Shop now'}
            </span>
          </Link>
        );
      })}
    </div>
  );
}

function WaveDivider({ className = '' }: { className?: string }) {
  const wave =
    'M0,64 C240,96 480,32 720,64 C960,96 1200,32 1440,64 L1440,128 L0,128 Z';
  const doubled = `${wave} ${wave.replaceAll('1440', '2880')}`;
  return (
    <svg
      aria-hidden
      viewBox="0 0 2880 128"
      preserveAspectRatio="none"
      className={`pointer-events-none block h-16 w-[200%] ${className}`}
      style={{ transform: 'translateX(-50%)' }}
    >
      <g className="wave-track">
        <path d={doubled} fill="currentColor" opacity="0.35" transform="translate(0,-8)" />
        <path d={doubled} fill="currentColor" />
      </g>
    </svg>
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
    <section data-reveal>
      <SectionHeading title="Explore more" />
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {links.map((l) => (
          <Link
            key={l.href}
            href={l.href}
            className="rounded-card border border-teal-100 bg-white p-4 shadow-sm transition hover:-translate-y-0.5 hover:shadow-md active:scale-[0.98] dark:border-slate-800 dark:bg-[#152232]"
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
