import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/home_feed_provider.dart';
import 'package:grepmind_mobile/core/screens/home_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';

class _QuietCategoriesNotifier extends CategoriesNotifier {
  @override
  Future<void> load() async {}
}

Widget _buildHomeTestApp(HomeFeed feed, {ThemeMode mode = ThemeMode.light}) {
  return ProviderScope(
    overrides: [
      appLocationProvider.overrideWith((ref) => _KuanpalLocation()),
      homeFeedProvider('').overrideWith((ref) async => feed),
      homeFeedProvider('Cuttack').overrideWith((ref) async => feed),
      categoriesProvider.overrideWith((ref) => _QuietCategoriesNotifier()),
    ],
    child: Builder(
      builder: (context) => MaterialApp(
        theme: AppTheme.lightTheme(context),
        darkTheme: AppTheme.darkTheme(context),
        themeMode: mode,
        home: const HomeScreen(),
      ),
    ),
  );
}

void main() {
  setUpAll(() => apiClient.init());
  setUp(() => apiClient.dio.interceptors.clear());

  testWidgets('Home loads the default city without mounting Explore', (
    tester,
  ) async {
    apiClient.dio.interceptors.add(
      InterceptorsWrapper(
        onRequest: (request, handler) {
          expect(request.path, '/locations');
          handler.resolve(
            Response(
              requestOptions: request,
              statusCode: 200,
              data: {
                'data': [
                  {
                    'city': 'Cuttack',
                    'locality': 'Badambadi',
                    'latitude': 20.4625,
                    'longitude': 85.883,
                    'count': 0,
                  },
                ],
              },
            ),
          );
        },
      ),
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          appLocationProvider.overrideWith((ref) => _UnselectedLocation()),
          homeFeedProvider('').overrideWith((ref) async => const HomeFeed()),
          homeFeedProvider('Cuttack')
              .overrideWith((ref) async => const HomeFeed()),
          categoriesProvider.overrideWith((ref) => _QuietCategoriesNotifier()),
        ],
        child: const MaterialApp(home: HomeScreen()),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.textContaining('Cuttack'), findsWidgets);
    expect(find.text('Choose your city'), findsNothing);
  });

  testWidgets(
    'Home presents live empty states and keeps recent businesses off Home',
    (tester) async {
      await tester.pumpWidget(_buildHomeTestApp(const HomeFeed()));
      await tester.pumpAndSettle();

      expect(find.byKey(const ValueKey('home_category_all')), findsOneWidget);
      expect(find.text('Offers near you'), findsNothing);
      expect(find.text('No live offers right now'), findsNothing);
      expect(find.text('Newly approved businesses'), findsNothing);
      await tester.scrollUntilVisible(
        find.text('New near you'),
        240,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('New near you'), findsOneWidget);
      await tester.scrollUntilVisible(
        find.text('Open now'),
        240,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.scrollUntilVisible(
        find.text('Services near you'),
        150,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('Services near you'), findsOneWidget);
    },
  );

  testWidgets(
    'Home hides empty recommended/trending and dedupes sponsored vs recent',
    (tester) async {
      tester.view.physicalSize = const Size(1080, 2400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);

      HomeCatalogItem item(
        String id,
        String businessId, {
        bool sponsored = false,
      }) => HomeCatalogItem(
        id: id,
        type: 'business',
        businessId: businessId,
        businessName: 'Shop $businessId',
        city: 'Cuttack',
        categoryName: 'Shops',
        name: 'Shop $businessId',
        currency: 'INR',
        publishedAt: DateTime.utc(2026, 11, 4),
        sponsored: sponsored,
      );

      // Sponsored business was also recently viewed -> Sponsored rail hides.
      await tester.pumpWidget(
        _buildHomeTestApp(
          HomeFeed(
            sponsored: [item('s1', 'b1', sponsored: true)],
            recentlyViewed: [item('r1', 'b1')],
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Recommended for you'), findsNothing);
      expect(find.text('Trending nearby'), findsNothing);
      expect(find.text('Sponsored'), findsNothing);
      expect(find.text('Recently viewed'), findsOneWidget);
    },
  );

  testWidgets('Home renders Sponsored rail for a distinct business', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    HomeCatalogItem item(
      String id,
      String businessId, {
      bool sponsored = false,
    }) => HomeCatalogItem(
      id: id,
      type: 'business',
      businessId: businessId,
      businessName: 'Shop $businessId',
      city: 'Cuttack',
      categoryName: 'Shops',
      name: 'Shop $businessId',
      currency: 'INR',
      publishedAt: DateTime.utc(2026, 11, 4),
      sponsored: sponsored,
    );

    await tester.pumpWidget(
      _buildHomeTestApp(
        HomeFeed(
          sponsored: [item('s2', 'b2', sponsored: true)],
          recentlyViewed: [item('r1', 'b1')],
        ),
      ),
    );
    await tester.pumpAndSettle();

    for (var i = 0; i < 25 && find.text('Sponsored').evaluate().isEmpty; i++) {
      await tester.drag(find.byType(CustomScrollView), const Offset(0, -700));
      await tester.pump(const Duration(milliseconds: 400));
    }
    expect(find.text('Sponsored'), findsWidgets);
    expect(find.text('Shop b2'), findsWidgets);
  });

  testWidgets('Home renders an offer returned by the city feed', (
    tester,
  ) async {
    const offer = HomeOffer(
      id: 'offer-test-1',
      businessId: 'business-test-1',
      title: 'Offer title from API',
      businessName: 'Merchant name from API',
      city: 'Cuttack',
      discountPercent: 10,
    );
    await tester.pumpWidget(_buildHomeTestApp(const HomeFeed(offers: [offer])));
    await tester.pumpAndSettle();

    await tester.scrollUntilVisible(
      find.text('Offer title from API'),
      180,
      scrollable: find.byType(Scrollable).first,
    );
    expect(find.text('Offer title from API'), findsOneWidget);
    expect(find.text('Merchant name from API · Cuttack'), findsOneWidget);
    expect(find.text('10% OFF'), findsOneWidget);
  });

  testWidgets('Home renders a real catalog arrival returned by the feed', (
    tester,
  ) async {
    final item = HomeCatalogItem(
      id: 'catalog-item-1',
      type: 'product',
      businessId: 'business-item-1',
      businessName: 'Local market from API',
      city: 'Cuttack',
      categoryName: 'Grocery',
      name: 'Fresh rice from API',
      currency: 'INR',
      publishedAt: DateTime.utc(2026, 11, 4),
      price: 75,
    );
    final title = find.text('Fresh rice from API');
    for (final mode in [ThemeMode.light, ThemeMode.dark]) {
      await tester.pumpWidget(
        _buildHomeTestApp(HomeFeed(newArrivals: [item]), mode: mode),
      );
      await tester.pumpAndSettle();
      await tester.scrollUntilVisible(
        title,
        220,
        scrollable: find.byType(Scrollable).first,
      );
      final palette = mode == ThemeMode.dark
          ? AbashyakaPalette.dark
          : AbashyakaPalette.light;
      final card = tester
          .element(title)
          .findAncestorWidgetOfExactType<Material>();
      expect(card?.color, palette.card);
      expect(tester.widget<Text>(title).style?.color, palette.textPrimary);
      expect(find.textContaining('Local market from API'), findsOneWidget);
      expect(find.text('₹75'), findsOneWidget);
    }
  });

  for (final mode in [ThemeMode.light, ThemeMode.dark]) {
    testWidgets('Home displays selected category products in ${mode.name}', (
      tester,
    ) async {
      apiClient.dio.interceptors.add(
        InterceptorsWrapper(
          onRequest: (request, handler) {
            expect(request.path, '/grocery/products');
            expect(request.queryParameters['locality'], 'Kuanpal');
            handler.resolve(
              Response(
                requestOptions: request,
                data: {
                  'data': [
                    {
                      'product': {
                        'id': 'rice',
                        'business_id': 'grocery-store',
                        'name': 'Local rice',
                        'price': 120,
                        'is_published': true,
                      },
                      'business_name': 'Kuanpal Grocery',
                      'ordering_enabled': true,
                      'delivery_enabled': true,
                    },
                  ],
                  'meta': {
                    'has_more': false,
                    'next_offset': 1,
                    'categories': [],
                  },
                },
              ),
            );
          },
        ),
      );
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            appLocationProvider.overrideWith((ref) => _KuanpalLocation()),
            categoriesProvider.overrideWith(
              (ref) => _QuietCategoriesNotifier(),
            ),
            homeFeedProvider('Cuttack')
                .overrideWith((ref) async => const HomeFeed()),
          ],
          child: Builder(
            builder: (context) => MaterialApp(
              theme: AppTheme.lightTheme(context),
              darkTheme: AppTheme.darkTheme(context),
              themeMode: mode,
              home: const HomeScreen(),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      final groceryShortcut = find.byKey(
        const ValueKey('home_category_grocery'),
      );
      final groceryIcon = find.descendant(
        of: groceryShortcut,
        matching: find.byIcon(Icons.shopping_basket_outlined),
      );
      expect(groceryIcon, findsOneWidget);
      expect(
        tester.widget<Icon>(groceryIcon).color,
        tester.element(groceryIcon).abashyaka.accent,
      );
      final selectedIcon = find.descendant(
        of: find.byKey(const ValueKey('home_category_all')),
        matching: find.byIcon(Icons.auto_awesome_outlined),
      );
      expect(
        tester.widget<Icon>(selectedIcon).color,
        tester.element(selectedIcon).abashyaka.navActiveText,
      );
      await tester.tap(groceryShortcut);
      await tester.pumpAndSettle();
      expect(find.text('Local rice'), findsOneWidget);
      expect(find.text('Add'), findsOneWidget);
      expect(find.text('Doctors near you'), findsNothing);
      final screenContext = tester.element(
        find.byKey(const ValueKey('grocery_search')),
      );
      expect(screenContext.abashyaka.isDark, mode == ThemeMode.dark);
      await tester.pageBack();
      await tester.pumpAndSettle();
      expect(find.text('Doctors near you'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
}

class _KuanpalLocation extends LocationNotifier {
  _KuanpalLocation() {
    state = const AppLocation(
      cityName: 'Cuttack',
      localityName: 'Kuanpal',
      latitude: 20.525,
      longitude: 86.082,
      activeBusinessCount: 1,
    );
  }

  @override
  Future<void> loadDefaultLocation() async {}
}

class _UnselectedLocation extends LocationNotifier {
  _UnselectedLocation() {
    state = const AppLocation(cityName: '', latitude: 0, longitude: 0);
  }
}
