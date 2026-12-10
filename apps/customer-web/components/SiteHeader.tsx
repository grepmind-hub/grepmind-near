'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { Bell, MapPin, Search, ShoppingCart, User } from 'lucide-react';
import { useCart } from '@/lib/store';
import { getLocation, setLocation } from '@/lib/data';

const CITIES: Record<string, string[]> = {
  Jajpur: ['Chhatia', 'Kuanpal', 'Jagatpur', 'Tangi', 'Chandikhol'],
  Cuttack: ['Badambadi', 'Cuttack Sadar', 'Buxi Bazar'],
};

export function SiteHeader() {
  const router = useRouter();
  const cart = useCart();
  const [city, setCity] = useState('Jajpur');
  const [locality, setLocality] = useState('Chhatia');
  const [query, setQuery] = useState('');

  useEffect(() => {
    const t = setTimeout(() => {
      const loc = getLocation();
      setCity(loc.city);
      setLocality(loc.locality);
    }, 0);
    return () => clearTimeout(t);
  }, []);

  function applyLocation(nextCity: string, nextLocality: string) {
    setCity(nextCity);
    setLocality(nextLocality);
    setLocation(nextCity, nextLocality);
    router.refresh();
  }

  return (
    <header className="sticky top-0 z-40">
      <div className="bg-gradient-to-r from-teal-ocean to-teal-deep text-white">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-3 px-4 py-3">
          <Link href="/" className="flex items-center gap-2">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src="/customer/abashyaka_logo.png" alt="Abashyaka" className="h-9 w-9 rounded-xl bg-white p-1" />
            <span className="text-lg font-extrabold tracking-tight">Abashyaka</span>
          </Link>

          <label className="ml-2 flex items-center gap-1.5 text-sm text-teal-100">
            <MapPin size={16} />
            <select
              aria-label="City"
              className="rounded-md bg-transparent font-semibold text-white [&>option]:text-slate-900"
              value={city}
              onChange={(e) => applyLocation(e.target.value, (CITIES[e.target.value] ?? [])[0] ?? '')}
            >
              {Object.keys(CITIES).map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </select>
            <select
              aria-label="Locality"
              className="rounded-md bg-transparent font-semibold text-white [&>option]:text-slate-900"
              value={locality}
              onChange={(e) => applyLocation(city, e.target.value)}
            >
              {(CITIES[city] ?? []).map((l) => (
                <option key={l} value={l}>
                  {l}
                </option>
              ))}
            </select>
          </label>

          <form
            className="order-3 flex w-full items-center gap-2 rounded-full bg-white px-3 py-2 sm:order-none sm:ml-auto sm:w-80"
            onSubmit={(e) => {
              e.preventDefault();
              const q = query.trim();
              router.push(q ? `/search?q=${encodeURIComponent(q)}` : '/search');
            }}
          >
            <Search size={18} className="text-teal" />
            <input
              aria-label="Search products, services and places"
              className="w-full bg-transparent text-sm text-slate-800 outline-none placeholder:text-slate-400"
              placeholder="Search for “dry wash”, doctors, groceries…"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </form>

          <nav className="ml-auto flex items-center gap-1 sm:ml-0">
            <Link href="/notifications" aria-label="Notifications" className="rounded-full p-2 hover:bg-white/10">
              <Bell size={20} />
            </Link>
            <Link href="/cart" aria-label="Cart" className="relative rounded-full p-2 hover:bg-white/10">
              <ShoppingCart size={20} />
              {cart.count > 0 && (
                <span className="absolute -right-0.5 -top-0.5 flex h-5 min-w-5 items-center justify-center rounded-full bg-amber-400 px-1 text-[11px] font-bold text-slate-900">
                  {cart.count}
                </span>
              )}
            </Link>
            <Link href="/profile" aria-label="Profile" className="rounded-full p-2 hover:bg-white/10">
              <User size={20} />
            </Link>
          </nav>
        </div>
      </div>
    </header>
  );
}
