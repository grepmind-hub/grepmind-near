export type CustomerOrderItem = {
  id: string;
  name: string;
  price: number;
  quantity: number;
};

export type OrderStatusEvent = {
  status: string;
  event_kind?: string;
  reason?: string | null;
  created_at: string;
};

export type CustomerPaymentSummary = {
  method: 'cash_on_delivery' | 'upi';
  customer_status: 'due_on_delivery' | 'cash_collected' | 'confirmation_pending' | 'under_review' | 'no_payment_collected' | 'paid';
  amount_due_minor: number;
  amount_collected_minor: number | null;
  outstanding_minor: number | null;
  currency: string;
};

export function customerPaymentLabel(summary?: CustomerPaymentSummary | null): string | null {
  if (!summary) return null;
  switch (summary.customer_status) {
    case 'due_on_delivery': return 'Payment due on delivery';
    case 'cash_collected': return 'Cash collected';
    case 'confirmation_pending': return 'Payment confirmation pending';
    case 'under_review': return 'Payment under review';
    case 'no_payment_collected': return 'No payment collected';
    case 'paid': return 'Payment confirmed';
    default: return 'Payment confirmation pending';
  }
}

export type CustomerOrder = {
  id: string;
  business_id: string;
  business_name: string;
  business_locality?: string;
  business_phone?: string;
  order_type?: string;
  status: string;
  payment_status?: string;
  payment_method?: string | null;
  payment_summary?: CustomerPaymentSummary | null;
  status_events?: OrderStatusEvent[];
  created_at: string;
  fulfillment_type?: string;
  delivery_address?: string | null;
  special_instructions?: string | null;
  items?: CustomerOrderItem[];
  item_total?: number;
  delivery_fee?: number;
  tax?: number;
  grand_total: number;
  eta_minutes?: number;
  voucher_code?: string | null;
};

export function humanStatus(status: string): string {
  const cleaned = status.replaceAll('_', ' ').trim();
  return cleaned ? cleaned[0].toUpperCase() + cleaned.slice(1) : status;
}

export function orderReference(id: string): string {
  return id.slice(0, 8).toUpperCase();
}
