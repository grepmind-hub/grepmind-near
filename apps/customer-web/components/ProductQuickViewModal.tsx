'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import Image from 'next/image';
import { ArrowRight, Minus, Plus, ShoppingBag, Store, X } from 'lucide-react';
import type { Product } from '@/lib/types';
import { formatINR, useAppUI, useCart } from '@/lib/store';
import { imageUrl } from './cards';

export function ProductQuickViewModal({
  product,
  businessName,
  onClose,
}: {
  product: Product;
  businessName?: string;
  onClose: () => void;
}) {
  const cart = useCart();
  const { t } = useAppUI();
  const [qty, setQty] = useState(1);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);
  const img = imageUrl(product.image_url);
  const out = product.stock_status === 'out_of_stock';

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-sm"
      role="dialog"
      aria-modal="true"
      aria-label={product.name}
      onClick={onClose}
    >
      <div
        className="animate-scale-in relative w-full max-w-lg overflow-hidden rounded-3xl border border-teal-100 bg-white shadow-2xl dark:border-slate-700 dark:bg-[#0F1E2E]"
        onClick={(e) => e.stopPropagation()}
      >
        <button
          type="button"
          aria-label="Close product preview"
          onClick={onClose}
          className="absolute right-4 top-4 z-10 rounded-full bg-white/90 p-2 text-slate-700 shadow-md backdrop-blur-md transition hover:scale-105 dark:bg-slate-900/80 dark:text-slate-200"
        >
          <X size={18} />
        </button>

        <div className="relative h-56 bg-gradient-to-br from-teal-50 to-emerald-50 dark:from-slate-800 dark:to-slate-900">
          {img ? (
            <Image src={img} alt={product.name} fill sizes="512px" className="object-cover" />
          ) : (
            <div className="flex h-full items-center justify-center text-teal/50">
              <ShoppingBag size={48} />
            </div>
          )}
          <span
            className={`absolute bottom-3 left-4 rounded-full px-3 py-1 text-xs font-extrabold text-white backdrop-blur-md ${
              out ? 'bg-rose-600/90' : 'bg-emerald-600/90'
            }`}
          >
            {out ? t('Out of stock', 'ଷ୍ଟକ୍ ନାହିଁ') : t('In stock', 'ଉପଲବ୍ଧ ଅଛି')}
          </span>
        </div>

        <div className="p-6">
          {businessName && (
            <p className="inline-flex items-center gap-1.5 text-xs font-bold text-teal dark:text-teal-300">
              <Store size={13} /> {businessName}
            </p>
          )}
          <h2 className="mt-1 text-xl font-extrabold text-slate-900 dark:text-white">{product.name}</h2>
          {product.description && (
            <p className="mt-2 text-sm leading-relaxed text-slate-600 dark:text-slate-300">
              {product.description}
            </p>
          )}

          <div className="mt-5 flex items-center justify-between border-t border-slate-100 pt-4 dark:border-slate-800">
            <div>
              <p className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                {t('Price', 'ମୂଲ୍ୟ')}
              </p>
              <p className="text-2xl font-extrabold text-teal dark:text-teal-300">
                {product.price != null ? formatINR(product.price) : '—'}
              </p>
            </div>

            <div className="flex items-center gap-2 rounded-full border border-slate-200 bg-slate-50 p-1 dark:border-slate-700 dark:bg-[#09131E]">
              <button
                type="button"
                aria-label="Decrease quantity"
                onClick={() => setQty((q) => Math.max(1, q - 1))}
                className="flex h-8 w-8 items-center justify-center rounded-full text-slate-700 hover:bg-white dark:text-slate-200 dark:hover:bg-slate-800"
              >
                <Minus size={14} />
              </button>
              <span className="min-w-[24px] text-center text-sm font-extrabold text-slate-900 dark:text-white">
                {qty}
              </span>
              <button
                type="button"
                aria-label="Increase quantity"
                onClick={() => setQty((q) => Math.min(20, q + 1))}
                className="flex h-8 w-8 items-center justify-center rounded-full text-slate-700 hover:bg-white dark:text-slate-200 dark:hover:bg-slate-800"
              >
                <Plus size={14} />
              </button>
            </div>
          </div>

          <div className="mt-5 flex gap-2.5">
            <Link
              href={`/businesses/${product.business_id}?product=${product.id}`}
              onClick={onClose}
              className="inline-flex items-center justify-center gap-1.5 rounded-full border border-teal-100 px-4 py-3 text-xs font-bold text-teal-deep transition hover:bg-teal-50 dark:border-slate-700 dark:text-teal-200 dark:hover:bg-slate-800"
            >
              {t('Visit Store', 'ଦୋକାନ ଦେଖନ୍ତୁ')} <ArrowRight size={14} />
            </Link>
            <button
              type="button"
              disabled={out || product.price == null}
              onClick={() => {
                cart.add(
                  {
                    productId: product.id,
                    productName: product.name,
                    businessId: product.business_id,
                    businessName: businessName ?? 'Store',
                    unitPrice: product.price ?? 0,
                    imageUrl: img,
                  },
                  qty,
                );
                onClose();
              }}
              className="metallic-btn flex-1 rounded-full py-3 text-sm font-extrabold text-white disabled:opacity-50"
            >
              {out ? t('Sold out', 'ଷ୍ଟକ୍ ନାହିଁ') : `${t('Add to Cart', 'କାର୍ଟରେ ଯୋଡ଼ନ୍ତୁ')} · ${formatINR((product.price ?? 0) * qty)}`}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
