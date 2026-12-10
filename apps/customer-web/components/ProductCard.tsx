'use client';

import Link from 'next/link';
import type { Product } from '@/lib/types';
import { formatINR, useCart } from '@/lib/store';
import { imageUrl } from './cards';

/** Product card with real price + add-to-cart (single-store cart rules). */
export function ProductCard({ product, businessName }: { product: Product; businessName?: string }) {
  const cart = useCart();
  const img = imageUrl(product.image_url);
  const out = product.stock_status === 'out_of_stock';
  return (
    <article className="group overflow-hidden rounded-card border border-teal-100 bg-white shadow-sm transition duration-200 hover:-translate-y-1 hover:border-teal/40 hover:shadow-lg active:scale-[0.98] dark:border-slate-800 dark:bg-[#152232]">
      <Link href={`/businesses/${product.business_id}?product=${product.id}`} className="block">
        <div className="relative h-36 bg-teal-50 dark:bg-slate-800">
          {img ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={img} alt={product.name} className="h-full w-full object-cover" loading="lazy" />
          ) : (
            <div className="flex h-full items-center justify-center text-3xl">🛍️</div>
          )}
          <span className="absolute left-2 top-2 rounded-full bg-white/90 px-2 py-0.5 text-[10px] font-bold uppercase text-teal-deep">
            Product
          </span>
          {out && (
            <span className="absolute right-2 top-2 rounded-full bg-rose-600 px-2 py-0.5 text-[10px] font-bold uppercase text-white">
              Sold out
            </span>
          )}
        </div>
        <div className="p-3 pb-1">
          <p className="truncate text-sm font-bold text-slate-900 group-hover:text-teal dark:text-white">{product.name}</p>
          {businessName && <p className="truncate text-xs text-slate-500 dark:text-slate-400">{businessName}</p>}
        </div>
      </Link>
      <div className="flex items-center justify-between px-3 pb-3">
        <span className="text-sm font-extrabold text-teal">{product.price != null ? formatINR(product.price) : '—'}</span>
        <button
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
          className="rounded-full bg-teal px-3 py-1.5 text-xs font-bold text-white transition hover:bg-teal-deep active:scale-95 disabled:cursor-not-allowed disabled:bg-slate-300"
        >
          {out ? 'Sold out' : 'Add'}
        </button>
      </div>
    </article>
  );
}
