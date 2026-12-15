'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { Package, ReceiptText } from 'lucide-react';
import { api, apiErrorMessage, envelopeData, getAccessToken } from '@/lib/api';
import { humanStatus, orderReference, type CustomerOrder } from '@/lib/order';
import { formatINR, useAppUI } from '@/lib/store';

type OrderFilter = 'all' | 'active' | 'delivered' | 'cancelled';

export default function OrdersPage() {
  const router = useRouter();
  const { t } = useAppUI();
  const [orders, setOrders] = useState<CustomerOrder[]>([]);
  const [filter, setFilter] = useState<OrderFilter>('all');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!getAccessToken()) {
      router.replace('/login');
      return;
    }
    const timer = setTimeout(() => {
      void (async () => {
        try {
          const res = await api.get('/customer/orders');
          setOrders(envelopeData<CustomerOrder[]>(res as never) ?? []);
        } catch (err) {
          setError(apiErrorMessage(err, 'Could not load your orders.'));
        } finally {
          setLoading(false);
        }
      })();
    }, 0);
    return () => clearTimeout(timer);
  }, [router]);

  const filtered = orders.filter((o) => {
    if (filter === 'all') return true;
    if (filter === 'delivered') return o.status === 'delivered' || o.status === 'completed';
    if (filter === 'cancelled') return o.status === 'cancelled' || o.status === 'rejected';
    return !['delivered', 'completed', 'cancelled', 'rejected'].includes(o.status);
  });

  if (loading) {
    return (
      <div className="mx-auto max-w-3xl space-y-3 px-4 py-8" aria-label="Loading">
        {[0, 1, 2].map((i) => (
          <div key={i} className="h-24 animate-pulse rounded-2xl bg-teal-50 dark:bg-slate-800" />
        ))}
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-3xl px-4 pb-20 pt-6">
      <div className="glass-teal relative overflow-hidden rounded-3xl p-6 text-white">
        <div className="flex items-center gap-3.5">
          <span className="flex h-12 w-12 items-center justify-center rounded-2xl bg-white/15 backdrop-blur-md">
            <Package size={24} />
          </span>
          <div>
            <h1 className="text-2xl font-extrabold tracking-tight">{t('My Orders', 'ମୋ ଅର୍ଡର')}</h1>
            <p className="text-xs text-teal-100/90">
              {t('Track deliveries, view GST bills & get support', 'ଡେଲିଭରି ଟ୍ରାକ୍ କରନ୍ତୁ ଏବଂ GST ବିଲ୍ ଦେଖନ୍ତୁ')}
            </p>
          </div>
        </div>
      </div>

      {/* Filter tabs */}
      <div className="mt-4 flex flex-wrap gap-2">
        {(
          [
            ['all', t('All', 'ସବୁ')],
            ['active', t('Active', 'ଚାଲୁ ଅଛି')],
            ['delivered', t('Delivered', 'ଡେଲିଭରି ହୋଇଛି')],
            ['cancelled', t('Cancelled', 'ବାତିଲ୍')],
          ] as const
        ).map(([key, label]) => (
          <button
            key={key}
            type="button"
            onClick={() => setFilter(key)}
            className={`rounded-full px-4 py-1.5 text-xs font-bold transition ${
              filter === key
                ? 'metallic-btn text-white'
                : 'border border-teal-100 bg-white text-teal-deep hover:border-teal/40 dark:border-slate-700 dark:bg-[#112031] dark:text-teal-200'
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      {error && (
        <p className="mt-4 rounded-2xl border border-rose-200 bg-rose-50 p-3 text-sm text-rose-700 dark:border-rose-900/50 dark:bg-rose-950/40 dark:text-rose-200">
          {error}
        </p>
      )}

      {!error && filtered.length === 0 && (
        <div className="mt-10 rounded-3xl border border-teal-100 bg-white p-10 text-center dark:border-slate-800 dark:bg-[#112031]">
          <ReceiptText size={38} className="mx-auto text-teal/50" />
          <p className="mt-3 font-extrabold text-slate-800 dark:text-white">
            {t('No orders found', 'କୌଣସି ଅର୍ଡର ମିଳିଲା ନାହିଁ')}
          </p>
          <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
            {t('Your food, grocery and platform orders will appear here.', 'ଆପଣଙ୍କ ଅର୍ଡରଗୁଡ଼ିକ ଏଠାରେ ଦେଖାଯିବ।')}
          </p>
          <Link href="/" className="metallic-btn mt-5 inline-block rounded-full px-5 py-2.5 text-xs font-bold text-white">
            {t('Browse nearby stores', 'ନିକଟସ୍ଥ ଦୋକାନ ଦେଖନ୍ତୁ')}
          </Link>
        </div>
      )}

      <div className="mt-5 space-y-3">
        {filtered.map((o) => (
          <Link
            key={o.id}
            href={`/orders/${o.id}`}
            className="card-lift block rounded-2xl border border-teal-100/80 bg-white p-4 dark:border-slate-800 dark:bg-[#112031]"
          >
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0">
                <p className="truncate font-bold text-slate-900 dark:text-white">{o.business_name || 'Order'}</p>
                <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                  #{orderReference(o.id)} ·{' '}
                  {new Date(o.created_at).toLocaleString('en-IN', { dateStyle: 'medium', timeStyle: 'short' })}
                </p>
                {o.items && o.items.length > 0 && (
                  <p className="mt-1.5 truncate text-xs text-slate-500 dark:text-slate-300">
                    {o.items.map((i) => `${i.name} ×${i.quantity}`).join(', ')}
                  </p>
                )}
              </div>
              <div className="shrink-0 text-right">
                <span className="rounded-full bg-teal-50 px-2.5 py-1 text-[11px] font-bold text-teal-deep dark:bg-[#12323B] dark:text-teal-100">
                  {humanStatus(o.status)}
                </span>
                <p className="mt-2 text-sm font-extrabold text-teal dark:text-teal-300">
                  {formatINR(o.grand_total)}
                </p>
              </div>
            </div>
          </Link>
        ))}
      </div>
    </div>
  );
}
