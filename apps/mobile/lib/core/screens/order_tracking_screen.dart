import 'dart:async';
import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';
import 'package:abashyaka_mobile/core/models/business.dart';
import 'package:abashyaka_mobile/core/models/customer_order.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/screens/billing_pdf_viewer_screen.dart';
import 'package:abashyaka_mobile/core/services/billing_document_service.dart';
import 'package:abashyaka_mobile/core/network/customer_order_sse.dart';
import 'package:abashyaka_mobile/core/providers/app_provider.dart';
import 'package:abashyaka_mobile/core/providers/cart_provider.dart';
import 'package:abashyaka_mobile/core/providers/customer_orders_provider.dart';
import 'package:abashyaka_mobile/core/screens/customer_cart_screen.dart';
import 'package:abashyaka_mobile/core/screens/order_payment_card.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';
import 'package:abashyaka_mobile/core/widgets/category_placeholder.dart';

part 'order_tracking/order_timeline_widgets.dart';

class OrderTrackingScreen extends ConsumerStatefulWidget {
  final String orderId;
  const OrderTrackingScreen({super.key, required this.orderId});

  @override
  ConsumerState<OrderTrackingScreen> createState() =>
      _OrderTrackingScreenState();
}

@visibleForTesting
String? resolveCustomerDeliveryState(
  String? executionState,
  String? dispatchState,
) {
  if (executionState == null || executionState == 'not_started') {
    return dispatchState ?? executionState;
  }
  return executionState;
}

class _OrderTrackingScreenState extends ConsumerState<OrderTrackingScreen> {
  CustomerOrder? _order;
  bool _loading = true;
  String? _error;
  String? _deliveryDispatchState;
  String? _deliveryExecutionState;
  List<Map<String, dynamic>> _deliveryHistory = const [];
  String? _deliveryHistoryError;
  bool _riderAssigned = false;
  bool _notFound = false;
  CancelToken? _streamToken;
  Timer? _reconciliationTimer;
  Timer? _reconnectTimer;
  Completer<void>? _reconnectWait;
  bool _streamStopped = false;
  bool _liveConnected = false;
  bool _hasConnected = false;
  int _reconnectAttempt = 0;
  DateTime? _lastUpdatedAt;
  bool _refreshInFlight = false;
  bool _refreshAgain = false;
  CustomerOrderEventGate? _eventGate;
  bool _supportSubmitting = false;
  bool _reordering = false;

  @override
  void initState() {
    super.initState();
    _loadOrder();
  }

  @override
  Widget build(BuildContext context) {
    ref.listen<AppUser?>(currentUserProvider, (previous, next) {
      if (previous?.id != next?.id) _onAccountChanged(next);
    });
    return _buildScreen(context);
  }

  Future<void> _loadOrder({bool silent = false}) async {
    final requestedUserId = ref.read(currentUserProvider)?.id;
    if (requestedUserId == null) return;
    if (!silent && mounted) {
      setState(() {
        _loading = true;
        _error = null;
        _notFound = false;
      });
    }
    try {
      final order = await ref
          .read(customerOrdersProvider.notifier)
          .fetchOrderById(widget.orderId);
      if (!mounted || ref.read(currentUserProvider)?.id != requestedUserId) {
        return;
      }
      setState(() {
        _order = order;
        _loading = false;
        _error = null;
        _notFound = false;
        _lastUpdatedAt = DateTime.now();
      });
      _startStatusStream();
      await _loadDispatchStatus();
    } on DioException catch (error) {
      if (!mounted || ref.read(currentUserProvider)?.id != requestedUserId) {
        return;
      }
      setState(() {
        _loading = false;
        _notFound = error.response?.statusCode == 404;
        _error = _notFound
            ? 'This order is missing or is not available to this account.'
            : 'Order details could not be loaded. Check your connection and retry.';
      });
    } catch (_) {
      if (!mounted || ref.read(currentUserProvider)?.id != requestedUserId) {
        return;
      }
      setState(() {
        _loading = false;
        _error = 'Order details could not be loaded. Check your connection and retry.';
      });
    }
  }

  void _startStatusStream() {
    final userId = ref.read(currentUserProvider)?.id;
    if (_streamStopped ||
        userId == null ||
        _streamToken != null ||
        _isTerminal) {
      return;
    }
    final token = CancelToken();
    _streamToken = token;
    _eventGate = CustomerOrderEventGate(widget.orderId);
    _liveConnected = false;
    _reconciliationTimer ??= Timer.periodic(
      const Duration(seconds: 30),
      (_) => unawaited(_queueServerRefresh()),
    );
    unawaited(_consumeStatusEvents(token));
  }

  bool get _isTerminal =>
      _order?.status == OrderStatus.delivered ||
      _order?.status == OrderStatus.completed ||
      _order?.status == OrderStatus.cancelled ||
      _order?.status == OrderStatus.rejected ||
      const {
        'delivered',
        'returned',
        'cancelled',
      }.contains(_deliveryExecutionState);

  Future<void> _consumeStatusEvents(CancelToken token) async {
    try {
      while (mounted && !_streamStopped && !token.isCancelled) {
        try {
          final response = await apiClient.get<ResponseBody>(
            '/events',
            queryParameters: {'order_id': widget.orderId},
            options: Options(responseType: ResponseType.stream),
            cancelToken: token,
          );
          final body = response.data;
          if (body == null) throw StateError('Empty order event stream');
          final lines = body.stream
              .timeout(const Duration(seconds: 45))
              .cast<List<int>>()
              .transform(utf8.decoder)
              .transform(const LineSplitter());
          await for (final event in parseServerSentEvents(lines)) {
            if (!mounted || _streamStopped || token.isCancelled) break;
            final gate = _eventGate;
            if (gate == null || !gate.shouldReconcile(event)) continue;
            if (event.event == 'connected') {
              _reconnectAttempt = 0;
              _hasConnected = true;
              _setLiveConnection(true);
              await _queueServerRefresh();
            } else {
              await _queueServerRefresh();
            }
            if (_isTerminal) break;
          }
          if (mounted &&
              !_streamStopped &&
              !token.isCancelled &&
              !_isTerminal) {
            throw StateError('Order event stream ended');
          }
        } catch (_) {
          if (!mounted || _streamStopped || token.isCancelled || _isTerminal) {
            break;
          }
        }
        if (!mounted || _streamStopped || token.isCancelled || _isTerminal) {
          break;
        }
        _setLiveConnection(false);
        await _queueServerRefresh();
        final seconds = 1 << _reconnectAttempt.clamp(0, 5);
        _reconnectAttempt = (_reconnectAttempt + 1).clamp(0, 5);
        final wait = Completer<void>();
        _reconnectWait = wait;
        _reconnectTimer = Timer(Duration(seconds: seconds), () {
          if (!wait.isCompleted) wait.complete();
        });
        await wait.future;
        _reconnectTimer = null;
        _reconnectWait = null;
      }
    } finally {
      if (identical(_streamToken, token)) {
        _streamToken = null;
        if (_isTerminal || _streamStopped) {
          _reconciliationTimer?.cancel();
          _reconciliationTimer = null;
        }
      }
    }
  }

  void _setLiveConnection(bool connected) {
    if (!mounted || _liveConnected == connected) return;
    setState(() => _liveConnected = connected);
  }

  Future<void> _queueServerRefresh() async {
    if (_refreshInFlight) {
      _refreshAgain = true;
      return;
    }
    _refreshInFlight = true;
    try {
      do {
        _refreshAgain = false;
        await _loadOrder(silent: true);
      } while (mounted && _refreshAgain && !_streamStopped);
    } finally {
      _refreshInFlight = false;
    }
  }

  void _stopStatusStream() {
    _reconnectTimer?.cancel();
    _reconnectTimer = null;
    if (_reconnectWait?.isCompleted == false) _reconnectWait!.complete();
    _reconnectWait = null;
    _reconciliationTimer?.cancel();
    _reconciliationTimer = null;
    final token = _streamToken;
    _streamToken = null;
    _eventGate = null;
    token?.cancel('Order tracking identity or screen changed');
    if (mounted && _liveConnected) setState(() => _liveConnected = false);
  }

  void _onAccountChanged(AppUser? user) {
    _stopStatusStream();
    if (!mounted) return;
    setState(() {
      _order = null;
      _deliveryDispatchState = null;
      _deliveryExecutionState = null;
      _deliveryHistory = const [];
      _deliveryHistoryError = null;
      _riderAssigned = false;
      _hasConnected = false;
      _reconnectAttempt = 0;
      _error = user == null ? 'Sign in to view this order.' : null;
      _loading = user != null;
      _lastUpdatedAt = null;
    });
    if (user != null) unawaited(_loadOrder());
  }

  bool get _usesDeliveryTracking {
    final order = _order;
    return order != null &&
        order.isDelivery &&
        (order.orderSource == 'platform_catalog' ||
            order.orderSource == 'merchant_catalog');
  }

  Future<void> _loadDispatchStatus() async {
    final order = _order;
    if (!_usesDeliveryTracking) return;
    final customerId = ref.read(currentUserProvider)?.id;
    bool isCurrentRequest() =>
        mounted &&
        identical(_order, order) &&
        ref.read(currentUserProvider)?.id == customerId;
    try {
      final response = await apiClient.get(
        '/orders/${Uri.encodeComponent(widget.orderId)}/delivery-status',
      );
      final data =
          (response.data as Map<String, dynamic>)['data']
              as Map<String, dynamic>;
      if (!isCurrentRequest()) return;
      setState(() {
        _deliveryDispatchState = data['delivery_state']?.toString();
        _deliveryExecutionState = data['execution_state']?.toString();
        _riderAssigned = data['rider_assigned'] == true;
      });
      final historyResponse = await apiClient.get(
        '/orders/${Uri.encodeComponent(widget.orderId)}/delivery-history',
      );
      final historyData =
          (historyResponse.data as Map<String, dynamic>)['data']
              as List<dynamic>? ??
          const [];
      if (isCurrentRequest()) {
        setState(() {
          _deliveryHistory = historyData
              .whereType<Map<String, dynamic>>()
              .toList(growable: false);
          _deliveryHistoryError = null;
          _lastUpdatedAt = DateTime.now();
        });
        if (_isTerminal) _stopStatusStream();
      }
    } catch (_) {
      if (isCurrentRequest()) {
        setState(
          () => _deliveryHistoryError = 'Order history is temporarily unavailable. The latest confirmed status is shown; it will retry automatically.',
        );
      }
    }
  }

  Future<void> _showDeliveryCode() async {
    final customerId = ref.read(currentUserProvider)?.id;
    if (customerId == null ||
        !_usesDeliveryTracking ||
        _isTerminal ||
        _deliveryExecutionState != 'en_route') {
      return;
    }
    try {
      final response = await apiClient.post(
        '/orders/${Uri.encodeComponent(widget.orderId)}/delivery-code',
      );
      final data =
          (response.data as Map<String, dynamic>)['data']
              as Map<String, dynamic>;
      if (!mounted ||
          ref.read(currentUserProvider)?.id != customerId ||
          _isTerminal ||
          _deliveryExecutionState != 'en_route') {
        return;
      }
      await showDialog<void>(
        context: context,
        builder: (context) => AlertDialog(
          title: const Text('Your delivery code'),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Text(
                'Share this code with the assigned rider only when your order is physically handed to you.',
              ),
              const SizedBox(height: 16),
              SelectableText(
                data['delivery_code']?.toString() ?? '',
                style: const TextStyle(
                  fontSize: 30,
                  fontWeight: FontWeight.w800,
                  letterSpacing: 5,
                  color: AppTheme.emerald,
                ),
              ),
              const SizedBox(height: 8),
              Text('Expires in ${data['expires_in_seconds'] ?? 0} seconds.'),
            ],
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context),
              child: const Text('Close'),
            ),
          ],
        ),
      );
    } on DioException catch (error) {
      if (!mounted) return;
      final message = error.response?.statusCode == 429
          ? 'A code was recently requested. Wait briefly before requesting another.'
          : 'Delivery code is available after the rider starts the delivery.';
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text(message)));
    } catch (_) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text(
              'Could not request a delivery code. Check your connection and retry.',
            ),
          ),
        );
      }
    }
  }

  @override
  void dispose() {
    _streamStopped = true;
    _reconciliationTimer?.cancel();
    _reconnectTimer?.cancel();
    if (_reconnectWait?.isCompleted == false) _reconnectWait!.complete();
    _streamToken?.cancel('Order detail screen disposed');
    super.dispose();
  }

  Widget _buildScreen(BuildContext context) {
    if (_loading && _order == null) {
      return const Scaffold(body: Center(child: CircularProgressIndicator()));
    }
    if (_order == null) {
      return Scaffold(
        appBar: AppBar(title: const Text('Order details')),
        body: _LoadFailure(
          notFound: _notFound,
          message: _error ?? 'Order details could not be loaded.',
          onRetry: () => _loadOrder(),
        ),
      );
    }
    final order = _order!;
    return Scaffold(
      backgroundColor: context.abashyaka.canvas,
      appBar: AppBar(
        leading: Navigator.canPop(context)
            ? IconButton(
                icon: const Icon(Icons.arrow_back_rounded),
                tooltip: 'Back',
                onPressed: () => Navigator.of(context).pop(),
              )
            : null,
        title: const Text('Order details'),
        elevation: 0,
        backgroundColor: context.abashyaka.card,
        foregroundColor: context.abashyaka.textPrimary,
        actions: [
          IconButton(
            onPressed: _loading ? null : () => _loadOrder(),
            tooltip: 'Refresh order',
            icon: const Icon(Icons.refresh_rounded),
          ),
        ],
      ),
      body: RefreshIndicator(
        onRefresh: () => _loadOrder(silent: true),
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 28),
          children: [
            if (_error != null) _InlineError(message: _error!),
            _SummaryCard(order: order),
            if (_deliveryDispatchState != null)
              _DispatchStatusCard(
                state: _deliveryDispatchState!,
                riderAssigned: _riderAssigned,
                executionState: _deliveryExecutionState,
              ),
            if ((order.orderType == OrderType.foodDelivery ||
                    order.orderType == OrderType.platformOrder) &&
                order.isDelivery)
              _DeliveryTruthCard(order: order),
            if (_usesDeliveryTracking) ...[
              _LiveConnectionCard(
                connected: _liveConnected,
                hasConnected: _hasConnected,
                lastUpdatedAt: _lastUpdatedAt,
                terminal: _isTerminal,
              ),
              _UnifiedOrderTimeline(
                order: order,
                state: resolveCustomerDeliveryState(
                  _deliveryExecutionState,
                  _deliveryDispatchState,
                ),
                events: _deliveryHistory,
                error: _deliveryHistoryError,
              ),
              if (!_isTerminal && _deliveryExecutionState == 'en_route') ...[
                const SizedBox(height: 4),
                FilledButton.icon(
                  onPressed: _showDeliveryCode,
                  style: FilledButton.styleFrom(
                    backgroundColor: AppTheme.emerald,
                    foregroundColor: AbashyakaColors.pureWhite,
                    padding: const EdgeInsets.symmetric(vertical: 13),
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(12),
                    ),
                  ),
                  icon: const Icon(Icons.key_rounded, size: 18),
                  label: const Text(
                    'Show delivery verification code',
                    style: TextStyle(fontWeight: FontWeight.w700),
                  ),
                ),
                const SizedBox(height: 10),
              ],
            ],
            if (!_usesDeliveryTracking) _StatusTimeline(order: order),
            _OrderItemsCard(order: order),
            OrderPaymentCard(
              orderId: order.id,
              paymentStatus: order.paymentStatus,
              paymentMethod: order.paymentMethod,
            ),
            const SizedBox(height: 12),
            OrderBillingDocumentsCard(orderId: order.id),
            const SizedBox(height: 12),
            if (_canCancel(order)) ...[
              OutlinedButton.icon(
                onPressed: () => _confirmCancel(order),
                style: OutlinedButton.styleFrom(
                  foregroundColor: Theme.of(context)
                      .colorScheme
                      .onErrorContainer,
                  side: BorderSide(
                    color: Theme.of(context).colorScheme.onErrorContainer
                        .withValues(alpha: 0.25),
                  ),
                  backgroundColor: Theme.of(context).colorScheme.errorContainer,
                  padding: const EdgeInsets.symmetric(vertical: 13),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(12),
                  ),
                ),
                icon: const Icon(Icons.cancel_outlined, size: 18),
                label: const Text(
                  'Cancel order',
                  style: TextStyle(fontWeight: FontWeight.w700),
                ),
              ),
              const SizedBox(height: 10),
            ],
            if (order.orderType == OrderType.foodDelivery &&
                order.status != OrderStatus.cancelled) ...[
              FilledButton.icon(
                onPressed: _reordering ? null : () => _reorder(order),
                style: FilledButton.styleFrom(
                  backgroundColor: AppTheme.emerald,
                  foregroundColor: AbashyakaColors.pureWhite,
                  padding: const EdgeInsets.symmetric(vertical: 13),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(12),
                  ),
                ),
                icon: _reordering
                    ? const SizedBox.square(
                        dimension: 18,
                        child: CircularProgressIndicator(
                          strokeWidth: 2,
                          color: AbashyakaColors.pureWhite,
                        ),
                      )
                    : const Icon(Icons.replay_rounded, size: 18),
                label: Text(
                  _reordering ? 'Checking catalog…' : 'Reorder available items',
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
              ),
              const SizedBox(height: 10),
            ],
            OutlinedButton.icon(
              onPressed: _supportSubmitting ? null : _showSupportForm,
              style: OutlinedButton.styleFrom(
                foregroundColor: context.abashyaka.textSecondary,
                side: BorderSide(color: context.abashyaka.border),
                backgroundColor: context.abashyaka.card,
                padding: const EdgeInsets.symmetric(vertical: 13),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                ),
              ),
              icon: const Icon(Icons.support_agent_rounded, size: 18),
              label: const Text(
                'Report an order issue',
                style: TextStyle(fontWeight: FontWeight.w700),
              ),
            ),
          ],
        ),
      ),
    );
  }

  bool _canCancel(CustomerOrder order) =>
      order.status == OrderStatus.placed ||
      order.status == OrderStatus.confirmed ||
      order.status == OrderStatus.accepted;

  Future<void> _confirmCancel(CustomerOrder order) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Cancel this order?'),
        content: const Text(
          'The server will check cancellation eligibility. If eligible, reserved stock is restored once.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Keep order'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Cancel order'),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    final result = await ref
        .read(customerOrdersProvider.notifier)
        .cancelOrder(order.id);
    if (!mounted) return;
    if (result == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text(
            'The order could not be cancelled. Refresh to check its current status.',
          ),
        ),
      );
    } else {
      setState(() => _order = result);
      ScaffoldMessenger.of(context)
          .showSnackBar(const SnackBar(content: Text('Order cancelled.')));
    }
  }

  Future<void> _reorder(CustomerOrder order) async {
    final userId = ref.read(currentUserProvider)?.id;
    if (userId == null || order.items.isEmpty) return;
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
                    : 'Your cart contains items from ${cart.businessName ?? 'another merchant'}. It will be replaced with products from ${order.businessName}.',
              ),
              actions: [
                TextButton(
                  onPressed: () => Navigator.pop(context, false),
                  child: const Text('Keep cart'),
                ),
                FilledButton(
                  onPressed: () => Navigator.pop(context, true),
                  child: const Text('Replace cart'),
                ),
              ],
            ),
          ) ??
          false;
      if (!replace) return;
    }
    setState(() => _reordering = true);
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
    if (!mounted) return;
    setState(() => _reordering = false);
    ScaffoldMessenger.of(context)
        .showSnackBar(SnackBar(content: Text(result.message)));
    if (result.ready) {
      await Navigator.of(context)
          .push(MaterialPageRoute(builder: (_) => const CustomerCartScreen()));
    }
  }

  Future<void> _showSupportForm() async {
    final controller = TextEditingController();
    final reason = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Report an order issue'),
        content: TextField(
          controller: controller,
          minLines: 3,
          maxLines: 5,
          maxLength: 1000,
          decoration: const InputDecoration(
            hintText: 'Describe what went wrong',
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, controller.text.trim()),
            child: const Text('Submit report'),
          ),
        ],
      ),
    );
    controller.dispose();
    if (reason == null || !mounted) return;
    if (reason.length < 10) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Please provide at least 10 characters.')),
      );
      return;
    }
    setState(() => _supportSubmitting = true);
    final ok = await ref
        .read(customerOrdersProvider.notifier)
        .submitSupportReport(widget.orderId, reason);
    if (!mounted) return;
    setState(() => _supportSubmitting = false);
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          ok
              ? 'Your report was sent to the support queue.'
              : 'Could not submit the report. Retry later.',
        ),
      ),
    );
  }
}

class _SummaryCard extends StatelessWidget {
  const _SummaryCard({required this.order});
  final CustomerOrder order;
  @override
  Widget build(BuildContext context) {
    final kind = switch (order.orderType) {
      OrderType.foodDelivery =>
        order.platformVertical == 'retail'
            ? 'Shop pickup'
            : (order.isDelivery ? 'Food delivery' : 'Food takeaway'),
      OrderType.platformOrder =>
        order.platformVertical == 'grocery'
            ? 'Grocery delivery'
            : 'Abashyaka Food delivery',
      OrderType.tableReservation => 'Table reservation',
      OrderType.hotelBooking => 'Hotel stay',
      OrderType.serviceBooking => 'Service booking',
    };
    final formattedDate = DateFormat('d MMM yyyy, h:mm a')
        .format(order.createdAt.toLocal());

    final (
      statusBg,
      statusBorder,
      statusColor,
      statusIcon,
    ) = switch (order.status) {
      OrderStatus.delivered || OrderStatus.completed => (
        context.abashyaka.successSurface,
        context.abashyaka.success.withValues(alpha: 0.25),
        context.abashyaka.success,
        Icons.check_circle_rounded,
      ),
      OrderStatus.cancelled || OrderStatus.rejected => (
        Theme.of(context).colorScheme.errorContainer,
        Theme.of(context).colorScheme.onErrorContainer.withValues(alpha: 0.25),
        Theme.of(context).colorScheme.onErrorContainer,
        Icons.cancel_rounded,
      ),
      OrderStatus.readyForPickup ||
      OrderStatus.preparing ||
      OrderStatus.accepted => (
        context.abashyaka.warningSurface,
        context.abashyaka.warning.withValues(alpha: 0.25),
        context.abashyaka.warning,
        Icons.schedule_rounded,
      ),
      _ => (
        context.abashyaka.successSurface,
        context.abashyaka.success.withValues(alpha: 0.25),
        context.abashyaka.success,
        Icons.receipt_rounded,
      ),
    };

    return _Card(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              ClipRRect(
                borderRadius: BorderRadius.circular(12),
                child: SizedBox(
                  width: 48,
                  height: 48,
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
                      style: TextStyle(
                        fontSize: 17,
                        fontWeight: FontWeight.w800,
                        color: context.abashyaka.textPrimary,
                      ),
                    ),
                    const SizedBox(height: 3),
                    Text(
                      '$kind · $formattedDate',
                      style: TextStyle(
                        fontSize: 12,
                        color: context.abashyaka.textSecondary,
                        fontWeight: FontWeight.w500,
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
              Container(
                padding: const EdgeInsets.symmetric(
                  horizontal: 10,
                  vertical: 5,
                ),
                decoration: BoxDecoration(
                  color: statusBg,
                  borderRadius: BorderRadius.circular(8),
                  border: Border.all(color: statusBorder),
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(statusIcon, size: 14, color: statusColor),
                    const SizedBox(width: 5),
                    Text(
                      order.statusDisplay,
                      style: TextStyle(
                        fontSize: 13,
                        fontWeight: FontWeight.w700,
                        color: statusColor,
                      ),
                    ),
                  ],
                ),
              ),
              const Spacer(),
              if (order.voucherCode?.isNotEmpty == true)
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 9,
                    vertical: 5,
                  ),
                  decoration: BoxDecoration(
                    color: context.abashyaka.cardElevated,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(color: context.abashyaka.border),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(
                        Icons.tag_rounded,
                        size: 13,
                        color: context.abashyaka.textSecondary,
                      ),
                      const SizedBox(width: 3),
                      Text(
                        order.voucherCode!,
                        style: TextStyle(
                          fontSize: 11,
                          fontWeight: FontWeight.w700,
                          color: context.abashyaka.textSecondary,
                          letterSpacing: 0.4,
                        ),
                      ),
                    ],
                  ),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _DeliveryTruthCard extends StatelessWidget {
  const _DeliveryTruthCard({required this.order});
  final CustomerOrder order;
  @override
  Widget build(BuildContext context) => _Card(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Container(
              width: 32,
              height: 32,
              decoration: BoxDecoration(
                color: context.abashyaka.successSurface,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(
                  color: context.abashyaka.success.withValues(alpha: 0.25),
                ),
              ),
              child: Icon(
                Icons.update_rounded,
                color: context.abashyaka.success,
                size: 18,
              ),
            ),
            const SizedBox(width: 10),
            Text(
              'Delivery updates',
              style: TextStyle(
                fontWeight: FontWeight.w800,
                fontSize: 15,
                color: context.abashyaka.textPrimary,
              ),
            ),
          ],
        ),
        const SizedBox(height: 10),
        Text(
          order.etaMinutes > 0
              ? 'Merchant estimate: ${order.etaMinutes} minutes'
              : 'Delivery estimate is not available.',
          style: TextStyle(
            fontSize: 13,
            fontWeight: FontWeight.w600,
            color: context.abashyaka.textPrimary,
          ),
        ),
        const SizedBox(height: 4),
        Text(
          'Live rider location is not available for this order.',
          style: TextStyle(
            color: context.abashyaka.textSecondary,
            fontSize: 12,
          ),
        ),
        if (order.deliveryAddress?.isNotEmpty == true) ...[
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 12),
            child: Divider(height: 1, color: context.abashyaka.border),
          ),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Container(
                width: 30,
                height: 30,
                decoration: BoxDecoration(
                  color: context.abashyaka.successSurface,
                  borderRadius: BorderRadius.circular(8),
                ),
                child: Icon(
                  Icons.location_on_outlined,
                  color: context.abashyaka.success,
                  size: 17,
                ),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      'Delivery address',
                      style: TextStyle(
                        fontWeight: FontWeight.w700,
                        fontSize: 13,
                        color: context.abashyaka.textPrimary,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      order.deliveryAddress!,
                      style: TextStyle(
                        fontSize: 13,
                        color: context.abashyaka.textSecondary,
                        height: 1.35,
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ],
      ],
    ),
  );
}

class _DispatchStatusCard extends StatelessWidget {
  const _DispatchStatusCard({
    required this.state,
    required this.riderAssigned,
    required this.executionState,
  });
  final String state;
  final bool riderAssigned;
  final String? executionState;
  @override
  Widget build(BuildContext context) => _Card(
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Container(
          width: 42,
          height: 42,
          decoration: BoxDecoration(
            color: context.abashyaka.successSurface,
            borderRadius: BorderRadius.circular(12),
            border: Border.all(
              color: context.abashyaka.success.withValues(alpha: 0.25),
            ),
          ),
          child: Icon(
            Icons.delivery_dining_rounded,
            color: context.abashyaka.success,
            size: 24,
          ),
        ),
        const SizedBox(width: 14),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'Delivery dispatch',
                style: TextStyle(
                  fontWeight: FontWeight.w800,
                  fontSize: 15,
                  color: context.abashyaka.textPrimary,
                ),
              ),
              const SizedBox(height: 5),
              Text(
                customerDeliveryDispatchMessage(
                  state: state,
                  riderAssigned: riderAssigned,
                  executionState: executionState,
                ),
                style: TextStyle(
                  fontSize: 13,
                  color: context.abashyaka.textSecondary,
                  height: 1.35,
                ),
              ),
              const SizedBox(height: 5),
              Text(
                'Rider location and delivery time are not available yet.',
                style: TextStyle(
                  color: context.abashyaka.textSecondary,
                  fontSize: 11,
                ),
              ),
            ],
          ),
        ),
      ],
    ),
  );
}

class _LiveConnectionCard extends StatelessWidget {
  const _LiveConnectionCard({
    required this.connected,
    required this.hasConnected,
    required this.lastUpdatedAt,
    required this.terminal,
  });
  final bool connected;
  final bool hasConnected;
  final DateTime? lastUpdatedAt;
  final bool terminal;

  @override
  Widget build(BuildContext context) {
    final isGood = connected || terminal;
    return Container(
      margin: const EdgeInsets.only(bottom: 14),
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
      decoration: BoxDecoration(
        color: isGood
            ? context.abashyaka.successSurface
            : context.abashyaka.warningSurface,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(
          color: isGood
              ? context.abashyaka.success.withValues(alpha: 0.25)
              : context.abashyaka.warning.withValues(alpha: 0.25),
        ),
      ),
      child: Row(
        children: [
          Container(
            width: 28,
            height: 28,
            decoration: BoxDecoration(
              color: isGood
                  ? context.abashyaka.successSurface
                  : context.abashyaka.warningSurface,
              shape: BoxShape.circle,
            ),
            child: Icon(
              connected
                  ? Icons.wifi_rounded
                  : terminal
                  ? Icons.check_circle_outline_rounded
                  : Icons.sync_rounded,
              size: 16,
              color: isGood
                  ? context.abashyaka.success
                  : context.abashyaka.warning,
            ),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  connected
                      ? 'Live order updates connected'
                      : terminal
                      ? 'Order updates complete'
                      : hasConnected
                      ? 'Reconnecting to live updates'
                      : 'Connecting to live order updates',
                  style: TextStyle(
                    fontWeight: FontWeight.w700,
                    fontSize: 13,
                    color: isGood
                        ? context.abashyaka.success
                        : context.abashyaka.warning,
                  ),
                ),
                if (lastUpdatedAt != null)
                  Text(
                    'Last checked ${TimeOfDay.fromDateTime(lastUpdatedAt!.toLocal()).format(context)}',
                    style: TextStyle(
                      color: isGood
                          ? context.abashyaka.success.withValues(alpha: 0.8)
                          : context.abashyaka.warning,
                      fontSize: 11,
                    ),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

@visibleForTesting
String formatOrderTrackingTimestamp(DateTime value) =>
    DateFormat('d MMM, h:mm a').format(value.toLocal());

@visibleForTesting
String customerDeliveryDispatchMessage({
  required String state,
  required bool riderAssigned,
  required String? executionState,
}) {
  if (executionState == 'delivered') {
    return 'Delivery completed. The rider assignment is closed.';
  }
  if (riderAssigned) return 'A rider has been assigned to your order.';
  return switch (state) {
    'pending_dispatch' ||
    'offered' => 'Abashyaka is finding an approved rider for this locality.',
    'no_rider_available' =>
      'A rider is not available yet. Abashyaka will retry when possible.',
    'not_dispatched' || 'not_started' =>
      'Rider dispatch begins when the partner starts preparing your order.',
    'cancelled' => 'Delivery dispatch was cancelled with this order.',
    _ => 'Dispatch status is being updated.',
  };
}

class _OrderItemsCard extends StatelessWidget {
  const _OrderItemsCard({required this.order});
  final CustomerOrder order;
  @override
  Widget build(BuildContext context) => _Card(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Container(
              width: 32,
              height: 32,
              decoration: BoxDecoration(
                color: context.abashyaka.successSurface,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(
                  color: context.abashyaka.success.withValues(alpha: 0.25),
                ),
              ),
              child: Icon(
                Icons.receipt_long_rounded,
                size: 18,
                color: context.abashyaka.success,
              ),
            ),
            const SizedBox(width: 10),
            Text(
              'Order summary',
              style: TextStyle(
                fontWeight: FontWeight.w800,
                fontSize: 15,
                color: context.abashyaka.textPrimary,
              ),
            ),
            const Spacer(),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
              decoration: BoxDecoration(
                color: context.abashyaka.cardElevated,
                borderRadius: BorderRadius.circular(6),
              ),
              child: Text(
                '${order.items.length} ${order.items.length == 1 ? 'item' : 'items'}',
                style: TextStyle(
                  fontSize: 11,
                  fontWeight: FontWeight.w600,
                  color: context.abashyaka.textMuted,
                ),
              ),
            ),
          ],
        ),
        const SizedBox(height: 12),
        for (final item in order.items)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 5),
            child: Row(
              children: [
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 6,
                    vertical: 2,
                  ),
                  decoration: BoxDecoration(
                    color: context.abashyaka.cardElevated,
                    borderRadius: BorderRadius.circular(5),
                    border: Border.all(color: context.abashyaka.border),
                  ),
                  child: Text(
                    '${item.quantity}×',
                    style: TextStyle(
                      fontSize: 12,
                      fontWeight: FontWeight.w700,
                      color: context.abashyaka.textSecondary,
                    ),
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    item.name,
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w600,
                      color: context.abashyaka.textPrimary,
                    ),
                  ),
                ),
                Text(
                  '₹${item.subtotal.toStringAsFixed(2)}',
                  style: TextStyle(
                    fontSize: 13,
                    fontWeight: FontWeight.w700,
                    color: context.abashyaka.textPrimary,
                  ),
                ),
              ],
            ),
          ),
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 8),
          child: Divider(height: 1, color: context.abashyaka.border),
        ),
        if (order.taxBreakdown case final tb?) ...[
          _MoneyRow(
            label: tb['pricing_method'] == 'inclusive'
                ? 'Items (GST inclusive)'
                : 'Items (GST exclusive)',
            value: order.itemTotal,
          ),
          _MoneyRow(label: 'Delivery charges', value: order.deliveryFee),
          if (((tb['platform_fee_minor'] ?? 0) as num) > 0)
            _MoneyRow(
              label: 'Platform charges',
              value: ((tb['platform_fee_minor'] as num) / 100.0),
            ),
          if ((((tb['delivery_tax_minor'] ?? 0) as num) +
                  ((tb['platform_fee_tax_minor'] ?? 0) as num)) >
              0)
            _MoneyRow(
              label: 'GST on additional charges',
              value:
                  (((tb['delivery_tax_minor'] ?? 0) as num) +
                      ((tb['platform_fee_tax_minor'] ?? 0) as num)) /
                  100.0,
            ),
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 8),
            child: Divider(height: 1, color: context.abashyaka.border),
          ),
          _MoneyRow(
            label: 'Taxable value',
            value: ((tb['taxable_total_minor'] ?? 0) as num) / 100.0,
          ),
          _MoneyRow(
            label: tb['pricing_method'] == 'inclusive'
                ? 'Item GST (included)'
                : 'Item GST (added)',
            value:
                (((tb['total_tax_minor'] ?? 0) as num) -
                    (((tb['delivery_tax_minor'] ?? 0) as num) +
                        ((tb['platform_fee_tax_minor'] ?? 0) as num))) /
                100.0,
          ),
          if (((tb['cgst_minor'] ?? 0) as num) > 0)
            _MoneyRow(
              label: 'Total CGST',
              value: ((tb['cgst_minor'] as num) / 100.0),
            ),
          if (((tb['sgst_minor'] ?? 0) as num) > 0)
            _MoneyRow(
              label: 'Total SGST',
              value: ((tb['sgst_minor'] as num) / 100.0),
            ),
          if (((tb['igst_minor'] ?? 0) as num) > 0)
            _MoneyRow(
              label: 'Total IGST',
              value: ((tb['igst_minor'] as num) / 100.0),
            ),
          _MoneyRow(label: 'Total GST', value: order.tax),
        ] else ...[
          _MoneyRow(label: 'Items', value: order.itemTotal),
          _MoneyRow(label: 'Delivery', value: order.deliveryFee),
          _MoneyRow(label: 'Tax', value: order.tax),
        ],
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 8),
          child: Divider(height: 1, color: context.abashyaka.border),
        ),
        _MoneyRow(
          label: 'Total',
          value: order.grandTotal,
          bold: true,
          highlight: true,
        ),
        if (order.taxBreakdown != null &&
            order.taxBreakdown!['pricing_method'] == 'inclusive' &&
            order.tax > 0)
          Padding(
            padding: const EdgeInsets.only(top: 6),
            child: Text(
              'Includes ₹${order.tax.toStringAsFixed(2)} in total GST. Inclusive GST is not charged twice.',
              style: TextStyle(
                fontSize: 11.5,
                color: context.abashyaka.textSecondary,
              ),
            ),
          ),
        if ((order.billingDocumentId ?? '').isNotEmpty) ...[
          const SizedBox(height: 12),
          SizedBox(
            width: double.infinity,
            child: OutlinedButton.icon(
              onPressed: () {
                final docId = order.billingDocumentId!;
                final docNum = order.billingDocumentNumber ?? 'Invoice';
                Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => BillingPdfViewerScreen(
                      title: docNum,
                      documentNumber: docNum,
                      pdfPath: '/billing/documents/$docId/pdf',
                      service: BillingDocumentService(apiClient.dio),
                    ),
                  ),
                );
              },
              icon: const Icon(Icons.picture_as_pdf_outlined, size: 18),
              label: const Text('View / Download Invoice PDF'),
            ),
          ),
        ],
      ],
    ),
  );
}

class _MoneyRow extends StatelessWidget {
  const _MoneyRow({
    required this.label,
    required this.value,
    this.bold = false,
    this.highlight = false,
  });
  final String label;
  final double value;
  final bool bold;
  final bool highlight;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 3),
    child: Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        Text(
          label,
          style: TextStyle(
            fontSize: highlight ? 15 : 13,
            fontWeight: bold ? FontWeight.w800 : FontWeight.normal,
            color: highlight
                ? context.abashyaka.textPrimary
                : context.abashyaka.textSecondary,
          ),
        ),
        Text(
          '₹${value.toStringAsFixed(2)}',
          style: TextStyle(
            fontSize: highlight ? 16 : 13,
            fontWeight: bold ? FontWeight.w800 : FontWeight.normal,
            color: highlight
                ? context.abashyaka.success
                : context.abashyaka.textPrimary,
          ),
        ),
      ],
    ),
  );
}

class _Card extends StatelessWidget {
  const _Card({required this.child});
  final Widget child;
  @override
  Widget build(BuildContext context) => Container(
    margin: const EdgeInsets.only(bottom: 14),
    decoration: BoxDecoration(
      color: context.abashyaka.card,
      borderRadius: BorderRadius.circular(18),
      border: Border.all(color: context.abashyaka.border, width: 1.2),
      boxShadow: [
        BoxShadow(
          color: Colors.black.withValues(alpha: 0.03),
          blurRadius: 10,
          offset: const Offset(0, 3),
        ),
      ],
    ),
    child: Padding(padding: const EdgeInsets.all(16), child: child),
  );
}

class _LoadFailure extends StatelessWidget {
  const _LoadFailure({
    required this.notFound,
    required this.message,
    required this.onRetry,
  });
  final bool notFound;
  final String message;
  final VoidCallback onRetry;
  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: const EdgeInsets.all(24),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            notFound ? Icons.receipt_long_outlined : Icons.cloud_off_outlined,
            size: 48,
            color: context.abashyaka.accent,
          ),
          const SizedBox(height: 12),
          Text(
            notFound ? 'Order not found' : 'Could not load order',
            style: const TextStyle(fontWeight: FontWeight.w700),
          ),
          const SizedBox(height: 6),
          Text(message, textAlign: TextAlign.center),
          if (!notFound) ...[
            const SizedBox(height: 14),
            FilledButton.icon(
              style: FilledButton.styleFrom(
                backgroundColor: AppTheme.emerald,
                foregroundColor: AbashyakaColors.pureWhite,
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(14),
                ),
              ),
              onPressed: onRetry,
              icon: const Icon(Icons.refresh),
              label: const Text('Try again'),
            ),
          ],
        ],
      ),
    ),
  );
}

class _InlineError extends StatelessWidget {
  const _InlineError({required this.message});
  final String message;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: 10),
    child: Text(message, style: const TextStyle(color: Color(0xFF9A3412))),
  );
}

extension on OrderStatus {
  String get statusLabel => switch (this) {
    OrderStatus.placed => 'Order placed',
    OrderStatus.accepted => 'Accepted by partner',
    OrderStatus.confirmed => 'Accepted',
    OrderStatus.preparing => 'Preparing',
    OrderStatus.readyForPickup => 'Ready for pickup',
    OrderStatus.rejected => 'Partner unable to accept',
    OrderStatus.outForDelivery => 'Out for delivery',
    OrderStatus.delivered => 'Delivered',
    OrderStatus.completed => 'Completed',
    OrderStatus.cancelled => 'Cancelled',
  };
}
