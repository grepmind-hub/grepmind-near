'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { api, apiErrorMessage, envelopeData, getAccessToken } from '@/lib/api';

type Notif = {
  id: string;
  title: string;
  body: string;
  event_type: string;
  is_read: boolean;
  created_at: string;
};

export default function NotificationsPage() {
  const router = useRouter();
  const [items, setItems] = useState<Notif[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  async function load() {
    setLoading(true);
    setError('');
    try {
      const res = await api.get('/notifications');
      setItems(envelopeData<Notif[]>(res as never) ?? []);
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not load notifications.'));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    if (!getAccessToken()) {
      router.replace('/login');
      return;
    }
    const t = setTimeout(() => void load(), 0);
    return () => clearTimeout(t);
  }, [router]);

  async function markRead(id: string) {
    setItems((prev) => prev.map((n) => (n.id === id ? { ...n, is_read: true } : n)));
    try {
      await api.post(`/notifications/${id}/read`);
    } catch {
      // best-effort
    }
  }

  if (loading) {
    return (
      <div className="mx-auto max-w-3xl space-y-3 px-4 py-8" aria-label="Loading">
        {[0, 1, 2].map((i) => (
          <div key={i} className="h-20 animate-pulse rounded-card bg-teal-50 dark:bg-slate-800" />
        ))}
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-3xl px-4 py-6">
      <h1 className="text-2xl font-extrabold text-slate-900 dark:text-white">Notifications</h1>
      {error && <p className="mt-4 rounded-card border border-rose-200 bg-rose-50 p-3 text-sm text-rose-700">{error}</p>}
      {!error && items.length === 0 && (
        <p className="mt-10 text-center text-sm text-slate-500">No notifications yet. Order updates will appear here.</p>
      )}
      <div className="mt-4 space-y-2">
        {items.map((n) => (
          <button
            key={n.id}
            onClick={() => void markRead(n.id)}
            className={`block w-full rounded-card border p-4 text-left ${
              n.is_read
                ? 'border-teal-100 bg-white dark:border-slate-800 dark:bg-[#152232]'
                : 'border-teal-200 bg-teal-50 dark:border-teal-900 dark:bg-[#12323B]'
            }`}
          >
            <span className="flex items-center justify-between gap-2">
              <span className="text-sm font-bold text-slate-900 dark:text-white">{n.title}</span>
              {!n.is_read && <span className="h-2 w-2 shrink-0 rounded-full bg-teal" aria-label="Unread" />}
            </span>
            <span className="mt-0.5 block text-sm text-slate-600 dark:text-slate-300">{n.body}</span>
            <span className="mt-1 block text-xs text-slate-400">
              {new Date(n.created_at).toLocaleString('en-IN', { dateStyle: 'medium', timeStyle: 'short' })}
            </span>
          </button>
        ))}
      </div>
      <p className="mt-6 text-center text-sm">
        <Link href="/profile" className="font-semibold text-teal hover:underline">
          Notification preferences →
        </Link>
      </p>
    </div>
  );
}
