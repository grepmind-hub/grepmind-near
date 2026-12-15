'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { Bell, CheckCheck } from 'lucide-react';
import { api, apiErrorMessage, envelopeData, getAccessToken } from '@/lib/api';
import { useAppUI } from '@/lib/store';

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
  const { t } = useAppUI();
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
    const timer = setTimeout(() => void load(), 0);
    return () => clearTimeout(timer);
  }, [router]);

  async function markRead(id: string) {
    setItems((prev) => prev.map((n) => (n.id === id ? { ...n, is_read: true } : n)));
    try {
      await api.post(`/notifications/${id}/read`);
    } catch {
      // best-effort
    }
  }

  async function markAllRead() {
    const unread = items.filter((n) => !n.is_read);
    if (unread.length === 0) return;
    setItems((prev) => prev.map((n) => ({ ...n, is_read: true })));
    await Promise.allSettled(unread.map((n) => api.post(`/notifications/${n.id}/read`)));
  }

  if (loading) {
    return (
      <div className="mx-auto max-w-3xl space-y-3 px-4 py-8" aria-label="Loading">
        {[0, 1, 2].map((i) => (
          <div key={i} className="h-20 animate-pulse rounded-2xl bg-teal-50 dark:bg-slate-800" />
        ))}
      </div>
    );
  }

  const unreadCount = items.filter((n) => !n.is_read).length;

  return (
    <div className="mx-auto max-w-3xl px-4 pb-20 pt-6">
      <div className="glass-teal relative overflow-hidden rounded-3xl p-6 text-white">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3.5">
            <span className="flex h-12 w-12 items-center justify-center rounded-2xl bg-white/15 backdrop-blur-md">
              <Bell size={24} />
            </span>
            <div>
              <h1 className="text-2xl font-extrabold tracking-tight">{t('Notifications', 'ସୂଚନା')}</h1>
              <p className="text-xs text-teal-100/90">
                {unreadCount > 0
                  ? `${unreadCount} ${t('unread updates', 'ନୂଆ ସୂଚନା')}`
                  : t('All caught up', 'ସବୁ ପଢ଼ା ହୋଇଛି')}
              </p>
            </div>
          </div>
          {unreadCount > 0 && (
            <button
              type="button"
              onClick={() => void markAllRead()}
              className="inline-flex items-center gap-1.5 rounded-full bg-white px-3.5 py-1.5 text-xs font-extrabold text-teal-deep shadow transition hover:scale-105"
            >
              <CheckCheck size={14} /> {t('Mark all read', 'ସବୁ ପଢ଼ା ଚିହ୍ନଟ')}
            </button>
          )}
        </div>
      </div>

      {error && <p className="mt-4 rounded-2xl border border-rose-200 bg-rose-50 p-3 text-sm text-rose-700">{error}</p>}
      {!error && items.length === 0 && (
        <div className="mt-10 rounded-3xl border border-teal-100 bg-white p-10 text-center dark:border-slate-800 dark:bg-[#112031]">
          <Bell size={36} className="mx-auto text-teal/50" />
          <p className="mt-3 font-extrabold text-slate-800 dark:text-white">{t('No notifications yet', 'ଏବେ କୌଣସି ସୂଚନା ନାହିଁ')}</p>
          <p className="mt-1 text-xs text-slate-500">{t('Order updates and offers will appear here.', 'ଅର୍ଡର ଅପଡେଟ୍ ଏଠାରେ ଦେଖାଯିବ।')}</p>
        </div>
      )}

      <div className="mt-5 space-y-2.5">
        {items.map((n) => (
          <button
            key={n.id}
            onClick={() => void markRead(n.id)}
            className={`card-lift block w-full rounded-2xl border p-4 text-left transition ${
              n.is_read
                ? 'border-teal-100/80 bg-white dark:border-slate-800 dark:bg-[#112031]'
                : 'border-teal/40 bg-teal-50/70 dark:border-teal/40 dark:bg-[#12323B]'
            }`}
          >
            <span className="flex items-center justify-between gap-2">
              <span className="text-sm font-bold text-slate-900 dark:text-white">{n.title}</span>
              {!n.is_read && <span className="h-2.5 w-2.5 shrink-0 rounded-full bg-teal" aria-label="Unread" />}
            </span>
            <span className="mt-1 block text-xs text-slate-600 dark:text-slate-300">{n.body}</span>
            <span className="mt-1.5 block text-[11px] text-slate-400">
              {new Date(n.created_at).toLocaleString('en-IN', { dateStyle: 'medium', timeStyle: 'short' })}
            </span>
          </button>
        ))}
      </div>

      <p className="mt-6 text-center text-sm">
        <Link href="/profile" className="font-semibold text-teal hover:underline">
          {t('Notification preferences →', 'ସୂଚନା ପସନ୍ଦ →')}
        </Link>
      </p>
    </div>
  );
}
