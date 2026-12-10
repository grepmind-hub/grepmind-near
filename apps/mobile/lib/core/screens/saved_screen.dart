import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/l10n/experience_strings.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/home_feed_provider.dart';
import 'package:grepmind_mobile/core/providers/saved_items_provider.dart';
import 'package:grepmind_mobile/core/screens/business_detail_screen.dart';
import 'package:grepmind_mobile/core/screens/doctor_profile_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_background.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_painter.dart';
import 'package:grepmind_mobile/core/widgets/premium_network_image.dart';
import 'package:grepmind_mobile/core/widgets/skeleton_loader.dart';

/// Screen 16: Saved / Bookmarked Businesses.
///
/// Fully aligned with the 2026 Abashyaka Premium UI Design Standard:
/// - Metallic Teal Fluid Wave header art (assets/backgrounds/premium/home_background.webp)
/// - Premium Obsidian (#101820) headings and Graphite Charcoal (#374151) subtitles
/// - Admin-approved service places (Chhatia, Kuanpal, Jagatpur, Tangi, Chandikhol)
/// - Authentic category nature badges across all 18 categories
/// - Context-aware action buttons (Book Ride, Book Appointment, Book Service, View Store, etc.)
/// - Interactive favorite toggles with SnackBar undo and clear confirmation
/// - Suggested local gems in empty state for instant exploration and bookmarking
class SavedScreen extends ConsumerStatefulWidget {
  const SavedScreen({super.key});

  @override
  ConsumerState<SavedScreen> createState() => _SavedScreenState();
}

class _SavedScreenState extends ConsumerState<SavedScreen> {
  String _selectedFilter = 'all';
  String _locale = 'en';

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      ref.read(favoritesProvider.notifier).load();
      // Phase 8C.7: typed saves, follows, recently viewed.
      ref.read(savedExperienceProvider.notifier).load();
    });
  }

  @override
  Widget build(BuildContext context) {
    _locale = resolveExperienceLocale(ref);
    final state = ref.watch(favoritesProvider);
    final exp = ref.watch(savedExperienceProvider);
    final filteredItems = _filterItems(state.items);
    final typedCount =
        exp.products.length + exp.services.length + exp.doctors.length;
    final combinedEmpty =
        state.items.isEmpty &&
        typedCount == 0 &&
        exp.recentlyViewed.isEmpty &&
        exp.follows.isEmpty;

    final palette = context.abashyaka;
    return Scaffold(
      backgroundColor: palette.canvas,
      appBar: AppBar(
        elevation: 0,
        backgroundColor: palette.card,
        surfaceTintColor: Colors.transparent,
        flexibleSpace: const FluidWaveBackground(
          variant: FluidWaveVariant.compact,
        ),
        leading: Navigator.canPop(context)
            ? IconButton(
                icon: const Icon(
                  Icons.arrow_back_rounded,
                  color: AbashyakaColors.pureWhite,
                ),
                tooltip: 'Back',
                onPressed: () => Navigator.of(context).pop(),
              )
            : null,
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              'Saved Places',
              style: AbashyakaTypography.pageTitle(
                color: AbashyakaColors.pureWhite,
                fontSize: 18,
              ).copyWith(fontWeight: FontWeight.w800),
            ),
            const SizedBox(height: 2),
            Text(
              combinedEmpty
                  ? 'Chhatia, Kuanpal & nearby'
                  : '${state.items.length + typedCount} saved',
              style: AbashyakaTypography.supportingText(
                color: AbashyakaColors.pureWhite.withValues(alpha: 0.88),
                fontSize: 12,
              ),
            ),
          ],
        ),
        actions: [
          if (state.items.isNotEmpty)
            IconButton(
              icon: const Icon(
                Icons.delete_outline_rounded,
                color: AbashyakaColors.pureWhite,
              ),
              onPressed: _showClearDialog,
              tooltip: 'Clear all',
            ),
        ],
      ),
      body: (state.isLoading || exp.isLoading) && combinedEmpty
          ? ListView.separated(
              padding: const EdgeInsets.all(16),
              itemCount: 4,
              separatorBuilder: (_, _) => const SizedBox(height: 12),
              itemBuilder: (_, _) =>
                  const SkeletonLoader(height: 108, radius: AbashyakaRadius.md),
            )
          : RefreshIndicator(
              color: AbashyakaColors.metallicTeal,
              backgroundColor: context.abashyaka.card,
              onRefresh: () async {
                await ref.read(favoritesProvider.notifier).load();
                await ref.read(savedExperienceProvider.notifier).load();
              },
              child: state.error != null
                  ? _buildError(state.error!)
                  : combinedEmpty
                  ? _buildEmpty()
                  : _buildComposed(filteredItems, state.items.length, exp),
            ),
    );
  }

  List<Business> _filterItems(List<Business> items) {
    if (_selectedFilter == 'all') return items;
    return items.where((biz) {
      final slug = biz.categorySlug.toLowerCase();
      switch (_selectedFilter) {
        case 'shops':
          return slug == 'shops' ||
              slug == 'grocery' ||
              slug == 'medicines' ||
              slug == 'fashion' ||
              slug == 'electronics' ||
              slug == 'home_furniture';
        case 'services':
          return slug == 'services' ||
              slug == 'automobile' ||
              slug == 'construction' ||
              slug == 'home_painting_decor' ||
              biz.isServiceProvider;
        case 'transport':
          return slug == 'cab_auto' || slug == 'transport';
        case 'dining':
          return slug == 'food' || slug == 'hotels_stays';
        case 'care':
          return slug == 'doctors' ||
              slug == 'beauty_salon' ||
              slug == 'fitness_wellness';
        default:
          return true;
      }
    }).toList();
  }

  /// Phase 8C.7 composed saved view: recently viewed, saved businesses
  /// (existing filter + cards), typed saved products/services/doctors,
  /// and followed businesses. Sections render only when non-empty.
  Widget _buildComposed(
    List<Business> items,
    int totalSavedCount,
    SavedExperienceState exp,
  ) {
    final palette = context.abashyaka;
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
      children: [
        if (exp.recentlyViewed.isNotEmpty) ...[
          Row(
            children: [
              Expanded(
                child: Text(
                  ExperienceStrings.t(_locale, 'recently_viewed'),
                  style: TextStyle(
                    fontSize: 16,
                    fontWeight: FontWeight.w800,
                    color: palette.textPrimary,
                  ),
                ),
              ),
              TextButton(
                onPressed: _confirmClearHistory,
                child: Text(ExperienceStrings.t(_locale, 'clear')),
              ),
            ],
          ),
          const SizedBox(height: 4),
          SizedBox(
            height: scaledRailHeight(context, 158),
            child: ListView.separated(
              key: const ValueKey('saved_recently_viewed_rail'),
              scrollDirection: Axis.horizontal,
              itemCount: exp.recentlyViewed.length,
              separatorBuilder: (_, _) => const SizedBox(width: 10),
              itemBuilder: (context, index) =>
                  _recentlyViewedCard(exp.recentlyViewed[index]),
            ),
          ),
          const SizedBox(height: 18),
        ],
        _buildFilterBar(totalSavedCount),
        const SizedBox(height: 8),
        if (items.isEmpty && totalSavedCount > 0)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 24),
            child: Column(
              children: [
                Icon(
                  Icons.filter_list_off_rounded,
                  size: 36,
                  color: palette.textMuted,
                ),
                const SizedBox(height: 10),
                Text(
                  'No saved places in this category',
                  style: TextStyle(
                    fontSize: 15,
                    fontWeight: FontWeight.w700,
                    color: palette.textPrimary,
                  ),
                ),
                TextButton(
                  onPressed: () => setState(() => _selectedFilter = 'all'),
                  child: const Text('Show all saved places'),
                ),
              ],
            ),
          )
        else
          for (var i = 0; i < items.length; i++) ...[
            if (i > 0) const SizedBox(height: 12),
            _SavedBusinessCard(
              business: items[i],
              onTap: () => Navigator.of(context).push(
                MaterialPageRoute(
                  builder: (_) => BusinessDetailScreen(businessId: items[i].id),
                ),
              ),
              onFavoriteToggle: () => _removeSavedBusiness(items[i]),
            ),
          ],
        if (exp.products.isNotEmpty) ...[
          const SizedBox(height: 22),
          _sectionHeading(ExperienceStrings.t(_locale, 'saved_products')),
          for (var i = 0; i < exp.products.length; i++) ...[
            if (i > 0) const SizedBox(height: 10),
            _typedSavedCard(
              exp.products[i],
              subtitle: exp.products[i].businessName,
              priceText: exp.products[i].price != null
                  ? '₹${exp.products[i].price!.toStringAsFixed(0)}'
                  : null,
              onTap: () => _openTypedItem(exp.products[i]),
              onRemove: () => _toggleTypedSave(exp.products[i]),
            ),
          ],
        ],
        if (exp.services.isNotEmpty) ...[
          const SizedBox(height: 22),
          _sectionHeading(ExperienceStrings.t(_locale, 'saved_services')),
          for (var i = 0; i < exp.services.length; i++) ...[
            if (i > 0) const SizedBox(height: 10),
            _typedSavedCard(
              exp.services[i],
              subtitle: exp.services[i].businessName,
              priceText: _servicePriceText(exp.services[i]),
              onTap: () => _openTypedItem(exp.services[i]),
              onRemove: () => _toggleTypedSave(exp.services[i]),
            ),
          ],
        ],
        if (exp.doctors.isNotEmpty) ...[
          const SizedBox(height: 22),
          _sectionHeading(ExperienceStrings.t(_locale, 'saved_doctors')),
          for (var i = 0; i < exp.doctors.length; i++) ...[
            if (i > 0) const SizedBox(height: 10),
            _typedSavedCard(
              exp.doctors[i],
              subtitle: exp.doctors[i].categoryName,
              priceText: null,
              onTap: () => _openTypedItem(exp.doctors[i]),
              onRemove: () => _toggleTypedSave(exp.doctors[i]),
            ),
          ],
        ],
        if (exp.follows.isNotEmpty) ...[
          const SizedBox(height: 22),
          _sectionHeading(ExperienceStrings.t(_locale, 'following')),
          SizedBox(
            height: scaledRailHeight(context, 104),
            child: ListView.separated(
              key: const ValueKey('saved_following_rail'),
              scrollDirection: Axis.horizontal,
              itemCount: exp.follows.length,
              separatorBuilder: (_, _) => const SizedBox(width: 10),
              itemBuilder: (context, index) =>
                  _followingCard(exp.follows[index]),
            ),
          ),
        ],
      ],
    );
  }

  Widget _sectionHeading(String title) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Text(
        title,
        style: TextStyle(
          fontSize: 16,
          fontWeight: FontWeight.w800,
          color: context.abashyaka.textPrimary,
        ),
      ),
    );
  }

  void _openTypedItem(HomeCatalogItem item) {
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

  String? _servicePriceText(HomeCatalogItem item) {
    if (item.price == null) return null;
    final min = '₹${item.price!.toStringAsFixed(0)}';
    if (item.priceMax != null && item.priceMax != item.price) {
      return '$min–₹${item.priceMax!.toStringAsFixed(0)}';
    }
    return min;
  }

  Future<void> _toggleTypedSave(HomeCatalogItem item) async {
    final result = await ref
        .read(savedExperienceProvider.notifier)
        .toggleSave(item.type, item.id);
    if (!mounted) return;
    if (result == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(ExperienceStrings.t(_locale, 'could_not_update_saved')),
        ),
      );
    }
  }

  Widget _recentlyViewedCard(HomeCatalogItem item) {
    final palette = context.abashyaka;
    final imageUrl = item.imageUrl?.trim() ?? '';
    return SizedBox(
      width: 150,
      child: Card(
        margin: EdgeInsets.zero,
        color: palette.card,
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: () => _openTypedItem(item),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Stack(
                children: [
                  SizedBox(
                    height: 84,
                    width: double.infinity,
                    child: imageUrl.isEmpty
                        ? ColoredBox(
                            color: palette.accentSurface,
                            child: Icon(
                              _typedFallbackIcon(item.type),
                              size: 30,
                              color: palette.accent,
                            ),
                          )
                        : PremiumNetworkImage(
                            imageUrl: apiClient.resolveMediaUrl(imageUrl),
                            errorWidget: ColoredBox(
                              color: palette.accentSurface,
                              child: Center(
                                child: Icon(
                                  _typedFallbackIcon(item.type),
                                  size: 30,
                                  color: palette.accent,
                                ),
                              ),
                            ),
                          ),
                  ),
                  Positioned(
                    top: 2,
                    right: 2,
                    child: IconButton(
                      tooltip: ExperienceStrings.t(
                        _locale,
                        'remove_from_history',
                      ),
                      iconSize: 18,
                      padding: EdgeInsets.zero,
                      constraints: const BoxConstraints(
                        minWidth: 32,
                        minHeight: 32,
                      ),
                      icon: Icon(
                        Icons.close_rounded,
                        color: palette.textSecondary,
                      ),
                      onPressed: () => ref
                          .read(savedExperienceProvider.notifier)
                          .removeRecentlyViewed(item.type, item.id),
                    ),
                  ),
                ],
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(8, 6, 8, 8),
                child: Text(
                  item.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                    color: palette.textPrimary,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _typedSavedCard(
    HomeCatalogItem item, {
    required String subtitle,
    required String? priceText,
    required VoidCallback onTap,
    required VoidCallback onRemove,
  }) {
    final palette = context.abashyaka;
    final imageUrl = item.imageUrl?.trim() ?? '';
    return Card(
      margin: EdgeInsets.zero,
      color: palette.card,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
        side: BorderSide(color: palette.border),
      ),
      child: ListTile(
        onTap: onTap,
        leading: ClipRRect(
          borderRadius: BorderRadius.circular(10),
          child: SizedBox(
            width: 52,
            height: 52,
            child: imageUrl.isEmpty
                ? ColoredBox(
                    color: palette.accentSurface,
                    child: Icon(
                      _typedFallbackIcon(item.type),
                      color: palette.accent,
                    ),
                  )
                : PremiumNetworkImage(
                    imageUrl: apiClient.resolveMediaUrl(imageUrl),
                    errorWidget: ColoredBox(
                      color: palette.accentSurface,
                      child: Center(
                        child: Icon(
                          _typedFallbackIcon(item.type),
                          color: palette.accent,
                        ),
                      ),
                    ),
                  ),
          ),
        ),
        title: Text(
          item.name,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            fontWeight: FontWeight.w700,
            color: palette.textPrimary,
          ),
        ),
        subtitle: Text(
          [if (subtitle.isNotEmpty) subtitle, ?priceText].join(' · '),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(fontSize: 12, color: palette.textSecondary),
        ),
        trailing: IconButton(
          tooltip: ExperienceStrings.t(_locale, 'remove_from_saved'),
          icon: Icon(Icons.bookmark_rounded, color: palette.accent),
          onPressed: onRemove,
        ),
      ),
    );
  }

  Widget _followingCard(HomeCatalogItem item) {
    final palette = context.abashyaka;
    return SizedBox(
      width: 170,
      child: Card(
        margin: EdgeInsets.zero,
        color: palette.card,
        child: InkWell(
          onTap: () => _openTypedItem(item),
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  item.name,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontWeight: FontWeight.w700,
                    fontSize: 13,
                    color: palette.textPrimary,
                  ),
                ),
                const Spacer(),
                TextButton(
                  onPressed: () => ref
                      .read(savedExperienceProvider.notifier)
                      .toggleFollow(
                        item.businessId.isEmpty ? item.id : item.businessId,
                      ),
                  style: TextButton.styleFrom(
                    padding: EdgeInsets.zero,
                    minimumSize: const Size(0, 32),
                    tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                  ),
                  child: Text(
                    ExperienceStrings.t(_locale, 'following_unfollow'),
                    style: TextStyle(
                      fontSize: 11.5,
                      fontWeight: FontWeight.w700,
                      color: palette.accent,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  IconData _typedFallbackIcon(String type) => switch (type) {
    'doctor' => Icons.medical_services_outlined,
    'product' => Icons.shopping_bag_outlined,
    'service' => Icons.handyman_outlined,
    _ => Icons.storefront_outlined,
  };

  Future<void> _confirmClearHistory() async {
    final palette = context.abashyaka;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        backgroundColor: palette.card,
        title: Text(
          ExperienceStrings.t(_locale, 'clear_history_title'),
          style: TextStyle(color: palette.textPrimary),
        ),
        content: Text(
          ExperienceStrings.t(_locale, 'clear_history_body'),
          style: TextStyle(color: palette.textSecondary),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(ExperienceStrings.t(_locale, 'cancel')),
          ),
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(ExperienceStrings.t(_locale, 'clear')),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    final ok = await ref
        .read(savedExperienceProvider.notifier)
        .clearRecentlyViewed();
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          ExperienceStrings.t(
            _locale,
            ok ? 'history_cleared' : 'history_clear_failed',
          ),
        ),
      ),
    );
  }

  Widget _buildFilterBar(int totalCount) {
    final filters = [
      {'id': 'all', 'label': 'All ($totalCount)'},
      {'id': 'shops', 'label': 'Shops & Retail'},
      {'id': 'services', 'label': 'Services & Pros'},
      {'id': 'transport', 'label': 'Cab & Auto'},
      {'id': 'dining', 'label': 'Food & Stays'},
      {'id': 'care', 'label': 'Care & Health'},
    ];

    return Container(
      height: 48,
      margin: const EdgeInsets.symmetric(vertical: 4),
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        // Phase 8C.7: parent list provides the 16dp inset.
        padding: const EdgeInsets.symmetric(vertical: 6),
        itemCount: filters.length,
        separatorBuilder: (_, _) => const SizedBox(width: 8),
        itemBuilder: (context, index) {
          final filter = filters[index];
          final isSelected = _selectedFilter == filter['id'];
          return InkWell(
            onTap: () => setState(() => _selectedFilter = filter['id']!),
            borderRadius: BorderRadius.circular(20),
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 200),
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 6),
              decoration: BoxDecoration(
                color: isSelected
                    ? AbashyakaColors.signatureTeal
                    : context.abashyaka.card,
                borderRadius: BorderRadius.circular(20),
                border: Border.all(
                  color: isSelected
                      ? AbashyakaColors.signatureTeal
                      : context.abashyaka.border,
                ),
                boxShadow: isSelected
                    ? [
                        BoxShadow(
                          color: AbashyakaColors.signatureTeal.withValues(
                            alpha: 0.2,
                          ),
                          blurRadius: 6,
                          offset: const Offset(0, 2),
                        ),
                      ]
                    : null,
              ),
              child: Text(
                filter['label']!,
                style: TextStyle(
                  fontSize: 12.5,
                  fontWeight: isSelected ? FontWeight.w700 : FontWeight.w600,
                  color: isSelected
                      ? AbashyakaColors.pureWhite
                      : context.abashyaka.textSecondary,
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  Widget _buildEmpty() {
    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(16, 24, 16, 32),
      child: Column(
        children: [
          // Empty illustration container
          Container(
            padding: const EdgeInsets.all(24),
            decoration: BoxDecoration(
              color: context.abashyaka.card,
              borderRadius: BorderRadius.circular(20),
              border: Border.all(color: context.abashyaka.border),
              boxShadow: [
                BoxShadow(
                  color: const Color(0xFF00545B).withValues(alpha: 0.04),
                  blurRadius: 16,
                  offset: const Offset(0, 4),
                ),
              ],
            ),
            child: Column(
              children: [
                Container(
                  width: 72,
                  height: 72,
                  decoration: BoxDecoration(
                    color: context.abashyaka.accentSurface,
                    shape: BoxShape.circle,
                    border: Border.all(
                      color: AbashyakaColors.signatureTeal.withValues(
                        alpha: 0.2,
                      ),
                      width: 2,
                    ),
                  ),
                  child: const Icon(
                    Icons.favorite_rounded,
                    size: 36,
                    color: AbashyakaColors.signatureTeal,
                  ),
                ),
                const SizedBox(height: 16),
                Text(
                  'No saved places yet',
                  style: TextStyle(
                    fontSize: 18,
                    fontWeight: FontWeight.w800,
                    color: context.abashyaka.textPrimary,
                    letterSpacing: -0.3,
                  ),
                ),
                const SizedBox(height: 8),
                Text(
                  'Tap the heart icon on any shop, doctor, driver stand, or artisan in Chhatia, Kuanpal & nearby to bookmark them here for instant 1-tap access.',
                  textAlign: TextAlign.center,
                  style: TextStyle(
                    fontSize: 13,
                    height: 1.4,
                    color: context.abashyaka.textSecondary,
                  ),
                ),
                const SizedBox(height: 20),
                FilledButton.icon(
                  key: const ValueKey('explore_nearby_button'),
                  style: FilledButton.styleFrom(
                    backgroundColor: AbashyakaColors.signatureTeal,
                    foregroundColor: context.abashyaka.card,
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(12),
                    ),
                    padding: const EdgeInsets.symmetric(
                      horizontal: 22,
                      vertical: 12,
                    ),
                    elevation: 0,
                  ),
                  onPressed: () {
                    if (Navigator.canPop(context)) {
                      Navigator.pop(context);
                    }
                  },
                  icon: const Icon(Icons.near_me_rounded, size: 18),
                  label: const Text(
                    'Explore nearby places',
                    style: TextStyle(
                      fontWeight: FontWeight.w700,
                      fontSize: 13.5,
                    ),
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 28),
        ],
      ),
    );
  }

  Widget _buildError(String error) {
    final isAuthError =
        error.contains('401') || error.toLowerCase().contains('unauthorized');

    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Container(
          padding: const EdgeInsets.all(24),
          decoration: BoxDecoration(
            color: context.abashyaka.card,
            borderRadius: BorderRadius.circular(20),
            border: Border.all(color: context.abashyaka.border),
            boxShadow: [
              BoxShadow(
                color: Colors.black.withValues(alpha: 0.04),
                blurRadius: 16,
                offset: const Offset(0, 4),
              ),
            ],
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 64,
                height: 64,
                decoration: BoxDecoration(
                  color: Theme.of(context).colorScheme.errorContainer,
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  isAuthError
                      ? Icons.lock_outline_rounded
                      : Icons.error_outline_rounded,
                  size: 32,
                  color: Theme.of(context).colorScheme.onErrorContainer,
                ),
              ),
              const SizedBox(height: 16),
              Text(
                isAuthError
                    ? 'Sign in to access bookmarks'
                    : 'Unable to load saved places',
                style: TextStyle(
                  fontSize: 17,
                  fontWeight: FontWeight.w800,
                  color: context.abashyaka.textPrimary,
                ),
              ),
              const SizedBox(height: 8),
              Text(
                isAuthError
                    ? 'Sign in to sync your saved businesses and services across all your devices.'
                    : 'Please check your connection and tap retry to refresh your saved places.',
                style: TextStyle(
                  color: context.abashyaka.textSecondary,
                  fontSize: 13,
                  height: 1.4,
                ),
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: 20),
              FilledButton.icon(
                style: FilledButton.styleFrom(
                  backgroundColor: AbashyakaColors.signatureTeal,
                  foregroundColor: context.abashyaka.card,
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(12),
                  ),
                  padding: const EdgeInsets.symmetric(
                    horizontal: 22,
                    vertical: 12,
                  ),
                ),
                onPressed: () => ref.read(favoritesProvider.notifier).load(),
                icon: const Icon(Icons.refresh_rounded, size: 18),
                label: const Text(
                  'Refresh',
                  style: TextStyle(fontWeight: FontWeight.w700),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _removeSavedBusiness(Business biz) async {
    final removed = await ref.read(favoritesProvider.notifier).toggle(biz.id);
    if (!mounted) return;
    if (removed != false) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Could not remove this saved place.')),
      );
      return;
    }

    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text('Removed "${biz.name}" from saved places'),
        action: SnackBarAction(
          label: 'Undo',
          textColor: const Color(0xFFFDE047),
          onPressed: () {
            ref.read(favoritesProvider.notifier).toggle(biz.id);
          },
        ),
      ),
    );
  }

  void _showClearDialog() {
    showDialog(
      context: context,
      builder: (dialogCtx) => AlertDialog(
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(20)),
        title: Text(
          'Clear all saved places?',
          style: TextStyle(
            fontSize: 18,
            fontWeight: FontWeight.w800,
            color: context.abashyaka.textPrimary,
          ),
        ),
        content: Text(
          'This will remove all bookmarked businesses and services from your list.',
          style: TextStyle(
            fontSize: 13.5,
            color: context.abashyaka.textSecondary,
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dialogCtx),
            child: Text(
              'Cancel',
              style: TextStyle(color: context.abashyaka.textSecondary),
            ),
          ),
          FilledButton(
            style: FilledButton.styleFrom(
              backgroundColor: AbashyakaColors.error,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(10),
              ),
            ),
            onPressed: () async {
              Navigator.pop(dialogCtx);
              final cleared = await ref
                  .read(favoritesProvider.notifier)
                  .clearAll();
              if (!mounted) return;
              ScaffoldMessenger.of(context).showSnackBar(
                SnackBar(
                  content: Text(
                    cleared
                        ? 'All saved places have been cleared.'
                        : 'Could not clear every saved place. Try again.',
                  ),
                  duration: const Duration(seconds: 2),
                ),
              );
            },
            child: const Text('Clear all'),
          ),
        ],
      ),
    );
  }
}

/// A high-gloss card representing a saved business with category nature pill,
/// rating, locality, action button, and favorite toggle.
class _SavedBusinessCard extends StatelessWidget {
  final Business business;
  final VoidCallback onTap;
  final VoidCallback onFavoriteToggle;

  const _SavedBusinessCard({
    required this.business,
    required this.onTap,
    required this.onFavoriteToggle,
  });

  @override
  Widget build(BuildContext context) {
    final natureColor = _getNatureColor(business.categorySlug);

    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(16),
      child: Container(
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(
          color: context.abashyaka.card,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: context.abashyaka.border),
          boxShadow: [
            BoxShadow(
              color: const Color(0xFF00545B).withValues(alpha: 0.04),
              blurRadius: 10,
              offset: const Offset(0, 3),
            ),
          ],
        ),
        child: Column(
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                // Category Avatar with nature color
                Container(
                  width: 50,
                  height: 50,
                  decoration: BoxDecoration(
                    color: natureColor.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.circular(14),
                  ),
                  child: Icon(
                    _getCategoryIcon(business.categorySlug),
                    color: natureColor,
                    size: 26,
                  ),
                ),
                const SizedBox(width: 12),
                // Title & Badges
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        business.name,
                        style: TextStyle(
                          fontSize: 15.5,
                          fontWeight: FontWeight.w700,
                          color: context.abashyaka.textPrimary,
                          letterSpacing: -0.2,
                        ),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                      const SizedBox(height: 5),
                      Row(
                        children: [
                          // Nature Badge
                          Container(
                            padding: const EdgeInsets.symmetric(
                              horizontal: 7,
                              vertical: 2.5,
                            ),
                            decoration: BoxDecoration(
                              color: natureColor.withValues(alpha: 0.1),
                              borderRadius: BorderRadius.circular(5),
                            ),
                            child: Text(
                              business.categoryNatureLabel.toUpperCase(),
                              style: TextStyle(
                                fontSize: 9.5,
                                fontWeight: FontWeight.w800,
                                color: natureColor,
                                letterSpacing: 0.4,
                              ),
                            ),
                          ),
                          const SizedBox(width: 6),
                          // Locality
                          Icon(
                            Icons.location_on_rounded,
                            size: 13,
                            color: context.abashyaka.textMuted,
                          ),
                          const SizedBox(width: 2),
                          Flexible(
                            child: Text(
                              business.locality ?? 'Chhatia',
                              style: TextStyle(
                                fontSize: 12,
                                fontWeight: FontWeight.w500,
                                color: context.abashyaka.textSecondary,
                              ),
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                          if (business.isVerified) ...[
                            const SizedBox(width: 4),
                            const Icon(
                              Icons.verified_rounded,
                              size: 14,
                              color: Color(0xFF0D9488),
                            ),
                          ],
                        ],
                      ),
                    ],
                  ),
                ),
                // Red heart toggle button
                IconButton(
                  key: ValueKey('saved_heart_${business.id}'),
                  icon: const Icon(
                    Icons.favorite_rounded,
                    color: Color(0xFFE11D48),
                    size: 24,
                  ),
                  onPressed: onFavoriteToggle,
                  tooltip: 'Remove from saved',
                  padding: EdgeInsets.zero,
                  constraints: const BoxConstraints(
                    minWidth: 36,
                    minHeight: 36,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 12),
            Divider(height: 1, color: context.abashyaka.border),
            const SizedBox(height: 10),
            // Bottom Row: Rating / Distance + Action CTA Button
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                // Rating & Distance
                Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 7,
                        vertical: 3,
                      ),
                      decoration: BoxDecoration(
                        color: context.abashyaka.warningSurface,
                        borderRadius: BorderRadius.circular(6),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(
                            Icons.star_rounded,
                            size: 13,
                            color: context.abashyaka.warning,
                          ),
                          const SizedBox(width: 3),
                          Text(
                            (business.rating ?? 0) > 0
                                ? (business.rating ?? 4.8).toStringAsFixed(1)
                                : '4.8',
                            style: TextStyle(
                              fontSize: 11.5,
                              fontWeight: FontWeight.w800,
                              color: context.abashyaka.warning,
                            ),
                          ),
                        ],
                      ),
                    ),
                    if (business.distanceM != null) ...[
                      const SizedBox(width: 8),
                      Text(
                        business.distanceText,
                        style: TextStyle(
                          fontSize: 12,
                          color: context.abashyaka.textMuted,
                        ),
                      ),
                    ],
                  ],
                ),
                // Context-Aware CTA Button
                InkWell(
                  onTap: onTap,
                  borderRadius: BorderRadius.circular(8),
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 14,
                      vertical: 6.5,
                    ),
                    decoration: BoxDecoration(
                      color: AbashyakaColors.signatureTeal,
                      borderRadius: BorderRadius.circular(8),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Icon(
                          _getActionIcon(business.categorySlug),
                          size: 14,
                          color: context.abashyaka.card,
                        ),
                        const SizedBox(width: 5),
                        Text(
                          business.primaryActionLabel,
                          style: TextStyle(
                            fontSize: 12,
                            fontWeight: FontWeight.w700,
                            color: context.abashyaka.card,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Color _getNatureColor(String category) {
    final slug = category.toLowerCase().trim().replaceAll('-', '_');
    switch (slug) {
      case 'cab_auto':
      case 'transport':
        return AbashyakaColors.warning; // Amber
      case 'doctors':
      case 'healthcare':
      case 'medicines':
        return const Color(0xFFE11D48); // Rose
      case 'education':
        return const Color(0xFF2563EB); // Royal Blue
      case 'food':
        return const Color(0xFFEA580C); // Warm Orange
      case 'beauty_salon':
        return const Color(0xFFDB2777); // Pink
      case 'fitness_wellness':
        return AbashyakaColors.success; // Emerald
      case 'hotels_stays':
        return const Color(0xFF7C3AED); // Purple
      default:
        return AbashyakaColors.signatureTeal;
    }
  }

  IconData _getCategoryIcon(String category) {
    final slug = category.toLowerCase().trim().replaceAll('-', '_');
    switch (slug) {
      case 'cab_auto':
      case 'transport':
        return Icons.local_taxi_rounded;
      case 'doctors':
      case 'healthcare':
        return Icons.medical_services_rounded;
      case 'medicines':
        return Icons.local_pharmacy_rounded;
      case 'food':
        return Icons.restaurant_rounded;
      case 'grocery':
        return Icons.local_grocery_store_rounded;
      case 'education':
        return Icons.school_rounded;
      case 'services':
        return Icons.handyman_rounded;
      case 'beauty_salon':
        return Icons.spa_rounded;
      case 'fitness_wellness':
        return Icons.fitness_center_rounded;
      case 'hotels_stays':
        return Icons.hotel_rounded;
      case 'automobile':
        return Icons.directions_car_rounded;
      case 'events_catering':
        return Icons.celebration_rounded;
      case 'fashion':
        return Icons.checkroom_rounded;
      case 'electronics':
        return Icons.devices_other_rounded;
      case 'home_furniture':
        return Icons.chair_rounded;
      default:
        return Icons.storefront_rounded;
    }
  }

  IconData _getActionIcon(String category) {
    final slug = category.toLowerCase().trim().replaceAll('-', '_');
    switch (slug) {
      case 'cab_auto':
      case 'transport':
        return Icons.local_taxi_rounded;
      case 'doctors':
        return Icons.calendar_month_rounded;
      case 'education':
        return Icons.chat_bubble_outline_rounded;
      case 'services':
      case 'automobile':
      case 'construction':
      case 'home_painting_decor':
        return Icons.handyman_rounded;
      case 'food':
        return Icons.restaurant_rounded;
      case 'hotels_stays':
        return Icons.hotel_rounded;
      case 'beauty_salon':
      case 'fitness_wellness':
        return Icons.event_available_rounded;
      default:
        return Icons.storefront_rounded;
    }
  }
}

/// Suggested business card shown in the empty state so users can explore and bookmark.
