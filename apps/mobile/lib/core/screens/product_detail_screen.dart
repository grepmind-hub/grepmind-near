import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:abashyaka_mobile/core/l10n/customer_preferences.dart';
import 'package:abashyaka_mobile/core/providers/app_provider.dart';
import 'package:abashyaka_mobile/core/providers/customer_activity_provider.dart';
import 'package:abashyaka_mobile/core/providers/saved_items_provider.dart';
import 'package:abashyaka_mobile/core/widgets/premium_network_image.dart';
import 'package:abashyaka_mobile/core/models/business.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';
import 'package:url_launcher/url_launcher.dart';

/// Screen 12: Product Details screen from Abashyaka UI showcase.
class ProductDetailScreen extends ConsumerStatefulWidget {
  final Product product;
  final Business? business;

  const ProductDetailScreen({super.key, required this.product, this.business});

  @override
  ConsumerState<ProductDetailScreen> createState() =>
      _ProductDetailScreenState();
}

class _ProductDetailScreenState extends ConsumerState<ProductDetailScreen> {
  @override
  void initState() {
    super.initState();
    // Phase 8C.7: feed recently-viewed history (signed-in customers only).
    WidgetsBinding.instance.addPostFrameCallback((_) {
      // Phase 8C.10: reflect existing price-alert subscription state.
      ref.read(priceAlertsProvider.notifier).load();
      if (ref.read(authProvider).user != null) {
        EngagementRecorder.record(
          'product_viewed',
          entityType: 'product',
          entityId: widget.product.id,
        );
      }
    });
  }

  Future<void> _makeCall(String? phone) async {
    if (phone == null || phone.isEmpty) return;
    final uri = Uri.parse('tel:$phone');
    if (await canLaunchUrl(uri)) {
      await launchUrl(uri);
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = widget.product;
    final biz = widget.business;
    final hasPrice = p.price != null && p.price! > 0;
    final priceStr = hasPrice
        ? '₹${p.price!.toStringAsFixed(p.price! == p.price!.roundToDouble() ? 0 : 2)}'
        : 'Price on request';
    final hasDiscount = hasPrice && p.mrp != null && p.mrp! > p.price!;
    final mrpStr = hasDiscount
        ? '₹${p.mrp!.toStringAsFixed(p.mrp! == p.mrp!.roundToDouble() ? 0 : 2)}'
        : null;
    final discountPct = hasDiscount
        ? (((p.mrp! - p.price!) / p.mrp!) * 100).round()
        : 0;
    final isOutOfStock = p.stockStatus == 'out_of_stock';
    final availabilityText = isOutOfStock
        ? 'Out of Stock'
        : p.stockStatus == 'limited'
        ? 'Limited Stock'
        : p.stockStatus == 'in_stock'
        ? 'In Stock'
        : null;

    return Scaffold(
      backgroundColor: context.abashyaka.card,
      appBar: AppBar(
        backgroundColor: context.abashyaka.card,
        elevation: 0,
        leading: IconButton(
          icon: Icon(
            Icons.arrow_back_ios_new_rounded,
            color: context.abashyaka.textPrimary,
            size: 20,
          ),
          onPressed: () => Navigator.pop(context),
        ),
        actions: [
          // Phase 8C.7: persistent typed save (replaces the previous
          // local-only decorative heart toggle).
          SavedToggleButton(entityType: 'product', entityId: p.id),
          // Phase 8C.10 user-requested price-drop alert.
          PriceAlertToggleButton(productId: p.id),
          IconButton(
            icon: Icon(
              Icons.share_outlined,
              color: context.abashyaka.textPrimary,
            ),
            onPressed: () {},
          ),
        ],
      ),
      body: Column(
        children: [
          Expanded(
            child: SingleChildScrollView(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  // Product Hero Photo
                  Container(
                    width: double.infinity,
                    height: 260,
                    color: context.abashyaka.cardElevated,
                    child: Center(
                      child: p.imageUrl != null && p.imageUrl!.isNotEmpty
                          ? PremiumNetworkImage(
                              imageUrl: p.imageUrl!,
                              fit: BoxFit.contain,
                              errorWidget: _placeholder(),
                            )
                          : _placeholder(),
                    ),
                  ),

                  Padding(
                    padding: const EdgeInsets.all(20),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        // Title
                        Text(
                          p.name,
                          style: TextStyle(
                            fontSize: 22,
                            fontWeight: FontWeight.w800,
                            color: context.abashyaka.textPrimary,
                            letterSpacing: -0.3,
                          ),
                        ),
                        const SizedBox(height: 8),

                        // Unit / Pack size & Availability row
                        if ((p.unitLabel != null && p.unitLabel!.isNotEmpty) ||
                            availabilityText != null) ...[
                          Wrap(
                            spacing: 8,
                            runSpacing: 6,
                            children: [
                              if (p.unitLabel != null &&
                                  p.unitLabel!.isNotEmpty)
                                Container(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: 10,
                                    vertical: 4,
                                  ),
                                  decoration: BoxDecoration(
                                    color: context.abashyaka.cardElevated,
                                    borderRadius: BorderRadius.circular(8),
                                    border: Border.all(
                                      color: context.abashyaka.border,
                                    ),
                                  ),
                                  child: Text(
                                    p.unitLabel!,
                                    style: TextStyle(
                                      fontSize: 12,
                                      fontWeight: FontWeight.w600,
                                      color: context.abashyaka.textSecondary,
                                    ),
                                  ),
                                ),
                              if (availabilityText != null)
                                Container(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: 10,
                                    vertical: 4,
                                  ),
                                  decoration: BoxDecoration(
                                    color: isOutOfStock
                                        ? context.abashyaka.dangerSurface
                                        : context.abashyaka.successSurface,
                                    borderRadius: BorderRadius.circular(8),
                                  ),
                                  child: Text(
                                    availabilityText,
                                    style: TextStyle(
                                      fontSize: 12,
                                      fontWeight: FontWeight.w700,
                                      color: isOutOfStock
                                          ? context.abashyaka.danger
                                          : context.abashyaka.success,
                                    ),
                                  ),
                                ),
                            ],
                          ),
                          const SizedBox(height: 14),
                        ],

                        // Pricing & Discount row
                        Row(
                          crossAxisAlignment: CrossAxisAlignment.baseline,
                          textBaseline: TextBaseline.alphabetic,
                          children: [
                            Text(
                              priceStr,
                              style: TextStyle(
                                fontSize: 26,
                                fontWeight: FontWeight.w800,
                                color: hasPrice
                                    ? const Color(0xFFF97316)
                                    : context.abashyaka.textPrimary,
                              ),
                            ),
                            if (mrpStr != null) ...[
                              const SizedBox(width: 10),
                              Text(
                                mrpStr,
                                style: TextStyle(
                                  fontSize: 16,
                                  decoration: TextDecoration.lineThrough,
                                  color: context.abashyaka.textMuted,
                                ),
                              ),
                            ],
                            if (discountPct > 0) ...[
                              const SizedBox(width: 12),
                              Container(
                                padding: const EdgeInsets.symmetric(
                                  horizontal: 10,
                                  vertical: 4,
                                ),
                                decoration: BoxDecoration(
                                  color: context.abashyaka.accentSurface,
                                  borderRadius: BorderRadius.circular(12),
                                  border: Border.all(
                                    color: context.abashyaka.border,
                                  ),
                                ),
                                child: Text(
                                  '$discountPct% OFF',
                                  style: TextStyle(
                                    fontSize: 11,
                                    fontWeight: FontWeight.w700,
                                    color: context.abashyaka.accent,
                                  ),
                                ),
                              ),
                            ],
                          ],
                        ),
                        const SizedBox(height: 20),

                        if (biz != null) ...[
                          Divider(height: 1, color: context.abashyaka.border),
                          const SizedBox(height: 16),

                          // Seller Store Card
                          Text(
                            'Sold & verified by',
                            style: TextStyle(
                              fontSize: 13,
                              fontWeight: FontWeight.w600,
                              color: context.abashyaka.textSecondary,
                            ),
                          ),
                          const SizedBox(height: 10),
                          Container(
                            padding: const EdgeInsets.all(14),
                            decoration: BoxDecoration(
                              color: context.abashyaka.cardElevated,
                              borderRadius: BorderRadius.circular(14),
                              border: Border.all(
                                color: context.abashyaka.border,
                              ),
                            ),
                            child: Row(
                              children: [
                                Container(
                                  width: 44,
                                  height: 44,
                                  decoration: BoxDecoration(
                                    color: context.abashyaka.accentSurface,
                                    borderRadius: BorderRadius.circular(10),
                                  ),
                                  child: Icon(
                                    Icons.storefront_rounded,
                                    color: context.abashyaka.accent,
                                    size: 24,
                                  ),
                                ),
                                const SizedBox(width: 12),
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.start,
                                    children: [
                                      Text(
                                        biz.name,
                                        style: TextStyle(
                                          fontSize: 14,
                                          fontWeight: FontWeight.w700,
                                          color: context.abashyaka.textPrimary,
                                        ),
                                      ),
                                      if (biz.displayAddress.isNotEmpty) ...[
                                        const SizedBox(height: 2),
                                        Text(
                                          biz.displayAddress,
                                          style: TextStyle(
                                            fontSize: 12,
                                            color:
                                                context.abashyaka.textSecondary,
                                          ),
                                        ),
                                      ],
                                    ],
                                  ),
                                ),
                                if (biz.phoneE164 != null &&
                                    biz.phoneE164!.isNotEmpty)
                                  IconButton(
                                    icon: Icon(
                                      Icons.phone_rounded,
                                      color: context.abashyaka.accent,
                                    ),
                                    onPressed: () => _makeCall(biz.phoneE164),
                                  ),
                              ],
                            ),
                          ),
                        ],

                        if (p.description != null &&
                            p.description!.trim().isNotEmpty) ...[
                          const SizedBox(height: 20),
                          Text(
                            'Product Overview',
                            style: TextStyle(
                              fontSize: 16,
                              fontWeight: FontWeight.w700,
                              color: context.abashyaka.textPrimary,
                            ),
                          ),
                          const SizedBox(height: 8),
                          Text(
                            p.description!.trim(),
                            style: TextStyle(
                              fontSize: 13,
                              height: 1.5,
                              color: context.abashyaka.textSecondary,
                            ),
                          ),
                        ],
                        const SizedBox(height: 96),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),

          // Bottom sticky CTA bar matching Screen 12
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 14),
            decoration: BoxDecoration(
              color: context.abashyaka.card,
              boxShadow: [
                BoxShadow(
                  color: Colors.black.withValues(alpha: 0.06),
                  blurRadius: 10,
                  offset: const Offset(0, -4),
                ),
              ],
            ),
            child: SafeArea(
              child: Row(
                children: [
                  if (biz?.phoneE164 != null && biz!.phoneE164!.isNotEmpty) ...[
                    Expanded(
                      child: OutlinedButton(
                        onPressed: () => _makeCall(biz.phoneE164),
                      style: OutlinedButton.styleFrom(
                        padding: const EdgeInsets.symmetric(vertical: 14),
                        side: BorderSide(
                          color: context.abashyaka.accent,
                          width: 1.5,
                        ),
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(12),
                        ),
                      ),
                      child: Row(
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: [
                          Icon(
                            Icons.call_rounded,
                            size: 18,
                            color: context.abashyaka.accent,
                          ),
                          const SizedBox(width: 8),
                          Flexible(
                            child: Text(
                              'Call Store',
                              style: TextStyle(
                                fontSize: 14,
                                fontWeight: FontWeight.w700,
                                color: context.abashyaka.accent,
                              ),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                        ],
                      ),
                      ),
                    ),
                    const SizedBox(width: 14),
                  ],
                  Expanded(
                    child: ElevatedButton(
                      onPressed: () {
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(
                            content: Text(
                              'Order inquiry placed for ${p.name}!',
                            ),
                            backgroundColor: AppTheme.primary,
                          ),
                        );
                      },
                      style: ElevatedButton.styleFrom(
                        backgroundColor: AppTheme.emerald,
                        padding: const EdgeInsets.symmetric(vertical: 14),
                        elevation: 0,
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(12),
                        ),
                      ),
                      child: const Row(
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: [
                          Icon(
                            Icons.bolt_rounded,
                            size: 18,
                            color: Colors.white,
                          ),
                          SizedBox(width: 6),
                          Flexible(
                            child: Text(
                              'Inquire / Buy',
                              style: TextStyle(
                                fontSize: 14,
                                fontWeight: FontWeight.w700,
                                color: Colors.white,
                              ),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildFeatureRow(IconData icon, String text) {
    return Row(
      children: [
        Container(
          width: 28,
          height: 28,
          decoration: BoxDecoration(
            color: context.abashyaka.cardElevated,
            borderRadius: BorderRadius.circular(8),
          ),
          child: Icon(icon, size: 16, color: context.abashyaka.accent),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: Text(
            text,
            style: TextStyle(
              fontSize: 13,
              fontWeight: FontWeight.w500,
              color: context.abashyaka.textPrimary,
            ),
          ),
        ),
      ],
    );
  }

  Widget _placeholder() {
    return Column(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        Icon(
          Icons.hardware_rounded,
          size: 72,
          color: context.abashyaka.textMuted,
        ),
        const SizedBox(height: 8),
        Text(
          'Cordless Drill Machine 18V',
          style: TextStyle(
            color: context.abashyaka.textMuted,
            fontSize: 13,
            fontWeight: FontWeight.w600,
          ),
        ),
      ],
    );
  }
}
