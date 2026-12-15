'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { Bookmark, Car, Clock3, MapPin, Package, ShoppingCart, UserRound } from 'lucide-react';
import { api, apiErrorMessage, clearAuthToken, envelopeData, getAccessToken } from '@/lib/api';
import { fetchBusinessProducts } from '@/lib/data';
import { formatINR, useCart } from '@/lib/store';

type Prefs = {
  favorite_categories?: string[];
  personalization_opt_out: boolean;
  marketing_opt_in: boolean;
  quiet_hours?: { start?: string; end?: string };
  preferred_language?: string;
};

export default function ProfilePage() {
  const router = useRouter();
  const cart = useCart();
  const [signedIn, setSignedIn] = useState(false);
  const [prefs, setPrefs] = useState<Prefs | null>(null);
  const [error, setError] = useState('');
  const [savedMsg, setSavedMsg] = useState('');

  useEffect(() => {
    const t = setTimeout(() => {
      setSignedIn(!!getAccessToken());
      if (!getAccessToken()) return;
      void (async () => {
        try {
          const res = await api.get('/customer/preferences');
          setPrefs(envelopeData<Prefs>(res as never));
        } catch (err) {
          setError(apiErrorMessage(err, 'Could not load your preferences.'));
        }
      })();
    }, 0);
    return () => clearTimeout(t);
  }, []);

  async function patch(partial: Partial<Prefs>) {
    setError('');
    setSavedMsg('');
    try {
      const res = await api.patch('/customer/preferences', partial);
      setPrefs(envelopeData<Prefs>(res as never));
      setSavedMsg('Preferences saved.');
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not save preferences.'));
    }
  }

  if (!signedIn) {
    return (
      <div className="mx-auto max-w-xl px-4 py-16 text-center">
        <UserRound className="mx-auto text-teal" size={44} />
        <h1 className="mt-4 text-2xl font-extrabold text-slate-900 dark:text-white">Sign in to view your profile</h1>
        <p className="mt-2 text-sm text-slate-500 dark:text-slate-400">
          Access your saved places, delivery addresses, order history and notification preferences.
        </p>
        <Link href="/login" className="mt-6 inline-block rounded-full bg-teal px-5 py-2.5 text-sm font-bold text-white hover:bg-teal-deep">
          Sign in with mobile number
        </Link>
      </div>
    );
  }

  const quietOn = !!(prefs?.quiet_hours?.start && prefs?.quiet_hours?.end);

  return (
    <div className="mx-auto max-w-3xl px-4 py-6 pb-20">
      <div className="glass-teal relative overflow-hidden rounded-3xl p-6 text-white">
        <div className="flex items-center gap-4">
          <span className="flex h-14 w-14 items-center justify-center rounded-2xl bg-white/15 backdrop-blur-md">
            <UserRound size={28} />
          </span>
          <div>
            <h1 className="text-2xl font-extrabold tracking-tight">My Profile</h1>
            <p className="text-xs text-teal-100/90">Manage orders, transport requests, saved places &amp; preferences</p>
          </div>
        </div>
      </div>
      {error && <p className="mt-4 rounded-card border border-rose-200 bg-rose-50 p-3 text-sm text-rose-700">{error}</p>}
      {savedMsg && <p className="mt-4 rounded-card border border-emerald-200 bg-emerald-50 p-3 text-sm text-emerald-700">{savedMsg}</p>}

      <div className="mt-6 grid grid-cols-1 gap-3 sm:grid-cols-3">
        <Link href="/activity" className="card-lift rounded-2xl border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#112031]">
          <Clock3 size={20} className="text-teal" />
          <p className="mt-2 font-bold text-slate-900 dark:text-white">My Activity</p>
          <p className="text-xs text-slate-500 dark:text-slate-400">Buy again, book again &amp; timeline</p>
        </Link>
        <Link href="/orders" className="card-lift rounded-2xl border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#112031]">
          <Package size={20} className="text-teal" />
          <p className="mt-2 font-bold text-slate-900 dark:text-white">My Orders</p>
          <p className="text-xs text-slate-500 dark:text-slate-400">Track, GST invoices &amp; support</p>
        </Link>
        <Link href="/transport" className="card-lift rounded-2xl border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#112031]">
          <Car size={20} className="text-teal" />
          <p className="mt-2 font-bold text-slate-900 dark:text-white">Rides &amp; Cargo</p>
          <p className="text-xs text-slate-500 dark:text-slate-400">Nearby autos, cabs &amp; goods vehicles</p>
        </Link>
        <Link href="/addresses" className="card-lift rounded-2xl border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#112031]">
          <MapPin size={20} className="text-teal" />
          <p className="mt-2 font-bold text-slate-900 dark:text-white">Saved addresses</p>
          <p className="text-xs text-slate-500 dark:text-slate-400">Delivery &amp; service locations</p>
        </Link>
        <Link href="/saved" className="card-lift rounded-2xl border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#112031]">
          <Bookmark size={20} className="text-teal" />
          <p className="mt-2 font-bold text-slate-900 dark:text-white">Saved places</p>
          <p className="text-xs text-slate-500 dark:text-slate-400">Bookmarked shops &amp; pros</p>
        </Link>
        <Link href="/cart" className="card-lift rounded-2xl border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#112031]">
          <ShoppingCart size={20} className="text-teal" />
          <p className="mt-2 font-bold text-slate-900 dark:text-white">Cart ({cart.count})</p>
          <p className="text-xs text-slate-500 dark:text-slate-400">{formatINR(cart.subtotal)}</p>
        </Link>
      </div>

      <section className="mt-6 rounded-card border border-teal-100 bg-white p-5 dark:border-slate-800 dark:bg-[#152232]">
        <h2 className="font-extrabold text-slate-900 dark:text-white">Privacy &amp; personalization</h2>
        <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">
          Control how Abashyaka uses your activity to personalize Home and recommendations.
        </p>
        {prefs ? (
          <div className="mt-4 space-y-4">
            <ToggleRow
              title="Personalized recommendations"
              desc="Home rails tailored to your locality and interests."
              value={!prefs.personalization_opt_out}
              onChange={(v) => void patch({ personalization_opt_out: !v })}
            />
            <ToggleRow
              title="Promotional notifications"
              desc="Offers from followed businesses and your area. Essential order and booking updates always apply."
              value={prefs.marketing_opt_in}
              onChange={(v) => void patch({ marketing_opt_in: v })}
            />
            <ToggleRow
              title="Quiet hours (22:00 – 07:00)"
              desc="Promotional notifications wait until morning; reminders are delayed, never dropped."
              value={quietOn}
              onChange={(v) =>
                void patch({
                  quiet_hours: v ? { start: '22:00', end: '07:00' } : {},
                })
              }
            />
          </div>
        ) : (
          <p className="mt-3 text-sm text-slate-400">Loading preferences…</p>
        )}
      </section>

      <section className="mt-6 rounded-card border border-teal-100 bg-white p-5 dark:border-slate-800 dark:bg-[#152232]">
        <h2 className="flex items-center gap-2 font-extrabold text-slate-900 dark:text-white">
          <Bookmark size={18} className="text-teal" /> Quick re-order
        </h2>
        <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">Re-add a previous purchase at its current price.</p>
        <BuyAgainQuickReorder />
      </section>

      <button
        className="mt-8 rounded-full border border-rose-200 px-5 py-2.5 text-sm font-bold text-rose-600 hover:bg-rose-50"
        onClick={() => {
          clearAuthToken();
          cart.clear();
          router.push('/');
          router.refresh();
        }}
      >
        Sign out
      </button>
    </div>
  );
}

function ToggleRow({
  title,
  desc,
  value,
  onChange,
}: {
  title: string;
  desc: string;
  value: boolean;
  onChange: (v: boolean) => void;
}) {
  return (
    <label className="flex items-start justify-between gap-4">
      <span>
        <span className="block text-sm font-bold text-slate-800 dark:text-slate-100">{title}</span>
        <span className="block text-xs text-slate-500 dark:text-slate-400">{desc}</span>
      </span>
      <input
        type="checkbox"
        className="mt-0.5 h-5 w-5 accent-[#0F766E]"
        checked={value}
        onChange={(e) => onChange(e.target.checked)}
        aria-label={title}
      />
    </label>
  );
}

type BuyAgain = {
  product_id: string;
  name: string;
  price?: number;
  business_id: string;
  business_name: string;
  image_url?: string;
};

function BuyAgainQuickReorder() {
  const cart = useCart();
  const [items, setItems] = useState<BuyAgain[]>([]);
  const [msg, setMsg] = useState('');

  useEffect(() => {
    (async () => {
      try {
        const res = await api.get('/customer/buy-again');
        setItems(envelopeData<BuyAgain[]>(res as never) ?? []);
      } catch {
        setItems([]);
      }
    })();
  }, []);

  async function readd(item: BuyAgain) {
    setMsg('');
    try {
      const fresh = await fetchBusinessProducts(item.business_id);
      const product = fresh.find((p) => p.id === item.product_id);
      if (!product || product.price == null || product.is_published === false || product.stock_status === 'out_of_stock') {
        setMsg('That item is no longer available at its current price or stock.');
        return;
      }
      cart.add({
        productId: product.id,
        productName: product.name,
        businessId: product.business_id,
        businessName: item.business_name,
        unitPrice: product.price,
        imageUrl: product.image_url,
      });
      setMsg(`Added ${product.name} to cart at ${formatINR(product.price)}.`);
    } catch {
      setMsg('Could not refresh that product. Please try again.');
    }
  }

  if (items.length === 0) {
    return <p className="mt-2 text-sm text-slate-400">Nothing to re-order yet — completed purchases will appear here.</p>;
  }

  return (
    <div className="mt-3">
      {msg && <p className="mb-2 rounded-lg bg-teal-50 px-3 py-2 text-sm text-teal-deep dark:bg-[#12323B] dark:text-teal-100">{msg}</p>}
      <ul className="divide-y divide-slate-100 dark:divide-slate-800">
        {items.slice(0, 5).map((item) => (
          <li key={item.product_id} className="flex items-center justify-between gap-3 py-2.5">
            <span className="min-w-0">
              <span className="block truncate text-sm font-bold text-slate-800 dark:text-slate-100">{item.name}</span>
              <span className="block text-xs text-slate-500">{item.business_name}</span>
            </span>
            <button
              className="shrink-0 rounded-full bg-teal px-3 py-1.5 text-xs font-bold text-white hover:bg-teal-deep"
              onClick={() => void readd(item)}
            >
              Add · {item.price != null ? formatINR(item.price) : ''}
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
