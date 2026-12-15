'use client';

import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { ArrowRight, Lock, ShieldCheck, Smartphone, Zap } from 'lucide-react';
import { api, apiErrorMessage, envelopeData, getAccessToken, setAuthToken } from '@/lib/api';
import { useAppUI } from '@/lib/store';

function normalizePhone(raw: string): string {
  const digits = raw.replace(/\D/g, '');
  if (digits.length === 10) return `+91${digits}`;
  if (digits.length === 12 && digits.startsWith('91')) return `+${digits}`;
  if (raw.trim().startsWith('+')) return raw.trim();
  return `+91${digits}`;
}

export default function LoginPage() {
  const router = useRouter();
  const { t, toast } = useAppUI();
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
    const normalized = normalizePhone(phone);
    try {
      const res = await api.post('/auth/otp/request', { phone_e164: normalized });
      const data = envelopeData<{ challenge_id?: string }>(res as never);
      setChallengeId(data?.challenge_id);
      setStep('otp');
      toast(t('Verification code sent!', 'OTP ପଠାଯାଇଛି!'), 'success');
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not send the code. Please retry.'));
    } finally {
      setBusy(false);
    }
  }

  async function verify() {
    setBusy(true);
    setError('');
    const normalized = normalizePhone(phone);
    try {
      const res = await api.post('/auth/otp/verify', {
        phone_e164: normalized,
        otp_code: otp.trim(),
        challenge_id: challengeId,
      });
      envelopeData<Record<string, unknown>>(res as never);
      setAuthToken();
      toast(t('Signed in to Abashyaka!', 'ଆବଶ୍ୟକରେ ସ୍ୱାଗତ!'), 'success');
      router.push('/profile');
      router.refresh();
    } catch (err) {
      setError(apiErrorMessage(err, 'Invalid code. Please try again.'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-md px-4 py-12 sm:py-16">
      <div className="overflow-hidden rounded-3xl border border-teal-100/80 bg-white shadow-2xl dark:border-slate-800 dark:bg-[#0F1E2E]">
        {/* Metallic Teal Fluid Header */}
        <div className="glass-teal relative overflow-hidden px-6 py-7 text-center text-white">
          <svg
            aria-hidden="true"
            viewBox="0 0 1200 120"
            preserveAspectRatio="none"
            className="wave-track pointer-events-none absolute -bottom-1 left-0 h-10 w-[200%] opacity-20"
          >
            <path d="M0,40 C200,90 400,0 600,45 C800,90 1000,0 1200,40 L1200,120 L0,120 Z" fill="white" />
          </svg>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src="/customer/abashyaka_logo.png"
            alt="Abashyaka"
            className="mx-auto h-14 w-14 rounded-2xl bg-white p-1.5 shadow-md"
          />
          <h1 className="mt-3 text-xl font-extrabold tracking-tight">
            {step === 'otp' ? t('Verify OTP', 'OTP ଯାଞ୍ଚ କରନ୍ତୁ') : t('Sign in to Abashyaka', 'ଆବଶ୍ୟକରେ ସାଇନ୍ ଇନ୍ କରନ୍ତୁ')}
          </h1>
          <p className="mt-1 text-xs text-teal-100/90">
            {step === 'otp'
              ? `${t('Enter the 6-digit code sent to', 'ପଠାଯାଇଥିବା ୬-ଅଙ୍କ କୋଡ୍ ଦିଅନ୍ତୁ')} ${normalizePhone(phone)}`
              : t('Use your mobile number to continue', 'ଆଗକୁ ବଢ଼ିବାକୁ ଆପଣଙ୍କ ମୋବାଇଲ୍ ନମ୍ବର ଦିଅନ୍ତୁ')}
          </p>
        </div>

        <div className="p-6">
          {error && (
            <p className="mb-4 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs font-semibold text-rose-700 dark:border-rose-900/50 dark:bg-rose-950/40 dark:text-rose-200">
              {error}
            </p>
          )}

          {step === 'phone' ? (
            <form
              className="space-y-4"
              onSubmit={(e) => {
                e.preventDefault();
                void requestOtp();
              }}
            >
              <label className="block">
                <span className="mb-1.5 block text-xs font-bold text-slate-600 dark:text-slate-300">
                  {t('Mobile number', 'ମୋବାଇଲ୍ ନମ୍ବର')}
                </span>
                <div className="flex items-center overflow-hidden rounded-2xl border border-slate-200 bg-slate-50 focus-within:border-teal focus-within:bg-white dark:border-slate-700 dark:bg-[#09131E]">
                  <span className="flex items-center gap-1.5 border-r border-slate-200 px-3.5 py-3 text-sm font-extrabold text-slate-700 dark:border-slate-700 dark:text-slate-200">
                    🇮🇳 +91
                  </span>
                  <input
                    className="w-full bg-transparent px-3.5 py-3 text-sm font-semibold text-slate-900 outline-none dark:text-white"
                    placeholder="98765 43210"
                    inputMode="tel"
                    autoComplete="tel"
                    value={phone}
                    onChange={(e) => setPhone(e.target.value)}
                    required
                  />
                </div>
              </label>
              <button
                className="metallic-btn flex w-full items-center justify-center gap-2 rounded-full py-3 text-sm font-extrabold text-white disabled:opacity-50"
                disabled={busy || phone.replace(/\D/g, '').length < 10}
              >
                {busy ? t('Sending…', 'ପଠାଯାଉଛି…') : t('Send OTP', 'OTP ପଠାନ୍ତୁ')}
                <ArrowRight size={16} />
              </button>
            </form>
          ) : (
            <form
              className="space-y-4"
              onSubmit={(e) => {
                e.preventDefault();
                void verify();
              }}
            >
              <label className="block">
                <span className="mb-1.5 block text-xs font-bold text-slate-600 dark:text-slate-300">
                  {t('6-digit OTP', '୬-ଅଙ୍କ OTP')}
                </span>
                <input
                  className="w-full rounded-2xl border border-slate-200 bg-slate-50 px-4 py-3 text-center text-lg font-extrabold tracking-[0.4em] text-slate-900 outline-none focus:border-teal focus:bg-white dark:border-slate-700 dark:bg-[#09131E] dark:text-white"
                  placeholder="••••••"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  maxLength={6}
                  value={otp}
                  onChange={(e) => setOtp(e.target.value.replace(/\D/g, '').slice(0, 6))}
                  required
                />
              </label>
              <button
                className="metallic-btn w-full rounded-full py-3 text-sm font-extrabold text-white disabled:opacity-50"
                disabled={busy || otp.trim().length < 4}
              >
                {busy ? t('Verifying…', 'ଯାଞ୍ଚ ହେଉଛି…') : t('Verify & Sign in', 'ଯାଞ୍ଚ କରି ସାଇନ୍ ଇନ୍ କରନ୍ତୁ')}
              </button>
              <button
                type="button"
                className="flex w-full items-center justify-center gap-1.5 text-xs font-bold text-teal hover:underline"
                onClick={() => {
                  setStep('phone');
                  setOtp('');
                }}
              >
                <Smartphone size={13} /> {t('Use a different number', 'ଅନ୍ୟ ନମ୍ବର ବ୍ୟବହାର କରନ୍ତୁ')}
              </button>
            </form>
          )}

          {/* Trust Badges */}
          <div className="mt-6 grid grid-cols-3 gap-2 border-t border-slate-100 pt-4 text-center text-[11px] font-bold text-slate-500 dark:border-slate-800 dark:text-slate-400">
            <div className="flex flex-col items-center gap-1">
              <ShieldCheck size={16} className="text-teal" />
              <span>Secure Login</span>
            </div>
            <div className="flex flex-col items-center gap-1">
              <Zap size={16} className="text-teal" />
              <span>Quick &amp; Easy</span>
            </div>
            <div className="flex flex-col items-center gap-1">
              <Lock size={16} className="text-teal" />
              <span>Data Safe</span>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
