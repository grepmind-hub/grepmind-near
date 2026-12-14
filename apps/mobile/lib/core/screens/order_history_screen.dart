import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:printing/printing.dart';
import 'package:abashyaka_mobile/core/models/customer_order.dart';
import 'package:abashyaka_mobile/core/providers/app_provider.dart';
import 'package:abashyaka_mobile/core/providers/cart_provider.dart';
import 'package:abashyaka_mobile/core/providers/customer_orders_provider.dart';
import 'package:abashyaka_mobile/core/screens/billing_pdf_viewer_screen.dart';
import 'package:abashyaka_mobile/core/screens/checkout_review_screen.dart';
import 'package:abashyaka_mobile/core/screens/customer_cart_screen.dart';
import 'package:abashyaka_mobile/core/screens/order_tracking_screen.dart';
import 'package:abashyaka_mobile/core/models/business.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/screens/service_request_status_screen.dart';
import 'package:abashyaka_mobile/core/services/billing_document_service.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';
import 'package:abashyaka_mobile/core/widgets/category_placeholder.dart';

class OrderHistoryScreen extends ConsumerStatefulWidget {
  const OrderHistoryScreen({super.key});

  @override
  ConsumerState<OrderHistoryScreen> createState() => _OrderHistoryScreenState();
}

final _customerRequestsProvider = FutureProvider.autoDispose
    .family<
      List<
        ({ServiceRequest request, String businessName, String? serviceName})
      >,
      String
    >((ref, userId) async {
      if (userId.isEmpty) return [];
      final response = await apiClient.get('/customer/requests');
      final data =
          (response.data as Map<String, dynamic>)['data']
              as Map<String, dynamic>?;
      final rows = data?['requests'] as List? ?? [];
      return rows
          .cast<Map<String, dynamic>>()
          .map(
            (row) => (
              request: ServiceRequest.fromJson({
                ...row,
                'updated_at': row['updated_at'] ?? row['created_at'],
              }),
              businessName: row['business_name'] as String? ?? '',
              serviceName: row['service_name'] as String?,
            ),
          )
          .toList();
    });

class _OrderHistoryScreenState extends ConsumerState<OrderHistoryScreen> {
  bool _showHistory = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback(
      (_) => unawaited(_reload(refreshRequests: false)),
    );
  }

  Future<void> _reload({bool refreshRequests = true}) async {
    if (!mounted) return;
    final userId = ref.read(currentUserProvider)?.id;
    if (refreshRequests) {
      ref.invalidate(_customerRequestsProvider(userId ?? ''));
    }
    await ref.read(customerOrdersProvider.notifier).load(userId: userId);
  }

  void _openOrder(CustomerOrder order) => Navigator.of(context).push(
    MaterialPageRoute<void>(
      builder: (_) => OrderTrackingScreen(orderId: order.id),
    ),
  );

  @override
  Widget build(BuildContext context) {
    final state = ref.watch(customerOrdersProvider);
    final userId = ref.watch(currentUserProvider)?.id ?? '';
    final requests = ref.watch(_customerRequestsProvider(userId));
    final cart = ref.watch(cartProvider);
    final visibleOrders = state.orders
        .where((order) => order.isActive != _showHistory)
        .toList();
    final visibleRequests = (requests.valueOrNull ?? []).where((entry) {
      final closed = const {
        'completed',
        'cancelled',
        'declined',
        'rejected',
      }.contains(entry.request.status);
      return closed == _showHistory;
    }).toList();
    final hero = _showHistory
        ? null
        : visibleOrders
              .where(
                (order) =>
                    order.orderType == OrderType.foodDelivery ||
                    order.orderType == OrderType.platformOrder,
              )
              .firstOrNull;
    final palette = context.abashyaka;
    final localizations = MaterialLocalizations.of(context);

    return Scaffold(
      backgroundColor: palette.canvas,
      appBar: AppBar(
        title: const Text('Orders & bookings'),
        backgroundColor: palette.card,
        foregroundColor: palette.textPrimary,
        elevation: 0,
        surfaceTintColor: Colors.transparent,
        actions: [
          if (userId.isNotEmpty && cart.userId == userId && cart.hasLines)
            IconButton(
              tooltip: 'View cart',
              icon: const Icon(Icons.shopping_cart_outlined),
              onPressed: () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => const CustomerCartScreen(),
                ),
              ),
            ),
          IconButton(
            onPressed: state.isLoading ? null : () => unawaited(_reload()),
            tooltip: 'Refresh orders',
            icon: const Icon(Icons.refresh_rounded),
          ),
        ],
      ),
      body: RefreshIndicator(
        onRefresh: _reload,
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 28),
          children: [
            SegmentedButton<bool>(
              segments: const [
                ButtonSegment(
                  value: false,
                  label: Text('Active'),
                  icon: Icon(Icons.receipt_long_outlined),
                ),
                ButtonSegment(
                  value: true,
                  label: Text('History'),
                  icon: Icon(Icons.history_rounded),
                ),
              ],
              selected: {_showHistory},
              onSelectionChanged: (selection) =>
                  setState(() => _showHistory = selection.single),
            ),
            const SizedBox(height: 16),
            if (state.error != null)
              _ErrorBanner(
                message: state.error!,
                onRetry: () => unawaited(_reload()),
              ),
            if (!state.hasLoaded && state.isLoading)
              const Center(child: CircularProgressIndicator()),
            if (visibleOrders.isNotEmpty) ...[
              Text(
                _showHistory ? 'Past orders and bookings' : 'In progress',
                style: Theme.of(context).textTheme.titleMedium,
              ),
              const SizedBox(height: 8),
            ],
            if (hero != null)
              _ActiveOrderHeroCard(order: hero, onTap: () => _openOrder(hero)),
            for (final order in visibleOrders)
              _OrderCard(order: order, onTap: () => _openOrder(order)),
            if (state.hasMore)
              OutlinedButton(
                onPressed: state.isLoading
                    ? null
                    : () => ref
                          .read(customerOrdersProvider.notifier)
                          .loadMore(userId: userId.isEmpty ? null : userId),
                child: Text(state.isLoading ? 'Loading…' : 'Load more orders'),
              ),
            if (visibleRequests.isNotEmpty) ...[
              const SizedBox(height: 12),
              Text(
                _showHistory ? 'Past requests' : 'Upcoming & pending',
                style: Theme.of(context).textTheme.titleMedium,
              ),
              const SizedBox(height: 8),
              for (final entry in visibleRequests)
                Card(
                  color: palette.card,
                  child: ListTile(
                    leading: Icon(
                      entry.request.slotId == null
                          ? Icons.handyman_outlined
                          : Icons.event_outlined,
                      color: palette.accent,
                    ),
                    title: Text(entry.serviceName ?? 'Service request'),
                    subtitle: Text(
                      [
                        if (entry.request.referenceCode?.isNotEmpty == true)
                          '#${entry.request.referenceCode}',
                        entry.businessName,
                        entry.request.status.replaceAll('_', ' '),
                        if (entry.request.requestedFor case final time?)
                          '${localizations.formatMediumDate(time.toLocal())}, '
                              '${localizations.formatTimeOfDay(TimeOfDay.fromDateTime(time.toLocal()))}',
                      ].where((line) => line.isNotEmpty).join(' · '),
                    ),
                    trailing: entry.request.quotationTotalMinor > 0
                        ? Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Text(
                                '₹${(entry.request.quotationTotalMinor / 100).toStringAsFixed(0)}',
                                style: TextStyle(
                                  fontSize: 13,
                                  fontWeight: FontWeight.w700,
                                  color: palette.textPrimary,
                                ),
                              ),
                              const Icon(
                                Icons.chevron_right_rounded,
                              ),
                            ],
                          )
                        : const Icon(Icons.chevron_right_rounded),
                    onTap: () async {
                      await Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => ServiceRequestStatusScreen(
                            request: entry.request,
                            businessName: entry.businessName,
                            serviceName: entry.serviceName,
                          ),
                        ),
                      );
                      if (mounted) {
                        ref.invalidate(_customerRequestsProvider(userId));
                      }
                    },
                  ),
                ),
            ],
            if (requests.hasError)
              _ErrorBanner(
                message: 'Service requests could not be loaded.',
                onRetry: () =>
                    ref.invalidate(_customerRequestsProvider(userId)),
              ),
            if (requests.isLoading && visibleOrders.isEmpty)
              const Padding(
                padding: EdgeInsets.all(16),
                child: Center(child: CircularProgressIndicator()),
              ),
            if (!state.isLoading &&
                !requests.isLoading &&
                !requests.hasError &&
                state.error == null &&
                !state.hasMore &&
                visibleOrders.isEmpty &&
                visibleRequests.isEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 36),
                child: Center(
                  child: Text(
                    _showHistory
                        ? 'No completed or cancelled activity yet.'
                        : 'No active orders or bookings.',
                    style: Theme.of(context).textTheme.bodyMedium
                        ?.copyWith(color: palette.textMuted),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

/// 2026 Live Delivery Hero Card for active orders
class _ActiveOrderHeroCard extends StatelessWidget {
  final CustomerOrder order;
  final VoidCallback onTap;

  const _ActiveOrderHeroCard({required this.order, required this.onTap});

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    final currentStep = switch (order.status) {
      OrderStatus.placed => 1,
      OrderStatus.accepted ||
      OrderStatus.confirmed ||
      OrderStatus.preparing => 2,
      OrderStatus.readyForPickup || OrderStatus.outForDelivery => 3,
      OrderStatus.delivered || OrderStatus.completed => 4,
      _ => 1,
    };

    return Container(
      margin: const EdgeInsets.only(bottom: 16),
      decoration: BoxDecoration(
        gradient: LinearGradient(
          colors: palette.isDark
              ? [palette.accentSurface, palette.card]
              : const [Color(0xFFE6F9F1), Color(0xFFF8FAF9)],
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
        ),
        borderRadius: BorderRadius.circular(20),
        border: Border.all(
          color: palette.isDark ? palette.border : const Color(0xFFB8F2DC),
          width: 1.5,
        ),
        boxShadow: [
          BoxShadow(
            color: const Color(0xFF059669).withValues(alpha: 0.08),
            blurRadius: 10,
            offset: const Offset(0, 4),
          ),
        ],
      ),
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(20),
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 9,
                        vertical: 4,
                      ),
                      decoration: BoxDecoration(
                        color: const Color(0xFF059669),
                        borderRadius: BorderRadius.circular(20),
                      ),
                      child: const Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(
                            Icons.radar_rounded,
                            size: 13,
                            color: Colors.white,
                          ),
                          SizedBox(width: 5),
                          Text(
                            'LIVE TRACKING',
                            style: TextStyle(
                              color: Colors.white,
                              fontSize: 10.5,
                              fontWeight: FontWeight.w800,
                              letterSpacing: 0.5,
                            ),
                          ),
                        ],
                      ),
                    ),
                    if (order.etaMinutes > 0)
                      Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 9,
                          vertical: 3,
                        ),
                        decoration: BoxDecoration(
                          color: (palette.isDark
                              ? palette.successSurface
                              : const Color(0xFFDCFCE7)),
                          borderRadius: BorderRadius.circular(10),
                          border: Border.all(
                            color: (palette.isDark
                                ? palette.border
                                : const Color(0xFF86EFAC)),
                          ),
                        ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Icon(
                              Icons.timer_outlined,
                              size: 12,
                              color: (palette.isDark
                                  ? palette.success
                                  : const Color(0xFF15803D)),
                            ),
                            const SizedBox(width: 4),
                            Text(
                              '~${order.etaMinutes} mins ETA',
                              style: TextStyle(
                                fontSize: 11,
                                fontWeight: FontWeight.w700,
                                color: (palette.isDark
                                    ? palette.success
                                    : const Color(0xFF15803D)),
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
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            '${order.businessName} · Active',
                            style: TextStyle(
                              fontSize: 16,
                              fontWeight: FontWeight.w800,
                              color: palette.textPrimary,
                            ),
                          ),
                          const SizedBox(height: 2),
                          Text(
                            order.statusDisplay,
                            style: TextStyle(
                              fontSize: 13,
                              fontWeight: FontWeight.w600,
                              color: palette.isDark
                                  ? palette.accentSoft
                                  : const Color(0xFF059669),
                            ),
                          ),
                        ],
                      ),
                    ),
                    FilledButton.tonal(
                      onPressed: onTap,
                      style: FilledButton.styleFrom(
                        minimumSize: const Size(0, 54),
                        backgroundColor: const Color(0xFF059669),
                        foregroundColor: Colors.white,
                        padding: const EdgeInsets.symmetric(
                          horizontal: 14,
                          vertical: 8,
                        ),
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(12),
                        ),
                      ),
                      child: const Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Text(
                            'Track Live',
                            style: TextStyle(
                              fontWeight: FontWeight.w700,
                              fontSize: 12,
                            ),
                          ),
                          SizedBox(width: 4),
                          Icon(Icons.arrow_forward_rounded, size: 14),
                        ],
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 14),
                // 4-step progress row
                Row(
                  children: [
                    _StepItem(
                      label: 'Placed',
                      isActive: currentStep >= 1,
                      isCurrent: currentStep == 1,
                    ),
                    _StepConnector(isPassed: currentStep >= 2),
                    _StepItem(
                      label: 'Preparing',
                      isActive: currentStep >= 2,
                      isCurrent: currentStep == 2,
                    ),
                    _StepConnector(isPassed: currentStep >= 3),
                    _StepItem(
                      label: 'On the way',
                      isActive: currentStep >= 3,
                      isCurrent: currentStep == 3,
                    ),
                    _StepConnector(isPassed: currentStep >= 4),
                    _StepItem(
                      label: 'Delivered',
                      isActive: currentStep >= 4,
                      isCurrent: currentStep == 4,
                    ),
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

class _StepItem extends StatelessWidget {
  final String label;
  final bool isActive;
  final bool isCurrent;

  const _StepItem({
    required this.label,
    required this.isActive,
    required this.isCurrent,
  });

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Container(
          width: 18,
          height: 18,
          decoration: BoxDecoration(
            color: isActive ? const Color(0xFF059669) : palette.cardElevated,
            shape: BoxShape.circle,
            border: Border.all(
              color: isActive
                  ? const Color(0xFF059669)
                  : const Color(0xFFCBD5E1),
              width: 2,
            ),
            boxShadow: isCurrent
                ? [
                    BoxShadow(
                      color: const Color(0xFF059669).withValues(alpha: 0.3),
                      blurRadius: 6,
                      spreadRadius: 2,
                    ),
                  ]
                : null,
          ),
          child: isActive
              ? const Icon(Icons.check, size: 11, color: Colors.white)
              : null,
        ),
        const SizedBox(height: 4),
        Text(
          label,
          style: TextStyle(
            fontSize: 10,
            fontWeight: isCurrent
                ? FontWeight.w800
                : (isActive ? FontWeight.w600 : FontWeight.w500),
            color: isActive ? palette.textPrimary : palette.textMuted,
          ),
        ),
      ],
    );
  }
}

class _StepConnector extends StatelessWidget {
  final bool isPassed;

  const _StepConnector({required this.isPassed});

  @override
  Widget build(BuildContext context) {
    return Expanded(
      child: Container(
        height: 2.5,
        margin: const EdgeInsets.only(bottom: 16),
        decoration: BoxDecoration(
          color: isPassed ? const Color(0xFF059669) : const Color(0xFFE2E8F0),
          borderRadius: BorderRadius.circular(2),
        ),
      ),
    );
  }
}

class _OrderCard extends ConsumerWidget {
  const _OrderCard({required this.order, required this.onTap});
  final CustomerOrder order;
  final VoidCallback onTap;

  Future<void> _handleReorder(BuildContext context, WidgetRef ref) async {
    final userId = ref.read(currentUserProvider)?.id;
    if (userId == null || order.items.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('No reorderable items found in this order.'),
        ),
      );
      return;
    }
    final cart = ref.read(cartProvider);
    var replace = !cart.hasLines;
    if (cart.hasLines) {
      final sameMerchant = cart.businessId == order.businessId;
      replace =
          await showDialog<bool>(
            context: context,
            builder: (context) => AlertDialog(
              title: const Text('Replace current cart?'),
              content: Text(
                sameMerchant
                    ? 'Your current items will be replaced with the products from this order.'
                    : 'Your cart contains items from another merchant. Replace them?',
              ),
              actions: [
                TextButton(
                  onPressed: () => Navigator.pop(context, false),
                  child: const Text('Keep cart'),
                ),
                FilledButton(
                  style: FilledButton.styleFrom(
                    backgroundColor: const Color(0xFF059669),
                  ),
                  onPressed: () => Navigator.pop(context, true),
                  child: const Text('Replace cart'),
                ),
              ],
            ),
          ) ??
          false;
      if (!replace) return;
    }

    if (!context.mounted) return;

    ScaffoldMessenger.of(context).showSnackBar(
      const SnackBar(
        content: Text('Adding items to cart…'),
        duration: Duration(seconds: 1),
      ),
    );

    final result = await ref
        .read(cartProvider.notifier)
        .rebuildFromOrder(
          userId: userId,
          businessId: order.businessId,
          businessName: order.businessName,
          items: order.items
              .map(
                (item) => {
                  'product_id': item.id,
                  'quantity': item.quantity,
                  'name': item.name,
                },
              )
              .toList(),
          replaceExisting: replace,
        );

    if (!context.mounted) return;
    ScaffoldMessenger.of(context)
        .showSnackBar(SnackBar(content: Text(result.message)));
    if (result.ready) {
      final proceed = await Navigator.of(context).push<bool>(
        MaterialPageRoute(builder: (_) => const CustomerCartScreen()),
      );
      if (proceed == true && context.mounted) {
        await Navigator.of(context).push(
          MaterialPageRoute(
            builder: (_) => CheckoutReviewScreen(
              businessId: order.businessId,
              businessName: order.businessName,
            ),
          ),
        );
      }
    }
  }

  void _showReceipt(BuildContext context) {
    showDialog<void>(
      context: context,
      builder: (ctx) => _ReceiptBillDialog(order: order),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final palette = context.abashyaka;
    final kind = switch (order.orderType) {
      OrderType.foodDelivery =>
        order.platformVertical == 'retail' ? 'Shop order' : 'Food order',
      OrderType.platformOrder =>
        order.platformVertical == 'grocery'
            ? 'Grocery order'
            : 'Abashyaka Food order',
      OrderType.tableReservation => 'Table reservation',
      OrderType.hotelBooking => 'Stay booking',
      OrderType.serviceBooking => 'Service booking',
    };

    final isDelivered =
        order.status == OrderStatus.delivered ||
        order.status == OrderStatus.completed;
    final isCancelled =
        order.status == OrderStatus.cancelled ||
        order.status == OrderStatus.rejected;
    final scheme = Theme.of(context).colorScheme;
    final statusColor = isDelivered
        ? palette.success
        : isCancelled
        ? scheme.onErrorContainer
        : palette.isDark
        ? palette.accentSoft
        : AbashyakaColors.information;
    final statusSurface = isDelivered
        ? palette.successSurface
        : isCancelled
        ? scheme.errorContainer
        : palette.isDark
        ? palette.accentSurface
        : AbashyakaColors.informationSurface;

    return Card(
      margin: const EdgeInsets.only(bottom: 14),
      elevation: 0,
      color: palette.card,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(18),
        side: BorderSide(color: palette.border),
      ),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(18),
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              // Top Row: Avatar, Store Details, Status Badge
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  ClipRRect(
                    borderRadius: BorderRadius.circular(12),
                    child: SizedBox(
                      width: 44,
                      height: 44,
                      child: CategoryThemedPlaceholder(
                        categorySlug:
                            order.platformVertical ??
                            (order.orderType == OrderType.foodDelivery
                                ? 'food'
                                : 'grocery'),
                        businessName: order.businessName,
                        isAvatar: true,
                      ),
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          order.businessName,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: 15,
                            fontWeight: FontWeight.w700,
                            color: palette.textPrimary,
                          ),
                        ),
                        const SizedBox(height: 3),
                        Text(
                          '$kind · ${order.createdAt.toLocal().toString().substring(0, 16)}',
                          style: TextStyle(
                            fontSize: 12,
                            color: palette.textMuted,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(width: 8),
                  // Semantic Status Badge
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 8,
                      vertical: 3.5,
                    ),
                    decoration: BoxDecoration(
                      color: statusSurface,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(
                        color: statusColor.withValues(alpha: 0.25),
                      ),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Icon(
                          isDelivered
                              ? Icons.check_circle_rounded
                              : isCancelled
                              ? Icons.cancel_rounded
                              : Icons.timelapse_rounded,
                          size: 12,
                          color: statusColor,
                        ),
                        const SizedBox(width: 4),
                        Text(
                          order.statusDisplay,
                          style: TextStyle(
                            fontSize: 11,
                            fontWeight: FontWeight.w700,
                            color: statusColor,
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),

              // Itemized Preview Row (if items present)
              if (order.items.isNotEmpty) ...[
                const SizedBox(height: 10),
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 10,
                    vertical: 6,
                  ),
                  decoration: BoxDecoration(
                    color: palette.cardElevated,
                    borderRadius: BorderRadius.circular(10),
                    border: Border.all(color: palette.border),
                  ),
                  child: Row(
                    children: [
                      Icon(
                        Icons.shopping_bag_outlined,
                        size: 14,
                        color: palette.textMuted,
                      ),
                      const SizedBox(width: 6),
                      Expanded(
                        child: Text(
                          order.items
                              .map((i) => '${i.quantity}x ${i.name}')
                              .join(', '),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: 12,
                            color: palette.textSecondary,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ],

              const SizedBox(height: 12),
              Divider(height: 1, color: palette.border),
              const SizedBox(height: 10),

              // Bottom Row: Total Price & Quick Action Buttons
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Row(
                    children: [
                      Text(
                        '₹${order.grandTotal.toStringAsFixed(2)}',
                        style: TextStyle(
                          fontSize: 14.5,
                          fontWeight: FontWeight.w800,
                          color: palette.textPrimary,
                        ),
                      ),
                      if (order.paymentMethod != null ||
                          order.paymentStatus.isNotEmpty) ...[
                        const SizedBox(width: 6),
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 5,
                            vertical: 2,
                          ),
                          decoration: BoxDecoration(
                            color: palette.cardElevated,
                            borderRadius: BorderRadius.circular(6),
                          ),
                          child: Text(
                            order.paymentMethod?.toUpperCase() ??
                                (order.paymentStatus == 'paid'
                                    ? 'PAID'
                                    : 'COD'),
                            style: TextStyle(
                              fontSize: 9.5,
                              fontWeight: FontWeight.w700,
                              color: palette.textSecondary,
                            ),
                          ),
                        ),
                      ],
                    ],
                  ),
                  Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      // Point 2: Reorder Button (for completed orders with items)
                      if (!order.isActive && order.items.isNotEmpty) ...[
                        OutlinedButton(
                          key: ValueKey('reorder_${order.id}'),
                          style: OutlinedButton.styleFrom(
                            foregroundColor: palette.success,
                            side: const BorderSide(color: Color(0xFFB8F2DC)),
                            backgroundColor: palette.successSurface,
                            padding: const EdgeInsets.symmetric(
                              horizontal: 8,
                              vertical: 2,
                            ),
                            minimumSize: const Size(0, 30),
                            tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                            shape: RoundedRectangleBorder(
                              borderRadius: BorderRadius.circular(8),
                            ),
                          ),
                          onPressed: () => _handleReorder(context, ref),
                          child: const Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Icon(Icons.replay_rounded, size: 13),
                              SizedBox(width: 3),
                              Text(
                                'Reorder',
                                style: TextStyle(
                                  fontSize: 11,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                            ],
                          ),
                        ),
                        const SizedBox(width: 6),
                      ],

                      // Point 2: View Bill / Receipt Modal or Track Live
                      OutlinedButton.icon(
                        key: ValueKey('view_bill_${order.id}'),
                        style: OutlinedButton.styleFrom(
                          foregroundColor: palette.success,
                          side: BorderSide(color: palette.border),
                          backgroundColor: palette.card,
                          padding: const EdgeInsets.symmetric(
                            horizontal: 8,
                            vertical: 2,
                          ),
                          minimumSize: const Size(0, 30),
                          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                          shape: RoundedRectangleBorder(
                            borderRadius: BorderRadius.circular(8),
                          ),
                        ),
                        onPressed: order.isActive
                            ? onTap
                            : () => _showReceipt(context),
                        icon: Icon(
                          order.isActive
                              ? Icons.moped_rounded
                              : Icons.receipt_long_outlined,
                          size: 13,
                        ),
                        label: Text(
                          order.isActive ? 'Track Live' : 'View Bill',
                          style: const TextStyle(
                            fontSize: 11,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Order Bill Dialog with View & Download PDF options
class _ReceiptBillDialog extends StatefulWidget {
  final CustomerOrder order;

  const _ReceiptBillDialog({required this.order});

  @override
  State<_ReceiptBillDialog> createState() => _ReceiptBillDialogState();
}

class _ReceiptBillDialogState extends State<_ReceiptBillDialog> {
  BillingDocument? _readyDoc;
  bool _loadingDoc = true;
  bool _downloading = false;

  @override
  void initState() {
    super.initState();
    _loadDocument();
  }

  Future<void> _loadDocument() async {
    try {
      final res = await apiClient.get('/orders/${widget.order.id}/documents');
      final raw = res.data is List
          ? res.data as List<dynamic>
          : (res.data as Map<String, dynamic>?)?['data'] as List<dynamic>? ??
              const [];
      final docs = raw
          .whereType<Map<String, dynamic>>()
          .map(BillingDocument.fromJson)
          .toList(growable: false);
      BillingDocument? picked;
      for (final d in docs) {
        if (d.pdfStatus == 'generated') {
          picked = d;
          break;
        }
      }
      picked ??= docs.isNotEmpty ? docs.first : null;
      if (!mounted) return;
      setState(() {
        _readyDoc = picked;
        _loadingDoc = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() => _loadingDoc = false);
    }
  }

  String? get _docId {
    final doc = _readyDoc;
    if (doc != null && doc.id.isNotEmpty) return doc.id;
    final fallback = widget.order.billingDocumentId ?? '';
    return fallback.isNotEmpty ? fallback : null;
  }

  String get _docNumber {
    final doc = _readyDoc;
    if (doc != null && doc.documentNumber.isNotEmpty) {
      return doc.documentNumber;
    }
    final fallback = widget.order.billingDocumentNumber ?? '';
    if (fallback.isNotEmpty) return fallback;
    final id = widget.order.id;
    return 'BILL-${id.length > 8 ? id.substring(0, 8).toUpperCase() : id.toUpperCase()}';
  }

  Future<void> _viewBillPdf() async {
    final docId = _docId;
    if (docId == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Official PDF bill is not generated for this order yet.'),
        ),
      );
      return;
    }
    final docNum = _docNumber;
    final isSynthetic = _readyDoc?.isSyntheticQa ?? false;
    final navigator = Navigator.of(context);
    navigator.pop();
    navigator.push(
      MaterialPageRoute<void>(
        builder: (_) => BillingPdfViewerScreen(
          title: docNum,
          documentNumber: docNum,
          pdfPath: '/billing/documents/$docId/pdf',
          service: BillingDocumentService(apiClient.dio),
          isSyntheticQa: isSynthetic,
        ),
      ),
    );
  }

  Future<void> _downloadBillPdf() async {
    final docId = _docId;
    if (docId == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Official PDF bill is not generated for this order yet.'),
        ),
      );
      return;
    }
    setState(() => _downloading = true);
    try {
      final service = BillingDocumentService(apiClient.dio);
      final bytes = await service.fetchPdfBytes('/billing/documents/$docId/pdf');
      await Printing.sharePdf(
        bytes: bytes,
        filename: BillingDocumentService.sanitizeFilename(_docNumber),
      );
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Could not download PDF bill. Please try again.')),
      );
    } finally {
      if (mounted) setState(() => _downloading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final order = widget.order;
    final palette = context.abashyaka;
    return Dialog(
      backgroundColor: palette.card,
      insetPadding: const EdgeInsets.symmetric(horizontal: 18, vertical: 24),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(20),
        side: BorderSide(color: palette.border),
      ),
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 420),
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(20, 16, 20, 20),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              // Header
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Flexible(
                              child: Text(
                                order.businessName,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: TextStyle(
                                  fontSize: 17,
                                  fontWeight: FontWeight.w800,
                                  color: palette.textPrimary,
                                ),
                              ),
                            ),
                            const SizedBox(width: 6),
                            Icon(
                              Icons.verified_rounded,
                              size: 16,
                              color: palette.accent,
                            ),
                          ],
                        ),
                        const SizedBox(height: 3),
                        Text(
                          'Order #${order.id.length > 8 ? order.id.substring(0, 8).toUpperCase() : order.id.toUpperCase()}',
                          style: TextStyle(
                            fontSize: 12,
                            color: palette.textSecondary,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(width: 8),
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 9,
                      vertical: 4,
                    ),
                    decoration: BoxDecoration(
                      color: palette.successSurface,
                      borderRadius: BorderRadius.circular(10),
                      border: Border.all(
                        color: palette.success.withValues(alpha: 0.25),
                      ),
                    ),
                    child: Text(
                      order.statusDisplay.toUpperCase(),
                      style: TextStyle(
                        fontSize: 10,
                        fontWeight: FontWeight.w800,
                        color: palette.success,
                      ),
                    ),
                  ),
                  const SizedBox(width: 4),
                  IconButton(
                    visualDensity: VisualDensity.compact,
                    padding: EdgeInsets.zero,
                    constraints: const BoxConstraints(minWidth: 28, minHeight: 28),
                    onPressed: () => Navigator.pop(context),
                    icon: Icon(Icons.close, size: 18, color: palette.textSecondary),
                  ),
                ],
              ),

              const SizedBox(height: 12),
              Divider(color: palette.border),
              const SizedBox(height: 10),

              // Itemized Table
              Text(
                'ITEMS BREAKDOWN (${order.items.length})',
                style: TextStyle(
                  fontSize: 11,
                  fontWeight: FontWeight.w800,
                  color: palette.textMuted,
                  letterSpacing: 0.5,
                ),
              ),
              const SizedBox(height: 8),

              if (order.items.isEmpty)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 6),
                  child: Text(
                    order.orderType == OrderType.tableReservation
                        ? 'Table reservation for ${order.tableGuests ?? 2} guests'
                        : 'Order package fulfillment',
                    style: TextStyle(
                      fontSize: 13,
                      color: palette.textSecondary,
                    ),
                  ),
                )
              else
                for (final item in order.items)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 4),
                    child: Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        Expanded(
                          child: Text(
                            '${item.quantity}x ${item.name}',
                            style: TextStyle(
                              fontSize: 13,
                              fontWeight: FontWeight.w600,
                              color: palette.textPrimary,
                            ),
                          ),
                        ),
                        Text(
                          '₹${item.subtotal.toStringAsFixed(2)}',
                          style: TextStyle(
                            fontSize: 13,
                            fontWeight: FontWeight.w700,
                            color: palette.textPrimary,
                          ),
                        ),
                      ],
                    ),
                  ),

              const SizedBox(height: 10),
              Divider(color: palette.border),
              const SizedBox(height: 8),

              // Total Calculation
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    'Item total',
                    style: TextStyle(
                      fontSize: 13,
                      color: palette.textSecondary,
                    ),
                  ),
                  Text(
                    '₹${order.itemTotal > 0 ? order.itemTotal.toStringAsFixed(2) : order.grandTotal.toStringAsFixed(2)}',
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w600,
                      color: palette.textPrimary,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 4),
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    'Delivery fee',
                    style: TextStyle(
                      fontSize: 13,
                      color: palette.textSecondary,
                    ),
                  ),
                  Text(
                    order.deliveryFee > 0
                        ? '₹${order.deliveryFee.toStringAsFixed(2)}'
                        : 'FREE',
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w600,
                      color: palette.success,
                    ),
                  ),
                ],
              ),
              if (order.tax > 0) ...[
                const SizedBox(height: 4),
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Text(
                      'Taxes & Charges (GST)',
                      style: TextStyle(
                        fontSize: 13,
                        color: palette.textSecondary,
                      ),
                    ),
                    Text(
                      '₹${order.tax.toStringAsFixed(2)}',
                      style: TextStyle(
                        fontSize: 13,
                        fontWeight: FontWeight.w600,
                        color: palette.textPrimary,
                      ),
                    ),
                  ],
                ),
              ],
              const SizedBox(height: 8),
              Divider(color: palette.border),
              const SizedBox(height: 8),

              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    'Grand Total',
                    style: TextStyle(
                      fontSize: 16,
                      fontWeight: FontWeight.w800,
                      color: palette.textPrimary,
                    ),
                  ),
                  Text(
                    '₹${order.grandTotal.toStringAsFixed(2)}',
                    style: TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w900,
                      color: palette.success,
                    ),
                  ),
                ],
              ),

              const SizedBox(height: 12),
              Container(
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: palette.cardElevated,
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(color: palette.border),
                ),
                child: Row(
                  children: [
                    Icon(
                      Icons.payment_rounded,
                      size: 16,
                      color: palette.success,
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        'Payment: ${order.paymentMethod?.toUpperCase() ?? (order.paymentStatus == 'paid' ? 'PAID ONLINE' : 'CASH ON DELIVERY')}',
                        style: TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w700,
                          color: palette.textSecondary,
                        ),
                      ),
                    ),
                  ],
                ),
              ),

              if (_loadingDoc)
                Padding(
                  padding: const EdgeInsets.only(top: 10),
                  child: Row(
                    children: [
                      const SizedBox(
                        width: 14,
                        height: 14,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      ),
                      const SizedBox(width: 8),
                      Text(
                        'Checking invoice PDF...',
                        style: TextStyle(fontSize: 12, color: palette.textSecondary),
                      ),
                    ],
                  ),
                ),

              const SizedBox(height: 16),
              Row(
                children: [
                  Expanded(
                    child: OutlinedButton.icon(
                      style: OutlinedButton.styleFrom(
                        foregroundColor: palette.success,
                        side: BorderSide(color: palette.success.withValues(alpha: 0.4)),
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(12),
                        ),
                        padding: const EdgeInsets.symmetric(vertical: 12),
                      ),
                      onPressed: (_loadingDoc || _downloading) ? null : _downloadBillPdf,
                      icon: _downloading
                          ? const SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.download_rounded, size: 18),
                      label: Text(
                        _downloading ? 'Saving...' : 'Download',
                        style: const TextStyle(fontWeight: FontWeight.w700),
                      ),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: FilledButton.icon(
                      style: FilledButton.styleFrom(
                        backgroundColor: const Color(0xFF059669),
                        foregroundColor: Colors.white,
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(12),
                        ),
                        padding: const EdgeInsets.symmetric(vertical: 12),
                      ),
                      onPressed: _loadingDoc ? null : _viewBillPdf,
                      icon: const Icon(Icons.picture_as_pdf_outlined, size: 18),
                      label: const Text(
                        'View',
                        style: TextStyle(fontWeight: FontWeight.w700),
                      ),
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _ErrorBanner extends StatelessWidget {
  const _ErrorBanner({required this.message, required this.onRetry});
  final String message;
  final VoidCallback onRetry;
  @override
  Widget build(BuildContext context) => Card(
    color: Theme.of(context).colorScheme.errorContainer,
    margin: const EdgeInsets.only(bottom: 12),
    shape: RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(12),
      side: BorderSide(color: context.abashyaka.border),
    ),
    child: ListTile(
      textColor: Theme.of(context).colorScheme.onErrorContainer,
      title: const Text(
        'Could not refresh orders',
        style: TextStyle(fontWeight: FontWeight.w700, fontSize: 13),
      ),
      subtitle: Text(message, style: const TextStyle(fontSize: 12)),
      trailing: IconButton(onPressed: onRetry, icon: const Icon(Icons.refresh)),
    ),
  );
}
