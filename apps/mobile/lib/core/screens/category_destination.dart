import 'package:flutter/material.dart';
import 'package:grepmind_mobile/core/data/category_listings_data.dart';
import 'package:grepmind_mobile/core/screens/doctor_directory_screen.dart';
import 'package:grepmind_mobile/core/screens/grocery_shopping_screen.dart';
import 'package:grepmind_mobile/core/screens/local_services_hub_screen.dart';
import 'package:grepmind_mobile/core/screens/local_transport_screen.dart';
import 'package:grepmind_mobile/core/screens/pharmacy_marketplace_screen.dart';
import 'package:grepmind_mobile/core/screens/search_results_screen.dart';

Widget categoryDestination(String slug, {String? label}) {
  final category = CategoryListingsData.canonicalSlug(slug);
  return localShoppingDestination(category) ??
      switch (category) {
        'doctors' => const DoctorDirectoryScreen(),
        'medicines' => const PharmacyMarketplaceScreen(),
        'cab_auto' => const LocalTransportScreen(),
        'services' => const LocalServicesHubScreen(),
        _ => SearchResultsScreen(
          initialCategory: category,
          categoryName: label,
          selectedLocalityOnly: true,
        ),
      };
}
