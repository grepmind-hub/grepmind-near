'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { api, apiErrorMessage, envelopeData, getAccessToken } from '@/lib/api';
import { customerPaymentLabel, humanStatus, orderReference, type CustomerOrder } from '@/lib/order';
import { formatINR } from '@/lib/store';

export default function OrdersPage() {
  const router = useRouter();
  const [orders, setOrders] = useState<CustomerOrder[]>([]);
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
          const res = await api.get('/customer/orders');
          setOrders(envelopeData<CustomerOrder[]>(res as never) ?? []);
        } catch (err) {
          setError(apiErrorMessage(err, 'Could not load your orders.'));
        } finally {
          setLoading(false);
        }
      })();
    }, 0);
    return () => clearTimeout(t);
  }, [router]);

  if (loading) {
    return (
      <div className="mx-auto max-w-3xl space-y-3 px-4 py-8" aria-label="Loading">
        {[0, 1, 2].map((i) => (
          <div key={i} className="h-24 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
        ))}
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-3xl px-4 py-6">
      <h1 className="text-2xl font-extrabold text-slate-900 dark:text-white">My Orders</h1>
      {error && <p className="mt-4 rounded-card border border-rose-200 bg-rose-50 p-3 text-sm text-rose-700">{error}</p>}
      {!error && orders.length === 0 && (
        <div className="mt-10 text-center">
          <p className="text-4xl">🧾</p>
          <p className="mt-3 font-bold text-slate-800 dark:text-white">No orders yet</p>
          <p className="mt-1 text-sm text-slate-500">Your food, grocery and platform orders will appear here.</p>
          <Link href="/" className="mt-5 inline-block rounded-full bg-teal px-5 py-2.5 text-sm font-bold text-white hover:bg-teal-deep">
            Browse nearby stores
          </Link>
        </div>
      )}
      <div className="mt-5 space-y-3">
        {orders.map((o) => (
          <Link
            key={o.id}
            href={`/orders/${o.id}`}
            className="block rounded-card border border-teal-100 bg-white p-4 shadow-sm hover:shadow-md dark:border-slate-800 dark:bg-[#152232]"
          >
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0">
                <p className="truncate font-bold text-slate-900 dark:text-white">{o.business_name || 'Order'}</p>
                <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                  #{orderReference(o.id)} · {new Date(o.created_at).toLocaleString('en-IN', { dateStyle: 'medium', timeStyle: 'short' })}
                </p>
                {o.items && o.items.length > 0 && (
                  <p className="mt-1 truncate text-sm text-slate-500 dark:text-slate-300">
                    {o.items.map((i) => `${i.name} ×${i.quantity}`).join(', ')}
                  </p>
                )}
              </div>
              <div className="shrink-0 text-right">
                <span className="rounded-full bg-teal-50 px-2.5 py-1 text-[11px] font-bold text-teal-deep dark:bg-[#12323B] dark:text-teal-100">
                  {humanStatus(o.status)}
                </span>
                <p className="mt-1.5 text-sm font-extrabold text-slate-900 dark:text-white">{formatINR(o.grand_total)}</p>
                {customerPaymentLabel(o.payment_summary) && <p className="mt-1 text-xs text-slate-500 dark:text-slate-300">{customerPaymentLabel(o.payment_summary)}</p>}
              </div>
            </div>
          </Link>
        ))}
      </div>
    </div>
  );
}
