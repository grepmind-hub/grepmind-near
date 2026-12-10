import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/data/category_listings_data.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/local_listings_provider.dart';
import 'package:grepmind_mobile/core/screens/category_destination.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/category_outline_icon.dart';
import 'package:grepmind_mobile/core/widgets/discovery_controls.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_background.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_painter.dart';
import 'package:grepmind_mobile/features/location/location_selection_sheet.dart';

class CategoriesScreen extends ConsumerStatefulWidget {
  const CategoriesScreen({super.key});

  @override
  ConsumerState<CategoriesScreen> createState() => _CategoriesScreenState();

  static IconData getCategoryIcon(String? slug) {
    switch (slug) {
      case 'food':
      case 'restaurant':
        return Icons.lunch_dining_rounded;
      case 'grocery':
        return Icons.shopping_basket_rounded;
      case 'medicines':
      case 'medical':
        return Icons.medication_rounded;
      case 'doctors':
        return Icons.medical_services_rounded;
      case 'cab_auto':
        return Icons.local_taxi_rounded;
      case 'services':
      case 'service':
      case 'plumber':
      case 'electrician':
      case 'carpenter':
      case 'cleaning':
        return Icons.build_circle_rounded;
      case 'electronics':
        return Icons.devices_rounded;
      case 'shops':
      case 'retail':
      case 'general':
      case 'tailor':
        return Icons.storefront_rounded;
      case 'fashion':
        return Icons.checkroom_rounded;
      case 'hotels_stays':
      case 'hotel':
        return Icons.hotel_rounded;
      case 'fitness_wellness':
      case 'sports_fitness':
        return Icons.fitness_center_rounded;
      case 'beauty_salon':
      case 'salon':
        return Icons.face_retouching_natural_rounded;
      case 'automobile':
      case 'automotive':
        return Icons.directions_car_filled_rounded;
      case 'education':
        return Icons.school_rounded;
      case 'home_furniture':
        return Icons.chair_rounded;
      case 'events_catering':
        return Icons.celebration_rounded;
      case 'agriculture':
        return Icons.agriculture_rounded;
      case 'construction':
      case 'hardware':
        return Icons.foundation_rounded;
      default:
        return Icons.category_rounded;
    }
  }

  static Color getCategoryBackgroundColor(String? slug) {
    switch (slug) {
      case 'food':
      case 'restaurant':
        return const Color(0xFFFEF3C7);
      case 'grocery':
        return const Color(0xFFE6F4EA);
      case 'medicines':
      case 'medical':
        return const Color(0xFFE0F2FE);
      case 'doctors':
        return const Color(0xFFCCFBF1);
      case 'cab_auto':
        return const Color(0xFFFEF9C3);
      case 'services':
      case 'service':
        return AbashyakaColors.tealTint;
      case 'electronics':
        return const Color(0xFFEEF2FF);
      case 'shops':
      case 'retail':
        return const Color(0xFFFCE7F3);
      case 'fashion':
        return const Color(0xFFFFE4E6);
      case 'hotels_stays':
      case 'hotel':
        return const Color(0xFFDCFCE7);
      case 'fitness_wellness':
      case 'sports_fitness':
        return const Color(0xFFFEF3C7);
      case 'beauty_salon':
      case 'salon':
        return const Color(0xFFFCE7F3);
      case 'automobile':
      case 'automotive':
        return const Color(0xFFE2E8F0);
      case 'education':
        return const Color(0xFFE0E7FF);
      case 'home_furniture':
        return const Color(0xFFFFEDD5);
      case 'events_catering':
        return const Color(0xFFFEF9C3);
      case 'agriculture':
        return const Color(0xFFDCFCE7);
      case 'construction':
      case 'hardware':
        return const Color(0xFFFFEDD5);
      default:
        return AbashyakaColors.iceAquaWhite;
    }
  }

  static Color getCategoryColor(String? slug) {
    switch (slug) {
      case 'food':
      case 'restaurant':
        return const Color(0xFFEA580C);
      case 'grocery':
        return const Color(0xFF16A34A);
      case 'medicines':
      case 'medical':
        return const Color(0xFF0284C7);
      case 'doctors':
        return AbashyakaColors.metallicTeal;
      case 'cab_auto':
        return AbashyakaColors.metallicGold;
      case 'services':
      case 'service':
        return AbashyakaColors.signatureTeal;
      case 'electronics':
        return const Color(0xFF4F46E5);
      case 'shops':
      case 'retail':
        return const Color(0xFFDB2777);
      case 'fashion':
        return const Color(0xFFE11D48);
      case 'hotels_stays':
      case 'hotel':
        return AbashyakaColors.signatureTeal;
      case 'fitness_wellness':
      case 'sports_fitness':
        return const Color(0xFFD97706);
      case 'beauty_salon':
      case 'salon':
        return const Color(0xFFDB2777);
      case 'automobile':
      case 'automotive':
        return AbashyakaColors.signatureTeal;
      case 'education':
        return const Color(0xFF2563EB);
      case 'home_furniture':
        return const Color(0xFFD97706);
      case 'events_catering':
        return AbashyakaColors.metallicGold;
      case 'agriculture':
        return const Color(0xFF15803D);
      case 'construction':
      case 'hardware':
        return const Color(0xFFB45309);
      default:
        return AbashyakaColors.metallicTeal;
    }
  }
}

class _CategoriesScreenState extends ConsumerState<CategoriesScreen> {
  final _search = TextEditingController();
  String _query = '';

  @override
  void dispose() {
    _search.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final location = ref.watch(appLocationProvider);
    return Scaffold(
      backgroundColor: context.abashyaka.canvas,
      appBar: AppBar(
        title: const Text('Categories'),
        foregroundColor: AbashyakaColors.pureWhite,
        flexibleSpace: const FluidWaveBackground(
          variant: FluidWaveVariant.compact,
        ),
      ),
      body: SafeArea(
        top: false,
        child: Column(
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: DiscoveryLocationButton(
                      label: location.displayName.isEmpty
                          ? 'Choose locality'
                          : location.displayName,
                      onPressed: () => LocationSelectionSheet.show(context),
                    ),
                  ),
                  DiscoverySearchField(
                    controller: _search,
                    hint: 'Find a category',
                    onChanged: (value) => setState(() => _query = value),
                  ),
                ],
              ),
            ),
            Expanded(child: CategoryDirectory(query: _query)),
          ],
        ),
      ),
    );
  }
}

/// The 18 categories remain available even when their live listings are empty.
class CategoryDirectory extends ConsumerWidget {
  const CategoryDirectory({
    super.key,
    this.query = '',
    this.grid = false,
    this.header,
  });

  final String query;
  final bool grid;

  /// Optional content rendered above the category list inside the same
  /// scroll view (Phase 8C.6 Explore rails). Null in other usages.
  final Widget? header;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final location = ref.watch(appLocationProvider);
    final provider = localListingsProvider((
      city: location.cityName,
      locality: location.localityName,
    ));
    final listings = ref.watch(provider);
    final filter = query.trim().toLowerCase();
    final categories = ref
        .watch(categoriesProvider)
        .items
        .where(
          (category) =>
              category.name.toLowerCase().contains(filter) ||
              category.slug.contains(filter) ||
              (category.description?.toLowerCase().contains(filter) ?? false),
        )
        .toList();
    final liveCounts = <String, int>{};
    for (final business in listings.valueOrNull ?? const <Business>[]) {
      final slug = CategoryListingsData.canonicalSlug(business.categorySlug);
      liveCounts.update(slug, (count) => count + 1, ifAbsent: () => 1);
    }
    Widget tile(Category category) => _tile(
      context,
      category,
      listings.hasValue ? liveCounts[category.slug] ?? 0 : null,
    );

    return RefreshIndicator(
      onRefresh: () async {
        ref.invalidate(provider);
        try {
          await ref.read(provider.future);
        } catch (_) {
          // The provider exposes the retry state below.
        }
      },
      child: ListView(
        key: const Key('categories_page_scroll'),
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: [
          ?header,
          if (listings.hasError)
            ListTile(
              title: const Text('Live listings could not be loaded.'),
              trailing: TextButton(
                onPressed: () => ref.invalidate(provider),
                child: const Text('Retry'),
              ),
            ),
          if (categories.isEmpty)
            const Padding(
              padding: EdgeInsets.all(20),
              child: Text('No categories match your search.'),
            ),
          if (grid)
            LayoutBuilder(
              builder: (context, constraints) {
                const gap = 8.0;
                final columns =
                    constraints.maxWidth >= 300 &&
                        MediaQuery.textScalerOf(context).scale(14) <= 20
                    ? 3
                    : 2;
                final width =
                    (constraints.maxWidth - (columns - 1) * gap) / columns;
                return Wrap(
                  spacing: gap,
                  runSpacing: gap,
                  children: [
                    for (final category in categories)
                      SizedBox(width: width, child: tile(category)),
                  ],
                );
              },
            )
          else
            for (final category in categories) tile(category),
        ],
      ),
    );
  }

  Widget _tile(BuildContext context, Category category, int? count) {
    final palette = context.abashyaka;
    final icon = SizedBox.square(
      dimension: grid ? 40 : 36,
      child: Center(
        child: Icon(
          categoryOutlineIcon(category.slug),
          size: grid ? 30 : 26,
          color: palette.accent,
        ),
      ),
    );
    final subtitle = switch (count) {
      null => null,
      0 => 'No listings yet',
      1 => '1 listing',
      _ => '$count listings',
    };
    void open() => Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) =>
            categoryDestination(category.slug, label: category.name),
      ),
    );
    return Card(
      margin: EdgeInsets.only(bottom: grid ? 0 : 8),
      color: palette.card,
      clipBehavior: Clip.antiAlias,
      child: grid
          ? InkWell(
              key: ValueKey('category_${category.slug}'),
              onTap: open,
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: 5,
                  vertical: 12,
                ),
                child: Column(
                  children: [
                    icon,
                    const SizedBox(height: 7),
                    Text(
                      category.name,
                      textAlign: TextAlign.center,
                      style: Theme.of(context).textTheme.labelLarge,
                    ),
                  ],
                ),
              ),
            )
          : ListTile(
              key: ValueKey('category_${category.slug}'),
              leading: icon,
              title: Text(category.name),
              subtitle: subtitle == null ? null : Text(subtitle),
              trailing: const Icon(Icons.chevron_right_rounded),
              onTap: open,
            ),
    );
  }
}
