// Mirror of the Go JSON contracts (backend/internal/discovery Business,
// cmd/api experience catalog items, mobile HomeFeed models).

export type Category = {
  slug: string;
  name: string;
  icon_name?: string;
  description?: string;
};

export type Business = {
  id: string;
  name: string;
  slug?: string;
  category_slug: string;
  category_name?: string;
  address_text: string;
  locality?: string;
  city?: string;
  latitude?: number;
  longitude?: number;
  distance_m?: number;
  status: string;
  verification_status: string;
  phone_e164?: string;
  is_open_now: boolean;
  accepts_requests: boolean;
  cover_photo_url?: string;
  rating?: number;
  review_count?: number;
  delivery_enabled: boolean;
  delivery_time_mins: number;
  delivery_fee: number;
  min_order_amount: number;
};

export type Product = {
  id: string;
  business_id: string;
  name: string;
  description?: string;
  price?: number;
  currency?: string;
  image_url?: string;
  is_published?: boolean;
  stock_status?: string;
  available_quantity?: number;
  inventory_mode?: string;
};

export type Service = {
  id: string;
  business_id: string;
  name: string;
  description?: string;
  service_category_slug?: string;
  indicative_price_min?: number | null;
  indicative_price_max?: number | null;
  currency?: string;
  image_url?: string;
  is_active?: boolean;
};

export type BusinessDetail = Business & {
  products?: Product[];
  services?: Service[];
  offers?: Offer[];
  description?: string;
  service_radius_m?: number;
  business_hours?: { weekday: number; opens_at?: string | null; closes_at?: string | null; is_closed: boolean }[];
};

export type Offer = {
  id: string;
  business_id: string;
  title: string;
  description?: string;
  discount_percent?: number | null;
  ends_at: string;
  image_url?: string;
  business_name?: string;
  business_city?: string;
  business_locality?: string;
};

// experience/home + explore catalog item (experienceCatalogItem)
export type CatalogItem = {
  id: string;
  type: string;
  business_id: string;
  business_name: string;
  city: string;
  business_locality?: string;
  category_name: string;
  name: string;
  price?: number;
  price_max?: number;
  currency: string;
  image_url?: string;
  published_at?: string;
  sponsored?: boolean;
};

export type HomeFeed = {
  offers: Offer[];
  openNow: Business[];
  services: Business[];
  newArrivals: CatalogItem[];
  recommended: CatalogItem[];
  trending: CatalogItem[];
  buyAgain: CatalogItem[];
  bookAgain: CatalogItem[];
  recentlyViewed: CatalogItem[];
  sponsored: CatalogItem[];
};

export type ExploreCollection = {
  id: string;
  title: string;
  subtitle: string;
  category_slug: string;
  image_url?: string;
  item_count: number;
  items: CatalogItem[];
};

export type ExploreFeed = {
  trending: CatalogItem[];
  new_businesses: CatalogItem[];
  offers: Offer[];
  collections: ExploreCollection[];
};

export type SearchResults = {
  businesses: Business[];
  products: (CatalogItem & { business_name: string })[];
  services: CatalogItem[];
  doctors: {
    id: string;
    full_name: string;
    qualifications: string;
    specialization: string;
    profile_photo_url?: string;
    location_count: number;
  }[];
};

export type CartLine = {
  productId: string;
  productName: string;
  businessId: string;
  businessName: string;
  unitPrice: number;
  quantity: number;
  imageUrl?: string;
};

export type LocationPref = {
  city: string;
  locality: string;
};

// GET /app-ui/home published slide (homeSlide in app_home.go; server already
// window/locality/eligibility-filters these).
export type HomeSlide = {
  id: string;
  image_url: string;
  alt: string;
  size?: string;
  fit?: string;
  placement?: string;
  target_kind: string;
  target_id: string;
  business_id?: string;
  grocery_product?: boolean;
  sponsored: boolean;
};

export type HomeConfiguration = {
  sections?: { key: string; visible: boolean; limit: number; hide_empty: boolean }[];
  categories?: { key: string; label: string }[];
  slides: HomeSlide[];
  autoplay_seconds?: number;
};
