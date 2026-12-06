import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../network/api_client.dart';

class PublicBusinessProfile {
  PublicBusinessProfile.fromJson(Map<String, dynamic> json)
    : version = json['version'] as String,
      legalName = json['legal_name'] as String,
      tradeName = json['trade_name'] as String,
      registeredAddress = json['registered_address'] as String,
      synthetic = json['synthetic'] == true,
      details = Map.unmodifiable({
        for (final key in publicFields)
          if (json['public_details'] case final Map details)
            if (details[key] case final String value) key: value,
      }),
      registrations = List.unmodifiable([
        if (json['registrations'] case final List registrations)
          for (final item in registrations)
            if (item case {
              'type': final String type,
              'number': final String number,
            })
              if (registrationLabels.containsKey(type))
                (type: type, number: number),
      ]);

  final String version;
  final String legalName;
  final String tradeName;
  final String registeredAddress;
  final bool synthetic;
  final Map<String, String> details;
  final List<({String type, String number})> registrations;

  static const publicFields = [
    'brand_name',
    'corporate_address',
    'website',
    'support_phone',
    'support_email',
    'grievance_phone',
    'grievance_email',
    'terms_url',
    'privacy_url',
    'refund_policy_url',
  ];
  static const registrationLabels = {
    'gst_regular': 'GST registration',
    'gst_tcs': 'GST TCS registration',
    'fssai_central': 'FSSAI central licence',
  };
}

final businessProfileLoaderProvider =
    Provider<Future<PublicBusinessProfile?> Function()>((ref) {
      return () async {
        try {
          final response = await apiClient.get<Map<String, dynamic>>(
            '/platform/business-profile',
            options: Options(
              extra: const {'skipAuthHeader': true, 'skipAuthRefresh': true},
            ),
          );
          return PublicBusinessProfile.fromJson(
            response.data!['data'] as Map<String, dynamic>,
          );
        } on DioException catch (error) {
          if (error.response?.statusCode == 404) return null;
          rethrow;
        }
      };
    });

final businessProfileProvider =
    FutureProvider.autoDispose<PublicBusinessProfile?>(
      (ref) => ref.watch(businessProfileLoaderProvider)(),
    );
