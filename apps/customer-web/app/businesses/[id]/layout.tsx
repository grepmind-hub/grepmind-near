import type { Metadata } from 'next';
import type { ReactNode } from 'react';

const SITE = process.env.NEXT_PUBLIC_SITE_URL || 'https://abashyaka.com';
const API_BASE = process.env.API_PROXY_TARGET || 'http://api:8080/api/v1';

type BizMeta = {
  id: string;
  name?: string;
  description?: string;
  category_name?: string;
  locality?: string;
  city?: string;
  address_text?: string;
  cover_photo_url?: string;
};

async function fetchBusinessMeta(id: string): Promise<BizMeta | null> {
  try {
    const res = await fetch(`${API_BASE}/businesses/${encodeURIComponent(id)}`, {
      next: { revalidate: 300 },
    });
    if (!res.ok) return null;
    const json = (await res.json()) as { data?: BizMeta };
    return json?.data ?? null;
  } catch {
    return null;
  }
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  const biz = await fetchBusinessMeta(id);
  const title = biz?.name
    ? `${biz.name}${biz.locality ? ` · ${biz.locality}` : ''} | Abashyaka`
    : 'Local Business | Abashyaka';
  const description =
    biz?.description?.trim() ||
    [biz?.category_name, biz?.locality, biz?.city].filter(Boolean).join(' · ') ||
    'Discover verified local shops, products and services on Abashyaka.';
  const canonical = `${SITE}/customer/businesses/${id}`;
  const ogImage = biz?.cover_photo_url?.trim() || `${SITE}/customer/abashyaka_logo.png`;

  return {
    title,
    description,
    alternates: { canonical },
    openGraph: {
      title,
      description,
      url: canonical,
      type: 'website',
      images: [{ url: ogImage }],
    },
  };
}

export default async function BusinessLayout({
  children,
  params,
}: {
  children: ReactNode;
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const biz = await fetchBusinessMeta(id);
  const jsonLd = biz?.name
    ? {
        '@context': 'https://schema.org',
        '@type': 'LocalBusiness',
        name: biz.name,
        description: biz.description || biz.category_name,
        address: biz.address_text || [biz.locality, biz.city, 'Odisha'].filter(Boolean).join(', '),
        url: `${SITE}/customer/businesses/${id}`,
      }
    : null;

  return (
    <>
      {jsonLd && (
        <script
          type="application/ld+json"
          dangerouslySetInnerHTML={{ __html: JSON.stringify(jsonLd) }}
        />
      )}
      {children}
    </>
  );
}
