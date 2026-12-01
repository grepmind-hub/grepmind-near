import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';

typedef LocalListingArea = ({String city, String locality});

/// Public, approved business discovery for Home and the directory.
final localListingsProvider = FutureProvider.autoDispose
    .family<List<Business>, LocalListingArea>((ref, area) async {
      if (area.city.isEmpty) return [];
      final response = await apiClient.get(
        '/businesses',
        queryParameters: {
          'city': area.city,
          'locality': area.locality,
          'limit': 50,
        },
      );
      final data =
          (response.data as Map<String, dynamic>)['data'] as List? ?? [];
      final locality = area.locality.trim().toLowerCase();
      return data
          .cast<Map<String, dynamic>>()
          .map(Business.fromJson)
          .where(
            (business) =>
                locality.isEmpty ||
                business.locality?.trim().toLowerCase() == locality,
          )
          .toList(growable: false);
    });
