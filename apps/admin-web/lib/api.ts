import axios, { AxiosInstance } from 'axios';

// When running in the browser, always use relative '/api/v1' routed through Nginx
// This completely avoids cross-origin (CORS) blocks and port 8080 mismatches!
const baseURL =
  typeof window !== 'undefined'
    ? '/api/v1'
    : (process.env.NEXT_PUBLIC_API_BASE_URL ?? 'http://api:8080/api/v1');

export const api: AxiosInstance = axios.create({
  baseURL,
  headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
});

// Dynamic request interceptor to always attach active auth token
api.interceptors.request.use((config) => {
  if (typeof window !== 'undefined') {
    const token = sessionStorage.getItem('admin_access_token');
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }
  }
  return config;
});

let refreshInFlight: Promise<string | null> | null = null;

api.interceptors.response.use((response) => response, async (error) => {
  const original = error.config as (typeof error.config & { _retried?: boolean }) | undefined;
  if (typeof window === 'undefined' || error.response?.status !== 401 || !original || original._retried || original.url?.includes('/auth/')) {
    return Promise.reject(error);
  }
  original._retried = true;
  const refreshToken = sessionStorage.getItem('admin_refresh_token');
  if (!refreshToken) {
    clearAuthToken();
    window.location.assign('/admin/login');
    return Promise.reject(error);
  }
  refreshInFlight ??= axios.post(`${baseURL}/auth/refresh`, { refresh_token: refreshToken }).then((res) => {
    const nextAccess = res.data?.data?.access_token as string | undefined;
    const nextRefresh = res.data?.data?.refresh_token as string | undefined;
    if (!nextAccess || !nextRefresh) throw new Error('Session refresh response was incomplete.');
    setAuthToken(nextAccess, nextRefresh);
    return nextAccess;
  }).catch(() => {
    clearAuthToken();
    window.location.assign('/admin/login');
    return null;
  }).finally(() => { refreshInFlight = null; });
  const token = await refreshInFlight;
  if (!token) return Promise.reject(error);
  original.headers = original.headers ?? {};
  original.headers.Authorization = `Bearer ${token}`;
  return api(original);
});

export function setAuthToken(token: string | null, refreshToken?: string | null) {
  if (token) {
    api.defaults.headers.common['Authorization'] = `Bearer ${token}`;
    if (typeof window !== 'undefined') {
      sessionStorage.setItem('admin_access_token', token);
      if (refreshToken) sessionStorage.setItem('admin_refresh_token', refreshToken);
    }
  } else {
    clearAuthToken();
  }
}

function clearAuthToken() {
  delete api.defaults.headers.common['Authorization'];
  if (typeof window !== 'undefined') {
    sessionStorage.removeItem('admin_access_token');
    sessionStorage.removeItem('admin_refresh_token');
  }
}

export function hasAuthToken(): boolean {
  return typeof window !== 'undefined' && Boolean(sessionStorage.getItem('admin_access_token'));
}

export interface Paged<T> {
  data: T[];
  meta: { request_id: string; [key: string]: unknown };
}

export type MerchantStockStatus = 'unknown' | 'in_stock' | 'out_of_stock' | 'limited';
export type MerchantDietaryType = 'veg' | 'non_veg' | 'egg' | 'vegan';

export interface MerchantProductPack {
  id?: string;
  updated_at?: string;
  unit_label: string;
  price: number;
  mrp?: number | null;
  stock_status: MerchantStockStatus;
  available_quantity?: number | null;
}

export interface AdminMerchantProduct {
  id: string;
  product_code?: string;
  dietary_type?: MerchantDietaryType;
  name: string;
  description: string;
  price: number | null;
  currency: string;
  stock_status: MerchantStockStatus;
  inventory_mode: 'finite' | 'untracked';
  available_quantity: number | null;
  is_published: boolean;
  updated_at: string;
  image_url?: string;
  packs?: MerchantProductPack[];
}

type MerchantProductChange = Pick<AdminMerchantProduct, 'updated_at'> & Partial<Pick<
  AdminMerchantProduct, 'name' | 'description' | 'stock_status' | 'is_published'
>> & { price?: number; available_quantity?: number; packs?: MerchantProductPack[]; dietary_type?: MerchantDietaryType | '' };

export type NewMerchantProduct = Omit<MerchantProductChange, 'updated_at' | 'name'> & {
  name: string;
  inventory_mode: AdminMerchantProduct['inventory_mode'];
  image_url?: string;
};

export async function uploadMerchantProductImage(businessId: string, file: File): Promise<string> {
  const form = new FormData();
  form.append('file', file);
  const response = await api.post<{ data: { url: string } }>(
    `/admin/businesses/${encodeURIComponent(businessId)}/product-image`, form,
    { headers: { 'Content-Type': 'multipart/form-data' } },
  );
  return response.data.data.url;
}

export async function createAdminMerchantProduct(businessId: string, key: string, product: NewMerchantProduct) {
  const response = await api.post<{ data: AdminMerchantProduct }>(
    `/admin/businesses/${encodeURIComponent(businessId)}/products`, product, { headers: { 'Idempotency-Key': key } },
  );
  return response.data.data;
}

export async function getAdminMerchantProducts(businessId: string, offset: number, signal: AbortSignal) {
  const response = await api.get<Paged<AdminMerchantProduct>>(
    `/admin/businesses/${encodeURIComponent(businessId)}/products`, { params: { offset }, signal },
  );
  return response.data;
}

export async function updateAdminMerchantProduct(businessId: string, productId: string, change: MerchantProductChange) {
  const response = await api.patch<{ data: AdminMerchantProduct }>(
    `/admin/businesses/${encodeURIComponent(businessId)}/products/${encodeURIComponent(productId)}`, change,
  );
  return response.data.data;
}

export interface Stats {
  pending_verifications: number;
  reported_listings: number;
  pending_offers: number;
  active_listings: number;
  pending_claims: number;
  service_requests: number;
  customer_orders: number;
  active_accounts: number;
  notification_events: number;
}

export interface Business {
  id: string;
  merchant_code?: string;
  name: string;
  slug?: string;
  category_slug: string;
  category_name?: string;
  address_text: string;
  city?: string;
  status: string;
  verification_status: string;
  phone_e164?: string;
  owner_phone?: string;
  onboarding_source?: string;
  field_executive_code?: string;
  field_executive_name?: string;
  created_at: string;
}

export interface BusinessApplication extends Business {
  potential_duplicates?: { id: string; status: string }[];
  description: string | null;
  owner_name: string | null;
  whatsapp_e164: string | null;
  locality: string | null;
  postal_code: string | null;
  latitude: number | null;
  longitude: number | null;
  time_zone: string;
  has_storefront_photo: boolean;
  application: {
    owner_name: string;
    email?: string;
    tax_id?: string;
    no_gst: boolean;
    enterprise_type: 'retail' | 'service_pro' | 'food' | 'wellness';
    operating_mode: 'store_only' | 'home_only' | 'both';
    service_radius_km: number;
  } | null;
  hours: { weekday: number; opens_at: string | null; closes_at: string | null; is_closed: boolean }[];
}

export async function getBusinessApplication(id: string, signal: AbortSignal) {
  const response = await api.get<{ data: BusinessApplication }>(`/admin/businesses/${encodeURIComponent(id)}`, { signal });
  return response.data.data;
}

export async function getBusinessStorefront(id: string, signal: AbortSignal) {
  const response = await api.get<Blob>(`/admin/businesses/${encodeURIComponent(id)}/storefront`, { signal, responseType: 'blob' });
  if (!['image/jpeg', 'image/jpg', 'image/png', 'image/webp'].includes(response.data.type)) {
    throw new Error('Unexpected storefront image type');
  }
  return response.data;
}

export async function uploadBusinessStorefront(id: string, file: File) {
  const form = new FormData();
  form.append('file', file);
  await api.post(`/admin/businesses/${encodeURIComponent(id)}/storefront`, form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  });
}

export interface PlatformCatalogCategory {
  id: string; vertical: 'food' | 'grocery'; slug: string; name: string;
  parent_id: string | null; is_active: boolean; is_system: boolean; sort_order: number;
}
export interface PlatformCatalogVariant {
  id: string; product_id: string; sku: string; name: string; unit_label: string;
  price_minor: number; currency: string; price_revision: number; is_active: boolean;
}
export interface PlatformCatalogProduct {
  id: string; sku: string; category_id: string; category_slug: string; category_name: string;
  vertical: 'food' | 'grocery'; name: string; description: string; image_urls: string[];
  tax_classification?: string; status: 'draft' | 'active' | 'inactive'; variants: PlatformCatalogVariant[];
  areas: { city: 'Cuttack' | 'Jajpur'; locality?: string }[];
}
export interface PlatformPartnerMapping {
  id: string; business_id: string; business_name: string; business_city?: string; variant_id: string;
  product_name: string; variant_name: string; unit_label: string; vertical: 'food' | 'grocery';
  status: 'pending' | 'approved' | 'rejected' | 'inactive'; inventory_mode: 'finite' | 'capacity' | 'untracked';
  available_quantity?: number; capacity_per_day?: number; preparation_minutes?: number; supply_price_minor?: number;
}

export async function getPlatformCategories(): Promise<PlatformCatalogCategory[]> {
  const res = await api.get<{ data: PlatformCatalogCategory[] }>('/admin/catalog/categories'); return res.data.data ?? [];
}
export async function createPlatformCategory(input: Pick<PlatformCatalogCategory, 'vertical'|'slug'|'name'> & { sort_order?: number }) {
  return api.post('/admin/catalog/categories', input);
}
export async function updatePlatformCategory(id: string, input: Partial<Pick<PlatformCatalogCategory, 'name'|'is_active'|'sort_order'>>) {
  return api.patch(`/admin/catalog/categories/${id}`, input);
}
export async function getPlatformProducts(): Promise<PlatformCatalogProduct[]> {
  const res = await api.get<{ data: PlatformCatalogProduct[] }>('/admin/catalog/products', { params: { limit: 100 } }); return res.data.data ?? [];
}
export async function createPlatformProduct(input: Record<string, unknown>) { return api.post('/admin/catalog/products', input); }
export async function uploadPlatformCatalogImage(file: File): Promise<string> {
  const form = new FormData(); form.append('file', file); form.append('purpose', 'platform-catalog');
  const response = await api.post<{ data: { url: string } }>('/media/upload', form, { headers: { 'Content-Type': 'multipart/form-data' } });
  return response.data.data.url;
}
export async function updatePlatformProduct(id: string, input: Record<string, unknown>) { return api.patch(`/admin/catalog/products/${id}`, input); }
export async function deactivatePlatformProduct(id: string) { return api.delete(`/admin/catalog/products/${id}`); }
export async function createPlatformVariant(id: string, input: Record<string, unknown>) { return api.post(`/admin/catalog/products/${id}/variants`, input); }
export async function updatePlatformVariant(id: string, input: Record<string, unknown>) { return api.patch(`/admin/catalog/variants/${id}`, input); }
export async function getPlatformMappings(): Promise<PlatformPartnerMapping[]> {
  const res = await api.get<{ data: PlatformPartnerMapping[] }>('/admin/catalog/partner-mappings'); return res.data.data ?? [];
}
export async function createPlatformMapping(input: Record<string, unknown>) { return api.post('/admin/catalog/partner-mappings', input); }
export async function updatePlatformMapping(id: string, input: Record<string, unknown>) { return api.patch(`/admin/catalog/partner-mappings/${id}`, input); }
export async function getPartnerCoverage(id: string): Promise<Record<string, unknown>[]> {
  const res = await api.get<{ data: Record<string, unknown>[] }>(`/admin/catalog/partners/${id}/coverage`); return res.data.data ?? [];
}
export async function addPartnerCoverage(id: string, input: { city: string; locality?: string }) { return api.post(`/admin/catalog/partners/${id}/coverage`, input); }
export async function deletePartnerCoverage(id: string, coverageId: string) { return api.delete(`/admin/catalog/partners/${id}/coverage/${coverageId}`); }

export interface BusinessClaim {
  id: string;
  business_id: string;
  business_name: string;
  category_slug: string;
  category: string;
  address: string;
  locality: string;
  city: string;
  claimant_id: string;
  claimant_name: string;
  claimant_phone: string;
  message: string;
  created_at: string;
}

export interface Report {
  id: string;
  reporter_phone?: string;
  target_type: string;
  target_id: string;
  target_name?: string;
  reason: string;
  status: string;
  created_at: string;
  resolved_at?: string;
  resolution_reason?: string;
}

export interface Offer {
  id: string;
  business_id: string;
  business_name: string;
  title: string;
  description?: string;
  starts_at: string;
  ends_at: string;
  status: string;
  discount_percent?: number;
}

export interface AuditLog {
  id: string;
  actor_phone?: string;
  action: string;
  target_type: string;
  target_id: string;
  reason?: string;
  created_at: string;
}

export interface AdminUser {
  id: string;
  phone_e164: string;
  display_name: string;
  role: string;
  created_at: string;
}

export interface AdminTrendPoint {
  date: string;
  new_listings: number;
  service_requests: number;
  customer_orders: number;
}

export interface AdminCategoryVolume {
  category: string;
  count: number;
}

export interface AdminTrends {
  series: AdminTrendPoint[];
  categories: AdminCategoryVolume[];
}

export interface ListingActivity {
  id: string;
  user_id: string;
  phone_e164: string;
  display_name: string;
  business_id: string;
  business_name: string;
  category: string;
  city: string;
  status: string;
  created_at: string;
}

export interface UserAccessRecord {
  id: string;
  phone_e164: string;
  display_name: string;
  status: string;
  roles: string[];
  created_at: string;
}

// ---------- API client methods ----------

export async function getStats(city: string, range: string): Promise<Stats> {
  const params: Record<string, string> = { range };
  if (city !== 'All Cities') params.city = city;
  const res = await api.get<{ data: Stats }>('/admin/stats', { params });
  return res.data.data;
}

export async function getAdminTrends(city: string, range: string): Promise<AdminTrends> {
  const params: Record<string, string> = { range };
  if (city !== 'All Cities') params.city = city;
  const res = await api.get<{ data: AdminTrends }>('/admin/trends', { params });
  return res.data.data;
}

export async function getListingActivity(city: string, range: string): Promise<ListingActivity[]> {
  const params: Record<string, string> = { range };
  if (city !== 'All Cities') params.city = city;
  const res = await api.get<{ data: ListingActivity[] }>('/admin/listing-activity', { params });
  return res.data.data ?? [];
}

export async function getUserAccess(): Promise<{ users: UserAccessRecord[]; canManageRoles: boolean }> {
  const res = await api.get<{ data: UserAccessRecord[]; meta?: { can_manage_roles?: boolean } }>('/admin/user-access');
  return { users: res.data.data ?? [], canManageRoles: res.data.meta?.can_manage_roles === true };
}

export async function saveUserAccess(phone_e164: string, display_name: string, roles: string[]): Promise<void> {
  await api.post('/admin/user-access', { phone_e164, display_name, roles });
}

export async function getPendingBusinesses(): Promise<Business[]> {
  const res = await api.get<{ data: Business[] }>('/admin/businesses/pending');
  return res.data.data ?? [];
}

export async function getAllBusinesses(status?: string): Promise<Business[]> {
  const params = status && status !== 'all' ? { status } : {};
  const res = await api.get<{ data: Business[] }>('/admin/businesses', { params });
  return res.data.data ?? [];
}

export async function approveBusiness(id: string, reason?: string) {
  const res = await api.post(`/admin/businesses/${id}/approve`, { reason });
  return res.data;
}

export async function rejectBusiness(id: string, reason: string) {
  const res = await api.post(`/admin/businesses/${id}/reject`, { reason });
  return res.data;
}

export async function verifyBusiness(id: string, verification_status: 'verified' | 'rejected', reason?: string) {
  const res = await api.post(`/admin/businesses/${id}/verify`, { verification_status, reason });
  return res.data;
}

export async function getBusinessClaims(): Promise<BusinessClaim[]> {
  const res = await api.get<{ data: BusinessClaim[] }>('/admin/business-claims');
  return res.data.data ?? [];
}

export async function decideBusinessClaim(id: string, decision: 'approve' | 'reject', note: string) {
  const res = await api.post(`/admin/business-claims/${id}/decision`, { decision, note });
  return res.data;
}

export async function getReports(status?: string): Promise<Report[]> {
  const params = status && status !== 'all' ? { status } : {};
  const res = await api.get<{ data: Report[] }>('/admin/reports', { params });
  return res.data.data ?? [];
}

export async function resolveReport(id: string, resolution: 'action_taken' | 'dismissed', reason?: string) {
  const res = await api.post(`/admin/reports/${id}/resolve`, { resolution, reason });
  return res.data;
}

export async function getOffers(status?: string): Promise<Offer[]> {
  const params = status && status !== 'all' ? { status } : {};
  const res = await api.get<{ data: Offer[] }>('/admin/offers', { params });
  return res.data.data ?? [];
}

export async function approveOffer(id: string) {
  const res = await api.post(`/admin/offers/${id}/approve`);
  return res.data;
}

export async function rejectOffer(id: string) {
  const res = await api.post(`/admin/offers/${id}/reject`);
  return res.data;
}

export async function getAuditLogs(): Promise<AuditLog[]> {
  const res = await api.get<{ data: AuditLog[] }>('/admin/audit-logs');
  return res.data.data ?? [];
}

export async function getAdmins(): Promise<AdminUser[]> {
  const res = await api.get<{ data: AdminUser[] }>('/admin/admins');
  return res.data.data ?? [];
}

export async function addAdmin(phone_e164: string, display_name?: string): Promise<AdminUser> {
  const res = await api.post<{ data: AdminUser }>('/admin/admins', {
    phone_e164,
    display_name: display_name || 'Platform Admin',
  });
  return res.data.data;
}

export async function revokeAdmin(userId: string) {
  const res = await api.delete(`/admin/admins/${userId}`);
  return res.data;
}

export interface ServiceLocation {
  id: string;
  district_id: string;
  district_name: string;
  name: string;
  slug: string;
  pin_codes: string[];
  latitude?: number;
  longitude?: number;
  service_radius_km: number;
  delivery_enabled: boolean;
  is_active: boolean;
  food_delivery_enabled: boolean;
  grocery_delivery_enabled: boolean;
  medicines_delivery_enabled: boolean;
  local_services_enabled: boolean;
  transport_enabled: boolean;
  merchant_discovery_enabled: boolean;
  created_at: string;
}

export interface ServiceLocationInput {
  district: string;
  name: string;
  pin_codes: string[];
  latitude?: number;
  longitude?: number;
  service_radius_km: number;
  delivery_enabled: boolean;
  is_active: boolean;
  food_delivery_enabled: boolean;
  grocery_delivery_enabled: boolean;
  medicines_delivery_enabled: boolean;
  local_services_enabled: boolean;
  transport_enabled: boolean;
  merchant_discovery_enabled: boolean;
}

export async function getServiceLocations(): Promise<ServiceLocation[]> {
  const res = await api.get<{ data: ServiceLocation[] }>('/admin/service-locations');
  return res.data.data ?? [];
}

export async function addServiceLocation(input: ServiceLocationInput): Promise<{ id: string }> {
  const res = await api.post<{ data: { id: string } }>('/admin/service-locations', input);
  return res.data.data;
}

export async function updateServiceLocation(id: string, input: Partial<ServiceLocationInput>): Promise<void> {
  await api.patch(`/admin/service-locations/${id}`, input);
}

export interface LocalServicesOverview {
  total_requests: number;
  active_requests: number;
  completed_requests: number;
  disputed_requests: number;
  no_show_requests: number;
  total_quotations: number;
  quotations_awaiting: number;
  professionals: number;
  reviews_count: number;
  reviews_average: number | null;
  requests_by_category: { category: string; count: number }[];
}

export interface AdminServiceRequest {
  id: string;
  reference_code: string;
  business_name: string;
  city: string;
  customer_name: string;
  customer_phone: string;
  description: string;
  status: string;
  service_category_slug: string;
  requested_for: string | null;
  assigned_member_id: string | null;
  assigned_member_name: string | null;
  completion_evidence_urls: string[];
  cancel_reason: string;
  dispute_reason: string;
  created_at: string;
  updated_at: string;
}

export interface AdminServiceQuotation {
  id: string;
  request_id: string;
  reference_code: string;
  business_name: string;
  version: number;
  status: string;
  total_minor: number;
  currency: string;
  created_at?: string;
  submitted_at?: string;
  approved_at?: string;
  rejected_at?: string;
}

export interface AdminServiceReview {
  id: string;
  request_id: string;
  reference_code: string;
  business_name: string;
  rating: number;
  comment: string;
  created_at?: string;
}

export interface AdminServiceProfessional {
  id: string;
  business_name: string;
  city: string;
  category_slug: string;
  status: string;
  verification_status: string;
  provider_type: string;
  accepts_requests: boolean;
  service_radius_m: number;
  experience_years: number | null;
  created_at?: string;
}

export interface ServiceCategory {
  id: string;
  parent_slug: string;
  slug: string;
  name: string;
  name_or?: string;
  icon_name?: string;
  description?: string;
  service_modes?: string[];
  pricing_models?: string[];
  verification_required: boolean;
  is_active: boolean;
  sort_order: number;
  created_at?: string;
  updated_at?: string;
}

export interface ServiceCategoryInput {
  slug: string;
  name: string;
  name_or?: string;
  icon_name?: string;
  description?: string;
  service_modes?: string[];
  pricing_models?: string[];
  verification_required?: boolean;
  is_active?: boolean;
  sort_order?: number;
}

export async function getLocalServicesOverview(signal?: AbortSignal): Promise<LocalServicesOverview> {
  const res = await api.get<{ data: LocalServicesOverview }>('/admin/local-services/overview', { signal });
  return res.data.data;
}

export async function getLocalServicesRequests(status?: string, signal?: AbortSignal): Promise<AdminServiceRequest[]> {
  const params: Record<string, string> = {};
  if (status && status !== 'all') params.status = status;
  const res = await api.get<{ data: AdminServiceRequest[] }>('/admin/local-services/requests', { params, signal });
  return res.data.data ?? [];
}

export async function getLocalServicesQuotations(status?: string, signal?: AbortSignal): Promise<AdminServiceQuotation[]> {
  const params: Record<string, string> = {};
  if (status && status !== 'all') params.status = status;
  const res = await api.get<{ data: AdminServiceQuotation[] }>('/admin/local-services/quotations', { params, signal });
  return res.data.data ?? [];
}

export async function getLocalServicesReviews(signal?: AbortSignal): Promise<AdminServiceReview[]> {
  const res = await api.get<{ data: AdminServiceReview[] }>('/admin/local-services/reviews', { signal });
  return res.data.data ?? [];
}

export async function getLocalServicesProfessionals(signal?: AbortSignal): Promise<AdminServiceProfessional[]> {
  const res = await api.get<{ data: AdminServiceProfessional[] }>('/admin/local-services/professionals', { signal });
  return res.data.data ?? [];
}

export async function getServiceCategories(includeInactive = false, signal?: AbortSignal): Promise<ServiceCategory[]> {
  const params = includeInactive ? { include_inactive: 'true' } : {};
  const res = await api.get<{ data: ServiceCategory[] }>('/admin/services/categories', { params, signal });
  return res.data.data ?? [];
}

export async function createServiceCategory(input: ServiceCategoryInput): Promise<{ id: string; slug: string }> {
  const res = await api.post<{ data: { id: string; slug: string } }>('/admin/services/categories', input);
  return res.data.data;
}

export async function updateServiceCategory(id: string, input: Partial<ServiceCategoryInput>): Promise<void> {
  await api.patch(`/admin/services/categories/${encodeURIComponent(id)}`, input);
}
