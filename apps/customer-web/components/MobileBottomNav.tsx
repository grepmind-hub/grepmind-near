'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { Car, ClipboardList, Home, Search, ShoppingCart } from 'lucide-react';
import { useAppUI, useCart } from '@/lib/store';

export function MobileBottomNav() {
  const pathname = usePathname();
  const cart = useCart();
  const { t } = useAppUI();

  const links = [
    { href: '/', label: t('Home', 'ହୋମ୍'), icon: Home },
    { href: '/search', label: t('Search', 'ଖୋଜନ୍ତୁ'), icon: Search },
    { href: '/transport', label: t('Rides', 'ଯାତାୟାତ'), icon: Car },
    { href: '/activity', label: t('Activity', 'ଅର୍ଡର'), icon: ClipboardList },
  ];

  return (
    <nav
      aria-label="Mobile quick navigation"
      className="fixed bottom-3 left-3 right-3 z-40 flex items-center justify-around rounded-2xl border border-teal-100/80 bg-white/90 px-2 py-2 shadow-[0_12px_32px_rgba(11,61,68,0.16)] backdrop-blur-xl sm:hidden dark:border-slate-700/80 dark:bg-[#0F1E2E]/92"
    >
      {links.map((item) => {
        const Icon = item.icon;
        const active = pathname === item.href;
        return (
          <Link
            key={item.href}
            href={item.href}
            className={`flex flex-col items-center gap-0.5 rounded-xl px-3 py-1 text-[11px] font-bold transition ${
              active
                ? 'bg-teal-50 text-teal-deep dark:bg-teal/20 dark:text-teal-200'
                : 'text-slate-500 dark:text-slate-400'
            }`}
          >
            <Icon size={18} />
            <span>{item.label}</span>
          </Link>
        );
      })}
      <button
        type="button"
        onClick={cart.openDrawer}
        className="relative flex flex-col items-center gap-0.5 rounded-xl px-3 py-1 text-[11px] font-bold text-slate-500 dark:text-slate-400"
      >
        <ShoppingCart size={18} />
        <span>{t('Cart', 'କାର୍ଟ')}</span>
        {cart.count > 0 && (
          <span className="absolute right-1.5 top-0 flex h-4 min-w-4 items-center justify-center rounded-full bg-amber-400 px-1 text-[10px] font-extrabold text-slate-950">
            {cart.count}
          </span>
        )}
      </button>
    </nav>
  );
}
