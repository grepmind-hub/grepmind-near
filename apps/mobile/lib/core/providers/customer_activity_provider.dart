import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/experience_strings.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';

/// Phase 8C.8 — customer convenience data: revalidated Buy Again / Book
/// Again lists and the unified activity timeline. All endpoints are
/// server-revalidated at read time (current price/stock/eligibility), so
/// the UI can present a fresh-confirmation sheet without trusting stale
/// historical values.

class BuyAgainItem {
  const BuyAgainItem({
    required this.productId,
    required this.name,
    required this.businessId,
    required this.businessName,
    this.price,
    this.currency = 'INR',
    this.imageUrl,
    this.availableQty,
  });

  final String productId;
  final String name;
  final double? price;
  final String currency;
  final String? imageUrl;
  final String businessId;
  final String businessName;
  final int? availableQty;

  factory BuyAgainItem.fromJson(Map<String, dynamic> json) => BuyAgainItem(
    productId: json['product_id'] as String? ?? '',
    name: json['name'] as String? ?? '',
    price: (json['price'] as num?)?.toDouble(),
    currency: json['currency'] as String? ?? 'INR',
    imageUrl: json['image_url'] as String?,
    businessId: json['business_id'] as String? ?? '',
    businessName: json['business_name'] as String? ?? '',
    availableQty: (json['available_quantity'] as num?)?.toInt(),
  );
}

class BookAgainItem {
  const BookAgainItem({
    required this.serviceId,
    required this.name,
    required this.businessId,
    required this.businessName,
    this.priceMin,
    this.priceMax,
    this.currency = 'INR',
    this.imageUrl,
  });

  final String serviceId;
  final String name;
  final String businessId;
  final String businessName;
  final double? priceMin;
  final double? priceMax;
  final String currency;
  final String? imageUrl;

  factory BookAgainItem.fromJson(Map<String, dynamic> json) => BookAgainItem(
    serviceId: json['service_id'] as String? ?? '',
    name: json['name'] as String? ?? '',
    businessId: json['business_id'] as String? ?? '',
    businessName: json['business_name'] as String? ?? '',
    priceMin: (json['price_min'] as num?)?.toDouble(),
    priceMax: (json['price_max'] as num?)?.toDouble(),
    currency: json['currency'] as String? ?? 'INR',
    imageUrl: json['image_url'] as String?,
  );

  String? get priceLabel {
    if (priceMin == null) return null;
    final min = '₹${priceMin!.toStringAsFixed(0)}';
    if (priceMax != null && priceMax != priceMin) {
      return '$min–₹${priceMax!.toStringAsFixed(0)}';
    }
    return min;
  }
}

class ActivityItem {
  const ActivityItem({
    required this.kind,
    required this.id,
    required this.title,
    required this.status,
    required this.occurredAt,
    this.reference = '',
    this.subtitle = '',
    this.businessName = '',
    this.amount,
    this.hasInvoice = false,
  });

  final String kind; // order | service | appointment
  final String id;
  final String reference;
  final String title;
  final String subtitle;
  final String businessName;
  final String status;
  final double? amount;
  final DateTime occurredAt;
  final bool hasInvoice;

  factory ActivityItem.fromJson(Map<String, dynamic> json) => ActivityItem(
    kind: json['kind'] as String? ?? '',
    id: json['id'] as String? ?? '',
    reference: json['reference_code'] as String? ?? '',
    title: json['title'] as String? ?? '',
    subtitle: json['subtitle'] as String? ?? '',
    businessName: json['business_name'] as String? ?? '',
    status: json['status'] as String? ?? '',
    amount: (json['amount'] as num?)?.toDouble(),
    occurredAt:
        DateTime.tryParse(json['occurred_at'] as String? ?? '') ??
        DateTime.fromMillisecondsSinceEpoch(0),
    hasInvoice: json['has_invoice'] == true,
  );
}

class CustomerActivityState {
  const CustomerActivityState({
    this.buyAgain = const [],
    this.bookAgain = const [],
    this.timeline = const [],
    this.isLoading = false,
    this.error,
  });

  final List<BuyAgainItem> buyAgain;
  final List<BookAgainItem> bookAgain;
  final List<ActivityItem> timeline;
  final bool isLoading;
  final String? error;

  bool get isEmptyAll =>
      buyAgain.isEmpty && bookAgain.isEmpty && timeline.isEmpty;

  CustomerActivityState copyWith({bool? isLoading, String? error}) {
    return CustomerActivityState(
      buyAgain: buyAgain,
      bookAgain: bookAgain,
      timeline: timeline,
      isLoading: isLoading ?? this.isLoading,
      error: error,
    );
  }
}

class CustomerActivityNotifier extends StateNotifier<CustomerActivityState> {
  CustomerActivityNotifier() : super(const CustomerActivityState());

  Future<void> load() async {
    state = state.copyWith(isLoading: true);
    try {
      final results = await Future.wait([
        apiClient.get('/customer/buy-again'),
        apiClient.get('/customer/book-again'),
        apiClient.get('/customer/activity', queryParameters: {'limit': 50}),
      ]);
      if (!mounted) return;
      List<T> rows<T>(int index, T Function(Map<String, dynamic>) parse) {
        final data = results[index].data as Map<String, dynamic>;
        return (data['data'] as List<dynamic>?)
                ?.whereType<Map<String, dynamic>>()
                .map(parse)
                .toList(growable: false) ??
            <T>[];
      }

      state = CustomerActivityState(
        buyAgain: rows(0, BuyAgainItem.fromJson),
        bookAgain: rows(1, BookAgainItem.fromJson),
        timeline: rows(2, ActivityItem.fromJson),
      );
    } catch (e) {
      if (!mounted) return;
      state = state.copyWith(isLoading: false, error: e.toString());
    }
  }
}

final customerActivityProvider =
    StateNotifierProvider<CustomerActivityNotifier, CustomerActivityState>(
      (ref) => CustomerActivityNotifier(),
    );

/// Phase 8C.10 user-requested price-drop watches.
class PriceAlertsNotifier extends StateNotifier<Set<String>> {
  PriceAlertsNotifier() : super(const {});

  Future<void> load() async {
    try {
      final res = await apiClient.get('/customer/price-alerts');
      final data = res.data as Map<String, dynamic>;
      final rows =
          (data['data'] as List<dynamic>?)
              ?.whereType<Map<String, dynamic>>()
              .toList(growable: false) ??
          const [];
      if (!mounted) return;
      state = {
        for (final row in rows)
          if (row['product_id'] is String) row['product_id'] as String,
      };
    } catch (_) {
      // Best-effort: toggle button reflects server truth on next load.
    }
  }

  Future<bool?> toggle(String productId) async {
    final active = state.contains(productId);
    try {
      if (active) {
        await apiClient.delete('/customer/price-alerts/$productId');
        state = {...state}..remove(productId);
        return false;
      }
      await apiClient.post(
        '/customer/price-alerts',
        data: {'product_id': productId},
      );
      state = {...state, productId};
      return true;
    } catch (_) {
      return null;
    }
  }
}

final priceAlertsProvider =
    StateNotifierProvider<PriceAlertsNotifier, Set<String>>(
      (ref) => PriceAlertsNotifier(),
    );

/// Bell toggle for price-drop alerts on [entityId] products.
class PriceAlertToggleButton extends ConsumerWidget {
  const PriceAlertToggleButton({super.key, required this.productId});

  final String productId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final palette = context.abashyaka;
    final locale = resolveExperienceLocale(ref);
    final active = ref.watch(
      priceAlertsProvider.select((ids) => ids.contains(productId)),
    );
    return IconButton(
      tooltip: ExperienceStrings.t(
        locale,
        active ? 'price_alert_on' : 'notify_price_drop',
      ),
      icon: Icon(
        active
            ? Icons.notifications_active_rounded
            : Icons.notifications_none_rounded,
        color: active ? palette.accent : palette.textPrimary,
      ),
      onPressed: () async {
        if (ref.read(authProvider).user == null) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: Text(ExperienceStrings.t(locale, 'sign_in_price_alert')),
            ),
          );
          return;
        }
        final result = await ref
            .read(priceAlertsProvider.notifier)
            .toggle(productId);
        if (!context.mounted) return;
        if (result == null) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: Text(ExperienceStrings.t(locale, 'price_alert_failed')),
            ),
          );
        }
      },
    );
  }
}
