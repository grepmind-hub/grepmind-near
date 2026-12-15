'use client';

import { Suspense, useEffect, useState } from 'react';
import Link from 'next/link';
import Image from 'next/image';
import { useParams, useRouter, useSearchParams } from 'next/navigation';
import { BadgeCheck, Bookmark, Clock3, MapPin, Phone, Star, Store } from 'lucide-react';
import { api, envelopeData, getAccessToken } from '@/lib/api';
import { fetchBusinessDetail } from '@/lib/data';
import type { BusinessDetail, Product, Service } from '@/lib/types';
import { formatINR, useAppUI, useCart } from '@/lib/store';
import { imageUrl } from '@/components/cards';

type BusinessReview = {
  id: string;
  rating: number;
  comment?: string;
  reviewer_name?: string;
  created_at: string;
};

export default function BusinessPage() {
  return (
    <Suspense fallback={<BusinessFallback />}>
      <BusinessInner />
    </Suspense>
  );
}

function BusinessFallback() {
  return (
    <div className="mx-auto max-w-6xl space-y-4 px-4 py-8" aria-label="Loading">
      <div className="h-56 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
      <div className="h-8 w-1/3 animate-pulse rounded bg-teal-50 dark:bg-slate-800" />
    </div>
  );
}

function BusinessInner() {
  const params = useParams<{ id: string }>();
  const router = useRouter();
  const search = useSearchParams();
  const highlightProduct = search.get('product') ?? '';
  const cart = useCart();
  const { toast } = useAppUI();
  const [business, setBusiness] = useState<BusinessDetail | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [saved, setSaved] = useState(false);
  const [reviews, setReviews] = useState<BusinessReview[]>([]);
  const [tab, setTab] = useState<'about' | 'products' | 'services' | 'offers' | 'reviews'>(
    highlightProduct ? 'products' : 'about',
  );

  useEffect(() => {
    if (!getAccessToken()) {
      router.replace('/login');
      return;
    }
    let cancelled = false;
    (async () => {
      try {
        const detail = await fetchBusinessDetail(params.id);
        if (!cancelled) setBusiness(detail);
        if (getAccessToken()) {
          try {
            const revRes = await api.get(`/businesses/${params.id}/reviews`);
            const rows = envelopeData<BusinessReview[]>(revRes as never);
            if (!cancelled && Array.isArray(rows)) setReviews(rows);
          } catch {
            // optional
          }
          try {
            const savedRes = await api.get('/customer/saved');
            const sg = envelopeData<{ businesses?: { id: string }[] }>(savedRes as never);
            if (!cancelled && sg?.businesses?.some((b) => b.id === params.id)) {
              setSaved(true);
            }
          } catch {
            // optional
          }
        }
      } catch {
        if (!cancelled) setError('Could not load this business page.');
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [params.id, router]);

  async function toggleSave() {
    if (!business) return;
    if (!getAccessToken()) {
      toast('Please sign in to save places to your list.', 'info');
      router.push('/login');
      return;
    }
    try {
      if (saved) {
        await api.delete(`/customer/saved/business/${business.id}`);
        setSaved(false);
        toast('Removed from saved places', 'info');
      } else {
        await api.post('/customer/saved', { entity_type: 'business', entity_id: business.id });
        setSaved(true);
        toast(`${business.name} saved!`, 'success');
      }
    } catch {
      toast('Could not update saved state.', 'error');
    }
  }

  if (loading) {
    return (
      <div className="mx-auto max-w-6xl space-y-4 px-4 py-8" aria-label="Loading">
        <div className="h-56 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
        <div className="h-8 w-1/3 animate-pulse rounded bg-teal-50 dark:bg-slate-800" />
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="h-44 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
          ))}
        </div>
      </div>
    );
  }

  if (error || !business) {
    return (
      <div className="mx-auto max-w-3xl px-4 py-16 text-center">
        <p className="font-bold text-slate-800 dark:text-white">{error || 'Business not found.'}</p>
      </div>
    );
  }

  const cover = imageUrl(business.cover_photo_url);
  const products = business.products ?? [];
  const services = business.services ?? [];
  const offers = business.offers ?? [];

  return (
    <div className="mx-auto max-w-6xl px-4 pb-16">
      <div className="relative mt-4 h-56 overflow-hidden rounded-3xl bg-gradient-to-br from-teal-ocean to-teal-deep shadow-xl sm:h-72 dark:bg-slate-800">
        {cover ? (
          <Image src={cover} alt={business.name} fill priority sizes="100vw" className="object-cover" />
        ) : (
          <div className="flex h-full items-center justify-center text-white/40">
            <Store size={56} />
          </div>
        )}
        <div className="absolute inset-0 bg-gradient-to-t from-black/70 via-black/25 to-transparent" />
        <button
          type="button"
          onClick={() => void toggleSave()}
          aria-label={saved ? 'Remove from saved' : 'Save business'}
          className={`absolute right-4 top-4 inline-flex items-center gap-1.5 rounded-full px-3.5 py-2 text-xs font-bold shadow-md backdrop-blur-md transition ${
            saved
              ? 'bg-teal text-white'
              : 'border border-white/30 bg-white/90 text-slate-900 hover:bg-white'
          }`}
        >
          <Bookmark size={14} className={saved ? 'fill-current' : ''} />
          <span>{saved ? 'Saved' : 'Save'}</span>
        </button>
        <div className="absolute bottom-5 left-5 right-5 text-white">
          <h1 className="text-2xl font-extrabold sm:text-3xl">{business.name}</h1>
          <p className="mt-1 flex flex-wrap items-center gap-3 text-sm">
            <span className="inline-flex items-center gap-1">
              <MapPin size={14} /> {[business.locality, business.city].filter(Boolean).join(', ')}
            </span>
            <span className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-bold ${business.is_open_now ? 'bg-emerald-600' : 'bg-slate-600'}`}>
              <Clock3 size={12} /> {business.is_open_now ? 'Open now' : 'Closed'}
            </span>
            {business.verification_status === 'verified' && (
              <span className="inline-flex items-center gap-1 rounded-full bg-white/20 px-2 py-0.5 text-xs font-bold">
                <BadgeCheck size={12} /> Verified
              </span>
            )}
            {business.rating != null && (
              <span className="inline-flex items-center gap-1 text-xs font-bold">
                <Star size={12} className="fill-amber-400 text-amber-400" /> {business.rating.toFixed(1)}
                {business.review_count != null ? ` (${business.review_count})` : ''}
              </span>
            )}
          </p>
        </div>
      </div>

      <div className="mt-4 flex flex-wrap items-center gap-2 text-sm text-slate-600 dark:text-slate-300">
        <span className="rounded-full bg-teal-50 px-3 py-1 font-semibold text-teal-deep dark:bg-[#12323B] dark:text-teal-100">
          {business.category_name || business.category_slug}
        </span>
        {business.delivery_enabled && (
          <span className="rounded-full bg-teal-50 px-3 py-1 font-semibold text-teal-deep dark:bg-[#12323B] dark:text-teal-100">
            Delivery in ~{business.delivery_time_mins} mins
          </span>
        )}
        {business.phone_e164 && (
          <a href={`tel:${business.phone_e164}`} className="inline-flex items-center gap-1 rounded-full bg-teal-50 px-3 py-1 font-semibold text-teal-deep dark:bg-[#12323B] dark:text-teal-100">
            <Phone size={13} /> Call
          </a>
        )}
        <span className="ml-auto flex items-center gap-2">
          <span className="text-slate-500">Address:</span>
          <span className="max-w-md truncate">{business.address_text}</span>
        </span>
      </div>

      <div className="mt-6 flex gap-2 overflow-x-auto" role="tablist" aria-label="Business sections">
        {(
          [
            ['about', 'About'],
            ['products', `Products${products.length ? ` (${products.length})` : ''}`],
            ['services', `Services${services.length ? ` (${services.length})` : ''}`],
            ['offers', `Offers${offers.length ? ` (${offers.length})` : ''}`],
            ['reviews', `Reviews${reviews.length ? ` (${reviews.length})` : ''}`],
          ] as const
        ).map(([id, label]) => (
          <button
            key={id}
            role="tab"
            aria-selected={tab === id}
            onClick={() => setTab(id)}
            className={`shrink-0 rounded-full px-4 py-2 text-sm font-bold transition ${
              tab === id
                ? 'metallic-btn text-white'
                : 'border border-teal-100 bg-white text-teal-deep hover:border-teal/40 dark:border-slate-700 dark:bg-[#112031] dark:text-teal-100'
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      <section className="mt-6">
        {tab === 'about' && (
          <div className="rounded-card border border-teal-100 bg-white p-5 dark:border-slate-800 dark:bg-[#152232]">
            <h2 className="font-extrabold text-slate-900 dark:text-white">About</h2>
            <p className="mt-2 whitespace-pre-line text-sm leading-relaxed text-slate-600 dark:text-slate-300">
              {business.description?.trim() ||
                `${business.name} is a verified local business serving ${business.locality ?? business.city ?? 'the area'}. Browse products and services, check current offers, or call the store directly.`}
            </p>
            {business.business_hours && business.business_hours.length > 0 && (
              <div className="mt-4">
                <h3 className="text-sm font-bold text-slate-800 dark:text-slate-100">Opening hours</h3>
                <ul className="mt-2 space-y-1 text-sm text-slate-600 dark:text-slate-300">
                  {business.business_hours.map((h) => (
                    <li key={h.weekday} className="flex justify-between border-b border-slate-50 py-1 dark:border-slate-800">
                      <span>{['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'][h.weekday]}</span>
                      <span className="font-semibold">
                        {h.is_closed ? 'Closed' : `${h.opens_at ?? ''} – ${h.closes_at ?? ''}`}
                      </span>
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        )}

        {tab === 'products' && (
          <div>
            {products.length === 0 ? (
              <EmptyNote text="No products listed right now." />
            ) : (
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
                {products.map((p) => (
                  <ProductCard key={p.id} product={p} business={business} highlighted={p.id === highlightProduct} />
                ))}
              </div>
            )}
          </div>
        )}

        {tab === 'services' && (
          <div>
            {services.length === 0 ? (
              <EmptyNote text="No services listed right now." />
            ) : (
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                {services.map((s) => (
                  <ServiceCard key={s.id} service={s} />
                ))}
              </div>
            )}
          </div>
        )}

        {tab === 'offers' && (
          <div>
            {offers.length === 0 ? (
              <EmptyNote text="No live offers right now." />
            ) : (
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                {offers.map((o) => (
                  <div
                    key={o.id}
                    className="rounded-card border border-amber-200 bg-amber-50 p-4 dark:border-amber-900/50 dark:bg-[#2A2110]"
                  >
                    <p className="font-extrabold text-slate-900 dark:text-white">{o.title}</p>
                    {o.description && <p className="mt-1 text-sm text-slate-600 dark:text-slate-300">{o.description}</p>}
                    <p className="mt-2 text-xs font-bold text-teal">
                      {o.discount_percent ? `${o.discount_percent}% OFF · ` : ''}
                      Ends {new Date(o.ends_at).toLocaleDateString('en-IN', { day: 'numeric', month: 'short' })}
                    </p>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}

        {tab === 'reviews' && (
          <div>
            {reviews.length === 0 ? (
              <EmptyNote text="No customer reviews yet. Completed orders and service bookings can leave verified reviews." />
            ) : (
              <div className="space-y-3">
                {reviews.map((r) => (
                  <article
                    key={r.id}
                    className="rounded-2xl border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#112031]"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-sm font-bold text-slate-900 dark:text-white">
                        {r.reviewer_name || 'Verified Customer'}
                      </span>
                      <span className="inline-flex items-center gap-1 rounded-full bg-amber-50 px-2.5 py-0.5 text-xs font-bold text-amber-700 dark:bg-amber-950/50 dark:text-amber-300">
                        <Star size={12} className="fill-amber-400 text-amber-400" /> {r.rating.toFixed(1)}
                      </span>
                    </div>
                    {r.comment && (
                      <p className="mt-1.5 text-sm text-slate-600 dark:text-slate-300">{r.comment}</p>
                    )}
                    <p className="mt-1 text-[11px] text-slate-400">
                      {new Date(r.created_at).toLocaleDateString('en-IN', { dateStyle: 'medium' })}
                    </p>
                  </article>
                ))}
              </div>
            )}
          </div>
        )}
      </section>
    </div>
  );

  function ProductCard({ product, business: biz, highlighted }: { product: Product; business: BusinessDetail; highlighted?: boolean }) {
    const img = imageUrl(product.image_url) ?? imageUrl(biz.cover_photo_url);
    const out = product.stock_status === 'out_of_stock';
    return (
      <article
        className={`overflow-hidden rounded-card border bg-white shadow-sm dark:bg-[#152232] ${
          highlighted ? 'border-teal ring-2 ring-teal/40' : 'border-teal-100 dark:border-slate-800'
        }`}
      >
        <div className="relative h-32 bg-teal-50 dark:bg-slate-800">
          {img ? (
            <Image src={img} alt={product.name} fill sizes="(max-width: 768px) 50vw, 320px" className="object-cover" />
          ) : (
            <div className="flex h-full items-center justify-center text-3xl">🛍️</div>
          )}
        </div>
        <div className="p-3">
          <p className="truncate text-sm font-bold text-slate-900 dark:text-white">{product.name}</p>
          {product.description && <p className="mt-0.5 line-clamp-2 text-xs text-slate-500 dark:text-slate-400">{product.description}</p>}
          <div className="mt-2 flex items-center justify-between">
            <span className="text-sm font-extrabold text-teal">{product.price != null ? formatINR(product.price) : '—'}</span>
            <button
              disabled={out || product.price == null}
              onClick={() =>
                cart.add({
                  productId: product.id,
                  productName: product.name,
                  businessId: biz.id,
                  businessName: biz.name,
                  unitPrice: product.price ?? 0,
                  imageUrl: img,
                })
              }
              className="rounded-full bg-teal px-3 py-1.5 text-xs font-bold text-white hover:bg-teal-deep disabled:cursor-not-allowed disabled:bg-slate-300"
            >
              {out ? 'Sold out' : 'Add'}
            </button>
          </div>
        </div>
      </article>
    );
  }

  function ServiceCard({ service }: { service: Service }) {
    const price = service.indicative_price_min != null
      ? service.indicative_price_max != null && service.indicative_price_max !== service.indicative_price_min
        ? `${formatINR(service.indicative_price_min)}–${formatINR(service.indicative_price_max)}`
        : formatINR(service.indicative_price_min)
      : null;
    const businessId = business?.id ?? '';
    return (
      <article className="rounded-card border border-teal-100 bg-white p-4 dark:border-slate-800 dark:bg-[#152232]">
        <p className="font-bold text-slate-900 dark:text-white">{service.name}</p>
        {service.description && <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">{service.description}</p>}
        <div className="mt-3 flex items-center justify-between">
          <span className="text-sm font-extrabold text-teal">{price ?? 'Price on request'}</span>
          <Link
            href={`/businesses/${businessId}/book?service=${service.id}`}
            className="rounded-full bg-teal px-3.5 py-1.5 text-xs font-bold text-white hover:bg-teal-deep"
          >
            Book service
          </Link>
        </div>
      </article>
    );
  }
}

function EmptyNote({ text }: { text: string }) {
  return (
    <p className="rounded-card border border-dashed border-teal-200 bg-white p-6 text-center text-sm text-slate-500 dark:border-slate-700 dark:bg-[#152232] dark:text-slate-400">
      {text}
    </p>
  );
}
