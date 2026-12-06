'use client';

import { useEffect, useState } from 'react';

type PublicBusinessProfile = {
  version: string;
  legal_name: string;
  trade_name: string;
  registered_address: string;
  synthetic?: boolean;
  public_details?: Record<string, string>;
  registrations?: { type: string; number: string }[];
};

export function PlatformInformation() {
  const [profile, setProfile] = useState<PublicBusinessProfile | null>(null);
  const [status, setStatus] = useState<'loading' | 'ready' | 'unavailable' | 'error'>('loading');
  const [refresh, setRefresh] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    fetch('/api/v1/platform/business-profile', { cache: 'no-store', signal: controller.signal })
      .then(async (response) => {
        if (response.status === 404) {
          setProfile(null);
          setStatus('unavailable');
        } else if (!response.ok) {
          throw new Error('Business profile request failed');
        } else {
          const body: { data: PublicBusinessProfile } = await response.json();
          setProfile(body.data);
          setStatus('ready');
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) setStatus('error');
      });
    return () => controller.abort();
  }, [refresh]);

  return (
    <section aria-label="Platform information" className="rounded-2xl border border-[#E4E7EC] bg-white p-5 text-sm">
      <div className="flex items-center justify-between gap-3">
        <h2 className="font-semibold text-[#172033]">Platform information</h2>
        <button type="button" className="rounded-lg border px-3 py-2 text-[#0F766E]" disabled={status === 'loading'}
          onClick={() => { setStatus('loading'); setRefresh((value) => value + 1); }}>
          Refresh
        </button>
      </div>
      {status === 'loading' && <p role="status">Loading business profile…</p>}
      {status === 'unavailable' && <p>An approved business profile is unavailable.</p>}
      {status === 'error' && <p role="alert">Could not load the business profile. Refresh to retry.</p>}
      {status === 'ready' && profile && <dl className="mt-3 space-y-1">
        {profile.synthetic && <><dt className="font-medium">TEST DATA</dt><dd>Synthetic business profile</dd></>}
        <dt className="font-medium">Legal entity</dt><dd>{profile.legal_name}</dd>
        <dt className="font-medium">Trade name</dt><dd>{profile.trade_name}</dd>
        <dt className="font-medium">Registered address</dt><dd>{profile.registered_address}</dd>
        {Object.entries(profile.public_details ?? {}).map(([key, value]) => <div key={key}>
          <dt className="font-medium capitalize">{key.replaceAll('_', ' ')}</dt><dd>{value}</dd>
        </div>)}
        {profile.registrations?.map(({type, number}) => <div key={type + number}>
          <dt className="font-medium uppercase">{type.replaceAll('_', ' ')}</dt><dd>{number}</dd>
        </div>)}
        <dt className="font-medium">Approved version</dt><dd>{profile.version}</dd>
      </dl>}
    </section>
  );
}
