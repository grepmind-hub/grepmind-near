import type { MetadataRoute } from 'next';
import { ALL_CURATED } from '@/lib/categories';

const SITE = process.env.NEXT_PUBLIC_SITE_URL || 'https://abashyaka.com';

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const now = new Date();
  const entries: MetadataRoute.Sitemap = [
    { url: `${SITE}/customer/`, lastModified: now, changeFrequency: 'daily', priority: 1 },
    { url: `${SITE}/customer/search`, lastModified: now, changeFrequency: 'daily', priority: 0.8 },
    { url: `${SITE}/customer/transport`, lastModified: now, changeFrequency: 'daily', priority: 0.8 },
    ...ALL_CURATED.map((c) => ({
      url: `${SITE}/customer/categories/${c.slug}`,
      lastModified: now,
      changeFrequency: 'daily' as const,
      priority: 0.7,
    })),
  ];
  try {
    const apiBase = process.env.API_PROXY_TARGET || 'http://api:8080/api/v1';
    const res = await fetch(`${apiBase}/businesses?limit=100`, { next: { revalidate: 3600 } });
    if (res.ok) {
      const body = (await res.json()) as { data?: Array<{ id: string; is_synthetic?: boolean }> };
      const list = Array.isArray(body?.data) ? body.data : [];
      for (const b of list) {
        if (b.is_synthetic) continue;
        entries.push({
          url: `${SITE}/customer/businesses/${b.id}`,
          lastModified: now,
          changeFrequency: 'weekly',
          priority: 0.6,
        });
      }
    }
  } catch {
    // Static entries only; sitemap stays valid when the API is unreachable.
  }
  return entries;
}
