import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/models/business.dart';
import 'package:abashyaka_mobile/core/models/customer_order.dart';
import 'package:abashyaka_mobile/core/models/healthcare_models.dart';
import 'package:abashyaka_mobile/core/notifications/notification_provider.dart';
import 'package:abashyaka_mobile/core/providers/app_provider.dart';
import 'package:abashyaka_mobile/core/providers/cart_provider.dart';
import 'package:abashyaka_mobile/core/providers/customer_orders_provider.dart';
import 'package:abashyaka_mobile/core/providers/home_feed_provider.dart';
import 'package:abashyaka_mobile/core/screens/business_detail_screen.dart';
import 'package:abashyaka_mobile/core/screens/customer_cart_screen.dart';
import 'package:abashyaka_mobile/core/screens/order_tracking_screen.dart';
import 'package:abashyaka_mobile/core/screens/explore_screen.dart';
import 'package:abashyaka_mobile/core/screens/doctor_directory_screen.dart';
import 'package:abashyaka_mobile/core/screens/doctor_profile_screen.dart';
import 'package:abashyaka_mobile/core/screens/search_results_screen.dart';
import 'package:abashyaka_mobile/core/screens/universal_search_screen.dart';
import 'package:abashyaka_mobile/core/screens/home_new_near_you_screen.dart';
import 'package:abashyaka_mobile/core/screens/category_destination.dart';
import 'package:abashyaka_mobile/core/screens/grocery_shopping_screen.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';
import 'package:abashyaka_mobile/core/widgets/abashyaka_logo_mark.dart';
import 'package:abashyaka_mobile/core/widgets/category_outline_icon.dart';
import 'package:abashyaka_mobile/core/widgets/skeleton_loader.dart';
import 'package:abashyaka_mobile/core/widgets/discovery_controls.dart';
import 'package:abashyaka_mobile/core/widgets/home_campaign_carousel.dart';
import 'package:abashyaka_mobile/core/widgets/fluid_wave_background.dart';
import 'package:abashyaka_mobile/core/widgets/premium_network_image.dart';
import 'package:abashyaka_mobile/features/location/location_selection_sheet.dart';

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
          (key: 'recommended', visible: true, limit: 10, hideEmpty: true),
          (key: 'trending', visible: true, limit: 10, hideEmpty: true),
          (key: 'buy_again', visible: true, limit: 10, hideEmpty: true),
          (key: 'book_again', visible: true, limit: 10, hideEmpty: true),
          (key: 'recently_viewed', visible: true, limit: 10, hideEmpty: true),
          (key: 'sponsored', visible: true, limit: 10, hideEmpty: true),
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
    // Personalized sections (8C.4): drop businesses already shown above so
    // rails never repeat the same shop.
    List<HomeCatalogItem> dedupCatalog(List<HomeCatalogItem> items) => items
        .where((item) => !usedBusinessIds.contains(item.businessId))
        .toList(growable: false);
    final recommendedItems = dedupCatalog(feedData?.recommended ?? const []);
    final trendingItems = dedupCatalog(feedData?.trending ?? const []);
    // Sponsored items already shown organically (e.g. just viewed) are
    // dropped so the same shop never appears twice on Home; the Sponsored
    // badge/pill still marks every promoted card that remains.
    final recentBusinessIds = (feedData?.recentlyViewed ?? const [])
        .map((item) => item.businessId)
        .toSet();
    final sponsoredItems = (feedData?.sponsored ?? const [])
        .where((item) => !recentBusinessIds.contains(item.businessId))
        .toList(growable: false);
    final cart = ref.watch(cartProvider);
    final ordersState = ref.watch(customerOrdersProvider);
    final activeOrder = ordersState.orders.cast<CustomerOrder?>().firstWhere(
      (o) =>
          o != null &&
          const {
            OrderStatus.placed,
            OrderStatus.accepted,
            OrderStatus.preparing,
            OrderStatus.readyForPickup,
            OrderStatus.outForDelivery,
          }.contains(o.status),
      orElse: () => null,
    );
    final cartSubtotal = cart.subtotalMinor ??
        cart.lines.values.fold<int>(
          0,
          (sum, line) => sum + line.priceHintMinor * line.quantity,
        );
    return Scaffold(
      backgroundColor: context.abashyaka.canvas,
      body: SafeArea(
        child: Stack(
          children: [
            RefreshIndicator(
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
                            UniversalSearchScreen(initialQuery: trimmed),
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
              if (activeOrder != null)
                SliverToBoxAdapter(
                  child: _LiveOrderMiniTracker(
                    order: activeOrder,
                    onTap: () {
                      HapticFeedback.lightImpact();
                      Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) =>
                              OrderTrackingScreen(orderId: activeOrder.id),
                        ),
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
                          loading: () => const _OfferRailSkeleton(),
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
                  'recommended'
                      when !feed.hasValue || recommendedItems.isNotEmpty =>
                    [
                      SliverToBoxAdapter(
                        child: _SectionHeading(
                          title: 'Recommended for you',
                          subtitle: 'Picked for your locality and interests',
                          action: 'See all',
                          onAction: () => _openExplore(context),
                        ),
                      ),
                      _newArrivalsRail(
                        feed,
                        recommendedItems.take(section.limit).toList(),
                        context,
                      ),
                    ],
                  'trending' when !feed.hasValue || trendingItems.isNotEmpty =>
                    [
                      SliverToBoxAdapter(
                        child: _SectionHeading(
                          title: 'Trending nearby',
                          subtitle: 'Popular with neighbours this week',
                          action: 'See all',
                          onAction: () => _openExplore(context),
                        ),
                      ),
                      _newArrivalsRail(
                        feed,
                        trendingItems.take(section.limit).toList(),
                        context,
                      ),
                    ],
                  'buy_again' when (feedData?.buyAgain.isNotEmpty ?? false) => [
                    SliverToBoxAdapter(
                      child: _SectionHeading(
                        title: 'Buy again',
                        subtitle: 'Your previous orders, at current prices',
                      ),
                    ),
                    _newArrivalsRail(
                      feed,
                      (feedData?.buyAgain ?? const <HomeCatalogItem>[])
                          .take(section.limit)
                          .toList(),
                      context,
                    ),
                  ],
                  'book_again' when (feedData?.bookAgain.isNotEmpty ?? false) =>
                    [
                      SliverToBoxAdapter(
                        child: _SectionHeading(
                          title: 'Book again',
                          subtitle: 'Repeat a service you completed before',
                        ),
                      ),
                      _newArrivalsRail(
                        feed,
                        (feedData?.bookAgain ?? const <HomeCatalogItem>[])
                            .take(section.limit)
                            .toList(),
                        context,
                      ),
                    ],
                  'recently_viewed'
                      when (feedData?.recentlyViewed.isNotEmpty ?? false) =>
                    [
                      SliverToBoxAdapter(
                        child: _SectionHeading(
                          title: 'Recently viewed',
                          subtitle: 'Continue exploring',
                        ),
                      ),
                      _newArrivalsRail(
                        feed,
                        (feedData?.recentlyViewed ?? const <HomeCatalogItem>[])
                            .take(section.limit)
                            .toList(),
                        context,
                      ),
                    ],
                  'sponsored' when sponsoredItems.isNotEmpty => [
                    SliverToBoxAdapter(
                      child: _SectionHeading(
                        title: 'Sponsored',
                        subtitle: 'Promoted by local businesses',
                      ),
                    ),
                    _newArrivalsRail(
                      feed,
                      sponsoredItems.take(section.limit).toList(),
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
              SliverToBoxAdapter(
                child: SizedBox(height: cart.itemCount > 0 ? 104 : 28),
              ),
            ],
          ),
        ),
            if (cart.itemCount > 0)
              Positioned(
                left: 16,
                right: 16,
                bottom: 84,
                child: Material(
                  color: AbashyakaColors.signatureTeal,
                  borderRadius: BorderRadius.circular(18),
                  elevation: 8,
                  shadowColor: Colors.black.withValues(alpha: 0.24),
                  child: InkWell(
                    borderRadius: BorderRadius.circular(18),
                    onTap: () {
                      HapticFeedback.lightImpact();
                      Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => const CustomerCartScreen(),
                        ),
                      );
                    },
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 16,
                        vertical: 12,
                      ),
                      child: Row(
                        children: [
                          Container(
                            padding: const EdgeInsets.all(8),
                            decoration: BoxDecoration(
                              color: Colors.white.withValues(alpha: 0.16),
                              borderRadius: BorderRadius.circular(12),
                            ),
                            child: const Icon(
                              Icons.shopping_bag_outlined,
                              color: Colors.white,
                              size: 20,
                            ),
                          ),
                          const SizedBox(width: 12),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                Text(
                                  '${cart.itemCount} item${cart.itemCount == 1 ? '' : 's'} · ₹${(cartSubtotal / 100.0).toStringAsFixed(0)}',
                                  style: const TextStyle(
                                    color: Colors.white,
                                    fontSize: 14,
                                    fontWeight: FontWeight.w800,
                                    fontFeatures:
                                        AbashyakaTypography.tabularFigures,
                                  ),
                                ),
                                if (cart.businessName != null &&
                                    cart.businessName!.isNotEmpty)
                                  Text(
                                    cart.businessName!,
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: TextStyle(
                                      color:
                                          Colors.white.withValues(alpha: 0.85),
                                      fontSize: 11.5,
                                      fontWeight: FontWeight.w500,
                                    ),
                                  ),
                              ],
                            ),
                          ),
                          Container(
                            padding: const EdgeInsets.symmetric(
                              horizontal: 12,
                              vertical: 7,
                            ),
                            decoration: BoxDecoration(
                              color: Colors.white,
                              borderRadius: BorderRadius.circular(12),
                            ),
                            child: const Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                Text(
                                  'View Cart',
                                  style: TextStyle(
                                    color: AbashyakaColors.signatureTeal,
                                    fontSize: 12.5,
                                    fontWeight: FontWeight.w800,
                                  ),
                                ),
                                SizedBox(width: 4),
                                Icon(
                                  Icons.arrow_forward_rounded,
                                  size: 14,
                                  color: AbashyakaColors.signatureTeal,
                                ),
                              ],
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
    loading: () => const SliverToBoxAdapter(child: _BusinessRailSkeleton()),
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
              height: 118,
              child: ListView.separated(
                padding: const EdgeInsets.fromLTRB(20, 0, 20, 18),
                scrollDirection: Axis.horizontal,
                itemCount: items.length,
                separatorBuilder: (_, _) => const SizedBox(width: 12),
                itemBuilder: (context, index) => _StaggeredEntrance(
                  index: index,
                  child: _PressScale(
                    child: SizedBox(
                      width: 340,
                      child: _BusinessTile(
                        business: items[index],
                        serviceStyle: style == _RailStyle.service,
                        onTap: () => Navigator.push(
                          context,
                          MaterialPageRoute(
                            builder: (_) => BusinessDetailScreen(
                              businessId: items[index].id,
                            ),
                          ),
                        ),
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
    loading: () => const SliverToBoxAdapter(child: _NewArrivalRailSkeleton()),
    error: (_, _) => const SliverToBoxAdapter(
      child: _InlineState(
        icon: Icons.wifi_off_rounded,
        title: 'New items could not be loaded',
        message: 'Pull down to retry.',
      ),
    ),
    data: (_) => SliverToBoxAdapter(
      child: items.isEmpty
          ? Padding(
              padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
              child: Row(
                children: [
                  Icon(
                    Icons.auto_awesome_outlined,
                    size: 18,
                    color: context.abashyaka.accent,
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      'New discoveries are on the way — recently published items from approved Cuttack and Jajpur businesses will appear here.',
                      style: TextStyle(
                        fontSize: 12.5,
                        color: context.abashyaka.textSecondary,
                      ),
                    ),
                  ),
                ],
              ),
            )
          : SizedBox(
              height: scaledRailHeight(context, 230),
              child: ListView.separated(
                padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
                scrollDirection: Axis.horizontal,
                itemCount: items.length,
                separatorBuilder: (_, _) => const SizedBox(width: 12),
                itemBuilder: (context, index) {
                  final item = items[index];
                  return _StaggeredEntrance(
                    index: index,
                    child: _PressScale(
                      child: SizedBox(
                        width: 288,
                        child: _NewArrivalCard(
                          item: item,
                          onTap: () => Navigator.push(
                            context,
                            MaterialPageRoute(
                              builder: (_) => item.type == 'doctor'
                                  ? DoctorProfileScreen(doctorId: item.id)
                                  : BusinessDetailScreen(
                                      businessId: item.businessId,
                                      catalogProductId: item.type == 'product'
                                          ? item.id
                                          : null,
                                    ),
                            ),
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
      final raw =
          (data is Map ? data['data'] : null) as List<dynamic>? ?? const [];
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
      padding: const EdgeInsets.fromLTRB(0, 6, 0, 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _SectionHeading(
            title: 'Doctors near you',
            action: 'See all',
            onAction: widget.onTap,
          ),
          const SizedBox(height: 10),
          if (_doctors.isNotEmpty)
            SizedBox(
              height: 158,
              child: ListView.separated(
                padding: const EdgeInsets.symmetric(horizontal: 16),
                scrollDirection: Axis.horizontal,
                itemCount: _doctors.length,
                separatorBuilder: (_, _) => const SizedBox(width: 12),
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
                  return _StaggeredEntrance(
                    index: idx,
                    child: _PressScale(
                      child: InkWell(
                        onTap: () => Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            builder: (_) =>
                                DoctorProfileScreen(doctorId: doc.id),
                          ),
                        ),
                        borderRadius: BorderRadius.circular(16),
                        child: Container(
                          width: 312,
                          padding: const EdgeInsets.all(14),
                          decoration: BoxDecoration(
                            color: context.abashyaka.card,
                            borderRadius: BorderRadius.circular(16),
                            border: Border.all(color: context.abashyaka.border),
                            boxShadow: [
                              BoxShadow(
                                color: Colors.black.withValues(alpha: 0.04),
                                blurRadius: 10,
                                offset: const Offset(0, 3),
                              ),
                            ],
                          ),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            mainAxisAlignment: MainAxisAlignment.spaceBetween,
                            children: [
                              Row(
                                children: [
                                  CircleAvatar(
                                    radius: 22,
                                    backgroundColor:
                                        context.abashyaka.accentSurface,
                                    backgroundImage:
                                        doc.profilePhotoUrl.isNotEmpty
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
                                      crossAxisAlignment:
                                          CrossAxisAlignment.start,
                                      children: [
                                        Text(
                                          doc.fullName,
                                          maxLines: 1,
                                          overflow: TextOverflow.ellipsis,
                                          style: TextStyle(
                                            fontSize: 15.5,
                                            fontWeight: FontWeight.w800,
                                            color:
                                                context.abashyaka.textPrimary,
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
                                        fontSize: 13,
                                        fontWeight: FontWeight.w700,
                                        color: context.abashyaka.accent,
                                      ),
                                    ),
                                  ),
                                  const SizedBox(width: 6),
                                  Container(
                                    padding: const EdgeInsets.symmetric(
                                      horizontal: 14,
                                      vertical: 8,
                                    ),
                                    decoration: BoxDecoration(
                                      color: context.abashyaka.accentSurface,
                                      borderRadius: BorderRadius.circular(999),
                                    ),
                                    child: Text(
                                      'Book',
                                      style: TextStyle(
                                        fontSize: 12,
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
                      ),
                    ),
                  );
                },
              ),
            )
          else
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: InkWell(
                onTap: widget.onTap,
                borderRadius: BorderRadius.circular(16),
                child: Container(
                  padding: const EdgeInsets.all(14),
                  decoration: BoxDecoration(
                    color: context.abashyaka.card,
                    borderRadius: BorderRadius.circular(16),
                    border: Border.all(color: context.abashyaka.border),
                    boxShadow: [
                      BoxShadow(
                        color: Colors.black.withValues(alpha: 0.04),
                        blurRadius: 10,
                        offset: const Offset(0, 3),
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

class _OfferRailSkeleton extends StatelessWidget {
  const _OfferRailSkeleton();

  @override
  Widget build(BuildContext context) => SizedBox(
    height: 154,
    child: ListView.separated(
      padding: const EdgeInsets.symmetric(horizontal: 20),
      scrollDirection: Axis.horizontal,
      physics: const NeverScrollableScrollPhysics(),
      itemCount: 2,
      separatorBuilder: (_, _) => const SizedBox(width: 12),
      itemBuilder: (_, _) => Container(
        width: 344,
        height: 154,
        decoration: BoxDecoration(
          color: context.abashyaka.card,
          borderRadius: BorderRadius.circular(20),
          border: Border.all(color: context.abashyaka.border),
        ),
        padding: const EdgeInsets.all(16),
        child: const Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SkeletonLoader(width: 180, height: 18, radius: 6),
            SizedBox(height: 10),
            SkeletonLoader(width: 240, height: 14, radius: 6),
            Spacer(),
            SkeletonLoader(width: 96, height: 28, radius: 999),
          ],
        ),
      ),
    ),
  );
}

class _BusinessRailSkeleton extends StatelessWidget {
  const _BusinessRailSkeleton();

  @override
  Widget build(BuildContext context) => SizedBox(
    height: 118,
    child: ListView.separated(
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 18),
      scrollDirection: Axis.horizontal,
      physics: const NeverScrollableScrollPhysics(),
      itemCount: 2,
      separatorBuilder: (_, _) => const SizedBox(width: 12),
      itemBuilder: (_, _) => Container(
        width: 340,
        height: 100,
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(
          color: context.abashyaka.card,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: context.abashyaka.border),
        ),
        child: const Row(
          children: [
            SkeletonLoader(width: 76, height: 76, radius: 12),
            SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  SkeletonLoader(width: 150, height: 15, radius: 6),
                  SizedBox(height: 8),
                  SkeletonLoader(width: 200, height: 12, radius: 6),
                  SizedBox(height: 8),
                  SkeletonLoader(width: 120, height: 12, radius: 6),
                ],
              ),
            ),
          ],
        ),
      ),
    ),
  );
}

class _NewArrivalRailSkeleton extends StatelessWidget {
  const _NewArrivalRailSkeleton();

  @override
  Widget build(BuildContext context) => SizedBox(
    height: 230,
    child: ListView.separated(
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
      scrollDirection: Axis.horizontal,
      physics: const NeverScrollableScrollPhysics(),
      itemCount: 2,
      separatorBuilder: (_, _) => const SizedBox(width: 12),
      itemBuilder: (_, _) => Container(
        width: 288,
        height: 210,
        decoration: BoxDecoration(
          color: context.abashyaka.card,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: context.abashyaka.border),
        ),
        child: const Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SkeletonLoader(width: double.infinity, height: 118, radius: 0),
            Padding(
              padding: EdgeInsets.fromLTRB(14, 10, 14, 12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SkeletonLoader(width: 170, height: 15, radius: 6),
                  SizedBox(height: 8),
                  SkeletonLoader(width: 210, height: 12, radius: 6),
                  SizedBox(height: 8),
                  SkeletonLoader(width: 90, height: 14, radius: 6),
                ],
              ),
            ),
          ],
        ),
      ),
    ),
  );
}

/// Staggered fade+rise entrance for rail cards. Honors reduced-motion
/// settings and caps the stagger so late items don't wait long.
class _StaggeredEntrance extends StatefulWidget {
  const _StaggeredEntrance({required this.index, required this.child});

  final int index;
  final Widget child;

  @override
  State<_StaggeredEntrance> createState() => _StaggeredEntranceState();
}

class _StaggeredEntranceState extends State<_StaggeredEntrance>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  late final Animation<double> _fade;
  late final Animation<Offset> _slide;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 380),
    );
    final capped = widget.index.clamp(0, 5);
    final begin = capped * 0.08;
    final curved = CurvedAnimation(
      parent: _controller,
      curve: Interval(
        begin,
        (begin + 0.55).clamp(0.0, 1.0),
        curve: Curves.easeOut,
      ),
    );
    _fade = Tween<double>(begin: 0, end: 1).animate(curved);
    _slide = Tween<Offset>(
      begin: const Offset(0, 0.06),
      end: Offset.zero,
    ).animate(curved);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) _controller.forward();
    });
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (MediaQuery.disableAnimationsOf(context)) {
      return widget.child;
    }
    return FadeTransition(
      opacity: _fade,
      child: SlideTransition(position: _slide, child: widget.child),
    );
  }
}

/// Subtle press/down-scale feedback without hijacking scroll gestures.
/// Uses Listener (not GestureDetector) so horizontal rail scrolling is
/// unaffected; disabled entirely under reduced-motion settings.
class _PressScale extends StatefulWidget {
  const _PressScale({required this.child});

  final Widget child;

  @override
  State<_PressScale> createState() => _PressScaleState();
}

class _PressScaleState extends State<_PressScale> {
  double _scale = 1;

  @override
  Widget build(BuildContext context) {
    final reduceMotion = MediaQuery.disableAnimationsOf(context);
    return Listener(
      onPointerDown: (_) {
        if (!reduceMotion) setState(() => _scale = 0.98);
      },
      onPointerUp: (_) => setState(() => _scale = 1),
      onPointerCancel: (_) => setState(() => _scale = 1),
      child: AnimatedScale(
        scale: _scale,
        duration: const Duration(milliseconds: 120),
        curve: Curves.easeOut,
        child: widget.child,
      ),
    );
  }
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
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: context.abashyaka.border),
          boxShadow: [
            BoxShadow(
              color: Colors.black.withValues(alpha: 0.04),
              blurRadius: 10,
              offset: const Offset(0, 3),
            ),
          ],
        ),
        child: Row(
          children: [
            ClipRRect(
              borderRadius: BorderRadius.circular(12),
              child: SizedBox(
                width: 76,
                height: 76,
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
                        size: 12,
                        color: serviceStyle || business.isOpenNow
                            ? context.abashyaka.success
                            : context.abashyaka.textSecondary,
                      ),
                      const SizedBox(width: 5),
                      Text(
                        serviceStyle ? 'Accepting requests' : 'Open now',
                        style: Theme.of(context).textTheme.labelSmall?.copyWith(
                          fontSize: 12,
                          fontWeight: FontWeight.w600,
                          color: context.abashyaka.textSecondary,
                        ),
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
      borderRadius: BorderRadius.circular(16),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Container(
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(16),
            border: Border.all(color: context.abashyaka.border),
            boxShadow: [
              BoxShadow(
                color: Colors.black.withValues(alpha: 0.04),
                blurRadius: 10,
                offset: const Offset(0, 3),
              ),
            ],
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              SizedBox(
                height: 118,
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
                    // Soft top scrim keeps the badge legible over bright photos.
                    Positioned(
                      left: 0,
                      right: 0,
                      top: 0,
                      height: 44,
                      child: DecoratedBox(
                        decoration: BoxDecoration(
                          gradient: LinearGradient(
                            begin: Alignment.topCenter,
                            end: Alignment.bottomCenter,
                            colors: [
                              Colors.black.withValues(alpha: 0.18),
                              Colors.black.withValues(alpha: 0),
                            ],
                          ),
                        ),
                      ),
                    ),
                    Positioned(
                      left: 10,
                      top: 10,
                      child: Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 10,
                          vertical: 5,
                        ),
                        decoration: BoxDecoration(
                          color: item.sponsored
                              ? context.abashyaka.card.withValues(alpha: 0.92)
                              : isProduct
                              ? context.abashyaka.successSurface
                              : context.abashyaka.warningSurface,
                          borderRadius: BorderRadius.circular(999),
                          border: Border.all(
                            color: item.sponsored
                                ? context.abashyaka.border
                                : isProduct
                                ? context.abashyaka.success.withValues(
                                    alpha: 0.3,
                                  )
                                : context.abashyaka.warning.withValues(
                                    alpha: 0.3,
                                  ),
                            width: 0.8,
                          ),
                        ),
                        child: Text(
                          item.sponsored
                              ? 'Sponsored'
                              : isProduct
                              ? 'NEW PRODUCT'
                              : 'NEW SERVICE',
                          style: TextStyle(
                            color: item.sponsored
                                ? context.abashyaka.textSecondary
                                : isProduct
                                ? context.abashyaka.success
                                : context.abashyaka.warning,
                            fontSize: 10,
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
                padding: const EdgeInsets.fromLTRB(14, 10, 14, 12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      item.name,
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
                      '${item.businessName} · ${item.locality?.isNotEmpty == true ? item.locality : item.city}',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: 12,
                        color: context.abashyaka.textSecondary,
                      ),
                    ),
                    if (price != null) ...[
                      const SizedBox(height: 5),
                      Text(
                        price,
                        style: TextStyle(
                          color: context.abashyaka.success,
                          fontWeight: FontWeight.w900,
                          fontSize: 15,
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

class _LiveOrderMiniTracker extends StatelessWidget {
  const _LiveOrderMiniTracker({required this.order, required this.onTap});

  final CustomerOrder order;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    final (step, label, icon) = switch (order.status) {
      OrderStatus.placed => (1, 'Order Placed · Waiting for store', Icons.receipt_long_rounded),
      OrderStatus.accepted => (2, 'Accepted by store', Icons.check_circle_outline_rounded),
      OrderStatus.preparing => (2, 'Preparing your order', Icons.soup_kitchen_outlined),
      OrderStatus.readyForPickup => (3, 'Ready for rider pickup', Icons.inventory_2_outlined),
      OrderStatus.outForDelivery => (4, 'Out for delivery', Icons.delivery_dining_rounded),
      _ => (1, 'Order in progress', Icons.local_shipping_outlined),
    };

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
      child: Material(
        color: palette.card,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(18),
          side: BorderSide(
            color: AbashyakaColors.signatureTeal.withValues(alpha: 0.35),
          ),
        ),
        child: InkWell(
          borderRadius: BorderRadius.circular(18),
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.all(8),
                      decoration: BoxDecoration(
                        color: AbashyakaColors.signatureTeal.withValues(
                          alpha: palette.isDark ? 0.22 : 0.12,
                        ),
                        borderRadius: BorderRadius.circular(10),
                      ),
                      child: Icon(icon, size: 18, color: palette.accent),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            label,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              fontSize: 13.5,
                              fontWeight: FontWeight.w800,
                              color: palette.textPrimary,
                            ),
                          ),
                          const SizedBox(height: 1),
                          Text(
                            '${order.businessName}${order.etaMinutes > 0 ? ' · Est. ${order.etaMinutes} min' : ''}',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              fontSize: 11.5,
                              color: palette.textSecondary,
                            ),
                          ),
                        ],
                      ),
                    ),
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 10,
                        vertical: 5,
                      ),
                      decoration: BoxDecoration(
                        color: AbashyakaColors.signatureTeal,
                        borderRadius: BorderRadius.circular(20),
                      ),
                      child: const Text(
                        'Track',
                        style: TextStyle(
                          color: Colors.white,
                          fontSize: 11.5,
                          fontWeight: FontWeight.w800,
                        ),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                Row(
                  children: [
                    for (int i = 1; i <= 4; i++) ...[
                      Expanded(
                        child: AnimatedContainer(
                          duration: const Duration(milliseconds: 280),
                          height: 4,
                          decoration: BoxDecoration(
                            color: i <= step
                                ? AbashyakaColors.signatureTeal
                                : palette.border,
                            borderRadius: BorderRadius.circular(4),
                          ),
                        ),
                      ),
                      if (i < 4) const SizedBox(width: 5),
                    ],
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
