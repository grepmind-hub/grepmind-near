'use client';

import { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '@/lib/api';

type Listing = {
  id: string;
  kind: 'shop' | 'product' | 'service';
  name: string;
  city: string;
  locality: string;
  visibility: string;
};

type ListingPage = {
  data: Listing[];
  meta: { has_more: boolean; next_offset: number };
};

const reasons: Record<string, string> = {
  visible: 'Visible in local search',
  draft: 'Product is a draft. Publish it to show it in search.',
  inactive_service: 'Service is inactive.',
  merchant_draft: 'The merchant listing is a draft.',
  merchant_pending: 'Merchant approval is pending.',
  merchant_rejected: 'Merchant listing was rejected.',
  merchant_suspended: 'Merchant is suspended.',
  merchant_deleted: 'Merchant listing was removed.',
  locality_mismatch: 'This listing belongs to a different locality.',
  locality_unavailable: 'The merchant locality is missing, inactive, or closed to discovery.',
  qa_only: 'This listing is available only in QA.',
};

export function ListingVisibility({ businessId, businessName }: {
  businessId: string;
  businessName: string;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const controller = useRef<AbortController | null>(null);
  const [page, setPage] = useState<ListingPage>();
  const [city, setCity] = useState('');
  const [locality, setLocality] = useState('');
  const [appliedArea, setAppliedArea] = useState({city: '', locality: ''});
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => () => controller.current?.abort(), []);

  const load = useCallback(async (area: {city: string; locality: string}, offset = 0) => {
    controller.current?.abort();
    const request = new AbortController();
    controller.current = request;
    setPending(true);
    setError('');
    try {
      const response = await api.get<ListingPage>(
        `/admin/businesses/${encodeURIComponent(businessId)}/listing-visibility`,
        { params: { ...area, offset }, signal: request.signal },
      );
      if (request.signal.aborted) return;
      setPage(previous => ({
        ...response.data,
        data: offset && previous ? [...previous.data, ...response.data.data] : response.data.data,
      }));
    } catch {
      if (!request.signal.aborted) setError('Could not check listing visibility. Try again.');
    } finally {
      if (!request.signal.aborted) setPending(false);
    }
  }, [businessId]);

  function open() {
    dialog.current?.showModal();
    void load(appliedArea);
  }

  return (
    <>
      <button type="button" onClick={open}
        className="ml-2 rounded-lg border border-[#D0D5DD] px-2.5 py-1.5 text-xs font-semibold text-[#344054] hover:bg-[#F9FAFB]">
        Listing visibility
      </button>
      <dialog ref={dialog} aria-label={`Listing visibility for ${businessName}`}
        onClose={() => { controller.current?.abort(); setPending(false); }}
        className="m-auto max-h-[85vh] w-[min(92vw,42rem)] overflow-auto rounded-2xl border border-[#E4E7EC] bg-white p-5 text-left text-[#172033] backdrop:bg-slate-950/45">
        <div className="mb-4 flex items-start justify-between gap-3">
          <div>
            <h3 className="text-lg font-semibold">Listing visibility</h3>
            <p className="text-sm text-[#667085]">{businessName}</p>
          </div>
          <button type="button" onClick={() => dialog.current?.close()}
            className="rounded-lg border px-3 py-1.5 text-xs font-semibold">Close</button>
        </div>
        <form className="mb-4 flex flex-wrap items-end gap-2"
          onSubmit={event => {
            event.preventDefault();
            const area = {city: city.trim(), locality: locality.trim()};
            if (Boolean(area.city) !== Boolean(area.locality)) {
              setError('Enter both city and locality, or leave both blank.');
              return;
            }
            setAppliedArea(area);
            setPage(undefined);
            void load(area);
          }}>
          <label className="flex flex-1 flex-col gap-1 text-xs font-semibold">
            City
            <input value={city} maxLength={120} onChange={e => setCity(e.target.value)} className="rounded-lg border p-2" />
          </label>
          <label className="flex flex-1 flex-col gap-1 text-xs font-semibold">
            Locality
            <input value={locality} maxLength={120} onChange={e => setLocality(e.target.value)} className="rounded-lg border p-2" />
          </label>
          <button type="submit" disabled={pending}
            className="rounded-lg bg-[#0F766E] px-3 py-2 text-xs font-semibold text-white disabled:opacity-50">
            Check area
          </button>
        </form>
        <p className="mb-3 text-xs text-[#667085]">
          {appliedArea.locality
            ? `Checking ${appliedArea.locality}, ${appliedArea.city}.`
            : 'Checking the merchant’s registered locality.'}
        </p>
        {pending && <p role="status" className="py-2 text-sm">Checking listings…</p>}
        {error && <p role="alert" className="py-2 text-sm text-red-700">{error}</p>}
        {page?.data.length === 0 && !pending && <p className="text-sm">No listings found.</p>}
        {Boolean(page?.data.length) && <ul className="divide-y divide-[#E4E7EC] rounded-xl border border-[#E4E7EC]">
          {page?.data.map(item => <li key={`${item.kind}-${item.id}`} className="flex items-start justify-between gap-3 px-3 py-2.5">
            <div>
              <div className="text-sm font-semibold">{item.name}</div>
              <div className="text-xs capitalize text-[#667085]">{item.kind}</div>
            </div>
            <div className={`max-w-1/2 text-right text-xs ${item.visibility === 'visible' ? 'text-teal-800' : 'text-amber-900'}`}>
              {reasons[item.visibility] ?? 'The merchant listing is unavailable.'}
            </div>
          </li>)}
        </ul>}
        {page?.meta.has_more && <button type="button" disabled={pending}
          onClick={() => void load(appliedArea, page.meta.next_offset)}
          className="mt-3 rounded-lg border px-3 py-2 text-xs font-semibold disabled:opacity-50">Load more</button>}
      </dialog>
    </>
  );
}
