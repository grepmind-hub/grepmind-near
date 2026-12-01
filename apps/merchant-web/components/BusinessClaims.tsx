'use client';

import { useEffect, useState, type FormEvent } from 'react';
import { merchantApi } from '../lib/api';

type Listing = { id: string; name: string; category: string; locality: string; city: string };
type Claim = { id: string; business_name: string; status: string; created_at: string };

export function BusinessClaims({ onRegister }: { onRegister: () => void }) {
  const [claims, setClaims] = useState<Claim[]>();
  const [matches, setMatches] = useState<Listing[]>();
  const [selected, setSelected] = useState<Listing>();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  useEffect(() => {
    const controller = new AbortController();
    void merchantApi<Claim[]>('/merchant/business-claims', { signal: controller.signal })
      .then(setClaims).catch(reason => { if (!controller.signal.aborted) setError(reason.message); });
    return () => controller.abort();
  }, []);

  async function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const query = String(new FormData(event.currentTarget).get('query') || '').trim();
    if (query.length < 2) { setError('Enter at least two characters.'); return; }
    setPending(true); setError(''); setNotice(''); setSelected(undefined);
    try {
      setMatches(await merchantApi<Listing[]>('/merchant/claimable-businesses?query=' + encodeURIComponent(query)));
    } catch (reason) { setError(reason instanceof Error ? reason.message : 'Could not find listings.'); }
    finally { setPending(false); }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selected) return;
    const message = String(new FormData(event.currentTarget).get('message') || '').trim();
    setPending(true); setError('');
    try {
      await merchantApi('/merchant/businesses/' + encodeURIComponent(selected.id) + '/claim', {
        method: 'POST', body: JSON.stringify({ message }),
      });
      setMatches(items => items?.filter(item => item.id !== selected.id));
      setSelected(undefined);
      setNotice('Claim submitted for Admin review.');
      setClaims(await merchantApi<Claim[]>('/merchant/business-claims'));
    } catch (reason) { setError(reason instanceof Error ? reason.message : 'Could not submit the claim.'); }
    finally { setPending(false); }
  }

  return (
    <section className="space-y-5 rounded-2xl bg-surface p-5 shadow-card">
      <button type="button" onClick={onRegister} className="rounded-lg bg-primary px-3 py-2 text-sm font-semibold text-white">Register another store</button>
      <form onSubmit={search} className="flex flex-wrap items-end gap-2">
        <label className="text-sm">Find an existing listing<input name="query" required minLength={2} maxLength={80} className="mt-1 block rounded border border-borderMuted p-2" /></label>
        <button disabled={pending} className="rounded border border-borderMuted p-2 text-sm font-semibold">Search listings</button>
      </form>
      {error && <p role="alert" className="text-sm text-rose-700">{error}</p>}
      {notice && <p role="status" className="text-sm text-emerald-700">{notice}</p>}
      {matches?.length === 0 && <p className="text-sm">No claimable listings match your search.</p>}
      {matches?.map(item => <div key={item.id} className="flex flex-wrap items-center justify-between gap-3 border-b border-borderMuted py-2 text-sm">
        <span>{item.name} · {item.locality || item.city} · {item.category}</span>
        <button type="button" className="font-semibold text-primary" disabled={pending} onClick={() => setSelected(item)}>Claim listing</button>
      </div>)}
      {selected && <form onSubmit={submit} className="space-y-2 rounded border border-borderMuted p-3">
        <h3 className="font-semibold">Claim {selected.name}</h3>
        <label className="block text-sm">How are you connected to this business?
          <textarea name="message" required minLength={10} maxLength={500} className="mt-1 block w-full rounded border border-borderMuted p-2" />
        </label>
        <button disabled={pending} className="rounded bg-primary px-3 py-2 text-sm font-semibold text-white">Submit claim</button>
      </form>}
      <h3 className="font-semibold">Your claim history</h3>
      {claims === undefined && !error && <p role="status" className="text-sm">Loading claims…</p>}
      {claims?.length === 0 && <p className="text-sm">No claims submitted.</p>}
      <ul className="space-y-1 text-sm">{claims?.map(claim => <li key={claim.id}>{claim.business_name} · {claim.status} · {new Date(claim.created_at).toLocaleDateString('en-IN')}</li>)}</ul>
    </section>
  );
}
