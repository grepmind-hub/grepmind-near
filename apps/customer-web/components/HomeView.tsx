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
  ChevronLeft,
  ChevronRight,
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
  fetchBusinessDetail,
  fetchBusinesses,
  fetchBusinessProducts,
  fetchCategories,
  fetchCategorySupply,
  fetchCityProducts,
  fetchExplore,
  fetchHomeConfiguration,
  fetchHomeFeed,
  fetchSuggestions,
  getLocation,
} from '@/lib/data';
import { ALL_CURATED, SHOP_CATEGORIES, PRO_CATEGORIES, curatedBySlug, type CuratedCategory } from '@/lib/categories';
import { ProductCard } from './ProductCard';
import { formatINR, useAppUI } from '@/lib/store';
import type { Business, Category, CatalogItem, ExploreFeed, HomeFeed, HomeSlide, Product, Service } from '@/lib/types';
import { BusinessCard, ItemCard, OfferCard, Rail, SectionHeading } from './cards';
import BannerCarousel from './BannerCarousel';
import { FirstVisitBanner } from './FirstVisitBanner';
import { MapPin, Search as SearchIcon } from 'lucide-react';

const FALLBACK_CATEGORIES: Category[] = [
  { slug: 'food', name: 'Food & Dining' },
  { slug: 'grocery', name: 'Grocery' },
  { slug: 'doctors', name: 'Doctors' },
  { slug: 'services', name: 'Services' },
  { slug: 'shops', name: 'Shops & Retail' },
  { slug: 'medicines', name: 'Pharmacy' },
];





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

export default function HomeView() {
  const { location, setLocationModalOpen, t } = useAppUI();
  const [feed, setFeed] = useState<HomeFeed | null>(null);
  const [explore, setExplore] = useState<ExploreFeed | null>(null);
  const [slides, setSlides] = useState<HomeSlide[]>([]);
  const [categories, setCategories] = useState<Category[]>(FALLBACK_CATEGORIES);
  const [supply, setSupply] = useState<Map<string, { businesses: number; products: number; services: number }>>(new Map());
  const [cityProducts, setCityProducts] = useState<Product[]>([]);
  const [openSlug, setOpenSlug] = useState<string | null>(null);
  const [openData, setOpenData] = useState<{
    products: Product[];
    services: (Service & { businessName: string })[];
    businesses: Business[];
  } | null>(null);
  const [openLoading, setOpenLoading] = useState(false);
  const [openError, setOpenError] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [query, setQuery] = useState('');
  const [suggestions, setSuggestions] = useState<{ text: string; kind: string }[]>([]);
  const [showSug, setShowSug] = useState(false);
  const revealRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const city = location.city;
    const locality = location.locality;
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
        // Phase 9A.4: live supply counts gate category tiles; products rail.
        void (async () => {
          try {
            const counts = await fetchCategorySupply(ALL_CURATED.map((c) => c.slug), city);
            if (!cancelled) setSupply(counts);
          } catch {
            // tiles fall back to uncounted rendering
          }
          try {
            const prods = await fetchCityProducts(city);
            if (!cancelled) setCityProducts(prods);
          } catch {
            // rail simply hides
          }
          try {
            await fetchBusinesses({ city, limit: 1 });
          } catch {
            // no-op warmup kept minimal
          }
        })();
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [location.city, location.locality]);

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

  // Phase 9A.4b: curated taxonomy always renders (founder direction);
  // live counts appear when supply data lands, empty ones stay tappable
  // and land on the category page's recovery empty state.


  async function toggleCategory(cat: CuratedCategory) {
    if (openSlug === cat.slug) {
      setOpenSlug(null);
      setOpenData(null);
      setOpenError('');
      return;
    }
    setOpenSlug(cat.slug);
    setOpenLoading(true);
    setOpenError('');
    setOpenData(null);
    const { city: c } = getLocation();
    try {
      const businesses = await fetchBusinesses({ city: c, category_slug: cat.slug, limit: 24 });
      const top = businesses.slice(0, 8);
      const [prodResults, detailResults] = await Promise.all([
        Promise.allSettled(top.map((b) => fetchBusinessProducts(b.id))),
        Promise.allSettled(top.map((b) => fetchBusinessDetail(b.id))),
      ]);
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
        for (const svc of r.value.services ?? []) {
          if (svc.is_active === false) continue;
          svcs.push({ ...svc, businessName: top[i]?.name ?? '' });
        }
      });
      setOpenData({ products: prods, services: svcs, businesses });
    } catch {
      setOpenError('Could not load this category. Please retry.');
    } finally {
      setOpenLoading(false);
    }
  }

  const city = location.city;
  const locality = location.locality;

  return (
    <div className="mx-auto max-w-6xl px-4 pb-16">
      {/* Animated Metallic Teal Fluid-Wave Hero */}
      <section className="glass-teal relative mt-4 overflow-hidden rounded-3xl px-5 py-7 text-white sm:px-8 sm:py-9">
        {/* Animated wave layers */}
        <svg
          aria-hidden="true"
          viewBox="0 0 1200 120"
          preserveAspectRatio="none"
          className="wave-track pointer-events-none absolute -bottom-2 left-0 h-20 w-[200%] opacity-20"
        >
          <path
            d="M0,40 C150,90 350,0 600,45 C850,90 1050,0 1200,40 L1200,120 L0,120 Z"
            fill="white"
          />
        </svg>
        <svg
          aria-hidden="true"
          viewBox="0 0 1200 120"
          preserveAspectRatio="none"
          className="wave-track-slow pointer-events-none absolute -bottom-4 left-0 h-24 w-[200%] opacity-10"
        >
          <path
            d="M0,60 C200,10 400,100 600,50 C800,0 1000,90 1200,55 L1200,120 L0,120 Z"
            fill="white"
          />
        </svg>
        <div className="float-slow pointer-events-none absolute -right-12 -top-12 h-52 w-52 rounded-full bg-teal-300/15 blur-2xl" />

        <div className="relative mx-auto max-w-3xl text-center">
          <button
            type="button"
            onClick={() => setLocationModalOpen(true)}
            className="inline-flex items-center gap-2 rounded-full border border-white/25 bg-white/15 px-3.5 py-1 text-xs font-bold text-teal-50 backdrop-blur-md transition hover:bg-white/25"
          >
            <MapPin size={13} className="text-emerald-300" />
            <span>
              {t('Serving', 'ସେବା ଅଞ୍ଚଳ')}: {locality}, {city}
              {location.pinCode ? ` · ${location.pinCode}` : ''}
            </span>
          </button>

          <h1 className="mt-3 text-2xl font-extrabold tracking-tight sm:text-4xl">
            {t('Everything nearby, delivered & booked in one tap.', 'ଆପଣଙ୍କ ଅଞ୍ଚଳର ସବୁ ସେବା ଓ ଦୋକାନ ଗୋଟିଏ ସ୍ଥାନରେ।')}
          </h1>

          <form
            className="relative mx-auto mt-5 flex max-w-2xl items-center rounded-full border border-white/30 bg-white/95 p-1.5 shadow-xl backdrop-blur-xl dark:bg-[#0B1726]/95"
            onSubmit={(e) => e.preventDefault()}
          >
            <SearchIcon size={18} className="ml-3 shrink-0 text-teal" />
            <input
              aria-label="Search products, services and places"
              className="w-full bg-transparent px-3 text-sm font-medium text-slate-800 outline-none placeholder:text-slate-400 dark:text-white"
              placeholder={t('Search for “dry wash”, doctors, groceries, auto…', '“ଡ୍ରାଏ ୱାସ୍”, ଡାକ୍ତର, ରାସନ, ଅଟୋ ଖୋଜନ୍ତୁ…')}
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
              className="metallic-btn shrink-0 rounded-full px-5 py-2 text-sm font-bold text-white"
            >
              {t('Search', 'ଖୋଜନ୍ତୁ')}
            </Link>
            {showSug && suggestions.length > 0 && (
              <ul className="absolute left-0 right-0 top-full z-30 mt-2 overflow-hidden rounded-2xl border border-teal-100 bg-white text-left shadow-2xl dark:border-slate-700 dark:bg-[#0F1E2E]">
                {suggestions.slice(0, 6).map((s) => (
                  <li key={`${s.kind}-${s.text}`}>
                    <Link
                      href={`/search?q=${encodeURIComponent(s.text)}`}
                      className="flex items-center gap-2.5 px-4 py-2.5 text-sm text-slate-700 transition hover:bg-teal-50 dark:text-slate-200 dark:hover:bg-teal/15"
                    >
                      <SearchIcon size={14} className="text-teal" />
                      <span className="flex-1">{s.text}</span>
                      <span className="text-[11px] font-semibold uppercase text-slate-400">{s.kind}</span>
                    </Link>
                  </li>
                ))}
              </ul>
            )}
          </form>

          {/* Quick-action glass pills */}
          <div className="mt-4 flex flex-wrap items-center justify-center gap-2">
            <Link
              href="/categories/food"
              className="rounded-full border border-white/20 bg-white/10 px-3.5 py-1.5 text-xs font-bold text-white backdrop-blur-md transition hover:bg-white/25"
            >
              {t('Food & Dining', 'ଖାଦ୍ୟ')}
            </Link>
            <Link
              href="/categories/grocery"
              className="rounded-full border border-white/20 bg-white/10 px-3.5 py-1.5 text-xs font-bold text-white backdrop-blur-md transition hover:bg-white/25"
            >
              {t('Daily Grocery', 'ରାସନ')}
            </Link>
            <Link
              href="/transport"
              className="rounded-full border border-white/20 bg-white/10 px-3.5 py-1.5 text-xs font-bold text-white backdrop-blur-md transition hover:bg-white/25"
            >
              {t('Cab, Auto & Cargo', 'ଯାତାୟାତ ଓ ମାଲବାହୀ')}
            </Link>
            <Link
              href="/categories/doctors"
              className="rounded-full border border-white/20 bg-white/10 px-3.5 py-1.5 text-xs font-bold text-white backdrop-blur-md transition hover:bg-white/25"
            >
              {t('Doctors & Clinics', 'ଡାକ୍ତର')}
            </Link>
          </div>
        </div>
      </section>

      <FirstVisitBanner />

      <div ref={revealRef}>
        {/* Banner carousel (admin-published slides) — the visual hero */}
        {slides.length > 0 && (
          <section data-reveal className="mt-4">
            <BannerCarousel slides={slides} />
          </section>
        )}

        {/* All categories — horizontal slider directly below the banner */}
        <section data-reveal aria-label="All categories" className="mt-4">
          <CategorySlider
            supply={supply}
            openSlug={openSlug}
            enabledCategories={location.categories}
            onToggle={(c) => void toggleCategory(c)}
          />
        </section>

        {/* Inline category expansion (same page, smooth reveal) */}
        <div
          className={`grid transition-all duration-700 ease-out motion-reduce:transition-none ${
            openSlug ? 'mt-6 grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0'
          }`}
          aria-hidden={!openSlug}
        >
          <div className="overflow-hidden">
            {openSlug && (
              <CategoryInlinePanel
                slug={openSlug}
                loading={openLoading}
                error={openError}
                data={openData}
                onClose={() => {
                  setOpenSlug(null);
                  setOpenData(null);
                  setOpenError('');
                }}
              />
            )}
          </div>
        </div>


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
            {cityProducts.length > 0 && (
              <section data-reveal>
                <SectionHeading title="Popular products" subtitle="Real products, current prices — add in one tap" href="/search" />
                <Rail>
                  {cityProducts.map((p) => (
                    <ProductCard key={`prod-${p.id}`} product={p} />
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

function isCategoryEnabledForLocation(
  slug: string,
  enabled?: Record<string, boolean>,
): boolean {
  if (!enabled) return true;
  if (slug === 'food' && enabled.food_delivery_enabled === false) return false;
  if (slug === 'grocery' && enabled.grocery_delivery_enabled === false) return false;
  if (slug === 'medicines' && enabled.medicines_delivery_enabled === false) return false;
  if (slug === 'cab_auto' && enabled.transport_enabled === false) return false;
  return true;
}

function CategorySlider({
  supply,
  openSlug,
  enabledCategories,
  onToggle,
}: {
  supply: Map<string, { businesses: number; products: number; services: number }>;
  openSlug: string | null;
  enabledCategories?: Record<string, boolean>;
  onToggle: (cat: CuratedCategory) => void;
}) {
  const trackRef = useRef<HTMLDivElement>(null);
  const scrollBy = (dir: 1 | -1) =>
    trackRef.current?.scrollBy({ left: dir * 320, behavior: 'smooth' });
  const visibleCategories = ALL_CURATED.filter((c) =>
    isCategoryEnabledForLocation(c.slug, enabledCategories),
  );
  return (
    <div>
      <div className="mb-3 flex items-end justify-between gap-3">
        <div>
          <h2 className="text-lg font-extrabold text-slate-900 dark:text-white">All categories</h2>
          <p className="text-xs text-slate-500 dark:text-slate-400">Browse everything near you</p>
        </div>
        <div className="hidden gap-1.5 sm:flex">
          <button
            aria-label="Scroll categories left"
            onClick={() => scrollBy(-1)}
            className="rounded-full border border-teal-100 bg-white p-2 text-teal-deep shadow-sm transition hover:bg-teal-50 active:scale-95 dark:border-slate-700 dark:text-teal-100"
          >
            <ChevronLeft size={16} />
          </button>
          <button
            aria-label="Scroll categories right"
            onClick={() => scrollBy(1)}
            className="rounded-full border border-teal-100 bg-white p-2 text-teal-deep shadow-sm transition hover:bg-teal-50 active:scale-95 dark:border-slate-700 dark:text-teal-100"
          >
            <ChevronRight size={16} />
          </button>
        </div>
      </div>
      <div
        ref={trackRef}
        className="no-scrollbar -mx-4 flex snap-x snap-mandatory gap-3 overflow-x-auto px-4 pb-1"
        aria-label="All categories"
      >
        {visibleCategories.map((c) => {
          const Icon = categoryIcons[c.slug] ?? (c.tone === 'pro' ? Wrench : Store);
          const sup = supply.get(c.slug);
          const countLabel =
            sup == null
              ? null
              : c.tone === 'pro'
                ? sup.services > 0
                  ? `${sup.services} services`
                  : sup.businesses > 0
                    ? `${sup.businesses} pros`
                    : 'New'
                : sup.products > 0
                  ? `${sup.products} products`
                  : sup.businesses > 0
                    ? `${sup.businesses} stores`
                    : 'New';
          const isOpen = openSlug === c.slug;
          return (
            <button
              key={c.slug}
              type="button"
              aria-expanded={isOpen}
              aria-label={c.name}
              onClick={() => onToggle(c)}
              className={`group flex w-32 shrink-0 snap-start flex-col items-center gap-1.5 rounded-card border p-3.5 text-center shadow-sm transition duration-300 hover:-translate-y-0.5 active:scale-95 ${
                isOpen
                  ? 'border-teal bg-teal-50 shadow-md dark:bg-[#12323B]'
                  : 'border-teal-100 bg-white hover:border-teal hover:shadow-md dark:border-slate-800 dark:bg-[#152232]'
              }`}
            >
              <span
                className={`flex h-12 w-12 items-center justify-center rounded-full transition group-hover:scale-110 ${
                  c.tone === 'pro'
                    ? 'bg-teal-50 text-teal-deep dark:bg-[#12323B] dark:text-teal-200'
                    : 'bg-teal-50 text-teal dark:bg-[#12323B] dark:text-teal-200'
                }`}
              >
                <Icon size={22} />
              </span>
              <span className="text-xs font-bold leading-tight text-slate-800 group-hover:text-teal dark:text-slate-100">
                {c.name}
              </span>
              {countLabel && <span className="text-[11px] font-semibold text-slate-400">{countLabel}</span>}
              <span className="text-[10px] font-bold uppercase tracking-wide text-teal">
                {isOpen ? 'Showing ↓' : c.tone === 'pro' ? 'Book now' : 'Shop now'}
              </span>
            </button>
          );
        })}
      </div>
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

function CategoryInlinePanel({
  slug,
  loading,
  error,
  data,
  onClose,
}: {
  slug: string;
  loading: boolean;
  error: string;
  data: {
    products: Product[];
    services: (Service & { businessName: string })[];
    businesses: Business[];
  } | null;
  onClose: () => void;
}) {
  const cat = curatedBySlug(slug);
  const { city } = getLocation();
  const otherCity = city === 'Jajpur' ? 'Cuttack' : 'Jajpur';
  const Icon = categoryIcons[slug] ?? Store;
  const empty = !loading && (!data || (data.products.length === 0 && data.services.length === 0 && data.businesses.length === 0));

  return (
    <section
      aria-label={cat ? `${cat.name} listings` : slug}
      className="rounded-3xl border border-teal-100 bg-gradient-to-b from-teal-50/70 to-white p-4 shadow-sm dark:border-slate-800 dark:from-[#0F2233] dark:to-[#152232] sm:p-5"
    >
      <div className="mb-4 flex items-start justify-between gap-3">
        <div className="flex items-center gap-3">
          <span className="flex h-11 w-11 items-center justify-center rounded-full bg-white text-teal shadow-sm dark:bg-[#12323B] dark:text-teal-100">
            <Icon size={20} />
          </span>
          <div>
            <h2 className="text-lg font-extrabold leading-tight text-slate-900 dark:text-white">
              {cat?.name ?? slug}
            </h2>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              {cat?.blurb ?? 'Local listings'} · {city}
            </p>
          </div>
        </div>
        <button
          type="button"
          onClick={onClose}
          aria-label="Close category"
          className="shrink-0 rounded-full border border-teal-100 bg-white px-3 py-1.5 text-xs font-bold text-teal-deep shadow-sm transition hover:bg-teal-50 active:scale-95 dark:border-slate-700 dark:bg-[#152232] dark:text-teal-100"
        >
          Close ✕
        </button>
      </div>

      {loading && (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5" aria-label="Loading category">
          {[0, 1, 2, 3, 4].map((i) => (
            <div key={i} className="h-48 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
          ))}
        </div>
      )}

      {!loading && error && (
        <p className="rounded-card border border-rose-200 bg-rose-50 p-4 text-sm text-rose-700">{error}</p>
      )}

      {!loading && !error && empty && (
        <div className="rounded-card border border-dashed border-teal-200 bg-white/70 p-6 text-center dark:border-slate-700 dark:bg-white/5">
          <p className="text-3xl">🌱</p>
          <p className="mt-2 font-extrabold text-slate-900 dark:text-white">Nothing here in {city} yet</p>
          <p className="mx-auto mt-1 max-w-md text-sm text-slate-500 dark:text-slate-400">
            New businesses join {cat?.name ?? 'this category'} every week. In the meantime, explore
            what is live nearby.
          </p>
          <div className="mt-4 flex flex-wrap justify-center gap-2">
            <Link
              href="/search"
              className="rounded-full bg-teal px-4 py-2 text-xs font-bold text-white transition hover:bg-teal-deep active:scale-95"
            >
              Browse {otherCity} instead
            </Link>
            <Link
              href="/"
              className="rounded-full border border-teal-200 px-4 py-2 text-xs font-bold text-teal-deep dark:border-slate-700 dark:text-teal-100"
            >
              Back to top categories
            </Link>
          </div>
        </div>
      )}

      {!loading && !error && data && !empty && (
        <div className="space-y-6">
          {data.products.length > 0 && (
            <div>
              <h3 className="mb-2.5 text-sm font-extrabold uppercase tracking-wide text-slate-700 dark:text-slate-200">
                Products you can order now
              </h3>
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
                {data.products.map((p) => (
                  <ProductCard
                    key={p.id}
                    product={p}
                    businessName={data.businesses.find((b) => b.id === p.business_id)?.name}
                  />
                ))}
              </div>
            </div>
          )}

          {data.services.length > 0 && (
            <div>
              <h3 className="mb-2.5 text-sm font-extrabold uppercase tracking-wide text-slate-700 dark:text-slate-200">
                Services you can book
              </h3>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                {data.services.map((s) => (
                  <article
                    key={s.id}
                    className="rounded-card border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#152232]"
                  >
                    <p className="font-bold text-slate-900 dark:text-white">{s.name}</p>
                    <p className="text-xs text-slate-500">{s.businessName}</p>
                    {s.description && (
                      <p className="mt-1 line-clamp-2 text-sm text-slate-500 dark:text-slate-400">{s.description}</p>
                    )}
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
            </div>
          )}

          {data.businesses.length > 0 && (
            <div>
              <h3 className="mb-2.5 text-sm font-extrabold uppercase tracking-wide text-slate-700 dark:text-slate-200">
                Places in {city}
              </h3>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                {data.businesses.map((b) => (
                  <BusinessCard key={b.id} business={b} />
                ))}
              </div>
            </div>
          )}
        </div>
      )}
    </section>
  );
}
