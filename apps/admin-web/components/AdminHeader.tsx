'use client';

import React from 'react';
import { ShieldCheck, RefreshCw, LogOut } from 'lucide-react';
import { AdminRecordSearch, type AdminSearchRecord } from '@/components/AdminRecordSearch';

interface AdminHeaderProps {
  compactOnNarrow?: boolean;
  selectedCity: string;
  onSelectCity: (city: string) => void;
  selectedRange: '7d' | '14d' | '30d';
  onSelectRange: (range: '7d' | '14d' | '30d') => void;
  isRefreshing: boolean;
  onRefresh: () => void;
  onSignOut: () => void;
  onSelectRecord: (record: AdminSearchRecord) => void;
  adminName?: string;
  adminEmail?: string;
}

export const AdminHeader: React.FC<AdminHeaderProps> = ({
  compactOnNarrow = false,
  selectedCity,
  onSelectCity,
  selectedRange,
  onSelectRange,
  isRefreshing,
  onRefresh,
  onSignOut,
  onSelectRecord,
  adminName,
  adminEmail,
}) => {
  const displayLabel = adminName?.trim() || adminEmail?.trim() || 'Admin session';
  const initials = displayLabel
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join('') || 'AD';
  return (
    <header className="sticky top-0 z-30 flex min-h-16 w-full flex-wrap items-center justify-between gap-2 border-b border-[#E4E7EC] bg-white/95 px-3 py-2 backdrop-blur-sm shadow-xs sm:px-6">
      {/* Left: Branding & System Status */}
      <div className="flex items-center gap-4">
        <div className="flex items-center gap-2.5">
          <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-tr from-[#123D36] to-[#16A085] text-white shadow-xs">
            <ShieldCheck className="h-5 w-5" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <span className={`text-base font-bold tracking-tight text-[#172033] ${compactOnNarrow ? 'whitespace-nowrap' : ''}`}>Abashyaka</span>
              <span className={`rounded-full bg-[#123D36]/10 px-2 py-0.5 text-[10px] font-bold text-[#123D36] ${compactOnNarrow ? 'hidden sm:inline' : ''}`}>
                ADMIN
              </span>
            </div>
            <p className={`text-[11px] font-medium text-[#667085] ${compactOnNarrow ? 'hidden sm:block' : ''}`}>Odisha Central Operations Hub</p>
          </div>
        </div>

        <div className="hidden items-center gap-2 rounded-full border border-emerald-200 bg-emerald-50/70 px-3 py-1 lg:flex">
          <ShieldCheck className="h-3.5 w-3.5 text-[#16A085]" />
          <span className="text-xs font-semibold text-[#123D36]">Authenticated workspace</span>
        </div>
      </div>

      {/* Center/Right: Interactive Filters & Admin Identity */}
      <div className="flex items-center gap-3">
        <AdminRecordSearch onSelect={onSelectRecord} />
        {/* City Filter Switcher */}
        <div className={`${compactOnNarrow ? 'hidden sm:flex' : 'flex'} items-center rounded-lg border border-[#E4E7EC] bg-[#F7F8FA] p-0.5 text-xs font-medium`}>
          {['All Cities', 'Cuttack', 'Jajpur'].map((city) => (
            <button
              key={city}
              onClick={() => onSelectCity(city)}
              className={`rounded-md px-2.5 py-1 transition-all ${
                selectedCity === city
                  ? 'bg-white font-semibold text-[#123D36] shadow-xs'
                  : 'text-[#667085] hover:text-[#172033]'
              }`}
            >
              {city}
            </button>
          ))}
        </div>

        {/* Time Range Selector */}
        <div className="hidden sm:flex items-center rounded-lg border border-[#E4E7EC] bg-[#F7F8FA] p-0.5 text-xs font-medium">
          {(['7d', '14d', '30d'] as const).map((range) => (
            <button
              key={range}
              onClick={() => onSelectRange(range)}
              className={`rounded-md px-2.5 py-1 transition-all ${
                selectedRange === range
                  ? 'bg-[#123D36] font-semibold text-white shadow-xs'
                  : 'text-[#667085] hover:text-[#172033]'
              }`}
            >
              {range.toUpperCase()}
            </button>
          ))}
        </div>

        {/* Refresh Button */}
        <button
          onClick={onRefresh}
          disabled={isRefreshing}
          title="Refresh real-time data from Go REST API"
          className="flex h-9 w-9 items-center justify-center rounded-lg border border-[#E4E7EC] text-[#667085] transition-all hover:bg-[#F2F4F7] hover:text-[#172033] active:scale-95 disabled:opacity-50"
        >
          <RefreshCw className={`h-4 w-4 ${isRefreshing ? 'animate-spin text-[#2457D6]' : ''}`} />
        </button>

        {/* Admin Identity Card */}
        <div className="flex items-center gap-3 border-l border-[#E4E7EC] pl-3">
          <div className="flex items-center gap-2">
            <div className="flex h-8 w-8 items-center justify-center rounded-full bg-[#0F766E] text-xs font-bold text-white shadow-xs">
              {initials}
            </div>
            <div className="hidden md:block text-left">
              <div className="flex items-center gap-1.5">
                <span className="text-xs font-semibold text-[#172033]">{displayLabel}</span>
                <span className="rounded bg-[#0F766E]/10 px-1.5 py-0.2 text-[9px] font-bold text-[#0F766E]">
                  VERIFIED
                </span>
              </div>
              <div className="text-[10px] text-[#667085]">{adminEmail?.trim() || 'Role checked by API'}</div>
            </div>
          </div>

          <button
            onClick={onSignOut}
            title="Sign out of Admin Session"
            className="flex h-8 w-8 items-center justify-center rounded-lg text-[#667085] transition-colors hover:bg-rose-50 hover:text-rose-600"
          >
            <LogOut className="h-4 w-4" />
          </button>
        </div>
      </div>
    </header>
  );
};
