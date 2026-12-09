export interface Business {
  id: string;
  ownerPhone?: string;
  description?: string;
  name: string;
  category: string;
  categorySlug: string;
  locality: string;
  city: string;
  phone: string;
  rating?: number;
  reviewCount?: number;
  isOpen: boolean;
  isVerified: boolean;
  status?: string;
  verificationStatus?: string;
  address: string;
  serviceRadiusKm: number;
  acceptsRequests: boolean;
  coverPhotoUrl?: string;
}

export interface ServiceRequest {
  slotId?: string;
  id: string;
  businessId: string;
  customerName: string;
  customerPhone: string;
  serviceName: string;
  description: string;
  requestedFor: string;
  address: string;
  status: 'requested' | 'accepted' | 'scheduled' | 'professional_travelling' | 'arrived' | 'inspection_completed' | 'quotation_submitted' | 'quotation_approved' | 'quotation_rejected' | 'in_progress' | 'rescheduled' | 'declined' | 'rejected' | 'completed' | 'cancelled' | 'no_show' | 'disputed' | string;
  priceEstimate?: number;
  referenceCode?: string;
  quotationTotalMinor?: number;
  quotationStatus?: string;
  assignedMemberId?: string;
  assignedMemberName?: string;
  completionEvidenceUrls?: string[];
  createdAt: string;
}

export interface QuotationLineInput {
  line_type: string;
  description: string;
  quantity: number;
  unit_amount_minor: number;
  is_optional?: boolean;
  sort_order?: number;
}

export interface QuotationPayload {
  id: string;
  request_id: string;
  business_id: string;
  version: number;
  status: string;
  total_minor: number;
  currency: string;
  payment_disclosure: string;
  estimated_duration_mins?: number | null;
  tax_disclosure_text?: string;
  notes?: string;
  lines: Array<{
    id?: string;
    line_type: string;
    description: string;
    quantity: number;
    unit_amount_minor: number;
    amount_minor?: number;
    is_optional?: boolean;
    sort_order?: number;
  }>;
  created_at?: string;
}

export interface CatalogPack {
  id?: string;
  unit_label: string;
  price: number;
  mrp?: number | null;
  available_quantity?: number | null;
  stock_status: string;
  updated_at?: string;
}

export interface ProductWrite {
  dietary_type?: string;
  name: string;
  description: string;
  price: number;
  stock_status: string;
  is_published: boolean;
  image_url?: string;
  inventory_mode: string;
  available_quantity: number | null;
  unit_label?: string;
  mrp: number | null;
  gst_rate_bps: number | null;
  barcode: string;
  grocery_category: string;
  updated_at?: string;
  packs?: CatalogPack[];
}

export interface ProductItem {
  dietaryType?: string;
  productCode?: string;
  inventoryMode?: string;
  availableQuantity?: number;
  unitLabel?: string;
  mrp?: number;
  gstRateBps?: number;
  barcode?: string;
  groceryCategory?: string;
  updatedAt?: string;
  packs?: CatalogPack[];
  id: string;
  businessId: string;
  name: string;
  price: number;
  stockStatus: 'in_stock' | 'out_of_stock' | 'unknown';
  isPublished: boolean;
  description: string;
  imageUrl?: string;
}

export interface ServiceItem {
  id: string;
  businessId: string;
  name: string;
  basePrice: number;
  maximumPrice?: number;
  description: string;
  isActive: boolean;
}

export interface OperatingHoursDay {
  day: string;
  isOpen: boolean;
  openTime: string;
  closeTime: string;
}

export interface TeamMember {
  id: string;
  businessId: string;
  userId: string;
  name: string;
  phone: string;
  role: string;
  status: 'active' | 'suspended' | 'revoked';
  createdAt: string;
}

export interface MerchantSession {
  userId: string;
  name: string;
  phone: string;
  role: string;
  token: string;
  refreshToken?: string;
}

export interface MerchantOffer {
  id: string;
  business_id: string;
  title: string;
  description?: string;
  starts_at: string;
  ends_at: string;
  status: string;
  discount_percent?: number;
  terms?: string;
  image_url?: string;
}

