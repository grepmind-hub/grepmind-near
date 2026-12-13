import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:cached_network_image/cached_network_image.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/providers/cart_provider.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';

class CustomerCartScreen extends ConsumerStatefulWidget {
  const CustomerCartScreen({super.key});

  @override
  ConsumerState<CustomerCartScreen> createState() => _CustomerCartScreenState();
}

class _CustomerCartScreenState extends ConsumerState<CustomerCartScreen> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) ref.read(cartProvider.notifier).validate();
    });
  }

  String _money(int minor) => '₹${(minor / 100).toStringAsFixed(2)}';

  @override
  Widget build(BuildContext context) {
    final cart = ref.watch(cartProvider);
    final notifier = ref.read(cartProvider.notifier);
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
        title: const Text('Your cart'),
        actions: [
          if (cart.hasLines)
            TextButton(onPressed: notifier.clear, child: const Text('Clear')),
        ],
      ),
      body: !cart.hasLines
          ? Center(
              child: Padding(
                padding: const EdgeInsets.all(28),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(
                      Icons.shopping_bag_outlined,
                      size: 56,
                      color: context.abashyaka.success,
                    ),
                    const SizedBox(height: 16),
                    Text(
                      'Your cart is empty',
                      style: Theme.of(context).textTheme.titleLarge,
                    ),
                    const SizedBox(height: 8),
                    const Text(
                      'Add orderable items from a nearby restaurant or cafe to get started.',
                      textAlign: TextAlign.center,
                    ),
                    const SizedBox(height: 20),
                    FilledButton(
                      style: FilledButton.styleFrom(
                        backgroundColor: AppTheme.emerald,
                        foregroundColor: Colors.white,
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(14),
                        ),
                      ),
                      onPressed: () => Navigator.pop(context),
                      child: const Text('Explore businesses'),
                    ),
                  ],
                ),
              ),
            )
          : RefreshIndicator(
              onRefresh: notifier.validate,
              child: ListView(
                padding: const EdgeInsets.all(16),
                children: [
                  Container(
                    padding: const EdgeInsets.all(16),
                    decoration: BoxDecoration(
                      color: context.abashyaka.card,
                      borderRadius: BorderRadius.circular(18),
                      border: Border.all(color: context.abashyaka.border),
                    ),
                    child: Row(
                      children: [
                        CircleAvatar(
                          backgroundColor: context.abashyaka.successSurface,
                          child: Icon(
                            Icons.storefront_rounded,
                            color: context.abashyaka.success,
                          ),
                        ),
                        const SizedBox(width: 12),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                cart.businessName ?? 'Merchant',
                                style: const TextStyle(
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                              Text(
                                'Single-merchant cart',
                                style: TextStyle(
                                  color: context.abashyaka.textSecondary,
                                ),
                              ),
                            ],
                          ),
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(height: 12),
                  for (final line in cart.lines.values)
                    _CartLineCard(
                      line: line,
                      validation: cart.validationItems[line.productId],
                      onDecrement: () => notifier.setQuantity(
                        line.productId,
                        line.quantity - 1,
                      ),
                      onIncrement: () => notifier.setQuantity(
                        line.productId,
                        line.quantity + 1,
                      ),
                      onRemove: () => notifier.remove(line.productId),
                    ),
                  if (cart.isValidating)
                    const Padding(
                      padding: EdgeInsets.all(16),
                      child: Center(child: CircularProgressIndicator()),
                    ),
                  if (cart.validationError != null)
                    _NoticeCard(
                      message: cart.validationError!,
                      action: TextButton.icon(
                        onPressed: notifier.validate,
                        icon: const Icon(Icons.refresh),
                        label: const Text('Retry'),
                      ),
                    ),
                  for (final item in cart.validationItems.values.where(
                    (item) => item['available'] != true,
                  ))
                    _NoticeCard(
                      message:
                          '${item['name'] ?? 'An item'} is unavailable or no longer has enough stock. Remove it to continue.',
                    ),
                  if (cart.subtotalMinor != null)
                    Container(
                      margin: const EdgeInsets.only(top: 8),
                      padding: const EdgeInsets.all(18),
                      decoration: BoxDecoration(
                        color: context.abashyaka.card,
                        borderRadius: BorderRadius.circular(18),
                        border: Border.all(color: context.abashyaka.border),
                      ),
                      child: Column(
                        children: [
                          _SummaryRow(
                            label: 'Server-verified subtotal',
                            value: _money(cart.subtotalMinor!),
                          ),
                          if (cart.minimumOrderMinor != null &&
                              cart.minimumOrderMinor! > 0) ...[
                            const Divider(height: 24),
                            _SummaryRow(
                              label: 'Merchant minimum',
                              value: _money(cart.minimumOrderMinor!),
                            ),
                            if (cart.subtotalMinor! < cart.minimumOrderMinor!)
                              Padding(
                                padding: const EdgeInsets.only(top: 8),
                                child: Text(
                                  'Add ${_money(cart.minimumOrderMinor! - cart.subtotalMinor!)} more to meet the minimum order.',
                                  style: TextStyle(
                                    color: context.abashyaka.warning,
                                  ),
                                ),
                              ),
                          ],
                          const SizedBox(height: 8),
                          Text(
                            'Prices and availability are refreshed from the merchant before continuing.',
                            style: TextStyle(
                              color: context.abashyaka.textSecondary,
                              fontSize: 12,
                            ),
                          ),
                        ],
                      ),
                    ),
                ],
              ),
            ),
      bottomNavigationBar: cart.hasLines
          ? SafeArea(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: FilledButton.icon(
                  onPressed: cart.isValidating || !cart.isValid
                      ? null
                      : () => Navigator.pop(context, true),
                  icon: const Icon(Icons.arrow_forward_rounded),
                  label: const Text('Continue to order'),
                  style: FilledButton.styleFrom(
                    backgroundColor: AppTheme.emerald,
                    foregroundColor: Colors.white,
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(16),
                    ),
                    minimumSize: const Size.fromHeight(52),
                  ),
                ),
              ),
            )
          : null,
    );
  }
}

class _CartLineCard extends StatelessWidget {
  const _CartLineCard({
    required this.line,
    required this.validation,
    required this.onDecrement,
    required this.onIncrement,
    required this.onRemove,
  });
  final CartLine line;
  final Map<String, dynamic>? validation;
  final VoidCallback onDecrement, onRemove;
  final VoidCallback? onIncrement;
  @override
  Widget build(BuildContext context) {
    final updated = validation?['unit_price_minor'] as int?;
    final mrpMinor = validation?['mrp_minor'] as int?;
    final unitLabel = validation?['unit_label'] as String?;
    final unavailable = validation != null && validation!['available'] != true;
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: context.abashyaka.card,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(
          color: unavailable
              ? Theme.of(context).colorScheme.onErrorContainer
                    .withValues(alpha: 0.4)
              : context.abashyaka.border,
        ),
      ),
      child: Row(
        children: [
          Container(
            width: 58,
            height: 58,
            clipBehavior: Clip.antiAlias,
            decoration: BoxDecoration(
              color: context.abashyaka.cardElevated,
              borderRadius: BorderRadius.circular(12),
            ),
            child: line.imageUrl == null || line.imageUrl!.isEmpty
                ? Icon(
                    Icons.shopping_bag_outlined,
                    color: context.abashyaka.accent,
                  )
                : CachedNetworkImage(
                    imageUrl: apiClient.resolveMediaUrl(line.imageUrl!),
                    fit: BoxFit.cover,
                    errorWidget: (_, _, _) => Icon(
                      Icons.shopping_bag_outlined,
                      color: context.abashyaka.accent,
                    ),
                  ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  line.name,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
                if (unitLabel != null && unitLabel.isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    unitLabel,
                    style: TextStyle(
                      fontSize: 12,
                      color: context.abashyaka.textMuted,
                    ),
                  ),
                ],
                const SizedBox(height: 4),
                Wrap(
                  spacing: 6,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    Text(
                      updated == null
                          ? 'Price refresh pending'
                          : '₹${(updated / 100).toStringAsFixed(2)} each',
                      style: TextStyle(
                        color: context.abashyaka.textSecondary,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    if (updated != null &&
                        mrpMinor != null &&
                        mrpMinor > updated)
                      Text(
                        '₹${(mrpMinor / 100).toStringAsFixed(2)}',
                        style: TextStyle(
                          fontSize: 12,
                          color: context.abashyaka.textMuted,
                          decoration: TextDecoration.lineThrough,
                        ),
                      ),
                  ],
                ),
                if (updated != null)
                  Padding(
                    padding: const EdgeInsets.only(top: 2),
                    child: Text(
                      'Line total: ₹${((updated * line.quantity) / 100).toStringAsFixed(2)}',
                      style: TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w700,
                        color: context.abashyaka.accent,
                      ),
                    ),
                  ),
                if (validation?['price_changed'] == true)
                  Text(
                    'Price updated by merchant',
                    style: TextStyle(
                      color: context.abashyaka.warning,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                if (unavailable)
                  Text(
                    'Unavailable',
                    style: TextStyle(
                      color: Theme.of(context).colorScheme.onErrorContainer,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
              ],
            ),
          ),
          Column(
            children: [
              IconButton(
                onPressed: onRemove,
                icon: const Icon(Icons.delete_outline),
                tooltip: 'Remove item',
              ),
              Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  IconButton(
                    onPressed: onDecrement,
                    icon: const Icon(Icons.remove_circle_outline),
                    constraints: const BoxConstraints(
                      minWidth: 40,
                      minHeight: 40,
                    ),
                  ),
                  Text(
                    '${line.quantity}',
                    style: const TextStyle(fontWeight: FontWeight.w700),
                  ),
                  IconButton(
                    onPressed: line.quantity >= 50 ? null : onIncrement,
                    icon: const Icon(Icons.add_circle_outline),
                    constraints: const BoxConstraints(
                      minWidth: 40,
                      minHeight: 40,
                    ),
                  ),
                ],
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _SummaryRow extends StatelessWidget {
  const _SummaryRow({required this.label, required this.value});
  final String label, value;
  @override
  Widget build(BuildContext context) => Row(
    mainAxisAlignment: MainAxisAlignment.spaceBetween,
    children: [
      Expanded(child: Text(label)),
      const SizedBox(width: 12),
      Flexible(
        child: Text(
          value,
          textAlign: TextAlign.end,
          style: const TextStyle(fontWeight: FontWeight.w700),
        ),
      ),
    ],
  );
}

class _NoticeCard extends StatelessWidget {
  const _NoticeCard({required this.message, this.action});
  final String message;
  final Widget? action;
  @override
  Widget build(BuildContext context) => Container(
    margin: const EdgeInsets.only(top: 10),
    padding: const EdgeInsets.all(12),
    decoration: BoxDecoration(
      color: context.abashyaka.warningSurface,
      borderRadius: BorderRadius.circular(12),
    ),
    child: Row(
      children: [
        Expanded(
          child: Text(
            message,
            style: TextStyle(color: context.abashyaka.warning),
          ),
        ),
        ?action,
      ],
    ),
  );
}
