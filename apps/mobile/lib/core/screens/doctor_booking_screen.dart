import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/healthcare_strings.dart';
import 'package:grepmind_mobile/core/models/healthcare_models.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/screens/appointment_history_screen.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_colors.dart';

class DoctorBookingScreen extends ConsumerStatefulWidget {
  final String doctorId;
  final String doctorName;
  final String specialization;
  final ConsultationLocation location;

  const DoctorBookingScreen({
    super.key,
    required this.doctorId,
    required this.doctorName,
    required this.specialization,
    required this.location,
  });

  @override
  ConsumerState<DoctorBookingScreen> createState() =>
      _DoctorBookingScreenState();
}

class _DoctorBookingScreenState extends ConsumerState<DoctorBookingScreen> {
  bool _loading = true;
  bool _submitting = false;
  String? _error;
  List<DoctorSlot> _slots = const [];
  String? _selectedDate;
  String? _selectedSlotId;
  final TextEditingController _patientNameController = TextEditingController();

  @override
  void initState() {
    super.initState();
    _loadSlots();
  }

  @override
  void dispose() {
    _patientNameController.dispose();
    super.dispose();
  }

  Future<void> _loadSlots() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final res = await apiClient.get(
        '/healthcare/doctors/${widget.doctorId}/locations/${widget.location.locationId}/slots',
      );
      final data =
          (res.data as Map<String, dynamic>)['data'] as Map<String, dynamic>;
      final list = (data['slots'] as List<dynamic>? ?? const [])
          .map((e) => DoctorSlot.fromJson(e as Map<String, dynamic>))
          .toList();
      if (!mounted) return;
      setState(() {
        _slots = list;
        if (list.isNotEmpty) {
          _selectedDate = list.first.localDate;
          final firstAvail = list.where(
            (s) => s.localDate == _selectedDate && s.isAvailable,
          );
          _selectedSlotId = firstAvail.isNotEmpty ? firstAvail.first.id : null;
        }
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _error = 'Unable to load consultation slots.';
        _loading = false;
      });
    }
  }

  Future<void> _submitAppointment() async {
    if (_selectedSlotId == null || _submitting) return;
    setState(() => _submitting = true);
    try {
      await apiClient.post(
        '/healthcare/appointments',
        data: {
          'doctor_id': widget.doctorId,
          'location_id': widget.location.locationId,
          'slot_id': _selectedSlotId,
          'patient_name': _patientNameController.text.trim(),
        },
      );
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Appointment requested. Pay at consultation location.'),
        ),
      );
      Navigator.of(context).pushReplacement(
        MaterialPageRoute<void>(
          builder: (_) => const AppointmentHistoryScreen(),
        ),
      );
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Could not request appointment. Please try another slot.'),
        ),
      );
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final locale = ref.watch(healthcareLocaleProvider);
    final dateMap = <String, String>{};
    for (final s in _slots) {
      dateMap.putIfAbsent(s.localDate, () => s.localDateLabel);
    }
    final dateEntries = dateMap.entries.toList();
    final daySlots =
        _slots.where((s) => s.localDate == _selectedDate).toList();

    return Scaffold(
      backgroundColor: AbashyakaColors.pearlWhite,
      body: Column(
        children: [
          Container(
            decoration: const BoxDecoration(
              gradient: LinearGradient(
                colors: [
                  AbashyakaColors.darkOceanTeal,
                  AbashyakaColors.signatureTeal,
                ],
              ),
              borderRadius: BorderRadius.vertical(bottom: Radius.circular(20)),
            ),
            padding: EdgeInsets.only(
              top: MediaQuery.of(context).padding.top + 8,
              left: 8,
              right: 16,
              bottom: 14,
            ),
            child: Row(
              children: [
                IconButton(
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(
                    Icons.arrow_back,
                    color: AbashyakaColors.pureWhite,
                  ),
                ),
                Text(
                  HealthcareStrings.t(locale, 'book_appointment'),
                  style: const TextStyle(
                    color: AbashyakaColors.pureWhite,
                    fontSize: 18,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ],
            ),
          ),
          Expanded(
            child: _loading
                ? const Center(
                    child: CircularProgressIndicator(
                      color: AbashyakaColors.signatureTeal,
                    ),
                  )
                : _error != null
                    ? Center(
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Text(_error!),
                            const SizedBox(height: 12),
                            ElevatedButton(
                              onPressed: _loadSlots,
                              child: const Text('Retry'),
                            ),
                          ],
                        ),
                      )
                    : ListView(
                        padding: const EdgeInsets.all(16),
                        children: [
                          Container(
                            padding: const EdgeInsets.all(16),
                            decoration: BoxDecoration(
                              color: AbashyakaColors.pureWhite,
                              borderRadius: BorderRadius.circular(16),
                              border: Border.all(
                                color: const Color(0xFFDCE8E8),
                              ),
                            ),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  widget.doctorName,
                                  style: const TextStyle(
                                    fontSize: 16.5,
                                    fontWeight: FontWeight.w700,
                                    color: Color(0xFF102A33),
                                  ),
                                ),
                                const SizedBox(height: 3),
                                Text(
                                  widget.specialization,
                                  style: const TextStyle(
                                    fontSize: 13.5,
                                    color: Color(0xFF607680),
                                  ),
                                ),
                                const SizedBox(height: 2),
                                Text(
                                  widget.location.businessName,
                                  style: const TextStyle(
                                    fontSize: 13.5,
                                    fontWeight: FontWeight.w600,
                                    color: Color(0xFF102A33),
                                  ),
                                ),
                              ],
                            ),
                          ),
                          const SizedBox(height: 18),
                          Text(
                            HealthcareStrings.t(locale, 'select_date'),
                            style: const TextStyle(
                              fontSize: 15,
                              fontWeight: FontWeight.w700,
                              color: Color(0xFF102A33),
                            ),
                          ),
                          const SizedBox(height: 10),
                          if (dateEntries.isEmpty)
                            const Text('No upcoming scheduled dates.')
                          else
                            SingleChildScrollView(
                              scrollDirection: Axis.horizontal,
                              child: Row(
                                children: dateEntries.map((entry) {
                                  final selected = entry.key == _selectedDate;
                                  return Padding(
                                    padding: const EdgeInsets.only(right: 8),
                                    child: ChoiceChip(
                                      label: Text(entry.value),
                                      selected: selected,
                                      selectedColor:
                                          AbashyakaColors.signatureTeal,
                                      backgroundColor:
                                          AbashyakaColors.pureWhite,
                                      labelStyle: TextStyle(
                                        color: selected
                                            ? AbashyakaColors.pureWhite
                                            : AbashyakaColors.metallicTeal,
                                        fontWeight: FontWeight.w600,
                                      ),
                                      side: const BorderSide(
                                        color: Color(0xFFDCE8E8),
                                      ),
                                      onSelected: (_) {
                                        setState(() {
                                          _selectedDate = entry.key;
                                          final firstAvail = _slots.where(
                                            (s) =>
                                                s.localDate == _selectedDate &&
                                                s.isAvailable,
                                          );
                                          _selectedSlotId =
                                              firstAvail.isNotEmpty
                                                  ? firstAvail.first.id
                                                  : null;
                                        });
                                      },
                                    ),
                                  );
                                }).toList(),
                              ),
                            ),
                          const SizedBox(height: 18),
                          Text(
                            HealthcareStrings.t(locale, 'available_time_slots'),
                            style: const TextStyle(
                              fontSize: 15,
                              fontWeight: FontWeight.w700,
                              color: Color(0xFF102A33),
                            ),
                          ),
                          const SizedBox(height: 10),
                          GridView.builder(
                            shrinkWrap: true,
                            physics: const NeverScrollableScrollPhysics(),
                            itemCount: daySlots.length,
                            gridDelegate:
                                const SliverGridDelegateWithFixedCrossAxisCount(
                              crossAxisCount: 3,
                              mainAxisSpacing: 10,
                              crossAxisSpacing: 10,
                              childAspectRatio: 2.35,
                            ),
                            itemBuilder: (_, idx) {
                              final slot = daySlots[idx];
                              final isSelected = slot.id == _selectedSlotId;
                              final bg = !slot.isAvailable
                                  ? const Color(0xFFE8EFF1)
                                  : isSelected
                                      ? AbashyakaColors.signatureTeal
                                      : AbashyakaColors.pureWhite;
                              final fg = !slot.isAvailable
                                  ? const Color(0xFF8FA1A8)
                                  : isSelected
                                      ? AbashyakaColors.pureWhite
                                      : AbashyakaColors.metallicTeal;
                              return InkWell(
                                onTap: slot.isAvailable
                                    ? () => setState(
                                          () => _selectedSlotId = slot.id,
                                        )
                                    : null,
                                borderRadius: BorderRadius.circular(12),
                                child: Container(
                                  alignment: Alignment.center,
                                  decoration: BoxDecoration(
                                    color: bg,
                                    borderRadius: BorderRadius.circular(12),
                                    border: Border.all(
                                      color: isSelected
                                          ? AbashyakaColors.signatureTeal
                                          : const Color(0xFFDCE8E8),
                                    ),
                                  ),
                                  child: Text(
                                    slot.localStartLabel,
                                    style: TextStyle(
                                      color: fg,
                                      fontSize: 13,
                                      fontWeight: FontWeight.w600,
                                    ),
                                  ),
                                ),
                              );
                            },
                          ),
                          const SizedBox(height: 18),
                          TextField(
                            controller: _patientNameController,
                            decoration: InputDecoration(
                              labelText: HealthcareStrings.t(
                                locale,
                                'patient_name',
                              ),
                              filled: true,
                              fillColor: AbashyakaColors.pureWhite,
                              border: OutlineInputBorder(
                                borderRadius: BorderRadius.circular(14),
                                borderSide: const BorderSide(
                                  color: Color(0xFFDCE8E8),
                                ),
                              ),
                            ),
                          ),
                          const SizedBox(height: 16),
                          Container(
                            padding: const EdgeInsets.all(16),
                            decoration: BoxDecoration(
                              color: AbashyakaColors.pureWhite,
                              borderRadius: BorderRadius.circular(16),
                              border: Border.all(
                                color: const Color(0xFFDCE8E8),
                              ),
                            ),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Row(
                                  mainAxisAlignment:
                                      MainAxisAlignment.spaceBetween,
                                  children: [
                                    Text(
                                      HealthcareStrings.t(
                                        locale,
                                        'consultation_fee',
                                      ),
                                      style: const TextStyle(
                                        fontSize: 14.5,
                                        color: Color(0xFF102A33),
                                      ),
                                    ),
                                    Text(
                                      '₹${widget.location.feeInr}',
                                      style: const TextStyle(
                                        fontSize: 17,
                                        fontWeight: FontWeight.w700,
                                        color: Color(0xFF102A33),
                                      ),
                                    ),
                                  ],
                                ),
                                const Divider(height: 20),
                                Row(
                                  children: [
                                    const Icon(
                                      Icons.check_circle_outline,
                                      size: 18,
                                      color: AbashyakaColors.metallicTeal,
                                    ),
                                    const SizedBox(width: 8),
                                    Text(
                                      HealthcareStrings.t(
                                        locale,
                                        'pay_at_location',
                                      ),
                                      style: const TextStyle(
                                        fontSize: 13.5,
                                        fontWeight: FontWeight.w600,
                                        color: AbashyakaColors.metallicTeal,
                                      ),
                                    ),
                                  ],
                                ),
                                const SizedBox(height: 4),
                                Text(
                                  HealthcareStrings.t(
                                    locale,
                                    'no_online_payment',
                                  ),
                                  style: const TextStyle(
                                    fontSize: 12.5,
                                    color: Color(0xFF607680),
                                  ),
                                ),
                              ],
                            ),
                          ),
                          const SizedBox(height: 20),
                          SizedBox(
                            height: 52,
                            child: ElevatedButton(
                              onPressed:
                                  _selectedSlotId == null || _submitting
                                      ? null
                                      : _submitAppointment,
                              style: ElevatedButton.styleFrom(
                                backgroundColor: AbashyakaColors.signatureTeal,
                                foregroundColor: AbashyakaColors.pureWhite,
                                shape: RoundedRectangleBorder(
                                  borderRadius: BorderRadius.circular(14),
                                ),
                              ),
                              child: _submitting
                                  ? const SizedBox(
                                      width: 22,
                                      height: 22,
                                      child: CircularProgressIndicator(
                                        strokeWidth: 2,
                                        color: AbashyakaColors.pureWhite,
                                      ),
                                    )
                                  : Text(
                                      HealthcareStrings.t(
                                        locale,
                                        'request_appointment',
                                      ),
                                      style: const TextStyle(
                                        fontSize: 15.5,
                                        fontWeight: FontWeight.w700,
                                      ),
                                    ),
                            ),
                          ),
                        ],
                      ),
          ),
        ],
      ),
    );
  }
}
