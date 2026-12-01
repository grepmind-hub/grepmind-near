import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/screens/business_detail_screen.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';

class FixtureBusinessDetailNotifier extends BusinessDetailNotifier {
  final BusinessDetail fixtureBusiness;
  final List<Product> products;
  FixtureBusinessDetailNotifier(
    this.fixtureBusiness, {
    this.products = const [],
  });

  @override
  Future<void> load(String id) async {
    state = BusinessDetailState(
      detail: fixtureBusiness,
      isLoading: false,
      products: products,
      services: const [],
      offers: const [],
    );
  }
}

void main() {
  testWidgets('food without a dietary choice is not marked non-vegetarian', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.625;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    const restaurant = BusinessDetail(
      id: 'restaurant',
      name: 'QA Kitchen',
      categorySlug: 'restaurant',
      categoryName: 'Food & Dining',
      addressText: 'Chhatia',
      status: 'approved',
      verificationStatus: 'verified',
      deliveryEnabled: true,
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          businessDetailProvider.overrideWith(
            (_) => FixtureBusinessDetailNotifier(
              restaurant,
              products: const [
                Product(
                  id: 'unknown',
                  businessId: 'restaurant',
                  name: 'Daily special',
                  price: 100,
                ),
                Product(
                  id: 'veg',
                  businessId: 'restaurant',
                  name: 'Veg thali',
                  price: 120,
                  dietaryType: 'veg',
                ),
              ],
            ),
          ),
        ],
        child: const MaterialApp(
          home: BusinessDetailScreen(
            businessId: 'restaurant',
            openCatalog: true,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Daily special'), findsOneWidget);
    Finder badge(String label) => find.byWidgetPredicate(
      (widget) => widget is Semantics && widget.properties.label == label,
    );
    expect(badge('Vegetarian'), findsOneWidget);
    expect(badge('Non-vegetarian'), findsNothing);
  });

  testWidgets(
    'Screen 11: BusinessDetailScreen renders hero, nature badge, tabs, and interactive reviews',
    (WidgetTester tester) async {
      tester.view.physicalSize = const Size(1080, 2400);
      tester.view.devicePixelRatio = 2.625;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);

      const testBiz = BusinessDetail(
        id: 'biz-auto-1',
        name: 'Chhatia Auto-Rickshaw Stand Association',
        categorySlug: 'cab-auto',
        categoryName: 'Cab & Auto',
        addressText: 'Chhatia, Jajpur',
        locality: 'Chhatia',
        city: 'Jajpur',
        status: 'approved',
        verificationStatus: 'verified',
        distanceM: 200,
        rating: 4.8,
        reviewCount: 190,
        latitude: 20.6120,
        longitude: 86.0465,
      );

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            businessDetailProvider.overrideWith(
              (ref) => FixtureBusinessDetailNotifier(testBiz),
            ),
            favoritesProvider.overrideWith((ref) => FavoritesNotifier()),
          ],
          child: Builder(
            builder: (context) => MaterialApp(
              darkTheme: AppTheme.darkTheme(context),
              themeMode: ThemeMode.dark,
              home: const BusinessDetailScreen(businessId: 'biz-auto-1'),
            ),
          ),
        ),
      );

      await tester.pump();
      await tester.pump(const Duration(milliseconds: 200));

      // 1. Verify business header and nature badge
      expect(
        find.text('Chhatia Auto-Rickshaw Stand Association'),
        findsOneWidget,
      );
      expect(find.text('Verified'), findsOneWidget);
      expect(find.text('TRANSPORT'), findsOneWidget);
      expect(find.text('Transport'), findsOneWidget);

      // 2. Verify tabs (for Cab & Auto, tab 2 is 'Rides & Fares')
      expect(find.text('About'), findsOneWidget);
      expect(find.text('Rides & Fares'), findsOneWidget);
      expect(find.text('Offers'), findsOneWidget);
      expect(find.text('Reviews'), findsOneWidget);

      // Verify bottom bar has "Book Ride" instead of "Shop Now"
      expect(find.byKey(const ValueKey('book_ride_button')), findsOneWidget);
      expect(find.text('Book Ride'), findsOneWidget);

      // Tap "Book Ride" to verify the ride booking modal opens
      await tester.tap(find.byKey(const ValueKey('book_ride_button')));
      await tester.pumpAndSettle();
      expect(find.text('Book Ride · Cab & Auto'), findsOneWidget);
      expect(find.text('Call Stand / Driver Directly'), findsOneWidget);
      expect(find.text('Schedule Pickup / Request Cab'), findsOneWidget);

      // Close the ride modal by tapping the close icon
      await tester.tap(find.byIcon(Icons.close_rounded));
      await tester.pumpAndSettle();

      // 3. Switch to Reviews tab
      await tester.tap(find.text('Reviews'));
      await tester.pumpAndSettle();

      // Verify rating summary & "Give Review" button
      expect(find.text('4.8'), findsNWidgets(2));
      expect(find.byKey(const ValueKey('give_review_button')), findsOneWidget);
      expect(find.textContaining('Give Review'), findsOneWidget);
      final reviewLabel = tester.widget<Text>(
        find.text('Give Review · Write Your Feedback'),
      );
      expect(reviewLabel.style?.color, AbashyakaPalette.dark.accent);
      final ratingSummary = find.ancestor(
        of: find.text('190 verified reviews'),
        matching: find.byWidgetPredicate(
          (widget) =>
              widget is Container &&
              widget.decoration is BoxDecoration &&
              (widget.decoration! as BoxDecoration).color ==
                  AbashyakaPalette.dark.cardElevated,
        ),
      );
      expect(ratingSummary, findsWidgets);
      final emptyReviews = find.text('No reviews yet');
      await tester.scrollUntilVisible(
        emptyReviews,
        120,
        scrollable: find.byType(Scrollable).first,
      );
      expect(
        tester.widget<Text>(emptyReviews).style?.color,
        AbashyakaPalette.dark.textPrimary,
      );

      // 4. Tap "Give Review" to open modal
      final giveReviewBtn = find.byKey(const ValueKey('give_review_button'));
      await tester.ensureVisible(giveReviewBtn);
      await tester.pumpAndSettle();
      await tester.tap(giveReviewBtn);
      await tester.pumpAndSettle();

      expect(find.text('Write a Review'), findsOneWidget);
      expect(find.byKey(const ValueKey('review_star_5')), findsOneWidget);
      expect(
        find.byKey(const ValueKey('review_comment_input')),
        findsOneWidget,
      );
      final input = tester.widget<TextField>(
        find.byKey(const ValueKey('review_comment_input')),
      );
      expect(input.decoration?.fillColor, AbashyakaPalette.dark.cardElevated);

      // 5. Fill and submit review
      final commentField = find.byKey(const ValueKey('review_comment_input'));
      await tester.ensureVisible(commentField);
      await tester.enterText(
        commentField,
        'Super quick auto service, arrived in 5 mins near Chhatia temple!',
      );
      await tester.pumpAndSettle();

      final submitBtn = find.byKey(const ValueKey('submit_review_button'));
      await tester.ensureVisible(submitBtn);
      await tester.pumpAndSettle();
      await tester.tap(submitBtn);
      await tester.pumpAndSettle();

      // 6. Verify review appears in list
      final reviewFinder = find.text(
        'Super quick auto service, arrived in 5 mins near Chhatia temple!',
      );
      await tester.scrollUntilVisible(
        reviewFinder,
        150,
        scrollable: find.byType(Scrollable).first,
      );
      expect(reviewFinder, findsOneWidget);
      expect(find.text('Just now'), findsOneWidget);
    },
  );
}
