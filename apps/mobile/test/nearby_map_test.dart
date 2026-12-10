import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/screens/nearby_map_screen.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/utils/category_sample_image.dart';

class FixtureCategories extends CategoriesNotifier {
  @override
  Future<void> load() async {
    state = const CategoriesState(
      items: [
        Category(slug: 'electrician', name: 'Electrician'),
        Category(slug: 'hardware', name: 'Hardware'),
      ],
    );
  }
}

class CapturingBusinessesNotifier extends BusinessesNotifier {
  double? requestedLat;
  double? requestedLng;
  String? requestedCity;
  String? requestedCategorySlug;
  int? requestedRadiusM;

  @override
  Future<void> nearby({
    required double lat,
    required double lng,
    int radiusM = 5000,
    String? city,
    String? locality,
    String? categorySlug,
    bool reset = true,
  }) async {
    requestedLat = lat;
    requestedLng = lng;
    requestedCity = city;
    requestedCategorySlug = categorySlug;
    requestedRadiusM = radiusM;
    state = const BusinessesState(
      items: [
        Business(
          id: 'hardware-1',
          name: 'Cuttack Hardware',
          categorySlug: 'hardware',
          categoryName: 'Hardware',
          addressText: 'Badambadi, Cuttack',
          locality: 'Badambadi',
          city: 'Cuttack',
          status: 'approved',
          verificationStatus: 'verified',
          distanceM: 600,
          latitude: 20.466,
          longitude: 85.88,
        ),
        Business(
          id: 'grocery-1',
          name: 'Cuttack Grocery',
          categorySlug: 'grocery',
          categoryName: 'Grocery',
          addressText: 'Badambadi, Cuttack',
          locality: 'Badambadi',
          city: 'Cuttack',
          status: 'approved',
          verificationStatus: 'verified',
          distanceM: 900,
          latitude: 20.467,
          longitude: 85.881,
        ),
      ],
    );
  }
}

void main() {
  testWidgets(
    'embedded map corrects the legacy locality center and opens product merchants',
    (tester) async {
      final businesses = CapturingBusinessesNotifier();
      final location = LocationNotifier()
        ..setLocation(
          const AppLocation(
            cityName: 'Cuttack',
            localityName: 'Kuanpal',
            latitude: 20.6105,
            longitude: 86.0270,
          ),
        );
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            appLocationProvider.overrideWith((ref) => location),
            mapBusinessesProvider.overrideWith((ref) => businesses),
            categoriesProvider.overrideWith((ref) => FixtureCategories()),
          ],
          child: const MaterialApp(
            home: NearbyMapScreen(initialRadarView: true, embedded: true),
          ),
        ),
      );
      await tester.pump();
      expect(businesses.requestedLat, 20.5348);
      expect(businesses.requestedLng, 86.0827);
      expect(find.text('Nearby Map'), findsNothing);
      expect(
        find.byKey(const ValueKey('nearby_filters_button')),
        findsOneWidget,
      );
      expect(find.text('2 places · 5 km'), findsOneWidget);
      Future<void> openFilters() async {
        await tester.tap(find.byKey(const ValueKey('nearby_filters_button')));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 350));
      }

      Future<void> finishClose() async {
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 350));
      }

      final openNow = find.widgetWithText(SwitchListTile, 'Open now');
      await openFilters();
      final drawer = find.byType(Drawer);
      expect(drawer, findsOneWidget);
      expect(tester.getTopLeft(drawer).dx, closeTo(0, 1));
      expect(
        tester.getSize(drawer).width,
        lessThan(tester.view.physicalSize.width),
      );
      await tester.ensureVisible(openNow);
      await tester.tap(openNow);
      await tester.pump();
      await tester.tap(find.byTooltip('Close filters'));
      await finishClose();
      expect(find.text('2 places · 5 km'), findsOneWidget);

      await openFilters();
      await tester.ensureVisible(openNow);
      expect(tester.widget<SwitchListTile>(openNow).value, isFalse);
      await tester.tap(openNow);
      await tester.pump();
      await tester.tap(find.text('Apply filters'));
      await finishClose();
      expect(find.text('0 places · 5 km'), findsOneWidget);

      await openFilters();
      await tester.tap(find.text('Reset filters'));
      await finishClose();
      expect(find.text('2 places · 5 km'), findsOneWidget);
      await tester.tap(find.byKey(const ValueKey('nearby_list_view_toggle')));
      await tester.pump();
      expect(find.text('Cuttack Grocery'), findsOneWidget);
      expect(find.text('View products'), findsOneWidget);
      location.setLocation(
        const AppLocation(
          cityName: 'Cuttack',
          localityName: 'Tangi',
          latitude: 20.5800,
          longitude: 85.9800,
        ),
      );
      await tester.pump();
      expect(businesses.requestedLat, 20.5800);
      expect(businesses.requestedLng, 85.9800);
    },
  );

  testWidgets('initial nearby search uses the selected city center', (
    WidgetTester tester,
  ) async {
    final businesses = CapturingBusinessesNotifier();
    final location = LocationNotifier()
      ..setLocation(
        const AppLocation(
          cityName: 'Cuttack',
          latitude: 20.46575,
          longitude: 85.879,
        ),
      );
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.625;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          appLocationProvider.overrideWith((ref) => location),
          mapBusinessesProvider.overrideWith((ref) => businesses),
          categoriesProvider.overrideWith((ref) => FixtureCategories()),
        ],
        child: const MaterialApp(home: NearbyMapScreen(initialRadarView: true)),
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    expect(businesses.requestedCity, 'Cuttack');
    expect(businesses.requestedLat, 20.46575);
    expect(businesses.requestedLng, 85.879);
    expect(find.text('Cuttack · 5 km radius'), findsOneWidget);
    expect(businesses.requestedRadiusM, 5000);

    await tester.tap(find.byKey(const ValueKey('nearby_radius_selector')));
    await tester.pump(const Duration(milliseconds: 200));
    await tester.tap(find.text('10 km'));
    await tester.pump(const Duration(milliseconds: 200));
    expect(businesses.requestedRadiusM, 10000);

    await tester.tap(find.byKey(const ValueKey('map_category_hardware')));
    await tester.pump(const Duration(milliseconds: 100));
    expect(businesses.requestedCategorySlug, isNull);

    await tester.tap(find.byKey(const ValueKey('map_category_all')));
    await tester.pump(const Duration(milliseconds: 100));
    expect(businesses.requestedCategorySlug, isNull);
    await tester.tap(find.byKey(const ValueKey('nearby_list_view_toggle')));
    await tester.pump();
    expect(find.text('Cuttack Hardware'), findsOneWidget);
    expect(find.text('Cuttack Grocery'), findsOneWidget);
    expect(find.byType(CategorySampleImage), findsNWidgets(2));
  });

  testWidgets(
    'NearbyMapScreen renders top category chips, radar view, and actions',
    (WidgetTester tester) async {
      tester.view.physicalSize = const Size(1080, 2400);
      tester.view.devicePixelRatio = 2.625;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            categoriesProvider.overrideWith((ref) => FixtureCategories()),
          ],
          child: const MaterialApp(home: NearbyMapScreen()),
        ),
      );

      // Use bounded pumps since radar animation repeats continuously
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 500));

      // Verify title and location subtitle
      expect(find.text('Nearby Map'), findsOneWidget);
      expect(find.text(' (5 km radius)'), findsNothing);
      expect(find.textContaining('5 km radius'), findsOneWidget);

      // Verify top category chips
      expect(find.text('All'), findsOneWidget);
      expect(find.text('Electrician'), findsOneWidget);
      expect(find.text('Hardware'), findsOneWidget);

      // Tap Electrician chip
      await tester.tap(find.text('Electrician'));
      await tester.pump(const Duration(milliseconds: 300));

      // Toggle radar view button in AppBar
      final toggleButton = find.byTooltip('Show Radar View');
      if (toggleButton.evaluate().isNotEmpty) {
        await tester.tap(toggleButton);
        await tester.pump(const Duration(milliseconds: 300));
      }
    },
  );

  testWidgets('NearbyMapScreen filters between Shops and Services cleanly', (
    WidgetTester tester,
  ) async {
    final businesses = _TestMapFilterNotifier();
    final location = LocationNotifier()
      ..setLocation(
        const AppLocation(
          cityName: 'Cuttack',
          latitude: 20.46575,
          longitude: 85.879,
        ),
      );
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          appLocationProvider.overrideWith((ref) => location),
          mapBusinessesProvider.overrideWith((ref) => businesses),
          categoriesProvider.overrideWith((ref) => FixtureCategories()),
        ],
        child: const MaterialApp(home: NearbyMapScreen(initialRadarView: true)),
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    // Verify type filter pills are rendered
    expect(find.byKey(const ValueKey('nearby_filter_all')), findsOneWidget);
    expect(find.byKey(const ValueKey('nearby_filter_shops')), findsOneWidget);
    expect(
      find.byKey(const ValueKey('nearby_filter_services')),
      findsOneWidget,
    );
    expect(
      find.byKey(const ValueKey('nearby_filter_open_now')),
      findsOneWidget,
    );

    // Open list view
    await tester.tap(find.byKey(const ValueKey('nearby_list_view_toggle')));
    await tester.pump(const Duration(milliseconds: 100));

    // Initially both shop and service are listed
    expect(find.text('Maa Mangala Hardware'), findsOneWidget);
    expect(find.text('Bijay Electric Service'), findsOneWidget);
    expect(find.text('Book Service'), findsOneWidget);
    expect(find.text('View Store'), findsOneWidget);

    // Filter to Services only
    await tester.tap(find.byKey(const ValueKey('nearby_filter_services')));
    await tester.pump(const Duration(milliseconds: 100));

    expect(find.text('Bijay Electric Service'), findsOneWidget);
    expect(find.text('Maa Mangala Hardware'), findsNothing);

    // Filter to Shops only
    await tester.tap(find.byKey(const ValueKey('nearby_filter_shops')));
    await tester.pump(const Duration(milliseconds: 100));

    expect(find.text('Maa Mangala Hardware'), findsOneWidget);
    expect(find.text('Bijay Electric Service'), findsNothing);

    // Reset to All
    await tester.tap(find.byKey(const ValueKey('nearby_filter_all')));
    await tester.pump(const Duration(milliseconds: 100));

    expect(find.text('Maa Mangala Hardware'), findsOneWidget);
    expect(find.text('Bijay Electric Service'), findsOneWidget);
  });

  testWidgets('NearbyMapScreen Doctors layer chip shows honest empty state', (
    WidgetTester tester,
  ) async {
    final businesses = _TestMapFilterNotifier();
    final location = LocationNotifier()
      ..setLocation(
        const AppLocation(
          cityName: 'Cuttack',
          latitude: 20.46575,
          longitude: 85.879,
        ),
      );
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          appLocationProvider.overrideWith((ref) => location),
          mapBusinessesProvider.overrideWith((ref) => businesses),
          categoriesProvider.overrideWith((ref) => FixtureCategories()),
        ],
        child: const MaterialApp(home: NearbyMapScreen(initialRadarView: true)),
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    // Phase 8C.6: Doctors layer chip exists alongside the other types.
    expect(
      find.byKey(const ValueKey('nearby_filter_doctors')),
      findsOneWidget,
    );

    await tester.tap(find.byKey(const ValueKey('nearby_filter_doctors')));
    await tester.pump(const Duration(milliseconds: 300));

    // No doctors endpoint data in tests -> honest empty state, and the
    // business listings are replaced by the (empty) consultation layer.
    expect(
      find.text('No verified doctors found within 5 km.'),
      findsOneWidget,
    );
    expect(find.text('Maa Mangala Hardware'), findsNothing);

    // Back to All restores business listings (open the list to see them;
    // radar mode only surfaces the selected place).
    await tester.tap(find.byKey(const ValueKey('nearby_filter_all')));
    await tester.pump(const Duration(milliseconds: 100));
    await tester.tap(find.byKey(const ValueKey('nearby_list_view_toggle')));
    await tester.pump(const Duration(milliseconds: 100));
    expect(find.text('Maa Mangala Hardware'), findsOneWidget);
  });

  test('Business model correctly returns category nature and contextual action label', () {
    const cab = Business(
      id: 'c1',
      name: 'Maa Cabs',
      categorySlug: 'cab_auto',
      addressText: 'Chhatia, Jajpur',
      status: 'approved',
      verificationStatus: 'verified',
    );
    expect(cab.categoryNatureLabel, 'Transport');
    expect(cab.primaryActionLabel, 'Book Ride');

    const doc = Business(
      id: 'd1',
      name: 'Dr. Panda Clinic',
      categorySlug: 'doctors',
      addressText: 'Chhatia, Jajpur',
      status: 'approved',
      verificationStatus: 'verified',
    );
    expect(doc.categoryNatureLabel, 'Healthcare');
    expect(doc.primaryActionLabel, 'Book Appointment');

    const edu = Business(
      id: 'e1',
      name: 'Drona Coaching',
      categorySlug: 'education',
      addressText: 'Chhatia, Jajpur',
      status: 'approved',
      verificationStatus: 'verified',
    );
    expect(edu.categoryNatureLabel, 'Education');
    expect(edu.primaryActionLabel, 'Enquire Now');

    const srv = Business(
      id: 's1',
      name: 'Maa Plumber',
      categorySlug: 'services',
      addressText: 'Chhatia, Jajpur',
      status: 'approved',
      verificationStatus: 'verified',
    );
    expect(srv.categoryNatureLabel, 'Service');
    expect(srv.primaryActionLabel, 'Book Service');

    const food = Business(
      id: 'f1',
      name: 'Rasagola Hub',
      categorySlug: 'food',
      deliveryEnabled: true,
      addressText: 'Chhatia, Jajpur',
      status: 'approved',
      verificationStatus: 'verified',
    );
    expect(food.categoryNatureLabel, 'Dining');
    expect(food.primaryActionLabel, 'Order Food');

    const hotel = Business(
      id: 'h1',
      name: 'Puri Grand Resort',
      categorySlug: 'hotels_stays',
      addressText: 'Puri',
      status: 'approved',
      verificationStatus: 'verified',
    );
    expect(hotel.categoryNatureLabel, 'Hospitality');
    expect(hotel.primaryActionLabel, 'Book Stay');

    const salon = Business(
      id: 'b1',
      name: 'Glow Unisex Salon',
      categorySlug: 'beauty_salon',
      addressText: 'Chhatia, Jajpur',
      status: 'approved',
      verificationStatus: 'verified',
    );
    expect(salon.categoryNatureLabel, 'Salon');
    expect(salon.primaryActionLabel, 'Book Slot');

    const gym = Business(
      id: 'g1',
      name: 'Iron Fitness Gym',
      categorySlug: 'fitness_wellness',
      addressText: 'Chhatia, Jajpur',
      status: 'approved',
      verificationStatus: 'verified',
    );
    expect(gym.categoryNatureLabel, 'Fitness');
    expect(gym.primaryActionLabel, 'Join Now');
  });
}

class _TestMapFilterNotifier extends BusinessesNotifier {
  @override
  Future<void> nearby({
    required double lat,
    required double lng,
    int radiusM = 5000,
    String? city,
    String? locality,
    String? categorySlug,
    bool reset = true,
  }) async {
    state = const BusinessesState(
      items: [
        Business(
          id: 'shop-1',
          name: 'Maa Mangala Hardware',
          categorySlug: 'hardware',
          categoryName: 'Hardware Store',
          addressText: 'Badambadi, Cuttack',
          locality: 'Badambadi',
          city: 'Cuttack',
          status: 'approved',
          verificationStatus: 'verified',
          distanceM: 450,
          latitude: 20.466,
          longitude: 85.88,
          isOpenNow: true,
        ),
        Business(
          id: 'service-1',
          name: 'Bijay Electric Service',
          categorySlug: 'electrician',
          categoryName: 'Electrician',
          addressText: 'Nayapalli, Cuttack',
          locality: 'Nayapalli',
          city: 'Cuttack',
          status: 'approved',
          verificationStatus: 'verified',
          distanceM: 700,
          latitude: 20.467,
          longitude: 85.881,
          isOpenNow: true,
        ),
      ],
    );
  }
}
