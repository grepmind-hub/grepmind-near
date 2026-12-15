'use client';

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import { useRouter } from 'next/navigation';
import { CheckCircle2, Info, AlertCircle, X } from 'lucide-react';
import { getAccessToken } from './api';
import { getLocation, setLocation as persistLocation } from './data';
import type { CartLine } from './types';

const CART_KEY = 'customer_cart_v1';
const THEME_KEY = 'abashyaka_customer_theme';
const LANG_KEY = 'abashyaka_customer_lang';
const LOC_META_KEY = 'abashyaka_customer_loc_meta';

export type CustomerLocationState = {
  city: string;
  locality: string;
  localityId?: string;
  pinCode?: string;
  categories?: Record<string, boolean>;
  verified?: boolean;
};

export type ToastKind = 'success' | 'info' | 'error';

type ToastItem = {
  id: number;
  message: string;
  kind: ToastKind;
};

type AppUIState = {
  theme: 'light' | 'dark';
  toggleTheme: () => void;
  lang: 'en' | 'or';
  toggleLang: () => void;
  t: (en: string, or: string) => string;
  location: CustomerLocationState;
  serviceabilityVerified: boolean;
  updateLocation: (next: CustomerLocationState) => void;
  locationModalOpen: boolean;
  setLocationModalOpen: (open: boolean) => void;
  toast: (message: string, kind?: ToastKind) => void;
};

type CartState = {
  lines: CartLine[];
  businessId: string | null;
  add: (line: Omit<CartLine, 'quantity'>, quantity?: number) => void;
  setQuantity: (productId: string, quantity: number) => void;
  remove: (productId: string) => void;
  clear: () => void;
  count: number;
  subtotal: number;
  drawerOpen: boolean;
  openDrawer: () => void;
  closeDrawer: () => void;
};

const CartContext = createContext<CartState | null>(null);
const AppUIContext = createContext<AppUIState | null>(null);

function loadCart(): { lines: CartLine[]; businessId: string | null } {
  if (typeof window === 'undefined') return { lines: [], businessId: null };
  try {
    const raw = window.sessionStorage.getItem(CART_KEY);
    if (!raw) return { lines: [], businessId: null };
    const parsed = JSON.parse(raw) as { lines: CartLine[]; businessId: string | null };
    return { lines: parsed.lines ?? [], businessId: parsed.businessId ?? null };
  } catch {
    return { lines: [], businessId: null };
  }
}

export function CartProvider({ children }: { children: ReactNode }) {
  const router = useRouter();
  const [lines, setLines] = useState<CartLine[]>([]);
  const [businessId, setBusinessId] = useState<string | null>(null);
  const [hydrated, setHydrated] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);

  const [theme, setTheme] = useState<'light' | 'dark'>('light');
  const [lang, setLang] = useState<'en' | 'or'>('en');
  const [location, setLocation] = useState<CustomerLocationState>({
    city: 'Jajpur',
    locality: 'Chhatia',
  });
  const [locationModalOpen, setLocationModalOpen] = useState(false);
  const [toasts, setToasts] = useState<ToastItem[]>([]);

  useEffect(() => {
    const timer = setTimeout(() => {
      const saved = loadCart();
      setLines(saved.lines);
      setBusinessId(saved.businessId);
      setHydrated(true);

      const storedTheme = window.localStorage.getItem(THEME_KEY);
      if (storedTheme === 'dark' || storedTheme === 'light') {
        setTheme(storedTheme);
        document.documentElement.classList.toggle('dark', storedTheme === 'dark');
      }
      const storedLang = window.localStorage.getItem(LANG_KEY);
      if (storedLang === 'or' || storedLang === 'en') {
        setLang(storedLang);
      }

      if ('serviceWorker' in navigator && window.location.protocol === 'https:') {
        void navigator.serviceWorker.register('/customer/sw.js', { scope: '/customer/' }).catch(() => undefined);
      }

      const loc = getLocation();
      let meta: Partial<CustomerLocationState> = {};
      try {
        const rawMeta = window.sessionStorage.getItem(LOC_META_KEY);
        if (rawMeta) meta = JSON.parse(rawMeta) as Partial<CustomerLocationState>;
      } catch {
        // ignore
      }
      setLocation({
        city: loc.city,
        locality: loc.locality,
        localityId: meta.localityId,
        pinCode: meta.pinCode,
        categories: meta.categories,
        verified: Boolean(meta.verified),
      });
    }, 0);
    return () => clearTimeout(timer);
  }, []);

  useEffect(() => {
    if (!hydrated) return;
    try {
      window.sessionStorage.setItem(CART_KEY, JSON.stringify({ lines, businessId }));
    } catch {
      // storage unavailable — cart stays in memory
    }
  }, [lines, businessId, hydrated]);

  const toast = useCallback((message: string, kind: ToastKind = 'info') => {
    const id = Date.now() + Math.floor(Math.random() * 1000);
    setToasts((prev) => [...prev.slice(-2), { id, message, kind }]);
    setTimeout(() => {
      setToasts((prev) => prev.filter((item) => item.id !== id));
    }, 3400);
  }, []);

  const toggleTheme = useCallback(() => {
    setTheme((prev) => {
      const next = prev === 'dark' ? 'light' : 'dark';
      window.localStorage.setItem(THEME_KEY, next);
      document.documentElement.classList.toggle('dark', next === 'dark');
      return next;
    });
  }, []);

  const toggleLang = useCallback(() => {
    setLang((prev) => {
      const next = prev === 'en' ? 'or' : 'en';
      window.localStorage.setItem(LANG_KEY, next);
      return next;
    });
  }, []);

  const t = useCallback((en: string, or: string) => (lang === 'or' ? or : en), [lang]);

  const updateLocation = useCallback((next: CustomerLocationState) => {
    setLocation(next);
    persistLocation(next.city, next.locality);
    try {
      window.sessionStorage.setItem(
        LOC_META_KEY,
        JSON.stringify({
          localityId: next.localityId,
          pinCode: next.pinCode,
          categories: next.categories,
          verified: Boolean(next.verified),
        }),
      );
      window.dispatchEvent(new CustomEvent('abashyaka:location-changed', { detail: next }));
    } catch {
      // ignore
    }
  }, []);

  const add = useCallback<CartState['add']>(
    (line, quantity = 1) => {
      if (!getAccessToken()) {
        toast(
          t(
            'Please sign in to add items to your cart.',
            'କାର୍ଟରେ ସାମଗ୍ରୀ ଯୋଡ଼ିବାକୁ ଦୟାକରି ସାଇନ୍ ଇନ୍ କରନ୍ତୁ।',
          ),
          'info',
        );
        router.push('/login');
        return;
      }
      setBusinessId((current) => {
        if (current && current !== line.businessId) {
          setLines([{ ...line, quantity }]);
          return line.businessId;
        }
        setLines((prev) => {
          const existing = prev.find((l) => l.productId === line.productId);
          if (existing) {
            return prev.map((l) =>
              l.productId === line.productId
                ? { ...l, quantity: Math.min(50, l.quantity + quantity) }
                : l,
            );
          }
          return [...prev, { ...line, quantity }];
        });
        return line.businessId;
      });
      toast(`${line.productName} added to cart`, 'success');
    },
    [toast, t, router],
  );

  const setQuantity = useCallback((productId: string, quantity: number) => {
    setLines((prev) => {
      const next =
        quantity <= 0
          ? prev.filter((l) => l.productId !== productId)
          : prev.map((l) =>
              l.productId === productId ? { ...l, quantity: Math.min(50, quantity) } : l,
            );
      if (next.length === 0) setBusinessId(null);
      return next;
    });
  }, []);

  const remove = useCallback((productId: string) => {
    setLines((prev) => {
      const next = prev.filter((l) => l.productId !== productId);
      if (next.length === 0) setBusinessId(null);
      return next;
    });
  }, []);

  const clear = useCallback(() => {
    setLines([]);
    setBusinessId(null);
  }, []);

  const openDrawer = useCallback(() => setDrawerOpen(true), []);
  const closeDrawer = useCallback(() => setDrawerOpen(false), []);

  const { count, subtotal } = useMemo(() => {
    return {
      count: lines.reduce((s, l) => s + l.quantity, 0),
      subtotal: lines.reduce((s, l) => s + l.unitPrice * l.quantity, 0),
    };
  }, [lines]);

  const cartValue = useMemo<CartState>(
    () => ({
      lines,
      businessId,
      add,
      setQuantity,
      remove,
      clear,
      count,
      subtotal,
      drawerOpen,
      openDrawer,
      closeDrawer,
    }),
    [lines, businessId, add, setQuantity, remove, clear, count, subtotal, drawerOpen, openDrawer, closeDrawer],
  );

  const uiValue = useMemo<AppUIState>(
    () => ({
      theme,
      toggleTheme,
      lang,
      toggleLang,
      t,
      location,
      serviceabilityVerified: Boolean(location.verified),
      updateLocation,
      locationModalOpen,
      setLocationModalOpen,
      toast,
    }),
    [theme, toggleTheme, lang, toggleLang, t, location, updateLocation, locationModalOpen, toast],
  );

  return (
    <AppUIContext.Provider value={uiValue}>
      <CartContext.Provider value={cartValue}>
        {children}
        {/* Floating Animated Toast Stack */}
        <div
          aria-live="polite"
          className="pointer-events-none fixed bottom-20 right-4 z-50 flex max-w-sm flex-col gap-2 sm:bottom-6"
        >
          {toasts.map((item) => (
            <div
              key={item.id}
              className="pointer-events-auto animate-scale-in flex items-center gap-2.5 rounded-2xl border border-teal-100 bg-white/95 px-4 py-3 text-sm font-semibold text-slate-800 shadow-xl backdrop-blur-xl dark:border-slate-700 dark:bg-[#132234]/95 dark:text-slate-100"
            >
              {item.kind === 'success' && <CheckCircle2 size={18} className="shrink-0 text-emerald-500" />}
              {item.kind === 'error' && <AlertCircle size={18} className="shrink-0 text-rose-500" />}
              {item.kind === 'info' && <Info size={18} className="shrink-0 text-teal" />}
              <span className="flex-1">{item.message}</span>
              <button
                type="button"
                aria-label="Dismiss notification"
                onClick={() => setToasts((prev) => prev.filter((x) => x.id !== item.id))}
                className="rounded-full p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-600 dark:hover:bg-slate-800"
              >
                <X size={14} />
              </button>
            </div>
          ))}
        </div>
      </CartContext.Provider>
    </AppUIContext.Provider>
  );
}

export function useCart(): CartState {
  const ctx = useContext(CartContext);
  if (!ctx) throw new Error('useCart must be used within CartProvider');
  return ctx;
}

export function useAppUI(): AppUIState {
  const ctx = useContext(AppUIContext);
  if (!ctx) throw new Error('useAppUI must be used within CartProvider');
  return ctx;
}

export function formatINR(value: number): string {
  const hasFraction = Math.abs(value - Math.round(value)) > 0.001;
  return `₹${value.toLocaleString('en-IN', {
    minimumFractionDigits: hasFraction ? 2 : 0,
    maximumFractionDigits: hasFraction ? 2 : 0,
  })}`;
}
