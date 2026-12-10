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
