'use client';

import { useEffect, useState, type FormEvent } from 'react';
import { merchantApi } from '../lib/api';

type Category = { id: string; name: string };

export function CatalogCategories({ businessId, editable }: { businessId: string; editable: boolean }) {
  const [items, setItems] = useState<Category[]>();
  const [editing, setEditing] = useState<Category>();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const [revision, setRevision] = useState(0);
  const suffix = '?business_id=' + encodeURIComponent(businessId);
  const base = '/merchant/catalog-categories';
  useEffect(() => {
    const controller = new AbortController();
    void merchantApi<Category[]>(base + suffix, { signal: controller.signal })
      .then(data => { if (!controller.signal.aborted) setItems(data); })
      .catch(reason => { if (!controller.signal.aborted) setError(reason.message); });
    return () => controller.abort();
  }, [suffix, revision]);

  async function write(method: string, id?: string, name?: string) {
    setPending(true); setError('');
    try {
      await merchantApi(base + (id ? '/' + encodeURIComponent(id) : '') + suffix, {
        method, ...(name === undefined ? {} : { body: JSON.stringify({ name }) }),
      });
      setRevision(value => value + 1);
      setEditing(undefined);
    } catch (reason) { setError(reason instanceof Error ? reason.message : 'Category could not be saved.'); }
    finally { setPending(false); }
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const name = String(new FormData(event.currentTarget).get('name') || '').trim();
    if (name) void write(editing ? 'PATCH' : 'POST', editing?.id, name);
  }

  return (
    <section className="space-y-2 rounded-xl border border-borderMuted bg-surface p-4 text-sm">
      <h2 className="font-semibold">Custom catalog categories</h2>
      {error && <p role="alert" className="text-rose-700">{error}</p>}
      {items === undefined && !error && <p role="status">Loading catalog categories…</p>}
      {items?.length === 0 && <p>No custom categories.</p>}
      <ul className="divide-y divide-borderMuted">{items?.map(item => <li key={item.id} className="flex justify-between py-2">
        <span>{item.name}</span>
        {editable && <span className="flex gap-3">
          <button className="font-semibold text-primary" disabled={pending} onClick={() => setEditing(item)}>Rename</button>
          <button className="font-semibold text-rose-700" disabled={pending} onClick={() => {
            if (window.confirm(`Delete category ${item.name}?`)) void write('DELETE', item.id);
          }}>Delete</button>
        </span>}
      </li>)}</ul>
      {editable && <form key={editing?.id ?? revision} onSubmit={submit} className="flex flex-wrap items-center gap-2">
        <label>Category name <input name="name" defaultValue={editing?.name} maxLength={80} required className="rounded border border-borderMuted p-2" /></label>
        <button disabled={pending} className="rounded bg-primary px-3 py-2 font-semibold text-white">{editing ? 'Save category' : 'Add category'}</button>
        {editing && <button type="button" onClick={() => setEditing(undefined)}>Cancel</button>}
      </form>}
    </section>
  );
}
