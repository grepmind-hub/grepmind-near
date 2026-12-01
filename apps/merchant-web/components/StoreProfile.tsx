'use client';

import { useState, type FormEvent } from 'react';
import { merchantApi, uploadMerchantImage } from '../lib/api';
import type { Business } from '../lib/types';

export function StoreProfile({ business, editable, onSaved }: {
  business: Business;
  editable: boolean;
  onSaved: () => Promise<void>;
}) {
  const [photo, setPhoto] = useState(business.coverPhotoUrl || '');
  const [pending, setPending] = useState(false);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    setPending(true);
    setError('');
    setNotice('');
    try {
      await merchantApi(`/merchant/profile?business_id=${encodeURIComponent(business.id)}`, {
        method: 'PATCH',
        body: JSON.stringify({
          name: String(form.get('name')).trim(),
          description: String(form.get('description')).trim(),
          address_text: String(form.get('address')).trim(),
          phone_e164: String(form.get('phone')).trim(),
        }),
      });
      await onSaved();
      setNotice('Store profile saved.');
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not save the store profile.');
    } finally { setPending(false); }
  }

  const input = 'mt-1 w-full rounded-lg border border-borderMuted bg-background px-3 py-2 text-sm';
  return (
    <form onSubmit={save} className="max-w-3xl space-y-4 rounded-2xl bg-surface p-5 shadow-card">
      <p className="text-sm text-slateText-secondary">{business.category} · {business.locality}, {business.city}</p>
      {!editable && <p className="text-sm text-slateText-secondary">The store owner can update these details.</p>}
      <fieldset disabled={!editable || pending} className="grid gap-4">
        <label>Store name<input name="name" className={input} defaultValue={business.name} required minLength={2} maxLength={100} /></label>
        <label>Description<textarea name="description" className={input} defaultValue={business.description} maxLength={2000} rows={4} /></label>
        <label>Street address<input name="address" className={input} defaultValue={business.address} required maxLength={300} /></label>
        <label>Store phone<input name="phone" type="tel" className={input} defaultValue={business.phone} pattern="\+[1-9][0-9]{7,14}" required /></label>
        {photo && <img src={photo} alt="Current storefront" className="h-32 w-48 rounded-lg object-cover" />}
        <label>Replace storefront photo<input className={input} type="file" accept="image/jpeg,image/png,image/webp"
          onChange={async event => {
            const file = event.target.files?.[0];
            if (!file) return;
            setPending(true); setError('');
            try {
              setPhoto((await uploadMerchantImage(business.id, 'storefront', file)).url);
              await onSaved();
              setNotice('Storefront photo updated.');
            }
            catch (reason) { setError(reason instanceof Error ? reason.message : 'Photo upload failed.'); }
            finally { setPending(false); }
          }} /></label>
      </fieldset>
      {error && <p role="alert" className="text-sm text-rose-700">{error}</p>}
      {notice && <p role="status" className="text-sm text-emerald-700">{notice}</p>}
      {editable && <button type="submit" disabled={pending} className="rounded-lg bg-primary px-4 py-2 text-sm font-semibold text-white disabled:opacity-50">Save store profile</button>}
    </form>
  );
}
