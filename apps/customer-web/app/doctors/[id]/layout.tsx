import type { Metadata } from 'next';
import type { ReactNode } from 'react';

const SITE = process.env.NEXT_PUBLIC_SITE_URL || 'https://abashyaka.com';
const API_BASE = process.env.API_PROXY_TARGET || 'http://api:8080/api/v1';

type DocMeta = {
  id: string;
  full_name?: string;
  specialization_name_en?: string;
  qualifications?: string;
  profile_photo_url?: string;
};

async function fetchDoctorMeta(id: string): Promise<DocMeta | null> {
  try {
    const res = await fetch(`${API_BASE}/healthcare/doctors/${encodeURIComponent(id)}`, {
      next: { revalidate: 300 },
    });
    if (!res.ok) return null;
    const json = (await res.json()) as { data?: DocMeta };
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
  const doc = await fetchDoctorMeta(id);
  const title = doc?.full_name
    ? `${doc.full_name}${doc.specialization_name_en ? ` — ${doc.specialization_name_en}` : ''} | Abashyaka`
    : 'Doctor & Clinic | Abashyaka';
  const description =
    [doc?.specialization_name_en, doc?.qualifications].filter(Boolean).join(' · ') ||
    'Verified doctor consultation locations & schedules on Abashyaka.';
  const canonical = `${SITE}/customer/doctors/${id}`;
  const ogImage = doc?.profile_photo_url?.trim() || `${SITE}/customer/abashyaka_logo.png`;

  return {
    title,
    description,
    alternates: { canonical },
    openGraph: {
      title,
      description,
      url: canonical,
      type: 'profile',
      images: [{ url: ogImage }],
    },
  };
}

export default async function DoctorLayout({
  children,
  params,
}: {
  children: ReactNode;
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const doc = await fetchDoctorMeta(id);
  const jsonLd = doc?.full_name
    ? {
        '@context': 'https://schema.org',
        '@type': 'Physician',
        name: doc.full_name,
        medicalSpecialty: doc.specialization_name_en,
        url: `${SITE}/customer/doctors/${id}`,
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
