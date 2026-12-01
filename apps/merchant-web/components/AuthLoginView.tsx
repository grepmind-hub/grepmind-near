'use client';

import { useState, type FormEvent } from 'react';
import { BrandLogo } from './BrandLogo';
import { setMerchantTokens } from '../lib/api';
import type { MerchantSession } from '../lib/types';

export function AuthLoginView({ onLoginSuccess }: {
  onLoginSuccess: (session: MerchantSession) => void;
}) {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmation, setConfirmation] = useState('');
  const [changingPassword, setChangingPassword] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError('');
    if (changingPassword && newPassword !== confirmation) {
      setError('The new passwords must match.');
      return;
    }
    setPending(true);
    try {
      const response = await fetch('/api/v1/auth/merchant-web/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          username, password, ...(changingPassword ? { new_password: newPassword } : {}),
        }),
      });
      const result = await response.json();
      if (!response.ok) {
        throw new Error(result.error?.message || 'Could not sign in. Try again.');
      }
      if (result.data.password_change_required) {
        setChangingPassword(true);
        return;
      }
      const { access_token, refresh_token, user } = result.data;
      setMerchantTokens(access_token, refresh_token);
      onLoginSuccess({
        userId: user.id, name: user.display_name || 'Merchant', phone: user.phone_e164,
        role: 'merchant', token: access_token, refreshToken: refresh_token,
      });
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not sign in. Try again.');
    } finally {
      setPending(false);
    }
  }

  const inputClass = 'mt-1.5 w-full rounded-xl border border-borderMuted bg-background px-3 py-2.5 text-sm';
  return (
    <main className="grid min-h-screen place-items-center bg-background p-4">
      <section className="w-full max-w-md rounded-2xl border border-borderMuted bg-surface p-6 shadow-card sm:p-8">
        <BrandLogo size={44} className="mb-4 rounded-xl" />
        <h1 className="text-2xl font-bold text-slateText-main">
          {changingPassword ? 'Set your password' : 'Sign in to Merchant Web'}
        </h1>
        <p className="mt-2 text-sm text-slateText-secondary">
          {changingPassword
            ? 'Choose a new password with at least 8 characters.'
            : 'Use the credentials issued by your Abashyaka team.'}
        </p>
        <form onSubmit={submit} className="mt-6 space-y-4" aria-busy={pending}>
          <label className="block text-sm font-semibold">
            Username
            <input className={inputClass} autoComplete="username" value={username} required
              maxLength={64} readOnly={changingPassword} onChange={e => setUsername(e.target.value)} />
          </label>
          {changingPassword ? (
            <>
              <label className="block text-sm font-semibold">
                New password
                <input className={inputClass} type="password" autoComplete="new-password" required
                  minLength={8} maxLength={72} value={newPassword} onChange={e => setNewPassword(e.target.value)} />
              </label>
              <label className="block text-sm font-semibold">
                Confirm new password
                <input className={inputClass} type="password" autoComplete="new-password" required
                  minLength={8} maxLength={72} value={confirmation} onChange={e => setConfirmation(e.target.value)} />
              </label>
            </>
          ) : (
            <label className="block text-sm font-semibold">
              Password
              <input className={inputClass} type="password" autoComplete="current-password" required
                maxLength={72} value={password} onChange={e => setPassword(e.target.value)} />
            </label>
          )}
          {error && <p role="alert" className="text-sm text-rose-700">{error}</p>}
          <button type="submit" disabled={pending}
            className="w-full rounded-xl bg-primary px-4 py-3 text-sm font-bold text-white disabled:opacity-60">
            {changingPassword ? 'Save password and sign in' : 'Sign in'}
          </button>
          {changingPassword && (
            <button type="button" disabled={pending}
              onClick={() => { setChangingPassword(false); setPassword(''); setNewPassword(''); setConfirmation(''); setError(''); }}
              className="text-sm font-semibold text-primary">Back to sign in</button>
          )}
        </form>
        {!changingPassword && <p className="mt-5 text-sm text-slateText-secondary">Need access or a reset? Contact the Abashyaka team.</p>}
      </section>
    </main>
  );
}
