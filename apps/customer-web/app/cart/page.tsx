'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import Image from 'next/image';
import { Minus, Plus, ShoppingCart, Trash2 } from 'lucide-react';
import { api, apiErrorMessage, envelopeData, getAccessToken } from '@/lib/api';
import { fetchBusinessProducts, revalidateServiceability } from '@/lib/data';
import { formatINR, useAppUI, useCart } from '@/lib/store';
import { AddressForm } from '@/app/addresses/page';
import { emptyAddressForm, type CustomerAddress } from '@/lib/address';

type Quote = {
  quote_id?: string;
  item_subtotal_minor?: number;
  discount_minor?: number;
  delivery_fee_minor?: number;
  tax_minor?: number;
  grand_total_minor?: number;
  minimum_order_minor?: number;
  sandbox_upi_available?: boolean;
  [key: string]: unknown;
};

export default function CartPage() {
  const cart = useCart();
  const { t } = useAppUI();
  const [fulfillment, setFulfillment] = useState<'takeaway' | 'delivery'>('takeaway');
  const [addressId, setAddressId] = useState('');
  const [notes, setNotes] = useState('');
  const [quote, setQuote] = useState<Quote | null>(null);
  const [quoting, setQuoting] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [placed, setPlaced] = useState<string | null>(null);
  const [addresses, setAddresses] = useState<CustomerAddress[]>([]);
  const [showAddressForm, setShowAddressForm] = useState(false);
  const [idempotencyKey, setIdempotencyKey] = useState('');

  async function loadAddresses() {
    try {
      const res = await api.get('/customer/addresses');
      const data = envelopeData<CustomerAddress[]>(res as never);
      if (Array.isArray(data)) {
        setAddresses(data);
        setAddressId((prev) => prev || data.find((a) => a.is_default)?.id || data[0]?.id || '');
      }
    } catch {
      // Addresses are optional for takeaway; delivery needs one (surfaced in UI).
    }
  }

  useEffect(() => {
    if (!getAccessToken()) return;
    const t = setTimeout(() => void loadAddresses(), 0);
    return () => clearTimeout(t);
  }, []);

  async function refreshQuote() {
    if (cart.lines.length === 0) return;
    if (fulfillment === 'delivery' && !addressId) {
      setError('Add or select a delivery address to check serviceability.');
      setQuote(null);
      return;
    }
    if (!cart.businessId) return;
    setQuoting(true);
    setError('');
    try {
      if (fulfillment === 'delivery') {
        const selectedAddr = addresses.find((a) => a.id === addressId);
        const pin = selectedAddr?.postal_code?.trim();
        if (pin && /^\d{6}$/.test(pin)) {
          const svc = await revalidateServiceability({ pin_code: pin });
          if (svc.status !== 'active') {
            setQuote(null);
            setError(
              svc.message ||
                `Delivery is not active yet for PIN ${pin}. Choose Takeaway or another covered address.`,
            );
            setQuoting(false);
            return;
          }
        }
      }
      const res = await api.post(`/businesses/${cart.businessId}/orders/quote`, {
        fulfillment_type: fulfillment,
        ...(fulfillment === 'delivery' ? { address_id: addressId } : {}),
        items: cart.lines.map((l) => ({ product_id: l.productId, quantity: l.quantity })),
      });
      setQuote(envelopeData<Quote>(res as never));
      setIdempotencyKey(`web-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`);
    } catch (err) {
      setQuote(null);
      setError(apiErrorMessage(err, 'Could not get current checkout pricing. Try again.'));
    } finally {
      setQuoting(false);
    }
  }

  async function placeOrder() {
    if (!cart.businessId || !quote?.quote_id) return;
    if (!getAccessToken()) {
      setError('Please sign in to place your order.');
      return;
    }
    setSubmitting(true);
    setError('');
    try {
      // Revalidate fresh prices before submitting (mirrors mobile flow).
      const fresh = await fetchBusinessProducts(cart.businessId);
      const byId = new Map(fresh.map((p) => [p.id, p]));
      const stale = cart.lines.find((l) => {
        const p = byId.get(l.productId);
        return !p || p.price == null || p.is_published === false || p.stock_status === 'out_of_stock';
      });
      if (stale) {
        setError('One item is no longer available at its current price or stock. Please review your cart.');
        setSubmitting(false);
        return;
      }
      const res = await api.post(
        `/businesses/${cart.businessId}/orders`,
        {
          order_type: 'food_delivery',
          checkout_quote_id: quote.quote_id,
          fulfillment_type: fulfillment,
          payment_method: 'cash_on_delivery',
          notes: notes.trim(),
        },
        { headers: { 'Idempotency-Key': idempotencyKey } },
      );
      const order = envelopeData<{ id: string }>(res as never);
      cart.clear();
      setQuote(null);
      setPlaced(order?.id ?? '');
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not place your order. Please retry.'));
    } finally {
      setSubmitting(false);
    }
  }

  if (placed) {
    return (
      <div className="mx-auto max-w-xl px-4 py-16 text-center">
        <p className="text-5xl">✅</p>
        <h1 className="mt-4 text-2xl font-extrabold text-slate-900 dark:text-white">Order request received</h1>
        <p className="mt-2 text-sm text-slate-500 dark:text-slate-300">
          Your request was sent to the store. No payment was collected.
          {placed && (
            <>
              {' '}
              Reference: <span className="font-mono font-bold">{placed.slice(0, 8).toUpperCase()}</span>
            </>
          )}
        </p>
        <Link href="/activity" className="mt-6 inline-block rounded-full bg-teal px-5 py-2.5 text-sm font-bold text-white hover:bg-teal-deep">
          View in My Activity
        </Link>
      </div>
    );
  }

  if (cart.lines.length === 0) {
    return (
      <div className="mx-auto max-w-xl px-4 py-16 text-center">
        <p className="text-5xl">🛒</p>
        <h1 className="mt-4 text-2xl font-extrabold text-slate-900 dark:text-white">Your cart is empty</h1>
        <p className="mt-2 text-sm text-slate-500 dark:text-slate-400">Add products from any local store to get started.</p>
        <Link href="/" className="mt-6 inline-block rounded-full bg-teal px-5 py-2.5 text-sm font-bold text-white hover:bg-teal-deep">
          Browse nearby stores
        </Link>
      </div>
    );
  }

  const money = (minor?: number) => (minor == null ? '—' : formatINR(minor / 100));

  return (
    <div className="mx-auto max-w-4xl px-4 py-6">
      <h1 className="flex items-center gap-2 text-2xl font-extrabold text-slate-900 dark:text-white">
        <ShoppingCart className="text-teal" /> Your cart
      </h1>
      <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">{cart.lines[0]?.businessName}</p>

      <div className="mt-6 space-y-3">
        {cart.lines.map((line) => (
          <div
            key={line.productId}
            className="flex items-center gap-3 rounded-card border border-teal-100 bg-white p-3 dark:border-slate-800 dark:bg-[#152232]"
          >
            <div className="relative h-14 w-14 shrink-0 overflow-hidden rounded-xl bg-teal-50 dark:bg-slate-800">
              {line.imageUrl ? (
                <Image src={line.imageUrl} alt={line.productName} width={56} height={56} className="h-full w-full object-cover" />
              ) : (
                <div className="flex h-full items-center justify-center text-xl">🛍️</div>
              )}
            </div>
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-bold text-slate-900 dark:text-white">{line.productName}</p>
              <p className="text-xs text-slate-500 dark:text-slate-400">{formatINR(line.unitPrice)} each</p>
            </div>
            <div className="flex items-center gap-1">
              <button
                aria-label="Decrease quantity"
                className="rounded-full border border-slate-200 p-1.5 dark:border-slate-700"
                onClick={() => cart.setQuantity(line.productId, line.quantity - 1)}
              >
                <Minus size={14} />
              </button>
              <span className="w-7 text-center text-sm font-bold">{line.quantity}</span>
              <button
                aria-label="Increase quantity"
                className="rounded-full border border-slate-200 p-1.5 text-teal dark:border-slate-700"
                onClick={() => cart.setQuantity(line.productId, line.quantity + 1)}
              >
                <Plus size={14} />
              </button>
            </div>
            <span className="w-20 text-right text-sm font-extrabold">{formatINR(line.unitPrice * line.quantity)}</span>
            <button
              aria-label="Remove item"
              className="p-1.5 text-rose-500"
              onClick={() => cart.remove(line.productId)}
            >
              <Trash2 size={17} />
            </button>
          </div>
        ))}
      </div>

      <div className="mt-6 rounded-card border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#152232]">
        <p className="text-sm font-bold text-slate-900 dark:text-white">Fulfillment</p>
        <div className="mt-2 flex gap-2">
          {(
            [
              ['takeaway', 'Takeaway'],
              ['delivery', 'Home delivery'],
            ] as const
          ).map(([value, label]) => (
            <button
              key={value}
              onClick={() => {
                setFulfillment(value);
                setQuote(null);
              }}
              className={`rounded-full px-4 py-2 text-sm font-bold ${
                fulfillment === value ? 'bg-teal text-white' : 'border border-teal-100 text-teal-deep dark:border-slate-700 dark:text-teal-100'
              }`}
            >
              {label}
            </button>
          ))}
        </div>
        {fulfillment === 'delivery' && (
          <div className="mt-3">
            <span className="mb-1 block text-xs font-semibold text-slate-500">Delivery address</span>
            {addresses.length > 0 ? (
              <select
                className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-[#152232] dark:text-white"
                value={addressId}
                onChange={(e) => {
                  setAddressId(e.target.value);
                  setQuote(null);
                }}
              >
                <option value="">Select an address…</option>
                {addresses.map((a) => (
                  <option key={a.id} value={a.id}>
                    {[a.label, a.address_line1, a.locality, a.city].filter(Boolean).join(' · ')}
                  </option>
                ))}
              </select>
            ) : (
              <p className="text-sm text-slate-500">No saved address yet — add one below, or choose Takeaway.</p>
            )}
            <button
              type="button"
              className="mt-2 text-sm font-bold text-teal hover:underline"
              onClick={() => setShowAddressForm((v) => !v)}
            >
              {showAddressForm ? 'Hide address form' : '+ Add a new address'}
            </button>
            {showAddressForm && (
              <AddressForm
                initial={emptyAddressForm}
                onCancel={() => setShowAddressForm(false)}
                onSaved={() => {
                  setShowAddressForm(false);
                  setQuote(null);
                  void loadAddresses();
                }}
              />
            )}
          </div>
        )}
        <label className="mt-3 block">
          <span className="mb-1 block text-xs font-semibold text-slate-500">Notes for the store (optional)</span>
          <textarea
            className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-[#152232] dark:text-white"
            rows={2}
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder="Cooking instructions, gate code…"
          />
        </label>
      </div>

      {error && <p className="mt-4 rounded-card border border-rose-200 bg-rose-50 p-3 text-sm text-rose-700">{error}</p>}

      <div className="mt-6 rounded-card border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#152232]">
        <div className="flex items-center justify-between">
          <p className="font-bold text-slate-900 dark:text-white">{t('Checkout quote', 'ଚେକ୍ଆଉଟ୍ ମୂଲ୍ୟ')}</p>
          <button
            className="rounded-full bg-teal px-4 py-2 text-sm font-bold text-white hover:bg-teal-deep disabled:opacity-50"
            disabled={quoting}
            onClick={() => void refreshQuote()}
          >
            {quoting ? t('Pricing…', 'ହିସାବ ହେଉଛି…') : t('Get current pricing', 'ବର୍ତ୍ତମାନର ମୂଲ୍ୟ ଦେଖନ୍ତୁ')}
          </button>
        </div>
        {quote ? (
          <dl className="mt-3 space-y-1.5 text-sm">
            <Row label={t('Item subtotal', 'ସାମଗ୍ରୀ ମୂଲ୍ୟ')} value={money(quote.item_subtotal_minor)} />
            {(quote.discount_minor ?? 0) > 0 && (
              <Row label={t('Discount', 'ରିହାତି')} value={`− ${money(quote.discount_minor ?? 0)}`} />
            )}
            <Row label={t('Delivery fee', 'ଡେଲିଭରି ଚାର୍ଜ')} value={money(quote.delivery_fee_minor)} />
            {(() => {
              const taxMinor = quote.tax_minor ?? 0;
              const cgstMinor =
                typeof quote.cgst_minor === 'number' ? quote.cgst_minor : Math.floor(taxMinor / 2);
              const sgstMinor =
                typeof quote.sgst_minor === 'number' ? quote.sgst_minor : taxMinor - cgstMinor;
              return (
                <>
                  <Row label="CGST" value={money(cgstMinor)} />
                  <Row label="SGST" value={money(sgstMinor)} />
                  <Row label={t('Total GST', 'ମୋଟ GST')} value={money(taxMinor)} />
                </>
              );
            })()}
            <div className="flex justify-between border-t border-slate-100 pt-2 text-base font-extrabold text-slate-900 dark:border-slate-800 dark:text-white">
              <dt>{t('Grand Total', 'ସର୍ବମୋଟ')}</dt>
              <dd className="text-teal dark:text-teal-300">{money(quote.grand_total_minor)}</dd>
            </div>
            {(quote.minimum_order_minor ?? 0) > 0 && (
              <p className="text-xs font-semibold text-amber-600">Merchant minimum: {money(quote.minimum_order_minor)}</p>
            )}
            <p className="pt-1 text-xs text-slate-400">Payment is collected by the store (cash/UPI on delivery or pickup). No online payment is taken here.</p>
          </dl>
        ) : (
          <p className="mt-2 text-sm text-slate-500">Prices and GST are confirmed fresh from the store before you place the order.</p>
        )}
        <button
          className="metallic-btn mt-4 w-full rounded-full py-3 text-sm font-extrabold text-white disabled:cursor-not-allowed disabled:opacity-50"
          disabled={!quote || submitting}
          onClick={() => void placeOrder()}
        >
          {submitting ? t('Placing order…', 'ଅର୍ଡର ହେଉଛି…') : t('Place order', 'ଅର୍ଡର କରନ୍ତୁ')}
        </button>
        {!quote && <p className="mt-2 text-center text-xs text-slate-400">Get current pricing to enable ordering.</p>}
      </div>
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
