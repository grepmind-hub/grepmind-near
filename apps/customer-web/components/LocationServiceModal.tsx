'use client';

import { useEffect, useState } from 'react';
import {
  BellRing,
  CheckCircle2,
  Compass,
  Loader2,
  MapPin,
  Search,
  Sparkles,
  X,
} from 'lucide-react';
import { api, apiErrorMessage, envelopeData } from '@/lib/api';
import { useAppUI } from '@/lib/store';

type LocalityOption = {
  id: string;
  name: string;
  delivery_enabled: boolean;
  pin_codes?: string[];
  launch_status?: string;
};

type DistrictOption = {
  id: string;
  name: string;
  localities: LocalityOption[];
};

type CheckResponse = {
  status: 'active' | 'coming_soon' | 'unavailable' | 'outside_service_area' | 'ambiguous_pin';
  serviceable?: boolean;
  locality_id?: string;
  locality_name?: string;
  district_name?: string;
  pin_code?: string;
  message?: string;
  odia_message?: string;
  enabled_categories?: Record<string, boolean>;
  matching_localities?: Array<{
    locality_id: string;
    locality_name: string;
    district_name: string;
    pin_codes?: string[];
  }>;
};

export function LocationServiceModal() {
  const { locationModalOpen, setLocationModalOpen, location, updateLocation, toast, t } = useAppUI();
  const [pin, setPin] = useState(location.pinCode ?? '');
  const [searchQuery, setSearchQuery] = useState('');
  const [districts, setDistricts] = useState<DistrictOption[]>([]);
  const [loadingList, setLoadingList] = useState(false);
  const [checking, setChecking] = useState(false);
  const [checkResult, setCheckResult] = useState<CheckResponse | null>(null);
  const [notifyPhone, setNotifyPhone] = useState('');
  const [consent, setConsent] = useState(false);
  const [notifySent, setNotifySent] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!locationModalOpen) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setLocationModalOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [locationModalOpen, setLocationModalOpen]);

  useEffect(() => {
    if (!locationModalOpen) return;
    let cancelled = false;
    const timer = setTimeout(() => {
      setError('');
      setCheckResult(null);
      setNotifySent(false);
      setLoadingList(true);
      void (async () => {
        try {
          const res = await api.get('/serviceability/locations', {
            params: { active_only: 'true', ...(pin.trim().length === 6 ? { pin_code: pin.trim() } : {}) },
          });
          const data = envelopeData<DistrictOption[]>(res as never);
          if (!cancelled && Array.isArray(data)) setDistricts(data);
        } catch {
          // fallback empty list
        } finally {
          if (!cancelled) setLoadingList(false);
        }
      })();
    }, 0);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [locationModalOpen, pin]);

  if (!locationModalOpen) return null;

  async function runCheck(payload: { pin_code?: string; locality_id?: string; latitude?: number; longitude?: number }) {
    setChecking(true);
    setError('');
    setNotifySent(false);
    try {
      const res = await api.post('/serviceability/check', payload);
      const data = envelopeData<CheckResponse>(res as never);
      setCheckResult(data);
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
            `Location set to ${data.locality_name}, ${data.district_name}`,
            `${data.locality_name}, ${data.district_name} ଚୟନ କରାଗଲା`,
          ),
          'success',
        );
        setLocationModalOpen(false);
      }
    } catch (err) {
      setError(apiErrorMessage(err, t('Unable to verify location right now.', 'ଏବେ ସ୍ଥାନ ଯାଞ୍ଚ ହୋଇପାରିଲା ନାହିଁ।')));
    } finally {
      setChecking(false);
    }
  }

  function detectGps() {
    if (typeof navigator === 'undefined' || !navigator.geolocation) {
      setError(t('GPS is not supported in this browser.', 'ଏହି ବ୍ରାଉଜରରେ GPS ସମର୍ଥିତ ନୁହେଁ।'));
      return;
    }
    setChecking(true);
    setError('');
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        void runCheck({
          latitude: pos.coords.latitude,
          longitude: pos.coords.longitude,
          ...(pin.trim().length === 6 ? { pin_code: pin.trim() } : {}),
        });
      },
      () => {
        setChecking(false);
        setError(
          t(
            'Location access was denied. Enter your 6-digit PIN code or pick an active area below.',
            'ଲୋକେସନ୍ ଅନୁମତି ମିଳିଲା ନାହିଁ। ଦୟାକରି ୬-ଅଙ୍କ ପିନ୍ କିମ୍ବା ଅଞ୍ଚଳ ବାଛନ୍ତୁ।',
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
    setChecking(true);
    setError('');
    try {
      await api.post('/serviceability/notify-interest', {
        pin_code: checkResult?.pin_code || pin.trim(),
        locality_name: checkResult?.locality_name || '',
        district_name: checkResult?.district_name || '',
        notification_phone: notifyPhone.trim(),
        consent_given: true,
      });
      setNotifySent(true);
      toast(t('We will notify you when Abashyaka launches here!', 'ଆରମ୍ଭ ହେଲେ ଆମେ ଆପଣଙ୍କୁ ଜଣାଇବୁ!'), 'success');
    } catch (err) {
      setError(apiErrorMessage(err, t('Could not save notification request.', 'ସୂଚନା ଅନୁରୋଧ ସେଭ୍ ହୋଇପାରିଲା ନାହିଁ।')));
    } finally {
      setChecking(false);
    }
  }

  const flatLocalities = districts.flatMap((d) =>
    (d.localities ?? []).map((l) => ({
      ...l,
      district: d.name,
    })),
  ).filter((l) => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) return true;
    return (
      l.name.toLowerCase().includes(q) ||
      l.district.toLowerCase().includes(q) ||
      (l.pin_codes ?? []).some((p) => p.includes(q))
    );
  });

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-sm"
      role="dialog"
      aria-modal="true"
      aria-label={t('Choose service location', 'ସେବା ସ୍ଥାନ ବାଛନ୍ତୁ')}
      onClick={() => setLocationModalOpen(false)}
    >
      <div
        className="animate-scale-in relative max-h-[88vh] w-full max-w-lg overflow-hidden rounded-3xl border border-teal-100/80 bg-white shadow-2xl dark:border-slate-700 dark:bg-[#0F1E2E]"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Metallic Teal Header */}
        <div className="glass-teal relative px-6 py-5 text-white">
          <button
            type="button"
            aria-label="Close location modal"
            onClick={() => setLocationModalOpen(false)}
            className="absolute right-4 top-4 rounded-full bg-white/15 p-1.5 text-white transition hover:bg-white/25"
          >
            <X size={18} />
          </button>
          <div className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-teal-100">
            <Sparkles size={14} /> {t('Service Area Check', 'ସେବା ଅଞ୍ଚଳ ଯାଞ୍ଚ')}
          </div>
          <h2 className="mt-1 text-xl font-extrabold">
            {t('Where should we serve you?', 'ଆପଣ କେଉଁ ଅଞ୍ଚଳରେ ସେବା ଚାହୁଁଛନ୍ତି?')}
          </h2>
          <p className="mt-0.5 text-xs text-teal-100/90">
            {t('Currently serving:', 'ବର୍ତ୍ତମାନର ସ୍ଥାନ:')}{' '}
            <strong className="text-white">
              {location.locality}, {location.city}
              {location.pinCode ? ` (${location.pinCode})` : ''}
            </strong>
          </p>
        </div>

        <div className="max-h-[65vh] space-y-4 overflow-y-auto p-6">
          {/* PIN + GPS Bar */}
          <div className="flex flex-col gap-2 sm:flex-row">
            <div className="relative flex-1">
              <MapPin size={16} className="absolute left-3.5 top-1/2 -translate-y-1/2 text-teal" />
              <input
                type="text"
                inputMode="numeric"
                maxLength={6}
                value={pin}
                onChange={(e) => setPin(e.target.value.replace(/\D/g, '').slice(0, 6))}
                placeholder={t('Enter 6-digit PIN code', '୬-ଅଙ୍କ ପିନ୍ କୋଡ୍ ଦିଅନ୍ତୁ')}
                className="w-full rounded-2xl border border-teal-100 bg-slate-50 py-2.5 pl-10 pr-3 text-sm font-semibold text-slate-900 outline-none transition focus:border-teal focus:bg-white dark:border-slate-700 dark:bg-[#09131E] dark:text-white"
              />
            </div>
            <button
              type="button"
              disabled={checking || pin.trim().length !== 6}
              onClick={() => void runCheck({ pin_code: pin.trim() })}
              className="metallic-btn rounded-2xl px-5 py-2.5 text-sm font-bold text-white disabled:opacity-50"
            >
              {checking ? <Loader2 size={16} className="mx-auto animate-spin" /> : t('Verify PIN', 'ଯାଞ୍ଚ କରନ୍ତୁ')}
            </button>
          </div>

          <button
            type="button"
            disabled={checking}
            onClick={detectGps}
            className="flex w-full items-center justify-center gap-2 rounded-2xl border border-teal/30 bg-teal-50/70 px-4 py-2.5 text-sm font-bold text-teal-deep transition hover:bg-teal-50 dark:border-teal/40 dark:bg-teal/15 dark:text-teal-100"
          >
            <Compass size={16} />
            {t('Use my current GPS location', 'ମୋର ବର୍ତ୍ତମାନର GPS ଅବସ୍ଥାନ ବ୍ୟବହାର କରନ୍ତୁ')}
          </button>

          {error && (
            <p className="rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs font-semibold text-rose-700 dark:border-rose-900/50 dark:bg-rose-950/40 dark:text-rose-200">
              {error}
            </p>
          )}

          {/* Ambiguous PIN Matches */}
          {checkResult?.status === 'ambiguous_pin' && checkResult.matching_localities && (
            <div className="rounded-2xl border border-teal/25 bg-teal-50/50 p-4 dark:border-teal/30 dark:bg-teal/10">
              <p className="text-xs font-bold uppercase tracking-wide text-teal-deep dark:text-teal-200">
                {t('Multiple localities share this PIN — pick yours', 'ଏହି ପିନ୍‌ରେ ଏକାଧିକ ଅଞ୍ଚଳ ଅଛି — ବାଛନ୍ତୁ')}
              </p>
              <div className="mt-2.5 space-y-2">
                {checkResult.matching_localities.map((m) => (
                  <button
                    key={m.locality_id}
                    type="button"
                    onClick={() => void runCheck({ locality_id: m.locality_id, pin_code: pin.trim() })}
                    className="flex w-full items-center justify-between rounded-xl border border-teal-100 bg-white px-3.5 py-2.5 text-left text-sm font-bold text-slate-800 transition hover:border-teal dark:border-slate-700 dark:bg-[#152536] dark:text-white"
                  >
                    <span>
                      {m.locality_name}{' '}
                      <span className="font-normal text-slate-500 dark:text-slate-400">· {m.district_name}</span>
                    </span>
                    <CheckCircle2 size={16} className="text-teal" />
                  </button>
                ))}
              </div>
            </div>
          )}

          {/* Coming Soon / Unavailable + Notify Me */}
          {(checkResult?.status === 'coming_soon' ||
            checkResult?.status === 'unavailable' ||
            checkResult?.status === 'outside_service_area') && (
            <div className="rounded-2xl border border-amber-200 bg-amber-50/70 p-4 dark:border-amber-800/40 dark:bg-amber-950/25">
              <div className="flex items-start gap-3">
                <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-2xl bg-amber-400/20 text-amber-700 dark:text-amber-300">
                  <BellRing size={20} />
                </span>
                <div>
                  <h3 className="text-sm font-extrabold text-slate-900 dark:text-white">
                    {t("We're on our way!", 'ଆମେ ଶୀଘ୍ର ଆସୁଛୁ!')}
                  </h3>
                  <p className="mt-0.5 text-xs text-slate-600 dark:text-slate-300">
                    {checkResult.message ||
                      t(
                        'Abashyaka has not launched in this PIN code yet. Leave your number to get notified first!',
                        'ଆବଶ୍ୟକ ଏବେ ଏହି ପିନ୍ କୋଡ୍‌ରେ ଆରମ୍ଭ ହୋଇନାହିଁ। ଆରମ୍ଭ ହେଲେ ସୂଚନା ପାଇବାକୁ ନମ୍ବର ଦିଅନ୍ତୁ!',
                      )}
                  </p>
                </div>
              </div>

              {notifySent ? (
                <p className="mt-3 flex items-center gap-2 rounded-xl bg-emerald-500/15 px-3 py-2 text-xs font-bold text-emerald-700 dark:text-emerald-300">
                  <CheckCircle2 size={16} />
                  {t('Saved! You will be notified at launch.', 'ସେଭ୍ ହୋଇଛି! ଆରମ୍ଭ ହେଲେ ଆପଣଙ୍କୁ ଜଣାଯିବ।')}
                </p>
              ) : (
                <div className="mt-3 space-y-2.5">
                  <input
                    type="tel"
                    value={notifyPhone}
                    onChange={(e) => setNotifyPhone(e.target.value)}
                    placeholder={t('Mobile number (+91...)', 'ମୋବାଇଲ୍ ନମ୍ବର (+91...)')}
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
                        'ମୋ ଅଞ୍ଚଳରେ ଆବଶ୍ୟକ ଆରମ୍ଭ ହେଲେ ମୋତେ ସୂଚନା ଦିଅନ୍ତୁ।',
                      )}
                    </span>
                  </label>
                  <button
                    type="button"
                    disabled={checking}
                    onClick={() => void submitNotify()}
                    className="w-full rounded-xl bg-teal-deep py-2 text-xs font-bold text-white transition hover:bg-teal"
                  >
                    {t('Notify Me at Launch', 'ଆରମ୍ଭ ହେଲେ ଜଣାନ୍ତୁ')}
                  </button>
                </div>
              )}
            </div>
          )}

          {/* Active Service Localities List */}
          <div>
            <div className="mb-2 flex items-center justify-between">
              <p className="text-xs font-extrabold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                {t('Enabled Service Areas', 'ସକ୍ରିୟ ସେବା ଅଞ୍ଚଳ')}
              </p>
              <span className="text-[11px] font-semibold text-teal">{flatLocalities.length} active</span>
            </div>

            <div className="relative mb-2.5">
              <Search size={14} className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
              <input
                type="text"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder={t('Filter locality, district or PIN…', 'ଅଞ୍ଚଳ, ଜିଲ୍ଲା କିମ୍ବା ପିନ୍ ଖୋଜନ୍ତୁ…')}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 py-2 pl-9 pr-3 text-xs text-slate-800 outline-none focus:border-teal dark:border-slate-700 dark:bg-[#09131E] dark:text-white"
              />
            </div>

            {loadingList ? (
              <div className="space-y-2">
                {[0, 1].map((i) => (
                  <div key={i} className="h-12 animate-pulse rounded-xl bg-slate-100 dark:bg-slate-800" />
                ))}
              </div>
            ) : flatLocalities.length === 0 ? (
              <p className="rounded-xl bg-slate-50 p-4 text-center text-xs text-slate-500 dark:bg-slate-800/50 dark:text-slate-400">
                {t('No enabled localities match that filter.', 'କୌଣସି ସକ୍ରିୟ ଅଞ୍ଚଳ ମିଳିଲା ନାହିଁ।')}
              </p>
            ) : (
              <div className="grid gap-2">
                {flatLocalities.map((loc) => {
                  const selected = loc.name.toLowerCase() === location.locality.toLowerCase();
                  const pinsText = (loc.pin_codes ?? []).join(', ');
                  return (
                    <button
                      key={loc.id}
                      type="button"
                      onClick={() =>
                        void runCheck({
                          locality_id: loc.id,
                          ...(pin.trim().length === 6
                            ? { pin_code: pin.trim() }
                            : loc.pin_codes?.[0]
                              ? { pin_code: loc.pin_codes[0] }
                              : {}),
                        })
                      }
                      className={`flex items-center justify-between rounded-2xl border px-4 py-3 text-left transition ${
                        selected
                          ? 'border-teal bg-teal-50/80 dark:border-teal dark:bg-teal/15'
                          : 'border-slate-200/80 bg-white hover:border-teal/50 dark:border-slate-700/80 dark:bg-[#152536]'
                      }`}
                    >
                      <div>
                        <p className="text-sm font-bold text-slate-900 dark:text-white">{loc.name}</p>
                        <p className="text-xs text-slate-500 dark:text-slate-400">
                          {loc.district}
                          {pinsText ? ` · PIN: ${pinsText}` : ''}
                        </p>
                      </div>
                      <span
                        className={`rounded-full px-2.5 py-1 text-[11px] font-bold ${
                          selected
                            ? 'bg-teal text-white'
                            : 'bg-teal-50 text-teal-deep dark:bg-slate-800 dark:text-teal-200'
                        }`}
                      >
                        {selected ? t('Active', 'ସକ୍ରିୟ') : t('Select', 'ବାଛନ୍ତୁ')}
                      </span>
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
