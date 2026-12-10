import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';

/// Customer personalization preferences (Phase 8C.1).
///
/// Mirrors `GET/PATCH /customer/preferences`. Language and transactional
/// notification toggles remain on the user record (`/me`); this model carries
/// the experience-specific layer: favorite categories, personalization
/// opt-out, marketing opt-in, and quiet hours.
class CustomerPreferences {
  const CustomerPreferences({
    this.favoriteCategories = const [],
    this.personalizationOptOut = false,
    this.marketingOptIn = false,
    this.quietHours = const {},
    this.preferredLanguage = 'en',
    this.notificationPreferences = const {
      'booking_updates': true,
      'offers': true,
      'service_updates': true,
    },
  });

  final List<String> favoriteCategories;
  final bool personalizationOptOut;
  final bool marketingOptIn;
  final Map<String, dynamic> quietHours;
  final String preferredLanguage;
  final Map<String, bool> notificationPreferences;

  factory CustomerPreferences.fromJson(Map<String, dynamic> json) {
    final quietRaw = json['quiet_hours'];
    return CustomerPreferences(
      favoriteCategories:
          (json['favorite_categories'] as List<dynamic>?)
              ?.map((e) => e.toString())
              .toList() ??
          const [],
      personalizationOptOut: json['personalization_opt_out'] == true,
      marketingOptIn: json['marketing_opt_in'] == true,
      quietHours: quietRaw is Map<String, dynamic>
          ? quietRaw
          : const <String, dynamic>{},
      preferredLanguage: json['preferred_language'] as String? ?? 'en',
      notificationPreferences:
          (json['notification_preferences'] as Map<String, dynamic>?)?.map(
            (k, v) => MapEntry(k, v == true),
          ) ??
          const {
            'booking_updates': true,
            'offers': true,
            'service_updates': true,
          },
    );
  }

  CustomerPreferences copyWith({
    List<String>? favoriteCategories,
    bool? personalizationOptOut,
    bool? marketingOptIn,
    Map<String, dynamic>? quietHours,
  }) {
    return CustomerPreferences(
      favoriteCategories: favoriteCategories ?? this.favoriteCategories,
      personalizationOptOut:
          personalizationOptOut ?? this.personalizationOptOut,
      marketingOptIn: marketingOptIn ?? this.marketingOptIn,
      quietHours: quietHours ?? this.quietHours,
      preferredLanguage: preferredLanguage,
      notificationPreferences: notificationPreferences,
    );
  }

  /// Only the fields the caller changed — PATCH semantics on the server are
  /// "absent = unchanged".
  Map<String, dynamic> toPatchJson({
    List<String>? favoriteCategories,
    bool? personalizationOptOut,
    bool? marketingOptIn,
    Map<String, dynamic>? quietHours,
  }) {
    return {
      if (favoriteCategories != null) 'favorite_categories': favoriteCategories,
      if (personalizationOptOut != null)
        'personalization_opt_out': personalizationOptOut,
      if (marketingOptIn != null) 'marketing_opt_in': marketingOptIn,
      if (quietHours != null) 'quiet_hours': quietHours,
    };
  }
}

class CustomerPreferencesNotifier extends StateNotifier<CustomerPreferences> {
  CustomerPreferencesNotifier() : super(const CustomerPreferences());

  Future<void> load() async {
    try {
      final res = await apiClient.get('/customer/preferences');
      final data = (res.data as Map<String, dynamic>)['data'];
      if (data is Map<String, dynamic>) {
        state = CustomerPreferences.fromJson(data);
      }
    } catch (_) {
      // Defaults remain; personalization is best-effort on read.
    }
  }

  Future<bool> patch(Map<String, dynamic> changes) async {
    try {
      final res = await apiClient.patch('/customer/preferences', data: changes);
      final data = (res.data as Map<String, dynamic>)['data'];
      if (data is Map<String, dynamic>) {
        state = CustomerPreferences.fromJson(data);
      }
      return true;
    } catch (_) {
      return false;
    }
  }
}

final customerPreferencesProvider =
    StateNotifierProvider<CustomerPreferencesNotifier, CustomerPreferences>(
      (ref) => CustomerPreferencesNotifier(),
    );

/// Fire-and-forget engagement event emission (Phase 8C.1).
///
/// Server-validated taxonomy; failures are swallowed by design so analytics
/// never block or break UX. Healthcare entities are recorded only as neutral
/// discovery (`entity_type: doctor|consultation_location`) and are excluded
/// from advertising targeting server-side.
class EngagementRecorder {
  const EngagementRecorder._();

  static Future<void> record(
    String eventType, {
    String entityType = '',
    String entityId = '',
    String? localityId,
  }) async {
    try {
      await apiClient.post(
        '/experience/events',
        data: {
          'event_type': eventType,
          if (entityType.isNotEmpty) 'entity_type': entityType,
          if (entityId.isNotEmpty) 'entity_id': entityId,
          if (localityId != null && localityId.isNotEmpty)
            'locality_id': localityId,
        },
      );
    } catch (_) {
      // Best-effort: never surface analytics failures to the user.
    }
  }
}
