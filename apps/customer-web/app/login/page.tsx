'use client';

import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import {
  ArrowRight,
  BellRing,
  CheckCircle2,
  Compass,
  Loader2,
  Lock,
  MapPin,
  ShieldCheck,
  Smartphone,
  Zap,
} from 'lucide-react';
import { api, apiErrorMessage, envelopeData, getAccessToken, setAuthToken } from '@/lib/api';
import { revalidateServiceability, type ServiceabilityCheckResult } from '@/lib/data';
import { useAppUI } from '@/lib/store';

type DistrictOption = {
  id: string;
  name: string;
  localities: Array<{
    id: string;
    name: string;
    pin_codes?: string[];
  }>;
};

function normalizePhone(raw: string): string {
  const digits = raw.replace(/\D/g, '');
  if (digits.length === 10) return `+91${digits}`;
  if (digits.length === 12 && digits.startsWith('91')) return `+${digits}`;
  if (raw.trim().startsWith('+')) return raw.trim();
  return `+91${digits}`;
}

export default function LoginPage() {
  const router = useRouter();
  const { t, toast, location, serviceabilityVerified, updateLocation } = useAppUI();

  const [pin, setPin] = useState(location.pinCode ?? '');
  const [districts, setDistricts] = useState<DistrictOption[]>([]);
  const [checkingArea, setCheckingArea] = useState(false);
  const [areaResult, setAreaResult] = useState<ServiceabilityCheckResult | null>(null);
  const [notifyPhone, setNotifyPhone] = useState('');
  const [consent, setConsent] = useState(false);
  const [notifySent, setNotifySent] = useState(false);

  const [phone, setPhone] = useState('');
  const [challengeId, setChallengeId] = useState<string | undefined>(undefined);
  const [otp, setOtp] = useState('');
  const [step, setStep] = useState<'phone' | 'otp'>('phone');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (getAccessToken()) router.replace('/profile');
  }, [router]);

  useEffect(() => {
    if (serviceabilityVerified) return;
    let cancelled = false;
    const timer = setTimeout(() => {
      void (async () => {
        try {
          const res = await api.get('/serviceability/locations', {
            params: { active_only: 'true', ...(pin.trim().length === 6 ? { pin_code: pin.trim() } : {}) },
          });
          const data = envelopeData<DistrictOption[]>(res as never);
          if (!cancelled && Array.isArray(data)) setDistricts(data);
        } catch {
          // optional
        }
      })();
    }, 0);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [serviceabilityVerified, pin]);

  async function checkArea(payload: {
    pin_code?: string;
    locality_id?: string;
    latitude?: number;
    longitude?: number;
  }) {
    setCheckingArea(true);
    setError('');
    setNotifySent(false);
    try {
      const data = await revalidateServiceability(payload);
      setAreaResult(data);
      if (data.status === 'active' && data.locality_name && data.district_name) {
        updateLocation({
          city: data.district_name,
          locality: data.locality_name,
          localityId: data.locality_id,
          pinCode: data.pin_code || payload.pin_code || location.pinCode,
          categories: data.enabled_categories,
          verified: true,
        });
        toast(
          t(
            `Service verified in ${data.locality_name}, ${data.district_name}`,
            `${data.locality_name}, ${data.district_name} ଯାଞ୍ଚ ହୋଇଛି`,
          ),
          'success',
        );
      }
    } catch (err) {
      setError(apiErrorMessage(err, t('Unable to verify location right now.', 'ଏବେ ସ୍ଥାନ ଯାଞ୍ଚ ହୋଇପାରିଲା ନାହିଁ।')));
    } finally {
      setCheckingArea(false);
    }
  }

  function detectGps() {
    if (typeof navigator === 'undefined' || !navigator.geolocation) {
      setError(t('GPS is not supported in this browser.', 'ଏହି ବ୍ରାଉଜରରେ GPS ସମର୍ଥିତ ନୁହେଁ।'));
      return;
    }
    setCheckingArea(true);
    setError('');
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        void checkArea({
          latitude: pos.coords.latitude,
          longitude: pos.coords.longitude,
          ...(pin.trim().length === 6 ? { pin_code: pin.trim() } : {}),
        });
      },
      () => {
        setCheckingArea(false);
        setError(
          t(
            'GPS permission was denied. Enter your 6-digit PIN code or pick an active locality below.',
            'GPS ଅନୁମତି ମିଳିଲା ନାହିଁ। ଦୟାକରି ୬-ଅଙ୍କ ପିନ୍ କିମ୍ବା ସକ୍ରିୟ ଅଞ୍ଚଳ ବାଛନ୍ତୁ।',
          ),
        );
      },
      { enableHighAccuracy: false, timeout: 8000 },
    );
  }

  async function submitNotify() {
    if (!consent) {
      setError(t('Please tick the consent box to receive launch updates.', 'ସୂଚନା ପାଇବାକୁ ସମ୍ମତି ବକ୍ସରେ ଟିକ୍ କରନ୍ତୁ।'));
      return;
    }
    if (!notifyPhone.trim()) {
      setError(t('Enter your mobile number for launch notification.', 'ଆପଣଙ୍କ ମୋବାଇଲ୍ ନମ୍ବର ଦିଅନ୍ତୁ।'));
      return;
    }
    setCheckingArea(true);
    setError('');
    try {
      await api.post('/serviceability/notify-interest', {
        pin_code: areaResult?.pin_code || pin.trim(),
        locality_name: areaResult?.locality_name || '',
        district_name: areaResult?.district_name || '',
        notification_phone: normalizePhone(notifyPhone),
        consent_given: true,
      });
      setNotifySent(true);
      toast(t('Saved! We will notify you at launch.', 'ସେଭ୍ ହୋଇଛି! ଆରମ୍ଭ ହେଲେ ଜଣାଇବୁ।'), 'success');
    } catch (err) {
      setError(apiErrorMessage(err, t('Could not save notification request.', 'ସୂଚନା ଅନୁରୋଧ ସେଭ୍ ହୋଇପାରିଲା ନାହିଁ।')));
    } finally {
      setCheckingArea(false);
    }
  }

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

  function handleGoogleSignIn() {
    const clientId = process.env.NEXT_PUBLIC_GOOGLE_CLIENT_ID;
    if (!clientId) {
      toast(
        t(
          'Google sign-in will be enabled once Web OAuth client ID is configured. Use mobile OTP for now.',
          'Google ସାଇନ୍ ଇନ୍ ଶୀଘ୍ର ଉପଲବ୍ଧ ହେବ। ଏବେ ମୋବାଇଲ୍ OTP ବ୍ୟବହାର କରନ୍ତୁ।',
        ),
        'info',
      );
      return;
    }
    toast(t('Use mobile OTP to sign in.', 'ଦୟାକରି ମୋବାଇଲ୍ OTP ବ୍ୟବହାର କରନ୍ତୁ।'), 'info');
  }

  const activeLocalities = districts.flatMap((d) =>
    (d.localities ?? []).map((l) => ({ ...l, district: d.name })),
  );

  return (
    <div className="mx-auto max-w-md px-4 py-10 pb-24 sm:py-14">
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
            {step === 'otp'
              ? t('Verify OTP', 'OTP ଯାଞ୍ଚ କରନ୍ତୁ')
              : t('Sign in to Abashyaka', 'ଆବଶ୍ୟକରେ ସାଇନ୍ ଇନ୍ କରନ୍ତୁ')}
          </h1>
          <p className="mt-1 text-xs text-teal-100/90">
            {!serviceabilityVerified
              ? t('Verify your service area before customer sign-in', 'ସାଇନ୍ ଇନ୍ ପୂର୍ବରୁ ଆପଣଙ୍କ ସେବା ଅଞ୍ଚଳ ଯାଞ୍ଚ କରନ୍ତୁ')
              : step === 'otp'
                ? `${t('Enter the 6-digit code sent to', 'ପଠାଯାଇଥିବା ୬-ଅଙ୍କ କୋଡ୍ ଦିଅନ୍ତୁ')} ${normalizePhone(phone)}`
                : t('Use your mobile number or Google account to continue', 'ଆଗକୁ ବଢ଼ିବାକୁ ମୋବାଇଲ୍ ନମ୍ବର ଦିଅନ୍ତୁ')}
          </p>
        </div>

        <div className="p-6">
          {error && (
            <p className="mb-4 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs font-semibold text-rose-700 dark:border-rose-900/50 dark:bg-rose-950/40 dark:text-rose-200">
              {error}
            </p>
          )}

          {/* Phase 8B Pre-Login Serviceability Gate */}
          {!serviceabilityVerified ? (
            <div className="space-y-4">
              {areaResult?.status === 'coming_soon' ||
              areaResult?.status === 'unavailable' ||
              areaResult?.status === 'outside_service_area' ? (
                <div className="rounded-2xl border border-amber-200 bg-amber-50/75 p-4 dark:border-amber-800/40 dark:bg-amber-950/25">
                  <div className="flex items-start gap-3">
                    <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-2xl bg-amber-400/20 text-amber-700 dark:text-amber-300">
                      <BellRing size={20} />
                    </span>
                    <div>
                      <h2 className="text-sm font-extrabold text-slate-900 dark:text-white">
                        {t("We're on our way!", 'ଆମେ ଶୀଘ୍ର ଆସୁଛୁ!')}
                      </h2>
                      <p className="mt-0.5 text-xs text-slate-600 dark:text-slate-300">
                        {areaResult.message ||
                          t(
                            'Abashyaka has not launched in this location yet. Leave your mobile number to get notified when we arrive!',
                            'ଏହି ଅଞ୍ଚଳରେ ସେବା ଏବେ ଆରମ୍ଭ ହୋଇନାହିଁ। ଆରମ୍ଭ ହେଲେ ସୂଚନା ପାଇବାକୁ ନମ୍ବର ଦିଅନ୍ତୁ!',
                          )}
                      </p>
                    </div>
                  </div>

                  {notifySent ? (
                    <p className="mt-3 flex items-center gap-2 rounded-xl bg-emerald-500/15 px-3 py-2 text-xs font-bold text-emerald-700 dark:text-emerald-300">
                      <CheckCircle2 size={16} />
                      {t('Saved! You will be notified at launch.', 'ସେଭ୍ ହୋଇଛି! ଆରମ୍ଭ ହେଲେ ଜଣାଯିବ।')}
                    </p>
                  ) : (
                    <div className="mt-3 space-y-2.5">
                      <input
                        type="tel"
                        value={notifyPhone}
                        onChange={(e) => setNotifyPhone(e.target.value)}
                        placeholder={t('Mobile number (+91...)', 'ମୋବାଇଲ୍ ନମ୍ବର')}
                        className="w-full rounded-xl border border-amber-200 bg-white px-3 py-2 text-sm text-slate-900 outline-none focus:border-teal dark:border-slate-700 dark:bg-[#09131E] dark:text-white"
                      />
                      <label className="flex items-start gap-2 text-xs text-slate-600 dark:text-slate-300">
                        <input
                          type="checkbox"
                          checked={consent}
                          onChange={(e) => setConsent(e.target.checked)}
                          className="mt-0.5 rounded accent-teal"
                        />
                        <span>
                          {t(
                            'Notify me when Abashyaka launches in my area.',
                            'ମୋ ଅଞ୍ଚଳରେ ଆରମ୍ଭ ହେଲେ ମୋତେ ସୂଚନା ଦିଅନ୍ତୁ।',
                          )}
                        </span>
                      </label>
                      <button
                        type="button"
                        disabled={checkingArea}
                        onClick={() => void submitNotify()}
                        className="w-full rounded-xl bg-teal-deep py-2 text-xs font-bold text-white transition hover:bg-teal"
                      >
                        {t('Notify Me at Launch', 'ଆରମ୍ଭ ହେଲେ ଜଣାନ୍ତୁ')}
                      </button>
                    </div>
                  )}

                  <button
                    type="button"
                    onClick={() => {
                      setAreaResult(null);
                      setError('');
                    }}
                    className="mt-3 w-full text-center text-xs font-bold text-teal hover:underline"
                  >
                    {t('Change location / Try another PIN', 'ଅନ୍ୟ ପିନ୍ କୋଡ୍ ଚେଷ୍ଟା କରନ୍ତୁ')}
                  </button>
                </div>
              ) : (
                <>
                  <div className="flex gap-2">
                    <div className="relative flex-1">
                      <MapPin size={16} className="absolute left-3.5 top-1/2 -translate-y-1/2 text-teal" />
                      <input
                        type="text"
                        inputMode="numeric"
                        maxLength={6}
                        value={pin}
                        onChange={(e) => setPin(e.target.value.replace(/\D/g, '').slice(0, 6))}
                        placeholder={t('Enter 6-digit PIN code', '୬-ଅଙ୍କ ପିନ୍ କୋଡ୍ ଦିଅନ୍ତୁ')}
                        className="w-full rounded-2xl border border-slate-200 bg-slate-50 py-2.5 pl-10 pr-3 text-sm font-semibold text-slate-900 outline-none focus:border-teal focus:bg-white dark:border-slate-700 dark:bg-[#09131E] dark:text-white"
                      />
                    </div>
                    <button
                      type="button"
                      disabled={checkingArea || pin.trim().length !== 6}
                      onClick={() => void checkArea({ pin_code: pin.trim() })}
                      className="metallic-btn rounded-2xl px-4 py-2.5 text-xs font-bold text-white disabled:opacity-50"
                    >
                      {checkingArea ? <Loader2 size={15} className="animate-spin" /> : t('Check', 'ଯାଞ୍ଚ')}
                    </button>
                  </div>

                  <button
                    type="button"
                    disabled={checkingArea}
                    onClick={detectGps}
                    className="flex w-full items-center justify-center gap-2 rounded-2xl border border-teal/30 bg-teal-50/70 px-4 py-2.5 text-xs font-bold text-teal-deep transition hover:bg-teal-50 dark:border-teal/40 dark:bg-teal/15 dark:text-teal-100"
                  >
                    <Compass size={15} />
                    {t('Use my current GPS location', 'ମୋର ବର୍ତ୍ତମାନର GPS ଅବସ୍ଥାନ ବ୍ୟବହାର କରନ୍ତୁ')}
                  </button>

                  {areaResult?.status === 'ambiguous_pin' && areaResult.matching_localities && (
                    <div className="space-y-1.5 rounded-2xl border border-teal/25 bg-teal-50/60 p-3 dark:border-teal/30 dark:bg-teal/10">
                      <p className="text-[11px] font-bold uppercase text-teal-deep dark:text-teal-200">
                        {t('Select your locality', 'ଆପଣଙ୍କ ଅଞ୍ଚଳ ବାଛନ୍ତୁ')}
                      </p>
                      {areaResult.matching_localities.map((m) => (
                        <button
                          key={m.locality_id}
                          type="button"
                          onClick={() => void checkArea({ locality_id: m.locality_id, pin_code: pin.trim() })}
                          className="flex w-full items-center justify-between rounded-xl border border-teal-100 bg-white px-3 py-2 text-left text-xs font-bold text-slate-800 hover:border-teal dark:border-slate-700 dark:bg-[#152536] dark:text-white"
                        >
                          <span>{m.locality_name} · {m.district_name}</span>
                          <CheckCircle2 size={14} className="text-teal" />
                        </button>
                      ))}
                    </div>
                  )}

                  {activeLocalities.length > 0 && (
                    <div>
                      <p className="mb-1.5 text-[11px] font-bold uppercase tracking-wider text-slate-400">
                        {t('Or select an active area', 'କିମ୍ବା ସକ୍ରିୟ ଅଞ୍ଚଳ ବାଛନ୍ତୁ')}
                      </p>
                      <div className="grid gap-1.5">
                        {activeLocalities.slice(0, 6).map((loc) => (
                          <button
                            key={loc.id}
                            type="button"
                            onClick={() =>
                              void checkArea({
                                locality_id: loc.id,
                                ...(loc.pin_codes?.[0] ? { pin_code: loc.pin_codes[0] } : {}),
                              })
                            }
                            className="flex items-center justify-between rounded-xl border border-slate-200/80 bg-slate-50/70 px-3 py-2 text-left text-xs font-bold text-slate-800 transition hover:border-teal dark:border-slate-700 dark:bg-[#152536] dark:text-white"
                          >
                            <span>
                              {loc.name} · <span className="font-normal text-slate-500 dark:text-slate-400">{loc.district}</span>
                              {loc.pin_codes?.length ? ` (${loc.pin_codes[0]})` : ''}
                            </span>
                            <ArrowRight size={13} className="text-teal" />
                          </button>
                        ))}
                      </div>
                    </div>
                  )}
                </>
              )}
            </div>
          ) : (
            <>
              {/* Verified Area Chip */}
              <div className="mb-4 flex items-center justify-between rounded-2xl border border-emerald-200/80 bg-emerald-50/60 px-3.5 py-2 text-xs dark:border-emerald-800/40 dark:bg-emerald-950/25">
                <span className="flex items-center gap-1.5 font-bold text-emerald-800 dark:text-emerald-200">
                  <CheckCircle2 size={14} className="text-emerald-600" />
                  {location.locality}, {location.city}
                  {location.pinCode ? ` · ${location.pinCode}` : ''}
                </span>
                <button
                  type="button"
                  onClick={() => {
                    updateLocation({ ...location, verified: false });
                    setAreaResult(null);
                  }}
                  className="font-bold text-teal hover:underline"
                >
                  {t('Change', 'ବଦଳାନ୍ତୁ')}
                </button>
              </div>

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

                  <div className="relative flex items-center py-1">
                    <div className="flex-grow border-t border-slate-200 dark:border-slate-700" />
                    <span className="mx-3 shrink text-[11px] font-bold uppercase text-slate-400">OR</span>
                    <div className="flex-grow border-t border-slate-200 dark:border-slate-700" />
                  </div>

                  <button
                    type="button"
                    onClick={handleGoogleSignIn}
                    className="flex w-full items-center justify-center gap-2.5 rounded-full border border-slate-200 bg-white py-2.5 text-sm font-bold text-slate-800 shadow-sm transition hover:bg-slate-50 dark:border-slate-700 dark:bg-[#152536] dark:text-white dark:hover:bg-slate-800"
                  >
                    <svg viewBox="0 0 24 24" className="h-4 w-4" aria-hidden="true">
                      <path
                        fill="#4285F4"
                        d="M23.745 12.27c0-.7-.06-1.4-.19-2.07H12v4.51h6.6c-.29 1.52-1.14 2.82-2.4 3.68v3.05h3.88c2.27-2.09 3.665-5.17 3.665-9.17Z"
                      />
                      <path
                        fill="#34A853"
                        d="M12 24c3.24 0 5.95-1.08 7.93-2.91l-3.88-3.05c-1.08.72-2.45 1.16-4.05 1.16-3.12 0-5.77-2.11-6.72-4.96H1.29v3.14C3.26 21.3 7.31 24 12 24Z"
                      />
                      <path
                        fill="#FBBC05"
                        d="M5.28 14.24c-.24-.72-.38-1.49-.38-2.24s.14-1.52.38-2.24V6.62H1.29C.47 8.24 0 10.06 0 12s.47 3.76 1.29 5.38l3.99-3.14Z"
                      />
                      <path
                        fill="#EA4335"
                        d="M12 4.75c1.77 0 3.35.61 4.6 1.8l3.42-3.42C17.95 1.19 15.24 0 12 0 7.31 0 3.26 2.7 1.29 6.62l3.99 3.14c.95-2.85 3.6-4.96 6.72-4.96Z"
                      />
                    </svg>
                    {t('Continue with Google', 'Google ସହିତ ଜାରି ରଖନ୍ତୁ')}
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
            </>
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
