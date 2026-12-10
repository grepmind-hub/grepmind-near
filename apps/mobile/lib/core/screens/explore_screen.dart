import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/experience_strings.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/home_feed_provider.dart';
import 'package:grepmind_mobile/core/screens/business_detail_screen.dart';
import 'package:grepmind_mobile/core/screens/categories_screen.dart';
import 'package:grepmind_mobile/core/screens/doctor_profile_screen.dart';
import 'package:grepmind_mobile/core/screens/nearby_map_screen.dart';
import 'package:grepmind_mobile/core/screens/search_results_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/discovery_controls.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_background.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_painter.dart';
import 'package:grepmind_mobile/core/widgets/premium_network_image.dart';
import 'package:grepmind_mobile/core/widgets/skeleton_loader.dart';
import 'package:grepmind_mobile/features/location/location_selection_sheet.dart';

class ExploreScreen extends ConsumerStatefulWidget {
  const ExploreScreen({super.key});

  @override
  ConsumerState<ExploreScreen> createState() => _ExploreScreenState();
}

class _ExploreScreenState extends ConsumerState<ExploreScreen> {
  final _search = TextEditingController();
  String _query = '';
  bool _showMap = false;

  @override
  void dispose() {
    _search.dispose();
    super.dispose();
  }

  void _openSearch(String value) {
    FocusScope.of(context).unfocus();
    final query = value.trim();
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) =>
            SearchResultsScreen(initialQuery: query.isEmpty ? null : query),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final location = ref.watch(appLocationProvider);
    return Scaffold(
      backgroundColor: context.abashyaka.canvas,
      body: SafeArea(
        child: Column(
          children: [
            FluidWaveBackground(
              variant: FluidWaveVariant.compact,
              child: Padding(
                padding: const EdgeInsets.fromLTRB(16, 10, 16, 12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text(
                      'Explore',
                      style: Theme.of(context).textTheme.titleLarge?.copyWith(
                        color: AbashyakaColors.pureWhite,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: DiscoveryLocationButton(
                        label: location.displayName.isEmpty
                            ? 'Choose locality'
                            : location.displayName,
                        foregroundColor: AbashyakaColors.pureWhite,
                        onPressed: () => LocationSelectionSheet.show(context),
                      ),
                    ),
                    if (!_showMap)
                      DiscoverySearchField(
                        controller: _search,
                        hint: 'Find a category or search nearby',
                        onChanged: (value) => setState(() => _query = value),
                        onSubmitted: _openSearch,
                      ),
                  ],
                ),
              ),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 4),
              child: SegmentedButton<bool>(
                style: ButtonStyle(
                  foregroundColor: WidgetStateProperty.resolveWith(
                    (states) => states.contains(WidgetState.selected)
                        ? context.abashyaka.navActiveText
                        : context.abashyaka.textPrimary,
                  ),
                  backgroundColor: WidgetStateProperty.resolveWith(
                    (states) => states.contains(WidgetState.selected)
                        ? context.abashyaka.navActivePill
                        : context.abashyaka.card,
                  ),
                ),
                segments: const [
                  ButtonSegment(
                    value: false,
                    label: Text('Categories'),
                    icon: Icon(Icons.grid_view_rounded),
                  ),
                  ButtonSegment(
                    value: true,
                    label: Text('Map'),
                    icon: Icon(Icons.map_outlined),
                  ),
                ],
                selected: {_showMap},
                onSelectionChanged: (selected) {
                  FocusScope.of(context).unfocus();
                  setState(() => _showMap = selected.single);
                },
              ),
            ),
            Expanded(
              child: _showMap
                  ? const NearbyMapScreen(embedded: true)
                  : CategoryDirectory(
                      query: _query,
                      grid: true,
                      // Phase 8C.6: discovery rails above the category grid;
                      // hidden while a category search query is typed.
                      header: _query.trim().isEmpty
                          ? const _ExploreFeedHeader()
                          : null,
                    ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Phase 8C.6 Explore discovery rails (collections, trending, new
/// businesses, live offers) rendered above the category grid. Empty
/// sections are hidden entirely; loading uses palette-safe skeletons and
/// errors degrade to a compact retry without blocking the grid below.
class _ExploreFeedHeader extends ConsumerWidget {
  const _ExploreFeedHeader();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final palette = context.abashyaka;
    final locale = resolveExperienceLocale(ref);
    final city = ref.watch(
      appLocationProvider.select((value) => value.cityName),
    );
    if (city.isEmpty) return const SizedBox.shrink();
    final feed = ref.watch(exploreFeedProvider(city));
    return feed.when(
      loading: () => Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SkeletonLoader(
            width: 140,
            height: 18,
            radius: 6,
            baseColor: palette.border,
            highlightColor: palette.cardElevated,
          ),
          const SizedBox(height: 10),
          SizedBox(
            height: 150,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              itemCount: 3,
              separatorBuilder: (_, _) => const SizedBox(width: 10),
              itemBuilder: (_, _) => SkeletonLoader(
                width: 200,
                height: 150,
                radius: 16,
                baseColor: palette.border,
                highlightColor: palette.cardElevated,
              ),
            ),
          ),
          const SizedBox(height: 16),
        ],
      ),
      error: (_, _) => Padding(
        padding: const EdgeInsets.only(bottom: 16),
        child: Card(
          color: palette.card,
          child: ListTile(
            leading: Icon(Icons.wifi_off_rounded, color: palette.accent),
            title: Text(
              ExperienceStrings.t(locale, 'activity_load_failed'),
              style: TextStyle(color: palette.textPrimary),
            ),
            trailing: TextButton(
              onPressed: () => ref.invalidate(exploreFeedProvider(city)),
              child: Text(ExperienceStrings.t(locale, 'retry')),
            ),
          ),
        ),
      ),
      data: (value) {
        final sections = <Widget>[];
        if (value.collections.isNotEmpty) {
          sections.add(
            _ExploreSection(
              headingKey: const ValueKey('explore_section_collections'),
              title: ExperienceStrings.t(locale, 'explore_collections'),
              child: _collectionsRail(context, value.collections, locale),
            ),
          );
        }
        if (value.trending.isNotEmpty) {
          sections.add(
            _ExploreSection(
              headingKey: const ValueKey('explore_section_trending'),
              title: ExperienceStrings.t(locale, 'explore_trending'),
              child: _itemsRail(context, value.trending),
            ),
          );
        }
        if (value.newBusinesses.isNotEmpty) {
          sections.add(
            _ExploreSection(
              headingKey: const ValueKey('explore_section_new'),
              title: ExperienceStrings.t(locale, 'explore_new'),
              child: _itemsRail(context, value.newBusinesses),
            ),
          );
        }
        if (value.offers.isNotEmpty) {
          sections.add(
            _ExploreSection(
              headingKey: const ValueKey('explore_section_offers'),
              title: ExperienceStrings.t(locale, 'explore_offers'),
              child: _offersRail(context, value.offers),
            ),
          );
        }
        if (sections.isEmpty) return const SizedBox.shrink();
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: sections,
        );
      },
    );
  }

  void _openItem(BuildContext context, HomeCatalogItem item) {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => item.type == 'doctor'
            ? DoctorProfileScreen(doctorId: item.id)
            : BusinessDetailScreen(
                businessId: item.businessId,
                catalogProductId: item.type == 'product' ? item.id : null,
              ),
      ),
    );
  }

  Widget _collectionsRail(
    BuildContext context,
    List<ExploreCollection> collections,
    String locale,
  ) {
    final palette = context.abashyaka;
    return SizedBox(
      height: scaledRailHeight(context, 132),
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        itemCount: collections.length,
        separatorBuilder: (_, _) => const SizedBox(width: 10),
        itemBuilder: (context, index) {
          final collection = collections[index];
          return SizedBox(
            width: 220,
            child: Card(
              key: ValueKey('explore_collection_${collection.categorySlug}'),
              margin: EdgeInsets.zero,
              color: palette.accentSurface,
              child: InkWell(
                borderRadius: BorderRadius.circular(12),
                onTap: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => SearchResultsScreen(
                      initialCategory: collection.categorySlug,
                      categoryName: collection.title,
                    ),
                  ),
                ),
                child: Padding(
                  padding: const EdgeInsets.all(14),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        collection.title,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 15,
                          fontWeight: FontWeight.w800,
                          color: palette.textPrimary,
                        ),
                      ),
                      const SizedBox(height: 4),
                      Text(
                        collection.subtitle,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 12,
                          color: palette.textSecondary,
                        ),
                      ),
                      const Spacer(),
                      Text(
                        '${collection.itemCount} ${ExperienceStrings.t(locale, collection.itemCount == 1 ? 'place_word' : 'places_word')}',
                        style: TextStyle(
                          fontSize: 11.5,
                          fontWeight: FontWeight.w700,
                          color: palette.accent,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  Widget _itemsRail(BuildContext context, List<HomeCatalogItem> items) {
    final palette = context.abashyaka;
    return SizedBox(
      height: scaledRailHeight(context, 196),
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        itemCount: items.length,
        separatorBuilder: (_, _) => const SizedBox(width: 10),
        itemBuilder: (context, index) {
          final item = items[index];
          final imageUrl = item.imageUrl?.trim() ?? '';
          return SizedBox(
            width: 200,
            child: Card(
              margin: EdgeInsets.zero,
              color: palette.card,
              clipBehavior: Clip.antiAlias,
              child: InkWell(
                onTap: () => _openItem(context, item),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    SizedBox(
                      height: 108,
                      width: double.infinity,
                      child: imageUrl.isEmpty
                          ? ColoredBox(
                              color: palette.accentSurface,
                              child: Icon(
                                _itemIcon(item.type),
                                size: 36,
                                color: palette.accent,
                              ),
                            )
                          : PremiumNetworkImage(
                              imageUrl: apiClient.resolveMediaUrl(imageUrl),
                              errorWidget: ColoredBox(
                                color: palette.accentSurface,
                                child: Center(
                                  child: Icon(
                                    _itemIcon(item.type),
                                    size: 36,
                                    color: palette.accent,
                                  ),
                                ),
                              ),
                            ),
                    ),
                    Padding(
                      padding: const EdgeInsets.fromLTRB(10, 8, 10, 10),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            item.name,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              fontWeight: FontWeight.w700,
                              fontSize: 13,
                              color: palette.textPrimary,
                            ),
                          ),
                          const SizedBox(height: 2),
                          Text(
                            item.type == 'business'
                                ? item.categoryName
                                : item.businessName,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              fontSize: 11.5,
                              color: palette.textSecondary,
                            ),
                          ),
                          if (item.price != null) ...[
                            const SizedBox(height: 4),
                            Text(
                              '₹${item.price!.toStringAsFixed(0)}',
                              style: TextStyle(
                                fontSize: 12,
                                fontWeight: FontWeight.w800,
                                color: palette.accent,
                              ),
                            ),
                          ],
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  Widget _offersRail(BuildContext context, List<HomeOffer> offers) {
    final palette = context.abashyaka;
    return SizedBox(
      height: scaledRailHeight(context, 132),
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        itemCount: offers.length,
        separatorBuilder: (_, _) => const SizedBox(width: 10),
        itemBuilder: (context, index) {
          final offer = offers[index];
          return SizedBox(
            width: 240,
            child: Card(
              margin: EdgeInsets.zero,
              color: palette.card,
              child: InkWell(
                borderRadius: BorderRadius.circular(12),
                onTap: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => BusinessDetailScreen(
                      businessId: offer.businessId,
                      openOffers: true,
                    ),
                  ),
                ),
                child: Padding(
                  padding: const EdgeInsets.all(14),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      if (offer.discountPercent != null)
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 8,
                            vertical: 3,
                          ),
                          decoration: BoxDecoration(
                            color: palette.accent,
                            borderRadius: BorderRadius.circular(999),
                          ),
                          child: Text(
                            '${offer.discountPercent}% OFF',
                            style: TextStyle(
                              fontSize: 11,
                              fontWeight: FontWeight.w800,
                              color: palette.isDark
                                  ? palette.canvas
                                  : AbashyakaColors.pureWhite,
                            ),
                          ),
                        )
                      else
                        const SizedBox(height: 20),
                      const SizedBox(height: 8),
                      Text(
                        offer.title,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 14,
                          fontWeight: FontWeight.w800,
                          color: palette.textPrimary,
                        ),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        offer.businessName,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 12,
                          color: palette.textSecondary,
                        ),
                      ),
                      const Spacer(),
                      Text(
                        _offerEndsLabel(offer.endsAt),
                        style: TextStyle(
                          fontSize: 11.5,
                          fontWeight: FontWeight.w600,
                          color: palette.textMuted,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  IconData _itemIcon(String type) => switch (type) {
    'doctor' => Icons.medical_services_outlined,
    'product' => Icons.shopping_bag_outlined,
    'service' => Icons.handyman_outlined,
    _ => Icons.storefront_outlined,
  };

  String _offerEndsLabel(DateTime? endsAt) {
    if (endsAt == null) return 'Limited time offer';
    const months = [
      'Jan',
      'Feb',
      'Mar',
      'Apr',
      'May',
      'Jun',
      'Jul',
      'Aug',
      'Sep',
      'Oct',
      'Nov',
      'Dec',
    ];
    return 'Ends ${endsAt.day} ${months[endsAt.month - 1]}';
  }
}

class _ExploreSection extends StatelessWidget {
  const _ExploreSection({
    required this.headingKey,
    required this.title,
    required this.child,
  });

  final Key headingKey;
  final String title;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    return Padding(
      padding: const EdgeInsets.only(bottom: 18),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.only(bottom: 10),
            child: Text(
              title,
              key: headingKey,
              style: TextStyle(
                fontSize: 16,
                fontWeight: FontWeight.w800,
                color: palette.textPrimary,
              ),
            ),
          ),
          child,
        ],
      ),
    );
  }
}
