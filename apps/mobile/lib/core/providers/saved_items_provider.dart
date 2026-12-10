import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/experience_strings.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/home_feed_provider.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';

/// Phase 8C.7 — typed saved items (products/services/doctors), followed
/// businesses, and recently-viewed history for the signed-in customer.
///
/// Businesses keep flowing through the legacy favorites provider (the
/// server dual-writes both stores), so this notifier owns everything else.
/// All state is strictly scoped to the authenticated user: call [load]
/// after login/account switch and never reuse across accounts.
class SavedExperienceState {
  const SavedExperienceState({
    this.products = const [],
    this.services = const [],
    this.doctors = const [],
    this.follows = const [],
    this.recentlyViewed = const [],
    this.isLoading = false,
    this.error,
  });

  final List<HomeCatalogItem> products;
  final List<HomeCatalogItem> services;
  final List<HomeCatalogItem> doctors;
  final List<HomeCatalogItem> follows;
  final List<HomeCatalogItem> recentlyViewed;
  final bool isLoading;
  final String? error;

  bool isSaved(String entityType, String entityId) {
    final list = switch (entityType) {
      'product' => products,
      'service' => services,
      'doctor' => doctors,
      _ => const <HomeCatalogItem>[],
    };
    return list.any((item) => item.id == entityId);
  }

  bool isFollowing(String businessId) => follows.any(
    (item) => item.businessId == businessId || item.id == businessId,
  );

  SavedExperienceState copyWith({
    List<HomeCatalogItem>? products,
    List<HomeCatalogItem>? services,
    List<HomeCatalogItem>? doctors,
    List<HomeCatalogItem>? follows,
    List<HomeCatalogItem>? recentlyViewed,
    bool? isLoading,
    String? error,
  }) {
    return SavedExperienceState(
      products: products ?? this.products,
      services: services ?? this.services,
      doctors: doctors ?? this.doctors,
      follows: follows ?? this.follows,
      recentlyViewed: recentlyViewed ?? this.recentlyViewed,
      isLoading: isLoading ?? this.isLoading,
      error: error,
    );
  }
}

class SavedExperienceNotifier extends StateNotifier<SavedExperienceState> {
  SavedExperienceNotifier() : super(const SavedExperienceState());

  List<HomeCatalogItem> _items(Map<String, dynamic> data, String key) =>
      (data[key] as List<dynamic>?)
          ?.whereType<Map<String, dynamic>>()
          .map(HomeCatalogItem.fromJson)
          .toList(growable: false) ??
      const [];

  Future<void> load({bool silent = false}) async {
    if (!silent) state = state.copyWith(isLoading: true);
    try {
      final results = await Future.wait([
        apiClient.get('/customer/saved'),
        apiClient.get('/customer/follows'),
        apiClient.get('/experience/recently-viewed'),
      ]);
      if (!mounted) return;
      final savedData =
          (results[0].data as Map<String, dynamic>)['data']
              as Map<String, dynamic>? ??
          const {};
      final followsData = results[1].data as Map<String, dynamic>;
      final viewedData = results[2].data as Map<String, dynamic>;
      state = SavedExperienceState(
        products: _items(savedData, 'products'),
        services: _items(savedData, 'services'),
        doctors: _items(savedData, 'doctors'),
        follows:
            (followsData['data'] as List<dynamic>?)
                ?.whereType<Map<String, dynamic>>()
                .map(HomeCatalogItem.fromJson)
                .toList(growable: false) ??
            const [],
        recentlyViewed:
            (viewedData['data'] as List<dynamic>?)
                ?.whereType<Map<String, dynamic>>()
                .map(HomeCatalogItem.fromJson)
                .toList(growable: false) ??
            const [],
      );
    } catch (e) {
      if (!mounted) return;
      state = state.copyWith(isLoading: false, error: e.toString());
    }
  }

  /// Toggles a typed save. Returns the new saved state, or null on failure.
  /// Server emits the engagement event; silent reload resyncs group lists.
  Future<bool?> toggleSave(String entityType, String entityId) async {
    try {
      if (state.isSaved(entityType, entityId)) {
        await apiClient.delete('/customer/saved/$entityType/$entityId');
        await load(silent: true);
        return false;
      }
      await apiClient.post(
        '/customer/saved',
        data: {'entity_type': entityType, 'entity_id': entityId},
      );
      await load(silent: true);
      return true;
    } catch (_) {
      return null;
    }
  }

  /// Toggles following a business. Returns the new follow state or null.
  Future<bool?> toggleFollow(String businessId) async {
    try {
      final res = await apiClient.post('/customer/follows/$businessId');
      final data = res.data as Map<String, dynamic>;
      final following =
          (data['data'] as Map<String, dynamic>)['following'] as bool;
      await load(silent: true);
      return following;
    } catch (_) {
      return null;
    }
  }

  Future<bool> removeRecentlyViewed(String entityType, String entityId) async {
    try {
      await apiClient.delete(
        '/experience/recently-viewed/$entityType/$entityId',
      );
      if (!mounted) return true;
      state = state.copyWith(
        recentlyViewed: state.recentlyViewed
            .where((item) => !(item.type == entityType && item.id == entityId))
            .toList(growable: false),
      );
      return true;
    } catch (_) {
      return false;
    }
  }

  Future<bool> clearRecentlyViewed() async {
    try {
      await apiClient.delete('/experience/recently-viewed');
      if (!mounted) return true;
      state = state.copyWith(recentlyViewed: const []);
      return true;
    } catch (_) {
      return false;
    }
  }
}

final savedExperienceProvider =
    StateNotifierProvider<SavedExperienceNotifier, SavedExperienceState>(
      (ref) => SavedExperienceNotifier(),
    );

/// Bookmark toggle for typed saved items (product/service/doctor). Reflects
/// server truth from [savedExperienceProvider]; requires sign-in.
class SavedToggleButton extends ConsumerWidget {
  const SavedToggleButton({
    super.key,
    required this.entityType,
    required this.entityId,
    this.iconColor,
    this.savedColor,
    this.size = 22,
  });

  final String entityType;
  final String entityId;

  /// Optional fixed icon color for legacy fixed-light screens.
  final Color? iconColor;

  /// Optional saved-state color override (defaults to palette accent).
  final Color? savedColor;
  final double size;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final palette = context.abashyaka;
    final saved = ref.watch(
      savedExperienceProvider.select(
        (state) => state.isSaved(entityType, entityId),
      ),
    );
    final locale = resolveExperienceLocale(ref);
    final color = iconColor ?? palette.textPrimary;
    return IconButton(
      tooltip: ExperienceStrings.t(
        locale,
        saved ? 'remove_from_saved' : 'save_item',
      ),
      icon: Icon(
        saved ? Icons.bookmark_rounded : Icons.bookmark_border_rounded,
        size: size,
        color: saved ? (savedColor ?? palette.accent) : color,
      ),
      onPressed: () async {
        final user = ref.read(authProvider).user;
        if (user == null) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: Text(ExperienceStrings.t(locale, 'sign_in_to_save')),
            ),
          );
          return;
        }
        final result = await ref
            .read(savedExperienceProvider.notifier)
            .toggleSave(entityType, entityId);
        if (!context.mounted) return;
        if (result == null) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: Text(
                ExperienceStrings.t(locale, 'could_not_update_saved'),
              ),
            ),
          );
        }
      },
    );
  }
}
