'use client';

import Link from 'next/link';
import { BadgeCheck, Clock3, MapPin, Star, Tag } from 'lucide-react';
import type { Business, CatalogItem, Offer } from '@/lib/types';
import { formatINR } from '@/lib/store';

export function SponsoredPill() {
  return (
    <span className="absolute left-2 top-2 rounded-full bg-slate-900/85 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide text-white">
      Sponsored
    </span>
  );
}

export function imageUrl(url?: string | null): string | undefined {
  if (!url) return undefined;
  const trimmed = url.trim();
  return trimmed === '' ? undefined : trimmed;
}

export function ItemCard({ item }: { item: CatalogItem }) {
  const href =
    item.type === 'doctor'
      ? `/doctors/${item.id}`
      : `/businesses/${item.business_id}${item.type === 'product' ? `?product=${item.id}` : ''}`;
  const img = imageUrl(item.image_url);
  return (
    <Link
      href={href}
      className="group overflow-hidden rounded-card border border-teal-100 bg-white shadow-sm transition duration-200 hover:-translate-y-1 hover:border-teal/40 hover:shadow-lg active:scale-[0.98] dark:border-slate-800 dark:bg-[#152232]"
    >
      <div className="relative h-32 bg-teal-50 dark:bg-slate-800">
        {img ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={img} alt={item.name} className="h-full w-full object-cover" loading="lazy" />
        ) : (
          <div className="flex h-full items-center justify-center text-3xl">🛍️</div>
        )}
        {item.sponsored && <SponsoredPill />}
        <span className="absolute bottom-2 left-2 rounded-full bg-white/90 px-2 py-0.5 text-[10px] font-bold uppercase text-teal-deep">
          {item.type === 'doctor' ? 'Doctor' : item.type === 'service' ? 'Service' : item.type === 'product' ? 'Product' : 'Business'}
        </span>
      </div>
      <div className="p-3">
        <p className="truncate text-sm font-bold text-slate-900 dark:text-white group-hover:text-teal">{item.name}</p>
        <p className="mt-0.5 truncate text-xs text-slate-500 dark:text-slate-400">
          {[item.business_name, item.business_locality || item.city].filter(Boolean).join(' · ')}
        </p>
        {item.price != null && (
          <p className="mt-1.5 text-sm font-extrabold text-teal">{formatINR(item.price)}</p>
        )}
      </div>
    </Link>
  );
}

export function BusinessCard({ business }: { business: Business }) {
  const img = imageUrl(business.cover_photo_url);
  return (
    <Link
      href={`/businesses/${business.id}`}
      className="group overflow-hidden rounded-card border border-teal-100 bg-white shadow-sm transition duration-200 hover:-translate-y-1 hover:border-teal/40 hover:shadow-lg active:scale-[0.99] dark:border-slate-800 dark:bg-[#152232]"
    >
      <div className="relative h-36 bg-teal-50 dark:bg-slate-800">
        {img ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={img} alt={business.name} className="h-full w-full object-cover" loading="lazy" />
        ) : (
          <div className="flex h-full items-center justify-center text-3xl">🏪</div>
        )}
        <span
          className={`absolute right-2 top-2 inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-bold text-white ${
            business.is_open_now ? 'bg-emerald-600' : 'bg-slate-500'
          }`}
        >
          <Clock3 size={11} /> {business.is_open_now ? 'Open now' : 'Closed'}
        </span>
      </div>
      <div className="p-3">
        <p className="truncate text-sm font-bold text-slate-900 dark:text-white group-hover:text-teal">{business.name}</p>
        <p className="mt-0.5 flex items-center gap-1 text-xs text-slate-500 dark:text-slate-400">
          <MapPin size={12} className="shrink-0" />
          <span className="truncate">
            {[business.locality, business.city].filter(Boolean).join(', ')}
            {business.category_name ? ` · ${business.category_name}` : ''}
          </span>
        </p>
        <div className="mt-2 flex items-center gap-3 text-xs">
          {business.rating != null && (
            <span className="inline-flex items-center gap-1 font-semibold text-slate-700 dark:text-slate-200">
              <Star size={12} className="fill-amber-400 text-amber-400" /> {business.rating.toFixed(1)}
              {business.review_count != null ? ` (${business.review_count})` : ''}
            </span>
          )}
          {business.verification_status === 'verified' && (
            <span className="inline-flex items-center gap-1 font-semibold text-teal">
              <BadgeCheck size={12} /> Verified
            </span>
          )}
          {business.delivery_enabled && <span className="font-semibold text-slate-500 dark:text-slate-400">Delivery</span>}
        </div>
      </div>
    </Link>
  );
}

export function OfferCard({ offer }: { offer: Offer }) {
  return (
    <Link
      href={`/businesses/${offer.business_id}`}
      className="group flex items-center gap-3 rounded-card border border-amber-200 bg-gradient-to-br from-amber-50 to-white p-3 shadow-sm transition duration-200 hover:-translate-y-0.5 hover:shadow-md active:scale-[0.98] dark:border-amber-900/50 dark:from-[#2A2110] dark:to-[#152232]"
    >
      <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-amber-400 text-slate-900">
        <Tag size={20} />
      </span>
      <span className="min-w-0">
        <span className="block truncate text-sm font-bold text-slate-900 dark:text-white group-hover:text-teal">
          {offer.title}
        </span>
        <span className="block truncate text-xs text-slate-600 dark:text-slate-300">
          {offer.business_name}
          {offer.discount_percent ? ` · ${offer.discount_percent}% OFF` : ''}
        </span>
        <span className="block text-[11px] font-semibold text-teal">
          Ends {new Date(offer.ends_at).toLocaleDateString('en-IN', { day: 'numeric', month: 'short' })}
        </span>
      </span>
    </Link>
  );
}

export function SectionHeading({
  title,
  subtitle,
  href,
}: {
  title: string;
  subtitle?: string;
  href?: string;
}) {
  return (
    <div className="mb-3 flex items-end justify-between gap-3">
      <div>
        <h2 className="text-lg font-extrabold text-slate-900 dark:text-white">{title}</h2>
        {subtitle && <p className="text-xs text-slate-500 dark:text-slate-400">{subtitle}</p>}
      </div>
      {href && (
        <Link href={href} className="shrink-0 text-sm font-bold text-teal hover:underline">
          See all →
        </Link>
      )}
    </div>
  );
}

export function Rail({ children, labelledBy }: { children: React.ReactNode; labelledBy?: string }) {
  // Phase 9A.4b: inventory grids, not horizontal sliders — everything is
  // visible at a glance like premium e-commerce (2 cols mobile → 5 desktop).
  return (
    <div
      aria-labelledby={labelledBy}
      className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5"
    >
      {children}
    </div>
  );
}
