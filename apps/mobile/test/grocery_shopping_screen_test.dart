import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/cart_provider.dart';
import 'package:grepmind_mobile/core/providers/local_listings_provider.dart';
import 'package:grepmind_mobile/core/screens/categories_screen.dart';
import 'package:grepmind_mobile/core/screens/category_destination.dart';
import 'package:grepmind_mobile/core/screens/checkout_review_screen.dart';
import 'package:grepmind_mobile/core/screens/grocery_shopping_screen.dart';
import 'package:grepmind_mobile/core/screens/nearby_map_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/main.dart';

class _Locality extends LocationNotifier {
  _Locality() {
    state = const AppLocation(
      cityName: 'Cuttack',
      localityName: 'Kuanpal',
      latitude: 20.53,
      longitude: 86.08,
    );
  }
}

class _Chhatia extends LocationNotifier {
  _Chhatia() {
    state = const AppLocation(
      cityName: 'Jajpur',
      localityName: 'Chhatia',
      latitude: 20.635,
      longitude: 86.054,
    );
  }
}

class _QuietCategories extends CategoriesNotifier {
  @override
  Future<void> load() async {}
}

class _Storage implements CartStorage {
  String? value;
  @override
  Future<String?> read(String key) async => value;
  @override
  Future<void> write(String key, String value) async => this.value = value;
  @override
  Future<void> delete(String key) async => value = null;
}

Map<String, dynamic> _item(String id, String name, String shop) => {
  'product': {
    'id': id,
    'business_id': shop,
    'name': name,
    'price': 120,
    'unit_label': '1 kg',
    'is_published': true,
    'inventory_mode': 'finite',
    'available_quantity': 3,
  },
  'business_name': shop == 'shop-1' ? 'Local Market' : 'Other Shop',
  'delivery_enabled': false,
  'ordering_enabled': true,
};

void main() {
  setUpAll(() => apiClient.init(baseUrl: 'https://grocery.test/api/v1'));

  for (final mode in [ThemeMode.light, ThemeMode.dark]) {
    testWidgets(
      'Home and Explore Food show nine dishes and permit direct order review in ${mode.name}',
      (tester) async {
        tester.view.physicalSize = const Size(420, 960);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        final cart = CartNotifier(storage: _Storage());
        final dishes = [
          'Chicken Biryani',
          'Chicken Chowmein',
          'Chicken Curry',
          'Chicken Pakoda',
          'Dahibara Aloodum',
          'Kadai Paneer',
          'Mutton Curry',
          'Odia Veg Thali',
          'Paneer Chilli',
        ];
        var catalogRequests = 0;
        apiClient.dio.interceptors
          ..clear()
          ..add(
            InterceptorsWrapper(
              onRequest: (request, handler) {
                final Object data;
                if (request.path == '/food/products') {
                  catalogRequests++;
                  expect(request.queryParameters['city'], 'Jajpur');
                  expect(request.queryParameters['locality'], 'Chhatia');
                  data = {
                    'data': [
                      for (final (index, dish) in dishes.indexed)
                        _item('dish-$index', dish, 'chandan')
                          ..['business_name'] = 'Hotel Chandan',
                    ],
                    'meta': {
                      'has_more': false,
                      'next_offset': 9,
                      'categories': [],
                    },
                  };
                } else if (request.path ==
                    '/businesses/chandan/cart/validate') {
                  final items = request.data['items'] as List;
                  data = {
                    'data': {
                      'item_subtotal_minor': 12000,
                      'minimum_order_minor': 0,
                      'currency': 'INR',
                      'items': [
                        for (final item in items)
                          {
                            'product_id': item['product_id'],
                            'unit_price_minor': 12000,
                            'available': true,
                          },
                      ],
                    },
                  };
                } else if (request.path == '/businesses/chandan/orders/quote') {
                  expect(request.data['fulfillment_type'], 'takeaway');
                  data = {'data': <String, dynamic>{}};
                } else if (request.path == '/customer/addresses') {
                  data = {'data': []};
                } else {
                  handler.reject(DioException(requestOptions: request));
                  return;
                }
                handler.resolve(Response(requestOptions: request, data: data));
              },
            ),
          );
        await tester.pumpWidget(
          ProviderScope(
            overrides: [
              appLocationProvider.overrideWith((_) => _Chhatia()),
              categoriesProvider.overrideWith((_) => _QuietCategories()),
              localListingsProvider.overrideWith((_, _) async => []),
              currentUserProvider.overrideWithValue(
                const AppUser(
                  id: 'buyer',
                  phoneE164: '+919876543210',
                  status: 'active',
                  preferredLanguage: 'en',
                  roles: ['customer'],
                ),
              ),
              cartProvider.overrideWith((_) => cart),
            ],
            child: Builder(
              builder: (context) => MaterialApp(
                theme: AppTheme.lightTheme(context),
                darkTheme: AppTheme.darkTheme(context),
                themeMode: mode,
                home: const MainNavigator(activeRole: 'customer'),
              ),
            ),
          ),
        );
        await tester.pumpAndSettle();
        await tester.tap(find.byKey(const ValueKey('home_category_food')));
        await tester.pumpAndSettle();
        expect(find.byType(FoodShoppingScreen), findsOneWidget);

        final firstDish = find.text(dishes.first);
        await tester.tap(firstDish);
        await tester.pumpAndSettle();
        expect(find.text('Quantity'), findsOneWidget);
        await tester.tap(find.byTooltip('Close product details'));
        await tester.pumpAndSettle();
        final firstCard = find.ancestor(
          of: firstDish,
          matching: find.byType(Card),
        );
        expect(
          find.descendant(
            of: firstCard,
            matching: find.textContaining('Hotel Chandan'),
          ),
          findsOneWidget,
        );
        expect(
          find.descendant(of: firstCard, matching: find.text('₹120.00')),
          findsOneWidget,
        );
        await tester.tap(
          find.descendant(of: firstCard, matching: find.text('Add')),
        );
        await tester.pumpAndSettle();
        expect(find.text('View cart'), findsOneWidget);
        final foodList = find
            .descendant(
              of: find.byType(FoodShoppingScreen),
              matching: find.byType(Scrollable),
            )
            .last;
        for (final dish in dishes) {
          await tester.scrollUntilVisible(
            find.text(dish),
            180,
            scrollable: foodList,
          );
          expect(find.text(dish), findsOneWidget);
        }
        await tester.tap(find.text('View cart'));
        await tester.pumpAndSettle();
        expect(find.text(dishes.first), findsOneWidget);
        await tester.tap(find.text('Continue to order'));
        await tester.pumpAndSettle();
        expect(find.text('Review order'), findsOneWidget);
        final items = find.text('Your items');
        final itemsCard = find.ancestor(of: items, matching: find.byType(Card));
        expect(
          tester.widget<Card>(itemsCard).color,
          tester.element(items).abashyaka.card,
        );
        expect(
          tester
              .widget<CheckoutReviewScreen>(find.byType(CheckoutReviewScreen))
              .businessId,
          'chandan',
        );

        await tester.pageBack();
        await tester.pumpAndSettle();
        await tester.pageBack();
        await tester.pumpAndSettle();
        final navigation = find.byKey(
          const ValueKey('workspace_bottom_navigation'),
        );
        await tester.tap(
          find.descendant(of: navigation, matching: find.text('Explore')),
        );
        await tester.pumpAndSettle();
        await tester.tap(find.text('Map'));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 350));
        expect(find.byType(NearbyMapScreen), findsOneWidget);
        await tester.tap(
          find.descendant(of: navigation, matching: find.text('Home')),
        );
        await tester.pumpAndSettle();
        final more = find.byKey(const ValueKey('home_category_more'));
        await tester.ensureVisible(more);
        await tester.tap(more);
        await tester.pumpAndSettle();
        expect(find.byType(CategoryDirectory), findsOneWidget);
        expect(find.byType(CategoriesScreen), findsNothing);
        final food = find.byKey(const ValueKey('category_food'));
        await tester.tap(food);
        await tester.pumpAndSettle();
        expect(find.byType(FoodShoppingScreen), findsOneWidget);
        expect(find.text(dishes.first), findsOneWidget);
        expect(find.text('View cart'), findsOneWidget);
        expect(catalogRequests, 2);
      },
    );
  }

  testWidgets('Retail products add to the cart and review is pickup only', (
    tester,
  ) async {
    apiClient.dio.interceptors
      ..clear()
      ..add(
        InterceptorsWrapper(
          onRequest: (request, handler) {
            final Map<String, dynamic> response;
            switch (request.path) {
              case '/retail/products':
                expect(request.queryParameters['vertical'], 'electronics');
                expect(request.queryParameters['locality'], 'Chhatia');
                response = {
                  'data': [_item('cable', 'USB cable', 'shop-1')],
                  'meta': {
                    'next_offset': 1,
                    'has_more': false,
                    'categories': [],
                  },
                };
              case '/businesses/shop-1/cart/validate':
                response = {
                  'data': {
                    'item_subtotal_minor': 12000,
                    'minimum_order_minor': 0,
                    'pickup_only': true,
                    'items': [
                      {
                        'product_id': 'cable',
                        'available': true,
                        'unit_price_minor': 12000,
                      },
                    ],
                  },
                };
              case '/customer/addresses':
                response = {'data': []};
              case '/businesses/shop-1/orders/quote':
                expect(request.data['fulfillment_type'], 'takeaway');
                response = {
                  'data': {'grand_total_minor': 12000},
                };
              default:
                throw StateError('Unexpected request ${request.path}');
            }
            handler.resolve(Response(requestOptions: request, data: response));
          },
        ),
      );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          appLocationProvider.overrideWith((_) => _Chhatia()),
          currentUserProvider.overrideWithValue(
            const AppUser(
              id: 'buyer',
              phoneE164: '+919876543210',
              status: 'active',
              preferredLanguage: 'en',
              roles: ['customer'],
            ),
          ),
          cartProvider.overrideWith((_) => CartNotifier(storage: _Storage())),
        ],
        child: MaterialApp(home: categoryDestination('electronics')),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('USB cable'), findsOneWidget);
    await tester.tap(find.text('Add'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('View cart'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Continue to order'));
    await tester.pumpAndSettle();
    expect(find.text('Review order'), findsOneWidget);
    expect(find.text('Pickup from shop'), findsOneWidget);
    expect(find.text('Delivery'), findsNothing);
  });

  testWidgets('switches size, updates discount, and stores the exact pack', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(420, 960);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final rice = _item('rice', 'Basmati Rice', 'shop-1');
    (rice['product'] as Map<String, dynamic>)['packs'] = [
      for (final (id, size, price, regular) in [
        ('rice-1', '1 kg', 120, 150),
        ('rice-2', '2 kg', 225, 300),
      ])
        {
          'id': id,
          'business_id': 'shop-1',
          'name': 'Basmati Rice · $size',
          'unit_label': size,
          'price': price,
          'mrp': regular,
          'is_published': true,
          'stock_status': 'in_stock',
        },
    ];
    apiClient.dio.interceptors
      ..clear()
      ..add(
        InterceptorsWrapper(
          onRequest: (request, handler) {
            handler.resolve(
              Response(
                requestOptions: request,
                data: {
                  'data': [rice],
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
    final cart = CartNotifier(storage: _Storage());
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          appLocationProvider.overrideWith((_) => _Locality()),
          currentUserProvider.overrideWithValue(
            const AppUser(
              id: 'buyer',
              phoneE164: '+919876543210',
              status: 'active',
              preferredLanguage: 'en',
              roles: ['customer'],
            ),
          ),
          cartProvider.overrideWith((_) => cart),
        ],
        child: const MaterialApp(home: GroceryShoppingScreen()),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Basmati Rice'), findsOneWidget);
    await tester.tap(find.text('Choose size'));
    await tester.pumpAndSettle();
    expect(find.text('20% off'), findsOneWidget);
    await tester.tap(find.text('2 kg'));
    await tester.pumpAndSettle();
    expect(find.text('25% off'), findsOneWidget);
    await tester.tap(find.byTooltip('Increase quantity'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Add to cart · ₹450.00'));
    await tester.pumpAndSettle();
    expect(find.text('Subtotal ₹450.00'), findsOneWidget);
    final lines = ProviderScope.containerOf(
      tester.element(find.byType(GroceryShoppingScreen)),
    ).read(cartProvider).lines;
    expect(lines['rice-2']?.quantity, 2);
    expect(lines.containsKey('rice-1'), isFalse);
  });

  testWidgets(
    'shops from a paged product list and reuses the merchant cart and checkout',
    (tester) async {
      tester.view.physicalSize = const Size(420, 960);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final requests = <int>[];
      apiClient.dio.interceptors
        ..clear()
        ..add(
          InterceptorsWrapper(
            onRequest: (request, handler) {
              final Object data;
              if (request.path == '/grocery/products') {
                final offset = request.queryParameters['offset'] as int;
                requests.add(offset);
                expect(request.queryParameters['locality'], 'Kuanpal');
                data = {
                  'data': offset == 0
                      ? [
                          _item('rice', 'Local rice', 'shop-1'),
                          _item('oil', 'Local oil', 'shop-1'),
                        ]
                      : [_item('dal', 'Other dal', 'shop-2')],
                  'meta': {
                    'has_more': offset == 0,
                    'next_offset': offset == 0 ? 2 : 3,
                    'categories': ['rice & dal'],
                  },
                };
              } else if (request.path == '/customer/addresses') {
                data = {'data': []};
              } else {
                expect(request.path, '/businesses/shop-1/orders/quote');
                expect(request.data['fulfillment_type'], 'takeaway');
                data = {'data': <String, dynamic>{}};
              }
              handler.resolve(Response(requestOptions: request, data: data));
            },
          ),
        );

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            appLocationProvider.overrideWith((_) => _Locality()),
            currentUserProvider.overrideWithValue(
              const AppUser(
                id: 'buyer',
                phoneE164: '+919876543210',
                status: 'active',
                preferredLanguage: 'en',
                roles: ['customer'],
              ),
            ),
            cartProvider.overrideWith(
              (_) => CartNotifier(
                storage: _Storage(),
                validator: (shop, payload) async {
                  expect(shop, 'shop-1');
                  final items = (payload['items'] as List)
                      .cast<Map<String, dynamic>>();
                  return {
                    'data': {
                      'item_subtotal_minor': items.fold<int>(
                        0,
                        (sum, item) => sum + (item['quantity'] as int) * 12000,
                      ),
                      'minimum_order_minor': 0,
                      'currency': 'INR',
                      'items': items
                          .map(
                            (item) => {
                              'product_id': item['product_id'],
                              'unit_price_minor': 12000,
                              'available': true,
                            },
                          )
                          .toList(),
                    },
                  };
                },
              ),
            ),
          ],
          child: const MaterialApp(home: GroceryShoppingScreen()),
        ),
      );
      await tester.pumpAndSettle();
      final rice = find.text('Local rice');
      await tester.tap(rice);
      await tester.pumpAndSettle();
      final details = find.byType(BottomSheet);
      await tester.tap(
        find.descendant(
          of: details,
          matching: find.byTooltip('Increase quantity'),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Add to cart · ₹240.00'));
      await tester.pumpAndSettle();
      expect(find.text('Subtotal ₹240.00'), findsOneWidget);
      await tester.tap(find.byTooltip('Close product details'));
      await tester.pumpAndSettle();
      expect(find.text('2 items · ₹240.00'), findsOneWidget);

      final oil = find.ancestor(
        of: find.text('Local oil'),
        matching: find.byType(Card),
      );
      final addOil = find.descendant(of: oil, matching: find.text('Add'));
      await tester.ensureVisible(addOil);
      await tester.tap(addOil);
      await tester.pumpAndSettle();
      expect(find.text('3 items · ₹360.00'), findsOneWidget);

      await tester.tap(find.text('Load more'));
      await tester.pumpAndSettle();
      expect(requests, [0, 2]);
      expect(find.text('Other dal'), findsOneWidget);
      final dal = find.ancestor(
        of: find.text('Other dal'),
        matching: find.byType(Card),
      );
      final addDal = find.descendant(of: dal, matching: find.text('Add'));
      await tester.ensureVisible(addDal);
      await tester.tap(addDal);
      await tester.pumpAndSettle();
      expect(find.text('Switch shops?'), findsOneWidget);
      await tester.tap(find.text('Keep cart'));
      await tester.pumpAndSettle();
      expect(find.text('3 items · ₹360.00'), findsOneWidget);

      await tester.tap(find.text('View cart'));
      await tester.pumpAndSettle();
      expect(find.text('Your cart'), findsOneWidget);
      await tester.tap(find.text('Continue to order'));
      await tester.pumpAndSettle();
      final checkout = tester.widget<CheckoutReviewScreen>(
        find.byType(CheckoutReviewScreen),
      );
      expect(checkout.businessId, 'shop-1');
      expect(checkout.initialDelivery, isFalse);
    },
  );
}
