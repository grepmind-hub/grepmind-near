import 'dart:async';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';
import 'package:intl/intl.dart';
import 'package:abashyaka_mobile/core/l10n/service_strings.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/providers/app_provider.dart';
import 'package:abashyaka_mobile/core/screens/merchant_catalog_screen.dart';
import 'package:abashyaka_mobile/core/screens/merchant_earnings_screen.dart';
import 'package:abashyaka_mobile/core/screens/merchant_healthcare_screen.dart';
import 'package:abashyaka_mobile/core/screens/merchant_hours_coverage_screen.dart';
import 'package:abashyaka_mobile/core/screens/merchant_platform_orders_screen.dart';
import 'package:abashyaka_mobile/core/screens/merchant_registration_screen.dart';
import 'package:abashyaka_mobile/core/screens/notifications_inbox_screen.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';
import 'package:abashyaka_mobile/core/widgets/abashyaka_wave_header.dart';
import 'package:abashyaka_mobile/core/widgets/premium_card.dart';
import 'package:abashyaka_mobile/core/widgets/fluid_wave_painter.dart';
import 'package:abashyaka_mobile/core/widgets/premium_network_image.dart';
import 'package:abashyaka_mobile/core/widgets/shimmer_skeleton.dart';

/// Merchant Workspace Screen - Main dashboard for business owners.
/// Shows business profile, service requests, and management tools.
class MerchantWorkspaceScreen extends ConsumerStatefulWidget {
  const MerchantWorkspaceScreen({super.key});

  @override
  ConsumerState<MerchantWorkspaceScreen> createState() =>
      _MerchantWorkspaceScreenState();
}

class _MerchantWorkspaceScreenState
    extends ConsumerState<MerchantWorkspaceScreen>
    with SingleTickerProviderStateMixin {
  late final TabController _tabController;
  List<Map<String, dynamic>> _platformOrders = const [];
  String? _loadedOrdersBusinessId;
  bool _updatingStoreStatus = false;
  String? _acceptingOrderId;
  int _unreadNotificationsCount = 0;
  final Set<String> _seenPendingOrderIds = {};
  bool _initialOrdersLoaded = false;
  Timer? _ordersPollTimer;

  String _t(String key) => ServiceStrings.t(resolveServiceLocale(ref), key);

  Future<void> _loadPlatformOrders(
    String businessId, {
    bool force = false,
  }) async {
    if (businessId.isEmpty || (!force && _loadedOrdersBusinessId == businessId)) {
      return;
    }
    _loadedOrdersBusinessId = businessId;
    _ordersPollTimer ??= Timer.periodic(
      const Duration(seconds: 20),
      (_) {
        if (mounted) {
          _loadPlatformOrders(businessId, force: true);
        }
      },
    );
    try {
      final res = await apiClient.dio.get<Map<String, dynamic>>(
        '/merchant/businesses/$businessId/platform-orders',
      );
      final raw = res.data?['data'] as List<dynamic>? ?? const [];
      final loaded = raw.whereType<Map<String, dynamic>>().toList(
        growable: false,
      );
      final incomingPendingIds = loaded
          .where(
            (o) =>
                o['status'] == 'placed' || o['status'] == 'awaiting_response',
          )
          .map((o) => o['id']?.toString() ?? '')
          .where((id) => id.isNotEmpty)
          .toSet();
      final hasBrandNewOrder = _initialOrdersLoaded &&
          incomingPendingIds.any((id) => !_seenPendingOrderIds.contains(id));
      _seenPendingOrderIds.addAll(incomingPendingIds);
      _initialOrdersLoaded = true;
      if (hasBrandNewOrder) {
        SystemSound.play(SystemSoundType.alert);
        HapticFeedback.heavyImpact();
      }
      if (!mounted) return;
      setState(() {
        _platformOrders = loaded;
      });
    } catch (_) {
      // Keep zero fallback if orders fail to load.
    }
    await _loadUnreadNotifications(businessId);
  }

  Future<void> _loadUnreadNotifications(String businessId) async {
    if (businessId.isEmpty) return;
    try {
      final res = await apiClient.dio.get<Map<String, dynamic>>(
        '/notifications',
        queryParameters: {'business_id': businessId},
      );
      final raw = res.data?['data'] as List<dynamic>? ?? const [];
      final unread = raw
          .whereType<Map<String, dynamic>>()
          .where((n) => n['is_read'] != true)
          .length;
      if (mounted) {
        setState(() => _unreadNotificationsCount = unread);
      }
    } catch (_) {}
  }

  Future<void> _quickAcceptOrder(String businessId, String orderId) async {
    if (businessId.isEmpty || orderId.isEmpty || _acceptingOrderId != null) {
      return;
    }
    HapticFeedback.mediumImpact();
    setState(() => _acceptingOrderId = orderId);
    try {
      await apiClient.post(
        '/merchant/businesses/$businessId/platform-orders/$orderId/accept',
      );
      _loadedOrdersBusinessId = null;
      await _loadPlatformOrders(businessId);
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Order accepted! Moving to Preparing.')),
      );
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Unable to accept order right now.')),
      );
    } finally {
      if (mounted) setState(() => _acceptingOrderId = null);
    }
  }

  @override
  void initState() {
    super.initState();
    _tabController = TabController(length: 3, vsync: this);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      ref.read(merchantProvider.notifier).loadRequests();
      ref.read(merchantProfileProvider('').notifier).load();
      ref.read(merchantAnalyticsProvider.notifier).load();
    });
  }

  @override
  void dispose() {
    _ordersPollTimer?.cancel();
    _tabController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final merchantState = ref.watch(merchantProvider);
    final profileState = ref.watch(merchantProfileProvider(''));
    final analyticsState = ref.watch(merchantAnalyticsProvider);

    final businessId = profileState.profile?['id']?.toString() ?? '';
    if (businessId.isNotEmpty && _loadedOrdersBusinessId != businessId) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        _loadPlatformOrders(businessId);
      });
    }
    final palette = context.abashyaka;
    final businessTitle = (profileState.profile?['business_name'] ??
            profileState.profile?['name'])
        ?.toString()
        .trim();
    final businessCity = profileState.profile?['city']?.toString().trim();
    final businessLocality =
        profileState.profile?['locality']?.toString().trim();
    final locationLabel = [
      if (businessLocality != null && businessLocality.isNotEmpty)
        businessLocality,
      if (businessCity != null && businessCity.isNotEmpty) businessCity,
    ].join(', ');

    return Scaffold(
      backgroundColor: palette.canvas,
      body: Column(
        children: [
          AbashyakaWaveHeader(
            title: 'Merchant Workspace',
            subtitle: (businessTitle != null && businessTitle.isNotEmpty)
                ? 'Merchant Workspace · $businessTitle'
                : 'Merchant Workspace · Manage your store',
            variant: FluidWaveVariant.discovery,
            showBilingualBrand: true,
            locationLabel: locationLabel.isNotEmpty ? locationLabel : null,
            actions: [
              Stack(
                clipBehavior: Clip.none,
                children: [
                  AbashyakaWaveActionButton(
                    icon: _unreadNotificationsCount > 0
                        ? Icons.notifications_active_rounded
                        : Icons.notifications_none_rounded,
                    tooltip: 'Notifications',
                    onPressed: () async {
                      await Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => NotificationsInboxScreen(
                            businessId: businessId,
                            title: 'Merchant Notifications',
                            variant: FluidWaveVariant.merchant,
                          ),
                        ),
                      );
                      await _loadUnreadNotifications(businessId);
                    },
                  ),
                  if (_unreadNotificationsCount > 0)
                    Positioned(
                      top: 6,
                      right: 6,
                      child: Container(
                        width: 8,
                        height: 8,
                        decoration: const BoxDecoration(
                          color: AbashyakaColors.saffronOrange,
                          shape: BoxShape.circle,
                        ),
                      ),
                    ),
                ],
              ),
              AbashyakaWaveActionButton(
                icon: Icons.refresh_outlined,
                tooltip: 'Refresh',
                onPressed: () {
                  ref.read(merchantProvider.notifier).loadRequests();
                  ref.read(merchantProfileProvider('').notifier).load();
                  ref.read(merchantAnalyticsProvider.notifier).load();
                  _loadUnreadNotifications(businessId);
                },
              ),
            ],
          ),
          Material(
            color: palette.card,
            child: TabBar(
              controller: _tabController,
              indicatorColor: palette.accent,
              labelColor: palette.accent,
              unselectedLabelColor: palette.textSecondary,
              indicatorWeight: 3,
              tabs: const [
                Tab(icon: Icon(Icons.dashboard_outlined), text: 'Dashboard'),
                Tab(icon: Icon(Icons.request_quote_outlined), text: 'Requests'),
                Tab(icon: Icon(Icons.store_outlined), text: 'Profile'),
              ],
            ),
          ),
          Expanded(
            child: TabBarView(
              controller: _tabController,
              children: [
                _buildDashboardTab(merchantState, analyticsState),
                _buildRequestsTab(merchantState),
                _buildProfileTab(profileState),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildDashboardTab(
    MerchantRequestState state,
    MerchantAnalyticsState analytics,
  ) {
    if (state.isLoading) {
      return const AbashyakaDashboardSkeleton();
    }
    if (state.error != null) {
      return _buildErrorState(
        state.error!,
        () => ref.read(merchantProvider.notifier).loadRequests(),
      );
    }

    final profileState = ref.watch(merchantProfileProvider(''));
    final categorySlug =
        (profileState.profile?['category_slug']?.toString() ?? '')
            .toLowerCase();
    final isCommerceCategory =
        categorySlug.contains('grocery') ||
        categorySlug.contains('supermarket') ||
        categorySlug.contains('food') ||
        categorySlug.contains('restaurant') ||
        categorySlug.contains('pharmacy') ||
        categorySlug.contains('retail') ||
        _platformOrders.isNotEmpty;

    final pendingCount = isCommerceCategory
        ? _platformOrders
              .where(
                (o) =>
                    o['status'] == 'placed' ||
                    o['status'] == 'awaiting_response',
              )
              .length
        : state.items.where((r) => r.status == 'requested').length;
    final acceptedCount = isCommerceCategory
        ? _platformOrders
              .where(
                (o) => const {
                  'accepted',
                  'preparing',
                  'ready_for_pickup',
                  'out_for_delivery',
                }.contains(o['status']),
              )
              .length
        : state.items.where((r) => r.status == 'accepted').length;
    final completedCount = isCommerceCategory
        ? _platformOrders.where((o) => o['status'] == 'delivered').length
        : state.items.where((r) => r.status == 'completed').length;

    final sectionLabel = isCommerceCategory
        ? (categorySlug.contains('grocery') ||
                  categorySlug.contains('supermarket')
              ? 'Grocery orders'
              : categorySlug.contains('food') ||
                    categorySlug.contains('restaurant')
              ? 'Food orders'
              : 'Store orders')
        : 'Service requests';

    final businessId = profileState.profile?['id']?.toString() ?? '';
    final isAcceptingOrders =
        profileState.profile?['is_accepting_orders'] as bool? ?? true;
    final isOpenNow =
        profileState.profile?['is_open_now'] as bool? ?? false;

    final pendingOrders = _platformOrders
        .where(
          (o) =>
              o['status'] == 'placed' || o['status'] == 'awaiting_response',
        )
        .toList(growable: false);

    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(
        kScreenPadding,
        kScreenPadding,
        kScreenPadding,
        96,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (pendingOrders.isNotEmpty && businessId.isNotEmpty) ...[
            Builder(
              builder: (context) {
                final first = pendingOrders.first;
                final orderId = first['id']?.toString() ?? '';
                final refCode =
                    first['reference_code']?.toString().trim() ?? '';
                final orderLabel =
                    refCode.isNotEmpty ? '#$refCode' : 'New Order';
                final totalVal = (first['grand_total'] as num?)?.toDouble();
                final payment =
                    (first['payment_method']?.toString() ?? '').toUpperCase();
                final payLabel = payment.contains('CASH') ? 'COD' : 'UPI';
                final isAccepting = _acceptingOrderId == orderId;

                return Container(
                  margin: const EdgeInsets.only(bottom: 14),
                  padding: const EdgeInsets.all(16),
                  decoration: BoxDecoration(
                    gradient: const LinearGradient(
                      colors: [Color(0xFFEA580C), Color(0xFFF97316)],
                      begin: Alignment.topLeft,
                      end: Alignment.bottomRight,
                    ),
                    borderRadius: BorderRadius.circular(18),
                    boxShadow: [
                      BoxShadow(
                        color: const Color(0xFFEA580C).withValues(alpha: 0.28),
                        blurRadius: 14,
                        offset: const Offset(0, 6),
                      ),
                    ],
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Container(
                            padding: const EdgeInsets.all(8),
                            decoration: BoxDecoration(
                              color: Colors.white.withValues(alpha: 0.2),
                              borderRadius: BorderRadius.circular(10),
                            ),
                            child: const Icon(
                              Icons.notifications_active_rounded,
                              color: Colors.white,
                              size: 20,
                            ),
                          ),
                          const SizedBox(width: 10),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  pendingOrders.length == 1
                                      ? 'Urgent: New Order $orderLabel'
                                      : '${pendingOrders.length} New Orders Waiting',
                                  style: const TextStyle(
                                    color: Colors.white,
                                    fontSize: 15,
                                    fontWeight: FontWeight.w800,
                                  ),
                                ),
                                const SizedBox(height: 2),
                                Text(
                                  '${totalVal != null ? '₹${totalVal.toStringAsFixed(0)} · ' : ''}$payLabel · Tap Accept to start preparing',
                                  style: TextStyle(
                                    color: Colors.white.withValues(alpha: 0.92),
                                    fontSize: 12,
                                    fontWeight: FontWeight.w600,
                                    fontFeatures:
                                        AbashyakaTypography.tabularFigures,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 12),
                      Row(
                        children: [
                          Expanded(
                            flex: 2,
                            child: FilledButton.icon(
                              onPressed: isAccepting
                                  ? null
                                  : () => _quickAcceptOrder(businessId, orderId),
                              style: FilledButton.styleFrom(
                                backgroundColor: Colors.white,
                                foregroundColor: const Color(0xFFC2410C),
                                shape: RoundedRectangleBorder(
                                  borderRadius: BorderRadius.circular(12),
                                ),
                                padding: const EdgeInsets.symmetric(
                                  vertical: 10,
                                ),
                              ),
                              icon: isAccepting
                                  ? const SizedBox(
                                      width: 16,
                                      height: 16,
                                      child: CircularProgressIndicator(
                                        strokeWidth: 2,
                                      ),
                                    )
                                  : const Icon(
                                      Icons.check_circle_outline_rounded,
                                      size: 18,
                                    ),
                              label: Text(
                                isAccepting ? 'Accepting...' : 'Accept Order',
                                style: const TextStyle(
                                  fontWeight: FontWeight.w800,
                                ),
                              ),
                            ),
                          ),
                          const SizedBox(width: 10),
                          Expanded(
                            child: OutlinedButton(
                              onPressed: () {
                                Navigator.push(
                                  context,
                                  MaterialPageRoute(
                                    builder: (_) =>
                                        const MerchantPlatformOrdersScreen(),
                                  ),
                                );
                              },
                              style: OutlinedButton.styleFrom(
                                foregroundColor: Colors.white,
                                side: BorderSide(
                                  color: Colors.white.withValues(alpha: 0.7),
                                ),
                                shape: RoundedRectangleBorder(
                                  borderRadius: BorderRadius.circular(12),
                                ),
                                padding: const EdgeInsets.symmetric(
                                  vertical: 10,
                                ),
                              ),
                              child: const Text(
                                'View All',
                                style: TextStyle(fontWeight: FontWeight.w700),
                              ),
                            ),
                          ),
                        ],
                      ),
                    ],
                  ),
                );
              },
            ),
          ],
          // Welcome header
          PremiumCard(
            child: Row(
              children: [
                Container(
                  width: 56,
                  height: 56,
                  decoration: BoxDecoration(
                    color: AbashyakaColors.signatureTeal.withValues(
                      alpha: context.abashyaka.isDark ? 0.22 : 0.12,
                    ),
                    borderRadius: BorderRadius.circular(16),
                    border: Border.all(
                      color: AbashyakaColors.signatureTeal.withValues(
                        alpha: 0.28,
                      ),
                    ),
                  ),
                  child: Icon(
                    Icons.store_outlined,
                    color: context.abashyaka.accent,
                    size: 30,
                  ),
                ),
                const SizedBox(width: 16),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        ((profileState.profile?['business_name'] ??
                                    profileState.profile?['name'])
                                ?.toString()
                                .trim()
                                .isNotEmpty ==
                            true)
                            ? (profileState.profile?['business_name'] ??
                                    profileState.profile?['name'])
                                .toString()
                                .trim()
                            : 'Welcome, Merchant',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 19,
                          fontWeight: FontWeight.w800,
                          color: context.abashyaka.textPrimary,
                        ),
                      ),
                      const SizedBox(height: 4),
                      Text(
                        isCommerceCategory
                            ? 'Manage your store, orders & catalog'
                            : 'Manage your business and service requests',
                        style: TextStyle(
                          fontSize: 14,
                          color: context.abashyaka.textSecondary,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),

          if (businessId.isNotEmpty) ...[
            const SizedBox(height: 12),
            PremiumCard(
              child: Row(
                children: [
                  Container(
                    width: 44,
                    height: 44,
                    decoration: BoxDecoration(
                      color: (isAcceptingOrders
                              ? AbashyakaColors.success
                              : AbashyakaColors.warning)
                          .withValues(alpha: 0.14),
                      borderRadius: BorderRadius.circular(12),
                    ),
                    child: Icon(
                      isAcceptingOrders
                          ? Icons.storefront_rounded
                          : Icons.pause_circle_outline_rounded,
                      color: isAcceptingOrders
                          ? AbashyakaColors.success
                          : AbashyakaColors.warning,
                      size: 24,
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          isAcceptingOrders
                              ? 'Store Open for Orders'
                              : 'Store Paused (Closed)',
                          style: TextStyle(
                            fontSize: 15,
                            fontWeight: FontWeight.w700,
                            color: context.abashyaka.textPrimary,
                          ),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          !isAcceptingOrders
                              ? 'New orders are paused until you switch back on'
                              : (isOpenNow
                                    ? 'Live now — customers can place orders'
                                    : 'Enabled — active during your scheduled hours'),
                          style: TextStyle(
                            fontSize: 12,
                            color: context.abashyaka.textSecondary,
                          ),
                        ),
                      ],
                    ),
                  ),
                  if (_updatingStoreStatus)
                    const SizedBox(
                      width: 24,
                      height: 24,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  else
                    Switch.adaptive(
                      value: isAcceptingOrders,
                      activeThumbColor: AbashyakaColors.success,
                      onChanged: (val) async {
                        HapticFeedback.lightImpact();
                        setState(() => _updatingStoreStatus = true);
                        final ok = await ref
                            .read(merchantProfileProvider('').notifier)
                            .setAcceptingOrders(businessId, val);
                        if (!mounted) return;
                        setState(() => _updatingStoreStatus = false);
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(
                            content: Text(
                              ok
                                  ? (val
                                        ? 'Store is now open for orders'
                                        : 'Store paused — no new orders will be assigned')
                                  : 'Unable to update store availability',
                            ),
                          ),
                        );
                      },
                    ),
                ],
              ),
            ),
          ],

          _sectionTitle(sectionLabel),
          Row(
            children: [
              Expanded(
                child: _statCard(
                  isCommerceCategory ? 'New' : 'Pending',
                  pendingCount.toString(),
                  AppTheme.warning,
                  AppTheme.warningContainer,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: _statCard(
                  isCommerceCategory ? 'Preparing' : 'Accepted',
                  acceptedCount.toString(),
                  AppTheme.success,
                  AppTheme.successContainer,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: _statCard(
                  isCommerceCategory ? 'Delivered' : 'Completed',
                  completedCount.toString(),
                  AppTheme.coral,
                  AppTheme.merchantCoralLight,
                ),
              ),
            ],
          ),
          if (!isCommerceCategory) ...[
            const SizedBox(height: 12),
            Row(
              children: [
                Expanded(
                  child: _statCard(
                    _t('m_needs_quote'),
                    state.items
                        .where(
                          (r) =>
                              r.status == 'inspection_completed' ||
                              r.status == 'quotation_rejected',
                        )
                        .length
                        .toString(),
                    AppTheme.primary,
                    AppTheme.primaryContainer,
                    key: Key('merchant_kpi_needs_quote'),
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: _statCard(
                    _t('m_awaiting_approval'),
                    state.items
                        .where((r) => r.status == 'quotation_submitted')
                        .length
                        .toString(),
                    AppTheme.secondary,
                    AppTheme.secondaryContainer,
                    key: Key('merchant_kpi_awaiting_approval'),
                  ),
                ),
              ],
            ),
          ],
          const SizedBox(height: 20),

          _sectionTitle('Customer views · Last 30 days'),
          Row(
            children: [
              Expanded(
                child: _viewMetricCard(
                  title: 'Business profile',
                  value: analytics.isLoading
                      ? null
                      : analytics.error == null
                      ? analytics.profileViews30d
                      : null,
                  icon: Icons.storefront_outlined,
                  color: AppTheme.coral,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: _viewMetricCard(
                  title: 'Product catalog',
                  value: analytics.isLoading
                      ? null
                      : analytics.error == null
                      ? analytics.productCatalogViews30d
                      : null,
                  icon: Icons.inventory_2_outlined,
                  color: AppTheme.coralDark,
                ),
              ),
            ],
          ),
          if (analytics.error != null) ...[
            const SizedBox(height: 8),
            TextButton.icon(
              onPressed: () =>
                  ref.read(merchantAnalyticsProvider.notifier).load(),
              icon: const Icon(Icons.refresh, size: 18),
              label: const Text('Views unavailable · Retry'),
            ),
          ] else ...[
            const SizedBox(height: 8),
            Text(
              'Unique signed-in customer views. Repeat visits count once per day.',
              style: TextStyle(
                fontSize: 12,
                color: context.abashyaka.textSecondary,
              ),
            ),
          ],
          const SizedBox(height: 20),

          // Quick actions — compact 3-column grid
          _sectionTitle('Quick Actions'),
          GridView.count(
            crossAxisCount: 3,
            shrinkWrap: true,
            physics: const NeverScrollableScrollPhysics(),
            mainAxisSpacing: 10,
            crossAxisSpacing: 10,
            childAspectRatio: 1.02,
            children: [
              _actionButton(
                Icons.request_quote_outlined,
                'View Requests',
                AbashyakaColors.signatureTeal,
                () => _tabController.animateTo(1),
                key: const Key('merchant_view_requests'),
              ),
              _actionButton(
                Icons.edit_outlined,
                'Edit Profile',
                AbashyakaColors.signatureTeal,
                () => _tabController.animateTo(2),
                key: const Key('merchant_edit_profile'),
              ),
              _actionButton(
                Icons.inventory_2_outlined,
                'Manage Catalog',
                AbashyakaColors.signatureTeal,
                () => Navigator.push(
                  context,
                  MaterialPageRoute(
                    builder: (_) => const MerchantCatalogScreen(),
                  ),
                ),
              ),
              _actionButton(
                Icons.add_circle_outline,
                '+ Add Item',
                AbashyakaColors.saffronOrange,
                () => Navigator.push(
                  context,
                  MaterialPageRoute(
                    builder: (_) => const MerchantCatalogScreen(),
                  ),
                ),
              ),
              _actionButton(
                Icons.schedule,
                'Hours & Coverage',
                AbashyakaColors.signatureTeal,
                () => Navigator.push(
                  context,
                  MaterialPageRoute(
                    builder: (_) => const MerchantHoursCoverageScreen(),
                  ),
                ),
              ),
              _actionButton(
                Icons.radar,
                'Service Radius',
                AbashyakaColors.signatureTeal,
                () => Navigator.push(
                  context,
                  MaterialPageRoute(
                    builder: (_) => const MerchantHoursCoverageScreen(),
                  ),
                ),
              ),
              _actionButton(
                Icons.medical_services_outlined,
                'Visiting Doctors',
                AbashyakaColors.signatureTeal,
                () => Navigator.push(
                  context,
                  MaterialPageRoute(
                    builder: (_) => const MerchantHealthcareScreen(),
                  ),
                ),
              ),
              _actionButton(
                Icons.payments_outlined,
                'Earnings & Payouts',
                AbashyakaColors.signatureTeal,
                () => Navigator.push(
                  context,
                  MaterialPageRoute(
                    builder: (_) => const MerchantEarningsScreen(),
                  ),
                ),
                key: const Key('merchant_earnings_action'),
              ),
              _actionButton(
                Icons.account_balance_outlined,
                'Bank Beneficiary',
                AbashyakaColors.signatureTeal,
                () => Navigator.push(
                  context,
                  MaterialPageRoute(
                    builder: (_) => const MerchantEarningsScreen(),
                  ),
                ),
                key: const Key('merchant_beneficiary_action'),
              ),
            ],
          ),
          const SizedBox(height: 24),

          // Recent requests preview
          if (state.items.isNotEmpty) ...[
            _sectionTitle('Recent Requests'),
            ...state.items.take(3).map((r) => _requestItem(r)),
          ] else ...[
            const SizedBox(height: 20),
            Center(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Icon(
                    Icons.inbox_outlined,
                    size: 48,
                    color: AppTheme.hintText,
                  ),
                  const SizedBox(height: 16),
                  Text(
                    'No service requests yet',
                    style: TextStyle(
                      fontSize: 16,
                      fontWeight: FontWeight.w700,
                      color: context.abashyaka.textPrimary,
                    ),
                  ),
                  const SizedBox(height: 8),
                  Text(
                    'Customers will send service requests here',
                    style: TextStyle(
                      fontSize: 14,
                      color: context.abashyaka.textSecondary,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildRequestsTab(MerchantRequestState state) {
    if (state.isLoading) {
      return const AbashyakaDashboardSkeleton();
    }
    if (state.error != null) {
      return _buildErrorState(
        state.error!,
        () => ref.read(merchantProvider.notifier).loadRequests(),
      );
    }

    return RefreshIndicator(
      onRefresh: () => ref.read(merchantProvider.notifier).loadRequests(),
      child: state.items.isEmpty
          ? Center(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Icon(
                    Icons.inbox_outlined,
                    size: 64,
                    color: AppTheme.hintText,
                  ),
                  const SizedBox(height: 16),
                  Text(
                    'No service requests',
                    style: TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w700,
                      color: context.abashyaka.textPrimary,
                    ),
                  ),
                  const SizedBox(height: 8),
                  Text(
                    'Customers will send service requests here',
                    style: TextStyle(color: context.abashyaka.textSecondary),
                  ),
                ],
              ),
            )
          : ListView.builder(
              padding: const EdgeInsets.all(kScreenPadding),
              itemCount: state.items.length,
              itemBuilder: (_, i) {
                final r = state.items[i];
                return _requestCard(r);
              },
            ),
    );
  }

  Widget _buildProfileTab(MerchantProfileState state) {
    if (state.isLoading) {
      return const AbashyakaDashboardSkeleton();
    }
    if (state.error != null) {
      return _buildErrorState(
        state.error!,
        () => ref.read(merchantProfileProvider('').notifier).load(),
      );
    }

    final profile = state.profile ?? {};
    final canEditProfile = profile['can_edit_profile'] != false;
    final address = [
      _extractString(profile['address_text']),
      _extractString(profile['city']),
    ].where((part) => part.isNotEmpty).join(', ');

    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(
        kScreenPadding,
        kScreenPadding,
        kScreenPadding,
        96,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Profile header
          Center(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                ClipRRect(
                  borderRadius: BorderRadius.circular(45),
                  child: SizedBox(
                    width: 90,
                    height: 90,
                    child: _extractString(profile['cover_photo_url']).isNotEmpty
                        ? PremiumNetworkImage(
                            imageUrl: _extractString(
                              profile['cover_photo_url'],
                            ),
                            errorWidget: const _MerchantProfilePlaceholder(),
                          )
                        : const _MerchantProfilePlaceholder(),
                  ),
                ),
                const SizedBox(height: 16),
                Text(
                  _extractString(profile['name']).isEmpty
                      ? 'My Business'
                      : _extractString(profile['name']),
                  style: TextStyle(
                    fontSize: 22,
                    fontWeight: FontWeight.w700,
                    color: context.abashyaka.textPrimary,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  _extractString(profile['category_name']).isNotEmpty
                      ? _extractString(profile['category_name'])
                      : _extractString(profile['category_slug']).isEmpty
                      ? 'Business'
                      : _extractString(profile['category_slug']),
                  style: TextStyle(
                    fontSize: 14,
                    color: context.abashyaka.textSecondary,
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 24),

          // Profile info
          _sectionTitle('Business Information'),
          PremiumCard(
            padding: const EdgeInsets.all(18),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                _profileRow('Business Name', _extractString(profile['name'])),
                const Divider(),
                _profileRow(
                  'Description',
                  _extractString(profile['description']),
                ),
                const Divider(),
                _profileRow('Address', address),
                const Divider(),
                _profileRow('Phone', _extractString(profile['phone_e164'])),
                const Divider(),
                _profileRow('Status', _extractString(profile['status'])),
                const Divider(),
                _profileRow(
                  'Verification',
                  _extractString(profile['verification_status']),
                ),
              ],
            ),
          ),
          const SizedBox(height: 24),

          // Actions
          if (canEditProfile)
            SizedBox(
              width: double.infinity,
              height: 52,
              child: ElevatedButton.icon(
                key: Key('merchant_edit_business_profile'),
                icon: const Icon(Icons.edit_outlined),
                style: ElevatedButton.styleFrom(
                  backgroundColor: AbashyakaColors.signatureTeal,
                  foregroundColor: AbashyakaColors.pureWhite,
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(14),
                  ),
                ),
                onPressed: () => _showEditProfileDialog(profile),
                label: const Text('Edit Business Profile'),
              ),
            )
          else
            Padding(
              padding: const EdgeInsets.only(bottom: 12),
              child: Text(
                'Only the business owner can edit this profile.',
                style: TextStyle(color: context.abashyaka.textSecondary),
              ),
            ),
          const SizedBox(height: 12),
          SizedBox(
            width: double.infinity,
            height: 52,
            child: OutlinedButton.icon(
              icon: const Icon(Icons.schedule),
              label: const Text('Operating Hours & Service Coverage'),
              style: OutlinedButton.styleFrom(
                foregroundColor: AppTheme.coral,
                side: const BorderSide(color: AppTheme.coral, width: 1.5),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(14),
                ),
              ),
              onPressed: () => Navigator.push(
                context,
                MaterialPageRoute(
                  builder: (_) => const MerchantHoursCoverageScreen(),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _viewMetricCard({
    required String title,
    required int? value,
    required IconData icon,
    required Color color,
  }) {
    return PremiumCard(
      borderColor: color.withValues(alpha: 0.2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 40,
            height: 40,
            decoration: BoxDecoration(
              color: color.withValues(alpha: 0.1),
              borderRadius: BorderRadius.circular(12),
            ),
            child: Icon(icon, color: color, size: 22),
          ),
          const SizedBox(height: 12),
          Text(
            value?.toString() ?? '—',
            key: Key(
              'merchant_view_metric_${title.toLowerCase().replaceAll(' ', '_')}',
            ),
            style: TextStyle(
              fontSize: 25,
              fontWeight: FontWeight.w800,
              color: context.abashyaka.textPrimary,
              height: 1.1,
            ),
          ),
          const SizedBox(height: 4),
          Text(
            title,
            style: TextStyle(
              fontSize: 13,
              fontWeight: FontWeight.w600,
              color: context.abashyaka.textSecondary,
            ),
          ),
        ],
      ),
    );
  }

  Widget _statCard(
    String label,
    String value,
    Color color,
    Color containerColor, {
    Key? key,
    IconData? icon,
  }) {
    final palette = context.abashyaka;
    final resolvedIcon = icon ??
        switch (label) {
          'New' || 'Pending' => Icons.mark_email_unread_outlined,
          'Preparing' || 'Accepted' => Icons.inventory_2_outlined,
          'Delivered' || 'Completed' => Icons.check_circle_outline_rounded,
          _ => Icons.request_quote_outlined,
        };
    return PremiumCard(
      key: key,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(
              color: palette.isDark
                  ? color.withValues(alpha: 0.2)
                  : containerColor,
              borderRadius: BorderRadius.circular(12),
            ),
            child: Icon(
              resolvedIcon,
              color: color,
              size: 24,
            ),
          ),
          const SizedBox(height: 12),
          Text(
            value,
            style: TextStyle(
              fontSize: 24,
              fontWeight: FontWeight.w700,
              color: context.abashyaka.textPrimary,
              fontFeatures: AbashyakaTypography.tabularFigures,
            ),
          ),
          Text(
            label,
            style: TextStyle(
              fontSize: 12,
              color: context.abashyaka.textSecondary,
            ),
          ),
        ],
      ),
    );
  }

  Widget _actionButton(
    IconData icon,
    String label,
    Color color,
    VoidCallback onTap, {
    Key? key,
  }) {
    final palette = context.abashyaka;
    return Material(
      key: key,
      color: palette.card,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AbashyakaRadius.md),
        side: BorderSide(color: palette.border),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(16),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 10),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Container(
                padding: const EdgeInsets.all(9),
                decoration: BoxDecoration(
                  color: color.withValues(alpha: palette.isDark ? 0.2 : 0.11),
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Icon(
                  icon,
                  color: palette.isDark && color == AbashyakaColors.signatureTeal
                      ? palette.accent
                      : color,
                  size: 22,
                ),
              ),
              const SizedBox(height: 8),
              Text(
                label,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                textAlign: TextAlign.center,
                style: TextStyle(
                  fontSize: 11.5,
                  fontWeight: FontWeight.w700,
                  color: palette.textPrimary,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _sectionTitle(String title) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(0, 20, 0, 12),
      child: Text(
        title,
        style: TextStyle(
          fontSize: 16,
          fontWeight: FontWeight.w700,
          color: context.abashyaka.textPrimary,
        ),
      ),
    );
  }

  Widget _requestItem(MerchantServiceRequest r) {
    return PremiumCard(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(14),
      child: Row(
        children: [
          const CircleAvatar(
            radius: 20,
            backgroundColor: AppTheme.primaryContainer,
            child: Icon(
              Icons.person_outlined,
              color: AppTheme.primary,
              size: 20,
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  r.customerName,
                  style: TextStyle(
                    fontWeight: FontWeight.w600,
                    color: context.abashyaka.textPrimary,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  r.description,
                  style: TextStyle(
                    fontSize: 13,
                    color: context.abashyaka.textSecondary,
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ],
            ),
          ),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
            decoration: BoxDecoration(
              color: _statusColor(r.status).withValues(alpha: 0.1),
              borderRadius: BorderRadius.circular(8),
            ),
            child: Text(
              r.status,
              style: TextStyle(
                fontSize: 11,
                fontWeight: FontWeight.w600,
                color: _statusColor(r.status),
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _requestCard(MerchantServiceRequest r) {
    return PremiumCard(
      margin: const EdgeInsets.only(bottom: 14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Expanded(
                child: Text(
                  r.customerName.isEmpty ? 'Customer request' : r.customerName,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontWeight: FontWeight.w700,
                    color: context.abashyaka.textPrimary,
                  ),
                ),
              ),
              const SizedBox(width: 10),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                decoration: BoxDecoration(
                  color: _statusColor(r.status).withValues(alpha: 0.1),
                  borderRadius: BorderRadius.circular(8),
                ),
                child: Text(
                  r.status.toUpperCase(),
                  style: TextStyle(
                    fontSize: 10,
                    fontWeight: FontWeight.w700,
                    color: _statusColor(r.status),
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          if (r.serviceName != null)
            Text(
              'Service: ${r.serviceName}',
              style: TextStyle(
                fontSize: 13,
                color: context.abashyaka.textSecondary,
              ),
            ),
          const SizedBox(height: 4),
          Text(
            r.description,
            style: TextStyle(
              fontSize: 14,
              color: context.abashyaka.textPrimary,
            ),
          ),
          const SizedBox(height: 8),
          if (r.requestedFor != null)
            Text(
              'Requested for: ${r.requestedFor}',
              style: TextStyle(
                fontSize: 12,
                color: context.abashyaka.textSecondary,
              ),
            ),
          if (r.referenceCode != null && r.referenceCode!.isNotEmpty ||
              r.quotationTotalMinor > 0 ||
              r.assignedMemberId != null ||
              r.completionEvidenceUrls.isNotEmpty) ...[
            const SizedBox(height: 12),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                if (r.referenceCode != null && r.referenceCode!.isNotEmpty)
                  _requestMetaChip(
                    'Ref ${r.referenceCode}',
                    Icons.receipt_outlined,
                  ),
                if (r.quotationTotalMinor > 0)
                  _requestMetaChip(
                    '${_t('quote_total')} ₹${(r.quotationTotalMinor / 100).toStringAsFixed(0)}',
                    Icons.attach_money_rounded,
                  ),
                if (r.assignedMemberId != null)
                  _requestMetaChip(
                    '${_t('m_tech_title')}: ${r.assignedMemberName ?? 'Technician'}',
                    Icons.person_outlined,
                  ),
                if (r.completionEvidenceUrls.isNotEmpty)
                  _requestMetaChip(
                    '${_t('m_completion_title')} ${r.completionEvidenceUrls.length}',
                    Icons.camera_alt_outlined,
                  ),
              ],
            ),
          ],
          const SizedBox(height: 16),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            alignment: WrapAlignment.start,
            children: _requestActionButtons(r),
          ),
        ],
      ),
    );
  }

  Color _statusColor(String status) {
    switch (status) {
      case 'requested':
        return AppTheme.warning;
      case 'accepted':
        return AppTheme.success;
      case 'completed':
        return AppTheme.primary;
      case 'declined':
        return AppTheme.error;
      case 'cancelled':
        return AppTheme.hintText;
      default:
        return AppTheme.secondary;
    }
  }

  Future<void> _updateRequest(String requestId, String status) async {
    final success = await ref
        .read(merchantProvider.notifier)
        .updateRequestStatus(requestId, status);
    if (!success && mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Failed to update request status')),
      );
    }
  }

  Future<void> _rescheduleRequest(MerchantServiceRequest request) async {
    String? businessId =
        ref.read(merchantProfileProvider('')).profile?['id'] as String?;
    if (businessId == null || businessId.isEmpty) {
      try {
        final response = await apiClient.get('/merchant/profile');
        businessId =
            (response.data['data'] as Map<String, dynamic>)['id'] as String?;
      } catch (_) {
        businessId = null;
      }
    }
    if (businessId == null || businessId.isEmpty || !mounted) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text('Could not load this business schedule.'),
          ),
        );
      }
      return;
    }

    final today = DateUtils.dateOnly(DateTime.now());
    final earliest = today.add(const Duration(days: 1));
    final currentDate = request.requestedLocalDate != null
        ? DateTime.tryParse('${request.requestedLocalDate}T00:00:00')
        : DateTime.tryParse(request.requestedFor ?? '')?.toLocal();
    final initialDate = currentDate != null && !currentDate.isBefore(earliest)
        ? DateUtils.dateOnly(currentDate)
        : earliest;
    final selectedDate = await showDatePicker(
      context: context,
      initialDate: initialDate,
      firstDate: earliest,
      lastDate: today.add(const Duration(days: 180)),
      helpText: 'Choose a new appointment date',
    );
    if (selectedDate == null || !mounted) return;

    final dateKey = DateFormat('yyyy-MM-dd').format(selectedDate);
    List<Map<String, dynamic>> slots;
    try {
      final response = await apiClient.get(
        '/merchant/businesses/$businessId/availability',
        queryParameters: {'from': dateKey, 'to': dateKey},
      );
      final data = response.data['data'] as Map<String, dynamic>;
      final allSlots = (data['slots'] as List<dynamic>? ?? const [])
          .cast<Map<String, dynamic>>();
      final now = DateTime.now().toUtc();
      slots = allSlots.where((slot) {
        final startsAt = DateTime.tryParse(slot['starts_at'] as String? ?? '');
        return slot['status'] == 'open' &&
            (slot['remaining_capacity'] as num? ?? 0) > 0 &&
            slot['id'] != request.slotId &&
            startsAt != null &&
            startsAt.isAfter(now);
      }).toList();
    } catch (_) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text('Could not load available times. Try again.'),
          ),
        );
      }
      return;
    }
    if (!mounted) return;
    if (slots.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('No available appointments on that date.'),
        ),
      );
      return;
    }

    if (!mounted) return;
    final chosenSlot = await showModalBottomSheet<Map<String, dynamic>>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (sheetContext) {
        String? selectedSlotId;
        return StatefulBuilder(
          builder: (context, setSheetState) => SafeArea(
            child: Container(
              constraints: BoxConstraints(
                maxHeight: MediaQuery.sizeOf(context).height * 0.72,
              ),
              padding: const EdgeInsets.fromLTRB(20, 12, 20, 20),
              decoration: const BoxDecoration(
                color: AbashyakaColors.pureWhite,
                borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Center(
                    child: Container(
                      width: 42,
                      height: 4,
                      decoration: BoxDecoration(
                        color: AbashyakaColors.aquaSilverBorder,
                        borderRadius: BorderRadius.circular(8),
                      ),
                    ),
                  ),
                  const SizedBox(height: 16),
                  const Text(
                    'Choose a new appointment time',
                    style: TextStyle(fontSize: 18, fontWeight: FontWeight.w800),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    DateFormat('EEEE, d MMMM').format(selectedDate),
                    style: TextStyle(color: context.abashyaka.textSecondary),
                  ),
                  const SizedBox(height: 12),
                  Flexible(
                    child: ListView.separated(
                      shrinkWrap: true,
                      itemCount: slots.length,
                      separatorBuilder: (_, _) => const Divider(height: 1),
                      itemBuilder: (context, index) {
                        final slot = slots[index];
                        final id = slot['id'] as String;
                        final start = slot['local_starts_at'] as String? ?? '';
                        final end = slot['local_ends_at'] as String? ?? '';
                        final startLabel = DateFormat('h:mm a')
                            .format(DateTime.parse('2000-01-01T$start:00'));
                        final endLabel = DateFormat('h:mm a')
                            .format(DateTime.parse('2000-01-01T$end:00'));
                        return Material(
                          color: Colors.transparent,
                          child: ListTile(
                            key: Key('merchant_reschedule_slot_$id'),
                            leading: Icon(
                              key: Key('merchant_reschedule_selected_$id'),
                              selectedSlotId == id
                                  ? Icons.radio_button_checked
                                  : Icons.radio_button_unchecked,
                              color: selectedSlotId == id
                                  ? AppTheme.primary
                                  : context.abashyaka.textSecondary,
                            ),
                            title: Text('$startLabel – $endLabel'),
                            subtitle: Text(
                              '${slot['remaining_capacity']} appointments available',
                            ),
                            contentPadding: EdgeInsets.zero,
                            onTap: () =>
                                setSheetState(() => selectedSlotId = id),
                          ),
                        );
                      },
                    ),
                  ),
                  const SizedBox(height: 12),
                  SizedBox(
                    width: double.infinity,
                    child: FilledButton(
                      key: Key('merchant_reschedule_confirm'),
                      style: FilledButton.styleFrom(
                        backgroundColor: AppTheme.coral,
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(12),
                        ),
                      ),
                      onPressed: selectedSlotId == null
                          ? null
                          : () => Navigator.of(sheetContext).pop(
                              slots.singleWhere(
                                (slot) => slot['id'] == selectedSlotId,
                              ),
                            ),
                      child: const Text('Send new time to customer'),
                    ),
                  ),
                ],
              ),
            ),
          ),
        );
      },
    );
    if (chosenSlot == null || !mounted) return;

    final success = await ref
        .read(merchantProvider.notifier)
        .rescheduleRequest(businessId, request.id, chosenSlot['id'] as String);
    if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            success
                ? 'New appointment time sent to the customer.'
                : 'Could not reschedule. The slot may no longer be available.',
          ),
        ),
      );
    }
  }

  Widget _requestMetaChip(String label, IconData icon) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
      decoration: BoxDecoration(
        color: Colors.grey.shade100,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: Colors.grey.shade300),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 11, color: Colors.grey.shade700),
          const SizedBox(width: 4),
          Text(
            label,
            style: TextStyle(
              fontSize: 11,
              fontWeight: FontWeight.w600,
              color: Colors.grey.shade800,
            ),
          ),
        ],
      ),
    );
  }

  List<Widget> _requestActionButtons(MerchantServiceRequest r) {
    final List<Widget> buttons = [];
    void add(
      Key key,
      String label,
      IconData icon,
      Color color,
      VoidCallback onPressed,
    ) {
      buttons.add(
        OutlinedButton.icon(
          key: key,
          onPressed: onPressed,
          icon: Icon(icon, size: 16),
          label: Text(label),
          style: OutlinedButton.styleFrom(
            foregroundColor: color,
            side: BorderSide(color: color),
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
            textStyle: const TextStyle(
              fontSize: 12,
              fontWeight: FontWeight.w600,
            ),
          ),
        ),
      );
    }

    if (r.status == 'requested') {
      add(
        Key('merchant_accept_request_${r.id}'),
        _t('m_accept'),
        Icons.check_rounded,
        AppTheme.success,
        () => _updateRequest(r.id, 'accepted'),
      );
      add(
        Key('merchant_decline_request_${r.id}'),
        _t('m_decline'),
        Icons.close_rounded,
        AppTheme.error,
        () => _updateRequest(r.id, 'declined'),
      );
    } else if (r.status == 'accepted') {
      add(
        Key('merchant_travel_request_${r.id}'),
        _t('m_on_the_way'),
        Icons.directions_car_rounded,
        AppTheme.primary,
        () => _updateRequest(r.id, 'professional_travelling'),
      );
      add(
        Key('merchant_start_request_${r.id}'),
        _t('m_start_work'),
        Icons.play_arrow_rounded,
        AppTheme.success,
        () => _updateRequest(r.id, 'in_progress'),
      );
      add(
        Key('merchant_reschedule_request_${r.id}'),
        _t('m_reschedule'),
        Icons.event_repeat_rounded,
        AppTheme.primary,
        () => _rescheduleRequest(r),
      );
      add(
        Key('merchant_no_show_request_${r.id}'),
        _t('m_no_show'),
        Icons.event_busy_rounded,
        AppTheme.hintText,
        () => _updateRequest(r.id, 'no_show'),
      );
    } else if (r.status == 'rescheduled') {
      add(
        Key('merchant_accept_reschedule_request_${r.id}'),
        _t('m_accept_new_time'),
        Icons.check_rounded,
        AppTheme.success,
        () => _updateRequest(r.id, 'scheduled'),
      );
      add(
        Key('merchant_reschedule_request_${r.id}'),
        _t('m_propose_another'),
        Icons.event_repeat_rounded,
        AppTheme.primary,
        () => _rescheduleRequest(r),
      );
      add(
        Key('merchant_cancel_request_${r.id}'),
        _t('m_cancel'),
        Icons.cancel_rounded,
        AppTheme.error,
        () => _updateRequest(r.id, 'cancelled'),
      );
    } else if (r.status == 'scheduled') {
      add(
        Key('merchant_travel_request_${r.id}'),
        _t('m_on_the_way'),
        Icons.directions_car_rounded,
        AppTheme.primary,
        () => _updateRequest(r.id, 'professional_travelling'),
      );
      add(
        Key('merchant_start_request_${r.id}'),
        _t('m_start_work'),
        Icons.play_arrow_rounded,
        AppTheme.success,
        () => _updateRequest(r.id, 'in_progress'),
      );
      add(
        Key('merchant_reschedule_request_${r.id}'),
        _t('m_reschedule'),
        Icons.event_repeat_rounded,
        AppTheme.primary,
        () => _rescheduleRequest(r),
      );
      add(
        Key('merchant_no_show_request_${r.id}'),
        _t('m_no_show'),
        Icons.event_busy_rounded,
        AppTheme.hintText,
        () => _updateRequest(r.id, 'no_show'),
      );
    } else if (r.status == 'professional_travelling') {
      add(
        Key('merchant_arrived_request_${r.id}'),
        _t('m_arrived'),
        Icons.location_on_rounded,
        AppTheme.primary,
        () => _updateRequest(r.id, 'arrived'),
      );
      add(
        Key('merchant_no_show_request_${r.id}'),
        _t('m_no_show'),
        Icons.event_busy_rounded,
        AppTheme.hintText,
        () => _updateRequest(r.id, 'no_show'),
      );
    } else if (r.status == 'arrived') {
      add(
        Key('merchant_inspect_request_${r.id}'),
        _t('m_inspection_done'),
        Icons.note_rounded,
        AppTheme.primary,
        () => _updateRequest(r.id, 'inspection_completed'),
      );
      add(
        Key('merchant_start_request_${r.id}'),
        _t('m_start_work'),
        Icons.play_arrow_rounded,
        AppTheme.success,
        () => _updateRequest(r.id, 'in_progress'),
      );
      add(
        Key('merchant_no_show_request_${r.id}'),
        _t('m_no_show'),
        Icons.event_busy_rounded,
        AppTheme.hintText,
        () => _updateRequest(r.id, 'no_show'),
      );
    } else if (r.status == 'inspection_completed') {
      add(
        Key('merchant_quotation_request_${r.id}'),
        _t('m_create_quotation'),
        Icons.receipt_long_rounded,
        AppTheme.primary,
        () => _showQuotationSheet(r),
      );
      add(
        Key('merchant_start_request_${r.id}'),
        _t('m_start_work'),
        Icons.play_arrow_rounded,
        AppTheme.success,
        () => _updateRequest(r.id, 'in_progress'),
      );
    } else if (r.status == 'quotation_submitted') {
      buttons.add(
        Container(
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
          decoration: BoxDecoration(
            color: AppTheme.primaryContainer.withValues(alpha: 0.5),
            borderRadius: BorderRadius.circular(8),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(Icons.info_outline, size: 16, color: AppTheme.primary),
              const SizedBox(width: 6),
              Text(
                _t('m_awaiting_customer'),
                style: TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w600,
                  color: context.abashyaka.textPrimary,
                ),
              ),
            ],
          ),
        ),
      );
      add(
        Key('merchant_view_quotation_request_${r.id}'),
        _t('m_view_quote'),
        Icons.remove_red_eye_rounded,
        AppTheme.primary,
        () => _showQuotationSheet(r),
      );
    } else if (r.status == 'quotation_approved') {
      add(
        Key('merchant_start_request_${r.id}'),
        _t('m_start_work'),
        Icons.play_arrow_rounded,
        AppTheme.success,
        () => _updateRequest(r.id, 'in_progress'),
      );
    } else if (r.status == 'quotation_rejected') {
      add(
        Key('merchant_quotation_request_${r.id}'),
        _t('m_revise_quotation'),
        Icons.edit_rounded,
        AppTheme.primary,
        () => _showQuotationSheet(r),
      );
      add(
        Key('merchant_reschedule_request_${r.id}'),
        _t('m_reschedule'),
        Icons.event_repeat_rounded,
        AppTheme.primary,
        () => _rescheduleRequest(r),
      );
    } else if (r.status == 'in_progress') {
      add(
        Key('merchant_complete_request_${r.id}'),
        _t('m_mark_complete'),
        Icons.check_rounded,
        AppTheme.coral,
        () => _showCompletionSheet(r),
      );
    } else {
      buttons.add(
        Text(
          'Status: ${r.status}',
          style: TextStyle(
            fontSize: 12,
            color: context.abashyaka.textSecondary,
          ),
        ),
      );
    }

    final workingStatuses = {
      'accepted',
      'scheduled',
      'professional_travelling',
      'arrived',
      'inspection_completed',
      'quotation_approved',
      'in_progress',
    };
    if (workingStatuses.contains(r.status)) {
      add(
        Key('merchant_assign_technician_${r.id}'),
        _t('m_assign_technician'),
        Icons.person_add_outlined,
        AppTheme.primary,
        () => _showTechnicianSheet(r),
      );
    }
    return buttons;
  }

  Future<String?> _merchantBusinessId() async {
    String? businessId =
        ref.read(merchantProfileProvider('')).profile?['id'] as String?;
    if (businessId == null || businessId.isEmpty) {
      try {
        final response = await apiClient.get('/merchant/profile');
        businessId =
            (response.data['data'] as Map<String, dynamic>)['id'] as String?;
      } catch (_) {
        businessId = null;
      }
    }
    return businessId;
  }

  Future<void> _showQuotationSheet(MerchantServiceRequest r) async {
    final allowedLineTypes = const [
      'visit_charge',
      'labour',
      'material',
      'spare_part',
      'optional_service',
      'other',
      'tax',
    ];
    final lineLabels = {
      'visit_charge': _t('m_line_type_visit'),
      'labour': _t('m_line_type_labour'),
      'material': _t('m_line_type_material'),
      'spare_part': _t('m_line_type_spare'),
      'optional_service': _t('m_line_type_optional'),
      'other': _t('m_line_type_other'),
      'tax': _t('m_line_type_tax'),
    };

    List<Map<String, dynamic>> existing = [];
    String? editingQuoteId;
    String quoteStatus = '';
    try {
      final response = await apiClient.get('/requests/${r.id}/quotations');
      existing =
          (response.data['data'] as List<dynamic>?)
              ?.cast<Map<String, dynamic>>() ??
          const [];
      if (existing.isNotEmpty) {
        quoteStatus = existing.first['status'] as String? ?? '';
        // Only drafts can be edited in place; rejected/expired/superseded
        // quotations are revised by creating a new version.
        if (quoteStatus == 'draft') {
          editingQuoteId = existing.first['id'] as String?;
        }
      }
    } catch (_) {
      // Treat as no existing quotation; sheet opens in create mode.
    }

    final viewOnly = quoteStatus == 'submitted' || quoteStatus == 'approved';
    final lines = <Map<String, dynamic>>[];
    final rawLines = existing.isNotEmpty
        ? (existing.first['lines'] as List<dynamic>?)
        : null;
    if (rawLines != null) {
      for (final item in rawLines) {
        lines.add({
          'line_type': item['line_type'] ?? 'labour',
          'description': item['description'] ?? '',
          'quantity': (item['quantity'] as num?)?.toDouble() ?? 1,
          'unit_amount_minor':
              (item['unit_amount_minor'] as num?)?.toInt() ?? 0,
          'is_optional': item['is_optional'] ?? false,
        });
      }
    } else {
      lines.add({
        'line_type': 'labour',
        'description': '',
        'quantity': 1.0,
        'unit_amount_minor': 0,
        'is_optional': false,
      });
    }
    String estimatedDuration =
        (existing.isNotEmpty &&
            (existing.first['estimated_duration_mins'] as num?) != null)
        ? existing.first['estimated_duration_mins'].toString()
        : '';
    String notes =
        existing.isNotEmpty && (existing.first['notes'] as String?) != null
        ? existing.first['notes'] as String
        : '';

    if (!mounted) return;
    await showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (sheetContext) {
        return StatefulBuilder(
          builder: (context, setSheetState) {
            int totalMinor = 0;
            for (final line in lines) {
              totalMinor +=
                  ((line['quantity'] as num? ?? 1) *
                          (line['unit_amount_minor'] as num? ?? 0))
                      .round();
            }
            final paymentDisclosure =
                'Pay directly to the professional. Additional repair costs require your approval.';

            Widget lineEditor(int index) {
              final line = lines[index];
              return Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      SizedBox(
                        width: 130,
                        child: DropdownButton<String>(
                          value: line['line_type'] as String,
                          isDense: true,
                          isExpanded: true,
                          items: allowedLineTypes
                              .map(
                                (t) => DropdownMenuItem(
                                  value: t,
                                  child: Text(
                                    lineLabels[t] ?? t,
                                    style: const TextStyle(fontSize: 11),
                                    overflow: TextOverflow.ellipsis,
                                  ),
                                ),
                              )
                              .toList(),
                          onChanged: viewOnly
                              ? null
                              : (v) {
                                  if (v != null) {
                                    setSheetState(() => line['line_type'] = v);
                                  }
                                },
                        ),
                      ),
                      const Spacer(),
                      if (!viewOnly)
                        GestureDetector(
                          onTap: () {
                            setSheetState(() => lines.removeAt(index));
                          },
                          child: const Icon(
                            Icons.close,
                            size: 18,
                            color: AppTheme.error,
                          ),
                        ),
                    ],
                  ),
                  const SizedBox(height: 6),
                  Row(
                    children: [
                      Expanded(
                        flex: 3,
                        child: TextFormField(
                          enabled: !viewOnly,
                          decoration: InputDecoration(
                            hintText: _t('m_description'),
                            contentPadding: EdgeInsets.symmetric(
                              horizontal: 10,
                              vertical: 10,
                            ),
                            isDense: true,
                          ),
                          initialValue: line['description'] as String?,
                          onChanged: viewOnly
                              ? null
                              : (v) => line['description'] = v,
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: TextFormField(
                          enabled: !viewOnly,
                          decoration: InputDecoration(
                            hintText: _t('m_qty'),
                            contentPadding: EdgeInsets.symmetric(
                              horizontal: 8,
                              vertical: 10,
                            ),
                            isDense: true,
                          ),
                          initialValue: line['quantity'].toString(),
                          keyboardType: TextInputType.number,
                          onChanged: viewOnly
                              ? null
                              : (v) {
                                  line['quantity'] = double.tryParse(v) ?? 1;
                                  setSheetState(() {});
                                },
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: TextFormField(
                          enabled: !viewOnly,
                          decoration: InputDecoration(
                            hintText: _t('m_per_unit'),
                            contentPadding: EdgeInsets.symmetric(
                              horizontal: 8,
                              vertical: 10,
                            ),
                            isDense: true,
                          ),
                          initialValue: (line['unit_amount_minor'] as int? ?? 0)
                              .toString(),
                          keyboardType: TextInputType.number,
                          onChanged: viewOnly
                              ? null
                              : (v) {
                                  line['unit_amount_minor'] =
                                      int.tryParse(v) ?? 0;
                                  setSheetState(() {});
                                },
                        ),
                      ),
                    ],
                  ),
                ],
              );
            }

            return SafeArea(
              child: Container(
                constraints: BoxConstraints(
                  maxHeight: MediaQuery.sizeOf(context).height * 0.82,
                ),
                padding: const EdgeInsets.fromLTRB(20, 12, 20, 20),
                decoration: const BoxDecoration(
                  color: AbashyakaColors.pureWhite,
                  borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Center(
                      child: Container(
                        width: 42,
                        height: 4,
                        decoration: BoxDecoration(
                          color: AbashyakaColors.aquaSilverBorder,
                          borderRadius: BorderRadius.circular(8),
                        ),
                      ),
                    ),
                    const SizedBox(height: 16),
                    Text(
                      '${_t('m_service_quotation')} · ${r.customerName}',
                      style: const TextStyle(
                        fontSize: 17,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    Text(
                      r.referenceCode != null && r.referenceCode!.isNotEmpty
                          ? 'Ref ${r.referenceCode}'
                          : 'Request ${r.id.substring(0, 8)}',
                      style: TextStyle(
                        fontSize: 12,
                        color: context.abashyaka.textSecondary,
                      ),
                    ),
                    const SizedBox(height: 16),
                    Text(
                      _t('m_line_items'),
                      style: TextStyle(
                        fontSize: 13,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                    const SizedBox(height: 8),
                    ...lines.asMap().entries.map((e) => lineEditor(e.key)),
                    if (!viewOnly) ...[
                      const SizedBox(height: 10),
                      Align(
                        alignment: Alignment.centerLeft,
                        child: OutlinedButton.icon(
                          onPressed: () {
                            setSheetState(() {
                              lines.add({
                                'line_type': 'labour',
                                'description': '',
                                'quantity': 1.0,
                                'unit_amount_minor': 0,
                                'is_optional': false,
                              });
                            });
                          },
                          icon: const Icon(Icons.add, size: 16),
                          label: Text(_t('m_add_line')),
                        ),
                      ),
                    ],
                    const SizedBox(height: 14),
                    if (!viewOnly) ...[
                      TextFormField(
                        enabled: true,
                        decoration: InputDecoration(
                          hintText: _t('m_duration_hint'),
                          contentPadding: EdgeInsets.symmetric(
                            horizontal: 12,
                            vertical: 12,
                          ),
                          isDense: true,
                        ),
                        initialValue: estimatedDuration,
                        keyboardType: TextInputType.number,
                        onChanged: (v) => estimatedDuration = v,
                      ),
                      const SizedBox(height: 10),
                      TextFormField(
                        decoration: InputDecoration(
                          hintText: _t('m_notes_hint'),
                          contentPadding: EdgeInsets.symmetric(
                            horizontal: 12,
                            vertical: 12,
                          ),
                          isDense: true,
                        ),
                        initialValue: notes,
                        maxLines: 2,
                        onChanged: (v) => notes = v,
                      ),
                    ],
                    const SizedBox(height: 12),
                    Row(
                      children: [
                        Text(
                          '${_t('m_total')}: ',
                          style: TextStyle(
                            fontSize: 15,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        const SizedBox(width: 6),
                        Text(
                          '₹${(totalMinor / 100).toStringAsFixed(0)}',
                          style: TextStyle(
                            fontSize: 17,
                            fontWeight: FontWeight.w800,
                            color: context.abashyaka.textPrimary,
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 8),
                    if (!viewOnly)
                      Text(
                        paymentDisclosure,
                        style: TextStyle(
                          fontSize: 11,
                          color: context.abashyaka.textSecondary,
                        ),
                      ),
                    const SizedBox(height: 14),
                    if (viewOnly)
                      Text(
                        '${_t('m_status_prefix')}: ${quoteStatus.replaceAll('_', ' ')}',
                        style: TextStyle(
                          fontSize: 13,
                          fontWeight: FontWeight.w700,
                          color: context.abashyaka.textPrimary,
                        ),
                      ),
                    const SizedBox(height: 10),
                    SizedBox(
                      width: double.infinity,
                      child: FilledButton(
                        key: const Key('quotation_save_draft'),
                        onPressed: viewOnly || !mounted
                            ? null
                            : () async {
                                final ok = await _saveQuotation(
                                  r,
                                  editingQuoteId,
                                  lines,
                                  estimatedDuration,
                                  notes,
                                  false,
                                );
                                if (ok && sheetContext.mounted) {
                                  Navigator.pop(sheetContext);
                                }
                              },
                        child: Text(_t('m_save_draft')),
                      ),
                    ),
                    const SizedBox(height: 8),
                    SizedBox(
                      width: double.infinity,
                      child: FilledButton(
                        key: const Key('quotation_submit'),
                        style: FilledButton.styleFrom(
                          backgroundColor: AppTheme.primary,
                        ),
                        onPressed: viewOnly || !mounted
                            ? null
                            : () async {
                                final ok = await _saveQuotation(
                                  r,
                                  editingQuoteId,
                                  lines,
                                  estimatedDuration,
                                  notes,
                                  true,
                                );
                                if (ok && sheetContext.mounted) {
                                  Navigator.pop(sheetContext);
                                }
                              },
                        child: Text(_t('m_submit_customer')),
                      ),
                    ),
                    if (!viewOnly) ...[
                      const SizedBox(height: 8),
                      SizedBox(
                        width: double.infinity,
                        child: OutlinedButton(
                          onPressed: () => Navigator.pop(sheetContext),
                          child: Text(_t('m_close')),
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            );
          },
        );
      },
    );
  }

  Future<void> _showEditProfileDialog(Map<String, dynamic> profile) async {
    final saved = await showDialog<bool>(
      context: context,
      builder: (_) => _MerchantProfileEditDialog(
        profile: profile,
        onSave: (updates) =>
            ref.read(merchantProfileProvider('').notifier).update(updates),
      ),
    );
    if (saved == true && mounted) {
      await ref.read(merchantProfileProvider('').notifier).load();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Business profile updated.')),
        );
      }
    }
  }

  Future<bool> _saveQuotation(
    MerchantServiceRequest r,
    String? quoteId,
    List<Map<String, dynamic>> lines,
    String estimatedDuration,
    String notes,
    bool submit,
  ) async {
    if (lines.isEmpty) {
      if (mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text(_t('m_add_line_item'))));
      }
      return false;
    }
    for (final line in lines) {
      if ((line['description'] as String? ?? '').trim().isEmpty) {
        if (mounted) {
          ScaffoldMessenger.of(context)
              .showSnackBar(SnackBar(content: Text(_t('m_line_needs_desc'))));
        }
        return false;
      }
      if ((line['quantity'] as num? ?? 0) <= 0) {
        if (mounted) {
          ScaffoldMessenger.of(context)
              .showSnackBar(SnackBar(content: Text(_t('m_qty_positive'))));
        }
        return false;
      }
      if ((line['unit_amount_minor'] as int? ?? 0) < 0) {
        if (mounted) {
          ScaffoldMessenger.of(context)
              .showSnackBar(SnackBar(content: Text(_t('m_amount_negative'))));
        }
        return false;
      }
    }
    final duration = estimatedDuration.trim().isEmpty
        ? null
        : int.tryParse(estimatedDuration.trim());
    final payload = <String, dynamic>{
      'lines': lines
          .map(
            (line) => <String, dynamic>{
              'line_type': line['line_type'],
              'description': (line['description'] as String).trim(),
              'quantity': line['quantity'],
              'unit_amount_minor': line['unit_amount_minor'],
              'is_optional': line['is_optional'] ?? false,
            },
          )
          .toList(),
      if (duration != null) 'estimated_duration_mins': duration,
      if (notes.trim().isNotEmpty) 'notes': notes.trim(),
      'submit': submit,
    };
    try {
      if (quoteId != null) {
        await apiClient.patch('/quotations/$quoteId', data: payload);
        if (submit) {
          await apiClient.post('/quotations/$quoteId/submit', data: {});
        }
      } else {
        await apiClient.post('/requests/${r.id}/quotations', data: payload);
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text('${_t('m_quote_failed')}: $e')));
      }
      return false;
    }
    if (mounted) {
      final messenger = ScaffoldMessenger.of(context);
      await ref.read(merchantProvider.notifier).loadRequests();
      messenger.showSnackBar(
        SnackBar(
          content: Text(
            submit ? _t('m_quote_submitted_ok') : _t('m_quote_draft_saved'),
          ),
        ),
      );
    }
    return true;
  }

  Future<void> _showCompletionSheet(MerchantServiceRequest r) async {
    final picker = ImagePicker();
    final List<String> urls = [];

    if (!mounted) return;
    await showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (sheetContext) {
        return StatefulBuilder(
          builder: (context, setSheetState) {
            return SafeArea(
              child: Container(
                constraints: BoxConstraints(
                  maxHeight: MediaQuery.sizeOf(context).height * 0.66,
                ),
                padding: const EdgeInsets.fromLTRB(20, 12, 20, 20),
                decoration: const BoxDecoration(
                  color: AbashyakaColors.pureWhite,
                  borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Center(
                      child: Container(
                        width: 42,
                        height: 4,
                        decoration: BoxDecoration(
                          color: AbashyakaColors.aquaSilverBorder,
                          borderRadius: BorderRadius.circular(8),
                        ),
                      ),
                    ),
                    const SizedBox(height: 16),
                    Text(
                      '${_t('m_completion_title')} · ${r.customerName}',
                      style: const TextStyle(
                        fontSize: 17,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    const SizedBox(height: 8),
                    Text(
                      _t('m_completion_sub'),
                      style: TextStyle(
                        fontSize: 12,
                        color: context.abashyaka.textSecondary,
                      ),
                    ),
                    const SizedBox(height: 14),
                    if (urls.isEmpty)
                      Text(
                        _t('m_no_evidence'),
                        style: TextStyle(fontSize: 13, color: Colors.grey),
                      )
                    else
                      Wrap(
                        spacing: 8,
                        runSpacing: 8,
                        children: urls.asMap().entries.map((e) {
                          return Container(
                            padding: const EdgeInsets.symmetric(
                              horizontal: 10,
                              vertical: 8,
                            ),
                            decoration: BoxDecoration(
                              color: Colors.green.shade50,
                              borderRadius: BorderRadius.circular(8),
                              border: Border.all(color: Colors.green.shade200),
                            ),
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                const Icon(
                                  Icons.check_circle,
                                  size: 16,
                                  color: Colors.green,
                                ),
                                const SizedBox(width: 6),
                                Text(
                                  '${_t('m_photo')} ${e.key + 1}',
                                  style: const TextStyle(
                                    fontSize: 12,
                                    fontWeight: FontWeight.w600,
                                  ),
                                ),
                                const SizedBox(width: 8),
                                GestureDetector(
                                  onTap: () {
                                    setSheetState(() => urls.removeAt(e.key));
                                  },
                                  child: const Icon(
                                    Icons.close,
                                    size: 16,
                                    color: AppTheme.error,
                                  ),
                                ),
                              ],
                            ),
                          );
                        }).toList(),
                      ),
                    const SizedBox(height: 14),
                    SizedBox(
                      width: double.infinity,
                      child: OutlinedButton.icon(
                        key: Key('merchant_add_evidence'),
                        icon: const Icon(Icons.add_a_photo_outlined, size: 18),
                        label: Text(_t('m_add_photos')),
                        onPressed: () async {
                          try {
                            final picked = await picker.pickMultiImage(
                              maxWidth: 1600,
                              imageQuality: 80,
                            );
                            for (final file in picked) {
                              final bytes = await file.readAsBytes();
                              final upload = await apiClient.uploadMedia(
                                bytes: bytes,
                                filename: file.name,
                                purpose: 'completion_evidence',
                              );
                              final url =
                                  (upload['url'] ?? upload['public_url'])
                                      as String?;
                              if (url != null && url.isNotEmpty) {
                                urls.add(url);
                              }
                            }
                          } catch (_) {
                            if (sheetContext.mounted) {
                              ScaffoldMessenger.of(sheetContext).showSnackBar(
                                SnackBar(content: Text(_t('m_upload_failed'))),
                              );
                            }
                          }
                          if (sheetContext.mounted) setSheetState(() {});
                        },
                      ),
                    ),
                    const SizedBox(height: 12),
                    SizedBox(
                      width: double.infinity,
                      child: FilledButton(
                        key: Key('merchant_confirm_complete'),
                        style: FilledButton.styleFrom(
                          backgroundColor: AppTheme.coral,
                        ),
                        onPressed: urls.isEmpty
                            ? null
                            : () async {
                                try {
                                  await apiClient.post(
                                    '/merchant/requests/${r.id}/completion-evidence',
                                    data: {'urls': urls},
                                  );
                                  await ref
                                      .read(merchantProvider.notifier)
                                      .updateRequestStatus(r.id, 'completed');
                                  await ref
                                      .read(merchantProvider.notifier)
                                      .loadRequests();
                                  if (sheetContext.mounted)
                                    Navigator.pop(sheetContext);
                                } catch (e) {
                                  if (sheetContext.mounted) {
                                    ScaffoldMessenger.of(
                                      sheetContext,
                                    ).showSnackBar(
                                      SnackBar(
                                        content: Text(
                                          '${_t('m_completion_failed')}: $e',
                                        ),
                                      ),
                                    );
                                  }
                                }
                              },
                        child: Text(_t('m_mark_complete')),
                      ),
                    ),
                    const SizedBox(height: 8),
                    SizedBox(
                      width: double.infinity,
                      child: OutlinedButton(
                        onPressed: () => Navigator.pop(sheetContext),
                        child: Text(_t('m_close')),
                      ),
                    ),
                  ],
                ),
              ),
            );
          },
        );
      },
    );
  }

  Future<void> _showTechnicianSheet(MerchantServiceRequest r) async {
    final businessId = await _merchantBusinessId();
    if (businessId == null || !mounted) return;
    List<Map<String, dynamic>> members = [];
    try {
      final response = await apiClient.get(
        '/merchant/businesses/$businessId/members',
      );
      members =
          (response.data['data']['members'] as List<dynamic>?)
              ?.cast<Map<String, dynamic>>() ??
          const [];
    } catch (_) {
      // Members unavailable; sheet still shows current assignment.
    }

    if (!mounted) return;
    await showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (sheetContext) {
        return StatefulBuilder(
          builder: (context, setSheetState) {
            return SafeArea(
              child: Container(
                constraints: BoxConstraints(
                  maxHeight: MediaQuery.sizeOf(context).height * 0.72,
                ),
                padding: const EdgeInsets.fromLTRB(20, 12, 20, 20),
                decoration: const BoxDecoration(
                  color: AbashyakaColors.pureWhite,
                  borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Center(
                      child: Container(
                        width: 42,
                        height: 4,
                        decoration: BoxDecoration(
                          color: AbashyakaColors.aquaSilverBorder,
                          borderRadius: BorderRadius.circular(8),
                        ),
                      ),
                    ),
                    const SizedBox(height: 16),
                    Text(
                      '${_t('m_tech_title')} · ${r.customerName}',
                      style: const TextStyle(
                        fontSize: 17,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    const SizedBox(height: 8),
                    Text(
                      'Choose the owner or team member responsible for this job.',
                      style: TextStyle(
                        fontSize: 12,
                        color: context.abashyaka.textSecondary,
                      ),
                    ),
                    const SizedBox(height: 16),
                    if (r.assignedMemberId != null)
                      Container(
                        padding: const EdgeInsets.all(12),
                        decoration: BoxDecoration(
                          color: AppTheme.primaryContainer.withValues(
                            alpha: 0.5,
                          ),
                          borderRadius: BorderRadius.circular(12),
                        ),
                        child: Row(
                          children: [
                            const Icon(
                              Icons.person,
                              size: 18,
                              color: AppTheme.primary,
                            ),
                            const SizedBox(width: 8),
                            Expanded(
                              child: Text(
                                '${_t('m_currently_assigned')}: ${r.assignedMemberName ?? r.assignedMemberId}',
                                style: const TextStyle(
                                  fontSize: 13,
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                            ),
                            TextButton(
                              onPressed: () async {
                                try {
                                  await apiClient.delete(
                                    '/merchant/requests/${r.id}/assign',
                                  );
                                  await ref
                                      .read(merchantProvider.notifier)
                                      .loadRequests();
                                  if (sheetContext.mounted)
                                    Navigator.pop(sheetContext);
                                } catch (e) {
                                  if (sheetContext.mounted) {
                                    ScaffoldMessenger.of(sheetContext)
                                        .showSnackBar(
                                          SnackBar(
                                            content: Text(
                                              '${_t('m_unassign_failed')}: $e',
                                            ),
                                          ),
                                        );
                                  }
                                }
                              },
                              child: Text(_t('m_unassign')),
                            ),
                          ],
                        ),
                      ),
                    const SizedBox(height: 14),
                    Text(
                      _t('m_team_members'),
                      style: TextStyle(
                        fontSize: 13,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                    const SizedBox(height: 8),
                    if (members.isEmpty)
                      Text(
                        _t('m_no_members'),
                        style: TextStyle(fontSize: 13, color: Colors.grey),
                      )
                    else
                      ...members.asMap().entries.map((e) {
                        final member = e.value;
                        final memberId =
                            (member['user_id'] ?? member['id']) as String?;
                        final alreadyAssigned = memberId == r.assignedMemberId;
                        return ListTile(
                          key: Key('technician_option_${memberId ?? e.key}'),
                          contentPadding: EdgeInsets.zero,
                          title: Text(
                            member['name'] ??
                                member['display_name'] ??
                                'Team member',
                            style: const TextStyle(
                              fontSize: 13,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                          subtitle: Text(
                            '${member['phone'] ?? member['phone_e164'] ?? ''} · ${member['role'] ?? 'staff'}',
                            style: TextStyle(
                              fontSize: 11,
                              color: context.abashyaka.textSecondary,
                            ),
                          ),
                          trailing: alreadyAssigned
                              ? Chip(
                                  label: Text(
                                    _t('m_assigned'),
                                    style: TextStyle(fontSize: 10),
                                  ),
                                  color: WidgetStatePropertyAll(
                                    AppTheme.primaryContainer,
                                  ),
                                )
                              : OutlinedButton(
                                  key: Key('technician_assign_$memberId'),
                                  onPressed: () async {
                                    if (memberId == null) return;
                                    try {
                                      await apiClient.post(
                                        '/merchant/requests/${r.id}/assign',
                                        data: {'member_id': memberId},
                                      );
                                      await ref
                                          .read(merchantProvider.notifier)
                                          .loadRequests();
                                      if (sheetContext.mounted)
                                        Navigator.pop(sheetContext);
                                    } catch (e) {
                                      if (sheetContext.mounted) {
                                        ScaffoldMessenger.of(
                                          sheetContext,
                                        ).showSnackBar(
                                          SnackBar(
                                            content: Text(
                                              '${_t('m_assign_failed')}: $e',
                                            ),
                                          ),
                                        );
                                      }
                                    }
                                  },
                                  child: Text(_t('m_assign')),
                                ),
                        );
                      }).toList(),
                    const SizedBox(height: 12),
                    SizedBox(
                      width: double.infinity,
                      child: OutlinedButton(
                        onPressed: () => Navigator.pop(sheetContext),
                        child: Text(_t('m_close')),
                      ),
                    ),
                  ],
                ),
              ),
            );
          },
        );
      },
    );
  }

  String _extractString(dynamic val) {
    if (val == null) return '';
    if (val is String) return val;
    if (val is Map) {
      if (val.containsKey('String') && val['String'] != null) {
        return val['String'].toString();
      }
      return val.values.isNotEmpty ? val.values.first?.toString() ?? '' : '';
    }
    return val.toString();
  }

  Widget _profileRow(String label, dynamic value) {
    final displayValue = _extractString(value);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 100,
            child: Text(
              label,
              style: TextStyle(
                fontSize: 13,
                color: context.abashyaka.textSecondary,
              ),
            ),
          ),
          Expanded(
            child: Text(
              displayValue,
              style: TextStyle(
                fontSize: 14,
                fontWeight: FontWeight.w500,
                color: context.abashyaka.textPrimary,
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildErrorState(String error, VoidCallback onRetry) {
    final isAuthError =
        error.contains('401') ||
        error.toLowerCase().contains('unauthorized') ||
        error.contains('INVALID_TOKEN');
    final isNotFound =
        error.contains('404') ||
        error.contains('NOT_FOUND') ||
        error.contains('Business profile not found') ||
        error.contains('FORBIDDEN') ||
        error.contains('Merchant role required');

    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Container(
              width: 72,
              height: 72,
              decoration: BoxDecoration(
                color: isAuthError
                    ? AppTheme.warningContainer
                    : (isNotFound
                          ? AppTheme.primaryContainer
                          : Colors.red.shade50),
                shape: BoxShape.circle,
              ),
              child: Icon(
                isAuthError
                    ? Icons.lock_clock_outlined
                    : (isNotFound
                          ? Icons.storefront_outlined
                          : Icons.error_outline),
                size: 36,
                color: isAuthError
                    ? AppTheme.warning
                    : (isNotFound ? AppTheme.primary : AppTheme.error),
              ),
            ),
            const SizedBox(height: 16),
            Text(
              isAuthError
                  ? 'Session Expired'
                  : (isNotFound
                        ? 'Business Profile Required'
                        : 'Unable to Load Workspace'),
              style: TextStyle(
                fontSize: 18,
                fontWeight: FontWeight.w700,
                color: context.abashyaka.textPrimary,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              isAuthError
                  ? 'Your login session has expired. Please sign in again with your registered phone number.'
                  : (isNotFound
                        ? 'You have not registered or claimed a business listing yet. Register your business to start receiving customer service requests and managing catalog.'
                        : 'We encountered an error while loading your merchant profile. Please check your network and try again.'),
              textAlign: TextAlign.center,
              style: TextStyle(
                fontSize: 14,
                color: context.abashyaka.textSecondary,
                height: 1.4,
              ),
            ),
            const SizedBox(height: 20),
            if (isNotFound)
              ElevatedButton.icon(
                style: ElevatedButton.styleFrom(
                  backgroundColor: AbashyakaColors.signatureTeal,
                  foregroundColor: AbashyakaColors.pureWhite,
                  padding: const EdgeInsets.symmetric(
                    horizontal: 24,
                    vertical: 12,
                  ),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(12),
                  ),
                ),
                onPressed: () {
                  Navigator.push(
                    context,
                    MaterialPageRoute(
                      builder: (_) => const MerchantRegistrationScreen(),
                    ),
                  );
                },
                icon: const Icon(Icons.add_business_outlined, size: 20),
                label: const Text('Register Business'),
              )
            else if (isAuthError)
              ElevatedButton.icon(
                style: ElevatedButton.styleFrom(
                  backgroundColor: AbashyakaColors.signatureTeal,
                  foregroundColor: AbashyakaColors.pureWhite,
                  padding: const EdgeInsets.symmetric(
                    horizontal: 24,
                    vertical: 12,
                  ),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(12),
                  ),
                ),
                onPressed: () {
                  ref.read(authProvider.notifier).logout();
                },
                icon: const Icon(Icons.login_outlined, size: 20),
                label: const Text('Sign In Again'),
              )
            else
              ElevatedButton.icon(
                style: ElevatedButton.styleFrom(
                  backgroundColor: AbashyakaColors.signatureTeal,
                  foregroundColor: AbashyakaColors.pureWhite,
                  padding: const EdgeInsets.symmetric(
                    horizontal: 24,
                    vertical: 12,
                  ),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(12),
                  ),
                ),
                onPressed: onRetry,
                icon: const Icon(Icons.refresh, size: 20),
                label: const Text('Try Again'),
              ),
          ],
        ),
      ),
    );
  }
}

class _MerchantProfilePlaceholder extends StatelessWidget {
  const _MerchantProfilePlaceholder();

  @override
  Widget build(BuildContext context) => Container(
    color: AppTheme.primaryContainer,
    alignment: Alignment.center,
    child: const Icon(Icons.store, color: AppTheme.primary, size: 40),
  );
}

class _MerchantProfileEditDialog extends StatefulWidget {
  const _MerchantProfileEditDialog({
    required this.profile,
    required this.onSave,
  });

  final Map<String, dynamic> profile;
  final Future<bool> Function(Map<String, dynamic> updates) onSave;

  @override
  State<_MerchantProfileEditDialog> createState() =>
      _MerchantProfileEditDialogState();
}

class _MerchantProfileEditDialogState
    extends State<_MerchantProfileEditDialog> {
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _nameController;
  late final TextEditingController _descriptionController;
  late final TextEditingController _addressController;
  late final TextEditingController _phoneController;
  late String _city;
  late String _coverPhotoUrl;
  bool _isSaving = false;
  bool _isUploading = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _nameController = TextEditingController(text: _value('name'));
    _descriptionController = TextEditingController(text: _value('description'));
    _addressController = TextEditingController(text: _value('address_text'));
    _phoneController = TextEditingController(text: _value('phone_e164'));
    _city = _value('city') == 'Jajpur' ? 'Jajpur' : 'Cuttack';
    _coverPhotoUrl = _value('cover_photo_url');
  }

  String _value(String key) => widget.profile[key]?.toString() ?? '';

  @override
  void dispose() {
    _nameController.dispose();
    _descriptionController.dispose();
    _addressController.dispose();
    _phoneController.dispose();
    super.dispose();
  }

  Future<void> _pickPhoto() async {
    final image = await ImagePicker().pickImage(
      source: ImageSource.gallery,
      maxWidth: 1600,
      maxHeight: 1600,
      imageQuality: 85,
    );
    if (image == null || !mounted) return;
    setState(() {
      _isUploading = true;
      _error = null;
    });
    try {
      final upload = await ApiClient().uploadMedia(
        bytes: await image.readAsBytes(),
        filename: image.name,
        purpose: 'storefront',
      );
      if (!mounted) return;
      setState(() => _coverPhotoUrl = upload['url'] as String? ?? '');
    } catch (_) {
      if (mounted) {
        setState(() {
          _error = 'Photo upload failed. Check your connection and retry.';
        });
      }
    } finally {
      if (mounted) setState(() => _isUploading = false);
    }
  }

  Future<void> _save() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    setState(() {
      _isSaving = true;
      _error = null;
    });
    final updates = <String, dynamic>{
      'name': _nameController.text.trim(),
      'description': _descriptionController.text.trim(),
      'address_text': _addressController.text.trim(),
      'city': _city,
      'phone_e164': _phoneController.text.trim(),
    };
    if (_coverPhotoUrl.isNotEmpty) {
      updates['cover_photo_url'] = _coverPhotoUrl;
    }
    final saved = await widget.onSave(updates);
    if (!mounted) return;
    if (saved) {
      Navigator.pop(context, true);
    } else {
      setState(() {
        _isSaving = false;
        _error = 'Could not save the profile. Please retry.';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: const Text('Edit business profile'),
      content: SizedBox(
        width: 440,
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: MediaQuery.sizeOf(context).height * 0.62,
          ),
          child: Form(
            key: _formKey,
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (_coverPhotoUrl.isNotEmpty)
                    ClipRRect(
                      borderRadius: BorderRadius.circular(16),
                      child: PremiumNetworkImage(
                        imageUrl: ApiClient().resolveMediaUrl(_coverPhotoUrl),
                        height: 130,
                        width: double.infinity,
                        errorWidget: const SizedBox.shrink(),
                      ),
                    ),
                  const SizedBox(height: 10),
                  Align(
                    alignment: Alignment.centerLeft,
                    child: OutlinedButton.icon(
                      onPressed: _isUploading || _isSaving ? null : _pickPhoto,
                      icon: _isUploading
                          ? const SizedBox(
                              width: 18,
                              height: 18,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.add_a_photo_outlined),
                      label: const Text('Change storefront photo'),
                    ),
                  ),
                  const SizedBox(height: 12),
                  TextFormField(
                    key: Key('merchant_profile_name'),
                    controller: _nameController,
                    textCapitalization: TextCapitalization.words,
                    decoration: const InputDecoration(
                      labelText: 'Business name',
                      border: OutlineInputBorder(),
                    ),
                    validator: (value) => value == null || value.trim().isEmpty
                        ? 'Enter a business name'
                        : value.trim().length > 160
                        ? 'Business name must be 160 characters or fewer'
                        : null,
                  ),
                  const SizedBox(height: 12),
                  TextFormField(
                    controller: _descriptionController,
                    maxLines: 3,
                    maxLength: 1000,
                    decoration: const InputDecoration(
                      labelText: 'About your business',
                      border: OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: 12),
                  TextFormField(
                    key: Key('merchant_profile_address'),
                    controller: _addressController,
                    maxLines: 2,
                    decoration: const InputDecoration(
                      labelText: 'Street address',
                      border: OutlineInputBorder(),
                    ),
                    validator: (value) => value == null || value.trim().isEmpty
                        ? 'Enter a street address'
                        : null,
                  ),
                  const SizedBox(height: 12),
                  DropdownButtonFormField<String>(
                    key: Key('merchant_profile_city'),
                    initialValue: _city,
                    decoration: const InputDecoration(
                      labelText: 'City',
                      border: OutlineInputBorder(),
                    ),
                    items: const [
                      DropdownMenuItem(
                        value: 'Cuttack',
                        child: Text('Cuttack'),
                      ),
                      DropdownMenuItem(value: 'Jajpur', child: Text('Jajpur')),
                    ],
                    onChanged: _isSaving
                        ? null
                        : (value) {
                            if (value != null) setState(() => _city = value);
                          },
                  ),
                  const SizedBox(height: 12),
                  TextFormField(
                    controller: _phoneController,
                    keyboardType: TextInputType.phone,
                    decoration: const InputDecoration(
                      labelText: 'Business phone (+country code)',
                      border: OutlineInputBorder(),
                    ),
                    validator: (value) {
                      final phone = value?.trim() ?? '';
                      if (phone.isEmpty) return null;
                      return RegExp(r'^\+[1-9]\d{7,14}$').hasMatch(phone)
                          ? null
                          : 'Use international format, e.g. +919876543210';
                    },
                  ),
                  if (_error != null) ...[
                    const SizedBox(height: 12),
                    Align(
                      alignment: Alignment.centerLeft,
                      child: Text(
                        _error!,
                        style: const TextStyle(color: AppTheme.error),
                      ),
                    ),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: _isSaving ? null : () => Navigator.pop(context),
          child: const Text('Cancel'),
        ),
        FilledButton.icon(
          key: Key('merchant_save_profile'),
          style: FilledButton.styleFrom(
            backgroundColor: AppTheme.coral,
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(12),
            ),
          ),
          onPressed: _isSaving || _isUploading ? null : _save,
          icon: _isSaving
              ? const SizedBox(
                  width: 18,
                  height: 18,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : const Icon(Icons.check),
          label: Text(_isSaving ? 'Saving' : 'Save changes'),
        ),
      ],
    );
  }
}
