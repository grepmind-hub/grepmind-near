import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/healthcare_strings.dart';
import 'package:grepmind_mobile/core/models/healthcare_models.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/screens/appointment_history_screen.dart';
import 'package:grepmind_mobile/core/screens/doctor_profile_screen.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_colors.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_palette.dart';

class DoctorDirectoryScreen extends ConsumerStatefulWidget {
  const DoctorDirectoryScreen({super.key});

  @override
  ConsumerState<DoctorDirectoryScreen> createState() =>
      _DoctorDirectoryScreenState();
}

class _DoctorDirectoryScreenState extends ConsumerState<DoctorDirectoryScreen> {
  bool _loading = true;
  String? _error;
  List<HealthcareSpecialization> _specializations = const [];
  List<DoctorSummary> _doctors = const [];
  List<Map<String, dynamic>> _camps = const [];
  String _selectedSpecSlug = '';
  String _availability = '';
  bool _showCamps = false;
  final TextEditingController _searchController = TextEditingController();

  @override
  void initState() {
    super.initState();
    _loadInitial();
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  Future<void> _loadInitial() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final specRes = await apiClient.get('/healthcare/specializations');
      final specList =
          ((specRes.data as Map<String, dynamic>)['data'] as List<dynamic>? ??
                  const [])
              .map(
                (e) => HealthcareSpecialization.fromJson(
                  e as Map<String, dynamic>,
                ),
              )
              .toList();
      if (mounted) {
        setState(() => _specializations = specList);
      }
    } catch (_) {
      // Keep directory usable even if specialization list is temporarily unreachable
    }
    await _loadDoctors();
  }

  Future<void> _loadDoctors() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    final location = ref.read(appLocationProvider);
    try {
      if (_showCamps) {
        final campRes = await apiClient.get(
          '/healthcare/camps',
          queryParameters: {
            if (location.cityName.isNotEmpty) 'city': location.cityName,
            if (location.localityName.isNotEmpty)
              'locality': location.localityName,
          },
        );
        final rows =
            ((campRes.data as Map<String, dynamic>)['data'] as List<dynamic>? ??
                    const [])
                .cast<Map<String, dynamic>>();
        if (!mounted) return;
        setState(() {
          _camps = rows;
          _loading = false;
        });
        return;
      }

      final res = await apiClient.get(
        '/healthcare/doctors',
        queryParameters: {
          if (_selectedSpecSlug.isNotEmpty) 'specialization': _selectedSpecSlug,
          if (_availability.isNotEmpty) 'availability': _availability,
          if (_searchController.text.trim().isNotEmpty)
            'q': _searchController.text.trim(),
          if (location.cityName.isNotEmpty) 'city': location.cityName,
          if (location.localityName.isNotEmpty)
            'locality': location.localityName,
        },
      );
      final rows =
          ((res.data as Map<String, dynamic>)['data'] as List<dynamic>? ??
                  const [])
              .map((e) => DoctorSummary.fromJson(e as Map<String, dynamic>))
              .toList();
      if (!mounted) return;
      setState(() {
        _doctors = rows;
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _error = 'Unable to load verified doctors. Pull to retry.';
        _loading = false;
      });
    }
  }

  IconData _iconForKey(String key) {
    switch (key) {
      case 'stethoscope':
        return Icons.medical_services_outlined;
      case 'child_care':
        return Icons.child_care_outlined;
      case 'pregnant_woman':
        return Icons.favorite_border;
      case 'orthopedics':
        return Icons.accessibility_new_outlined;
      case 'face':
        return Icons.face_retouching_natural_outlined;
      case 'visibility':
        return Icons.visibility_outlined;
      case 'dentistry':
        return Icons.mood_outlined;
      case 'hearing':
        return Icons.hearing_outlined;
      case 'favorite':
        return Icons.monitor_heart_outlined;
      case 'psychology':
        return Icons.psychology_outlined;
      default:
        return Icons.local_hospital_outlined;
    }
  }

  @override
  Widget build(BuildContext context) {
    final locale = ref.watch(healthcareLocaleProvider);
    final palette = context.abashyaka;

    return Scaffold(
      backgroundColor: palette.canvas,
      body: Column(
        children: [
          Container(
            decoration: const BoxDecoration(
              gradient: LinearGradient(
                begin: Alignment.topLeft,
                end: Alignment.bottomRight,
                colors: [
                  AbashyakaColors.darkOceanTeal,
                  AbashyakaColors.signatureTeal,
                ],
              ),
              borderRadius: BorderRadius.vertical(bottom: Radius.circular(24)),
            ),
            padding: EdgeInsets.only(
              top: MediaQuery.of(context).padding.top + 8,
              left: 12,
              right: 12,
              bottom: 16,
            ),
            child: Column(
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
                        HealthcareStrings.t(locale, 'doctors_near_you'),
                        style: const TextStyle(
                          color: AbashyakaColors.pureWhite,
                          fontSize: 18,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                    TextButton(
                      onPressed: () =>
                          ref.read(healthcareLocaleProvider.notifier).state =
                              locale == 'en' ? 'or' : 'en',
                      child: Text(
                        locale == 'en' ? 'ଓଡ଼ିଆ' : 'EN',
                        style: const TextStyle(
                          color: Color(0xFFB8EFEB),
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                    IconButton(
                      tooltip: HealthcareStrings.t(locale, 'my_appointments'),
                      onPressed: () {
                        Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            builder: (_) => const AppointmentHistoryScreen(),
                          ),
                        );
                      },
                      icon: const Icon(
                        Icons.calendar_month_outlined,
                        color: AbashyakaColors.pureWhite,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 8),
                TextField(
                  controller: _searchController,
                  onSubmitted: (_) => _loadDoctors(),
                  decoration: InputDecoration(
                    hintText: HealthcareStrings.t(locale, 'search_doctors'),
                    prefixIcon: Icon(Icons.search, color: palette.accent),
                    filled: true,
                    fillColor: palette.card,
                    contentPadding: const EdgeInsets.symmetric(vertical: 10),
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(14),
                      borderSide: BorderSide.none,
                    ),
                  ),
                ),
              ],
            ),
          ),
          Expanded(
            child: RefreshIndicator(
              color: palette.accent,
              backgroundColor: palette.card,
              onRefresh: _loadDoctors,
              child: ListView(
                padding: const EdgeInsets.all(16),
                children: [
                  SingleChildScrollView(
                    scrollDirection: Axis.horizontal,
                    child: Row(
                      children: [
                        _filterChip(
                          HealthcareStrings.t(locale, 'all'),
                          !_showCamps && _availability == '',
                          () {
                            setState(() {
                              _showCamps = false;
                              _availability = '';
                            });
                            _loadDoctors();
                          },
                        ),
                        _filterChip(
                          HealthcareStrings.t(locale, 'today'),
                          !_showCamps && _availability == 'today',
                          () {
                            setState(() {
                              _showCamps = false;
                              _availability = 'today';
                            });
                            _loadDoctors();
                          },
                        ),
                        _filterChip(
                          HealthcareStrings.t(locale, 'tomorrow'),
                          !_showCamps && _availability == 'tomorrow',
                          () {
                            setState(() {
                              _showCamps = false;
                              _availability = 'tomorrow';
                            });
                            _loadDoctors();
                          },
                        ),
                        _filterChip(
                          HealthcareStrings.t(locale, 'this_week'),
                          !_showCamps && _availability == 'this_week',
                          () {
                            setState(() {
                              _showCamps = false;
                              _availability = 'this_week';
                            });
                            _loadDoctors();
                          },
                        ),
                        _filterChip(
                          HealthcareStrings.t(locale, 'health_camps'),
                          _showCamps,
                          () {
                            setState(() => _showCamps = true);
                            _loadDoctors();
                          },
                        ),
                      ],
                    ),
                  ),
                  if (_specializations.isNotEmpty && !_showCamps) ...[
                    const SizedBox(height: 16),
                    Text(
                      HealthcareStrings.t(locale, 'specializations'),
                      style: TextStyle(
                        fontSize: 15,
                        fontWeight: FontWeight.w700,
                        color: palette.textPrimary,
                      ),
                    ),
                    const SizedBox(height: 10),
                    GridView.builder(
                      shrinkWrap: true,
                      physics: const NeverScrollableScrollPhysics(),
                      itemCount: _specializations.length,
                      gridDelegate:
                          const SliverGridDelegateWithFixedCrossAxisCount(
                            crossAxisCount: 3,
                            mainAxisSpacing: 8,
                            crossAxisSpacing: 8,
                            childAspectRatio: 1.25,
                          ),
                      itemBuilder: (_, idx) {
                        final sp = _specializations[idx];
                        final selected = _selectedSpecSlug == sp.slug;
                        return InkWell(
                          onTap: () {
                            setState(() {
                              _selectedSpecSlug = selected ? '' : sp.slug;
                            });
                            _loadDoctors();
                          },
                          borderRadius: BorderRadius.circular(12),
                          child: Container(
                            padding: const EdgeInsets.all(8),
                            decoration: BoxDecoration(
                              color: selected
                                  ? AbashyakaColors.signatureTeal
                                  : palette.card,
                              borderRadius: BorderRadius.circular(12),
                              border: Border.all(
                                color: selected
                                    ? AbashyakaColors.signatureTeal
                                    : palette.border,
                              ),
                            ),
                            child: Column(
                              mainAxisAlignment: MainAxisAlignment.center,
                              children: [
                                Icon(
                                  _iconForKey(sp.iconKey),
                                  size: 22,
                                  color: selected
                                      ? AbashyakaColors.pureWhite
                                      : palette.accent,
                                ),
                                const SizedBox(height: 6),
                                Text(
                                  sp.localizedName(locale),
                                  maxLines: 2,
                                  textAlign: TextAlign.center,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(
                                    fontSize: 11,
                                    fontWeight: FontWeight.w600,
                                    color: selected
                                        ? AbashyakaColors.pureWhite
                                        : palette.textPrimary,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        );
                      },
                    ),
                  ],
                  const SizedBox(height: 16),
                  if (_loading)
                    const Padding(
                      padding: EdgeInsets.all(32),
                      child: Center(
                        child: CircularProgressIndicator(
                          color: AbashyakaColors.signatureTeal,
                        ),
                      ),
                    )
                  else if (_error != null)
                    Center(
                      child: Text(
                        _error!,
                        style: TextStyle(color: palette.textPrimary),
                      ),
                    )
                  else if (_showCamps)
                    ..._camps.map(
                      (c) => Container(
                        margin: const EdgeInsets.only(bottom: 12),
                        padding: const EdgeInsets.all(16),
                        decoration: BoxDecoration(
                          color: palette.card,
                          borderRadius: BorderRadius.circular(16),
                          border: Border.all(color: palette.border),
                        ),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              (c['title'] ?? '').toString(),
                              style: TextStyle(
                                fontSize: 15.5,
                                fontWeight: FontWeight.w700,
                                color: palette.textPrimary,
                              ),
                            ),
                            const SizedBox(height: 4),
                            Text(
                              '${c['address_text'] ?? ''} · ${c['locality'] ?? ''}',
                              style: TextStyle(
                                fontSize: 13,
                                color: palette.textSecondary,
                              ),
                            ),
                            const SizedBox(height: 4),
                            Text(
                              (c['local_date_label'] ?? '').toString(),
                              style: TextStyle(
                                fontSize: 13,
                                fontWeight: FontWeight.w600,
                                color: palette.accent,
                              ),
                            ),
                          ],
                        ),
                      ),
                    )
                  else if (_doctors.isEmpty)
                    Padding(
                      padding: const EdgeInsets.all(24),
                      child: Center(
                        child: Text(
                          HealthcareStrings.t(locale, 'no_doctors_found'),
                          textAlign: TextAlign.center,
                          style: TextStyle(color: palette.textSecondary),
                        ),
                      ),
                    )
                  else
                    ..._doctors.map(
                      (doc) => InkWell(
                        onTap: () {
                          Navigator.of(context).push(
                            MaterialPageRoute<void>(
                              builder: (_) =>
                                  DoctorProfileScreen(doctorId: doc.id),
                            ),
                          );
                        },
                        borderRadius: BorderRadius.circular(16),
                        child: Container(
                          margin: const EdgeInsets.only(bottom: 12),
                          padding: const EdgeInsets.all(16),
                          decoration: BoxDecoration(
                            color: palette.card,
                            borderRadius: BorderRadius.circular(16),
                            border: Border.all(color: palette.border),
                          ),
                          child: Row(
                            children: [
                              CircleAvatar(
                                radius: 26,
                                backgroundColor: palette.accentSurface,
                                child: Icon(
                                  Icons.medical_services_outlined,
                                  color: palette.accent,
                                ),
                              ),
                              const SizedBox(width: 12),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(
                                      doc.fullName,
                                      style: TextStyle(
                                        fontSize: 15.5,
                                        fontWeight: FontWeight.w700,
                                        color: palette.textPrimary,
                                      ),
                                    ),
                                    Text(
                                      '${doc.specializationNameEn} · ${doc.qualifications}',
                                      style: TextStyle(
                                        fontSize: 12.5,
                                        color: palette.textSecondary,
                                      ),
                                    ),
                                    if (doc.nextSlotLabel != null)
                                      Padding(
                                        padding: const EdgeInsets.only(top: 4),
                                        child: Text(
                                          'Next: ${doc.nextSlotLabel}',
                                          style: TextStyle(
                                            fontSize: 12.5,
                                            fontWeight: FontWeight.w600,
                                            color: palette.accent,
                                          ),
                                        ),
                                      ),
                                  ],
                                ),
                              ),
                              Icon(Icons.chevron_right, color: palette.accent),
                            ],
                          ),
                        ),
                      ),
                    ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _filterChip(String label, bool selected, VoidCallback onTap) {
    final palette = context.abashyaka;
    return Padding(
      padding: const EdgeInsets.only(right: 8),
      child: ChoiceChip(
        label: Text(label),
        selected: selected,
        selectedColor: AbashyakaColors.signatureTeal,
        backgroundColor: palette.card,
        labelStyle: TextStyle(
          color: selected ? AbashyakaColors.pureWhite : palette.accent,
          fontWeight: FontWeight.w600,
        ),
        side: BorderSide(color: palette.border),
        onSelected: (_) => onTap(),
      ),
    );
  }
}
