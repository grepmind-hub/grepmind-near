import 'package:flutter/material.dart';
import 'package:grepmind_mobile/core/data/category_listings_data.dart';

IconData categoryOutlineIcon(String slug) =>
    switch (CategoryListingsData.canonicalSlug(slug)) {
      'all' => Icons.auto_awesome_outlined,
      'food' => Icons.lunch_dining_outlined,
      'grocery' => Icons.shopping_basket_outlined,
      'shops' => Icons.storefront_outlined,
      'services' => Icons.handyman_outlined,
      'doctors' => Icons.medical_services_outlined,
      'medicines' => Icons.medication_outlined,
      'cab_auto' => Icons.local_taxi_outlined,
      'electronics' => Icons.devices_outlined,
      'fashion' => Icons.checkroom_outlined,
      'hotels_stays' => Icons.hotel_outlined,
      'fitness_wellness' => Icons.fitness_center_outlined,
      'beauty_salon' => Icons.face_retouching_natural_outlined,
      'automobile' => Icons.directions_car_outlined,
      'education' => Icons.school_outlined,
      'home_furniture' => Icons.chair_outlined,
      'events_catering' => Icons.celebration_outlined,
      'agriculture' => Icons.agriculture_outlined,
      'construction' => Icons.construction_outlined,
      'more' => Icons.grid_view_outlined,
      _ => Icons.category_outlined,
    };
