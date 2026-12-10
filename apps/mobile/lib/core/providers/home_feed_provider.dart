import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';

class HomeFeed {
  const HomeFeed({
    this.offers = const [],
    this.openNow = const [],
    this.services = const [],
    this.newArrivals = const [],
    this.recommended = const [],
    this.trending = const [],
    this.buyAgain = const [],
    this.bookAgain = const [],
    this.recentlyViewed = const [],
    this.sponsored = const [],
  });

  final List<HomeOffer> offers;
  final List<Business> openNow;
  final List<Business> services;
  final List<HomeCatalogItem> newArrivals;
  final List<HomeCatalogItem> recommended;
  final List<HomeCatalogItem> trending;
  final List<HomeCatalogItem> buyAgain;
  final List<HomeCatalogItem> bookAgain;
  final List<HomeCatalogItem> recentlyViewed;
  final List<HomeCatalogItem> sponsored;
}

class HomeCatalogItem {
  const HomeCatalogItem({
    required this.id,
    required this.type,
    required this.businessId,
    required this.businessName,
    required this.city,
    required this.categoryName,
    required this.name,
    required this.currency,
    required this.publishedAt,
    this.locality,
    this.description,
    this.price,
    this.priceMax,
    this.imageUrl,
    this.sponsored = false,
  });

  final String id;
  final String type;
  final String businessId;
  final String businessName;
  final String city;
  final String categoryName;
  final String name;
  final String currency;
  final DateTime publishedAt;
  final String? locality;
  final String? description;
  final double? price;
  final double? priceMax;
  final String? imageUrl;
  final bool sponsored;

  factory HomeCatalogItem.fromJson(Map<String, dynamic> json) =>
      HomeCatalogItem(
        id: json['id'] as String? ?? '',
        type: (json['item_type'] ?? json['type'] ?? '') as String,
        businessId: json['business_id'] as String? ?? '',
        businessName: json['business_name'] as String? ?? '',
        city: (json['business_city'] ?? json['city'] ?? '') as String,
        categoryName: json['category_name'] as String? ?? '',
        name: (json['name'] ?? json['full_name'] ?? '') as String,
        currency: json['currency'] as String? ?? 'INR',
        publishedAt:
            DateTime.tryParse(json['published_at'] as String? ?? '') ??
            DateTime.fromMillisecondsSinceEpoch(0),
        locality: json['business_locality'] as String?,
        description: json['description'] as String?,
        price: (json['price'] as num?)?.toDouble(),
        priceMax: (json['price_max'] as num?)?.toDouble(),
        imageUrl: json['image_url'] as String?,
        sponsored: json['sponsored'] == true,
      );
}

class HomeOffer {
  const HomeOffer({
    required this.id,
    required this.businessId,
    required this.title,
    required this.businessName,
    required this.city,
    this.locality,
    this.description,
    this.imageUrl,
    this.businessPhotoUrl,
    this.discountPercent,
    this.endsAt,
  });

  final String id;
  final String businessId;
  final String title;
  final String businessName;
  final String city;
  final String? locality;
  final String? description;
  final String? imageUrl;
  final String? businessPhotoUrl;
  final int? discountPercent;
  final DateTime? endsAt;

  factory HomeOffer.fromJson(Map<String, dynamic> json) => HomeOffer(
    id: json['id'] as String,
    businessId: json['business_id'] as String,
    title: json['title'] as String,
    businessName: json['business_name'] as String,
    city: json['business_city'] as String,
    locality: json['business_locality'] as String?,
    description: json['description'] as String?,
    imageUrl: json['image_url'] as String?,
    businessPhotoUrl: json['business_photo_url'] as String?,
    discountPercent: json['discount_percent'] as int?,
    endsAt: DateTime.tryParse(json['ends_at'] as String? ?? ''),
  );
}

/// Isolated city feed so Home and Explore cannot overwrite each other's query state.
final homeFeedProvider = FutureProvider.family<HomeFeed, String>((
  ref,
  city,
) async {
  if (city.isEmpty) return const HomeFeed();
  final locality = ref.watch(
    appLocationProvider.select((value) => value.localityName),
  );
  final responses = await Future.wait([
    apiClient.get(
      '/offers',
      queryParameters: {'city': city, 'locality': locality, 'limit': 8},
    ),
    apiClient.get(
      '/catalog/new-arrivals',
      queryParameters: {
        'city': city,
        'locality': locality,
        'type': 'all',
        'limit': 8,
      },
    ),
    apiClient.get(
      '/businesses',
      queryParameters: {
        'city': city,
        'locality': locality,
        'open_now': true,
        'sort': 'recent',
        'limit': 6,
      },
    ),
    apiClient.get(
      '/businesses',
      queryParameters: {
        'city': city,
        'locality': locality,
        'available_now': true,
        'sort': 'recent',
        'limit': 6,
      },
    ),
    // Phase 8C.4 personalized sections (best-effort: failures degrade to
    // empty rails, never breaking the core feed).
    () async {
      try {
        return await apiClient.get(
          '/experience/home',
          queryParameters: {'city': city, 'locality': locality},
        );
      } catch (_) {
        return Response(
          requestOptions: RequestOptions(path: '/experience/home'),
          data: {'data': <String, dynamic>{}},
        );
      }
    }(),
  ]);
  List<dynamic> rows(int index) =>
      (responses[index].data as Map<String, dynamic>)['data']
          as List<dynamic>? ??
      const [];
  List<Business> businesses(int index) =>
      rows(index)
          .map((item) => Business.fromJson(item as Map<String, dynamic>))
          .toList(growable: false);
  List<HomeCatalogItem> catalogItems(Map<String, dynamic> data, String key) =>
      (data[key] as List<dynamic>?)
          ?.whereType<Map<String, dynamic>>()
          .map(HomeCatalogItem.fromJson)
          .toList(growable: false) ??
      const [];
  final experienceData =
      (responses[4].data as Map<String, dynamic>)['data']
          as Map<String, dynamic>? ??
      const <String, dynamic>{};
  return HomeFeed(
    offers: rows(0)
        .map((item) => HomeOffer.fromJson(item as Map<String, dynamic>))
        .toList(growable: false),
    newArrivals: rows(1)
        .map((item) => HomeCatalogItem.fromJson(item as Map<String, dynamic>))
        .toList(growable: false),
    openNow: businesses(2),
    services: businesses(3),
    recommended: catalogItems(experienceData, 'recommended'),
    trending: catalogItems(experienceData, 'trending'),
    buyAgain: catalogItems(experienceData, 'buy_again'),
    bookAgain: catalogItems(experienceData, 'book_again'),
    recentlyViewed: catalogItems(experienceData, 'recently_viewed'),
    sponsored: catalogItems(experienceData, 'sponsored'),
  );
});

final recentlyAddedBusinessesProvider =
    FutureProvider.family<List<Business>, String>((ref, city) async {
      if (city.isEmpty) return const [];
      final response = await apiClient.get(
        '/businesses',
        queryParameters: {'city': city, 'sort': 'recent', 'limit': 6},
      );
      final data = response.data as Map<String, dynamic>;
      return (data['data'] as List<dynamic>? ?? const [])
          .map((item) => Business.fromJson(item as Map<String, dynamic>))
          .toList(growable: false);
    });

/// Phase 8C.6 Explore feed: aggregate (non-personalized) discovery sections
/// — trending engagement, recently added businesses, live offers, and
/// admin-curated collections. Kept separate from [HomeFeed] so Explore and
/// Home query state never overwrite each other.
class ExploreFeed {
  const ExploreFeed({
    this.trending = const [],
    this.newBusinesses = const [],
    this.offers = const [],
    this.collections = const [],
  });

  final List<HomeCatalogItem> trending;
  final List<HomeCatalogItem> newBusinesses;
  final List<HomeOffer> offers;
  final List<ExploreCollection> collections;
}

class ExploreCollection {
  const ExploreCollection({
    required this.id,
    required this.title,
    required this.subtitle,
    required this.categorySlug,
    required this.itemCount,
    this.imageUrl,
    this.items = const [],
  });

  final String id;
  final String title;
  final String subtitle;
  final String categorySlug;
  final int itemCount;
  final String? imageUrl;
  final List<HomeCatalogItem> items;

  factory ExploreCollection.fromJson(Map<String, dynamic> json) =>
      ExploreCollection(
        id: json['id'] as String? ?? '',
        title: json['title'] as String? ?? '',
        subtitle: json['subtitle'] as String? ?? '',
        categorySlug: json['category_slug'] as String? ?? '',
        itemCount: (json['item_count'] as num?)?.toInt() ?? 0,
        imageUrl: json['image_url'] as String?,
        items:
            (json['items'] as List<dynamic>?)
                ?.whereType<Map<String, dynamic>>()
                .map(HomeCatalogItem.fromJson)
                .toList(growable: false) ??
            const [],
      );
}

final exploreFeedProvider = FutureProvider.family<ExploreFeed, String>((
  ref,
  city,
) async {
  if (city.isEmpty) return const ExploreFeed();
  final locality = ref.watch(
    appLocationProvider.select((value) => value.localityName),
  );
  final response = await apiClient.get(
    '/experience/explore',
    queryParameters: {'city': city, 'locality': locality},
  );
  final data = response.data as Map<String, dynamic>;
  final feed = data['data'] as Map<String, dynamic>? ?? const {};
  List<HomeCatalogItem> catalog(String key) =>
      (feed[key] as List<dynamic>?)
          ?.whereType<Map<String, dynamic>>()
          .map(HomeCatalogItem.fromJson)
          .toList(growable: false) ??
      const [];
  final parsedCollections =
      (feed['collections'] as List<dynamic>?)
          ?.whereType<Map<String, dynamic>>()
          .map(ExploreCollection.fromJson)
          .toList(growable: false) ??
      const [];
  final parsedNew = catalog('new_businesses');
  final parsedOffers =
      (feed['offers'] as List<dynamic>?)
          ?.whereType<Map<String, dynamic>>()
          .map(HomeOffer.fromJson)
          .toList(growable: false) ??
      const [];
  return ExploreFeed(
    trending: catalog('trending'),
    newBusinesses: parsedNew,
    offers: parsedOffers,
    collections: parsedCollections,
  );
});
