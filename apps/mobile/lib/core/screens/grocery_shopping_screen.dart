import 'dart:async';
import 'dart:math' as math;

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:abashyaka_mobile/core/models/business.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/providers/app_provider.dart';
import 'package:abashyaka_mobile/core/providers/cart_provider.dart';
import 'package:abashyaka_mobile/core/providers/customer_orders_provider.dart';
import 'package:abashyaka_mobile/core/screens/checkout_review_screen.dart';
import 'package:abashyaka_mobile/core/screens/customer_cart_screen.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';
import 'package:abashyaka_mobile/core/widgets/premium_network_image.dart';
import 'package:abashyaka_mobile/features/location/location_selection_sheet.dart';

enum _ShoppingCategory {
  grocery('Grocery', 'groceries'),
  food('Food', 'dishes'),
  shops('Shops', 'products'),
  electronics('Electronics', 'products'),
  fashion('Fashion', 'products'),
  homeFurniture('Home & Furniture', 'products');

  const _ShoppingCategory(this.title, this.items);
  final String title;
  final String items;

  String get slug => this == homeFurniture ? 'home_furniture' : name;

  bool get isRetail => this != food && this != grocery;
}

class GroceryShoppingScreen extends _LocalShoppingScreen {
  const GroceryShoppingScreen({super.key, super.productId})
    : super(category: _ShoppingCategory.grocery);
}

class FoodShoppingScreen extends _LocalShoppingScreen {
  const FoodShoppingScreen({super.key, super.productId})
    : super(category: _ShoppingCategory.food);
}

Widget? localShoppingDestination(String slug, {String? productId}) {
  return switch (slug) {
    'food' => FoodShoppingScreen(productId: productId),
    'grocery' => GroceryShoppingScreen(productId: productId),
    'shops' => _LocalShoppingScreen(
      category: _ShoppingCategory.shops,
      productId: productId,
    ),
    'electronics' => _LocalShoppingScreen(
      category: _ShoppingCategory.electronics,
      productId: productId,
    ),
    'fashion' => _LocalShoppingScreen(
      category: _ShoppingCategory.fashion,
      productId: productId,
    ),
    'home_furniture' => _LocalShoppingScreen(
      category: _ShoppingCategory.homeFurniture,
      productId: productId,
    ),
    _ => null,
  };
}

class _LocalShoppingScreen extends ConsumerWidget {
  const _LocalShoppingScreen({
    super.key,
    required this.category,
    this.productId,
  });

  final _ShoppingCategory category;
  final String? productId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final location = ref.watch(appLocationProvider);
    return _LocalProductList(
      key: ValueKey((category, location.cityName, location.localityName)),
      category: category,
      city: location.cityName,
      locality: location.localityName,
      productId: productId,
    );
  }
}

typedef _LocalProduct = ({
  Product product,
  String seller,
  bool deliveryEnabled,
  bool orderingEnabled,
});

String _price(int minor, [String currency = 'INR']) =>
    '${currency == 'INR' ? '₹' : '$currency '}${(minor / 100).toStringAsFixed(2)}';

int _stockLimit(_LocalProduct item) {
  final product = item.product;
  if (!item.orderingEnabled ||
      !product.isPublished ||
      product.stockStatus == 'out_of_stock' ||
      product.price == null) {
    return 0;
  }
  return product.inventoryMode == 'finite'
      ? math.min(50, product.availableQuantity ?? 0)
      : 50;
}

String _availability(_LocalProduct item) {
  if (!item.orderingEnabled) return 'Ordering unavailable';
  return item.product.price == null ? 'Price on request' : 'Out of stock';
}

class _LocalProductList extends ConsumerStatefulWidget {
  const _LocalProductList({
    super.key,
    required this.category,
    required this.city,
    required this.locality,
    this.productId,
  });

  final String? productId;

  final _ShoppingCategory category;
  final String city;
  final String locality;

  @override
  ConsumerState<_LocalProductList> createState() => _LocalProductListState();
}

class _LocalProductListState extends ConsumerState<_LocalProductList> {
  final _scroll = ScrollController();
  final _items = <_LocalProduct>[];
  final _sellerDelivery = <String, bool>{};
  List<String> _groups = [];
  CancelToken? _request;
  Timer? _searchDebounce;
  String _query = '', _group = '';
  String? _seller;
  bool _openedFeaturedProduct = false;
  int _offset = 0;
  bool _hasMore = true, _loading = false, _error = false, _cartBusy = false;

  bool get _hasLocation => widget.city.isNotEmpty && widget.locality.isNotEmpty;

  @override
  void initState() {
    super.initState();
    _scroll.addListener(_onScroll);
    unawaited(_load());
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final userId = ref.read(currentUserProvider)?.id;
      if (userId != null) {
        unawaited(ref.read(cartProvider.notifier).loadForUser(userId));
      }
    });
  }

  @override
  void dispose() {
    _searchDebounce?.cancel();
    _request?.cancel();
    _scroll.dispose();
    super.dispose();
  }

  void _onScroll() {
    if (_scroll.position.extentAfter < 300 && !_error) unawaited(_load());
  }

  Future<void> _reload() {
    _request?.cancel();
    setState(() {
      _items.clear();
      _offset = 0;
      _error = _loading = false;
      _hasMore = true;
    });
    return _load();
  }

  Future<void> _load() async {
    if (!_hasLocation || _loading || !_hasMore) return;
    final request = _request = CancelToken();
    final offset = _offset;
    setState(() {
      _loading = true;
      _error = false;
    });
    try {
      final response = await apiClient.get<Map<String, dynamic>>(
        widget.category.isRetail
            ? '/retail/products'
            : '/${widget.category.slug}/products',
        cancelToken: request,
        queryParameters: {
          'city': widget.city,
          if (widget.category.isRetail) 'vertical': widget.category.slug,
          'locality': widget.locality,
          'offset': offset,
          if (widget.productId != null && !_openedFeaturedProduct)
            'product_id': widget.productId,
          if (_query.isNotEmpty) 'q': _query,
          if (_group.isNotEmpty) 'category': _group,
          if (_seller != null) 'business_id': _seller,
        },
      );
      if (!mounted || request.isCancelled) return;
      final payload = response.data!;
      final metadata = payload['meta'] as Map<String, dynamic>;
      final knownIds = _items.map((item) => item.product.id).toSet();
      final nextItems = (payload['data'] as List)
          .cast<Map<String, dynamic>>()
          .map(
            (row) => (
              product: Product.fromJson(row['product'] as Map<String, dynamic>),
              seller: row['business_name'] as String,
              deliveryEnabled: row['delivery_enabled'] == true,
              orderingEnabled: row['ordering_enabled'] == true,
            ),
          )
          .where((item) => knownIds.add(item.product.id))
          .toList();
      setState(() {
        _items.addAll(nextItems);
        for (final item in nextItems) {
          _sellerDelivery[item.product.businessId] = item.deliveryEnabled;
        }
        _offset = metadata['next_offset'] as int;
        _hasMore = metadata['has_more'] == true && _offset > offset;
        if (offset == 0) {
          _groups = (metadata['categories'] as List).cast<String>();
        }
        _loading = false;
      });
      if (widget.productId != null &&
          !_openedFeaturedProduct &&
          nextItems.isNotEmpty) {
        _openedFeaturedProduct = true;
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) _showDetails(nextItems.first);
        });
      }
    } catch (_) {
      if (!mounted || request.isCancelled) return;
      setState(() {
        _loading = false;
        _error = true;
      });
    }
  }

  Future<void> _changeQuantity(_LocalProduct item, {int delta = 1}) async {
    final userId = ref.read(currentUserProvider)?.id;
    if (userId == null || _cartBusy) return;
    final notifier = ref.read(cartProvider.notifier);
    setState(() => _cartBusy = true);
    try {
      await notifier.loadForUser(userId);
      if (!mounted || ref.read(currentUserProvider)?.id != userId) return;
      final cart = ref.read(cartProvider);
      final product = item.product;
      if (delta < 0) {
        final quantity = cart.lines[product.id]?.quantity;
        if (quantity != null) {
          await notifier.setQuantity(product.id, quantity - 1);
        }
        return;
      }
      var replace = false;
      if (cart.hasLines && cart.businessId != product.businessId) {
        replace = await _confirmChangeShop(cart, item.seller) ?? false;
        if (!mounted ||
            !replace ||
            ref.read(currentUserProvider)?.id != userId) {
          return;
        }
        final current = ref.read(cartProvider);
        if (current.hasLines &&
            current.businessId != cart.businessId &&
            current.businessId != product.businessId) {
          return;
        }
      }
      final added = await notifier.addProduct(
        userId: userId,
        businessId: product.businessId,
        businessName: item.seller,
        product: product,
        replaceExisting: replace,
        quantity: delta,
      );
      if (!mounted) return;
      if (!added) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('This quantity is unavailable.')),
        );
      } else if (replace && _seller != null && _seller != product.businessId) {
        _seller = null;
        _group = '';
        unawaited(_reload());
      }
    } finally {
      if (mounted) setState(() => _cartBusy = false);
    }
  }

  Future<bool?> _confirmChangeShop(CartState cart, String seller) {
    return showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Switch shops?'),
        content: Text(
          'Your cart has items from ${cart.businessName ?? 'another shop'}. Replace them with items from $seller?',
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
    );
  }

  Future<void> _viewCart() async {
    final proceed = await Navigator.of(
      context,
    ).push<bool>(MaterialPageRoute(builder: (_) => const CustomerCartScreen()));
    if (!mounted || proceed != true) return;
    final cart = ref.read(cartProvider);
    final shopId = cart.businessId;
    if (shopId == null || !cart.hasLines) return;
    final ordered = await Navigator.of(context).push<bool>(
      MaterialPageRoute(
        builder: (_) => CheckoutReviewScreen(
          businessId: shopId,
          businessName: cart.businessName ?? 'Shop',
          initialDelivery: _sellerDelivery[shopId] ?? true,
        ),
      ),
    );
    if (mounted && ordered == true) {
      _seller = null;
      _group = '';
      unawaited(
        ref
            .read(customerOrdersProvider.notifier)
            .load(userId: ref.read(currentUserProvider)?.id),
      );
      unawaited(_reload());
    }
  }

  void _showDetails(_LocalProduct item) {
    showModalBottomSheet<void>(
      context: context,
      useSafeArea: true,
      isScrollControlled: true,
      showDragHandle: true,
      backgroundColor: context.abashyaka.card,
      builder: (_) => _LocalProductDetails(
        item: item,
        onChange: (product, delta) => _changeQuantity((
          product: product,
          seller: item.seller,
          deliveryEnabled: item.deliveryEnabled,
          orderingEnabled: item.orderingEnabled,
        ), delta: delta),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final cart = ref.watch(cartProvider);
    final user = ref.watch(currentUserProvider);
    final showCart = user != null && cart.userId == user.id && cart.hasLines;
    final subtotal = cart.lines.values.fold(
      0,
      (sum, line) => sum + line.priceHintMinor * line.quantity,
    );

    return Scaffold(
      appBar: AppBar(
        title: Text(widget.category.title),
        actions: [
          TextButton.icon(
            onPressed: () => LocationSelectionSheet.show(context),
            icon: const Icon(Icons.location_on_outlined, size: 18),
            label: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 140),
              child: Text(
                widget.locality.isEmpty ? 'Select area' : widget.locality,
                overflow: TextOverflow.ellipsis,
              ),
            ),
          ),
        ],
      ),
      body: !_hasLocation
          ? Center(
              child: Text(
                'Choose a locality to shop for ${widget.category.items}.',
              ),
            )
          : RefreshIndicator(
              onRefresh: _reload,
              child: CustomScrollView(
                controller: _scroll,
                physics: const AlwaysScrollableScrollPhysics(),
                slivers: [
                  SliverPadding(
                    padding: const EdgeInsets.fromLTRB(16, 4, 16, 10),
                    sliver: SliverToBoxAdapter(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          TextField(
                            key: ValueKey('${widget.category.slug}_search'),
                            decoration: InputDecoration(
                              hintText: 'Search ${widget.category.items}',
                              prefixIcon: const Icon(Icons.search),
                            ),
                            maxLength: 100,
                            buildCounter: (
                              _, {
                              required currentLength,
                              required isFocused,
                              maxLength,
                            }) => null,
                            onChanged: (value) {
                              _searchDebounce?.cancel();
                              _searchDebounce = Timer(
                                const Duration(milliseconds: 300),
                                () {
                                  _query = value.trim();
                                  unawaited(_reload());
                                },
                              );
                            },
                          ),
                          if (showCart || _seller != null || _groups.isNotEmpty)
                            SingleChildScrollView(
                              scrollDirection: Axis.horizontal,
                              padding: const EdgeInsets.only(top: 8),
                              child: Row(
                                spacing: 8,
                                children: [
                                  if (showCart || _seller != null)
                                    FilterChip(
                                      label: Text(
                                        showCart
                                            ? 'Shop in cart'
                                            : 'Selected shop',
                                      ),
                                      selected: _seller != null,
                                      onSelected: (selected) {
                                        _seller = selected
                                            ? cart.businessId
                                            : null;
                                        _group = '';
                                        unawaited(_reload());
                                      },
                                    ),
                                  if (_groups.isNotEmpty)
                                    ChoiceChip(
                                      label: const Text('All'),
                                      selected: _group.isEmpty,
                                      onSelected: (_) {
                                        _group = '';
                                        unawaited(_reload());
                                      },
                                    ),
                                  for (final group in _groups)
                                    ChoiceChip(
                                      label: Text(
                                        group[0].toUpperCase() +
                                            group.substring(1),
                                      ),
                                      selected: _group == group,
                                      onSelected: (selected) {
                                        _group = selected ? group : '';
                                        unawaited(_reload());
                                      },
                                    ),
                                ],
                              ),
                            ),
                        ],
                      ),
                    ),
                  ),
                  SliverPadding(
                    padding: const EdgeInsets.symmetric(horizontal: 16),
                    sliver: SliverList.builder(
                      itemCount: _items.length,
                      itemBuilder: (context, index) {
                        final item = _items[index];
                        return _LocalProductRow(
                          item: item,
                          quantity: showCart
                              ? cart.lines[item.product.id]?.quantity ?? 0
                              : 0,
                          onDetails: () => _showDetails(item),
                          onAdd: user == null || _cartBusy
                              ? null
                              : () => _changeQuantity(item),
                          onRemove: _cartBusy
                              ? null
                              : () => _changeQuantity(item, delta: -1),
                        );
                      },
                    ),
                  ),
                  SliverToBoxAdapter(
                    child: Padding(
                      padding: const EdgeInsets.all(16),
                      child: Center(
                        child: _loading
                            ? const CircularProgressIndicator()
                            : _error
                            ? TextButton(
                                onPressed: _load,
                                child: Text(
                                  'Could not load ${widget.category.items}. Retry',
                                ),
                              )
                            : _items.isEmpty
                            ? Text(
                                'No ${widget.category.items} match these filters.',
                              )
                            : _hasMore
                            ? TextButton(
                                onPressed: _load,
                                child: const Text('Load more'),
                              )
                            : null,
                      ),
                    ),
                  ),
                ],
              ),
            ),
      bottomNavigationBar: showCart
          ? SafeArea(
              minimum: const EdgeInsets.fromLTRB(16, 8, 16, 12),
              child: FilledButton(
                onPressed: _cartBusy ? null : _viewCart,
                child: Wrap(
                  alignment: WrapAlignment.spaceBetween,
                  spacing: 12,
                  children: [
                    Text(
                      '${cart.itemCount} ${cart.itemCount == 1 ? 'item' : 'items'} · ${_price(subtotal, cart.currency ?? 'INR')}',
                    ),
                    const Text('View cart'),
                  ],
                ),
              ),
            )
          : null,
    );
  }
}

class _LocalProductRow extends StatelessWidget {
  const _LocalProductRow({
    required this.item,
    required this.quantity,
    required this.onDetails,
    this.onAdd,
    this.onRemove,
  });

  final _LocalProduct item;
  final int quantity;
  final VoidCallback onDetails;
  final VoidCallback? onAdd, onRemove;

  @override
  Widget build(BuildContext context) {
    final product = item.product;
    final styles = Theme.of(context).textTheme;
    final pricedPacks = product.packs
        .where((pack) => pack.stockStatus != 'out_of_stock')
        .map((pack) => pack.price)
        .whereType<double>()
        .toList();
    final fromPrice = pricedPacks.isEmpty ? null : pricedPacks.reduce(math.min);
    final String? priceLabel = product.packs.isNotEmpty && fromPrice != null
        ? 'From ${_price((fromPrice * 100).round(), product.currency)}'
        : (product.packs.isEmpty && product.price != null
              ? _price((product.price! * 100).round(), product.currency)
              : null);
    return Card(
      margin: const EdgeInsets.only(bottom: 12),
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            InkWell(
              onTap: onDetails,
              borderRadius: BorderRadius.circular(16),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  _LocalProductPhoto(product: product, width: 104, height: 104),
                  const SizedBox(width: 14),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          product.name,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: styles.titleMedium?.copyWith(
                            fontWeight: FontWeight.w700,
                            height: 1.25,
                          ),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          [
                            if (product.unitLabel?.trim().isNotEmpty == true)
                              product.unitLabel!,
                            item.seller,
                            if (item.orderingEnabled && !item.deliveryEnabled)
                              'Pickup',
                          ].join(' · '),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: styles.bodySmall?.copyWith(
                            color: context.abashyaka.textSecondary,
                          ),
                        ),
                        if (product.description?.trim().isNotEmpty == true) ...[
                          const SizedBox(height: 4),
                          Text(
                            product.description!.trim(),
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: styles.bodySmall?.copyWith(
                              color: context.abashyaka.textMuted,
                              height: 1.3,
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                  const Icon(Icons.chevron_right, size: 20),
                ],
              ),
            ),
            const SizedBox(height: 10),
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                if (priceLabel != null)
                  Flexible(
                    child: Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 14,
                        vertical: 7,
                      ),
                      decoration: BoxDecoration(
                        color: context.abashyaka.priceHighlight.withValues(
                          alpha: 0.14,
                        ),
                        borderRadius: BorderRadius.circular(999),
                      ),
                      child: Text(
                        priceLabel,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: styles.titleMedium?.copyWith(
                          fontWeight: FontWeight.w800,
                          height: 1.2,
                          color: context.abashyaka.priceHighlight,
                        ),
                      ),
                    ),
                  )
                else
                  const SizedBox.shrink(),
                if (product.discountPercent case final discount?) ...[
                  const SizedBox(width: 8),
                  Text(
                    _price((product.mrp! * 100).round(), product.currency),
                    style: styles.bodySmall?.copyWith(
                      decoration: TextDecoration.lineThrough,
                      color: context.abashyaka.textMuted,
                    ),
                  ),
                  const SizedBox(width: 6),
                  Text(
                    '$discount% off',
                    style: styles.labelSmall?.copyWith(
                      color: context.abashyaka.success,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ],
                const SizedBox(width: 12),
                product.packs.isNotEmpty
                    ? OutlinedButton(
                        onPressed: onDetails,
                        style: OutlinedButton.styleFrom(
                          minimumSize: const Size(118, 48),
                          padding: const EdgeInsets.symmetric(horizontal: 16),
                          textStyle: const TextStyle(
                            fontSize: 14,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        child: const Text('Choose size'),
                      )
                    : _stockLimit(item) == 0 && quantity == 0
                    ? Text(_availability(item))
                    : quantity == 0
                    ? OutlinedButton(
                        onPressed: onAdd,
                        style: OutlinedButton.styleFrom(
                          minimumSize: const Size(112, 48),
                          padding: const EdgeInsets.symmetric(horizontal: 16),
                          textStyle: const TextStyle(
                            fontSize: 14,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        child: const Text('Add'),
                      )
                    : _QuantityControl(
                        quantity: quantity,
                        onRemove: onRemove,
                        onAdd: quantity < _stockLimit(item) ? onAdd : null,
                      ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _LocalProductDetails extends ConsumerStatefulWidget {
  const _LocalProductDetails({required this.item, required this.onChange});
  final _LocalProduct item;
  final Future<void> Function(Product, int) onChange;

  @override
  ConsumerState<_LocalProductDetails> createState() =>
      _LocalProductDetailsState();
}

class _LocalProductDetailsState extends ConsumerState<_LocalProductDetails> {
  int _selected = 1;
  int _packIndex = 0;

  @override
  Widget build(BuildContext context) {
    final listing = widget.item.product;
    final dietaryLabel = switch (listing.dietaryType) {
      'veg' => 'Vegetarian',
      'vegan' => 'Vegan',
      'non_veg' => 'Non-vegetarian',
      'egg' => 'Contains egg',
      _ => null,
    };
    final product = listing.packs.isEmpty ? listing : listing.packs[_packIndex];
    final selectedItem = (
      product: product,
      seller: widget.item.seller,
      deliveryEnabled: widget.item.deliveryEnabled,
      orderingEnabled: widget.item.orderingEnabled,
    );
    final cart = ref.watch(cartProvider);
    final user = ref.watch(currentUserProvider);
    final quantity = user != null && cart.userId == user.id
        ? cart.lines[product.id]?.quantity ?? 0
        : 0;
    final limit = _stockLimit(selectedItem);
    final unitPrice = ((product.price ?? 0) * 100).round();
    return SafeArea(
      top: false,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Align(
              alignment: AlignmentDirectional.centerEnd,
              child: IconButton(
                tooltip: 'Close product details',
                onPressed: () => Navigator.of(context).pop(),
                icon: const Icon(Icons.close),
              ),
            ),
            _LocalProductPhoto(product: listing, height: 168),
            const SizedBox(height: 12),
            Text(listing.name, style: Theme.of(context).textTheme.titleLarge),
            Text(widget.item.seller),
            if (dietaryLabel != null) Text(dietaryLabel),
            if (listing.packs.isNotEmpty) ...[
              const SizedBox(height: 12),
              Text('Pack size', style: Theme.of(context).textTheme.titleSmall),
              Wrap(
                spacing: 8,
                children: [
                  for (var index = 0; index < listing.packs.length; index++)
                    ChoiceChip(
                      label: Text(listing.packs[index].unitLabel ?? ''),
                      selected: _packIndex == index,
                      onSelected: (_) => setState(() {
                        _packIndex = index;
                        _selected = 1;
                      }),
                    ),
                ],
              ),
            ] else if (product.unitLabel?.trim().isNotEmpty == true)
              Text(product.unitLabel!),
            if (widget.item.orderingEnabled && !widget.item.deliveryEnabled)
              const Text('Pickup from shop'),
            if (listing.description?.trim().isNotEmpty == true)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: Text(listing.description!),
              ),
            if (product.price != null)
              Text('${_price(unitPrice, product.currency)} per item'),
            if (product.discountPercent case final discount?)
              Wrap(
                spacing: 8,
                children: [
                  Text(
                    _price((product.mrp! * 100).round(), product.currency),
                    style: const TextStyle(
                      decoration: TextDecoration.lineThrough,
                    ),
                  ),
                  Text(
                    '$discount% off',
                    style: TextStyle(color: context.abashyaka.success),
                  ),
                ],
              ),
            if (limit == 0 && quantity == 0)
              Text(_availability(selectedItem))
            else ...[
              const SizedBox(height: 8),
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Expanded(child: Text(quantity > 0 ? 'In cart' : 'Quantity')),
                  _QuantityControl(
                    quantity: quantity > 0 ? quantity : _selected,
                    onAdd: quantity > 0
                        ? (quantity < limit
                              ? () => widget.onChange(product, 1)
                              : null)
                        : (_selected < limit
                              ? () => setState(() => _selected++)
                              : null),
                    onRemove: quantity > 0
                        ? () => widget.onChange(product, -1)
                        : (_selected > 1
                              ? () => setState(() => _selected--)
                              : null),
                  ),
                ],
              ),
              if (quantity > 0)
                Text(
                  'Subtotal ${_price(unitPrice * quantity, product.currency)}',
                )
              else
                FilledButton(
                  onPressed: user == null
                      ? null
                      : () => widget.onChange(product, _selected),
                  child: Text(
                    'Add to cart · ${_price(unitPrice * _selected, product.currency)}',
                  ),
                ),
            ],
          ],
        ),
      ),
    );
  }
}

class _QuantityControl extends StatelessWidget {
  const _QuantityControl({required this.quantity, this.onAdd, this.onRemove});
  final int quantity;
  final VoidCallback? onAdd, onRemove;

  @override
  Widget build(BuildContext context) => Row(
    mainAxisSize: MainAxisSize.min,
    children: [
      IconButton(
        tooltip: 'Decrease quantity',
        onPressed: onRemove,
        icon: const Icon(Icons.remove),
      ),
      SizedBox(
        width: 24,
        child: Text('$quantity', textAlign: TextAlign.center),
      ),
      IconButton(
        tooltip: 'Increase quantity',
        onPressed: onAdd,
        icon: const Icon(Icons.add),
      ),
    ],
  );
}

class _LocalProductPhoto extends StatelessWidget {
  const _LocalProductPhoto({
    required this.product,
    required this.height,
    this.width,
  });
  final Product product;
  final double height;
  final double? width;

  @override
  Widget build(BuildContext context) {
    final url = product.imageUrl;
    final placeholder = ColoredBox(
      color: context.abashyaka.cardElevated,
      child: Center(
        child: Icon(
          Icons.shopping_basket_outlined,
          color: context.abashyaka.accent,
        ),
      ),
    );
    return ClipRRect(
      borderRadius: BorderRadius.circular(14),
      child: SizedBox(
        width: width,
        height: height,
        child: url == null || url.trim().isEmpty
            ? placeholder
            : PremiumNetworkImage(
                imageUrl: apiClient.resolveMediaUrl(url),
                fit: width == null ? BoxFit.contain : BoxFit.cover,
                errorWidget: placeholder,
              ),
      ),
    );
  }
}
