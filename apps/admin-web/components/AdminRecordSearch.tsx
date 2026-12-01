'use client';

import { useEffect, useRef, useState } from 'react';
import { Search, X } from 'lucide-react';
import { isAxiosError } from 'axios';
import { api } from '@/lib/api';

export type AdminSearchRecord = {
  kind: 'rider' | 'merchant' | 'executive' | 'order' | 'customer';
  id: string;
  reference: string;
  label: string;
  status: string;
  created_at: string;
};

const kinds = { rider: 'Rider', merchant: 'Merchant', executive: 'Field Executive', order: 'Order', customer: 'Customer' };
const orderDate = new Intl.DateTimeFormat('en-IN', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Kolkata' });

export function AdminRecordSearch({ onSelect }: { onSelect: (record: AdminSearchRecord) => void }) {
  const [query, setQuery] = useState('');
  const [expanded, setExpanded] = useState(false);
  const [result, setResult] = useState<{ loading: true } | { loading: false; records?: AdminSearchRecord[]; message?: string }>();
  const request = useRef<AbortController | null>(null);
  const input = useRef<HTMLInputElement>(null);

  useEffect(() => () => request.current?.abort(), []);

  function dismiss() {
    request.current?.abort();
    setResult(undefined);
    setQuery('');
    setExpanded(false);
  }

  async function search() {
    const value = query.trim();
    if (!value) return;
    request.current?.abort();
    const controller = new AbortController();
    request.current = controller;
    setResult({ loading: true });
    try {
      const response = await api.get<{ data: AdminSearchRecord[] }>('/admin/search', { headers: { 'X-Admin-Search': value }, signal: controller.signal });
      if (!controller.signal.aborted) setResult({ loading: false, records: response.data.data });
    } catch (error) {
      if (controller.signal.aborted) return;
      setResult({ loading: false, message: isAxiosError(error) && error.response?.status === 400
        ? 'Enter a complete record ID, phone number, email, or order reference.'
        : 'Search is unavailable. Try again.' });
    }
  }

  return (
    <div className="relative" onKeyDown={(event) => {
      if (event.key === 'Escape') { dismiss(); input.current?.focus(); }
    }}>
      <button type="button" aria-label="Open global search" aria-expanded={expanded} onClick={() => {
        if (expanded) dismiss();
        else {
          setExpanded(true);
          window.requestAnimationFrame(() => input.current?.focus());
        }
      }} className="grid h-9 w-9 place-items-center rounded-lg border border-slate-200 text-slate-600 md:hidden"><Search size={16} /></button>
      <div className={`${expanded ? 'fixed inset-x-3 top-16 block rounded-xl border bg-white p-2 shadow-xl md:static md:border-0 md:p-0 md:shadow-none' : 'hidden md:block'} z-40 md:w-44 xl:w-64`}>
        <form role="search" aria-label="Global Admin search" onSubmit={(event) => { event.preventDefault(); void search(); }} className="flex min-h-9 items-center rounded-lg border border-slate-200 bg-slate-50">
          <input ref={input} type="search" aria-label="Find an Admin record" autoComplete="off" spellCheck={false} value={query} maxLength={254} onChange={(event) => {
            request.current?.abort();
            setQuery(event.target.value);
            setResult(undefined);
          }} placeholder="ID, phone, email or order" className="min-w-0 flex-1 bg-transparent px-2 text-xs text-slate-900" />
          <button type="submit" aria-label="Search admin records" disabled={!query.trim()} className="grid h-9 w-9 shrink-0 place-items-center rounded-lg text-teal-800 hover:bg-teal-50 disabled:opacity-40"><Search size={16} /></button>
        </form>
        {result && <section aria-label="Search results" className="mt-1 max-h-80 overflow-auto rounded-xl border border-slate-200 bg-white p-2 shadow-lg md:absolute md:right-0 md:w-80">
          <div className="flex items-center justify-between px-2 py-1"><p className="text-xs font-semibold text-slate-600">Search results</p><button type="button" aria-label="Close search results" onClick={() => { dismiss(); input.current?.focus(); }} className="grid h-8 w-8 place-items-center rounded-lg hover:bg-slate-100"><X size={15} /></button></div>
          {result.loading ? <p role="status" className="p-2 text-sm">Searching…</p> : result.message ? <p role="alert" className="p-2 text-sm text-rose-800">{result.message}</p> : (
            result.records?.length ? <ul>{result.records.map((item) => <li key={`${item.kind}-${item.id}`}>
              <button type="button" onClick={() => { dismiss(); onSelect(item); }} className="block w-full rounded-lg px-2 py-2 text-left hover:bg-teal-50 focus:bg-teal-50">
                <span className="block text-sm font-semibold text-slate-900">{item.reference || kinds[item.kind]} · {item.label}</span>
                <span className="block text-xs capitalize text-slate-600">{kinds[item.kind]} · {item.status.replaceAll('_', ' ')}</span>
              </button>
            </li>)}</ul> : <p role="status" className="p-2 text-sm text-slate-600">No matching records.</p>
          )}
        </section>}
      </div>
    </div>
  );
}

export function AdminOrderSummary({ order, onClose, onPaymentTracking }: {
  order: AdminSearchRecord;
  onClose: () => void;
  onPaymentTracking?: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, []);

  return (
    <dialog ref={dialog} aria-labelledby="admin-order-summary-title" onCancel={(event) => { event.preventDefault(); onClose(); }} className="m-auto w-[calc(100%-2rem)] max-w-lg rounded-2xl border bg-white p-6 text-slate-900 shadow-xl backdrop:bg-slate-950/50">
      <div className="flex items-start justify-between gap-3">
        <h2 id="admin-order-summary-title" className="text-xl font-bold">Order {order.reference || 'details'}</h2>
        <button type="button" aria-label="Close order" onClick={onClose} className="grid h-9 w-9 place-items-center rounded-lg hover:bg-slate-100"><X size={18} /></button>
      </div>
      <dl className="mt-4 grid gap-3 text-sm">
        <div><dt className="text-slate-600">Merchant</dt><dd className="font-semibold">{order.label}</dd></div>
        <div><dt className="text-slate-600">Order status</dt><dd className="font-semibold capitalize">{order.status.replaceAll('_', ' ')}</dd></div>
        <div><dt className="text-slate-600">Created (IST)</dt><dd><time dateTime={order.created_at}>{orderDate.format(new Date(order.created_at))}</time></dd></div>
        <div><dt className="text-slate-600">Order ID</dt><dd className="break-all font-mono">{order.id}</dd></div>
      </dl>
      {onPaymentTracking && <button type="button" onClick={onPaymentTracking} className="mt-5 min-h-10 rounded-lg border border-teal-700 px-3 text-sm font-semibold text-teal-800">Open payment tracking</button>}
    </dialog>
  );
}
