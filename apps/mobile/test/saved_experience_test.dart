import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/home_feed_provider.dart';
import 'package:grepmind_mobile/core/providers/saved_items_provider.dart';
import 'package:grepmind_mobile/core/screens/saved_screen.dart';

class _PresetFavorites extends FavoritesNotifier {
  _PresetFavorites(this._items);
  final List<Business> _items;

  @override
  Future<void> load() async {
    state = FavoritesState(items: _items);
  }
}

class _PresetSavedExperience extends SavedExperienceNotifier {
  _PresetSavedExperience(this._state);
  final SavedExperienceState _state;

  @override
  Future<void> load({bool silent = false}) async {
    state = _state;
  }
}

const _favBiz = Business(
  id: 'biz-1',
  name: 'Saved Hardware Store',
  categorySlug: 'hardware',
  categoryName: 'Hardware',
  addressText: 'Badambadi, Cuttack',
  locality: 'Badambadi',
  city: 'Cuttack',
  status: 'approved',
  verificationStatus: 'verified',
);

HomeCatalogItem _item(
  String id,
  String type,
  String name, {
  double? price,
  double? priceMax,
}) => HomeCatalogItem(
  id: id,
  type: type,
  businessId: 'biz-1',
  businessName: 'Saved Hardware Store',
  city: 'Cuttack',
  categoryName: type == 'doctor' ? 'Cardiologist' : 'Hardware',
  name: name,
  currency: 'INR',
  publishedAt: DateTime(2026, 12, 1),
  price: price,
  priceMax: priceMax,
);

void main() {
  testWidgets('Saved shows recently viewed, typed saves and following', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final exp = SavedExperienceState(
      products: [_item('p1', 'product', 'Basmati Rice', price: 499)],
      services: [_item('s1', 'service', 'AC Service', price: 599, priceMax: 899)],
      doctors: [_item('d1', 'doctor', 'Dr Test')],
      follows: [_item('biz-1', 'business', 'Saved Hardware Store')],
      recentlyViewed: [_item('p1', 'product', 'Basmati Rice', price: 499)],
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          favoritesProvider.overrideWith((ref) => _PresetFavorites([_favBiz])),
          savedExperienceProvider.overrideWith(
            (ref) => _PresetSavedExperience(exp),
          ),
        ],
        child: const MaterialApp(home: SavedScreen()),
      ),
    );
    await tester.pumpAndSettle();

    // Business favorites still render through the existing card.
    expect(find.text('Saved Hardware Store'), findsWidgets);
    // Recently viewed rail + clear affordance.
    expect(find.text('Recently viewed'), findsOneWidget);
    expect(find.byKey(const ValueKey('saved_recently_viewed_rail')), findsOneWidget);
    expect(find.text('Clear'), findsOneWidget);
    // Typed saved sections.
    expect(find.text('Saved products'), findsOneWidget);
    expect(find.text('Basmati Rice'), findsWidgets);
    expect(find.textContaining('₹499'), findsWidgets);
    expect(find.text('Saved services'), findsOneWidget);
    expect(find.text('AC Service'), findsOneWidget);
    expect(find.textContaining('₹599–₹899'), findsOneWidget);
    expect(find.text('Saved doctors'), findsOneWidget);
    expect(find.text('Dr Test'), findsOneWidget);
    // Following rail.
    expect(find.text('Following'), findsOneWidget);
    expect(find.byKey(const ValueKey('saved_following_rail')), findsOneWidget);
  });

  testWidgets('Saved hides typed sections when empty', (tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          favoritesProvider.overrideWith((ref) => _PresetFavorites([_favBiz])),
          savedExperienceProvider.overrideWith(
            (ref) => _PresetSavedExperience(const SavedExperienceState()),
          ),
        ],
        child: const MaterialApp(home: SavedScreen()),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Saved Hardware Store'), findsWidgets);
    expect(find.text('Recently viewed'), findsNothing);
    expect(find.text('Saved products'), findsNothing);
    expect(find.text('Saved doctors'), findsNothing);
    expect(find.byKey(const ValueKey('saved_following_rail')), findsNothing);
  });
}
