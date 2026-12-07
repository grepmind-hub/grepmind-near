import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/healthcare_strings.dart';
import 'package:grepmind_mobile/core/models/healthcare_models.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/screens/doctor_profile_screen.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_colors.dart';

class VisitingDoctorsSection extends ConsumerStatefulWidget {
  final String businessId;
  final String categorySlug;

  const VisitingDoctorsSection({
    super.key,
    required this.businessId,
    required this.categorySlug,
  });

  static bool supportsHealthcare(String slug) {
    final s = slug.toLowerCase().trim();
    return const {
      'medicines',
      'medical',
      'pharmacy',
      'doctors',
      'doctor',
      'clinic',
      'hospital',
    }.contains(s);
  }

  @override
  ConsumerState<VisitingDoctorsSection> createState() =>
      _VisitingDoctorsSectionState();
}

class _VisitingDoctorsSectionState
    extends ConsumerState<VisitingDoctorsSection> {
  bool _loading = true;
  List<VisitingDoctorItem> _doctors = const [];

  @override
  void initState() {
    super.initState();
    if (VisitingDoctorsSection.supportsHealthcare(widget.categorySlug)) {
      _load();
    } else {
      _loading = false;
    }
  }

  Future<void> _load() async {
    try {
      final res = await apiClient.get(
        '/businesses/${widget.businessId}/visiting-doctors',
      );
      final rows = ((res.data as Map<String, dynamic>)['data'] as List<dynamic>? ??
              const [])
          .map((e) => VisitingDoctorItem.fromJson(e as Map<String, dynamic>))
          .toList();
      if (!mounted) return;
      setState(() {
        _doctors = rows;
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (!VisitingDoctorsSection.supportsHealthcare(widget.categorySlug)) {
      return const SizedBox.shrink();
    }
    if (_loading || _doctors.isEmpty) {
      return const SizedBox.shrink();
    }
    final locale = ref.watch(healthcareLocaleProvider);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          HealthcareStrings.t(locale, 'doctors_available_here'),
          style: const TextStyle(
            fontSize: 16,
            fontWeight: FontWeight.w800,
            color: Color(0xFF102A33),
          ),
        ),
        const SizedBox(height: 10),
        ..._doctors.map((doc) {
          final firstSched =
              doc.schedules.isNotEmpty ? doc.schedules.first : null;
          return Container(
            margin: const EdgeInsets.only(bottom: 12),
            padding: const EdgeInsets.all(16),
            decoration: BoxDecoration(
              color: AbashyakaColors.pureWhite,
              borderRadius: BorderRadius.circular(16),
              border: Border.all(color: const Color(0xFFDCE8E8)),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  doc.fullName,
                  style: const TextStyle(
                    fontSize: 15.5,
                    fontWeight: FontWeight.w700,
                    color: Color(0xFF102A33),
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  doc.specializationNameEn,
                  style: const TextStyle(
                    fontSize: 13.5,
                    color: Color(0xFF607680),
                  ),
                ),
                if (firstSched != null) ...[
                  const SizedBox(height: 4),
                  Text(
                    '${firstSched.displayDays} · ${firstSched.displayTimeRange}',
                    style: const TextStyle(
                      fontSize: 13.5,
                      fontWeight: FontWeight.w600,
                      color: AbashyakaColors.metallicTeal,
                    ),
                  ),
                ],
                const Divider(height: 20),
                InkWell(
                  onTap: () {
                    Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) =>
                            DoctorProfileScreen(doctorId: doc.doctorId),
                      ),
                    );
                  },
                  child: Text(
                    HealthcareStrings.t(locale, 'request_appointment'),
                    style: const TextStyle(
                      fontSize: 14,
                      fontWeight: FontWeight.w700,
                      color: AbashyakaColors.metallicTeal,
                    ),
                  ),
                ),
              ],
            ),
          );
        }),
        const SizedBox(height: 16),
      ],
    );
  }
}
