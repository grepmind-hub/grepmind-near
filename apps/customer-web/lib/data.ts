import { api, envelopeData } from './api';
import type {
  Business,
  BusinessDetail,
  Category,
  CatalogItem,
  ExploreFeed,
  HomeConfiguration,
  HomeFeed,
  Offer,
  Product,
  SearchResults,
} from './types';

const DEFAULT_CITY = 'Jajpur';
const DEFAULT_LOCALITY = 'Chhatia';

export function getLocation(): { city: string; locality: string } {
  if (typeof window === 'undefined') {
    return { city: DEFAULT_CITY, locality: DEFAULT_LOCALITY };
  }
  return {
    city: window.sessionStorage.getItem('customer_city') || DEFAULT_CITY,
    locality: window.sessionStorage.getItem('customer_locality') || DEFAULT_LOCALITY,
  };
}

export function setLocation(city: string, locality: string) {
  if (typeof window === 'undefined') return;
  window.sessionStorage.setItem('customer_city', city);
  window.sessionStorage.setItem('customer_locality', locality);
}

export async function fetchCategories(): Promise<Category[]> {
  const res = await api.get('/categories');
  const data = envelopeData<Category[]>(res as never);
  return Array.isArray(data) ? data : [];
}

/** Admin-published home configuration incl. banner slides (server-filtered). */
export async function fetchHomeConfiguration(): Promise<HomeConfiguration> {
  const res = await api.get('/app-ui/home');
  const data = envelopeData<HomeConfiguration>(res as never);
  return {
    slides: Array.isArray(data?.slides) ? data.slides : [],
    categories: data?.categories,
    sections: data?.sections,
    autoplay_seconds: data?.autoplay_seconds,
  };
}

export async function fetchBusinesses(params: {
  city?: string;
  locality?: string;
  category_slug?: string;
  q?: string;
  limit?: number;
}): Promise<Business[]> {
  const res = await api.get('/businesses', { params });
  const data = envelopeData<Business[]>(res as never);
  return Array.isArray(data) ? data : [];
}

export async function fetchBusinessDetail(id: string): Promise<BusinessDetail> {
  const res = await api.get(`/businesses/${id}`);
  return envelopeData<BusinessDetail>(res as never);
}

export async function fetchBusinessProducts(id: string): Promise<Product[]> {
  const res = await api.get(`/businesses/${id}/products`);
  const data = envelopeData<Product[]>(res as never);
  return Array.isArray(data) ? data : [];
}

export async function fetchHomeFeed(city: string, locality: string): Promise<HomeFeed> {
  const [homeRes, exploreRes, offersRes, newRes] = await Promise.allSettled([
    api.get('/experience/home', { params: { city, locality } }),
    api.get('/experience/explore', { params: { city, locality } }),
    api.get('/offers', { params: { city, locality, limit: 8 } }),
    api.get('/catalog/new-arrivals', {
      params: { city, locality, type: 'all', limit: 8 },
    }),
  ]);

  const emptyCatalog: CatalogItem[] = [];
  const homeData =
    homeRes.status === 'fulfilled'
      ? (envelopeData<Record<string, CatalogItem[]>>(homeRes.value as never) ?? {})
      : {};
  const exploreData =
    exploreRes.status === 'fulfilled'
      ? envelopeData<ExploreFeed>(exploreRes.value as never)
      : null;
  const offers =
    offersRes.status === 'fulfilled'
      ? ((envelopeData<Offer[]>(offersRes.value as never) ?? []) as Offer[])
      : [];
  const newArrivals =
    newRes.status === 'fulfilled'
      ? ((envelopeData<CatalogItem[]>(newRes.value as never) ?? []) as CatalogItem[])
      : [];

  const pick = (key: string): CatalogItem[] => {
    const v = homeData[key];
    return Array.isArray(v) ? v : emptyCatalog;
  };

  return {
    offers: Array.isArray(offers) ? offers : [],
    openNow: [],
    services: [],
    newArrivals: Array.isArray(newArrivals) ? newArrivals : [],
    recommended: pick('recommended'),
    trending: pick('trending'),
    buyAgain: pick('buy_again'),
    bookAgain: pick('book_again'),
    recentlyViewed: pick('recently_viewed'),
    sponsored: pick('sponsored'),
  };
}

export async function fetchExplore(city: string, locality: string): Promise<ExploreFeed> {
  const res = await api.get('/experience/explore', { params: { city, locality } });
  return envelopeData<ExploreFeed>(res as never);
}

export async function searchUniversal(
  q: string,
  opts: { city?: string; locality?: string; group?: string; limit?: number; offset?: number },
): Promise<SearchResults> {
  const res = await api.get('/search', {
    params: {
      q,
      city: opts.city,
      locality: opts.locality,
      group: opts.group,
      limit: opts.limit ?? 20,
      offset: opts.offset ?? 0,
    },
  });
  const data = envelopeData<SearchResults>(res as never);
  return {
    businesses: data?.businesses ?? [],
    products: data?.products ?? [],
    services: data?.services ?? [],
    doctors: data?.doctors ?? [],
  };
}

export type Suggestion = { text: string; kind: string };

export async function fetchSuggestions(q: string, city?: string): Promise<Suggestion[]> {
  const res = await api.get('/search/suggestions', { params: { q, city } });
  const data = envelopeData<Suggestion[]>(res as never);
  return Array.isArray(data) ? data : [];
}

export async function fetchCityOffers(city: string, locality?: string): Promise<Offer[]> {
  const res = await api.get('/offers', { params: { city, locality, limit: 20 } });
  const data = envelopeData<Offer[]>(res as never);
  return Array.isArray(data) ? data : [];
}

/**
 * Live supply counts per curated category for one city, derived from the
 * same business/product endpoints the pages render — categories with no
 * supply are hidden instead of linking to dead ends.
 */
export async function fetchCategorySupply(
  slugs: string[],
  city: string,
): Promise<Map<string, { businesses: number; products: number; services: number }>> {
  const out = new Map<string, { businesses: number; products: number; services: number }>();
  const results = await Promise.allSettled(
    slugs.map(async (slug) => {
      const businesses = await fetchBusinesses({ city, category_slug: slug, limit: 50 });
      let products = 0;
      let services = 0;
      await Promise.allSettled(
        businesses.slice(0, 8).map(async (b) => {
          const [prods, detail] = await Promise.allSettled([
            fetchBusinessProducts(b.id),
            fetchBusinessDetail(b.id),
          ]);
          if (prods.status === 'fulfilled') products += prods.value.length;
          if (detail.status === 'fulfilled') services += (detail.value.services ?? []).length;
        }),
      );
      return { slug, businesses: businesses.length, products, services };
    }),
  );
  for (const r of results) {
    if (r.status === 'fulfilled') out.set(r.value.slug, r.value);
  }
  return out;
}

/** Published products across a city's businesses (for the products rail). */
export async function fetchCityProducts(
  city: string,
  perBusinessLimit = 6,
  maxBusinesses = 8,
): Promise<Product[]> {
  const businesses = await fetchBusinesses({ city, limit: 24 });
  const shopMix = businesses.filter((b) => b.delivery_enabled || b.category_slug !== 'services');
  const picked = (shopMix.length > 0 ? shopMix : businesses).slice(0, maxBusinesses);
  const lists = await Promise.allSettled(picked.map((b) => fetchBusinessProducts(b.id)));
  const seen = new Set<string>();
  const out: Product[] = [];
  for (const r of lists) {
    if (r.status !== 'fulfilled') continue;
    for (const p of r.value) {
      if (p.is_published === false || p.price == null || p.stock_status === 'out_of_stock') continue;
      if (seen.has(p.id)) continue;
      seen.add(p.id);
      out.push(p);
      if (out.length >= perBusinessLimit * picked.length) break;
    }
  }
  return out;
}

// --- Auth (OTP, mirrors mobile) ---

export async function requestOtp(phone: string): Promise<{ challenge_id?: string }> {
  const res = await api.post('/auth/otp/request', { phone_e164: phone });
  return envelopeData(res as never) ?? {};
}

export async function verifyOtp(phone: string, otp: string, challengeId?: string) {
  const res = await api.post('/auth/otp/verify', {
    phone_e164: phone,
    otp,
    challenge_id: challengeId,
  });
  return envelopeData<{
    access_token: string;
    refresh_token: string;
    user?: { id: string; roles?: string[] };
  }>(res as never);
}

export type ServiceabilityCheckResult = {
  status: 'active' | 'coming_soon' | 'unavailable' | 'outside_service_area' | 'ambiguous_pin';
  serviceable?: boolean;
  locality_id?: string;
  locality_name?: string;
  district_name?: string;
  pin_code?: string;
  message?: string;
  odia_message?: string;
  enabled_categories?: Record<string, boolean>;
  matching_localities?: Array<{
    locality_id: string;
    locality_name: string;
    district_name: string;
    pin_codes?: string[];
  }>;
};

export async function revalidateServiceability(params: {
  pin_code?: string;
  locality_id?: string;
  latitude?: number;
  longitude?: number;
}): Promise<ServiceabilityCheckResult> {
  const res = await api.post('/serviceability/check', params);
  return envelopeData<ServiceabilityCheckResult>(res as never);
}
