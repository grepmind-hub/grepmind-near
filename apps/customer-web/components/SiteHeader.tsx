'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import {
  Bell,
  Car,
  ChevronDown,
  Globe,
  Heart,
  MapPin,
  Moon,
  Search,
  ShoppingCart,
  Sun,
  User,
} from 'lucide-react';
import { useAppUI, useCart } from '@/lib/store';
import { fetchSuggestions } from '@/lib/data';

export function SiteHeader() {
  const router = useRouter();
  const cart = useCart();
  const { theme, toggleTheme, lang, toggleLang, t, location, setLocationModalOpen } = useAppUI();
  const [query, setQuery] = useState('');
  const [scrolled, setScrolled] = useState(false);
  const [suggestions, setSuggestions] = useState<{ text: string; kind: string }[]>([]);
  const [showSug, setShowSug] = useState(false);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 12);
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  useEffect(() => {
    const q = query.trim();
    if (q.length < 2) {
      const clear = setTimeout(() => setSuggestions([]), 0);
      return () => clearTimeout(clear);
    }
    const timer = setTimeout(() => {
      void (async () => {
        try {
          setSuggestions(await fetchSuggestions(q, location.city));
        } catch {
          setSuggestions([]);
        }
      })();
    }, 260);
    return () => clearTimeout(timer);
  }, [query, location.city]);

  return (
    <header
      className={`sticky top-0 z-40 transition-shadow duration-300 ${
        scrolled ? 'shadow-[0_10px_30px_-10px_rgba(11,61,68,0.45)]' : ''
      }`}
    >
      <div className="bg-gradient-to-r from-teal-ocean via-teal-deep to-[#08454C] text-white backdrop-blur-xl">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-2.5 px-4 py-2.5 md:flex-nowrap">
          {/* Brand */}
          <Link href="/" className="group flex shrink-0 items-center gap-2">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src="/customer/abashyaka_logo.png"
              alt="Abashyaka"
              className="h-9 w-9 rounded-xl bg-white p-1 shadow-sm transition-transform duration-200 group-hover:scale-105"
            />
            <div className="leading-tight">
              <span className="block text-base font-extrabold tracking-tight whitespace-nowrap">
                Abashyaka <span className="font-bold text-teal-200/90">| ଆବଶ୍ୟକ</span>
              </span>
              <span className="hidden text-[10px] font-medium tracking-wide text-teal-100/80 xl:block">
                {t('Everything Nearby. One Tap Away.', 'ସବୁକିଛି ନିକଟରେ। ଗୋଟିଏ ଟ୍ୟାପ୍‌ରେ।')}
              </span>
            </div>
          </Link>

          {/* Interactive Serviceability Location Pill */}
          <button
            type="button"
            onClick={() => setLocationModalOpen(true)}
            aria-label={t('Change location', 'ସ୍ଥାନ ପରିବର୍ତ୍ତନ କରନ୍ତୁ')}
            className="flex shrink-0 items-center gap-1.5 rounded-full border border-white/20 bg-white/10 px-3 py-1.5 text-left text-xs font-semibold text-white backdrop-blur-md transition hover:bg-white/20"
          >
            <span className="relative flex h-2 w-2 text-emerald-400">
              <span className="pulse-ring h-2 w-2 rounded-full bg-emerald-400" />
            </span>
            <MapPin size={13} className="shrink-0 text-teal-200" />
            <span className="max-w-[130px] truncate lg:max-w-[180px]">
              {location.locality}, {location.city}
              {location.pinCode ? ` · ${location.pinCode}` : ''}
            </span>
            <ChevronDown size={13} className="shrink-0 text-teal-200" />
          </button>

          {/* Search Bar with Live Autocomplete */}
          <form
            className="relative order-3 flex w-full items-center gap-2 rounded-full border border-white/20 bg-white/95 px-3.5 py-2 shadow-sm transition focus-within:ring-2 focus-within:ring-teal-200/60 md:order-none md:flex-1 md:max-w-sm lg:max-w-md dark:bg-[#0B1726]/95"
            onSubmit={(e) => {
              e.preventDefault();
              setShowSug(false);
              const q = query.trim();
              router.push(q ? `/search?q=${encodeURIComponent(q)}` : '/search');
            }}
          >
            <Search size={16} className="shrink-0 text-teal" />
            <input
              aria-label="Search products, services and places"
              className="w-full bg-transparent text-xs font-medium text-slate-800 outline-none placeholder:text-slate-400 sm:text-sm dark:text-white"
              placeholder={t('Search food, doctors, stores, rides…', 'ଖାଦ୍ୟ, ଡାକ୍ତର, ଦୋକାନ, ଗାଡ଼ି ଖୋଜନ୍ତୁ…')}
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                setShowSug(true);
              }}
              onFocus={() => setShowSug(true)}
              onBlur={() => setTimeout(() => setShowSug(false), 160)}
            />
            {showSug && suggestions.length > 0 && (
              <ul className="animate-scale-in absolute left-0 right-0 top-full z-50 mt-2 overflow-hidden rounded-2xl border border-teal-100 bg-white text-left shadow-2xl dark:border-slate-700 dark:bg-[#0F1E2E]">
                {suggestions.slice(0, 6).map((s) => (
                  <li key={`hdr-${s.kind}-${s.text}`}>
                    <Link
                      href={`/search?q=${encodeURIComponent(s.text)}`}
                      onClick={() => setShowSug(false)}
                      className="flex items-center gap-2.5 px-4 py-2.5 text-xs font-medium text-slate-700 transition hover:bg-teal-50 dark:text-slate-200 dark:hover:bg-teal/15"
                    >
                      <Search size={13} className="shrink-0 text-teal" />
                      <span className="flex-1 truncate">{s.text}</span>
                      <span className="text-[10px] font-bold uppercase text-slate-400">{s.kind}</span>
                    </Link>
                  </li>
                ))}
              </ul>
            )}
          </form>

          {/* Actions */}
          <nav className="ml-auto flex shrink-0 items-center gap-1 md:ml-0">
            <Link
              href="/transport"
              className="hidden items-center gap-1.5 whitespace-nowrap rounded-full border border-white/15 bg-white/10 px-3 py-1.5 text-xs font-bold text-white transition hover:bg-white/20 lg:inline-flex"
            >
              <Car size={14} />
              <span>{t('Rides & Cargo', 'ଯାତାୟାତ')}</span>
            </Link>

            <button
              type="button"
              onClick={toggleLang}
              aria-label="Switch language"
              className="inline-flex items-center gap-1 rounded-full px-2.5 py-1.5 text-xs font-bold text-teal-100 transition hover:bg-white/10"
            >
              <Globe size={14} />
              <span>{lang === 'en' ? 'ଓଡ଼ିଆ' : 'EN'}</span>
            </button>

            <button
              type="button"
              onClick={toggleTheme}
              aria-label={theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
              className="rounded-full p-2 text-teal-100 transition hover:bg-white/10"
            >
              {theme === 'dark' ? <Sun size={18} /> : <Moon size={18} />}
            </button>

            <Link
              href="/saved"
              aria-label="Saved places"
              className="hidden rounded-full p-2 text-teal-100 transition hover:bg-white/10 sm:inline-flex"
            >
              <Heart size={18} />
            </Link>

            <Link
              href="/notifications"
              aria-label="Notifications"
              className="rounded-full p-2 text-teal-100 transition hover:bg-white/10"
            >
              <Bell size={18} />
            </Link>

            <button
              type="button"
              onClick={cart.openDrawer}
              aria-label="Cart"
              className="relative rounded-full p-2 text-teal-100 transition hover:bg-white/10"
            >
              <ShoppingCart size={18} />
              {cart.count > 0 && (
                <span className="absolute -right-0.5 -top-0.5 flex h-5 min-w-5 items-center justify-center rounded-full bg-amber-400 px-1 text-[11px] font-extrabold text-slate-950 shadow">
                  {cart.count}
                </span>
              )}
            </button>

            <Link
              href="/profile"
              aria-label="Profile"
              className="rounded-full p-2 text-teal-100 transition hover:bg-white/10"
            >
              <User size={18} />
            </Link>
          </nav>
        </div>
      </div>
    </header>
  );
}
