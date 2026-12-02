'use client';

import { useCallback, useEffect, useState } from 'react';
import { api } from '@/lib/api';

type Member = { user_id: string; name: string; role: string; username: string; status: string };
type Issued = { username: string; temporary_password: string; expires_at: string };

export function MerchantWebAccess({ businessId, approved }: { businessId: string; approved: boolean }) {
  const base = `/admin/businesses/${encodeURIComponent(businessId)}/web-access`;
  const [members, setMembers] = useState<Member[]>();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const [issued, setIssued] = useState<Issued>();

  const load = useCallback(async (signal?: AbortSignal) => {
    try {
      const { data } = await api.get<{ data: Member[] }>(base, { signal });
      if (!signal?.aborted) setMembers(data.data);
    } catch {
      if (!signal?.aborted) setError('Could not load Merchant Web access.');
    }
  }, [base]);

  useEffect(() => {
    const controller = new AbortController();
    queueMicrotask(() => { void load(controller.signal); });
    return () => controller.abort();
  }, [load]);

  async function change(member: Member, revoke: boolean) {
    if ((revoke || member.status !== 'unissued') && !window.confirm(
      `${revoke ? 'Revoke' : 'Reset'} Merchant Web access for ${member.name}? This ends their web sessions for all stores.`,
    )) return;
    setPending(true);
    setError('');
    setIssued(undefined);
    try {
      const path = `${base}/${encodeURIComponent(member.user_id)}`;
      if (revoke) {
        await api.delete(path);
      } else {
        const { data } = await api.post<{ data: Issued }>(path);
        setIssued(data.data);
      }
      await load();
    } catch {
      setError('Could not change Merchant Web access. Try again.');
    } finally {
      setPending(false);
    }
  }

  const button = 'rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-semibold disabled:opacity-50';
  return (
    <section className="space-y-4 p-5 sm:p-8">
      <h3 className="text-lg font-semibold">Merchant Web Access</h3>
      <p className="text-sm text-slate-600">One username works across the stores the owner or staff member can access.</p>
      {!approved && <p className="text-sm text-slate-600">Approve this merchant to issue web credentials.</p>}
      {error && <p role="alert" className="text-sm text-red-700">{error}</p>}
      {members === undefined && (error
        ? <button type="button" className={button} onClick={() => { setError(''); void load(); }}>Retry</button>
        : <p role="status" className="text-sm">Loading merchant members…</p>)}
      {members?.length === 0 && <p className="text-sm text-slate-600">No active members found.</p>}
      {issued && (
        <aside className="rounded-xl border border-teal-200 bg-teal-50 p-4">
          <h4 className="font-semibold">Temporary credentials</h4>
          <dl className="my-2 space-y-1 text-sm">
            <div><dt>Username</dt><dd className="break-all font-mono">{issued.username}</dd></div>
            <div><dt>Temporary password</dt><dd className="break-all font-mono">{issued.temporary_password}</dd></div>
          </dl>
          <p className="text-sm">Share privately. The password is shown once and expires {new Date(issued.expires_at).toLocaleString('en-IN', { timeZone: 'Asia/Kolkata', timeZoneName: 'short' })}.</p>
          <button type="button" className={`mt-3 ${button}`} onClick={() => setIssued(undefined)}>Hide credentials</button>
        </aside>
      )}
      <ul className="divide-y divide-slate-200">
        {members?.map(member => (
          <li key={member.user_id} className="flex flex-wrap items-center justify-between gap-2 py-3">
            <div className="min-w-0">
              <p className="font-semibold">{member.name}</p>
              <p className="text-sm capitalize text-slate-600">{member.role} · {member.status}</p>
              {member.username && <p className="break-all text-xs text-slate-600">{member.username}</p>}
            </div>
            <div className="flex flex-wrap gap-2">
              <button type="button" disabled={pending || !approved} className={button}
                onClick={() => void change(member, false)}>
                {member.status === 'unissued' ? 'Issue credentials' : 'Reset password'}
              </button>
              {!['unissued', 'revoked'].includes(member.status) && (
                <button type="button" disabled={pending} className={button}
                  onClick={() => void change(member, true)}>Revoke access</button>
              )}
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}
