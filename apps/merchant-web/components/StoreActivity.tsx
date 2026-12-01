'use client';

import { useEffect, useState } from 'react';
import { merchantApi } from '../lib/api';

type Summary = {
  profile_complete: boolean; listing_approved: boolean; incoming_requests: number;
  active_offers: number; profile_views_30d: number; product_catalog_views_30d: number; views_period_days: number;
};

export function StoreActivity({ businessId }: { businessId: string }) {
  const [summary, setSummary] = useState<Summary>();
  const [error, setError] = useState('');
  useEffect(() => {
    const controller = new AbortController();
    void merchantApi<Summary>('/merchant/analytics/summary?business_id=' + encodeURIComponent(businessId), { signal: controller.signal })
      .then(data => { if (!controller.signal.aborted) setSummary(data); })
      .catch(reason => { if (!controller.signal.aborted) setError(reason.message); });
    return () => controller.abort();
  }, [businessId]);
  if (error) return <p role="alert" className="text-sm text-rose-700">{error}</p>;
  if (!summary) return <p role="status" className="text-sm">Loading store activity…</p>;

  const metrics = [
    ['Profile views', summary.profile_views_30d],
    ['Catalog views', summary.product_catalog_views_30d],
    ['Pending service requests', summary.incoming_requests],
    ['Live offers', summary.active_offers],
    ['Profile', summary.profile_complete ? 'Complete' : 'Incomplete'],
    ['Listing', summary.listing_approved ? 'Approved' : 'Awaiting approval'],
  ];
  return <section className="space-y-3">
    <p className="text-sm text-slateText-secondary">Views over the last {summary.views_period_days} days.</p>
    <dl className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
      {metrics.map(([label, value]) => <div key={label} className="rounded-xl border border-borderMuted bg-surface p-4">
        <dt className="text-sm text-slateText-secondary">{label}</dt>
        <dd className="mt-1 text-lg font-semibold">{value}</dd>
      </div>)}
    </dl>
  </section>;
}
