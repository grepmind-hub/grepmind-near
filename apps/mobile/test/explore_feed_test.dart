import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/home_feed_provider.dart';
import 'package:grepmind_mobile/core/providers/local_listings_provider.dart';
import 'package:grepmind_mobile/core/screens/explore_screen.dart';

class _QuietCategories extends CategoriesNotifier {
  @override
  Future<void> load() async {}
}

HomeCatalogItem _item(String name, String type) => HomeCatalogItem(
  id: 'id-$name',
  type: type,
  businessId: 'biz-$name',
  businessName: name,
  city: 'Cuttack',
  categoryName: 'Restaurant',
  name: name,
  currency: 'INR',
  publishedAt: DateTime(2026, 12, 1),
);

ProviderScope _scope(ExploreFeed feed) {
  final location = LocationNotifier()
    ..setLocation(
      const AppLocation(
        cityName: 'Cuttack',
        localityName: 'Badambadi',
        latitude: 20.466,
        longitude: 85.88,
      ),
    );
  return ProviderScope(
    overrides: [
      appLocationProvider.overrideWith((ref) => location),
      categoriesProvider.overrideWith((ref) => _QuietCategories()),
      localListingsProvider.overrideWith((ref, area) async => const []),
      exploreFeedProvider.overrideWith((ref, city) async {
        expect(city, 'Cuttack');
        return feed;
      }),
    ],
    child: const MaterialApp(home: ExploreScreen()),
  );
}

void main() {
  testWidgets('Explore shows collections, trending, new and offers rails', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      _scope(
        ExploreFeed(
          collections: [
            ExploreCollection(
              id: 'c1',
              title: 'Food & Dining',
              subtitle: 'Restaurants near you',
              categorySlug: 'food',
              itemCount: 3,
              items: [_item('Trending Cafe', 'business')],
            ),
          ],
          trending: [_item('Trending Cafe', 'business')],
          newBusinesses: [_item('Brand New Salon', 'business')],
          offers: [
            HomeOffer(
              id: 'o1',
              businessId: 'biz-1',
              title: 'Winter Sale',
              businessName: 'Offer Hub Store',
              city: 'Cuttack',
              discountPercent: 20,
              endsAt: DateTime(2026, 12, 25),
            ),
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(
      find.byKey(const ValueKey('explore_section_collections')),
      findsOneWidget,
    );
    // Collection card title (the category grid tile carries the same label).
    expect(find.text('Food & Dining'), findsWidgets);
    expect(find.text('3 places'), findsOneWidget);
    expect(
      find.byKey(const ValueKey('explore_section_trending')),
      findsOneWidget,
    );
    expect(find.text('Trending Cafe'), findsOneWidget);
    expect(
      find.byKey(const ValueKey('explore_section_new')),
      findsOneWidget,
    );
    expect(find.text('Brand New Salon'), findsOneWidget);
    expect(
      find.byKey(const ValueKey('explore_section_offers')),
      findsOneWidget,
    );
    expect(find.text('Winter Sale'), findsOneWidget);
    expect(find.text('20% OFF'), findsOneWidget);
    expect(find.text('Ends 25 Dec'), findsOneWidget);
    // Category grid still rendered below the rails.
    expect(find.byKey(const ValueKey('category_food')), findsOneWidget);
  });

  testWidgets('Explore hides empty rails and keeps the category grid', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(_scope(const ExploreFeed()));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('explore_section_collections')), findsNothing);
    expect(find.byKey(const ValueKey('explore_section_trending')), findsNothing);
    expect(find.byKey(const ValueKey('explore_section_new')), findsNothing);
    expect(find.byKey(const ValueKey('explore_section_offers')), findsNothing);
    expect(find.byKey(const ValueKey('category_food')), findsOneWidget);
  });
}
