import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/local_listings_provider.dart';
import 'package:grepmind_mobile/core/screens/categories_screen.dart';
import 'package:grepmind_mobile/core/screens/explore_screen.dart';
import 'package:grepmind_mobile/core/screens/nearby_map_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';

class _QuietCategories extends CategoriesNotifier {
  @override
  Future<void> load() async {}
}

void main() {
  for (final mode in [ThemeMode.light, ThemeMode.dark]) {
    testWidgets(
      'Explore shows just the shared live directory and map in ${mode.name}',
      (tester) async {
        await tester.pumpWidget(
          ProviderScope(
            overrides: [
              categoriesProvider.overrideWith((ref) => _QuietCategories()),
              localListingsProvider.overrideWith((ref, area) async => []),
            ],
            child: Builder(
              builder: (context) => MaterialApp(
                theme: AppTheme.lightTheme(context),
                darkTheme: AppTheme.darkTheme(context),
                themeMode: mode,
                home: const ExploreScreen(),
              ),
            ),
          ),
        );
        await tester.pumpAndSettle();
        expect(find.byType(CategoryDirectory), findsOneWidget);
        expect(find.byType(TextField), findsOneWidget);
        expect(find.text('Chhatia, Jajpur'), findsOneWidget);
        final foodTile = find.byKey(const ValueKey('category_food'));
        final foodIcon = find.descendant(
          of: foodTile,
          matching: find.byIcon(Icons.lunch_dining_outlined),
        );
        expect(foodIcon, findsOneWidget);
        expect(
          tester.widget<Icon>(foodIcon).color,
          tester.element(foodIcon).abashyaka.accent,
        );
        expect(find.textContaining('Fresh Groceries'), findsNothing);
        await tester.tap(find.text('Map'));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 300));
        expect(find.byType(NearbyMapScreen), findsOneWidget);
        expect(find.byType(CategoryDirectory), findsNothing);
        await tester.tap(find.byTooltip('Filters'));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 350));
        final drawer = find.byType(Drawer);
        expect(drawer, findsOneWidget);
        expect(
          tester.widget<Drawer>(drawer).backgroundColor,
          tester.element(drawer).abashyaka.card,
        );
        await tester.tap(find.byTooltip('Close filters'));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 350));
        await tester.tap(find.text('Categories'));
        await tester.pumpAndSettle();
        expect(find.byType(CategoryDirectory), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );
  }
}
