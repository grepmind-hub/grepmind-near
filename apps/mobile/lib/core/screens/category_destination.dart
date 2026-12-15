import 'package:flutter/material.dart';
import 'package:abashyaka_mobile/core/data/category_listings_data.dart';
import 'package:abashyaka_mobile/core/screens/doctor_directory_screen.dart';
import 'package:abashyaka_mobile/core/screens/grocery_shopping_screen.dart';
import 'package:abashyaka_mobile/core/screens/local_services_hub_screen.dart';
import 'package:abashyaka_mobile/core/screens/local_transport_screen.dart';
import 'package:abashyaka_mobile/core/screens/pharmacy_marketplace_screen.dart';
import 'package:abashyaka_mobile/core/screens/search_results_screen.dart';
import 'package:abashyaka_mobile/core/screens/vertical_category_hub_screen.dart';

Widget categoryDestination(String slug, {String? label}) {
  final category = CategoryListingsData.canonicalSlug(slug);
  return localShoppingDestination(category) ??
      switch (category) {
        'doctors' => const DoctorDirectoryScreen(),
        'medicines' => const PharmacyMarketplaceScreen(),
        'cab_auto' => const LocalTransportScreen(),
        'services' => const LocalServicesHubScreen(),
        'hotels_stays' ||
        'beauty_salon' ||
        'fitness_wellness' ||
        'education' ||
        'automobile' ||
        'events_catering' ||
        'agriculture' ||
        'construction' =>
          VerticalCategoryHubScreen(categorySlug: category, title: label),
        _ => SearchResultsScreen(
          initialCategory: category,
          categoryName: label,
          selectedLocalityOnly: true,
        ),
      };
}
