'use client';

import { useEffect, useState } from 'react';
import { Compass, MapPin, X } from 'lucide-react';
import { useAppUI } from '@/lib/store';

const BANNER_DISMISSED_KEY = 'abashyaka_web_loc_banner_seen';

export function FirstVisitBanner() {
  const { location, setLocationModalOpen, t } = useAppUI();
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    const timer = setTimeout(() => {
      try {
        if (!window.localStorage.getItem(BANNER_DISMISSED_KEY)) {
          setVisible(true);
        }
      } catch {
        // ignore
      }
    }, 0);
    return () => clearTimeout(timer);
  }, []);

  if (!visible) return null;

  function dismiss() {
    setVisible(false);
    try {
      window.localStorage.setItem(BANNER_DISMISSED_KEY, '1');
    } catch {
      // ignore
    }
  }

  return (
    <div className="animate-scale-in mt-4 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-teal-200/80 bg-gradient-to-r from-teal-50 via-white to-emerald-50/70 px-4 py-3 shadow-sm dark:border-teal/30 dark:from-[#0E2430] dark:via-[#112031] dark:to-[#0F262A]">
      <div className="flex items-center gap-3">
        <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-teal text-white shadow-sm">
          <MapPin size={17} />
        </span>
        <div>
          <p className="text-xs font-extrabold text-slate-900 dark:text-white">
            {t('Check service availability in your PIN code', 'ଆପଣଙ୍କ ପିନ୍ କୋଡ୍‌ରେ ସେବା ଉପଲବ୍ଧତା ଯାଞ୍ଚ କରନ୍ତୁ')}
          </p>
          <p className="text-[11px] text-slate-600 dark:text-slate-300">
            {t('Currently showing', 'ବର୍ତ୍ତମାନର ସ୍ଥାନ')}: <strong>{location.locality}, {location.city}</strong>
          </p>
        </div>
      </div>
      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={() => {
            dismiss();
            setLocationModalOpen(true);
          }}
          className="metallic-btn inline-flex items-center gap-1.5 rounded-full px-3.5 py-1.5 text-xs font-bold text-white"
        >
          <Compass size={13} /> {t('Verify PIN / GPS', 'PIN / GPS ଯାଞ୍ଚ')}
        </button>
        <button
          type="button"
          aria-label="Dismiss availability prompt"
          onClick={dismiss}
          className="rounded-full p-1.5 text-slate-400 hover:bg-slate-200/60 hover:text-slate-600 dark:hover:bg-slate-800"
        >
          <X size={15} />
        </button>
      </div>
    </div>
  );
}
