'use client';

import { useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import Image from 'next/image';
import { ChevronLeft, ChevronRight } from 'lucide-react';
import type { HomeSlide } from '@/lib/types';

export const AUTOPLAY_MS = 4500;

function slideHref(slide: HomeSlide): string {
  switch (slide.target_kind) {
    case 'category':
      return `/search?category=${encodeURIComponent(slide.target_id)}`;
    case 'doctors':
      return '/search?category=doctors';
    case 'product':
      return slide.grocery_product
        ? `/search?q=${encodeURIComponent(slide.target_id)}`
        : slide.business_id
          ? `/businesses/${slide.business_id}?product=${slide.target_id}`
          : '/search';
    case 'merchant':
    case 'offer':
      return slide.business_id ? `/businesses/${slide.business_id}` : '/search';
    default:
      return '/search';
  }
}

/**
 * Phase 9A.3 banner carousel over the admin-published home slides
 * (GET /app-ui/home): autoplay with pause-on-hover/focus, dots, arrows,
 * touch swipe. Honors prefers-reduced-motion (no autoplay).
 */
export default function BannerCarousel({ slides }: { slides: HomeSlide[] }) {
  const [index, setIndex] = useState(0);
  const [paused, setPaused] = useState(false);
  const touchX = useRef<number | null>(null);
  const count = slides.length;

  useEffect(() => {
    if (count <= 1 || paused) return;
    if (typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
    const t = setInterval(() => setIndex((i) => (i + 1) % count), AUTOPLAY_MS);
    return () => clearInterval(t);
  }, [count, paused]);

  if (count === 0) return null;

  const active = index % count;

  const go = (dir: 1 | -1) => setIndex((i) => (i + dir + count) % count);

  return (
    <section
      aria-label="Featured banners"
      className="group relative mb-8"
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      onFocus={() => setPaused(true)}
      onBlur={() => setPaused(false)}
      onTouchStart={(e) => {
        touchX.current = e.touches[0].clientX;
      }}
      onTouchEnd={(e) => {
        if (touchX.current == null) return;
        const dx = e.changedTouches[0].clientX - touchX.current;
        if (Math.abs(dx) > 40) go(dx < 0 ? 1 : -1);
        touchX.current = null;
      }}
    >
      <div className="relative overflow-hidden rounded-3xl shadow-md">
        <div
          className="flex transition-transform duration-700 ease-out motion-reduce:transition-none"
          style={{ transform: `translateX(-${active * 100}%)` }}
        >
          {slides.map((slide) => {
            const img = slide.image_url?.trim();
            return (
              <Link
                key={slide.id}
                href={slideHref(slide)}
                className="relative block aspect-[16/7] max-h-[420px] w-full shrink-0 overflow-hidden sm:aspect-[21/8]"
                aria-label={slide.alt || 'Featured banner'}
              >
                {img ? (
                  <Image
                    src={img}
                    alt={slide.alt || ''}
                    fill
                    unoptimized
                    sizes="100vw"
                    className="object-cover object-center"
                    priority={slides[0].id === slide.id}
                  />
                ) : (
                  <span className="flex h-full w-full items-center justify-center bg-gradient-to-br from-teal-ocean to-primary text-white">
                    <span className="px-6 text-center text-xl font-extrabold">{slide.alt || 'Abashyaka'}</span>
                  </span>
                )}
                {slide.sponsored && (
                  <span className="absolute left-3 top-3 rounded-full bg-slate-900/85 px-2.5 py-1 text-[10px] font-bold uppercase tracking-wide text-white">
                    Sponsored
                  </span>
                )}
              </Link>
            );
          })}
        </div>

        {count > 1 && (
          <>
            <button
              aria-label="Previous banner"
              onClick={() => go(-1)}
              className="absolute left-3 top-1/2 -translate-y-1/2 rounded-full bg-white/85 p-2 text-teal-deep shadow opacity-0 transition hover:bg-white group-hover:opacity-100 focus:opacity-100"
            >
              <ChevronLeft size={18} />
            </button>
            <button
              aria-label="Next banner"
              onClick={() => go(1)}
              className="absolute right-3 top-1/2 -translate-y-1/2 rounded-full bg-white/85 p-2 text-teal-deep shadow opacity-0 transition hover:bg-white group-hover:opacity-100 focus:opacity-100"
            >
              <ChevronRight size={18} />
            </button>
            <div className="absolute bottom-3 left-1/2 flex -translate-x-1/2 gap-1.5">
              {slides.map((s, i) => (
                <button
                  key={s.id}
                  aria-label={`Go to banner ${i + 1}`}
                  aria-current={i === active}
                  onClick={() => setIndex(i)}
                  className={`h-2 rounded-full transition-all duration-300 ${
                    i === active ? 'w-6 bg-white' : 'w-2 bg-white/50 hover:bg-white/80'
                  }`}
                />
              ))}
            </div>
          </>
        )}
      </div>
    </section>
  );
}
