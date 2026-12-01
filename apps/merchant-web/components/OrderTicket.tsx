'use client';

import { createPortal } from 'react-dom';
import type { MerchantPlatformOrder } from '../lib/api';

export function OrderTicket({ order, onClose }: { order: MerchantPlatformOrder; onClose: () => void }) {
  return createPortal(
    <div className="merchant-ticket fixed inset-0 z-50 grid place-items-center bg-black/40 p-4" role="dialog" aria-modal="true" aria-label="Order ticket">
      <style>{`@media print {
        body > :not(.merchant-ticket) { display: none !important; }
        .merchant-ticket { position: static !important; display: block !important; background: white !important; color: black !important; }
        .merchant-ticket .ticket-actions { display: none !important; }
      }`}</style>
      <section className="w-full max-w-md space-y-3 rounded-xl bg-white p-5 text-slate-900">
        <h2 className="text-lg font-bold">{order.vertical === 'food' ? 'Kitchen ticket' : 'Order ticket'} · {order.reference_code}</h2>
        {order.fulfillment_type && <p className="text-sm">{order.fulfillment_type === 'delivery' ? 'Delivery' : 'Customer pickup'}</p>}
        <ul className="divide-y">{order.items.map((item, i) => <li key={i} className="flex justify-between py-2 text-sm">
          <span>{item.product_name} {item.variant_name} {item.unit_label}</span><span>× {item.quantity}</span>
        </li>)}</ul>
        {order.special_instructions && <p className="whitespace-pre-wrap text-sm">{order.special_instructions}</p>}
        <div className="ticket-actions flex gap-3">
          <button type="button" className="rounded bg-primary px-3 py-2 text-sm text-white" onClick={() => window.print()}>Print ticket</button>
          <button type="button" className="rounded border px-3 py-2 text-sm" onClick={onClose}>Close</button>
        </div>
      </section>
    </div>, document.body,
  );
}
