'use client';

import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { api, apiErrorMessage, envelopeData, getAccessToken, setAuthToken } from '@/lib/api';

export default function LoginPage() {
  const router = useRouter();
  const [phone, setPhone] = useState('');
  const [challengeId, setChallengeId] = useState<string | undefined>(undefined);
  const [otp, setOtp] = useState('');
  const [step, setStep] = useState<'phone' | 'otp'>('phone');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (getAccessToken()) router.replace('/profile');
  }, [router]);

  async function requestOtp() {
    setBusy(true);
    setError('');
    try {
      const res = await api.post('/auth/otp/request', { phone_e164: phone.trim() });
      const data = envelopeData<{ challenge_id?: string }>(res as never);
      setChallengeId(data?.challenge_id);
      setStep('otp');
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not send the code. Please retry.'));
    } finally {
      setBusy(false);
    }
  }

  async function verify() {
    setBusy(true);
    setError('');
    try {
      const res = await api.post('/auth/otp/verify', {
        phone_e164: phone.trim(),
        otp_code: otp.trim(),
        challenge_id: challengeId,
      });
      const data = envelopeData<{ access_token: string; refresh_token: string }>(res as never);
      if (!data?.access_token) throw new Error('Missing token');
      setAuthToken(data.access_token, data.refresh_token);
      router.push('/profile');
      router.refresh();
    } catch (err) {
      setError(apiErrorMessage(err, 'Invalid code. Please try again.'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-md px-4 py-16">
      <div className="rounded-card border border-teal-100 bg-white p-6 shadow-sm dark:border-slate-800 dark:bg-[#152232]">
        <h1 className="text-xl font-extrabold text-slate-900 dark:text-white">Sign in to Abashyaka</h1>
        <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">
          Use your mobile number — we will send a one-time code by SMS. Codes are never shown on screen.
        </p>
        {error && <p className="mt-4 rounded-lg bg-rose-50 px-3 py-2 text-sm text-rose-700">{error}</p>}
        {step === 'phone' ? (
          <form
            className="mt-5 space-y-3"
            onSubmit={(e) => {
              e.preventDefault();
              void requestOtp();
            }}
          >
            <label className="block">
              <span className="mb-1 block text-xs font-semibold text-slate-500">Mobile number</span>
              <input
                className="w-full rounded-lg border border-slate-300 px-3 py-2.5 text-sm outline-none focus:border-teal dark:border-slate-700 dark:bg-[#0B1320] dark:text-white"
                placeholder="+919000000000"
                inputMode="tel"
                autoComplete="tel"
                value={phone}
                onChange={(e) => setPhone(e.target.value)}
                required
              />
            </label>
            <button
              className="w-full rounded-full bg-teal py-2.5 text-sm font-extrabold text-white hover:bg-teal-deep disabled:opacity-50"
              disabled={busy || phone.trim().length < 10}
            >
              {busy ? 'Sending…' : 'Send code'}
            </button>
          </form>
        ) : (
          <form
            className="mt-5 space-y-3"
            onSubmit={(e) => {
              e.preventDefault();
              void verify();
            }}
          >
            <label className="block">
              <span className="mb-1 block text-xs font-semibold text-slate-500">One-time code sent to {phone}</span>
              <input
                className="w-full rounded-lg border border-slate-300 px-3 py-2.5 text-sm tracking-widest outline-none focus:border-teal dark:border-slate-700 dark:bg-[#0B1320] dark:text-white"
                placeholder="Enter code"
                inputMode="numeric"
                autoComplete="one-time-code"
                value={otp}
                onChange={(e) => setOtp(e.target.value)}
                required
              />
            </label>
            <button
              className="w-full rounded-full bg-teal py-2.5 text-sm font-extrabold text-white hover:bg-teal-deep disabled:opacity-50"
              disabled={busy || otp.trim().length < 4}
            >
              {busy ? 'Verifying…' : 'Verify & sign in'}
            </button>
            <button
              type="button"
              className="w-full text-sm font-semibold text-teal hover:underline"
              onClick={() => {
                setStep('phone');
                setOtp('');
              }}
            >
              Use a different number
            </button>
          </form>
        )}
        <p className="mt-4 text-xs text-slate-400">
          By continuing you agree to receive order updates by SMS/push. Marketing messages respect your notification
          preferences.
        </p>
      </div>
    </div>
  );
}
