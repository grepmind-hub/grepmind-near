import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/cart_provider.dart';
import 'package:grepmind_mobile/core/screens/local_listing_search_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';

class _Location extends LocationNotifier {
  _Location() {
    state = const AppLocation(
      cityName: 'Jajpur',
      localityName: 'Chhatia',
      latitude: 20.635,
      longitude: 86.054,
    );
  }

  void selectKuanpal() {
    state = const AppLocation(
      cityName: 'Cuttack',
      localityName: 'Kuanpal',
      latitude: 20.53,
      longitude: 86.08,
    );
  }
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

void main() {
  setUpAll(() => apiClient.init(baseUrl: 'https://listings.test/api/v1'));

  testWidgets('opens the exact product and refreshes after changing locality', (
    tester,
  ) async {
    final searches = <(String, String, String, String)>[];
    final location = _Location();
    final cart = CartNotifier(
      storage: _Storage(),
      validator: (_, _) async => {
        'data': {
          'items': [
            {
              'product_id': 'rice',
              'name': 'Basmati Rice',
              'quantity': 1,
              'unit_price_minor': 12000,
              'available': true,
            },
          ],
          'item_subtotal_minor': 12000,
          'minimum_order_minor': 0,
          'currency': 'INR',
          'minimum_met': true,
          'valid': true,
        },
      },
    );
    apiClient.dio.interceptors
      ..clear()
      ..add(
        InterceptorsWrapper(
          onRequest: (request, handler) {
            final city = request.queryParameters['city'] as String;
            final locality = request.queryParameters['locality'] as String;
            searches.add((
              request.path,
              request.queryParameters['q'] as String,
              city,
              locality,
            ));
            final matches = [
              if (locality == 'Chhatia')
                {
                  'id': 'rice',
                  'kind': 'product',
                  'name': 'Basmati Rice',
                  'business_id': 'shop',
                  'business_name': 'Local Market',
                  'ordering_enabled': true,
                  'product': {
                    'id': 'rice',
                    'business_id': 'shop',
                    'name': 'Basmati Rice',
                    'price': 120,
                    'is_published': true,
                    'stock_status': 'in_stock',
                  },
                },
            ];
            handler.resolve(
              Response(
                requestOptions: request,
                data: {
                  'data': matches,
                  'meta': {'has_more': false, 'next_offset': matches.length},
                },
              ),
            );
          },
        ),
      );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          appLocationProvider.overrideWith((_) => location),
          cartProvider.overrideWith((_) => cart),
          currentUserProvider.overrideWithValue(
            const AppUser(
              id: 'buyer',
              phoneE164: '+919876543210',
              status: 'active',
              preferredLanguage: 'en',
              roles: ['customer'],
            ),
          ),
        ],
        child: Builder(
          builder: (context) => MaterialApp(
            theme: AppTheme.lightTheme(context),
            home: const LocalListingSearchScreen(initialQuery: 'Basmati Rice'),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Chhatia, Jajpur'), findsOneWidget);
    await tester.tap(find.widgetWithText(ListTile, 'Basmati Rice'));
    await tester.pumpAndSettle();
    expect(find.text('₹120.00'), findsOneWidget);
    await tester.tap(find.text('Add'));
    await tester.pumpAndSettle();
    expect(find.text('View cart (1)'), findsOneWidget);
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.text('Search nearby'), findsOneWidget);
    location.selectKuanpal();
    await tester.pump(const Duration(milliseconds: 500));
    await tester.pumpAndSettle();
    expect(find.text('Kuanpal, Cuttack'), findsOneWidget);
    expect(searches, [
      ('/discovery/search', 'Basmati Rice', 'Jajpur', 'Chhatia'),
      ('/discovery/search', 'Basmati Rice', 'Cuttack', 'Kuanpal'),
    ]);
    expect(find.text('No matches in Kuanpal.'), findsOneWidget);
    expect(find.widgetWithText(ListTile, 'Basmati Rice'), findsNothing);
  });
}
