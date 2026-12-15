// Phase 9A.4 curated category taxonomy.
//
// Premium marketplaces show a small, curated set of categories that
// actually have supply — never the raw taxonomy dump. Each entry maps to
// the backend's server-side slug expansion (discovery businessCategorySlugs)
// and carries its own icon + blurb. Visibility is data-gated at runtime:
// tiles render only when the selected city has matching businesses or
// published products (counts come from live API data, never fabricated).

export type CuratedCategory = {
  slug: string;
  name: string;
  blurb: string;
  tone: 'shop' | 'pro';
};

export const SHOP_CATEGORIES: CuratedCategory[] = [
  { slug: 'food', name: 'Food & Dining', blurb: 'Restaurants, cafes & bakeries', tone: 'shop' },
  { slug: 'grocery', name: 'Grocery', blurb: 'Daily essentials & kirana', tone: 'shop' },
  { slug: 'shops', name: 'Shops & Retail', blurb: 'Fashion, general stores & more', tone: 'shop' },
  { slug: 'electronics', name: 'Electronics & Mobile', blurb: 'Phones, gadgets & accessories', tone: 'shop' },
  { slug: 'fashion', name: 'Fashion & Apparel', blurb: 'Clothing & accessories', tone: 'shop' },
  { slug: 'medicines', name: 'Medical & Pharmacy', blurb: 'Medicines & wellness stores', tone: 'shop' },
  { slug: 'home_furniture', name: 'Home & Furniture', blurb: 'Furniture & home decor', tone: 'shop' },
  { slug: 'hotels_stays', name: 'Hotels & Stays', blurb: 'Rooms & homestays nearby', tone: 'shop' },
];

export const PRO_CATEGORIES: CuratedCategory[] = [
  { slug: 'doctors', name: 'Doctors & Clinics', blurb: 'Verified doctors near you', tone: 'pro' },
  { slug: 'services', name: 'Home Services', blurb: 'Tradespeople for repairs & care', tone: 'pro' },
  { slug: 'electrician', name: 'Electrician', blurb: 'Wiring, fans, switches & more', tone: 'pro' },
  { slug: 'plumber', name: 'Plumber', blurb: 'Leaks, fittings & bathroom work', tone: 'pro' },
  { slug: 'carpenter', name: 'Carpenter', blurb: 'Furniture repair & woodwork', tone: 'pro' },
  { slug: 'ac_repair', name: 'AC & Appliances', blurb: 'AC, fridge & appliance repair', tone: 'pro' },
  { slug: 'salon', name: 'Salon & Beauty', blurb: 'Haircuts, grooming & styling', tone: 'pro' },
  { slug: 'fitness_wellness', name: 'Fitness & Wellness', blurb: 'Gyms, yoga & wellness centres', tone: 'pro' },
  { slug: 'education', name: 'Education & Coaching', blurb: 'Tuition, coaching & training', tone: 'pro' },
  { slug: 'automobile', name: 'Auto Care', blurb: 'Garages, servicing & detailing', tone: 'pro' },
  { slug: 'events_catering', name: 'Events & Catering', blurb: 'Catering, decorators & planners', tone: 'pro' },
  { slug: 'agriculture', name: 'Agriculture', blurb: 'Seeds, tools & farm supplies', tone: 'shop' },
  { slug: 'construction', name: 'Construction', blurb: 'Materials, cement & contractors', tone: 'pro' },
  { slug: 'cab_auto', name: 'Transport & Vehicles', blurb: 'Passenger rides & goods cargo', tone: 'pro' },
];

export const ALL_CURATED = [...SHOP_CATEGORIES, ...PRO_CATEGORIES];

export function curatedBySlug(slug: string): CuratedCategory | undefined {
  return ALL_CURATED.find((c) => c.slug === slug);
}

export type CategorySupply = {
  slug: string;
  businesses: number;
  products: number;
  services: number;
};
