import type { Metadata } from 'next';
import type { ReactNode } from 'react';
import { curatedBySlug } from '@/lib/categories';

const SITE = process.env.NEXT_PUBLIC_SITE_URL || 'https://abashyaka.com';

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const cat = curatedBySlug(slug);
  const name = cat?.name ?? slug.replace(/_/g, ' ');
  const title = `${name} | Abashyaka`;
  const description = cat?.blurb || `Browse verified ${name} businesses and services near you on Abashyaka.`;
  const canonical = `${SITE}/customer/categories/${slug}`;

  return {
    title,
    description,
    alternates: { canonical },
    openGraph: {
      title,
      description,
      url: canonical,
      type: 'website',
      images: [{ url: `${SITE}/customer/abashyaka_logo.png` }],
    },
  };
}

export default function CategoryLayout({ children }: { children: ReactNode }) {
  return <>{children}</>;
}
