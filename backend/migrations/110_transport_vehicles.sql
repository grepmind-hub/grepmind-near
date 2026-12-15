-- 110_transport_vehicles.sql
-- Unified Local Passenger (Cab & Auto) and Goods Transport discovery, availability, and booking module.

CREATE TABLE IF NOT EXISTS transport_vehicle_categories (
    slug TEXT PRIMARY KEY,
    segment TEXT NOT NULL CHECK (segment IN ('passenger', 'goods')),
    name TEXT NOT NULL,
    odia_name TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    default_seats INT NOT NULL DEFAULT 0,
    default_capacity_kg INT NOT NULL DEFAULT 0,
    sort_order INT NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS transport_drivers (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    full_name TEXT NOT NULL,
    phone_e164 TEXT NOT NULL,
    photo_url TEXT NOT NULL DEFAULT '',
    dl_number TEXT NOT NULL,
    dl_category TEXT NOT NULL DEFAULT '',
    dl_expiry DATE,
    verification_status TEXT NOT NULL DEFAULT 'pending'
        CHECK (verification_status IN ('pending', 'approved', 'rejected', 'suspended')),
    approved_by UUID REFERENCES users(id),
    approved_at TIMESTAMPTZ,
    rejection_reason TEXT NOT NULL DEFAULT '',
    rating_avg NUMERIC(3,2) NOT NULL DEFAULT 5.00,
    total_trips INT NOT NULL DEFAULT 0,
    is_synthetic BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS transport_vehicles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    driver_user_id UUID NOT NULL REFERENCES transport_drivers(user_id) ON DELETE CASCADE,
    category_slug TEXT NOT NULL REFERENCES transport_vehicle_categories(slug),
    segment TEXT NOT NULL CHECK (segment IN ('passenger', 'goods')),
    registration_number TEXT NOT NULL,
    make_model TEXT NOT NULL DEFAULT '',
    seat_capacity INT NOT NULL DEFAULT 0,
    load_capacity_kg INT NOT NULL DEFAULT 0,
    rc_number TEXT NOT NULL DEFAULT '',
    rc_doc_key TEXT NOT NULL DEFAULT '',
    insurance_policy TEXT NOT NULL DEFAULT '',
    insurance_expiry DATE,
    insurance_doc_key TEXT NOT NULL DEFAULT '',
    permit_number TEXT NOT NULL DEFAULT '',
    permit_expiry DATE,
    permit_doc_key TEXT NOT NULL DEFAULT '',
    fitness_expiry DATE,
    fitness_doc_key TEXT NOT NULL DEFAULT '',
    puc_expiry DATE,
    puc_doc_key TEXT NOT NULL DEFAULT '',
    front_photo_key TEXT NOT NULL DEFAULT '',
    side_photo_key TEXT NOT NULL DEFAULT '',
    interior_photo_key TEXT NOT NULL DEFAULT '',
    trip_types TEXT[] NOT NULL DEFAULT ARRAY['local']::TEXT[],
    service_localities TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    coverage_radius_km NUMERIC(5,2) NOT NULL DEFAULT 10.00,
    verification_status TEXT NOT NULL DEFAULT 'pending'
        CHECK (verification_status IN ('pending', 'approved', 'rejected', 'suspended')),
    availability_status TEXT NOT NULL DEFAULT 'offline'
        CHECK (availability_status IN ('available', 'busy', 'ride_reserved', 'offline', 'location_expired')),
    last_location GEOGRAPHY(Point, 4326),
    last_location_at TIMESTAMPTZ,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS transport_vehicles_driver_idx ON transport_vehicles (driver_user_id);
CREATE INDEX IF NOT EXISTS transport_vehicles_geo_idx ON transport_vehicles USING GIST (last_location);
CREATE INDEX IF NOT EXISTS transport_vehicles_avail_idx ON transport_vehicles (segment, category_slug, availability_status, verification_status);

CREATE TABLE IF NOT EXISTS transport_bookings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reference_code TEXT NOT NULL UNIQUE,
    customer_user_id UUID NOT NULL REFERENCES users(id),
    driver_user_id UUID NOT NULL REFERENCES transport_drivers(user_id),
    vehicle_id UUID NOT NULL REFERENCES transport_vehicles(id),
    segment TEXT NOT NULL CHECK (segment IN ('passenger', 'goods')),
    category_slug TEXT NOT NULL REFERENCES transport_vehicle_categories(slug),
    pickup_address TEXT NOT NULL,
    pickup_locality TEXT NOT NULL DEFAULT '',
    pickup_location GEOGRAPHY(Point, 4326),
    destination_address TEXT NOT NULL,
    destination_location GEOGRAPHY(Point, 4326),
    requested_time TIMESTAMPTZ NOT NULL DEFAULT now(),
    passenger_count INT NOT NULL DEFAULT 1,
    goods_type TEXT NOT NULL DEFAULT '',
    approx_weight_kg NUMERIC(10,2) NOT NULL DEFAULT 0,
    load_dimensions TEXT NOT NULL DEFAULT '',
    goods_photo_keys TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    loading_assistance BOOLEAN NOT NULL DEFAULT false,
    unloading_assistance BOOLEAN NOT NULL DEFAULT false,
    notes TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'requested'
        CHECK (status IN ('requested', 'quoted', 'confirmed', 'arrived', 'in_progress', 'completed', 'cancelled', 'declined')),
    quoted_fare_minor BIGINT NOT NULL DEFAULT 0,
    quotation_notes TEXT NOT NULL DEFAULT '',
    quoted_at TIMESTAMPTZ,
    confirmed_at TIMESTAMPTZ,
    pickup_otp_hash TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    cancelled_by UUID REFERENCES users(id),
    cancellation_reason TEXT NOT NULL DEFAULT '',
    customer_rating INT CHECK (customer_rating IS NULL OR (customer_rating >= 1 AND customer_rating <= 5)),
    customer_review TEXT NOT NULL DEFAULT '',
    is_synthetic BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS transport_bookings_customer_idx ON transport_bookings (customer_user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS transport_bookings_driver_idx ON transport_bookings (driver_user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS transport_bookings_vehicle_status_idx ON transport_bookings (vehicle_id, status);

CREATE TABLE IF NOT EXISTS transport_policies (
    id TEXT PRIMARY KEY DEFAULT 'default',
    location_stale_minutes INT NOT NULL DEFAULT 15,
    default_radius_km NUMERIC(5,2) NOT NULL DEFAULT 3.00,
    expanded_radius_km NUMERIC(5,2) NOT NULL DEFAULT 5.00,
    max_radius_km NUMERIC(5,2) NOT NULL DEFAULT 15.00,
    quote_expiry_minutes INT NOT NULL DEFAULT 30,
    booking_enabled BOOLEAN NOT NULL DEFAULT true,
    updated_by UUID REFERENCES users(id),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO transport_policies (id) VALUES ('default') ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS transport_safety_incidents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    booking_id UUID REFERENCES transport_bookings(id) ON DELETE SET NULL,
    reporter_user_id UUID NOT NULL REFERENCES users(id),
    driver_user_id UUID REFERENCES transport_drivers(user_id),
    category TEXT NOT NULL,
    description TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'investigating', 'resolved')),
    admin_notes TEXT NOT NULL DEFAULT '',
    resolved_by UUID REFERENCES users(id),
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Seed Passenger Vehicle Categories (Admin-configurable)
INSERT INTO transport_vehicle_categories (slug, segment, name, odia_name, description, default_seats, default_capacity_kg, sort_order) VALUES
    ('auto_rickshaw', 'passenger', 'Auto Rickshaw', 'ଅଟୋ ରିକ୍ସା', 'Local 3-wheeler auto for short & town trips', 3, 0, 10),
    ('e_rickshaw', 'passenger', 'E-Rickshaw', 'ଇ-ରିକ୍ସା', 'Eco-friendly local e-rickshaw', 4, 0, 20),
    ('mini_cab', 'passenger', 'Mini Cab', 'ମିନି କ୍ୟାବ୍', 'Compact hatchback cab for local & station rides', 4, 0, 30),
    ('sedan', 'passenger', 'Sedan', 'ସେଡାନ୍', 'AC sedan cab for local & outstation travel', 4, 0, 40),
    ('suv_muv', 'passenger', 'SUV / MUV', 'ଏସୟୁଭି / ଏମୟୁଭି', 'Spacious 6-7 seater family & group travel', 7, 0, 50),
    ('traveller', 'passenger', 'Traveller', 'ଟ୍ରାଭେଲର୍', 'Group mini-bus / tempo traveller', 14, 0, 60)
ON CONFLICT (slug) DO NOTHING;

-- Seed Goods Vehicle Categories (Admin-configurable)
INSERT INTO transport_vehicle_categories (slug, segment, name, odia_name, description, default_seats, default_capacity_kg, sort_order) VALUES
    ('goods_auto', 'goods', 'Goods Auto', 'ମାଲବାହୀ ଅଟୋ', 'Small parcels, groceries & light goods', 0, 500, 110),
    ('mini_truck', 'goods', 'Mini Truck', 'ମିନି ଟ୍ରକ୍', 'Furniture, appliances & shop stock', 0, 750, 120),
    ('pickup_van', 'goods', 'Pickup Van', 'ପିକଅପ୍ ଭ୍ୟାନ୍', 'Household shifting & commercial loads', 0, 1500, 130),
    ('light_truck', 'goods', 'Light Truck', 'ହାଲୁକା ଟ୍ରକ୍', 'Medium commercial & construction loads', 0, 3500, 140),
    ('tractor_trolley', 'goods', 'Tractor & Trolley', 'ଟ୍ରାକ୍ଟର ଓ ଟ୍ରଲି', 'Agricultural produce & local bulk material', 0, 5000, 150),
    ('heavy_truck', 'goods', 'Heavy Truck', 'ଭାରୀ ଟ୍ରକ୍', 'Bulk commercial & inter-district cargo', 0, 10000, 160)
ON CONFLICT (slug) DO NOTHING;

GRANT SELECT, INSERT, UPDATE, DELETE ON
    transport_vehicle_categories,
    transport_drivers,
    transport_vehicles,
    transport_bookings,
    transport_policies,
    transport_safety_incidents
TO abashyaka_api;
