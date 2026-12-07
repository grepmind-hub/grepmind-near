-- Migration 092: Phase 8A Doctors & Healthcare Foundation (Additive Only)
-- Preserves all existing commerce, payment, ledger, and non-healthcare service request behaviour.

BEGIN;

-- 1. Admin-managed Doctor Specialization Master
CREATE TABLE IF NOT EXISTS specializations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug TEXT NOT NULL UNIQUE,
    name_en TEXT NOT NULL,
    name_or TEXT NOT NULL DEFAULT '',
    icon_key TEXT NOT NULL DEFAULT 'medical_services',
    sort_order INTEGER NOT NULL DEFAULT 100,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS specializations_active_sort_idx
    ON specializations (is_active, sort_order ASC, name_en ASC);

INSERT INTO specializations (slug, name_en, name_or, icon_key, sort_order)
VALUES
    ('general_physician', 'General Physician', 'ସାଧାରଣ ଚିକିତ୍ସକ', 'stethoscope', 10),
    ('child_specialist', 'Child Specialist', 'ଶିଶୁ ରୋଗ ବିଶେଷଜ୍ଞ', 'child_care', 20),
    ('gynaecologist', 'Gynaecologist', 'ସ୍ତ୍ରୀ ଓ ପ୍ରସୂତି ରୋଗ ବିଶେଷଜ୍ଞ', 'pregnant_woman', 30),
    ('orthopaedic', 'Orthopaedic', 'ଅସ୍ଥି ରୋଗ ବିଶେଷଜ୍ଞ', 'orthopedics', 40),
    ('dermatologist', 'Dermatologist', 'ଚର୍ମ ରୋଗ ବିଶେଷଜ୍ଞ', 'face', 50),
    ('eye_specialist', 'Eye Specialist', 'ଚକ୍ଷୁ ରୋଗ ବିଶେଷଜ୍ଞ', 'visibility', 60),
    ('dentist', 'Dentist', 'ଦନ୍ତ ଚିକିତ୍ସକ', 'dentistry', 70),
    ('ent_specialist', 'ENT Specialist', 'କର୍ଣ୍ଣ ନାସା ଗଳା ବିଶେଷଜ୍ଞ', 'hearing', 80),
    ('cardiologist', 'Cardiologist', 'ହୃଦ୍ରୋଗ ବିଶେଷଜ୍ଞ', 'favorite', 90),
    ('neurologist', 'Neurologist', 'ସ୍ନାୟୁ ରୋଗ ବିଶେଷଜ୍ଞ', 'psychology', 100),
    ('diabetologist', 'Diabetologist', 'ମଧୁମେହ ବିଶେଷଜ୍ଞ', 'monitor_heart', 110),
    ('psychiatrist', 'Psychiatrist', 'ମାନସିକ ରୋଗ ବିଶେଷଜ୍ଞ', 'mindfulness', 120),
    ('physiotherapist', 'Physiotherapist', 'ଫିଜିଓଥେରାପିଷ୍ଟ', 'accessibility_new', 130),
    ('urologist', 'Urologist', 'ମୂତ୍ର ରୋଗ ବିଶେଷଜ୍ଞ', 'medical_services', 140),
    ('other_specialists', 'Other Specialists', 'ଅନ୍ୟାନ୍ୟ ବିଶେଷଜ୍ଞ', 'grid_view', 150)
ON CONFLICT (slug) DO NOTHING;

-- 2. Centralized Verified Doctor Registry
CREATE TABLE IF NOT EXISTS doctor_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID UNIQUE REFERENCES users(id) ON DELETE SET NULL,
    full_name TEXT NOT NULL,
    profile_photo_url TEXT,
    qualifications TEXT NOT NULL,
    primary_specialization_id UUID NOT NULL REFERENCES specializations(id),
    secondary_specializations JSONB NOT NULL DEFAULT '[]'::jsonb,
    registration_number TEXT NOT NULL,
    registration_authority TEXT NOT NULL,
    registration_year INTEGER CHECK (registration_year IS NULL OR registration_year BETWEEN 1950 AND 2100),
    normalized_reg_key TEXT GENERATED ALWAYS AS (
        upper(regexp_replace(registration_authority || '|' || registration_number, '[^[:alnum:]|]+', '', 'g'))
    ) STORED UNIQUE,
    verification_status TEXT NOT NULL DEFAULT 'pending_verification'
        CHECK (verification_status IN ('draft', 'pending_verification', 'verified', 'rejected', 'suspended')),
    verified_by UUID REFERENCES users(id),
    verified_at TIMESTAMPTZ,
    rejection_reason TEXT,
    experience_years INTEGER CHECK (experience_years IS NULL OR experience_years >= 0),
    languages_spoken TEXT[] NOT NULL DEFAULT ARRAY['English', 'Odia'],
    bio TEXT NOT NULL DEFAULT '',
    operational_status TEXT NOT NULL DEFAULT 'active'
        CHECK (operational_status IN ('active', 'unavailable', 'suspended')),
    is_public_approved BOOLEAN NOT NULL DEFAULT false,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (verified_by IS NULL OR user_id IS NULL OR verified_by <> user_id),
    CHECK (NOT is_public_approved OR verification_status = 'verified')
);

CREATE INDEX IF NOT EXISTS doctor_profiles_public_spec_idx
    ON doctor_profiles (is_public_approved, operational_status, primary_specialization_id);
CREATE INDEX IF NOT EXISTS doctor_profiles_verification_idx
    ON doctor_profiles (verification_status, created_at DESC);

-- 3. Private Doctor Credential Documents (Never exposed on public endpoints)
CREATE TABLE IF NOT EXISTS doctor_credentials (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doctor_id UUID NOT NULL REFERENCES doctor_profiles(id) ON DELETE CASCADE,
    document_type TEXT NOT NULL
        CHECK (document_type IN ('medical_registration', 'degree_certificate', 'identity_proof', 'practice_authorization')),
    storage_object_key TEXT NOT NULL,
    sha256_hash TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'verified', 'rejected')),
    reviewed_by UUID REFERENCES users(id),
    reviewed_at TIMESTAMPTZ,
    rejection_reason TEXT,
    uploaded_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS doctor_credentials_doctor_idx
    ON doctor_credentials (doctor_id, status, created_at DESC);

-- 4. Multi-Location & Pharmacy Visiting Doctor Associations
CREATE TABLE IF NOT EXISTS doctor_locations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doctor_id UUID NOT NULL REFERENCES doctor_profiles(id) ON DELETE CASCADE,
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    location_type TEXT NOT NULL
        CHECK (location_type IN ('pharmacy', 'clinic', 'hospital', 'polyclinic', 'health_camp')),
    association_status TEXT NOT NULL DEFAULT 'pending_doctor_consent'
        CHECK (association_status IN ('pending_doctor_consent', 'pending_location_consent', 'pending_admin_approval', 'approved', 'rejected', 'suspended', 'revoked')),
    initiated_by_user_id UUID NOT NULL REFERENCES users(id),
    doctor_authorized_at TIMESTAMPTZ,
    location_authorized_at TIMESTAMPTZ,
    admin_approved_by UUID REFERENCES users(id),
    admin_approved_at TIMESTAMPTZ,
    rejection_reason TEXT,
    consultation_fee_minor INTEGER NOT NULL DEFAULT 0 CHECK (consultation_fee_minor >= 0),
    display_notes TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (doctor_id, business_id)
);

CREATE INDEX IF NOT EXISTS doctor_locations_business_idx
    ON doctor_locations (business_id, association_status, is_active);
CREATE INDEX IF NOT EXISTS doctor_locations_doctor_idx
    ON doctor_locations (doctor_id, association_status, is_active);

-- 5. Multi-Location Recurring & Date-Specific Doctor Schedule Rules
CREATE TABLE IF NOT EXISTS doctor_schedule_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doctor_location_id UUID NOT NULL REFERENCES doctor_locations(id) ON DELETE CASCADE,
    recurrence_type TEXT NOT NULL
        CHECK (recurrence_type IN ('weekly', 'alternate_week', 'monthly', 'specific_date')),
    weekdays SMALLINT[] NOT NULL DEFAULT ARRAY[]::SMALLINT[],
    week_of_month SMALLINT[] NOT NULL DEFAULT ARRAY[]::SMALLINT[],
    specific_date DATE,
    anchor_date DATE,
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    break_start TIME,
    break_end TIME,
    slot_duration_mins INTEGER NOT NULL DEFAULT 15 CHECK (slot_duration_mins BETWEEN 5 AND 120),
    max_patients_per_session INTEGER NOT NULL DEFAULT 20 CHECK (max_patients_per_session BETWEEN 1 AND 200),
    booking_mode TEXT NOT NULL DEFAULT 'combined'
        CHECK (booking_mode IN ('appointment_only', 'walk_in_only', 'combined')),
    walk_in_quota INTEGER NOT NULL DEFAULT 0 CHECK (walk_in_quota >= 0),
    fee_override_minor INTEGER CHECK (fee_override_minor IS NULL OR fee_override_minor >= 0),
    valid_from DATE NOT NULL DEFAULT CURRENT_DATE,
    valid_until DATE,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (end_time > start_time),
    CHECK (
        (break_start IS NULL AND break_end IS NULL)
        OR (break_start IS NOT NULL AND break_end IS NOT NULL AND break_start >= start_time AND break_end <= end_time AND break_end > break_start)
    ),
    CHECK (valid_until IS NULL OR valid_until >= valid_from)
);

CREATE INDEX IF NOT EXISTS doctor_schedule_rules_loc_active_idx
    ON doctor_schedule_rules (doctor_location_id, is_active, valid_from);

-- 6. Doctor Schedule Exceptions (Holidays, Temporary Unavailability, Doctor Cancellations)
CREATE TABLE IF NOT EXISTS doctor_schedule_exceptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doctor_id UUID NOT NULL REFERENCES doctor_profiles(id) ON DELETE CASCADE,
    doctor_location_id UUID REFERENCES doctor_locations(id) ON DELETE CASCADE,
    local_date DATE NOT NULL,
    exception_type TEXT NOT NULL
        CHECK (exception_type IN ('holiday', 'doctor_unavailable', 'cancelled_session', 'custom_hours')),
    custom_start TIME,
    custom_end TIME,
    reason TEXT NOT NULL DEFAULT '',
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (
        (custom_start IS NULL AND custom_end IS NULL)
        OR (custom_start IS NOT NULL AND custom_end IS NOT NULL AND custom_end > custom_start)
    )
);

CREATE INDEX IF NOT EXISTS doctor_schedule_exceptions_lookup_idx
    ON doctor_schedule_exceptions (doctor_id, local_date);

-- 7. Health Camps Discovery
CREATE TABLE IF NOT EXISTS health_camps (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    organizer_business_id UUID REFERENCES businesses(id) ON DELETE SET NULL,
    locality TEXT NOT NULL,
    city TEXT NOT NULL,
    address_text TEXT NOT NULL,
    location GEOGRAPHY(Point, 4326),
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    specialties_summary TEXT NOT NULL DEFAULT '',
    is_free BOOLEAN NOT NULL DEFAULT true,
    status TEXT NOT NULL DEFAULT 'pending_approval'
        CHECK (status IN ('draft', 'pending_approval', 'approved', 'completed', 'cancelled')),
    created_by UUID REFERENCES users(id),
    approved_by UUID REFERENCES users(id),
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at)
);

CREATE INDEX IF NOT EXISTS health_camps_status_starts_idx
    ON health_camps (status, starts_at ASC);

-- 8. Additive Extensions to availability_slots & service_requests
ALTER TABLE availability_slots
    ADD COLUMN IF NOT EXISTS doctor_id UUID REFERENCES doctor_profiles(id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS doctor_location_id UUID REFERENCES doctor_locations(id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS schedule_rule_id UUID REFERENCES doctor_schedule_rules(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS booking_mode TEXT NOT NULL DEFAULT 'appointment_only'
        CHECK (booking_mode IN ('appointment_only', 'walk_in_only', 'combined'));

CREATE INDEX IF NOT EXISTS availability_slots_doctor_loc_idx
    ON availability_slots (doctor_location_id, starts_at)
    WHERE doctor_location_id IS NOT NULL;

ALTER TABLE service_requests
    ADD COLUMN IF NOT EXISTS doctor_id UUID REFERENCES doctor_profiles(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS doctor_location_id UUID REFERENCES doctor_locations(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS booking_channel TEXT NOT NULL DEFAULT 'appointment'
        CHECK (booking_channel IN ('appointment', 'walk_in')),
    ADD COLUMN IF NOT EXISTS queue_token_number INTEGER CHECK (queue_token_number IS NULL OR queue_token_number > 0),
    ADD COLUMN IF NOT EXISTS patient_name TEXT,
    ADD COLUMN IF NOT EXISTS patient_age_group TEXT,
    ADD COLUMN IF NOT EXISTS patient_gender TEXT,
    ADD COLUMN IF NOT EXISTS visit_reason TEXT,
    ADD COLUMN IF NOT EXISTS consultation_fee_minor INTEGER CHECK (consultation_fee_minor IS NULL OR consultation_fee_minor >= 0),
    ADD COLUMN IF NOT EXISTS reservation_expires_at TIMESTAMPTZ;

ALTER TABLE service_requests DROP CONSTRAINT IF EXISTS service_requests_status_check;
ALTER TABLE service_requests ADD CONSTRAINT service_requests_status_check
    CHECK (status IN (
        'requested', 'accepted', 'declined', 'rescheduled', 'cancelled',
        'checked_in', 'in_progress', 'completed', 'no_show', 'doctor_unavailable'
    ));

-- Prevent duplicate active appointment bookings by the same customer for the same slot
CREATE UNIQUE INDEX IF NOT EXISTS service_requests_unique_customer_slot_idx
    ON service_requests (customer_user_id, slot_id)
    WHERE slot_id IS NOT NULL
      AND status NOT IN ('declined', 'cancelled', 'no_show', 'doctor_unavailable');

CREATE INDEX IF NOT EXISTS service_requests_doctor_loc_idx
    ON service_requests (doctor_location_id, created_at DESC)
    WHERE doctor_location_id IS NOT NULL;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'abashyaka_api') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON
            specializations, doctor_profiles, doctor_credentials, doctor_locations,
            doctor_schedule_rules, doctor_schedule_exceptions, health_camps
        TO abashyaka_api;
    END IF;
END $$;

COMMIT;
