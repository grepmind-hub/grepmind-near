'use client';

import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import type { CartLine } from './types';

const CART_KEY = 'customer_cart_v1';

type CartState = {
  lines: CartLine[];
  businessId: string | null;
  add: (line: Omit<CartLine, 'quantity'>, quantity?: number) => void;
  setQuantity: (productId: string, quantity: number) => void;
  remove: (productId: string) => void;
  clear: () => void;
  count: number;
  subtotal: number;
};

const CartContext = createContext<CartState | null>(null);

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
  const [lines, setLines] = useState<CartLine[]>([]);
  const [businessId, setBusinessId] = useState<string | null>(null);
  const [hydrated, setHydrated] = useState(false);

  useEffect(() => {
    const t = setTimeout(() => {
      const saved = loadCart();
      setLines(saved.lines);
      setBusinessId(saved.businessId);
      setHydrated(true);
    }, 0);
    return () => clearTimeout(t);
  }, []);

  useEffect(() => {
    if (!hydrated) return;
    try {
      window.sessionStorage.setItem(CART_KEY, JSON.stringify({ lines, businessId }));
    } catch {
      // storage unavailable — cart stays in memory
    }
  }, [lines, businessId, hydrated]);

  const add = useCallback<CartState['add']>((line, quantity = 1) => {
    setBusinessId((current) => {
      if (current && current !== line.businessId) {
        // Single-store cart (mirrors mobile): starting a new store
        // replaces the previous cart contents.
        setLines([{ ...line, quantity }]);
        return line.businessId;
      }
      setLines((prev) => {
        const existing = prev.find((l) => l.productId === line.productId);
        if (existing) {
          return prev.map((l) =>
            l.productId === line.productId ? { ...l, quantity: Math.min(50, l.quantity + quantity) } : l,
          );
        }
        return [...prev, { ...line, quantity }];
      });
      return line.businessId;
    });
  }, []);

  const setQuantity = useCallback((productId: string, quantity: number) => {
    setLines((prev) =>
      quantity <= 0
        ? prev.filter((l) => l.productId !== productId)
        : prev.map((l) => (l.productId === productId ? { ...l, quantity: Math.min(50, quantity) } : l)),
    );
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

  const { count, subtotal } = useMemo(() => {
    return {
      count: lines.reduce((s, l) => s + l.quantity, 0),
      subtotal: lines.reduce((s, l) => s + l.unitPrice * l.quantity, 0),
    };
  }, [lines]);

  const value = useMemo<CartState>(() => ({ lines, businessId, add, setQuantity, remove, clear, count, subtotal }), [
    lines,
    businessId,
    add,
    setQuantity,
    remove,
    clear,
    count,
    subtotal,
  ]);

  return <CartContext.Provider value={value}>{children}</CartContext.Provider>;
}

export function useCart(): CartState {
  const ctx = useContext(CartContext);
  if (!ctx) throw new Error('useCart must be used within CartProvider');
  return ctx;
}

export function formatINR(value: number): string {
  return `₹${value.toLocaleString('en-IN', { maximumFractionDigits: 0 })}`;
}
