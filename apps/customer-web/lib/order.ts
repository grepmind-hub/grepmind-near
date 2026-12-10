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
