'use client';

import { useEffect, useState } from 'react';
import Image from 'next/image';
import { useParams, useRouter } from 'next/navigation';
import { BadgeCheck, CalendarClock, MapPin, Phone, Stethoscope } from 'lucide-react';
import { api, envelopeData, getAccessToken } from '@/lib/api';
import { formatINR } from '@/lib/store';

type Schedule = { days?: string; display_days?: string; start_label?: string; end_label?: string };
type Location = {
  location_id: string;
  business_id: string;
  business_name: string;
  location_type: string;
  locality: string;
  city: string;
  address_text: string;
  phone?: string;
  consultation_fee_minor: number;
  schedules?: Schedule[];
};
type DoctorDetail = {
  id: string;
  full_name: string;
  profile_photo_url?: string;
  qualifications: string;
  specialization_name_en: string;
  specialization_name_or?: string;
  registration_authority?: string;
  languages_spoken?: string[];
  experience_years?: number | null;
  consultation_locations: Location[];
};

export default function DoctorPage() {
  const params = useParams<{ id: string }>();
  const router = useRouter();
  const [doctor, setDoctor] = useState<DoctorDetail | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    if (!getAccessToken()) {
      router.replace('/login');
      return;
    }
    let cancelled = false;
    (async () => {
      try {
        const res = await api.get(`/healthcare/doctors/${params.id}`);
        if (!cancelled) setDoctor(envelopeData<DoctorDetail>(res as never));
      } catch {
        if (!cancelled) setError('Could not load this doctor profile.');
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [params.id, router]);

  if (loading) {
    return (
      <div className="mx-auto max-w-4xl space-y-4 px-4 py-8" aria-label="Loading">
        <div className="h-40 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
        <div className="h-32 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
      </div>
    );
  }

  if (error || !doctor) {
    return (
      <div className="mx-auto max-w-3xl px-4 py-16 text-center">
        <p className="font-bold text-slate-800 dark:text-white">{error || 'Doctor not found.'}</p>
      </div>
    );
  }

  const photo = doctor.profile_photo_url?.trim();

  return (
    <div className="mx-auto max-w-4xl px-4 pb-16 pt-6">
      <div className="glass-teal relative overflow-hidden rounded-3xl p-6 text-white">
        <div className="flex flex-wrap items-center gap-4">
          {photo ? (
            <Image src={photo} alt={doctor.full_name} width={80} height={80} className="h-20 w-20 rounded-full bg-white object-cover p-0.5 shadow-md" />
          ) : (
            <span className="flex h-20 w-20 items-center justify-center rounded-full bg-white/15 text-white backdrop-blur-md">
              <Stethoscope size={34} />
            </span>
          )}
          <div>
            <h1 className="text-2xl font-extrabold">{doctor.full_name}</h1>
            <p className="text-teal-100">{doctor.specialization_name_en}</p>
            <p className="mt-1 flex flex-wrap gap-2 text-xs font-semibold">
              <span className="inline-flex items-center gap-1 rounded-full bg-white/15 px-2 py-0.5">
                <BadgeCheck size={12} /> Verified doctor
              </span>
              {doctor.experience_years != null && (
                <span className="rounded-full bg-white/15 px-2 py-0.5">{doctor.experience_years} yrs experience</span>
              )}
              {doctor.languages_spoken && doctor.languages_spoken.length > 0 && (
                <span className="rounded-full bg-white/15 px-2 py-0.5">{doctor.languages_spoken.join(' · ')}</span>
              )}
            </p>
          </div>
        </div>
        <p className="mt-3 text-sm text-teal-100">{doctor.qualifications}</p>
      </div>

      <h2 className="mb-3 mt-8 text-lg font-extrabold text-slate-900 dark:text-white">Consultation locations</h2>
      <div className="space-y-3">
        {doctor.consultation_locations.length === 0 && (
          <p className="rounded-card border border-dashed border-teal-200 bg-white p-6 text-center text-sm text-slate-500 dark:border-slate-700 dark:bg-[#152232]">
            No consultation locations are currently listed.
          </p>
        )}
        {doctor.consultation_locations.map((loc) => (
          <article
            key={loc.location_id}
            className="rounded-card border border-teal-100 bg-white p-4 shadow-sm dark:border-slate-800 dark:bg-[#152232]"
          >
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div>
                <p className="font-bold text-slate-900 dark:text-white">{loc.business_name}</p>
                <p className="mt-0.5 flex items-center gap-1 text-sm text-slate-500 dark:text-slate-400">
                  <MapPin size={14} className="shrink-0" />
                  {[loc.address_text, loc.locality, loc.city].filter(Boolean).join(' · ')}
                </p>
                {loc.phone && (
                  <a href={`tel:${loc.phone}`} className="mt-1 inline-flex items-center gap-1 text-sm font-semibold text-teal">
                    <Phone size={13} /> {loc.phone}
                  </a>
                )}
              </div>
              <span className="rounded-full bg-teal-50 px-3 py-1 text-sm font-extrabold text-teal-deep dark:bg-[#12323B] dark:text-teal-100">
                {loc.consultation_fee_minor > 0 ? formatINR(loc.consultation_fee_minor / 100) : 'Fee at clinic'}
              </span>
            </div>
            {loc.schedules && loc.schedules.length > 0 && (
              <p className="mt-3 flex items-center gap-1.5 text-sm text-slate-600 dark:text-slate-300">
                <CalendarClock size={15} className="shrink-0 text-teal" />
                {loc.schedules
                  .map((s) => [s.display_days || s.days, s.start_label && s.end_label ? `${s.start_label} – ${s.end_label}` : s.start_label]
                    .filter(Boolean)
                    .join(' '))
                  .join(' · ')}
              </p>
            )}
            <a
              href={`/search?q=${encodeURIComponent(doctor.full_name)}`}
              className="mt-4 inline-block rounded-full bg-teal px-4 py-2 text-sm font-bold text-white hover:bg-teal-deep"
            >
              Book appointment
            </a>
          </article>
        ))}
      </div>
    </div>
  );
}
