'use client';

import React from 'react';
import type { AdminTab } from '@/components/AdminSidebar';

export function FinanceStageShell({
  title,
  stage,
  description,
  onSelectTab,
}: {
  title: string;
  stage: string;
  description: string;
  onSelectTab: (tab: AdminTab) => void;
}) {
  return (
    <div className="rounded-2xl border border-[#D7E6E4] bg-white p-6 shadow-xs space-y-4">
      <p className="text-xs font-bold uppercase tracking-wider text-[#0F766E]">Finance &amp; Taxation · {stage}</p>
      <h2 className="text-2xl font-bold text-[#172033]">{title}</h2>
      <p className="text-sm text-[#475467]">{description}</p>
      <div className="flex flex-wrap gap-3 pt-2">
        <button
          type="button"
          onClick={() => onSelectTab('gst-tax-master')}
          className="min-h-11 rounded-xl bg-[#00545B] px-4 text-sm font-semibold text-white hover:bg-[#123D36]"
        >
          Open GST Tax Master
        </button>
        <button
          type="button"
          onClick={() => onSelectTab('merchant-finance')}
          className="min-h-11 rounded-xl border border-[#D0D5DD] bg-white px-4 text-sm font-semibold text-[#123D36] hover:bg-[#F7F8FA]"
        >
          Open Settlements &amp; Commission
        </button>
      </div>
    </div>
  );
}
