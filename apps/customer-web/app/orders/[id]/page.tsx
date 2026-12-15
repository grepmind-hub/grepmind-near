'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useParams } from 'next/navigation';
import { BadgeCheck, Download, Eye, Phone, ReceiptText, RotateCcw, X } from 'lucide-react';
import { api, apiErrorMessage, envelopeData } from '@/lib/api';
import { fetchBusinessProducts } from '@/lib/data';
import { humanStatus, orderReference, type CustomerOrder } from '@/lib/order';
import { formatINR, useAppUI, useCart } from '@/lib/store';

type BillingDoc = {
  id: string;
  document_number: string;
  document_type?: string;
  grand_total_minor: number;
  pdf_status: string;
  issued_at: string;
};

const STAGE_ORDER = ['placed', 'accepted', 'preparing', 'ready_for_pickup', 'out_for_delivery', 'delivered'];

export default function OrderDetailPage() {
  const params = useParams<{ id: string }>();
  const { toast, t } = useAppUI();
  const cart = useCart();
  const [order, setOrder] = useState<CustomerOrder | null>(null);
  const [docs, setDocs] = useState<BillingDoc[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [cancelling, setCancelling] = useState(false);
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [reordering, setReordering] = useState(false);
  const [supportOpen, setSupportOpen] = useState(false);
  const [supportMsg, setSupportMsg] = useState('');
  const [previewDoc, setPreviewDoc] = useState<BillingDoc | null>(null);

  useEffect(() => {
    let cancelled = false;
    const t = setTimeout(() => {
      void (async () => {
        try {
          const res = await api.get(`/orders/${params.id}`);
          if (!cancelled) setOrder(envelopeData<CustomerOrder>(res as never));
        } catch (err) {
          if (!cancelled) setError(apiErrorMessage(err, 'Could not load this order.'));
        } finally {
          if (!cancelled) setLoading(false);
        }
        try {
          const dres = await api.get(`/orders/${params.id}/documents`);
          const rows = envelopeData<BillingDoc[]>(dres as never);
          if (!cancelled && Array.isArray(rows)) setDocs(rows);
        } catch {
          // Invoice is optional on the detail page.
        }
      })();
    }, 0);
    return () => {
      cancelled = true;
      clearTimeout(t);
    };
  }, [params.id]);

  async function cancelOrder() {
    if (!order) return;
    setCancelling(true);
    setError('');
    try {
      const res = await api.post(`/orders/${order.id}/cancel`, {});
      setOrder(envelopeData<CustomerOrder>(res as never));
      setConfirmCancel(false);
      toast('Order cancelled.', 'info');
    } catch (err) {
      setError(apiErrorMessage(err, 'This order can no longer be cancelled.'));
    } finally {
      setCancelling(false);
    }
  }

  async function reorderItems() {
    if (!order || !order.business_id || !(order.items?.length)) return;
    setReordering(true);
    try {
      const fresh = await fetchBusinessProducts(order.business_id);
      let addedCount = 0;
      for (const item of order.items) {
        const match = fresh.find((p) => p.id === item.id || p.name.toLowerCase() === item.name.toLowerCase());
        if (!match || match.price == null || match.is_published === false || match.stock_status === 'out_of_stock') {
          continue;
        }
        cart.add(
          {
            productId: match.id,
            productName: match.name,
            businessId: match.business_id,
            businessName: order.business_name || 'Store',
            unitPrice: match.price,
            imageUrl: match.image_url,
          },
          item.quantity,
        );
        addedCount += 1;
      }
      if (addedCount > 0) {
        cart.openDrawer();
        toast(t(`Added ${addedCount} item(s) to cart`, `${addedCount}ଟି ସାମଗ୍ରୀ କାର୍ଟରେ ଯୋଡ଼ାଗଲା`), 'success');
      } else {
        toast(t('Items from this order are currently unavailable.', 'ଏହି ଅର୍ଡରର ସାମଗ୍ରୀ ଏବେ ଉପଲବ୍ଧ ନାହିଁ।'), 'info');
      }
    } catch {
      toast(t('Could not load store catalog for reorder.', 'ରିଅର୍ଡର ପାଇଁ ଦୋକାନ ସାମଗ୍ରୀ ଲୋଡ୍ ହୋଇପାରିଲା ନାହିଁ।'), 'error');
    } finally {
      setReordering(false);
    }
  }

  async function submitSupport() {
    if (!order || supportMsg.trim() === '') return;
    try {
      await api.post(`/orders/${order.id}/support`, { message: supportMsg.trim() });
      setSupportMsg('');
      setSupportOpen(false);
      setError('');
      toast('Support request sent! Our team will follow up.', 'success');
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not send your message. Please retry.'));
    }
  }

  if (loading) {
    return (
      <div className="mx-auto max-w-3xl space-y-3 px-4 py-8" aria-label="Loading">
        <div className="h-32 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
        <div className="h-40 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
      </div>
    );
  }

  if (error && !order) {
    return (
      <div className="mx-auto max-w-xl px-4 py-16 text-center">
        <p className="font-bold text-slate-800 dark:text-white">{error}</p>
        <Link href="/orders" className="mt-4 inline-block rounded-full bg-teal px-5 py-2.5 text-sm font-bold text-white">
          Back to orders
        </Link>
      </div>
    );
  }

  if (!order) return null;

  const stageIdx = STAGE_ORDER.indexOf(order.status);
  const events = order.status_events ?? [];
  const readyDocs = docs.filter((d) => d.pdf_status === 'generated');
  const cancellable = ['placed', 'pending', 'requested'].includes(order.status);

  return (
    <div className="mx-auto max-w-3xl px-4 py-6">
      <Link href="/orders" className="text-sm font-bold text-teal hover:underline">
        ← All orders
      </Link>

      <div className="mt-4 rounded-card border border-teal-100 bg-white p-5 dark:border-slate-800 dark:bg-[#152232]">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h1 className="text-xl font-extrabold text-slate-900 dark:text-white">{order.business_name || 'Order'}</h1>
            <p className="mt-0.5 text-sm text-slate-500 dark:text-slate-400">
              Reference #{orderReference(order.id)} ·{' '}
              {new Date(order.created_at).toLocaleString('en-IN', { dateStyle: 'medium', timeStyle: 'short' })}
            </p>
          </div>
          <span className="rounded-full bg-teal-50 px-3 py-1 text-xs font-bold text-teal-deep dark:bg-[#12323B] dark:text-teal-100">
            {humanStatus(order.status)}
          </span>
        </div>

        <div className="mt-5 flex items-center gap-1.5" aria-label={`Order status: ${humanStatus(order.status)}`}>
          {STAGE_ORDER.map((stage, i) => {
            const done = stageIdx >= i;
            const label = humanStatus(stage);
            return (
              <div key={stage} className="flex flex-1 items-center gap-1.5 last:flex-none">
                <span
                  className={`flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[10px] font-extrabold ${
                    done ? 'bg-teal text-white' : 'bg-slate-100 text-slate-400 dark:bg-slate-800'
                  }`}
                >
                  {stageIdx > i ? '✓' : i + 1}
                </span>
                <span className={`hidden text-[11px] font-semibold sm:block ${done ? 'text-teal-deep dark:text-teal-100' : 'text-slate-400'}`}>
                  {label}
                </span>
                {i < STAGE_ORDER.length - 1 && (
                  <span className={`h-0.5 flex-1 ${stageIdx > i ? 'bg-teal' : 'bg-slate-200 dark:bg-slate-700'}`} />
                )}
              </div>
            );
          })}
        </div>

        {order.eta_minutes != null && order.eta_minutes > 0 && stageIdx >= 0 && order.status !== 'delivered' && (
          <p className="mt-3 text-sm font-semibold text-teal">Estimated time: ~{order.eta_minutes} mins</p>
        )}

        {order.business_phone && (
          <p className="mt-3 flex items-center gap-1.5 text-sm text-slate-600 dark:text-slate-300">
            <Phone size={14} className="text-teal" /> {order.business_phone}
          </p>
        )}
        {order.delivery_address && (
          <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">Deliver to: {order.delivery_address}</p>
        )}
        {order.special_instructions && (
          <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">Note: {order.special_instructions}</p>
        )}
        {order.voucher_code && (
          <p className="mt-2 inline-flex items-center gap-1.5 rounded-full bg-amber-50 px-3 py-1 text-sm font-bold text-amber-700 dark:bg-amber-950/40 dark:text-amber-300">
            <BadgeCheck size={14} /> Voucher {order.voucher_code}
          </p>
        )}
      </div>

      <div className="mt-4 rounded-card border border-teal-100 bg-white p-5 dark:border-slate-800 dark:bg-[#152232]">
        <h2 className="font-extrabold text-slate-900 dark:text-white">Items</h2>
        <ul className="mt-2 divide-y divide-slate-100 dark:divide-slate-800">
          {(order.items ?? []).map((item, i) => (
            <li key={`${item.id}-${i}`} className="flex items-center justify-between py-2 text-sm">
              <span className="text-slate-700 dark:text-slate-200">
                {item.name} <span className="text-slate-400">×{item.quantity}</span>
              </span>
              <span className="font-bold text-slate-900 dark:text-white">{formatINR(item.price * item.quantity)}</span>
            </li>
          ))}
        </ul>
        <dl className="mt-3 space-y-1.5 border-t border-slate-100 pt-3 text-sm dark:border-slate-800">
          <Row label="Item total" value={formatINR(order.item_total ?? 0)} />
          <Row label="Delivery fee" value={formatINR(order.delivery_fee ?? 0)} />
          {(() => {
            const totalTax = order.tax ?? 0;
            const half = Math.round((totalTax / 2) * 100) / 100;
            const otherHalf = Math.round((totalTax - half) * 100) / 100;
            return (
              <>
                <Row label="CGST" value={formatINR(half)} />
                <Row label="SGST" value={formatINR(otherHalf)} />
                <Row label="Total GST" value={formatINR(totalTax)} />
              </>
            );
          })()}
          <div className="flex justify-between border-t border-slate-100 pt-2 text-base font-extrabold text-slate-900 dark:border-slate-800 dark:text-white">
            <dt>Grand Total</dt>
            <dd className="text-teal dark:text-teal-300">{formatINR(order.grand_total)}</dd>
          </div>
        </dl>
      </div>

      {events.length > 0 && (
        <div className="mt-4 rounded-card border border-teal-100 bg-white p-5 dark:border-slate-800 dark:bg-[#152232]">
          <h2 className="font-extrabold text-slate-900 dark:text-white">Timeline</h2>
          <ol className="mt-3 space-y-2.5">
            {events.map((e, i) => (
              <li key={i} className="flex gap-3 text-sm">
                <span className="mt-1.5 h-2 w-2 shrink-0 rounded-full bg-teal" />
                <span>
                  <span className="font-bold text-slate-800 dark:text-slate-100">{humanStatus(e.status)}</span>
                  {e.reason ? <span className="text-slate-500"> — {e.reason}</span> : null}
                  <span className="block text-xs text-slate-400">
                    {new Date(e.created_at).toLocaleString('en-IN', { dateStyle: 'medium', timeStyle: 'short' })}
                  </span>
                </span>
              </li>
            ))}
          </ol>
        </div>
      )}

      {readyDocs.length > 0 && (
        <div className="mt-4 rounded-card border border-teal-100 bg-white p-5 dark:border-slate-800 dark:bg-[#152232]">
          <h2 className="flex items-center gap-2 font-extrabold text-slate-900 dark:text-white">
            <ReceiptText size={18} className="text-teal" /> Invoice
          </h2>
          <ul className="mt-2 divide-y divide-slate-100 dark:divide-slate-800">
            {readyDocs.map((d) => (
              <li key={d.id} className="flex items-center justify-between py-2 text-sm">
                <span className="font-semibold text-slate-700 dark:text-slate-200">
                  {d.document_number}
                  <span className="block text-xs font-normal text-slate-400">
                    {new Date(d.issued_at).toLocaleDateString('en-IN', { dateStyle: 'medium' })} · {formatINR(d.grand_total_minor / 100)}
                  </span>
                </span>
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() => setPreviewDoc(d)}
                    className="inline-flex shrink-0 items-center gap-1 rounded-full bg-teal-50 px-3 py-1.5 text-xs font-bold text-teal-deep transition hover:bg-teal-100 dark:bg-[#12323B] dark:text-teal-100"
                  >
                    <Eye size={13} /> View Bill
                  </button>
                  <a
                    href={`/api/v1/billing/documents/${d.id}/pdf`}
                    download={`${d.document_number}.pdf`}
                    className="inline-flex shrink-0 items-center gap-1 rounded-full bg-teal px-3 py-1.5 text-xs font-bold text-white transition hover:bg-teal-deep"
                  >
                    <Download size={13} /> PDF
                  </a>
                </div>
              </li>
            ))}
          </ul>
          <p className="mt-1 text-xs text-slate-400">PDF opens with your sign-in session in most browsers; otherwise use the mobile app.</p>
        </div>
      )}

      {error && <p className="mt-4 rounded-card border border-rose-200 bg-rose-50 p-3 text-sm text-rose-700">{error}</p>}

      <div className="mt-6 flex flex-wrap items-center gap-2">
        {order.business_id && (order.items?.length ?? 0) > 0 && (
          <button
            type="button"
            disabled={reordering}
            onClick={() => void reorderItems()}
            className="metallic-btn inline-flex items-center gap-1.5 rounded-full px-5 py-2.5 text-sm font-bold text-white disabled:opacity-50"
          >
            <RotateCcw size={14} /> {reordering ? t('Adding…', 'ଯୋଡ଼ାଯାଉଛି…') : t('Reorder', 'ପୁନଃ ଅର୍ଡର')}
          </button>
        )}
        {cancellable && !confirmCancel && (
          <button
            className="rounded-full border border-rose-200 px-5 py-2.5 text-sm font-bold text-rose-600 hover:bg-rose-50 disabled:opacity-50"
            disabled={cancelling}
            onClick={() => setConfirmCancel(true)}
          >
            Cancel order
          </button>
        )}
        {cancellable && confirmCancel && (
          <div className="flex items-center gap-2 rounded-full border border-rose-200 bg-rose-50 px-3 py-1.5 dark:border-rose-900/50 dark:bg-rose-950/40">
            <span className="text-xs font-bold text-rose-700 dark:text-rose-200">Confirm cancel?</span>
            <button
              className="rounded-full bg-rose-600 px-3 py-1 text-xs font-bold text-white disabled:opacity-50"
              disabled={cancelling}
              onClick={() => void cancelOrder()}
            >
              {cancelling ? 'Cancelling…' : 'Yes, cancel'}
            </button>
            <button
              className="rounded-full px-2.5 py-1 text-xs font-bold text-slate-600 dark:text-slate-300"
              onClick={() => setConfirmCancel(false)}
            >
              No
            </button>
          </div>
        )}
        <button
          className="rounded-full border border-teal-200 px-5 py-2.5 text-sm font-bold text-teal-deep hover:bg-teal-50 dark:border-slate-700 dark:text-teal-100"
          onClick={() => setSupportOpen((v) => !v)}
        >
          Need help with this order?
        </button>
      </div>

      {supportOpen && (
        <form
          className="mt-4 rounded-card border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#152232]"
          onSubmit={(e) => {
            e.preventDefault();
            void submitSupport();
          }}
        >
          <label className="block text-sm font-bold text-slate-800 dark:text-slate-100">
            Tell us what went wrong
            <textarea
              className="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm dark:border-slate-700 dark:bg-[#0B1320] dark:text-white"
              rows={3}
              value={supportMsg}
              onChange={(e) => setSupportMsg(e.target.value)}
              placeholder="e.g. Item missing from parcel, wrong item delivered…"
              required
            />
          </label>
          <button className="mt-3 rounded-full bg-teal px-5 py-2.5 text-sm font-bold text-white hover:bg-teal-deep" type="submit">
            Send to support
          </button>
        </form>
      )}
      {previewDoc && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/65 p-4 backdrop-blur-sm"
          role="dialog"
          aria-modal="true"
          aria-label="Tax Invoice PDF Preview"
          onClick={() => setPreviewDoc(null)}
        >
          <div
            className="animate-scale-in flex h-[85vh] w-full max-w-3xl flex-col overflow-hidden rounded-3xl border border-teal-100 bg-white shadow-2xl dark:border-slate-700 dark:bg-[#0F1E2E]"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-slate-100 px-5 py-3.5 dark:border-slate-800">
              <div>
                <h3 className="text-sm font-extrabold text-slate-900 dark:text-white">
                  Tax Invoice · {previewDoc.document_number}
                </h3>
                <p className="text-xs text-slate-500 dark:text-slate-400">
                  Total: {formatINR(previewDoc.grand_total_minor / 100)}
                </p>
              </div>
              <div className="flex items-center gap-2">
                <a
                  href={`/api/v1/billing/documents/${previewDoc.id}/pdf`}
                  download={`${previewDoc.document_number}.pdf`}
                  className="metallic-btn inline-flex items-center gap-1.5 rounded-full px-4 py-1.5 text-xs font-bold text-white"
                >
                  <Download size={14} /> Download PDF
                </a>
                <button
                  type="button"
                  onClick={() => setPreviewDoc(null)}
                  className="rounded-full p-1.5 text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
                >
                  <X size={18} />
                </button>
              </div>
            </div>
            <iframe
              src={`/api/v1/billing/documents/${previewDoc.id}/pdf`}
              title={`Invoice ${previewDoc.document_number}`}
              className="h-full w-full flex-1 bg-slate-100 dark:bg-slate-900"
            />
          </div>
        </div>
      )}

      {previewDoc && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/65 p-4 backdrop-blur-sm"
          role="dialog"
          aria-modal="true"
          aria-label="Tax Invoice PDF Preview"
          onClick={() => setPreviewDoc(null)}
        >
          <div
            className="animate-scale-in flex h-[85vh] w-full max-w-3xl flex-col overflow-hidden rounded-3xl border border-teal-100 bg-white shadow-2xl dark:border-slate-700 dark:bg-[#0F1E2E]"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-slate-100 px-5 py-3.5 dark:border-slate-800">
              <div>
                <h3 className="text-sm font-extrabold text-slate-900 dark:text-white">
                  Tax Invoice · {previewDoc.document_number}
                </h3>
                <p className="text-xs text-slate-500 dark:text-slate-400">
                  Total: {formatINR(previewDoc.grand_total_minor / 100)}
                </p>
              </div>
              <div className="flex items-center gap-2">
                <a
                  href={`/api/v1/billing/documents/${previewDoc.id}/pdf`}
                  download={`${previewDoc.document_number}.pdf`}
                  className="metallic-btn inline-flex items-center gap-1.5 rounded-full px-4 py-1.5 text-xs font-bold text-white"
                >
                  <Download size={14} /> Download PDF
                </a>
                <button
                  type="button"
                  onClick={() => setPreviewDoc(null)}
                  className="rounded-full p-1.5 text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
                >
                  <X size={18} />
                </button>
              </div>
            </div>
            <iframe
              src={`/api/v1/billing/documents/${previewDoc.id}/pdf`}
              title={`Invoice ${previewDoc.document_number}`}
              className="h-full w-full flex-1 bg-slate-100 dark:bg-slate-900"
            />
          </div>
        </div>
      )}
    </div>
  );
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex justify-between text-slate-600 dark:text-slate-300">
      <dt>{label}</dt>
      <dd className="font-semibold">{value}</dd>
    </div>
  );
}
