import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/customer_preferences.dart';
import 'package:grepmind_mobile/core/l10n/healthcare_strings.dart';
import 'package:grepmind_mobile/core/models/healthcare_models.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/saved_items_provider.dart';
import 'package:grepmind_mobile/core/screens/doctor_booking_screen.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_colors.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_palette.dart';

class DoctorProfileScreen extends ConsumerStatefulWidget {
  final String doctorId;

  const DoctorProfileScreen({super.key, required this.doctorId});

  @override
  ConsumerState<DoctorProfileScreen> createState() =>
      _DoctorProfileScreenState();
}

class _DoctorProfileScreenState extends ConsumerState<DoctorProfileScreen> {
  bool _loading = true;
  String? _error;
  DoctorProfileDetail? _profile;

  @override
  void initState() {
    super.initState();
    _load();
    // Phase 8C.7: neutral discovery view for recently-viewed history.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (ref.read(authProvider).user != null) {
        EngagementRecorder.record(
          'listing_viewed',
          entityType: 'doctor',
          entityId: widget.doctorId,
        );
      }
    });
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final res = await apiClient.get('/healthcare/doctors/${widget.doctorId}');
      final data =
          (res.data as Map<String, dynamic>)['data'] as Map<String, dynamic>;
      if (!mounted) return;
      setState(() {
        _profile = DoctorProfileDetail.fromJson(data);
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _error = 'Unable to load doctor profile.';
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    final locale = ref.watch(healthcareLocaleProvider);
    final profile = _profile;

    return Scaffold(
      backgroundColor: palette.canvas,
      body: _loading
          ? const Center(
              child: CircularProgressIndicator(
                color: AbashyakaColors.signatureTeal,
              ),
            )
          : _error != null || profile == null
          ? Center(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(
                    _error ?? 'Profile unavailable',
                    style: TextStyle(color: palette.textPrimary),
                  ),
                  const SizedBox(height: 12),
                  ElevatedButton(onPressed: _load, child: const Text('Retry')),
                ],
              ),
            )
          : CustomScrollView(
              slivers: [
                SliverToBoxAdapter(
                  child: Container(
                    decoration: const BoxDecoration(
                      gradient: LinearGradient(
                        begin: Alignment.topLeft,
                        end: Alignment.bottomRight,
                        colors: [
                          AbashyakaColors.darkOceanTeal,
                          AbashyakaColors.signatureTeal,
                        ],
                      ),
                      borderRadius: BorderRadius.vertical(
                        bottom: Radius.circular(24),
                      ),
                    ),
                    padding: EdgeInsets.only(
                      top: MediaQuery.of(context).padding.top + 12,
                      left: 16,
                      right: 16,
                      bottom: 24,
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            IconButton(
                              onPressed: () => Navigator.of(context).pop(),
                              icon: const Icon(
                                Icons.arrow_back,
                                color: AbashyakaColors.pureWhite,
                              ),
                            ),
                            Expanded(
                              child: Text(
                                HealthcareStrings.t(locale, 'doctor_profile'),
                                style: const TextStyle(
                                  color: AbashyakaColors.pureWhite,
                                  fontSize: 18,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                            ),
                            // Phase 8C.7 typed doctor save on the
                            // fixed teal header (white icon pair).
                            SavedToggleButton(
                              entityType: 'doctor',
                              entityId: widget.doctorId,
                              iconColor: AbashyakaColors.pureWhite,
                              savedColor: AbashyakaColors.pureWhite,
                            ),
                          ],
                        ),
                        const SizedBox(height: 12),
                        Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Container(
                              width: 82,
                              height: 92,
                              decoration: BoxDecoration(
                                color: AbashyakaColors.pearlWhite,
                                borderRadius: BorderRadius.circular(14),
                                image: profile.profilePhotoUrl.isNotEmpty
                                    ? DecorationImage(
                                        image: NetworkImage(
                                          profile.profilePhotoUrl,
                                        ),
                                        fit: BoxFit.cover,
                                      )
                                    : null,
                              ),
                              child: profile.profilePhotoUrl.isEmpty
                                  ? const Icon(
                                      Icons.person_outline,
                                      size: 40,
                                      color: AbashyakaColors.signatureTeal,
                                    )
                                  : null,
                            ),
                            const SizedBox(width: 14),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                    profile.fullName,
                                    style: const TextStyle(
                                      color: AbashyakaColors.pureWhite,
                                      fontSize: 19,
                                      fontWeight: FontWeight.w700,
                                    ),
                                  ),
                                  const SizedBox(height: 4),
                                  Text(
                                    profile.qualifications,
                                    style: const TextStyle(
                                      color: Color(0xFFB8EFEB),
                                      fontSize: 13.5,
                                      fontWeight: FontWeight.w500,
                                    ),
                                  ),
                                  const SizedBox(height: 2),
                                  Text(
                                    locale == 'or' &&
                                            profile
                                                .specializationNameOr
                                                .isNotEmpty
                                        ? profile.specializationNameOr
                                        : profile.specializationNameEn,
                                    style: const TextStyle(
                                      color: AbashyakaColors.pureWhite,
                                      fontSize: 13.5,
                                      fontWeight: FontWeight.w600,
                                    ),
                                  ),
                                  const SizedBox(height: 6),
                                  Row(
                                    children: [
                                      const Icon(
                                        Icons.check_circle_outline,
                                        size: 16,
                                        color: Color(0xFF55D6CD),
                                      ),
                                      const SizedBox(width: 5),
                                      Text(
                                        HealthcareStrings.t(
                                          locale,
                                          'verified_doctor',
                                        ),
                                        style: const TextStyle(
                                          color: Color(0xFFEAF7F7),
                                          fontSize: 12.5,
                                        ),
                                      ),
                                    ],
                                  ),
                                  if (profile.languagesSpoken.isNotEmpty)
                                    Padding(
                                      padding: const EdgeInsets.only(top: 4),
                                      child: Text(
                                        profile.languagesSpoken.join(' · '),
                                        style: const TextStyle(
                                          color: Color(0xFFB8EFEB),
                                          fontSize: 12,
                                        ),
                                      ),
                                    ),
                                ],
                              ),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ),
                SliverPadding(
                  padding: const EdgeInsets.fromLTRB(16, 20, 16, 28),
                  sliver: SliverList(
                    delegate: SliverChildListDelegate([
                      Text(
                        HealthcareStrings.t(locale, 'consultation_locations'),
                        style: TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.w700,
                          color: context.abashyaka.textPrimary,
                        ),
                      ),
                      const SizedBox(height: 12),
                      ...profile.locations.map(
                        (loc) => _ConsultationLocationCard(
                          location: loc,
                          locale: locale,
                          onViewSlots: () {
                            Navigator.of(context).push(
                              MaterialPageRoute<void>(
                                builder: (_) => DoctorBookingScreen(
                                  doctorId: profile.id,
                                  doctorName: profile.fullName,
                                  specialization: profile.specializationNameEn,
                                  location: loc,
                                ),
                              ),
                            );
                          },
                        ),
                      ),
                    ]),
                  ),
                ),
              ],
            ),
    );
  }
}

class _ConsultationLocationCard extends StatelessWidget {
  final ConsultationLocation location;
  final String locale;
  final VoidCallback onViewSlots;

  const _ConsultationLocationCard({
    required this.location,
    required this.locale,
    required this.onViewSlots,
  });

  @override
  Widget build(BuildContext context) {
    final firstSched = location.schedules.isNotEmpty
        ? location.schedules.first
        : null;
    return Container(
      margin: const EdgeInsets.only(bottom: 12),
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: context.abashyaka.card,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: context.abashyaka.border),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const Icon(
                Icons.location_on_outlined,
                color: AbashyakaColors.metallicTeal,
                size: 20,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  location.businessName,
                  style: TextStyle(
                    fontSize: 15.5,
                    fontWeight: FontWeight.w700,
                    color: context.abashyaka.textPrimary,
                  ),
                ),
              ),
            ],
          ),
          if (firstSched != null) ...[
            const SizedBox(height: 6),
            Padding(
              padding: const EdgeInsets.only(left: 28),
              child: Text(
                firstSched.displayDays,
                style: TextStyle(
                  fontSize: 13.5,
                  color: context.abashyaka.textSecondary,
                ),
              ),
            ),
            const SizedBox(height: 2),
            Padding(
              padding: const EdgeInsets.only(left: 28),
              child: Text(
                firstSched.displayTimeRange,
                style: const TextStyle(
                  fontSize: 13.5,
                  fontWeight: FontWeight.w600,
                  color: AbashyakaColors.metallicTeal,
                ),
              ),
            ),
          ],
          const SizedBox(height: 12),
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(
                '₹${location.feeInr}',
                style: TextStyle(
                  fontSize: 16,
                  fontWeight: FontWeight.w700,
                  color: context.abashyaka.textPrimary,
                ),
              ),
              InkWell(
                onTap: onViewSlots,
                borderRadius: BorderRadius.circular(8),
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 6,
                    vertical: 4,
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        HealthcareStrings.t(locale, 'view_slots'),
                        style: const TextStyle(
                          fontSize: 14,
                          fontWeight: FontWeight.w600,
                          color: AbashyakaColors.metallicTeal,
                        ),
                      ),
                      const SizedBox(width: 2),
                      const Icon(
                        Icons.chevron_right,
                        size: 18,
                        color: AbashyakaColors.metallicTeal,
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
