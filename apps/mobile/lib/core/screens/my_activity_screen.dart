import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/l10n/experience_strings.dart';
import 'package:grepmind_mobile/core/providers/cart_provider.dart';
import 'package:grepmind_mobile/core/providers/customer_activity_provider.dart';
import 'package:grepmind_mobile/core/screens/appointment_history_screen.dart';
import 'package:grepmind_mobile/core/screens/billing_pdf_viewer_screen.dart';
import 'package:grepmind_mobile/core/screens/customer_cart_screen.dart';
import 'package:grepmind_mobile/core/screens/order_tracking_screen.dart';
import 'package:grepmind_mobile/core/screens/service_request_screen.dart';
import 'package:grepmind_mobile/core/screens/service_request_status_screen.dart';
import 'package:grepmind_mobile/core/services/billing_document_service.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_background.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_painter.dart';
import 'package:grepmind_mobile/core/widgets/premium_network_image.dart';
import 'package:grepmind_mobile/core/widgets/skeleton_loader.dart';

/// Phase 8C.8 — My Activity: revalidated Buy Again / Book Again with fresh
/// confirmation, plus the unified orders/services/appointments timeline.
/// Nothing is ever re-submitted automatically: buying re-adds at the
/// current price after confirmation; booking starts a brand-new service
/// request (previous quotations are never reused).
class MyActivityScreen extends ConsumerStatefulWidget {
  const MyActivityScreen({super.key});

  @override
  ConsumerState<MyActivityScreen> createState() => _MyActivityScreenState();
}

class _MyActivityScreenState extends ConsumerState<MyActivityScreen> {
  String _locale = 'en';
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      ref.read(customerActivityProvider.notifier).load();
    });
  }

  @override
  Widget build(BuildContext context) {
    _locale = resolveExperienceLocale(ref);
    final palette = context.abashyaka;
    final state = ref.watch(customerActivityProvider);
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
        title: Text(
          ExperienceStrings.t(_locale, 'my_activity'),
          style: const TextStyle(
            color: AbashyakaColors.pureWhite,
            fontSize: 18,
            fontWeight: FontWeight.w800,
          ),
        ),
      ),
      body: state.isLoading && state.isEmptyAll
          ? ListView.separated(
              padding: const EdgeInsets.all(16),
              itemCount: 4,
              separatorBuilder: (_, _) => const SizedBox(height: 12),
              itemBuilder: (_, _) => SkeletonLoader(
                height: 96,
                radius: 16,
                baseColor: palette.border,
                highlightColor: palette.cardElevated,
              ),
            )
          : RefreshIndicator(
              color: AbashyakaColors.metallicTeal,
              backgroundColor: palette.card,
              onRefresh: () =>
                  ref.read(customerActivityProvider.notifier).load(),
              child: state.error != null && state.isEmptyAll
                  ? _errorState(state.error!)
                  : state.isEmptyAll
                  ? _emptyState()
                  : _content(state),
            ),
    );
  }

  Widget _errorState(String error) {
    final palette = context.abashyaka;
    return ListView(
      padding: const EdgeInsets.all(24),
      children: [
        const SizedBox(height: 80),
        Icon(Icons.wifi_off_rounded, size: 44, color: palette.accent),
        const SizedBox(height: 14),
        Text(
          ExperienceStrings.t(_locale, 'activity_load_failed'),
          textAlign: TextAlign.center,
          style: TextStyle(
            fontSize: 16,
            fontWeight: FontWeight.w700,
            color: palette.textPrimary,
          ),
        ),
        const SizedBox(height: 8),
        Center(
          child: FilledButton(
            onPressed: () => ref.read(customerActivityProvider.notifier).load(),
            child: Text(ExperienceStrings.t(_locale, 'retry')),
          ),
        ),
      ],
    );
  }

  Widget _emptyState() {
    final palette = context.abashyaka;
    return ListView(
      padding: const EdgeInsets.all(24),
      children: [
        const SizedBox(height: 80),
        Icon(Icons.history_rounded, size: 44, color: palette.accent),
        const SizedBox(height: 14),
        Text(
          ExperienceStrings.t(_locale, 'no_activity_title'),
          textAlign: TextAlign.center,
          style: TextStyle(
            fontSize: 16,
            fontWeight: FontWeight.w700,
            color: palette.textPrimary,
          ),
        ),
        const SizedBox(height: 8),
        Text(
          ExperienceStrings.t(_locale, 'no_activity_sub'),
          textAlign: TextAlign.center,
          style: TextStyle(color: palette.textSecondary),
        ),
      ],
    );
  }

  Widget _content(CustomerActivityState state) {
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 14, 16, 28),
      children: [
        if (state.buyAgain.isNotEmpty) ...[
          _sectionHeading(
            ExperienceStrings.t(_locale, 'buy_again'),
            ExperienceStrings.t(_locale, 'buy_again_sub'),
          ),
          _buyAgainRail(state.buyAgain),
          const SizedBox(height: 20),
        ],
        if (state.bookAgain.isNotEmpty) ...[
          _sectionHeading(
            ExperienceStrings.t(_locale, 'book_again'),
            ExperienceStrings.t(_locale, 'book_again_sub'),
          ),
          _bookAgainRail(state.bookAgain),
          const SizedBox(height: 20),
        ],
        if (state.timeline.isNotEmpty) ...[
          _sectionHeading(
            ExperienceStrings.t(_locale, 'recent_activity'),
            null,
          ),
          for (var i = 0; i < state.timeline.length; i++) ...[
            if (i > 0) const SizedBox(height: 10),
            _timelineCard(state.timeline[i]),
          ],
        ],
      ],
    );
  }

  Widget _sectionHeading(String title, String? subtitle) {
    final palette = context.abashyaka;
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: TextStyle(
              fontSize: 16,
              fontWeight: FontWeight.w800,
              color: palette.textPrimary,
            ),
          ),
          if (subtitle != null) ...[
            const SizedBox(height: 2),
            Text(
              subtitle,
              style: TextStyle(fontSize: 12, color: palette.textSecondary),
            ),
          ],
        ],
      ),
    );
  }

  Widget _buyAgainRail(List<BuyAgainItem> items) {
    final palette = context.abashyaka;
    return SizedBox(
      height: scaledRailHeight(context, 188),
      child: ListView.separated(
        key: const ValueKey('my_activity_buy_rail'),
        scrollDirection: Axis.horizontal,
        itemCount: items.length,
        separatorBuilder: (_, _) => const SizedBox(width: 10),
        itemBuilder: (context, index) {
          final item = items[index];
          final imageUrl = item.imageUrl?.trim() ?? '';
          return SizedBox(
            width: 180,
            child: Card(
              margin: EdgeInsets.zero,
              color: palette.card,
              clipBehavior: Clip.antiAlias,
              child: InkWell(
                onTap: () => _confirmBuyAgain(item),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    SizedBox(
                      height: 96,
                      width: double.infinity,
                      child: imageUrl.isEmpty
                          ? ColoredBox(
                              color: palette.accentSurface,
                              child: Icon(
                                Icons.shopping_bag_outlined,
                                size: 32,
                                color: palette.accent,
                              ),
                            )
                          : PremiumNetworkImage(
                              imageUrl: apiClient.resolveMediaUrl(imageUrl),
                              errorWidget: ColoredBox(
                                color: palette.accentSurface,
                                child: Center(
                                  child: Icon(
                                    Icons.shopping_bag_outlined,
                                    size: 32,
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
                              fontSize: 13,
                              fontWeight: FontWeight.w700,
                              color: palette.textPrimary,
                            ),
                          ),
                          const SizedBox(height: 2),
                          Text(
                            item.businessName,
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
                                fontSize: 12.5,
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

  Widget _bookAgainRail(List<BookAgainItem> items) {
    final palette = context.abashyaka;
    return SizedBox(
      height: scaledRailHeight(context, 150),
      child: ListView.separated(
        key: const ValueKey('my_activity_book_rail'),
        scrollDirection: Axis.horizontal,
        itemCount: items.length,
        separatorBuilder: (_, _) => const SizedBox(width: 10),
        itemBuilder: (context, index) {
          final item = items[index];
          return SizedBox(
            width: 200,
            child: Card(
              margin: EdgeInsets.zero,
              color: palette.card,
              child: InkWell(
                onTap: () => _confirmBookAgain(item),
                child: Padding(
                  padding: const EdgeInsets.all(12),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Icon(
                        Icons.handyman_outlined,
                        size: 22,
                        color: palette.accent,
                      ),
                      const SizedBox(height: 8),
                      Text(
                        item.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 13.5,
                          fontWeight: FontWeight.w700,
                          color: palette.textPrimary,
                        ),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        item.businessName,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 11.5,
                          color: palette.textSecondary,
                        ),
                      ),
                      const Spacer(),
                      Text(
                        item.priceLabel ??
                            ExperienceStrings.t(_locale, 'price_on_request'),
                        style: TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w800,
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

  Widget _timelineCard(ActivityItem item) {
    final palette = context.abashyaka;
    final (icon, kindLabel) = switch (item.kind) {
      'order' => (Icons.receipt_long_rounded, 'Order'),
      'appointment' => (Icons.medical_services_outlined, 'Appointment'),
      _ => (Icons.handyman_outlined, 'Service'),
    };
    return Card(
      margin: EdgeInsets.zero,
      color: palette.card,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
        side: BorderSide(color: palette.border),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          ListTile(
            onTap: () => _openActivityItem(item),
            leading: CircleAvatar(
              backgroundColor: palette.accentSurface,
              child: Icon(icon, size: 19, color: palette.accent),
            ),
            title: Text(
              item.title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                fontWeight: FontWeight.w700,
                color: palette.textPrimary,
              ),
            ),
            subtitle: Text(
              [
                kindLabel,
                if (item.businessName.isNotEmpty) item.businessName,
                if (item.reference.isNotEmpty) item.reference,
                _formatDateTime(item.occurredAt),
              ].join(' · '),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(fontSize: 11.5, color: palette.textSecondary),
            ),
            trailing: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (item.amount != null)
                  Text(
                    '₹${item.amount!.toStringAsFixed(0)}',
                    style: TextStyle(
                      fontWeight: FontWeight.w800,
                      color: palette.textPrimary,
                    ),
                  ),
                const SizedBox(width: 4),
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 8,
                    vertical: 3,
                  ),
                  decoration: BoxDecoration(
                    color: palette.accentSurface,
                    borderRadius: BorderRadius.circular(999),
                  ),
                  child: Text(
                    _humanStatus(item.status),
                    style: TextStyle(
                      fontSize: 10.5,
                      fontWeight: FontWeight.w700,
                      color: palette.accent,
                    ),
                  ),
                ),
              ],
            ),
            // Invoice access for generated order documents.
            titleAlignment: ListTileTitleAlignment.center,
          ),
          if (item.kind == 'order' && item.hasInvoice)
            Align(
              alignment: Alignment.centerLeft,
              child: Padding(
                padding: const EdgeInsets.fromLTRB(12, 0, 12, 8),
                child: TextButton.icon(
                  onPressed: () => _openInvoice(item.id),
                  icon: Icon(
                    Icons.receipt_long_outlined,
                    size: 16,
                    color: palette.accent,
                  ),
                  label: Text(ExperienceStrings.t(_locale, 'view_invoice')),
                  style: TextButton.styleFrom(
                    padding: EdgeInsets.zero,
                    minimumSize: const Size(0, 32),
                    tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }

  void _openActivityItem(ActivityItem item) {
    final destination = switch (item.kind) {
      'order' => MaterialPageRoute<void>(
        builder: (_) => OrderTrackingScreen(orderId: item.id),
      ),
      'appointment' => MaterialPageRoute<void>(
        builder: (_) => const AppointmentHistoryScreen(),
      ),
      _ => MaterialPageRoute<void>(
        builder: (_) => ServiceRequestStatusScreen(
          requestId: item.id,
          businessName: item.businessName.isEmpty ? null : item.businessName,
          serviceName: item.title,
        ),
      ),
    };
    Navigator.of(context).push(destination);
  }

  Future<void> _openInvoice(String orderId) async {
    try {
      final res = await apiClient.get('/orders/$orderId/documents');
      final rows =
          (res.data as List<dynamic>?)
              ?.whereType<Map<String, dynamic>>()
              .map(BillingDocument.fromJson)
              .toList(growable: false) ??
          const [];
      BillingDocument? ready;
      for (final doc in rows) {
        if (doc.pdfStatus == 'generated') {
          ready = doc;
          break;
        }
      }
      if (!mounted) return;
      final readyDoc = ready;
      if (readyDoc == null) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(ExperienceStrings.t(_locale, 'invoice_not_ready')),
          ),
        );
        return;
      }
      Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => BillingPdfViewerScreen(
            title: readyDoc.documentNumber,
            documentNumber: readyDoc.documentNumber,
            pdfPath: '/billing/documents/${readyDoc.id}/pdf',
            service: BillingDocumentService(apiClient.dio),
            isSyntheticQa: readyDoc.isSyntheticQa,
          ),
        ),
      );
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(ExperienceStrings.t(_locale, 'invoice_load_failed')),
        ),
      );
    }
  }

  Future<Product?> _fetchFreshProduct(BuyAgainItem item) async {
    try {
      final res = await apiClient.get(
        '/businesses/${item.businessId}/products',
      );
      final data = res.data as Map<String, dynamic>;
      final rows =
          (data['data'] as List<dynamic>?)
              ?.whereType<Map<String, dynamic>>()
              .map(Product.fromJson)
              .toList(growable: false) ??
          const [];
      for (final product in rows) {
        if (product.id == item.productId) return product;
      }
      return null;
    } catch (_) {
      return null;
    }
  }

  Future<void> _confirmBuyAgain(BuyAgainItem item) async {
    final palette = context.abashyaka;
    final userId = ref.read(authProvider).user?.id;
    var quantity = 1;
    await showModalBottomSheet<void>(
      context: context,
      backgroundColor: palette.card,
      builder: (sheetContext) {
        return StatefulBuilder(
          builder: (sheetContext, setSheetState) {
            return FutureBuilder<Product?>(
              future: _fetchFreshProduct(item),
              builder: (context, snapshot) {
                final product = snapshot.data;
                final loading =
                    snapshot.connectionState == ConnectionState.waiting;
                final unavailable =
                    !loading &&
                    (product == null ||
                        !product.isPublished ||
                        product.price == null ||
                        product.stockStatus == 'out_of_stock');
                final maxQty =
                    product != null && product.inventoryMode == 'finite'
                    ? (product.availableQuantity ?? 50).clamp(1, 50)
                    : 50;
                if (quantity > maxQty) quantity = maxQty;
                return Padding(
                  padding: const EdgeInsets.fromLTRB(20, 20, 20, 28),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Text(
                        ExperienceStrings.t(_locale, 'buy_again'),
                        style: TextStyle(
                          fontSize: 17,
                          fontWeight: FontWeight.w800,
                          color: palette.textPrimary,
                        ),
                      ),
                      const SizedBox(height: 6),
                      Text(
                        item.name,
                        style: TextStyle(
                          fontSize: 15,
                          fontWeight: FontWeight.w700,
                          color: palette.textPrimary,
                        ),
                      ),
                      Text(
                        item.businessName,
                        style: TextStyle(color: palette.textSecondary),
                      ),
                      const SizedBox(height: 16),
                      if (loading)
                        const Center(child: CircularProgressIndicator())
                      else if (unavailable)
                        Text(
                          ExperienceStrings.t(_locale, 'buy_sheet_unavailable'),
                          style: TextStyle(color: palette.textSecondary),
                        )
                      else ...[
                        Row(
                          children: [
                            Text(
                              '₹${product!.price!.toStringAsFixed(0)}',
                              style: TextStyle(
                                fontSize: 18,
                                fontWeight: FontWeight.w800,
                                color: palette.textPrimary,
                              ),
                            ),
                            if (product.stockStatus == 'low_stock') ...[
                              const SizedBox(width: 8),
                              Text(
                                ExperienceStrings.t(_locale, 'only_few_left'),
                                style: TextStyle(
                                  fontSize: 12,
                                  fontWeight: FontWeight.w700,
                                  color: palette.warning,
                                ),
                              ),
                            ],
                            const Spacer(),
                            IconButton(
                              tooltip: 'Decrease quantity',
                              icon: const Icon(Icons.remove_circle_outline),
                              color: palette.textSecondary,
                              onPressed: quantity <= 1
                                  ? null
                                  : () => setSheetState(() => quantity--),
                            ),
                            Text(
                              '$quantity',
                              style: TextStyle(
                                fontSize: 16,
                                fontWeight: FontWeight.w800,
                                color: palette.textPrimary,
                              ),
                            ),
                            IconButton(
                              tooltip: 'Increase quantity',
                              icon: const Icon(Icons.add_circle_outline),
                              color: palette.accent,
                              onPressed: quantity >= maxQty
                                  ? null
                                  : () => setSheetState(() => quantity++),
                            ),
                          ],
                        ),
                        const SizedBox(height: 6),
                        Text(
                          'Total ₹${(product.price! * quantity).toStringAsFixed(0)} · ${ExperienceStrings.t(_locale, 'price_confirmed_fresh')}',
                          style: TextStyle(color: palette.textSecondary),
                        ),
                      ],
                      const SizedBox(height: 18),
                      FilledButton(
                        onPressed: unavailable || loading || userId == null
                            ? null
                            : () async {
                                final added = await ref
                                    .read(cartProvider.notifier)
                                    .addProduct(
                                      userId: userId,
                                      businessId: item.businessId,
                                      businessName: item.businessName,
                                      product: product!,
                                      quantity: quantity,
                                    );
                                if (!sheetContext.mounted) return;
                                Navigator.of(sheetContext).pop();
                                if (!mounted) return;
                                if (added) {
                                  ScaffoldMessenger.of(context).showSnackBar(
                                    SnackBar(
                                      content: Text(
                                        ExperienceStrings.t(
                                          _locale,
                                          'added_to_cart',
                                        ),
                                      ),
                                      action: SnackBarAction(
                                        label: ExperienceStrings.t(
                                          _locale,
                                          'view_cart',
                                        ),
                                        onPressed: () => Navigator.of(context)
                                            .push(
                                              MaterialPageRoute<void>(
                                                builder: (_) =>
                                                    const CustomerCartScreen(),
                                              ),
                                            ),
                                      ),
                                    ),
                                  );
                                } else {
                                  ScaffoldMessenger.of(context).showSnackBar(
                                    SnackBar(
                                      content: Text(
                                        ExperienceStrings.t(
                                          _locale,
                                          'item_unavailable_msg',
                                        ),
                                      ),
                                    ),
                                  );
                                }
                              },
                        child: Text(
                          userId == null
                              ? ExperienceStrings.t(
                                  _locale,
                                  'sign_in_to_add_cart',
                                )
                              : unavailable
                              ? ExperienceStrings.t(
                                  _locale,
                                  'no_longer_available',
                                )
                              : ExperienceStrings.t(_locale, 'add_to_cart'),
                        ),
                      ),
                    ],
                  ),
                );
              },
            );
          },
        );
      },
    );
  }

  Future<void> _confirmBookAgain(BookAgainItem item) async {
    final palette = context.abashyaka;
    await showModalBottomSheet<void>(
      context: context,
      backgroundColor: palette.card,
      builder: (sheetContext) {
        return Padding(
          padding: const EdgeInsets.fromLTRB(20, 20, 20, 28),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                ExperienceStrings.t(_locale, 'book_again'),
                style: TextStyle(
                  fontSize: 17,
                  fontWeight: FontWeight.w800,
                  color: palette.textPrimary,
                ),
              ),
              const SizedBox(height: 6),
              Text(
                item.name,
                style: TextStyle(
                  fontSize: 15,
                  fontWeight: FontWeight.w700,
                  color: palette.textPrimary,
                ),
              ),
              Text(
                item.businessName,
                style: TextStyle(color: palette.textSecondary),
              ),
              const SizedBox(height: 14),
              Text(
                item.priceLabel != null
                    ? '${item.priceLabel} · ${ExperienceStrings.t(_locale, 'book_again_note')}'
                    : ExperienceStrings.t(_locale, 'book_again_note'),
                style: TextStyle(color: palette.textSecondary),
              ),
              const SizedBox(height: 18),
              FilledButton(
                onPressed: () {
                  Navigator.of(sheetContext).pop();
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => ServiceRequestScreen(
                        businessId: item.businessId,
                        businessName: item.businessName,
                        initialServiceId: item.serviceId,
                        initialServiceName: item.name,
                      ),
                    ),
                  );
                },
                child: Text(ExperienceStrings.t(_locale, 'book_service')),
              ),
            ],
          ),
        );
      },
    );
  }

  String _humanStatus(String status) {
    final cleaned = status.replaceAll('_', ' ').trim();
    if (cleaned.isEmpty) return status;
    return cleaned[0].toUpperCase() + cleaned.substring(1);
  }

  String _formatDateTime(DateTime time) {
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
    final hour12 = time.hour % 12 == 0 ? 12 : time.hour % 12;
    final period = time.hour >= 12 ? 'PM' : 'AM';
    final minute = time.minute.toString().padLeft(2, '0');
    return '${time.day} ${months[time.month - 1]}, $hour12:$minute $period';
  }
}
