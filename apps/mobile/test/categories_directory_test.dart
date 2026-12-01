import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/local_listings_provider.dart';
import 'package:grepmind_mobile/core/screens/categories_screen.dart';

class _QuietCategories extends CategoriesNotifier {
  @override
  Future<void> load() async {}
}

void main() {
  setUpAll(() {
    apiClient.init(baseUrl: 'https://directory.test/api/v1');
    apiClient.dio.interceptors
      ..clear()
      ..add(
        InterceptorsWrapper(
          onRequest: (request, handler) {
            expect(request.path, '/retail/products');
            expect(request.queryParameters['vertical'], 'shops');
            expect(request.queryParameters['locality'], 'Chhatia');
            handler.resolve(
              Response(
                requestOptions: request,
                data: {
                  'data': [],
                  'meta': {
                    'next_offset': 0,
                    'has_more': false,
                    'categories': [],
                  },
                },
              ),
            );
          },
        ),
      );
  });
  testWidgets(
    'Directory uses one location and search with live category counts',
    (tester) async {
      const restaurant = Business(
        id: 'test-restaurant',
        name: 'API restaurant',
        categorySlug: 'restaurant',
        addressText: 'Chhatia',
        city: 'Jajpur',
        locality: 'Chhatia',
        status: 'approved',
        verificationStatus: 'verified',
      );
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            categoriesProvider.overrideWith((ref) => _QuietCategories()),
            localListingsProvider.overrideWith((ref, area) async {
              expect(area, (city: 'Jajpur', locality: 'Chhatia'));
              return [restaurant];
            }),
          ],
          child: const MaterialApp(home: CategoriesScreen()),
        ),
      );
      await tester.pumpAndSettle();
      expect(CategoriesNotifier.defaultCategories, hasLength(18));
      expect(find.text('Categories'), findsOneWidget);
      expect(find.text('Chhatia, Jajpur'), findsOneWidget);
      expect(find.byType(TextField), findsOneWidget);
      final food = find.byKey(const ValueKey('category_food'));
      expect(
        find.descendant(of: food, matching: find.text('1 listing')),
        findsOneWidget,
      );
      expect(find.textContaining('Explore Listings'), findsNothing);

      await tester.enterText(find.byType(TextField), 'mobile');
      await tester.pumpAndSettle();
      expect(find.text('Electronics & Mobile'), findsOneWidget);
      expect(find.byKey(const ValueKey('category_grocery')), findsNothing);
    },
  );

  testWidgets('A category with no live shops does not show showcase listings', (
    tester,
  ) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          categoriesProvider.overrideWith((ref) => _QuietCategories()),
          localListingsProvider.overrideWith((ref, area) async => []),
        ],
        child: const MaterialApp(home: CategoriesScreen()),
      ),
    );
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'shops');
    await tester.pumpAndSettle();
    final shops = find.byKey(const ValueKey('category_shops'));
    await tester.ensureVisible(shops);
    expect(
      find.descendant(of: shops, matching: find.text('No listings yet')),
      findsOneWidget,
    );
    await tester.tap(shops);
    await tester.pumpAndSettle();
    expect(find.text('No products match these filters.'), findsOneWidget);
    expect(find.text('Kuanpal Kitchen & Tandoor'), findsNothing);
  });
}
