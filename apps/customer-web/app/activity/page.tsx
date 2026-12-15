'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { Car, Clock3, Package, ReceiptText, Star, Wrench } from 'lucide-react';
import { api, apiErrorMessage, envelopeData, getAccessToken } from '@/lib/api';
import { fetchBusinessProducts } from '@/lib/data';
import { formatINR, useAppUI, useCart } from '@/lib/store';
import { RateReviewModal } from '@/components/RateReviewModal';
import type { CatalogItem } from '@/lib/types';

type Activity = {
  kind: string;
  id: string;
  reference_code?: string;
  title: string;
  subtitle?: string;
  business_name?: string;
  status: string;
  amount?: number;
  occurred_at: string;
  has_invoice?: boolean;
};

type ActivityFilter = 'all' | 'order' | 'service' | 'transport';

type TransportRow = {
  id: string;
  booking_mode: string;
  vehicle_category: string;
  pickup_address: string;
  destination_address: string;
  status: string;
  quoted_fare_inr?: number;
  driver_name?: string;
  created_at: string;
};

type BuyAgain = CatalogItem;
type BookAgain = CatalogItem & { price_min?: number; price_max?: number };

export default function ActivityPage() {
  const router = useRouter();
  const cart = useCart();
  const { t, toast } = useAppUI();
  const [buyAgain, setBuyAgain] = useState<BuyAgain[]>([]);
  const [bookAgain, setBookAgain] = useState<BookAgain[]>([]);
  const [timeline, setTimeline] = useState<Activity[]>([]);
  const [filter, setFilter] = useState<ActivityFilter>('all');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [msg, setMsg] = useState('');
  const [reviewTarget, setReviewTarget] = useState<Activity | null>(null);
  const [reviewedIds, setReviewedIds] = useState<Record<string, boolean>>({});

  useEffect(() => {
    if (!getAccessToken()) {
      router.replace('/login');
      return;
    }
    const t = setTimeout(() => {
    void (async () => {
      setLoading(true);
      try {
        const [buy, book, act, rides] = await Promise.allSettled([
          api.get('/customer/buy-again'),
          api.get('/customer/book-again'),
          api.get('/customer/activity', { params: { limit: 50 } }),
          api.get('/transport/bookings/me'),
        ]);
        if (buy.status === 'fulfilled') setBuyAgain(envelopeData<BuyAgain[]>(buy.value as never) ?? []);
        if (book.status === 'fulfilled') setBookAgain(envelopeData<BookAgain[]>(book.value as never) ?? []);
        const baseTimeline =
          act.status === 'fulfilled' ? (envelopeData<Activity[]>(act.value as never) ?? []) : [];
        const rideRows =
          rides.status === 'fulfilled' ? (envelopeData<TransportRow[]>(rides.value as never) ?? []) : [];
        const transportTimeline: Activity[] = rideRows.map((b) => ({
          kind: 'transport',
          id: b.id,
          title: `${b.pickup_address} → ${b.destination_address}`,
          subtitle: b.vehicle_category?.replace(/_/g, ' '),
          business_name: b.driver_name || `${b.booking_mode} transport`,
          status: b.status,
          amount: b.quoted_fare_inr,
          occurred_at: b.created_at,
        }));
        const merged = [...baseTimeline, ...transportTimeline].sort(
          (a, b) => new Date(b.occurred_at).getTime() - new Date(a.occurred_at).getTime(),
        );
        setTimeline(merged);
        if (buy.status === 'rejected' && act.status === 'rejected') {
          setError('Could not load your activity.');
        }
      } catch (err) {
        setError(apiErrorMessage(err, 'Could not load your activity.'));
      } finally {
        setLoading(false);
      }
    })();
    }, 0);
    return () => clearTimeout(t);
  }, [router]);

  async function readd(item: BuyAgain) {
    setMsg('');
    try {
      const fresh = await fetchBusinessProducts(item.business_id);
      const product = fresh.find((p) => p.id === item.id);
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
      toast(`${product.name} added to cart`, 'success');
    } catch {
      setMsg('Could not refresh that product. Please try again.');
    }
  }

  if (loading) {
    return (
      <div className="mx-auto max-w-4xl space-y-3 px-4 py-8" aria-label="Loading">
        {[0, 1, 2].map((i) => (
          <div key={i} className="h-24 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
        ))}
      </div>
    );
  }

  const empty = buyAgain.length === 0 && bookAgain.length === 0 && timeline.length === 0;

  return (
    <div className="mx-auto max-w-4xl px-4 pb-20 pt-6">
      <div className="glass-teal relative overflow-hidden rounded-3xl p-6 text-white">
        <div className="flex items-center gap-3.5">
          <span className="flex h-12 w-12 items-center justify-center rounded-2xl bg-white/15 backdrop-blur-md">
            <Clock3 size={24} />
          </span>
          <div>
            <h1 className="text-2xl font-extrabold tracking-tight">{t('My Activity', 'ମୋ କାର୍ଯ୍ୟକଳାପ')}</h1>
            <p className="text-xs text-teal-100/90">
              {t('Quickly reorder items, rebook services & view your timeline', 'ପୁନଃ ଅର୍ଡର କରନ୍ତୁ ଏବଂ ଟାଇମଲାଇନ୍ ଦେଖନ୍ତୁ')}
            </p>
          </div>
        </div>
      </div>
      {error && <p className="mt-4 rounded-2xl border border-rose-200 bg-rose-50 p-3 text-sm text-rose-700">{error}</p>}
      {msg && <p className="mt-4 rounded-2xl border border-emerald-200 bg-emerald-50 p-3 text-sm text-emerald-700">{msg}</p>}

      {empty && (
        <div className="mt-10 rounded-3xl border border-teal-100 bg-white p-10 text-center dark:border-slate-800 dark:bg-[#112031]">
          <ReceiptText size={38} className="mx-auto text-teal/50" />
          <p className="mt-3 font-extrabold text-slate-800 dark:text-white">{t('No activity yet', 'ଏବେ କୌଣସି କାର୍ଯ୍ୟକଳାପ ନାହିଁ')}</p>
          <p className="mt-1 text-xs text-slate-500">{t('Your orders, service bookings and appointments will appear here.', 'ଆପଣଙ୍କ ଅର୍ଡର ଏବଂ ବୁକିଂ ଏଠାରେ ଦେଖାଯିବ।')}</p>
        </div>
      )}

      {buyAgain.length > 0 && (
        <section className="mt-8">
          <h2 className="text-base font-extrabold text-slate-900 dark:text-white">Buy again</h2>
          <p className="text-xs text-slate-500">At current prices — confirm before adding</p>
          <div className="mt-3 divide-y divide-slate-100 rounded-card border border-teal-100 bg-white dark:divide-slate-800 dark:border-slate-800 dark:bg-[#152232]">
            {buyAgain.map((item) => (
              <div key={item.id} className="flex items-center justify-between gap-3 px-4 py-3">
                <div className="min-w-0">
                  <p className="truncate text-sm font-bold text-slate-900 dark:text-white">{item.name}</p>
                  <p className="text-xs text-slate-500">{item.business_name}</p>
                </div>
                <span className="shrink-0 text-sm font-extrabold text-teal">{item.price != null ? formatINR(item.price) : ''}</span>
                <button
                  className="shrink-0 rounded-full bg-teal px-3 py-1.5 text-xs font-bold text-white hover:bg-teal-deep"
                  onClick={() => void readd(item)}
                >
                  Add to cart
                </button>
              </div>
            ))}
          </div>
        </section>
      )}

      {bookAgain.length > 0 && (
        <section className="mt-8">
          <h2 className="text-base font-extrabold text-slate-900 dark:text-white">Book again</h2>
          <p className="text-xs text-slate-500">Repeat a service you completed before</p>
          <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
            {bookAgain.map((item) => (
              <div key={item.id} className="rounded-card border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#152232]">
                <p className="font-bold text-slate-900 dark:text-white">{item.name}</p>
                <p className="text-xs text-slate-500">{item.business_name}</p>
                <p className="mt-2 text-sm font-extrabold text-teal">
                  {item.price_min != null
                    ? `${formatINR(item.price_min)}${item.price_max != null && item.price_max !== item.price_min ? `–${formatINR(item.price_max)}` : ''}`
                    : 'Price on request'}
                </p>
                <Link
                  href={`/businesses/${item.business_id}`}
                  className="mt-3 inline-block rounded-full bg-teal-50 px-3 py-1.5 text-xs font-bold text-teal-deep hover:bg-teal-100 dark:bg-[#12323B] dark:text-teal-100"
                >
                  View &amp; book fresh quotation
                </Link>
              </div>
            ))}
          </div>
        </section>
      )}

      {timeline.length > 0 && (
        <section className="mt-8">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h2 className="text-base font-extrabold text-slate-900 dark:text-white">
              {t('Unified activity', 'ସମସ୍ତ କାର୍ଯ୍ୟକଳାପ')}
            </h2>
            <div className="flex flex-wrap gap-1.5">
              {(
                [
                  ['all', t('All', 'ସବୁ')],
                  ['order', t('Orders', 'ଅର୍ଡର')],
                  ['service', t('Services & Bookings', 'ସେବା ଓ ବୁକିଂ')],
                  ['transport', t('Rides & Cargo', 'ଯାତାୟାତ')],
                ] as const
              ).map(([key, label]) => (
                <button
                  key={key}
                  type="button"
                  onClick={() => setFilter(key)}
                  className={`rounded-full px-3 py-1 text-xs font-bold transition ${
                    filter === key
                      ? 'metallic-btn text-white'
                      : 'border border-teal-100 bg-white text-teal-deep dark:border-slate-700 dark:bg-[#112031] dark:text-teal-200'
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>
          </div>
          <div className="mt-3 space-y-2.5">
            {timeline
              .filter((a) => {
                if (filter === 'all') return true;
                if (filter === 'order') return a.kind === 'order';
                if (filter === 'transport') return a.kind === 'transport';
                return a.kind !== 'order' && a.kind !== 'transport';
              })
              .map((a) => (
              <article
                key={`${a.kind}-${a.id}`}
                className="card-lift rounded-2xl border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#112031]"
              >
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <p className="flex items-center gap-1.5 truncate text-sm font-bold text-slate-900 dark:text-white">
                      {a.kind === 'transport' ? (
                        <Car size={14} className="shrink-0 text-teal" />
                      ) : a.kind === 'order' ? (
                        <Package size={14} className="shrink-0 text-teal" />
                      ) : (
                        <Wrench size={14} className="shrink-0 text-teal" />
                      )}
                      <span className="truncate">{a.title}</span>
                    </p>
                    <p className="mt-0.5 truncate text-xs text-slate-500 dark:text-slate-400">
                      {[kindLabel(a.kind), a.business_name, a.reference_code, fmtDate(a.occurred_at)]
                        .filter(Boolean)
                        .join(' · ')}
                    </p>
                  </div>
                  <span className="shrink-0 rounded-full bg-teal-50 px-2.5 py-1 text-[11px] font-bold text-teal-deep dark:bg-[#12323B] dark:text-teal-100">
                    {humanStatus(a.status)}
                  </span>
                </div>
                <div className="mt-2 flex flex-wrap items-center gap-3">
                  {a.amount != null && <span className="text-sm font-extrabold text-slate-800 dark:text-white">{formatINR(a.amount)}</span>}
                  {a.has_invoice && (
                    <span className="text-xs font-semibold text-teal">Invoice available</span>
                  )}
                  {a.kind === 'order' && (
                    <Link href={`/orders/${a.id}`} className="text-xs font-bold text-teal hover:underline">
                      {t('View order →', 'ଅର୍ଡର ଦେଖନ୍ତୁ →')}
                    </Link>
                  )}
                  {a.kind === 'transport' && (
                    <Link href="/transport" className="text-xs font-bold text-teal hover:underline">
                      {t('View rides →', 'ଯାତାୟାତ ଦେଖନ୍ତୁ →')}
                    </Link>
                  )}
                  {a.kind !== 'order' && a.kind !== 'transport' && a.status === 'completed' && !reviewedIds[a.id] && (
                    <button
                      type="button"
                      onClick={() => setReviewTarget(a)}
                      className="ml-auto inline-flex items-center gap-1 rounded-full border border-amber-300 bg-amber-50 px-3 py-1 text-xs font-bold text-amber-800 transition hover:bg-amber-100 dark:border-amber-700/50 dark:bg-amber-950/40 dark:text-amber-200"
                    >
                      <Star size={12} className="fill-amber-400 text-amber-400" />
                      {t('Rate & Review', 'ମତାମତ ଦିଅନ୍ତୁ')}
                    </button>
                  )}
                  {reviewedIds[a.id] && (
                    <span className="ml-auto text-xs font-bold text-emerald-600 dark:text-emerald-300">
                      ✓ {t('Reviewed', 'ମତାମତ ଦିଆଯାଇଛି')}
                    </span>
                  )}
                </div>
              </article>
            ))}
          </div>
        </section>
      )}

      {reviewTarget && (
        <RateReviewModal
          requestId={reviewTarget.id}
          title={reviewTarget.title}
          businessName={reviewTarget.business_name}
          isHealthcare={reviewTarget.kind === 'doctor' || reviewTarget.kind === 'appointment'}
          onClose={() => setReviewTarget(null)}
          onSubmitted={(id) => setReviewedIds((prev) => ({ ...prev, [id]: true }))}
        />
      )}
    </div>
  );
}

function kindLabel(kind: string): string {
  if (kind === 'order') return 'Order';
  if (kind === 'appointment') return 'Appointment';
  return 'Service';
}

function humanStatus(status: string): string {
  const cleaned = status.replaceAll('_', ' ').trim();
  return cleaned ? cleaned[0].toUpperCase() + cleaned.slice(1) : status;
}

function fmtDate(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? iso
    : d.toLocaleString('en-IN', { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });
}
