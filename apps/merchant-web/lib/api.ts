import type { ProductWrite } from './types';

// Same-origin authenticated API client for merchant workspace data.
export interface UploadedMedia {
  id: string;
  purpose: string;
  object_key: string;
  url: string;
  public_url: string;
  content_type: string;
  size_bytes: number;
  original_name: string;
}

export interface RealtimeNotification {
  id: string;
  user_id?: string;
  business_id?: string;
  title: string;
  body: string;
  event_type: string;
  reference_id?: string;
  payload?: Record<string, unknown>;
  is_read: boolean;
  created_at: string;
}

export interface MerchantPlatformOrder {
  fulfillment_type?: string;
  id: string;
  business_id: string;
  reference_code: string;
  status: 'placed' | 'accepted' | 'preparing' | 'ready_for_pickup' | 'rejected' | 'cancelled';
  vertical: 'food' | 'grocery' | 'retail';
  delivery_locality: string;
  delivery_district: string;
  special_instructions?: string;
  payment_status: string;
  payment_method?: string;
  cod_collection_state?: string;
  created_at: string;
  updated_at: string;
  items: { product_name: string; variant_name: string; unit_label: string; quantity: number }[];
  status_events: { status: string; event_kind: string; reason?: string; created_at: string }[];
}

export interface MerchantDeliveryDispatchSummary {
  order_id: string;
  job_id: string;
  assignment_id?: string | null;
  delivery_state: string;
  execution_state: string;
  rider_assigned: boolean;
  dispatch_status: string;
  rider_name?: string | null;
  rider_arriving_at?: string | null;
  pickup_verified_at?: string | null;
  picked_up_at?: string | null;
  en_route_at?: string | null;
  delivered_at?: string | null;
  open_exception_type?: string | null;
  open_exception_reason?: string | null;
  partner_confirmed_no_handover?: boolean;
  inventory_disposition?: 'pending' | 'restockable' | 'not_restockable' | '';
  return_received_at?: string | null;
  return_finalized_at?: string | null;
}

export interface MerchantFinanceOverview {
  currency: string;
  customer_gross_minor: number;
  partner_gross_minor: number;
  commission_minor: number;
  net_payable_minor: number;
  approved_adjustments_minor: number;
  pending_payable_minor: number;
  simulated_settlement_minor: number;
  settlement_mode: 'simulated_only';
  real_payouts_enabled: false;
}
export interface MerchantPayableRow {
  id: string; order_id: string; reference_code: string; currency: string;
  customer_gross_minor: number; partner_gross_minor: number; commission_minor: number;
  product_gst_collected_minor?: number; commission_gst_minor?: number;
  gst_tcs_minor?: number; income_tax_tds_minor?: number;
  net_payable_minor: number; payment_source: string; policy_version: number;
  created_at: string; adjustment_minor: number; state: string;
}
export interface MerchantSettlementRow {
  id: string; currency: string; period_start: string; period_end: string;
  payable_minor: number; adjustment_minor: number; simulated_net_minor: number;
  status: string; funding_mode: string; created_at: string; simulated_at?: string;
  disclosure: string;
}

let refreshInFlight: Promise<string | null> | null = null;

export class MerchantApiError extends Error {
  constructor(message: string, public readonly status: number) { super(message); this.name = 'MerchantApiError'; }
}

// 9B.3: session carried by HttpOnly cookies (ab_session/ab_refresh) set by
// the API. JS never stores tokens; these shims keep call sites working.
function cookieValue(name: string): string | null {
  if (typeof window === 'undefined') return null;
  const m = document.cookie.match(new RegExp('(?:^|; )' + name + '=([^;]*)'));
  return m ? decodeURIComponent(m[1]) : null;
}

function csrfHeaders(): Record<string, string> {
  const csrf = cookieValue('ab_csrf');
  return csrf ? { 'X-CSRF-Token': csrf } : {};
}

export function setMerchantTokens(accessToken?: string | null, _refreshToken?: string) {
  if (accessToken === null) clearMerchantTokens();
}

export function clearMerchantTokens() {
  if (typeof window !== 'undefined') {
    void fetch('/api/v1/auth/logout', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Abashyaka-Client': 'web', ...csrfHeaders() },
      body: JSON.stringify({}),
    }).catch(() => undefined);
  }
}

async function refreshAccessToken(): Promise<string | null> {
  if (refreshInFlight) return refreshInFlight;
  refreshInFlight = fetch('/api/v1/auth/refresh', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Abashyaka-Client': 'web', ...csrfHeaders() },
    body: JSON.stringify({}),
  }).then(async (response) => {
    if (!response.ok) throw new Error('Merchant session expired.');
    return 'cookie-session';
  }).catch(() => {
    clearMerchantTokens();
    return null;
  }).finally(() => { refreshInFlight = null; });
  return refreshInFlight;
}

async function merchantResponse(path: string, init: RequestInit, retry: boolean): Promise<Response> {
  const headers = new Headers(init.headers);
  headers.set('X-Abashyaka-Client', 'web');
  const method = (init.method ?? 'GET').toUpperCase();
  if (method !== 'GET' && method !== 'HEAD') {
    const csrf = cookieValue('ab_csrf');
    if (csrf) headers.set('X-CSRF-Token', csrf);
  }
  if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }
  const response = await fetch(`/api/v1${path}`, { ...init, headers });
  if (response.status === 401 && retry && !path.startsWith('/auth/')) {
    const next = await refreshAccessToken();
    if (next) return merchantResponse(path, init, false);
    if (typeof window !== 'undefined') window.dispatchEvent(new Event('merchant-session-expired'));
  }
  return response;
}

export async function merchantApi<T = any>(path: string, init: RequestInit = {}, retry = true): Promise<T> {
  const response = await merchantResponse(path, init, retry);
  const json = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new MerchantApiError(json?.error?.message || `Request failed (${response.status})`, response.status);
  }
  return json?.data as T;
}

export async function downloadMerchantFinanceReport(businessId: string, report: 'merchant_payables' | 'merchant_settlements', format: 'csv' | 'xlsx') {
  const path = `/merchant/businesses/${encodeURIComponent(businessId)}/finance/reports/${format}?type=${report}`;
  const response = await merchantResponse(path, {}, true);
  if (!response.ok) {
    const json = await response.json().catch(() => ({}));
    throw new MerchantApiError(json?.error?.message || 'Report export unavailable.', response.status);
  }
  const url = URL.createObjectURL(await response.blob());
  const link = document.createElement('a');
  link.href = url;
  link.download = `abashyaka-${report}-TEST-DATA-NOT-FOR-STATUTORY-FILING.${format}`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export async function uploadMediaFile(
  file: File,
  purpose: 'storefront' | 'product' | 'service' | 'kyc' | 'avatar' | 'general' = 'product'
): Promise<UploadedMedia> {
  const formData = new FormData();
  formData.append('file', file);
  formData.append('purpose', purpose);
  return merchantApi<UploadedMedia>('/media/upload', { method: 'POST', body: formData });
}

export function uploadMerchantImage(businessId: string, purpose: 'product-image' | 'storefront', file: File) {
  const form = new FormData();
  form.append('file', file);
  return merchantApi<UploadedMedia>(`/merchant/businesses/${encodeURIComponent(businessId)}/${purpose}`, {
    method: 'POST', body: form,
  });
}

export async function fetchNotifications(businessId?: string): Promise<RealtimeNotification[]> {
  const query = businessId ? `?business_id=${encodeURIComponent(businessId)}` : '';
  return merchantApi<RealtimeNotification[]>(`/notifications${query}`);
}

export async function markNotificationAsRead(id: string): Promise<void> {
  await merchantApi(`/notifications/${encodeURIComponent(id)}/read`, { method: 'POST' });
}

export async function updateServiceRequestStatus(businessId: string, requestId: string, status: string): Promise<void> {
  await merchantApi(`/merchant/businesses/${encodeURIComponent(businessId)}/requests/${encodeURIComponent(requestId)}/status`, {
    method: 'PATCH', body: JSON.stringify({ status }),
  });
}

export async function fetchMerchantPlatformOrders(businessId: string): Promise<MerchantPlatformOrder[]> {
  return merchantApi<MerchantPlatformOrder[]>(`/merchant/businesses/${encodeURIComponent(businessId)}/platform-orders?limit=50`);
}

export async function fetchMerchantFinanceOverview(businessId: string): Promise<MerchantFinanceOverview> {
  return merchantApi<MerchantFinanceOverview>(`/merchant/businesses/${encodeURIComponent(businessId)}/finance/overview`);
}
export async function fetchMerchantFinancePayables(businessId: string): Promise<MerchantPayableRow[]> {
  return merchantApi<MerchantPayableRow[]>(`/merchant/businesses/${encodeURIComponent(businessId)}/finance/payables`);
}
export async function fetchMerchantFinanceSettlements(businessId: string): Promise<MerchantSettlementRow[]> {
  return merchantApi<MerchantSettlementRow[]>(`/merchant/businesses/${encodeURIComponent(businessId)}/finance/settlements`);
}

export async function fetchMerchantDeliveryDispatch(businessId: string): Promise<MerchantDeliveryDispatchSummary[]> {
  return merchantApi<MerchantDeliveryDispatchSummary[]>(`/merchant/businesses/${encodeURIComponent(businessId)}/delivery-dispatch`);
}

export async function issueMerchantPickupCode(businessId: string, jobId: string): Promise<{ pickup_code: string; expires_in_seconds: number }> {
  return merchantApi(`/merchant/businesses/${encodeURIComponent(businessId)}/delivery-jobs/${encodeURIComponent(jobId)}/pickup-code`, { method: 'POST' });
}

export async function confirmMerchantReturn(businessId: string, jobId: string): Promise<void> {
  await merchantApi(`/merchant/businesses/${encodeURIComponent(businessId)}/delivery-jobs/${encodeURIComponent(jobId)}/return/confirm`, { method: 'POST' });
}

export async function confirmMerchantNoHandover(businessId: string, jobId: string, assignmentId: string, reason: string, idempotencyKey: string): Promise<void> {
  await merchantApi(`/merchant/businesses/${encodeURIComponent(businessId)}/delivery-jobs/${encodeURIComponent(jobId)}/recovery/no-handover`, {
    method: 'POST', headers: {'Idempotency-Key': idempotencyKey}, body: JSON.stringify({assignment_id: assignmentId, reason}),
  });
}

export async function submitMerchantReturnDisposition(businessId: string, jobId: string, inventoryDisposition: 'restockable'|'not_restockable', reason: string, idempotencyKey: string): Promise<void> {
  await merchantApi(`/merchant/businesses/${encodeURIComponent(businessId)}/delivery-jobs/${encodeURIComponent(jobId)}/return/disposition`, {
    method: 'POST', headers: {'Idempotency-Key': idempotencyKey}, body: JSON.stringify({inventory_disposition: inventoryDisposition, reason}),
  });
}

export async function updateMerchantPlatformOrder(
  businessId: string,
  orderId: string,
  action: 'accept' | 'reject' | 'prepare' | 'ready',
  reason?: string,
): Promise<MerchantPlatformOrder> {
  return merchantApi<MerchantPlatformOrder>(
    `/merchant/businesses/${encodeURIComponent(businessId)}/platform-orders/${encodeURIComponent(orderId)}/${action}`,
    { method: 'POST', ...(action === 'reject' ? { body: JSON.stringify({ reason }) } : {}) },
  );
}

export async function logoutMerchant(): Promise<void> {
  try {
    await merchantApi('/auth/logout', { method: 'POST', body: JSON.stringify({}) }, false);
  } finally {
    clearMerchantTokens();
  }
}

export interface MerchantProfile {
  id: string; name: string; slug: string; category_slug?: string; category_name?: string;
  description?: string; address_text?: string; locality?: string; city?: string; phone_e164?: string;
  can_edit_profile?: boolean;
  cover_photo_url?: string; status: string; verification_status: string;
  latitude?: number; longitude?: number;
  accepts_requests?: boolean; service_radius_m?: number;
  business_hours?: { weekday: number; opens_at?: string; closes_at?: string; is_closed: boolean }[];
}

export async function fetchMerchantSnapshot(businessId?: string) {
  const suffix = businessId ? `?business_id=${encodeURIComponent(businessId)}` : '';
  const profile = await merchantApi<MerchantProfile>(`/merchant/profile${suffix}`);
  const id = profile.id;
  const [requestResult, products, services, hours, coverage, membersResult, offers] = await Promise.all([
    merchantApi<{ requests?: any[] }>(`/merchant/requests${suffix}`),
    merchantApi<any[]>(`/merchant/products${suffix}`),
    merchantApi<any[]>(`/merchant/services${suffix}`),
    merchantApi<any[]>(`/merchant/operating-hours${suffix}`),
    merchantApi<any>(`/merchant/coverage${suffix}`),
    merchantApi<{ members?: any[] }>(`/merchant/businesses/${encodeURIComponent(id)}/members`),
    merchantApi<any[]>(`/merchant/businesses/${encodeURIComponent(id)}/offers`),
  ]);
  return { profile, requests: requestResult.requests || [], products, services, hours, coverage, members: membersResult.members || [], offers };
}

export async function fetchMerchantBusinesses(): Promise<MerchantProfile[]> {
  return merchantApi<MerchantProfile[]>('/merchant/businesses');
}

export async function saveOperatingHours(businessId: string, hours: { weekday: number; opens_at?: string | null; closes_at?: string | null; is_closed: boolean }[]) {
  await merchantApi(`/merchant/operating-hours?business_id=${encodeURIComponent(businessId)}`, { method: 'PUT', body: JSON.stringify({ hours }) });
}

export async function saveMerchantCoverage(businessId: string, serviceRadiusM: number, acceptsRequests: boolean) {
  await merchantApi(`/merchant/coverage?business_id=${encodeURIComponent(businessId)}`, {
    method: 'PUT', body: JSON.stringify({ service_radius_m: serviceRadiusM, accepts_requests: acceptsRequests }),
  });
}

export async function createMerchantProduct(businessId: string, input: ProductWrite) {
  return merchantApi(`/merchant/products?business_id=${encodeURIComponent(businessId)}`, { method: 'POST', body: JSON.stringify(input) });
}

export async function setMerchantProductStock(businessId: string, id: string, status: string) {
  await merchantApi(`/merchant/products/${encodeURIComponent(id)}?business_id=${encodeURIComponent(businessId)}`, { method: 'PATCH', body: JSON.stringify({ stock_status: status }) });
}

export async function updateMerchantProduct(businessId: string, id: string, input: ProductWrite) {
  await merchantApi(`/merchant/products/${encodeURIComponent(id)}?business_id=${encodeURIComponent(businessId)}`, { method: 'PATCH', body: JSON.stringify(input) });
}

export async function deleteMerchantProduct(businessId: string, id: string) {
  await merchantApi(`/merchant/products/${encodeURIComponent(id)}?business_id=${encodeURIComponent(businessId)}`, { method: 'DELETE' });
}

export async function createMerchantService(businessId: string, input: { name: string; description: string; indicative_price_min: number; is_active: boolean }) {
  return merchantApi(`/merchant/services?business_id=${encodeURIComponent(businessId)}`, { method: 'POST', body: JSON.stringify(input) });
}

export async function deleteMerchantService(businessId: string, id: string) {
  await merchantApi(`/merchant/services/${encodeURIComponent(id)}?business_id=${encodeURIComponent(businessId)}`, { method: 'DELETE' });
}

export async function updateMerchantService(businessId: string, id: string, input: { name: string; description: string; indicative_price_min: number; is_active: boolean }) {
  await merchantApi(`/merchant/services/${encodeURIComponent(id)}?business_id=${encodeURIComponent(businessId)}`, { method: 'PATCH', body: JSON.stringify(input) });
}

export async function createMerchantOffer(businessId: string, input: { title: string; description: string; starts_at: string; ends_at: string; discount_percent?: number }) {
  return merchantApi(`/merchant/businesses/${encodeURIComponent(businessId)}/offers`, { method: 'POST', body: JSON.stringify(input) });
}

export async function deleteMerchantOffer(id: string) {
  await merchantApi(`/merchant/offers/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export async function createMerchantTeamMember(businessId: string, input: { phone_e164: string; display_name: string; role: string }) {
  return merchantApi(`/merchant/businesses/${encodeURIComponent(businessId)}/members`, { method: 'POST', body: JSON.stringify(input) });
}

export async function revokeMerchantTeamMember(businessId: string, userId: string) {
  await merchantApi(`/merchant/businesses/${encodeURIComponent(businessId)}/members/${encodeURIComponent(userId)}`, { method: 'DELETE' });
}

export interface QuotationWriteInput {
  lines: import('./types').QuotationLineInput[];
  estimated_duration_mins?: number | null;
  tax_disclosure_text?: string;
  validity_hours?: number | null;
  notes?: string;
  submit: boolean;
}

function businessQuery(businessId: string) {
  return `?business_id=${encodeURIComponent(businessId)}`;
}

export async function fetchRequestQuotations(requestId: string) {
  return merchantApi<import('./types').QuotationPayload[]>(`/requests/${encodeURIComponent(requestId)}/quotations`);
}

export async function createServiceQuotation(requestId: string, input: QuotationWriteInput) {
  return merchantApi<import('./types').QuotationPayload>(`/requests/${encodeURIComponent(requestId)}/quotations`, {
    method: 'POST', body: JSON.stringify(input),
  });
}

export async function updateServiceQuotation(quotationId: string, input: QuotationWriteInput) {
  return merchantApi<import('./types').QuotationPayload>(`/quotations/${encodeURIComponent(quotationId)}`, {
    method: 'PATCH', body: JSON.stringify(input),
  });
}

export async function submitServiceQuotation(quotationId: string) {
  return merchantApi<import('./types').QuotationPayload>(`/quotations/${encodeURIComponent(quotationId)}/submit`, {
    method: 'POST', body: JSON.stringify({}),
  });
}

export async function postCompletionEvidence(requestId: string, businessId: string, urls: string[]) {
  await merchantApi(`/merchant/requests/${encodeURIComponent(requestId)}/completion-evidence${businessQuery(businessId)}`, {
    method: 'POST', body: JSON.stringify({ urls }),
  });
}

export async function assignServiceTechnician(requestId: string, businessId: string, memberId: string) {
  await merchantApi(`/merchant/requests/${encodeURIComponent(requestId)}/assign${businessQuery(businessId)}`, {
    method: 'POST', body: JSON.stringify({ member_id: memberId }),
  });
}

export async function unassignServiceTechnician(requestId: string, businessId: string) {
  await merchantApi(`/merchant/requests/${encodeURIComponent(requestId)}/assign${businessQuery(businessId)}`, {
    method: 'DELETE',
  });
}

export async function fetchMerchantMembers(businessId: string) {
  return merchantApi<{ members?: any[] }>(`/merchant/businesses/${encodeURIComponent(businessId)}/members`);
}

export async function createMerchantBusiness(input: Record<string, unknown>) {
  return merchantApi<any>('/merchant/businesses', { method: 'POST', body: JSON.stringify(input) });
}

/** Plays a short, local notification chime after an authenticated SSE event. */
export function playBookingChime() {
  if (typeof window === 'undefined') return;
  try {
    const AudioContextClass = window.AudioContext || (window as any).webkitAudioContext;
    if (!AudioContextClass) return;
    const ctx = new AudioContextClass();
    [587.33, 880].forEach((frequency, index) => {
      const start = ctx.currentTime + index * 0.12;
      const oscillator = ctx.createOscillator();
      const gain = ctx.createGain();
      oscillator.type = 'sine';
      oscillator.frequency.setValueAtTime(frequency, start);
      gain.gain.setValueAtTime(0.2, start);
      gain.gain.exponentialRampToValueAtTime(0.001, start + 0.38);
      oscillator.connect(gain); gain.connect(ctx.destination);
      oscillator.start(start); oscillator.stop(start + 0.39);
    });
  } catch (_) { /* Audio can be unavailable or blocked by browser policy. */ }
}

export function subscribeToEvents(
  businessId: string,
  onEvent: (event: { type: string; payload?: any; title?: string; body?: string; request_id?: string }) => void
): () => void {
  if (typeof window === 'undefined') return () => {};
  const url = `/api/v1/events?business_id=${encodeURIComponent(businessId)}`;
  const controller = new AbortController();
  let reconnect: ReturnType<typeof setTimeout> | undefined;
  const connect = async () => {
    try {
      const response = await fetch(url, { headers: { 'X-Abashyaka-Client': 'web' }, signal: controller.signal });
      if (response.status === 401 || response.status === 403) return;
      if (!response.ok || !response.body) throw new Error('Event stream unavailable');
      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      let buffer = '';
      while (!controller.signal.aborted) {
        const { value, done } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true }).replace(/\r\n/g, '\n');
        let end: number;
        while ((end = buffer.indexOf('\n\n')) >= 0) {
          const frame = buffer.slice(0, end); buffer = buffer.slice(end + 2);
          const data = frame.split('\n').filter(line => line.startsWith('data:')).map(line => line.slice(5).trimStart()).join('\n');
          if (data) { try { const event = JSON.parse(data); if (event.type) onEvent(event); } catch (_) { /* Ignore malformed frames. */ } }
        }
        if (buffer.length > 1024 * 1024) throw new Error('Event frame too large');
      }
    } catch (_) { /* Retry transient network failures. */ }
    if (!controller.signal.aborted) reconnect = setTimeout(connect, 3000);
  };
  void connect();
  return () => { controller.abort(); if (reconnect) clearTimeout(reconnect); };
}
