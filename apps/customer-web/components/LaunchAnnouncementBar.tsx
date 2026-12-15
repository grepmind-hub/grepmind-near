'use client';

import { useEffect, useState } from 'react';
import { ArrowRight, Sparkles, X } from 'lucide-react';
import { useAppUI } from '@/lib/store';

const DISMISS_KEY = 'abashyaka_launch_strip_dismissed';

export function LaunchAnnouncementBar() {
  const { setLocationModalOpen, t } = useAppUI();
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    const timer = setTimeout(() => {
      try {
        if (!window.sessionStorage.getItem(DISMISS_KEY)) {
          setVisible(true);
        }
      } catch {
        setVisible(true);
      }
    }, 0);
    return () => clearTimeout(timer);
  }, []);

  if (!visible) return null;

  function dismiss() {
    setVisible(false);
    try {
      window.sessionStorage.setItem(DISMISS_KEY, '1');
    } catch {
      // ignore
    }
  }

  return (
    <div className="relative z-50 border-b border-teal-200/40 bg-gradient-to-r from-[#072B30] via-[#0B4B52] to-[#072B30] text-white">
      <div className="mx-auto flex max-w-7xl items-center justify-between gap-3 px-4 py-2 text-xs">
        <div className="flex min-w-0 flex-1 items-center justify-center gap-2 text-center sm:text-left">
          <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-amber-400/20 px-2 py-0.5 text-[10px] font-extrabold uppercase tracking-wider text-amber-300">
            <Sparkles size={11} /> {t('Preview', 'ପ୍ରିଭ୍ୟୁ')}
          </span>
          <p className="truncate font-semibold text-teal-50">
            {t(
              'Launching soon in Chhatia & Kuanpal — check your PIN or get notified at launch.',
              'ଛତିଆ ଓ କୁଆଁପାଳରେ ଶୀଘ୍ର ଆରମ୍ଭ ହେଉଛି — ଆପଣଙ୍କ ପିନ୍ ଯାଞ୍ଚ କରନ୍ତୁ କିମ୍ବା ସୂଚନା ପାଆନ୍ତୁ।',
            )}
          </p>
          <button
            type="button"
            onClick={() => setLocationModalOpen(true)}
            className="hidden shrink-0 items-center gap-1 rounded-full bg-white/15 px-2.5 py-0.5 text-[11px] font-extrabold text-white transition hover:bg-white/25 sm:inline-flex"
          >
            {t('Notify Me', 'ଜଣାନ୍ତୁ')} <ArrowRight size={11} />
          </button>
        </div>

        <button
          type="button"
          onClick={dismiss}
          aria-label="Dismiss announcement"
          className="shrink-0 rounded-full p-1 text-teal-200/80 transition hover:bg-white/10 hover:text-white"
        >
          <X size={14} />
        </button>
      </div>
    </div>
  );
}
