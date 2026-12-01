-- Keep legacy category rows and their existing business references.
INSERT INTO categories (slug, name, icon_name, description, sort_order)
VALUES
    ('food', 'Food & Dining', 'restaurant', 'Restaurants, local meals and snacks', 10),
    ('grocery', 'Grocery', 'shopping_basket', 'Grocery stores and kirana shops', 20),
    ('medicines', 'Medicines & Pharmacy', 'local_pharmacy', 'Pharmacies and health supplies', 30),
    ('doctors', 'Doctors & Clinics', 'medical_services', 'Doctors, clinics and consultations', 40),
    ('cab_auto', 'Cab & Auto', 'local_taxi', 'Local cab and auto-rickshaw operators', 50),
    ('services', 'Services', 'handyman', 'Home services and skilled trades', 60),
    ('electronics', 'Electronics & Mobile', 'devices', 'Electronics, phones and accessories', 70),
    ('shops', 'Shops & Retail', 'storefront', 'Neighbourhood stores and speciality shops', 80),
    ('fashion', 'Fashion & Apparel', 'checkroom', 'Clothing, footwear and accessories', 90),
    ('hotels_stays', 'Hotels & Stays', 'hotel', 'Hotels, guesthouses and homestays', 100),
    ('fitness_wellness', 'Fitness & Wellness', 'fitness_center', 'Gyms, yoga studios and wellness providers', 110),
    ('beauty_salon', 'Beauty & Salon', 'content_cut', 'Salons, parlours and grooming', 120),
    ('automobile', 'Automobile & Auto Care', 'directions_car', 'Vehicle repairs, tyres and care', 130),
    ('education', 'Education & Coaching', 'school', 'Tuition, schools and coaching centres', 140),
    ('home_furniture', 'Home & Furniture', 'chair', 'Furniture, decor and household goods', 150),
    ('events_catering', 'Events & Catering', 'celebration', 'Event planning, catering and rentals', 160),
    ('agriculture', 'Agriculture', 'agriculture', 'Seeds, tools and agricultural supplies', 170),
    ('construction', 'Construction & Hardware', 'construction', 'Construction supplies and contractors', 180)
ON CONFLICT (slug) DO NOTHING;
