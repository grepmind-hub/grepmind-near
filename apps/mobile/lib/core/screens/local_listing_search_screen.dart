import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/cart_provider.dart';
import 'package:grepmind_mobile/core/screens/booking_scheduler_screen.dart';
import 'package:grepmind_mobile/core/screens/business_detail_screen.dart';
import 'package:grepmind_mobile/core/screens/checkout_review_screen.dart';
import 'package:grepmind_mobile/core/screens/customer_cart_screen.dart';
import 'package:grepmind_mobile/core/screens/service_request_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/premium_network_image.dart';
import 'package:grepmind_mobile/features/location/location_selection_sheet.dart';

enum _Kind { all, product, service, shop }

class LocalListingSearchScreen extends ConsumerStatefulWidget {
  const LocalListingSearchScreen({super.key, this.initialQuery = ''});

  final String initialQuery;

  @override
  ConsumerState<LocalListingSearchScreen> createState() =>
      _LocalListingSearchScreenState();
}

class _LocalListingSearchScreenState
    extends ConsumerState<LocalListingSearchScreen> {
  late final _search = TextEditingController(text: widget.initialQuery);
  late String _query = widget.initialQuery.trim();
  final _results = <Map<String, dynamic>>[];
  _Kind _kind = _Kind.all;
  CancelToken? _request;
  int _offset = 0;
  bool _hasMore = false;
  bool _loading = false;
  bool _failed = false;

  @override
  void initState() {
    super.initState();
    ref.listenManual(appLocationProvider, (previous, current) {
      if (previous?.cityName != current.cityName ||
          previous?.localityName != current.localityName) {
        _submit(_query, location: current);
      }
    });
    if (_query.isNotEmpty) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) unawaited(_load());
      });
    }
  }

  @override
  void dispose() {
    _request?.cancel();
    _search.dispose();
    super.dispose();
  }

  void _submit(String value, {AppLocation? location}) {
    _request?.cancel();
    setState(() {
      _query = value.trim();
      _results.clear();
      _offset = 0;
      _hasMore = _loading = _failed = false;
    });
    unawaited(_load(location: location));
  }

  Future<void> _load({AppLocation? location}) async {
    final place = location ?? ref.read<AppLocation>(appLocationProvider);
    if (_loading ||
        _query.isEmpty ||
        place.cityName.isEmpty ||
        place.localityName.isEmpty) {
      return;
    }
    final token = _request = CancelToken();
    setState(() {
      _loading = true;
      _failed = false;
    });
    try {
      final response = await apiClient.get<Map<String, dynamic>>(
        '/discovery/search',
        cancelToken: token,
        queryParameters: {
          'q': _query,
          'kind': _kind.name,
          'city': place.cityName,
          'locality': place.localityName,
          'offset': _offset,
        },
      );
      if (!mounted || token.isCancelled) return;
      final result = response.data!;
      final metadata = result['meta'] as Map<String, dynamic>;
      setState(() {
        _results.addAll((result['data'] as List).cast<Map<String, dynamic>>());
        _offset = metadata['next_offset'] as int;
        _hasMore = metadata['has_more'] == true;
        _loading = false;
      });
    } catch (_) {
      if (!mounted || token.isCancelled) return;
      setState(() {
        _loading = false;
        _failed = true;
      });
    }
  }

  void _open(Map<String, dynamic> item) {
    final businessId = item['business_id'] as String;
    final seller = item['business_name'] as String;
    final Widget target;
    switch (item['kind']) {
      case 'product':
        target = _SearchProductDetails(item: item);
      case 'service':
        final service = Service.fromJson(
          item['service'] as Map<String, dynamic>,
        );
        target = item['booking_available'] == true
            ? BookingSchedulerScreen(
                businessId: businessId,
                businessName: seller,
                selectedService: service,
              )
            : ServiceRequestScreen(
                businessId: businessId,
                businessName: seller,
                initialServiceId: service.id,
              );
      default:
        target = BusinessDetailScreen(businessId: businessId);
    }
    Navigator.of(context).push<void>(MaterialPageRoute(builder: (_) => target));
  }

  @override
  Widget build(BuildContext context) {
    final area = ref.watch(appLocationProvider);
    return Scaffold(
      backgroundColor: context.abashyaka.canvas,
      appBar: AppBar(title: const Text('Search nearby')),
      body: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
            child: TextField(
              controller: _search,
              textInputAction: TextInputAction.search,
              maxLength: 100,
              buildCounter: (
                _, {
                required currentLength,
                required isFocused,
                maxLength,
              }) => null,
              onSubmitted: _submit,
              decoration: InputDecoration(
                labelText: 'Products, shops and services',
                suffixIcon: IconButton(
                  tooltip: 'Search',
                  onPressed: () {
                    FocusScope.of(context).unfocus();
                    _submit(_search.text);
                  },
                  icon: const Icon(Icons.search),
                ),
              ),
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton.icon(
                onPressed: () => LocationSelectionSheet.show(context),
                icon: const Icon(Icons.location_on_outlined),
                label: Text(
                  area.localityName.isEmpty
                      ? 'Choose locality'
                      : '${area.localityName}, ${area.cityName}',
                ),
              ),
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Wrap(
              spacing: 8,
              children: [
                for (final (kind, title) in const [
                  (_Kind.all, 'All'),
                  (_Kind.product, 'Products'),
                  (_Kind.shop, 'Shops'),
                  (_Kind.service, 'Services'),
                ])
                  ChoiceChip(
                    label: Text(title),
                    selected: kind == _kind,
                    onSelected: (_) {
                      _kind = kind;
                      _submit(_query);
                    },
                  ),
              ],
            ),
          ),
          Expanded(
            child: _results.isEmpty && _loading
                ? const Center(child: CircularProgressIndicator())
                : _results.isEmpty && !_failed
                ? Center(
                    child: Padding(
                      padding: const EdgeInsets.all(20),
                      child: Text(
                        area.localityName.isEmpty
                            ? 'Choose a locality to search.'
                            : _query.isEmpty
                            ? 'Search for a product, shop or service.'
                            : 'No matches in ${area.localityName}.',
                      ),
                    ),
                  )
                : ListView.builder(
                    padding: const EdgeInsets.all(16),
                    itemCount: _results.length + 1,
                    itemBuilder: (context, index) {
                      if (index == _results.length) {
                        return Center(
                          child: _loading
                              ? const CircularProgressIndicator()
                              : _failed
                              ? TextButton(
                                  onPressed: _load,
                                  child: const Text(
                                    'Could not load results. Retry',
                                  ),
                                )
                              : _hasMore
                              ? TextButton(
                                  onPressed: _load,
                                  child: const Text('Load more'),
                                )
                              : null,
                        );
                      }
                      final result = _results[index];
                      final (icon, kindLabel) = switch (result['kind']) {
                        'product' => (Icons.shopping_bag_outlined, 'Product'),
                        'service' => (Icons.handyman_outlined, 'Service'),
                        _ => (Icons.storefront_outlined, 'Shop'),
                      };
                      return Card(
                        color: context.abashyaka.card,
                        child: ListTile(
                          leading: Icon(icon, color: context.abashyaka.accent),
                          title: Text(result['name'] as String),
                          subtitle: Text(
                            result['kind'] == 'shop'
                                ? kindLabel
                                : '$kindLabel · ${result['business_name']}',
                          ),
                          trailing: const Icon(Icons.chevron_right),
                          onTap: () => _open(result),
                        ),
                      );
                    },
                  ),
          ),
        ],
      ),
    );
  }
}

class _SearchProductDetails extends ConsumerStatefulWidget {
  const _SearchProductDetails({required this.item});
  final Map<String, dynamic> item;

  @override
  ConsumerState<_SearchProductDetails> createState() =>
      _SearchProductDetailsState();
}

class _SearchProductDetailsState extends ConsumerState<_SearchProductDetails> {
  late final _raw = widget.item['product'] as Map<String, dynamic>;
  late final _listing = Product.fromJson(_raw);
  late final _packs = (_raw['packs'] as List<dynamic>? ?? const [])
      .cast<Map<String, dynamic>>();
  late Product _selected = _listing;
  bool _busy = false;

  bool get _canAdd =>
      widget.item['ordering_enabled'] == true &&
      _selected.price != null &&
      _selected.stockStatus != 'out_of_stock' &&
      (_selected.inventoryMode != 'finite' ||
          (_selected.availableQuantity ?? 0) > 0) &&
      (_raw['has_packs'] != true || _selected.id != _listing.id);

  Future<void> _add(String userId) async {
    if (_busy || !_canAdd) return;
    final product = _selected;
    final seller = widget.item['business_name'] as String;
    final notifier = ref.read(cartProvider.notifier);
    setState(() => _busy = true);
    try {
      await notifier.loadForUser(userId);
      if (!mounted || ref.read(currentUserProvider)?.id != userId) return;
      final cart = ref.read(cartProvider);
      final replace = cart.hasLines && cart.businessId != product.businessId;
      if (replace) {
        final confirmed = await showDialog<bool>(
          context: context,
          builder: (context) => AlertDialog(
            title: const Text('Switch shops?'),
            content: Text(
              'Replace items from ${cart.businessName ?? 'the current shop'} with this item from $seller?',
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
        if (!mounted ||
            confirmed != true ||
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
        businessName: seller,
        product: product,
        replaceExisting: replace,
      );
      if (!mounted) return;
      if (!added) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text('This item is unavailable at the selected quantity.'),
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _viewCart() async {
    final proceed = await Navigator.of(
      context,
    ).push<bool>(MaterialPageRoute(builder: (_) => const CustomerCartScreen()));
    if (!mounted || proceed != true) return;
    final cart = ref.read(cartProvider);
    if (!cart.hasLines || cart.businessId == null) return;
    await Navigator.of(context).push<bool>(
      MaterialPageRoute(
        builder: (_) => CheckoutReviewScreen(
          businessId: cart.businessId!,
          businessName: cart.businessName ?? 'Shop',
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final cart = ref.watch(cartProvider);
    final user = ref.watch(currentUserProvider);
    final inCart =
        user != null &&
        cart.userId == user.id &&
        cart.businessId == _listing.businessId &&
        cart.hasLines;
    final price = _selected.price;
    final description = widget.item['description'] as String?;
    final image = _listing.imageUrl;
    final currency = _selected.currency == 'INR'
        ? '₹'
        : '${_selected.currency} ';
    return Scaffold(
      backgroundColor: context.abashyaka.canvas,
      appBar: AppBar(title: const Text('Product details')),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          if (image != null && image.trim().isNotEmpty)
            SizedBox(
              height: 180,
              child: PremiumNetworkImage(
                imageUrl: apiClient.resolveMediaUrl(image),
                fit: BoxFit.contain,
                errorWidget: const Icon(Icons.shopping_bag_outlined),
              ),
            ),
          const SizedBox(height: 14),
          Text(_listing.name, style: Theme.of(context).textTheme.headlineSmall),
          Text(widget.item['business_name'] as String),
          if (description?.trim().isNotEmpty == true)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 12),
              child: Text(description!),
            ),
          if (_packs.isNotEmpty) ...[
            const SizedBox(height: 12),
            const Text('Pack size'),
            Wrap(
              spacing: 8,
              children: [
                for (final pack in _packs)
                  ChoiceChip(
                    label: Text((pack['unit_label'] ?? pack['name']) as String),
                    selected: pack['id'] == _selected.id,
                    onSelected: _busy
                        ? null
                        : (_) => setState(
                            () => _selected = Product.fromJson(pack),
                          ),
                  ),
              ],
            ),
          ],
          if (price != null)
            Text(
              '$currency${price.toStringAsFixed(2)}',
              style: Theme.of(context).textTheme.titleLarge,
            ),
          if (_packs.isEmpty && price == null) const Text('Price on request'),
          if (_selected.stockStatus == 'out_of_stock')
            const Text('Out of stock'),
          TextButton(
            onPressed: () => Navigator.of(context).push<void>(
              MaterialPageRoute(
                builder: (_) =>
                    BusinessDetailScreen(businessId: _listing.businessId),
              ),
            ),
            child: const Text('View shop'),
          ),
        ],
      ),
      bottomNavigationBar: SafeArea(
        minimum: const EdgeInsets.all(16),
        child: Row(
          children: [
            if (_canAdd)
              Expanded(
                child: FilledButton(
                  onPressed: user == null || _busy ? null : () => _add(user.id),
                  child: const Text('Add'),
                ),
              ),
            if (_canAdd && inCart) const SizedBox(width: 8),
            if (inCart)
              Expanded(
                child: OutlinedButton(
                  onPressed: _busy ? null : _viewCart,
                  child: Text('View cart (${cart.itemCount})'),
                ),
              ),
          ],
        ),
      ),
    );
  }
}
