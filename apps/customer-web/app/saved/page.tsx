'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { Bookmark, X } from 'lucide-react';
import { api, envelopeData, getAccessToken } from '@/lib/api';
import { useAppUI } from '@/lib/store';
import type { CatalogItem } from '@/lib/types';
import { BusinessCard, ItemCard } from '@/components/cards';

type SavedGroups = {
  businesses: CatalogItem[];
  products: CatalogItem[];
  services: CatalogItem[];
  doctors: CatalogItem[];
};

export default function SavedPage() {
  const router = useRouter();
  const { t, toast } = useAppUI();
  const [groups, setGroups] = useState<SavedGroups | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!getAccessToken()) {
      router.replace('/login');
      return;
    }
    const t = setTimeout(() => {
    void (async () => {
      try {
        const res = await api.get('/customer/saved');
        setGroups(envelopeData<SavedGroups>(res as never));
      } catch {
        setError('Could not load your saved places.');
      } finally {
        setLoading(false);
      }
    })();
    }, 0);
    return () => clearTimeout(t);
  }, [router]);

  async function unsave(item: CatalogItem) {
    try {
      await api.delete(`/customer/saved/${item.type}/${item.id}`);
      setGroups((prev) =>
        prev
          ? {
              ...prev,
              businesses: prev.businesses.filter((i) => i.id !== item.id),
              products: prev.products.filter((i) => i.id !== item.id),
              services: prev.services.filter((i) => i.id !== item.id),
              doctors: prev.doctors.filter((i) => i.id !== item.id),
            }
          : prev,
      );
      toast(t('Removed from saved places', 'ସେଭ୍ ତାଲିକାରୁ ହଟାଗଲା'), 'info');
    } catch {
      setError('Could not update saved items.');
    }
  }

  if (loading) {
    return (
      <div className="mx-auto max-w-6xl space-y-3 px-4 py-8" aria-label="Loading">
        {[0, 1, 2].map((i) => (
          <div key={i} className="h-28 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
        ))}
      </div>
    );
  }

  const empty =
    !groups ||
    (groups.businesses.length === 0 &&
      groups.products.length === 0 &&
      groups.services.length === 0 &&
      groups.doctors.length === 0);

  return (
    <div className="mx-auto max-w-6xl px-4 pb-20 pt-6">
      <div className="glass-teal relative overflow-hidden rounded-3xl p-6 text-white">
        <div className="flex items-center gap-3.5">
          <span className="flex h-12 w-12 items-center justify-center rounded-2xl bg-white/15 backdrop-blur-md">
            <Bookmark size={24} />
          </span>
          <div>
            <h1 className="text-2xl font-extrabold tracking-tight">{t('Saved places', 'ସେଭ୍ ସ୍ଥାନ')}</h1>
            <p className="text-xs text-teal-100/90">
              {t('One-tap access to your favourite local shops, pros & doctors', 'ଆପଣଙ୍କ ପ୍ରିୟ ଦୋକାନ ଏବଂ ଡାକ୍ତର')}
            </p>
          </div>
        </div>
      </div>
      {error && <p className="mt-4 rounded-2xl border border-rose-200 bg-rose-50 p-3 text-sm text-rose-700">{error}</p>}

      {empty && (
        <div className="mt-10 rounded-3xl border border-teal-100 bg-white p-10 text-center dark:border-slate-800 dark:bg-[#112031]">
          <Bookmark size={38} className="mx-auto text-teal/50" />
          <p className="mt-3 font-extrabold text-slate-800 dark:text-white">{t('No saved places yet', 'ଏବେ କୌଣସି ସେଭ୍ ସ୍ଥାନ ନାହିଁ')}</p>
          <p className="mt-1 text-xs text-slate-500">
            {t('Tap the bookmark on any shop, product, service or doctor to keep it here for one-tap access.', 'ଆପଣଙ୍କ ପ୍ରିୟ ଦୋକାନ କିମ୍ବା ସେବା ବୁକମାର୍କ କରନ୍ତୁ।')}
          </p>
          <Link href="/" className="metallic-btn mt-5 inline-block rounded-full px-5 py-2.5 text-xs font-bold text-white">
            {t('Discover nearby', 'ନିକଟସ୍ଥ ଖୋଜନ୍ତୁ')}
          </Link>
        </div>
      )}

      {groups && groups.businesses.length > 0 && (
        <section className="mt-8">
          <h2 className="mb-3 text-base font-extrabold text-slate-900 dark:text-white">Saved businesses</h2>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {groups.businesses.map((item) => (
              <div key={item.id} className="relative">
                <BusinessCard business={item as never} />
                <RemoveButton onClick={() => void unsave(item)} />
              </div>
            ))}
          </div>
        </section>
      )}

      {groups && groups.products.length > 0 && (
        <TypedSection title="Saved products" items={groups.products} onRemove={(i) => void unsave(i)} />
      )}
      {groups && groups.services.length > 0 && (
        <TypedSection title="Saved services" items={groups.services} onRemove={(i) => void unsave(i)} />
      )}
      {groups && groups.doctors.length > 0 && (
        <TypedSection title="Saved doctors" items={groups.doctors} onRemove={(i) => void unsave(i)} />
      )}
    </div>
  );
}

function RemoveButton({ onClick }: { onClick: () => void }) {
  return (
    <button
      aria-label="Remove from saved"
      onClick={onClick}
      className="absolute right-2 top-2 z-10 rounded-full bg-white/90 p-1.5 text-slate-600 shadow hover:text-rose-600 dark:bg-slate-800 dark:text-slate-200"
    >
      <X size={15} />
    </button>
  );
}

function TypedSection({
  title,
  items,
  onRemove,
}: {
  title: string;
  items: CatalogItem[];
  onRemove: (item: CatalogItem) => void;
}) {
  return (
    <section className="mt-8">
      <h2 className="mb-3 text-base font-extrabold text-slate-900 dark:text-white">{title}</h2>
      <div className="divide-y divide-slate-100 rounded-card border border-teal-100 bg-white dark:divide-slate-800 dark:border-slate-800 dark:bg-[#152232]">
        {items.map((item) => (
          <div key={item.id} className="flex items-center gap-3 px-4 py-3">
            <div className="min-w-24 flex-1">
              <ItemCard item={item} />
            </div>
            <button
              aria-label="Remove from saved"
              onClick={() => onRemove(item)}
              className="shrink-0 rounded-full border border-slate-200 p-2 text-slate-500 hover:text-rose-600 dark:border-slate-700"
            >
              <X size={15} />
            </button>
          </div>
        ))}
      </div>
    </section>
  );
}
