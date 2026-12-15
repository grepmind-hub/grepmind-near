'use client';

import { useRef, useState } from 'react';
import Link from 'next/link';
import Image from 'next/image';
import { ArrowRight, BadgeCheck, ChevronLeft, ChevronRight, Clock3, MapPin, ShoppingBag, Star, Stethoscope, Store, Tag, Wrench } from 'lucide-react';
import type { Business, CatalogItem, Offer } from '@/lib/types';
import { formatINR } from '@/lib/store';

export function SponsoredPill() {
  return (
    <span className="absolute left-2.5 top-2.5 rounded-full bg-slate-900/80 px-2.5 py-0.5 text-[10px] font-bold uppercase tracking-wider text-white backdrop-blur-md">
      Sponsored
    </span>
  );
}

export function imageUrl(url?: string | null): string | undefined {
  if (!url) return undefined;
  const trimmed = url.trim();
  if (trimmed === '') return undefined;
  if (trimmed.startsWith('https://api.abashyaka.com/api/v1/')) {
    return trimmed.replace('https://api.abashyaka.com', '');
  }
  if (trimmed.startsWith('http://api:8080/api/v1/')) {
    return trimmed.replace('http://api:8080', '');
  }
  return trimmed;
}

export function SafeCardImage({
  src,
  alt,
  kind = 'business',
  sizes = '(max-width: 768px) 50vw, 320px',
  className = 'object-cover transition-transform duration-500 ease-out group-hover:scale-105',
}: {
  src?: string;
  alt: string;
  kind?: 'business' | 'product' | 'service' | 'doctor';
  sizes?: string;
  className?: string;
}) {
  const [failed, setFailed] = useState(false);

  if (!src || failed) {
    const Icon =
      kind === 'doctor'
        ? Stethoscope
        : kind === 'service'
          ? Wrench
          : kind === 'product'
            ? ShoppingBag
            : Store;
    return (
      <div className="flex h-full w-full flex-col items-center justify-center gap-1.5 bg-gradient-to-br from-teal-500/10 via-teal-50 to-emerald-500/10 text-teal/65 dark:from-teal-900/30 dark:via-[#122233] dark:to-emerald-900/20 dark:text-teal-300/60">
        <Icon size={32} strokeWidth={1.75} />
      </div>
    );
  }

  return (
    <Image
      src={src}
      alt={alt}
      fill
      unoptimized
      sizes={sizes}
      onError={() => setFailed(true)}
      className={className}
    />
  );
}

export function ItemCard({ item }: { item: CatalogItem }) {
  const href =
    item.type === 'doctor'
      ? `/doctors/${item.id}`
      : `/businesses/${item.business_id}${item.type === 'product' ? `?product=${item.id}` : ''}`;
  const img = imageUrl(item.image_url);
  const fallbackKind =
    item.type === 'doctor'
      ? 'doctor'
      : item.type === 'service'
        ? 'service'
        : item.type === 'product'
          ? 'product'
          : 'business';
  return (
    <Link
      href={href}
      className="card-lift group overflow-hidden rounded-2xl border border-teal-100/80 bg-white dark:border-slate-800 dark:bg-[#112031]"
    >
      <div className="relative aspect-[16/10] w-full overflow-hidden bg-gradient-to-br from-teal-50 to-emerald-50 dark:from-slate-800 dark:to-slate-900">
        <SafeCardImage src={img} alt={item.name} kind={fallbackKind} />
        <div className="pointer-events-none absolute inset-x-0 bottom-0 h-12 bg-gradient-to-t from-black/25 to-transparent" />
        {item.sponsored && <SponsoredPill />}
        <span className="absolute bottom-2.5 left-2.5 rounded-full border border-white/40 bg-white/90 px-2.5 py-0.5 text-[10px] font-extrabold uppercase tracking-wide text-teal-deep backdrop-blur-md dark:border-slate-700 dark:bg-[#0B1623]/90 dark:text-teal-200">
          {item.type === 'doctor'
            ? 'Doctor'
            : item.type === 'service'
              ? 'Service'
              : item.type === 'product'
                ? 'Product'
                : 'Business'}
        </span>
      </div>
      <div className="p-3.5">
        <p className="truncate text-[15px] font-bold text-ink transition-colors group-hover:text-teal dark:text-white">
          {item.name}
        </p>
        <p className="mt-0.5 truncate text-xs text-muted dark:text-slate-300">
          {[item.business_name, item.business_locality || item.city].filter(Boolean).join(' · ')}
        </p>
        {item.price != null && (
          <p className="mt-2 text-sm font-extrabold text-teal dark:text-teal-300">{formatINR(item.price)}</p>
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
      className="card-lift group overflow-hidden rounded-2xl border border-teal-100/80 bg-white dark:border-slate-800 dark:bg-[#112031]"
    >
      <div className="relative aspect-[16/10] w-full overflow-hidden bg-gradient-to-br from-teal-50 to-cyan-50 dark:from-slate-800 dark:to-slate-900">
        <SafeCardImage src={img} alt={business.name} kind="business" />
        <div className="pointer-events-none absolute inset-x-0 bottom-0 h-14 bg-gradient-to-t from-black/35 to-transparent" />
        <span
          className={`absolute right-2.5 top-2.5 inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-bold text-white backdrop-blur-md ${
            business.is_open_now ? 'bg-emerald-600/90' : 'bg-slate-600/85'
          }`}
        >
          <Clock3 size={11} /> {business.is_open_now ? 'Open now' : 'Closed'}
        </span>
      </div>
      <div className="p-3.5">
        <p className="truncate text-sm font-bold text-slate-900 transition-colors group-hover:text-teal dark:text-white">
          {business.name}
        </p>
        <p className="mt-0.5 flex items-center gap-1 text-xs text-slate-500 dark:text-slate-400">
          <MapPin size={12} className="shrink-0 text-teal" />
          <span className="truncate">
            {[business.locality, business.city].filter(Boolean).join(', ')}
            {business.category_name ? ` · ${business.category_name}` : ''}
          </span>
        </p>
        <div className="mt-2.5 flex flex-wrap items-center gap-2.5 text-xs">
          {business.rating != null && (
            <span className="inline-flex items-center gap-1 rounded-full bg-amber-50 px-2 py-0.5 font-bold text-amber-700 dark:bg-amber-950/50 dark:text-amber-300">
              <Star size={11} className="fill-amber-400 text-amber-400" /> {business.rating.toFixed(1)}
              {business.review_count != null ? ` (${business.review_count})` : ''}
            </span>
          )}
          {business.verification_status === 'verified' && (
            <span className="inline-flex items-center gap-1 font-bold text-teal dark:text-teal-300">
              <BadgeCheck size={13} /> Verified
            </span>
          )}
          {business.delivery_enabled && (
            <span className="font-semibold text-slate-500 dark:text-slate-400">Delivery</span>
          )}
        </div>
      </div>
    </Link>
  );
}

export function OfferCard({ offer }: { offer: Offer }) {
  return (
    <Link
      href={`/businesses/${offer.business_id}`}
      className="card-lift group flex items-center gap-3.5 rounded-2xl border border-amber-200/80 bg-gradient-to-br from-amber-50 via-white to-amber-50/40 p-3.5 dark:border-amber-800/40 dark:from-[#261E10] dark:to-[#112031]"
    >
      <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-amber-400 to-orange-400 text-slate-950 shadow-sm transition-transform duration-300 group-hover:scale-105">
        <Tag size={20} />
      </span>
      <span className="min-w-0">
        <span className="block truncate text-sm font-extrabold text-slate-900 group-hover:text-teal dark:text-white">
          {offer.title}
        </span>
        <span className="block truncate text-xs text-slate-600 dark:text-slate-300">
          {offer.business_name}
          {offer.discount_percent ? ` · ${offer.discount_percent}% OFF` : ''}
        </span>
        <span className="mt-0.5 block text-[11px] font-bold text-teal dark:text-teal-300">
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
    <div className="mb-4 flex items-end justify-between gap-3">
      <div className="flex items-start gap-2.5">
        <span className="mt-1 h-5 w-1 rounded-full bg-gradient-to-b from-teal to-teal-deep" />
        <div>
          <h2 className="text-lg font-extrabold tracking-tight text-slate-900 dark:text-white sm:text-xl">
            {title}
          </h2>
          {subtitle && <p className="text-xs text-slate-500 dark:text-slate-400">{subtitle}</p>}
        </div>
      </div>
      {href && (
        <Link
          href={href}
          className="inline-flex shrink-0 items-center gap-1 rounded-full border border-teal-100 bg-white px-3 py-1 text-xs font-bold text-teal-deep transition hover:border-teal/40 hover:bg-teal-50 dark:border-slate-700 dark:bg-[#112031] dark:text-teal-200"
        >
          See all <ArrowRight size={13} />
        </Link>
      )}
    </div>
  );
}

export function Rail({ children, labelledBy }: { children: React.ReactNode; labelledBy?: string }) {
  const trackRef = useRef<HTMLDivElement>(null);
  const scrollBy = (dir: 1 | -1) =>
    trackRef.current?.scrollBy({ left: dir * 340, behavior: 'smooth' });

  return (
    <div className="group/rail relative">
      <button
        type="button"
        aria-label="Scroll left"
        onClick={() => scrollBy(-1)}
        className="absolute -left-3 top-1/2 z-10 hidden h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full border border-teal-100/80 bg-white/90 text-teal-deep shadow-lg backdrop-blur-md transition hover:scale-105 hover:bg-white sm:flex sm:opacity-0 sm:group-hover/rail:opacity-100 dark:border-slate-700 dark:bg-[#0F1E2E]/90 dark:text-teal-200"
      >
        <ChevronLeft size={18} />
      </button>
      <div
        ref={trackRef}
        aria-labelledby={labelledBy}
        className="no-scrollbar -mx-1 flex snap-x snap-mandatory gap-4 overflow-x-auto px-1 py-1 [&>*]:w-[46vw] [&>*]:max-w-[260px] [&>*]:shrink-0 [&>*]:snap-start sm:[&>*]:w-[235px] lg:[&>*]:w-[252px]"
      >
        {children}
      </div>
      <button
        type="button"
        aria-label="Scroll right"
        onClick={() => scrollBy(1)}
        className="absolute -right-3 top-1/2 z-10 hidden h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full border border-teal-100/80 bg-white/90 text-teal-deep shadow-lg backdrop-blur-md transition hover:scale-105 hover:bg-white sm:flex sm:opacity-0 sm:group-hover/rail:opacity-100 dark:border-slate-700 dark:bg-[#0F1E2E]/90 dark:text-teal-200"
      >
        <ChevronRight size={18} />
      </button>
    </div>
  );
}
