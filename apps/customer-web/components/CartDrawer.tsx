'use client';

import { useEffect } from 'react';
import Link from 'next/link';
import Image from 'next/image';
import { ArrowRight, Minus, Plus, ShoppingBag, Trash2, X } from 'lucide-react';
import { formatINR, useAppUI, useCart } from '@/lib/store';

export function CartDrawer() {
  const cart = useCart();
  const { t } = useAppUI();

  useEffect(() => {
    if (!cart.drawerOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') cart.closeDrawer();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [cart]);

  if (!cart.drawerOpen) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex justify-end bg-slate-950/55 backdrop-blur-sm"
      role="dialog"
      aria-modal="true"
      aria-label={t('Shopping cart', 'କାର୍ଟ')}
      onClick={cart.closeDrawer}
    >
      <div
        className="animate-drawer-in flex h-full w-full max-w-md flex-col border-l border-teal-100/60 bg-white shadow-2xl dark:border-slate-800 dark:bg-[#0B1623]"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-teal-100/70 px-5 py-4 dark:border-slate-800">
          <div className="flex items-center gap-2.5">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-teal-50 text-teal-deep dark:bg-teal/20 dark:text-teal-200">
              <ShoppingBag size={18} />
            </span>
            <div>
              <h2 className="text-base font-extrabold text-slate-900 dark:text-white">
                {t('Your Cart', 'ଆପଣଙ୍କ କାର୍ଟ')}
              </h2>
              <p className="text-xs text-slate-500 dark:text-slate-400">
                {cart.count} {cart.count === 1 ? 'item' : 'items'}
              </p>
            </div>
          </div>
          <button
            type="button"
            aria-label="Close cart drawer"
            onClick={cart.closeDrawer}
            className="rounded-full p-2 text-slate-500 transition hover:bg-slate-100 dark:text-slate-400 dark:hover:bg-slate-800"
          >
            <X size={18} />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-5">
          {cart.lines.length === 0 ? (
            <div className="flex h-full flex-col items-center justify-center text-center">
              <div className="flex h-16 w-16 items-center justify-center rounded-3xl bg-teal-50 text-teal dark:bg-teal/15">
                <ShoppingBag size={28} />
              </div>
              <p className="mt-4 text-base font-extrabold text-slate-900 dark:text-white">
                {t('Your cart is empty', 'ଆପଣଙ୍କ କାର୍ଟ ଖାଲି ଅଛି')}
              </p>
              <p className="mt-1 max-w-xs text-xs text-slate-500 dark:text-slate-400">
                {t(
                  'Add fresh groceries, food, pharmacy or local store items to check out.',
                  'ଚେକ୍ଆଉଟ୍ କରିବାକୁ ନିକଟସ୍ଥ ଦୋକାନରୁ ସାମଗ୍ରୀ ଯୋଡ଼ନ୍ତୁ।',
                )}
              </p>
              <Link
                href="/search"
                onClick={cart.closeDrawer}
                className="metallic-btn mt-5 inline-flex items-center gap-2 rounded-full px-5 py-2.5 text-xs font-bold text-white"
              >
                {t('Explore Stores', 'ଦୋକାନ ଦେଖନ୍ତୁ')} <ArrowRight size={14} />
              </Link>
            </div>
          ) : (
            <ul className="space-y-3">
              {cart.lines.map((line) => (
                <li
                  key={line.productId}
                  className="flex items-center gap-3 rounded-2xl border border-teal-100/70 bg-slate-50/70 p-3 dark:border-slate-800 dark:bg-[#132234]"
                >
                  <div className="relative h-14 w-14 shrink-0 overflow-hidden rounded-xl bg-teal-50 dark:bg-slate-800">
                    {line.imageUrl ? (
                      <Image src={line.imageUrl} alt={line.productName} fill sizes="56px" className="object-cover" />
                    ) : (
                      <div className="flex h-full w-full items-center justify-center text-teal">
                        <ShoppingBag size={20} />
                      </div>
                    )}
                  </div>
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-bold text-slate-900 dark:text-white">{line.productName}</p>
                    <p className="text-xs text-slate-500 dark:text-slate-400">{line.businessName}</p>
                    <p className="mt-0.5 text-sm font-extrabold text-teal">
                      {formatINR(line.unitPrice * line.quantity)}
                    </p>
                  </div>
                  <div className="flex items-center gap-1 rounded-full border border-slate-200 bg-white p-1 dark:border-slate-700 dark:bg-[#0B1320]">
                    <button
                      type="button"
                      aria-label="Decrease quantity"
                      onClick={() => cart.setQuantity(line.productId, line.quantity - 1)}
                      className="flex h-6 w-6 items-center justify-center rounded-full text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
                    >
                      <Minus size={12} />
                    </button>
                    <span className="min-w-[18px] text-center text-xs font-bold text-slate-900 dark:text-white">
                      {line.quantity}
                    </span>
                    <button
                      type="button"
                      aria-label="Increase quantity"
                      onClick={() => cart.setQuantity(line.productId, line.quantity + 1)}
                      className="flex h-6 w-6 items-center justify-center rounded-full text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
                    >
                      <Plus size={12} />
                    </button>
                  </div>
                  <button
                    type="button"
                    aria-label="Remove item"
                    onClick={() => cart.remove(line.productId)}
                    className="rounded-full p-1.5 text-slate-400 hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/40"
                  >
                    <Trash2 size={14} />
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>

        {cart.lines.length > 0 && (
          <div className="border-t border-teal-100/70 bg-white/90 p-5 backdrop-blur-xl dark:border-slate-800 dark:bg-[#0F1E2E]">
            <div className="flex items-center justify-between text-sm">
              <span className="text-slate-500 dark:text-slate-400">{t('Subtotal (before delivery & GST)', 'ମୋଟ ମୂଲ୍ୟ')}</span>
              <span className="text-lg font-extrabold text-slate-900 dark:text-white">
                {formatINR(cart.subtotal)}
              </span>
            </div>
            <div className="mt-4 flex gap-2">
              <button
                type="button"
                onClick={cart.clear}
                className="rounded-full border border-slate-200 px-4 py-3 text-xs font-bold text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
              >
                {t('Clear', 'ଖାଲି କରନ୍ତୁ')}
              </button>
              <Link
                href="/cart"
                onClick={cart.closeDrawer}
                className="metallic-btn flex flex-1 items-center justify-center gap-2 rounded-full py-3 text-sm font-extrabold text-white"
              >
                {t('Proceed to Checkout', 'ଚେକ୍ଆଉଟ୍ କରନ୍ତୁ')} <ArrowRight size={16} />
              </Link>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
