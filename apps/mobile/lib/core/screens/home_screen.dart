import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/models/healthcare_models.dart';
import 'package:grepmind_mobile/core/notifications/notification_provider.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/home_feed_provider.dart';
import 'package:grepmind_mobile/core/screens/business_detail_screen.dart';
import 'package:grepmind_mobile/core/screens/explore_screen.dart';
import 'package:grepmind_mobile/core/screens/doctor_directory_screen.dart';
import 'package:grepmind_mobile/core/screens/doctor_profile_screen.dart';
import 'package:grepmind_mobile/core/screens/search_results_screen.dart';
import 'package:grepmind_mobile/core/screens/local_listing_search_screen.dart';
import 'package:grepmind_mobile/core/screens/home_new_near_you_screen.dart';
import 'package:grepmind_mobile/core/screens/category_destination.dart';
import 'package:grepmind_mobile/core/screens/grocery_shopping_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/abashyaka_logo_mark.dart';
import 'package:grepmind_mobile/core/widgets/category_outline_icon.dart';
import 'package:grepmind_mobile/core/widgets/discovery_controls.dart';
import 'package:grepmind_mobile/core/widgets/home_campaign_carousel.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_background.dart';
import 'package:grepmind_mobile/core/widgets/premium_network_image.dart';
import 'package:grepmind_mobile/features/location/location_selection_sheet.dart';

/// Customer Home is a live local feed: current offers, categories and approved
/// businesses are loaded from the API for the selected supported city.
class HomeScreen extends ConsumerStatefulWidget {
  const HomeScreen({super.key, this.onShowCategories});

  final VoidCallback? onShowCategories;

  @override
  ConsumerState<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends ConsumerState<HomeScreen> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        ref.read(appLocationProvider.notifier).loadDefaultLocation();
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final location = ref.watch(appLocationProvider);
    final feed = ref.watch(homeFeedProvider(location.cityName));
    ref.watch(categoriesProvider);
    final configProvider = homeUIProvider(location.localityId);
    final homeUI = ref.watch(configProvider).valueOrNull;
    final sections =
        homeUI?.sections ??
        const [
          (key: 'doctors', visible: true, limit: 20, hideEmpty: false),
          (key: 'offers', visible: true, limit: 20, hideEmpty: true),
          (key: 'new', visible: true, limit: 20, hideEmpty: false),
          (key: 'open', visible: true, limit: 20, hideEmpty: false),
          (key: 'services', visible: true, limit: 20, hideEmpty: false),
        ];
    final slidesSection = sections
        .where((item) => item.key == 'slides')
        .firstOrNull;
    final feedData = feed.valueOrNull;
    final offerBusinessIds =
        feedData?.offers.map((offer) => offer.businessId).toSet() ?? <String>{};
    final openBusinesses = (feedData?.openNow ?? const <Business>[])
        .where((business) => !offerBusinessIds.contains(business.id))
        .toList(growable: false);
    final usedBusinessIds = {
      ...offerBusinessIds,
      ...openBusinesses.map((item) => item.id),
    };
    final serviceBusinesses = (feedData?.services ?? const <Business>[])
        .where((business) => !usedBusinessIds.contains(business.id))
        .toList(growable: false);
    return Scaffold(
      backgroundColor: context.abashyaka.canvas,
      body: SafeArea(
        child: RefreshIndicator(
          onRefresh: () async {
            ref.invalidate(configProvider);
            final provider = homeFeedProvider(location.cityName);
            ref.invalidate(provider);
            await ref.read(provider.future);
          },
          child: CustomScrollView(
            physics: const AlwaysScrollableScrollPhysics(),
            slivers: [
              SliverToBoxAdapter(
                child: _HeaderCard(
                  location: location,
                  onChooseLocation: () => LocationSelectionSheet.show(context),
                  onSearchSubmitted: (query) {
                    final trimmed = query.trim();
                    Navigator.push(
                      context,
                      MaterialPageRoute(
                        builder: (_) =>
                            LocalListingSearchScreen(initialQuery: trimmed),
                      ),
                    );
                  },
                ),
              ),
              SliverToBoxAdapter(
                child: _HomeCategoryRail(
                  selected: 'all',
                  categories: homeUI?.categories,
                  onSelected: (category) {
                    if (category == 'more' && widget.onShowCategories != null) {
                      widget.onShowCategories!();
                      return;
                    }
                    if (category == 'all') return;
                    final destination = category == 'more'
                        ? const ExploreScreen()
                        : categoryDestination(category);
                    Navigator.of(context).push(
                      MaterialPageRoute<void>(builder: (_) => destination),
                    );
                  },
                ),
              ),
              if (homeUI != null && slidesSection?.visible == true)
                _campaigns(homeUI, slidesSection!.limit, belowCategories: true),
              for (final section in sections.where((item) => item.visible))
                ...switch (section.key) {
                  'slides' when homeUI != null => [
                    _campaigns(homeUI, section.limit, belowCategories: false),
                  ],
                  'doctors' => [
                    SliverToBoxAdapter(
                      child: _HealthcareNearYouSection(
                        onTap: () => Navigator.push(
                          context,
                          MaterialPageRoute(
                            builder: (_) => const DoctorDirectoryScreen(),
                          ),
                        ),
                      ),
                    ),
                  ],
                  'offers'
                      when !section.hideEmpty ||
                          !feed.hasValue ||
                          (feedData?.offers.isNotEmpty ?? false) =>
                    [
                      SliverToBoxAdapter(
                        child: _SectionHeading(
                          title: 'Offers near you',
                          subtitle:
                              'Available now in ${location.cityName.isEmpty ? 'your selected city' : location.cityName}',
                        ),
                      ),
                      SliverToBoxAdapter(
                        child: feed.when(
                          loading: () => const SizedBox(
                            height: 154,
                            child: Center(
                              child: CircularProgressIndicator(strokeWidth: 2),
                            ),
                          ),
                          error: (_, _) => _InlineState(
                            icon: Icons.wifi_off_rounded,
                            title: 'Offers could not be loaded',
                            message: 'Pull down to try again.',
                            action: TextButton(
                              onPressed: () => ref.invalidate(
                                homeFeedProvider(location.cityName),
                              ),
                              child: const Text('Retry'),
                            ),
                          ),
                          data: (data) => data.offers.isEmpty
                              ? const _InlineState(
                                  icon: Icons.local_offer_outlined,
                                  title: 'No live offers right now',
                                  message: 'Approved offers from local businesses will appear here while they are active.',
                                )
                              : SizedBox(
                                  height: 154,
                                  child: ListView.separated(
                                    padding: const EdgeInsets.symmetric(
                                      horizontal: 20,
                                    ),
                                    scrollDirection: Axis.horizontal,
                                    itemCount: data.offers
                                        .take(section.limit)
                                        .length,
                                    separatorBuilder: (_, _) =>
                                        const SizedBox(width: 12),
                                    itemBuilder: (context, index) => _OfferCard(
                                      offer: data.offers[index],
                                      onTap: () => Navigator.push(
                                        context,
                                        MaterialPageRoute(
                                          builder: (_) => BusinessDetailScreen(
                                            businessId:
                                                data.offers[index].businessId,
                                          ),
                                        ),
                                      ),
                                    ),
                                  ),
                                ),
                        ),
                      ),
                    ],
                  'new'
                      when !section.hideEmpty ||
                          !feed.hasValue ||
                          (feedData?.newArrivals.isNotEmpty ?? false) =>
                    [
                      SliverToBoxAdapter(
                        child: _SectionHeading(
                          title: 'New near you',
                          subtitle: 'Fresh products and services from local businesses',
                          action: 'See all',
                          onAction: () => Navigator.push(
                            context,
                            MaterialPageRoute(
                              builder: (_) => HomeNewNearYouScreen(
                                city: location.cityName,
                                locality: location.localityName,
                              ),
                            ),
                          ),
                        ),
                      ),
                      _newArrivalsRail(
                        feed,
                        (feedData?.newArrivals ?? const <HomeCatalogItem>[])
                            .take(section.limit)
                            .toList(),
                        context,
                      ),
                    ],
                  'open'
                      when !section.hideEmpty ||
                          !feed.hasValue ||
                          openBusinesses.isNotEmpty =>
                    [
                      SliverToBoxAdapter(
                        child: _SectionHeading(
                          title: 'Open now',
                          action: 'See all',
                          onAction: () => _openExplore(context),
                        ),
                      ),
                      _businessRail(
                        feed,
                        'No approved businesses are open right now.',
                        openBusinesses.take(section.limit).toList(),
                        style: _RailStyle.open,
                      ),
                    ],
                  'services'
                      when !section.hideEmpty ||
                          !feed.hasValue ||
                          serviceBusinesses.isNotEmpty =>
                    [
                      SliverToBoxAdapter(
                        child: _SectionHeading(
                          title: 'Services near you',
                          subtitle:
                              'Professionals currently accepting requests',
                          action: 'Find a service',
                          onAction: () => _openExplore(context),
                        ),
                      ),
                      _businessRail(
                        feed,
                        'No service professionals are accepting requests in this area yet.',
                        serviceBusinesses.take(section.limit).toList(),
                        style: _RailStyle.service,
                      ),
                    ],
                  _ => const <Widget>[],
                },
              const SliverToBoxAdapter(child: SizedBox(height: 28)),
            ],
          ),
        ),
      ),
    );
  }

  Widget _campaigns(HomeUI config, int limit, {required bool belowCategories}) {
    final slides = config.slides
        .where((slide) => slide.belowCategories == belowCategories)
        .take(limit)
        .toList();
    return SliverToBoxAdapter(
      key: ValueKey((
        belowCategories,
        slides.map((slide) => slide.id).join(','),
      )),
      child: HomeCampaignCarousel(
        slides: slides,
        autoplay: config.autoplay,
        onSelect: _openCampaign,
      ),
    );
  }

  void _openCampaign(HomeSlideUI slide) {
    final Widget destination;
    switch (slide.targetKind) {
      case 'category':
        destination = categoryDestination(slide.targetId, label: slide.label);
      case 'doctors':
        destination = const DoctorDirectoryScreen();
      case 'product':
        destination = slide.groceryProduct
            ? GroceryShoppingScreen(productId: slide.targetId)
            : BusinessDetailScreen(
                businessId: slide.businessId,
                catalogProductId: slide.targetId,
              );
      case 'merchant':
      case 'offer':
        destination = BusinessDetailScreen(
          businessId: slide.businessId,
          openOffers: slide.targetKind == 'offer',
        );
      default:
        return;
    }
    Navigator.of(context)
        .push(MaterialPageRoute<void>(builder: (_) => destination));
  }

  static void _openExplore(BuildContext context) => Navigator.push(
    context,
    MaterialPageRoute(builder: (_) => const SearchResultsScreen()),
  );

  Widget _businessRail(
    AsyncValue<HomeFeed> feed,
    String emptyMessage,
    List<Business> items, {
    required _RailStyle style,
  }) => feed.when(
    loading: () => const SliverToBoxAdapter(
      child: SizedBox(
        height: 138,
        child: Center(child: CircularProgressIndicator(strokeWidth: 2)),
      ),
    ),
    error: (_, _) => const SliverToBoxAdapter(
      child: _InlineState(
        icon: Icons.wifi_off_rounded,
        title: 'Businesses could not be loaded',
        message: 'Pull down to retry.',
      ),
    ),
    data: (_) => SliverToBoxAdapter(
      child: items.isEmpty
          ? Padding(
              padding: const EdgeInsets.fromLTRB(20, 0, 20, 18),
              child: Text(
                emptyMessage,
                style: TextStyle(color: context.abashyaka.textSecondary),
              ),
            )
          : SizedBox(
              height: style == _RailStyle.service ? 132 : 112,
              child: ListView.separated(
                padding: const EdgeInsets.fromLTRB(20, 0, 20, 18),
                scrollDirection: Axis.horizontal,
                itemCount: items.length,
                separatorBuilder: (_, _) => const SizedBox(width: 10),
                itemBuilder: (context, index) => SizedBox(
                  width: style == _RailStyle.service ? 300 : 320,
                  child: _BusinessTile(
                    business: items[index],
                    serviceStyle: style == _RailStyle.service,
                    onTap: () => Navigator.push(
                      context,
                      MaterialPageRoute(
                        builder: (_) =>
                            BusinessDetailScreen(businessId: items[index].id),
                      ),
                    ),
                  ),
                ),
              ),
            ),
    ),
  );

  static Widget _newArrivalsRail(
    AsyncValue<HomeFeed> feed,
    List<HomeCatalogItem> items,
    BuildContext context,
  ) => feed.when(
    loading: () => const SliverToBoxAdapter(
      child: SizedBox(
        height: 214,
        child: Center(child: CircularProgressIndicator(strokeWidth: 2)),
      ),
    ),
    error: (_, _) => const SliverToBoxAdapter(
      child: _InlineState(
        icon: Icons.wifi_off_rounded,
        title: 'New items could not be loaded',
        message: 'Pull down to retry.',
      ),
    ),
    data: (_) => SliverToBoxAdapter(
      child: items.isEmpty
          ? const Padding(
              padding: EdgeInsets.fromLTRB(20, 0, 20, 20),
              child: _InlineState(
                icon: Icons.auto_awesome_outlined,
                title: 'New discoveries are on the way',
                message: 'Recently published products and services from approved Cuttack and Jajpur businesses will appear here.',
              ),
            )
          : SizedBox(
              height: 222,
              child: ListView.separated(
                padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
                scrollDirection: Axis.horizontal,
                itemCount: items.length,
                separatorBuilder: (_, _) => const SizedBox(width: 12),
                itemBuilder: (context, index) {
                  final item = items[index];
                  return SizedBox(
                    width: 250,
                    child: _NewArrivalCard(
                      item: item,
                      onTap: () => Navigator.push(
                        context,
                        MaterialPageRoute(
                          builder: (_) => BusinessDetailScreen(
                            businessId: item.businessId,
                            catalogProductId: item.type == 'product'
                                ? item.id
                                : null,
                          ),
                        ),
                      ),
                    ),
                  );
                },
              ),
            ),
    ),
  );
}

class _HeaderCard extends StatefulWidget {
  final AppLocation location;
  final VoidCallback onChooseLocation;
  final ValueChanged<String> onSearchSubmitted;

  const _HeaderCard({
    required this.location,
    required this.onChooseLocation,
    required this.onSearchSubmitted,
  });

  @override
  State<_HeaderCard> createState() => _HeaderCardState();
}

class _HeaderCardState extends State<_HeaderCard> {
  final _searchController = TextEditingController();

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final selectedPlace = widget.location.displayName;
    final displayLocation = selectedPlace.isEmpty
        ? 'Choose your locality'
        : selectedPlace;

    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        // Integrated Premium Metallic Teal Fluid Wave Header
        Stack(
          children: [
            // Background Metallic Header Wave Artwork
            const Positioned(
              top: 0,
              left: 0,
              right: 0,
              height: 240,
              child: FluidWaveBackground(),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 10, 16, 10),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  // Top Brand & Notification Row
                  Row(
                    children: [
                      Container(
                        width: 44,
                        height: 44,
                        decoration: BoxDecoration(
                          color: AbashyakaColors.pureWhite,
                          borderRadius: BorderRadius.circular(14),
                          border: Border.all(
                            color: AbashyakaColors.silverGlass,
                            width: 1.2,
                          ),
                          boxShadow: const [
                            BoxShadow(
                              color: Color(0x0A003F46),
                              blurRadius: 8,
                              offset: Offset(0, 2),
                            ),
                          ],
                        ),
                        padding: const EdgeInsets.all(2),
                        child: const AbashyakaLogoMark(
                          size: 38,
                          badgeColor: AbashyakaColors.pureWhite,
                          letterColor: AbashyakaColors.signatureTeal,
                        ),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            FittedBox(
                              fit: BoxFit.scaleDown,
                              alignment: Alignment.centerLeft,
                              child: Row(
                                children: [
                                  Text(
                                    'Abashyaka',
                                    style: AbashyakaTypography.brandWordmark(
                                      fontSize: 21,
                                      color: AbashyakaColors.pureWhite,
                                    ).copyWith(fontWeight: FontWeight.w800),
                                  ),
                                  const SizedBox(width: 6),
                                  Text(
                                    'ଆବଶ୍ୟକ',
                                    style: AbashyakaTypography.odiaScript(
                                      fontSize: 13,
                                      color: AbashyakaColors.metallicGold,
                                    ),
                                  ),
                                ],
                              ),
                            ),
                            const SizedBox(height: 1),
                            Text(
                              'Everything nearby, one tap away',
                              style: AbashyakaTypography.supportingText(
                                fontSize: 11,
                                color: AbashyakaColors.pureWhite.withValues(
                                  alpha: 0.9,
                                ),
                              ),
                            ),
                          ],
                        ),
                      ),
                      // Notification Button with Live Unread Badge
                      Consumer(
                        builder: (context, ref, _) {
                          final notifications = ref.watch(
                            inAppNotificationsProvider,
                          );
                          final hasUnread = notifications.any((n) => !n.isRead);
                          return InkWell(
                            onTap: () => _showNotificationsSheet(context, ref),
                            borderRadius: BorderRadius.circular(12),
                            child: Container(
                              width: 40,
                              height: 40,
                              decoration: BoxDecoration(
                                color: context.abashyaka.card,
                                borderRadius: BorderRadius.circular(12),
                                border: Border.all(
                                  color: context.abashyaka.border,
                                ),
                                boxShadow: const [
                                  BoxShadow(
                                    color: Color(0x08003F46),
                                    blurRadius: 4,
                                    offset: Offset(0, 2),
                                  ),
                                ],
                              ),
                              child: Stack(
                                alignment: Alignment.center,
                                children: [
                                  Icon(
                                    Icons.notifications_none_rounded,
                                    color: context.abashyaka.textPrimary,
                                    size: 22,
                                  ),
                                  if (hasUnread)
                                    Positioned(
                                      top: 8,
                                      right: 9,
                                      child: Container(
                                        width: 7,
                                        height: 7,
                                        decoration: const BoxDecoration(
                                          color: AbashyakaColors.saffronOrange,
                                          shape: BoxShape.circle,
                                        ),
                                      ),
                                    ),
                                ],
                              ),
                            ),
                          );
                        },
                      ),
                    ],
                  ),
                  const SizedBox(height: 12),

                  Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: DiscoveryLocationButton(
                      label: displayLocation,
                      foregroundColor: AbashyakaColors.pureWhite,
                      onPressed: widget.onChooseLocation,
                    ),
                  ),
                  DiscoverySearchField(
                    controller: _searchController,
                    hint: 'Search products and services',
                    onSubmitted: widget.onSearchSubmitted,
                  ),
                ],
              ),
            ),
          ],
        ),
      ],
    );
  }
}

class _HomeCategoryRail extends StatelessWidget {
  const _HomeCategoryRail({
    required this.selected,
    required this.onSelected,
    this.categories,
  });

  final List<HomeCategoryUI>? categories;

  final String selected;
  final ValueChanged<String> onSelected;

  static const _items = [
    ('all', 'For You'),
    ('food', 'Food'),
    ('grocery', 'Grocery'),
    ('shops', 'Shops'),
    ('services', 'Services'),
    ('doctors', 'Doctors'),
    ('medicines', 'Medicines'),
    ('cab_auto', 'Cab & Auto'),
    ('beauty_salon', 'Beauty & Salon'),
    ('electronics', 'Electronics'),
    ('fashion', 'Fashion'),
    ('hotels_stays', 'Hotels & Stays'),
    ('more', 'More'),
  ];

  static const _other = {
    'fitness_wellness': 'Fitness & Wellness',
    'automobile': 'Automobile',
    'education': 'Education',
    'home_furniture': 'Home & Furniture',
    'events_catering': 'Events & Catering',
    'agriculture': 'Agriculture',
    'construction': 'Construction',
  };

  (String, String) _categoryTile(HomeCategoryUI entry) {
    final known = _items.where((item) => item.$1 == entry.key).firstOrNull;
    return (
      entry.key,
      entry.label.isNotEmpty
          ? entry.label
          : known?.$2 ?? _other[entry.key] ?? entry.key,
    );
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    final configured = categories;
    final items = configured == null
        ? _items
        : [_items.first, ...configured.map(_categoryTile), _items.last];
    return SingleChildScrollView(
      key: const ValueKey('home_category_rail'),
      scrollDirection: Axis.horizontal,
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          for (final (slug, label) in items)
            Padding(
              padding: const EdgeInsetsDirectional.only(end: 8),
              child: Semantics(
                selected: selected == slug,
                button: true,
                child: InkWell(
                  key: ValueKey('home_category_$slug'),
                  borderRadius: BorderRadius.circular(16),
                  onTap: () => onSelected(slug),
                  child: SizedBox(
                    width: 76,
                    child: Column(
                      children: [
                        Container(
                          width: 64,
                          height: 58,
                          padding: const EdgeInsets.all(7),
                          decoration: BoxDecoration(
                            color: selected == slug
                                ? palette.navActivePill
                                : palette.card,
                            borderRadius: BorderRadius.circular(16),
                            border: Border.all(
                              color: selected == slug
                                  ? palette.accent
                                  : palette.border,
                            ),
                          ),
                          child: Icon(
                            categoryOutlineIcon(slug),
                            size: 30,
                            color: selected == slug
                                ? palette.navActiveText
                                : palette.accent,
                          ),
                        ),
                        const SizedBox(height: 5),
                        Text(
                          label,
                          textAlign: TextAlign.center,
                          style: AbashyakaTypography.categoryLabel(
                            fontSize: 11,
                            color: selected == slug
                                ? palette.navActiveText
                                : palette.textPrimary,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _HealthcareNearYouSection extends ConsumerStatefulWidget {
  final VoidCallback onTap;
  const _HealthcareNearYouSection({required this.onTap});

  @override
  ConsumerState<_HealthcareNearYouSection> createState() =>
      _HealthcareNearYouSectionState();
}

class _HealthcareNearYouSectionState
    extends ConsumerState<_HealthcareNearYouSection> {
  List<DoctorSummary> _doctors = const [];
  String _lastLocationKey = '';

  @override
  void initState() {
    super.initState();
    _loadDoctors();
  }

  Future<void> _loadDoctors() async {
    final location = ref.read(appLocationProvider);
    final key = '${location.cityName}|${location.localityName}';
    _lastLocationKey = key;
    try {
      final res = await apiClient.get(
        '/healthcare/doctors',
        queryParameters: {
          if (location.cityName.isNotEmpty) 'city': location.cityName,
          if (location.localityName.isNotEmpty)
            'locality': location.localityName,
          'limit': 5,
        },
      );
      final data = res.data;
      final raw = (data is Map ? data['data'] : null) as List<dynamic>? ??
          const [];
      final parsed = raw
          .whereType<Map>()
          .map((e) => DoctorSummary.fromJson(Map<String, dynamic>.from(e)))
          .toList(growable: false);
      if (!mounted) return;
      setState(() => _doctors = parsed);
    } catch (_) {
      // Keep fallback card visible if healthcare feed is unavailable.
    }
  }

  @override
  Widget build(BuildContext context) {
    final location = ref.watch(appLocationProvider);
    final locationKey = '${location.cityName}|${location.localityName}';
    if (locationKey != _lastLocationKey) {
      Future.microtask(_loadDoctors);
    }

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 6, 16, 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Expanded(
                child: Text(
                  'Doctors near you',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: 17,
                    fontWeight: FontWeight.w800,
                    color: context.abashyaka.textPrimary,
                    letterSpacing: -0.2,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              InkWell(
                onTap: widget.onTap,
                child: Text(
                  'See all →',
                  style: TextStyle(
                    fontSize: 13,
                    fontWeight: FontWeight.w700,
                    color: context.abashyaka.accent,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 10),
          if (_doctors.isNotEmpty)
            SizedBox(
              height: 150,
              child: ListView.separated(
                scrollDirection: Axis.horizontal,
                itemCount: _doctors.length,
                separatorBuilder: (_, _) => const SizedBox(width: 10),
                itemBuilder: (context, idx) {
                  final doc = _doctors[idx];
                  final visitingText = doc.nextSlotLocationName != null
                      ? (doc.locationNames.length > 1
                          ? '${doc.nextSlotLocationName} (+${doc.locationNames.length - 1} more)'
                          : doc.nextSlotLocationName!)
                      : doc.locationNames.isNotEmpty
                          ? (doc.locationNames.length > 1
                              ? '${doc.locationNames.first} (+${doc.locationNames.length - 1} more)'
                              : doc.locationNames.first)
                          : '${doc.locationCount} consultation location${doc.locationCount == 1 ? '' : 's'}';
                  return InkWell(
                    onTap: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) => DoctorProfileScreen(doctorId: doc.id),
                      ),
                    ),
                    borderRadius: BorderRadius.circular(18),
                    child: Container(
                      width: 272,
                      padding: const EdgeInsets.all(14),
                      decoration: BoxDecoration(
                        color: context.abashyaka.card,
                        borderRadius: BorderRadius.circular(18),
                        border: Border.all(color: context.abashyaka.border),
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        mainAxisAlignment: MainAxisAlignment.spaceBetween,
                        children: [
                          Row(
                            children: [
                              CircleAvatar(
                                radius: 18,
                                backgroundColor:
                                    context.abashyaka.accentSurface,
                                backgroundImage: doc.profilePhotoUrl.isNotEmpty
                                    ? NetworkImage(doc.profilePhotoUrl)
                                    : null,
                                child: doc.profilePhotoUrl.isEmpty
                                    ? Icon(
                                        Icons.medical_services_outlined,
                                        size: 18,
                                        color: context.abashyaka.accent,
                                      )
                                    : null,
                              ),
                              const SizedBox(width: 10),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(
                                      doc.fullName,
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: TextStyle(
                                        fontSize: 14.5,
                                        fontWeight: FontWeight.w800,
                                        color: context.abashyaka.textPrimary,
                                      ),
                                    ),
                                    Text(
                                      '${doc.specializationNameEn} · ${doc.qualifications}',
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: TextStyle(
                                        fontSize: 11.5,
                                        color: context.abashyaka.textMuted,
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                            ],
                          ),
                          Row(
                            children: [
                              Icon(
                                Icons.local_hospital_outlined,
                                size: 14,
                                color: context.abashyaka.textMuted,
                              ),
                              const SizedBox(width: 5),
                              Expanded(
                                child: Text(
                                  visitingText,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(
                                    fontSize: 12,
                                    fontWeight: FontWeight.w600,
                                    color: context.abashyaka.textPrimary,
                                  ),
                                ),
                              ),
                            ],
                          ),
                          Row(
                            children: [
                              Expanded(
                                child: Text(
                                  doc.nextSlotLabel != null
                                      ? 'Next: ${doc.nextSlotLabel}'
                                      : '${doc.locationCount} consultation location${doc.locationCount == 1 ? '' : 's'}',
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(
                                    fontSize: 12,
                                    fontWeight: FontWeight.w700,
                                    color: context.abashyaka.accent,
                                  ),
                                ),
                              ),
                              const SizedBox(width: 6),
                              Container(
                                padding: const EdgeInsets.symmetric(
                                  horizontal: 9,
                                  vertical: 4,
                                ),
                                decoration: BoxDecoration(
                                  color: context.abashyaka.accentSurface,
                                  borderRadius: BorderRadius.circular(10),
                                ),
                                child: Text(
                                  'Book',
                                  style: TextStyle(
                                    fontSize: 11,
                                    fontWeight: FontWeight.w800,
                                    color: context.abashyaka.accent,
                                  ),
                                ),
                              ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  );
                },
              ),
            )
          else
            InkWell(
              onTap: widget.onTap,
              borderRadius: BorderRadius.circular(18),
              child: Container(
                padding: const EdgeInsets.all(14),
                decoration: BoxDecoration(
                  color: context.abashyaka.card,
                  borderRadius: BorderRadius.circular(18),
                  border: Border.all(color: context.abashyaka.border),
                  boxShadow: [
                    BoxShadow(
                      color: Colors.black.withValues(alpha: 0.03),
                      blurRadius: 8,
                      offset: const Offset(0, 2),
                    ),
                  ],
                ),
                child: Row(
                  children: [
                    Container(
                      width: 44,
                      height: 44,
                      decoration: BoxDecoration(
                        color: context.abashyaka.accentSurface,
                        borderRadius: BorderRadius.circular(12),
                      ),
                      child: Center(
                        child: Icon(
                          Icons.health_and_safety_rounded,
                          color: context.abashyaka.accent,
                          size: 24,
                        ),
                      ),
                    ),
                    const SizedBox(width: 14),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            'Clinics & health facilities',
                            style: TextStyle(
                              fontSize: 15,
                              fontWeight: FontWeight.w800,
                              color: context.abashyaka.textPrimary,
                            ),
                          ),
                          const SizedBox(height: 2),
                          Text(
                            'Find registered clinics and healthcare centres',
                            style: TextStyle(
                              fontSize: 12,
                              color: context.abashyaka.textMuted,
                            ),
                          ),
                        ],
                      ),
                    ),
                    Icon(
                      Icons.chevron_right_rounded,
                      color: context.abashyaka.textMuted,
                      size: 22,
                    ),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _SectionHeading extends StatelessWidget {
  const _SectionHeading({
    required this.title,
    this.subtitle,
    this.action,
    this.onAction,
  });
  final String title;
  final String? subtitle;
  final String? action;
  final VoidCallback? onAction;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: TextStyle(
                  fontSize: 18,
                  fontWeight: FontWeight.w900,
                  color: context.abashyaka.textPrimary,
                  letterSpacing: -0.3,
                ),
              ),
              if (subtitle != null) ...[
                const SizedBox(height: 2),
                Text(
                  subtitle!,
                  style: TextStyle(
                    fontSize: 12,
                    color: context.abashyaka.textSecondary,
                    fontWeight: FontWeight.w500,
                  ),
                ),
              ],
            ],
          ),
        ),
        if (action != null)
          InkWell(
            onTap: onAction,
            borderRadius: BorderRadius.circular(4),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(
                    action!,
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w700,
                      color: context.abashyaka.accent,
                    ),
                  ),
                  const SizedBox(width: 2),
                  Icon(
                    Icons.arrow_forward_rounded,
                    size: 14,
                    color: context.abashyaka.accent,
                  ),
                ],
              ),
            ),
          ),
      ],
    ),
  );
}

class _OfferCard extends StatelessWidget {
  const _OfferCard({required this.offer, required this.onTap});
  final HomeOffer offer;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final image = (offer.imageUrl?.isNotEmpty ?? false)
        ? offer.imageUrl
        : offer.businessPhotoUrl;
    return SizedBox(
      width: 344,
      child: Material(
        color: context.abashyaka.card,
        borderRadius: BorderRadius.circular(20),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: onTap,
          child: Container(
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(20),
              border: Border.all(color: context.abashyaka.border),
              boxShadow: [
                BoxShadow(
                  color: Colors.black.withValues(alpha: 0.04),
                  blurRadius: 8,
                  offset: const Offset(0, 3),
                ),
              ],
            ),
            child: Stack(
              fit: StackFit.expand,
              children: [
                ColoredBox(color: context.abashyaka.card),
                Align(
                  alignment: Alignment.centerLeft,
                  child: ClipPath(
                    clipper: const _OfferImageClipper(),
                    child: SizedBox(
                      width: 164,
                      height: double.infinity,
                      child: image != null && image.isNotEmpty
                          ? PremiumNetworkImage(
                              imageUrl: image,
                              errorWidget: const _OfferPlaceholder(),
                            )
                          : const _OfferPlaceholder(),
                    ),
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.fromLTRB(170, 15, 12, 14),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 8,
                          vertical: 4,
                        ),
                        decoration: BoxDecoration(
                          color: context.abashyaka.warning,
                          borderRadius: BorderRadius.circular(6),
                        ),
                        child: const Text(
                          'LIVE OFFER',
                          style: TextStyle(
                            color: AbashyakaColors.primaryText,
                            fontSize: 9.5,
                            fontWeight: FontWeight.w800,
                            letterSpacing: .4,
                          ),
                        ),
                      ),
                      const SizedBox(height: 7),
                      Text(
                        offer.title,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 15,
                          fontWeight: FontWeight.w800,
                          color: context.abashyaka.textPrimary,
                        ),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        '${offer.businessName} · ${offer.locality ?? offer.city}',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 12,
                          color: context.abashyaka.textSecondary,
                        ),
                      ),
                      if (offer.discountPercent != null) ...[
                        const SizedBox(height: 7),
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 6,
                            vertical: 2,
                          ),
                          decoration: BoxDecoration(
                            color: context.abashyaka.warningSurface,
                            borderRadius: BorderRadius.circular(4),
                          ),
                          child: Text(
                            '${offer.discountPercent}% OFF',
                            style: TextStyle(
                              color: context.abashyaka.warning,
                              fontWeight: FontWeight.w800,
                              fontSize: 12,
                            ),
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
      ),
    );
  }
}

class _OfferImageClipper extends CustomClipper<Path> {
  const _OfferImageClipper();
  @override
  Path getClip(Size size) => Path()
    ..moveTo(0, 0)
    ..lineTo(size.width, 0)
    ..lineTo(size.width - 24, size.height)
    ..lineTo(0, size.height)
    ..close();

  @override
  bool shouldReclip(_OfferImageClipper oldClipper) => false;
}

class _OfferPlaceholder extends StatelessWidget {
  const _OfferPlaceholder();
  @override
  Widget build(BuildContext context) => DecoratedBox(
    decoration: BoxDecoration(
      gradient: LinearGradient(
        colors: context.abashyaka.isDark
            ? [context.abashyaka.cardElevated, context.abashyaka.accentSurface]
            : const [Color(0xFFE5EDFF), Color(0xFFE5F4F1)],
      ),
    ),
    child: Center(
      child: Icon(
        Icons.local_offer_outlined,
        color: context.abashyaka.isDark
            ? context.abashyaka.accentSoft
            : AppTheme.primary,
        size: 42,
      ),
    ),
  );
}

class _BusinessTile extends StatelessWidget {
  const _BusinessTile({
    required this.business,
    required this.onTap,
    this.serviceStyle = false,
  });
  final Business business;
  final VoidCallback onTap;
  final bool serviceStyle;

  @override
  Widget build(BuildContext context) => Material(
    color: context.abashyaka.card,
    borderRadius: BorderRadius.circular(16),
    child: InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(16),
      child: Container(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: context.abashyaka.border),
        ),
        child: Row(
          children: [
            ClipRRect(
              borderRadius: BorderRadius.circular(12),
              child: SizedBox(
                width: serviceStyle ? 88 : 66,
                height: serviceStyle ? 82 : 66,
                child: business.coverPhotoUrl?.isNotEmpty == true
                    ? PremiumNetworkImage(
                        imageUrl: business.coverPhotoUrl!,
                        errorWidget: const _BusinessPlaceholder(),
                      )
                    : const _BusinessPlaceholder(),
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    business.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: Theme.of(context).textTheme.titleMedium
                        ?.copyWith(fontWeight: FontWeight.w700),
                  ),
                  const SizedBox(height: 3),
                  Text(
                    '${business.categoryName ?? business.categorySlug} · ${business.locality ?? business.city ?? ''}',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
                  const SizedBox(height: 6),
                  Row(
                    children: [
                      Icon(
                        serviceStyle || business.isOpenNow
                            ? Icons.circle
                            : Icons.schedule_rounded,
                        size: 11,
                        color: serviceStyle || business.isOpenNow
                            ? context.abashyaka.success
                            : context.abashyaka.textSecondary,
                      ),
                      const SizedBox(width: 5),
                      Text(
                        serviceStyle ? 'Accepting requests' : 'Open now',
                        style: Theme.of(context).textTheme.labelSmall
                            ?.copyWith(color: context.abashyaka.textSecondary),
                      ),
                      if (business.distanceText.isNotEmpty) ...[
                        const SizedBox(width: 10),
                        Icon(
                          Icons.near_me_outlined,
                          size: 12,
                          color: context.abashyaka.textSecondary,
                        ),
                        const SizedBox(width: 3),
                        Text(
                          business.distanceText,
                          style: Theme.of(context).textTheme.labelSmall,
                        ),
                      ],
                    ],
                  ),
                ],
              ),
            ),
            Icon(
              Icons.chevron_right_rounded,
              color: context.abashyaka.textSecondary,
            ),
          ],
        ),
      ),
    ),
  );
}

enum _RailStyle { open, service }

class _NewArrivalCard extends StatelessWidget {
  const _NewArrivalCard({required this.item, required this.onTap});
  final HomeCatalogItem item;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final image = item.imageUrl == null || item.imageUrl!.isEmpty
        ? null
        : apiClient.resolveMediaUrl(item.imageUrl!);
    final price = item.price == null
        ? null
        : item.priceMax != null && item.priceMax != item.price
        ? '₹${item.price!.toStringAsFixed(0)}–₹${item.priceMax!.toStringAsFixed(0)}'
        : '₹${item.price!.toStringAsFixed(0)}';
    final isProduct = item.type == 'product';
    return Material(
      color: context.abashyaka.card,
      borderRadius: BorderRadius.circular(18),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Container(
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(18),
            border: Border.all(color: context.abashyaka.border),
            boxShadow: [
              BoxShadow(
                color: Colors.black.withValues(alpha: 0.03),
                blurRadius: 6,
                offset: const Offset(0, 2),
              ),
            ],
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              SizedBox(
                height: 112,
                width: double.infinity,
                child: Stack(
                  fit: StackFit.expand,
                  children: [
                    image == null
                        ? const _BusinessPlaceholder()
                        : PremiumNetworkImage(
                            imageUrl: image,
                            errorWidget: const _BusinessPlaceholder(),
                          ),
                    Positioned(
                      left: 9,
                      top: 9,
                      child: Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 8,
                          vertical: 4,
                        ),
                        decoration: BoxDecoration(
                          color: isProduct
                              ? context.abashyaka.successSurface
                              : context.abashyaka.warningSurface,
                          borderRadius: BorderRadius.circular(6),
                          border: Border.all(
                            color: isProduct
                                ? context.abashyaka.success.withValues(
                                    alpha: 0.25,
                                  )
                                : context.abashyaka.warning.withValues(
                                    alpha: 0.25,
                                  ),
                            width: 0.8,
                          ),
                        ),
                        child: Text(
                          isProduct ? 'NEW PRODUCT' : 'NEW SERVICE',
                          style: TextStyle(
                            color: isProduct
                                ? context.abashyaka.success
                                : context.abashyaka.warning,
                            fontSize: 9,
                            fontWeight: FontWeight.w800,
                            letterSpacing: .3,
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(12, 9, 12, 10),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      item.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: 14,
                        fontWeight: FontWeight.w800,
                        color: context.abashyaka.textPrimary,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      '${item.businessName} · ${item.locality?.isNotEmpty == true ? item.locality : item.city}',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: 11.5,
                        color: context.abashyaka.textSecondary,
                      ),
                    ),
                    if (price != null) ...[
                      const SizedBox(height: 4),
                      Text(
                        price,
                        style: TextStyle(
                          color: context.abashyaka.success,
                          fontWeight: FontWeight.w800,
                          fontSize: 13.5,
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
  }
}

class _BusinessPlaceholder extends StatelessWidget {
  const _BusinessPlaceholder();
  @override
  Widget build(BuildContext context) => DecoratedBox(
    decoration: BoxDecoration(
      color: context.abashyaka.isDark
          ? context.abashyaka.cardElevated
          : AppTheme.surfaceVariant,
    ),
    child: Center(
      child: Icon(
        Icons.storefront_outlined,
        color: context.abashyaka.isDark
            ? context.abashyaka.accentSoft
            : AppTheme.secondary,
        size: 26,
      ),
    ),
  );
}

class _InlineState extends StatelessWidget {
  const _InlineState({
    required this.icon,
    required this.title,
    required this.message,
    this.action,
  });
  final IconData icon;
  final String title;
  final String message;
  final Widget? action;

  @override
  Widget build(BuildContext context) => Container(
    margin: const EdgeInsets.fromLTRB(20, 0, 20, 18),
    padding: const EdgeInsets.all(18),
    decoration: BoxDecoration(
      color: context.abashyaka.card,
      borderRadius: BorderRadius.circular(16),
      border: Border.all(color: context.abashyaka.border),
    ),
    child: Row(
      children: [
        Container(
          width: 42,
          height: 42,
          decoration: BoxDecoration(
            color: AppTheme.primaryContainer,
            borderRadius: BorderRadius.circular(13),
          ),
          child: Icon(icon, color: AppTheme.primary),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: Theme.of(context).textTheme.titleSmall
                    ?.copyWith(fontWeight: FontWeight.w700),
              ),
              const SizedBox(height: 2),
              Text(message, style: Theme.of(context).textTheme.bodySmall),
              if (action != null)
                Align(alignment: Alignment.centerLeft, child: action!),
            ],
          ),
        ),
      ],
    ),
  );
}

void _showNotificationsSheet(BuildContext context, WidgetRef ref) {
  final notifications = ref.read(inAppNotificationsProvider);
  ref.read(inAppNotificationsProvider.notifier).markAllRead();

  showModalBottomSheet<void>(
    context: context,
    backgroundColor: context.abashyaka.card,
    shape: const RoundedRectangleBorder(
      borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
    ),
    builder: (sheetCtx) {
      return SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(20, 14, 20, 20),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Center(
                child: Container(
                  width: 36,
                  height: 4,
                  decoration: BoxDecoration(
                    color: sheetCtx.abashyaka.border,
                    borderRadius: BorderRadius.circular(2),
                  ),
                ),
              ),
              const SizedBox(height: 16),
              Row(
                children: [
                  Icon(
                    Icons.notifications_active_rounded,
                    color: sheetCtx.abashyaka.accent,
                    size: 22,
                  ),
                  const SizedBox(width: 8),
                  Text(
                    'Notifications',
                    style: TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w800,
                      color: sheetCtx.abashyaka.textPrimary,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 14),
              if (notifications.isEmpty)
                Container(
                  width: double.infinity,
                  padding: const EdgeInsets.all(20),
                  decoration: BoxDecoration(
                    color: sheetCtx.abashyaka.canvas,
                    borderRadius: BorderRadius.circular(16),
                    border: Border.all(color: sheetCtx.abashyaka.border),
                  ),
                  child: Column(
                    children: [
                      Icon(
                        Icons.notifications_none_rounded,
                        size: 36,
                        color: sheetCtx.abashyaka.textSecondary,
                      ),
                      const SizedBox(height: 8),
                      Text(
                        'You\'re all caught up',
                        style: TextStyle(
                          fontSize: 15,
                          fontWeight: FontWeight.w700,
                          color: sheetCtx.abashyaka.textPrimary,
                        ),
                      ),
                      const SizedBox(height: 4),
                      Text(
                        'Order updates, booking alerts, and local offers will appear here.',
                        textAlign: TextAlign.center,
                        style: TextStyle(
                          fontSize: 12.5,
                          color: sheetCtx.abashyaka.textSecondary,
                        ),
                      ),
                    ],
                  ),
                )
              else
                ConstrainedBox(
                  constraints: const BoxConstraints(maxHeight: 320),
                  child: ListView.separated(
                    shrinkWrap: true,
                    itemCount: notifications.length,
                    separatorBuilder: (_, _) => const SizedBox(height: 8),
                    itemBuilder: (_, index) {
                      final item = notifications[index];
                      return Container(
                        padding: const EdgeInsets.all(12),
                        decoration: BoxDecoration(
                          color: sheetCtx.abashyaka.canvas,
                          borderRadius: BorderRadius.circular(14),
                          border: Border.all(color: sheetCtx.abashyaka.border),
                        ),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              item.title,
                              style: TextStyle(
                                fontSize: 14,
                                fontWeight: FontWeight.w700,
                                color: sheetCtx.abashyaka.textPrimary,
                              ),
                            ),
                            const SizedBox(height: 3),
                            Text(
                              item.body,
                              style: TextStyle(
                                fontSize: 12.5,
                                color: sheetCtx.abashyaka.textSecondary,
                              ),
                            ),
                          ],
                        ),
                      );
                    },
                  ),
                ),
            ],
          ),
        ),
      );
    },
  );
}
