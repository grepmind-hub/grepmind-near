-- Migration 093: Phase 8B Service Category Master (Additive Only)
-- Children of the existing top-level 'services' category. Does not alter the
-- 18-slug V2.0 taxonomy or existing GET /categories rows.

BEGIN;

-- 1. Admin-managed service (trade) category master
CREATE TABLE IF NOT EXISTS service_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_slug TEXT NOT NULL DEFAULT 'services',
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    name_or TEXT NOT NULL DEFAULT '',
    icon_name TEXT NOT NULL DEFAULT 'handyman',
    description TEXT NOT NULL DEFAULT '',
    service_modes TEXT[] NOT NULL DEFAULT ARRAY['doorstep']::TEXT[],
    pricing_models TEXT[] NOT NULL DEFAULT ARRAY['fixed']::TEXT[],
    verification_required BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    sort_order INTEGER NOT NULL DEFAULT 100,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (parent_slug = 'services'),
    CHECK (char_length(name) > 0),
    CHECK (service_modes <@ ARRAY['doorstep', 'workshop', 'business_location', 'urgent']::TEXT[]),
    CHECK (cardinality(service_modes) >= 1),
    CHECK (pricing_models <@ ARRAY['fixed', 'visit_charge', 'hourly', 'unit', 'quotation', 'appointment']::TEXT[]),
    CHECK (cardinality(pricing_models) >= 1)
);

CREATE INDEX IF NOT EXISTS service_categories_active_sort_idx
    ON service_categories (is_active, sort_order ASC, name ASC);

-- 2. Optional trade-subcategory rows (admin-managed; no Flutter hardcoding)
CREATE TABLE IF NOT EXISTS service_subcategories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_category_id UUID NOT NULL REFERENCES service_categories(id) ON DELETE CASCADE,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    name_or TEXT NOT NULL DEFAULT '',
    icon_name TEXT NOT NULL DEFAULT 'handyman',
    is_active BOOLEAN NOT NULL DEFAULT true,
    sort_order INTEGER NOT NULL DEFAULT 100,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (char_length(name) > 0)
);

CREATE INDEX IF NOT EXISTS service_subcategories_parent_idx
    ON service_subcategories (service_category_id, is_active, sort_order ASC);

-- 3. Seed 24 initial service categories (Phase 8B prompt Task 1)
INSERT INTO service_categories
    (parent_slug, slug, name, icon_name, description, service_modes, pricing_models, verification_required, sort_order)
VALUES
    ('services', 'electrician', 'Electrician', 'electrical_services',
     'Wiring, fans, switches and electrical repairs',
     ARRAY['doorstep', 'urgent']::TEXT[], ARRAY['fixed', 'visit_charge', 'quotation']::TEXT[], true, 10),
    ('services', 'plumber', 'Plumber', 'plumbing',
     'Leaks, fittings, pipelines and bathroom repairs',
     ARRAY['doorstep', 'urgent']::TEXT[], ARRAY['fixed', 'visit_charge', 'quotation']::TEXT[], true, 20),
    ('services', 'carpenter', 'Carpenter', 'carpenter',
     'Furniture repair, doors, cabinets and woodwork',
     ARRAY['doorstep', 'workshop']::TEXT[], ARRAY['fixed', 'quotation']::TEXT[], false, 30),
    ('services', 'ac_repair', 'AC Repair', 'ac_unit',
     'AC servicing, gas refill and installation',
     ARRAY['doorstep', 'urgent']::TEXT[], ARRAY['fixed', 'visit_charge', 'quotation']::TEXT[], true, 40),
    ('services', 'refrigerator_repair', 'Refrigerator Repair', 'kitchen',
     'Fridge and freezer repair and maintenance',
     ARRAY['doorstep', 'workshop']::TEXT[], ARRAY['visit_charge', 'quotation']::TEXT[], true, 50),
    ('services', 'washing_machine_repair', 'Washing Machine Repair', 'local_laundry',
     'Washer and dryer repair and installation',
     ARRAY['doorstep', 'workshop']::TEXT[], ARRAY['visit_charge', 'quotation']::TEXT[], true, 60),
    ('services', 'tv_electronics_repair', 'TV & Electronics Repair', 'tv',
     'Television and consumer electronics repair',
     ARRAY['doorstep', 'workshop']::TEXT[], ARRAY['visit_charge', 'quotation']::TEXT[], true, 70),
    ('services', 'ro_water_purifier', 'RO & Water Purifier', 'water_drop',
     'RO service, filter change and purifier installation',
     ARRAY['doorstep']::TEXT[], ARRAY['fixed', 'visit_charge']::TEXT[], true, 80),
    ('services', 'computer_laptop_repair', 'Computer & Laptop Repair', 'computer',
     'Laptop and desktop hardware and software repair',
     ARRAY['doorstep', 'workshop']::TEXT[], ARRAY['visit_charge', 'quotation', 'hourly']::TEXT[], false, 90),
    ('services', 'mobile_repair', 'Mobile Repair', 'smartphone',
     'Phone screen, battery and component repair',
     ARRAY['workshop', 'doorstep']::TEXT[], ARRAY['fixed', 'quotation']::TEXT[], false, 100),
    ('services', 'home_cleaning', 'Home Cleaning', 'cleaning_services',
     'Deep cleaning, kitchen and bathroom cleaning',
     ARRAY['doorstep']::TEXT[], ARRAY['fixed', 'hourly', 'unit']::TEXT[], false, 110),
    ('services', 'pest_control', 'Pest Control', 'bug_report',
     'Pest treatment and hygiene services',
     ARRAY['doorstep']::TEXT[], ARRAY['fixed', 'quotation']::TEXT[], true, 120),
    ('services', 'painting', 'Painting', 'format_paint',
     'Interior and exterior painting and decor',
     ARRAY['doorstep']::TEXT[], ARRAY['quotation', 'unit']::TEXT[], false, 130),
    ('services', 'mason_construction', 'Mason & Construction', 'construction',
     'Masonry, civil repair and construction work',
     ARRAY['doorstep']::TEXT[], ARRAY['quotation']::TEXT[], false, 140),
    ('services', 'welder_fabrication', 'Welder & Fabrication', 'handyman',
     'Welding, grills, gates and metal fabrication',
     ARRAY['doorstep', 'workshop']::TEXT[], ARRAY['quotation', 'fixed']::TEXT[], false, 150),
    ('services', 'beauty_salon', 'Beauty & Salon', 'content_cut',
     'Salon, grooming and beauty services at location or shop',
     ARRAY['business_location', 'doorstep']::TEXT[], ARRAY['fixed', 'appointment']::TEXT[], false, 160),
    ('services', 'tailoring', 'Tailoring', 'checkroom',
     'Alterations, stitching and custom tailoring',
     ARRAY['business_location', 'doorstep']::TEXT[], ARRAY['fixed', 'unit', 'appointment']::TEXT[], false, 170),
    ('services', 'laundry', 'Laundry', 'local_laundry',
     'Wash, dry clean and laundry pickup',
     ARRAY['business_location', 'doorstep']::TEXT[], ARRAY['fixed', 'unit']::TEXT[], false, 180),
    ('services', 'cctv_installation', 'CCTV Installation', 'videocam',
     'CCTV design, installation and maintenance',
     ARRAY['doorstep']::TEXT[], ARRAY['fixed', 'quotation']::TEXT[], true, 190),
    ('services', 'inverter_battery', 'Inverter & Battery', 'battery_charging_full',
     'Inverter setup, battery replacement and service',
     ARRAY['doorstep']::TEXT[], ARRAY['fixed', 'visit_charge', 'quotation']::TEXT[], true, 200),
    ('services', 'solar_installation', 'Solar Installation', 'solar_power',
     'Solar panel design and installation',
     ARRAY['doorstep']::TEXT[], ARRAY['quotation']::TEXT[], true, 210),
    ('services', 'vehicle_repair', 'Vehicle Repair', 'directions_car',
     'Two-wheeler and four-wheeler repair and service',
     ARRAY['workshop', 'doorstep']::TEXT[], ARRAY['visit_charge', 'quotation', 'fixed']::TEXT[], true, 220),
    ('services', 'gardening', 'Gardening', 'yard',
     'Garden care, trimming and landscaping',
     ARRAY['doorstep']::TEXT[], ARRAY['fixed', 'hourly']::TEXT[], false, 230),
    ('services', 'packers_movers', 'Packers & Movers', 'local_shipping',
     'Packing, moving and relocation assistance',
     ARRAY['doorstep']::TEXT[], ARRAY['quotation', 'unit']::TEXT[], true, 240)
ON CONFLICT (slug) DO NOTHING;

-- 4. Least-privilege grants (when role exists)
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON
            service_categories, service_subcategories
        TO abashyaka_api;
    END IF;
END $$;

COMMIT;
