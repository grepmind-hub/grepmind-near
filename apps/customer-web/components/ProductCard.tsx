'use client';

import { useState } from 'react';
import Link from 'next/link';
import Image from 'next/image';
import { Eye, Minus, Plus, ShoppingBag } from 'lucide-react';
import type { Product } from '@/lib/types';
import { formatINR, useCart } from '@/lib/store';
import { imageUrl } from './cards';
import { ProductQuickViewModal } from './ProductQuickViewModal';

/** Product card with real price + quick-view modal + one-tap add-to-cart / live stepper. */
export function ProductCard({ product, businessName }: { product: Product; businessName?: string }) {
  const cart = useCart();
  const [quickOpen, setQuickOpen] = useState(false);
  const img = imageUrl(product.image_url);
  const out = product.stock_status === 'out_of_stock';
  const existing = cart.lines.find((l) => l.productId === product.id);
  const qty = existing?.quantity ?? 0;

  return (
    <>
      <article className="card-lift group overflow-hidden rounded-2xl border border-teal-100/80 bg-white dark:border-slate-800 dark:bg-[#112031]">
        <div className="relative h-36 overflow-hidden bg-gradient-to-br from-teal-50 to-emerald-50 dark:from-slate-800 dark:to-slate-900">
          <Link href={`/businesses/${product.business_id}?product=${product.id}`} className="block h-full w-full">
            {img ? (
              <Image
                src={img}
                alt={product.name}
                fill
                sizes="(max-width: 768px) 50vw, 320px"
                className="object-cover transition-transform duration-500 ease-out group-hover:scale-105"
              />
            ) : (
              <div className="flex h-full items-center justify-center text-teal/50">
                <ShoppingBag size={30} />
              </div>
            )}
          </Link>
          <div className="pointer-events-none absolute inset-x-0 bottom-0 h-10 bg-gradient-to-t from-black/20 to-transparent" />
          <span className="absolute left-2.5 top-2.5 rounded-full border border-white/40 bg-white/90 px-2.5 py-0.5 text-[10px] font-extrabold uppercase text-teal-deep backdrop-blur-md dark:border-slate-700 dark:bg-[#0B1623]/90 dark:text-teal-200">
            Product
          </span>
          <button
            type="button"
            aria-label={`Quick view ${product.name}`}
            onClick={() => setQuickOpen(true)}
            className="absolute right-2.5 top-2.5 flex h-7 w-7 items-center justify-center rounded-full border border-white/40 bg-white/90 text-teal-deep shadow-sm backdrop-blur-md transition hover:scale-110 sm:opacity-0 sm:group-hover:opacity-100 dark:border-slate-700 dark:bg-[#0B1623]/90 dark:text-teal-200"
          >
            <Eye size={13} />
          </button>
          {out && (
            <span className="absolute bottom-2.5 right-2.5 rounded-full bg-rose-600/90 px-2.5 py-0.5 text-[10px] font-bold uppercase text-white backdrop-blur-md">
              Sold out
            </span>
          )}
        </div>
        <Link href={`/businesses/${product.business_id}?product=${product.id}`} className="block p-3.5 pb-1.5">
          <p className="truncate text-sm font-bold text-slate-900 transition-colors group-hover:text-teal dark:text-white">
            {product.name}
          </p>
          {businessName && (
            <p className="truncate text-xs text-slate-500 dark:text-slate-400">{businessName}</p>
          )}
        </Link>
        <div className="flex items-center justify-between px-3.5 pb-3.5 pt-1">
          <span className="text-sm font-extrabold text-teal dark:text-teal-300">
            {product.price != null ? formatINR(product.price) : '—'}
          </span>
          {qty > 0 ? (
            <div className="flex items-center gap-1 rounded-full border border-teal/30 bg-teal-50 p-0.5 dark:border-teal/40 dark:bg-teal/20">
              <button
                type="button"
                aria-label={`Decrease ${product.name}`}
                onClick={() => cart.setQuantity(product.id, qty - 1)}
                className="flex h-6 w-6 items-center justify-center rounded-full text-teal-deep hover:bg-white dark:text-teal-100 dark:hover:bg-slate-800"
              >
                <Minus size={12} />
              </button>
              <span className="min-w-[18px] text-center text-xs font-extrabold text-teal-deep dark:text-white">
                {qty}
              </span>
              <button
                type="button"
                aria-label={`Increase ${product.name}`}
                onClick={() => cart.setQuantity(product.id, qty + 1)}
                className="flex h-6 w-6 items-center justify-center rounded-full text-teal-deep hover:bg-white dark:text-teal-100 dark:hover:bg-slate-800"
              >
                <Plus size={12} />
              </button>
            </div>
          ) : (
            <button
              type="button"
              disabled={out || product.price == null}
              onClick={() =>
                cart.add({
                  productId: product.id,
                  productName: product.name,
                  businessId: product.business_id,
                  businessName: businessName ?? 'Store',
                  unitPrice: product.price ?? 0,
                  imageUrl: img,
                })
              }
              className="metallic-btn rounded-full px-3.5 py-1.5 text-xs font-bold text-white disabled:cursor-not-allowed disabled:opacity-45"
            >
              {out ? 'Sold out' : '+ Add'}
            </button>
          )}
        </div>
      </article>

      {quickOpen && (
        <ProductQuickViewModal
          product={product}
          businessName={businessName}
          onClose={() => setQuickOpen(false)}
        />
      )}
    </>
  );
}
