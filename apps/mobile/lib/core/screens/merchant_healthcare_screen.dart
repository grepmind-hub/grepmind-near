import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/healthcare_strings.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_colors.dart';
import 'package:image_picker/image_picker.dart';

class MerchantHealthcareScreen extends ConsumerStatefulWidget {
  const MerchantHealthcareScreen({super.key});

  @override
  ConsumerState<MerchantHealthcareScreen> createState() =>
      _MerchantHealthcareScreenState();
}

class _MerchantHealthcareScreenState
    extends ConsumerState<MerchantHealthcareScreen> {
  bool _loading = true;
  String? _error;
  List<Map<String, dynamic>> _businesses = const [];
  String? _selectedBusinessId;
  List<Map<String, dynamic>> _doctors = const [];
  List<Map<String, dynamic>> _schedules = const [];
  List<Map<String, dynamic>> _appointments = const [];
  List<Map<String, dynamic>> _specializations = const [];
  int _tabIndex = 0;

  @override
  void initState() {
    super.initState();
    _loadBusinesses();
  }

  Future<void> _loadBusinesses() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final res = await apiClient.get('/merchant/businesses');
      final list = ((res.data as Map<String, dynamic>)['data'] as List<dynamic>? ??
              const [])
          .cast<Map<String, dynamic>>();
      if (!mounted) return;
      setState(() {
        _businesses = list;
        if (list.isNotEmpty) {
          _selectedBusinessId ??= (list.first['id'] ?? '').toString();
        }
      });
      if (_selectedBusinessId != null && _selectedBusinessId!.isNotEmpty) {
        await _loadBusinessHealthcare(_selectedBusinessId!);
      } else {
        setState(() => _loading = false);
      }
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _error = 'Unable to load merchant businesses.';
        _loading = false;
      });
    }
  }

  Future<void> _loadBusinessHealthcare(String businessId) async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final results = await Future.wait([
        apiClient.get('/merchant/businesses/$businessId/visiting-doctors'),
        apiClient.get('/merchant/businesses/$businessId/doctor-schedules'),
        apiClient.get('/merchant/businesses/$businessId/appointments'),
        apiClient.get('/healthcare/specializations'),
      ]);
      if (!mounted) return;
      setState(() {
        _doctors =
            ((results[0].data as Map<String, dynamic>)['data'] as List<dynamic>? ??
                    const [])
                .cast<Map<String, dynamic>>();
        _schedules =
            ((results[1].data as Map<String, dynamic>)['data'] as List<dynamic>? ??
                    const [])
                .cast<Map<String, dynamic>>();
        _appointments =
            ((results[2].data as Map<String, dynamic>)['data'] as List<dynamic>? ??
                    const [])
                .cast<Map<String, dynamic>>();
        _specializations =
            ((results[3].data as Map<String, dynamic>)['data'] as List<dynamic>? ??
                    const [])
                .cast<Map<String, dynamic>>();
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _error = 'Unable to load healthcare workspace.';
        _loading = false;
      });
    }
  }

  void _snack(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _updateStatus(String reqId, String status) async {
    if (_selectedBusinessId == null) return;
    try {
      await apiClient.patch(
        '/merchant/businesses/$_selectedBusinessId/appointments/$reqId/status',
        data: {'status': status},
      );
      await _loadBusinessHealthcare(_selectedBusinessId!);
    } catch (_) {
      _snack('Unable to update appointment status.');
    }
  }

  Future<void> _uploadDoctorPhoto(String doctorId) async {
    if (_selectedBusinessId == null) return;
    final picked = await ImagePicker().pickImage(
      source: ImageSource.gallery,
      imageQuality: 85,
      maxWidth: 1200,
    );
    if (picked == null) return;
    try {
      final form = FormData.fromMap({
        'file': await MultipartFile.fromFile(picked.path, filename: picked.name),
      });
      await apiClient.post(
        '/merchant/businesses/$_selectedBusinessId/doctors/$doctorId/photo',
        data: form,
      );
      _snack('Doctor photo uploaded.');
      await _loadBusinessHealthcare(_selectedBusinessId!);
    } catch (_) {
      _snack('Unable to upload doctor photo.');
    }
  }

  Future<void> _deleteDoctor(String doctorId, String name) async {
    if (_selectedBusinessId == null) return;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Remove Doctor'),
        content: Text(
          'Remove $name from this business? Historical appointments and centralized doctor identity are preserved.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(ctx).pop(false),
            child: const Text('Cancel'),
          ),
          ElevatedButton(
            style: ElevatedButton.styleFrom(minimumSize: const Size(0, 40)),
            onPressed: () => Navigator.of(ctx).pop(true),
            child: const Text('Remove'),
          ),
        ],
      ),
    );
    if (confirmed != true) return;
    try {
      await apiClient.delete(
        '/merchant/businesses/$_selectedBusinessId/doctors/$doctorId',
      );
      await _loadBusinessHealthcare(_selectedBusinessId!);
    } catch (_) {
      _snack('Unable to remove doctor.');
    }
  }

  Future<void> _showDoctorDialog({Map<String, dynamic>? existing}) async {
    if (_selectedBusinessId == null) return;
    final isEdit = existing != null;
    final isVerified = (existing?['verification_status'] ?? '') == 'verified';
    final nameCtrl = TextEditingController(
      text: (existing?['doctor_name'] ?? '').toString(),
    );
    final qualCtrl = TextEditingController(
      text: (existing?['qualifications'] ?? 'MBBS, MD').toString(),
    );
    final regNumCtrl = TextEditingController(
      text: (existing?['registration_number'] ?? '').toString(),
    );
    final regAuthCtrl = TextEditingController(
      text: (existing?['registration_authority'] ??
              'Odisha Council of Medical Registration')
          .toString(),
    );
    final feeCtrl = TextEditingController(
      text: existing != null
          ? '${((existing['consultation_fee_minor'] as num? ?? 0) / 100).round()}'
          : '300',
    );
    final bioCtrl = TextEditingController(
      text: (existing?['bio'] ?? '').toString(),
    );
    String specId = (existing?['primary_specialization_id'] ??
            (_specializations.isNotEmpty
                ? (_specializations.first['id'] ?? '').toString()
                : ''))
        .toString();

    final saved = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlgState) => AlertDialog(
          title: Text(isEdit ? 'Edit Doctor Profile' : 'Add New Doctor'),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (isEdit && isVerified)
                  const Padding(
                    padding: EdgeInsets.only(bottom: 8),
                    child: Text(
                      'Verified credentials are locked by Admin. You can update bio and fee.',
                      style: TextStyle(fontSize: 12, color: Color(0xFF92400E)),
                    ),
                  ),
                TextField(
                  controller: nameCtrl,
                  enabled: !(isEdit && isVerified),
                  decoration: const InputDecoration(labelText: 'Doctor Name'),
                ),
                TextField(
                  controller: qualCtrl,
                  enabled: !(isEdit && isVerified),
                  decoration: const InputDecoration(labelText: 'Qualifications'),
                ),
                if (!isEdit && _specializations.isNotEmpty)
                  DropdownButtonFormField<String>(
                    initialValue: specId.isEmpty ? null : specId,
                    decoration:
                        const InputDecoration(labelText: 'Specialization'),
                    items: _specializations
                        .map(
                          (s) => DropdownMenuItem<String>(
                            value: (s['id'] ?? '').toString(),
                            child: Text((s['name_en'] ?? '').toString()),
                          ),
                        )
                        .toList(),
                    onChanged: (v) => setDlgState(() => specId = v ?? specId),
                  ),
                TextField(
                  controller: regNumCtrl,
                  enabled: !(isEdit && isVerified),
                  decoration:
                      const InputDecoration(labelText: 'Registration Number'),
                ),
                TextField(
                  controller: regAuthCtrl,
                  enabled: !(isEdit && isVerified),
                  decoration:
                      const InputDecoration(labelText: 'Registration Authority'),
                ),
                TextField(
                  controller: feeCtrl,
                  keyboardType: TextInputType.number,
                  decoration: const InputDecoration(labelText: 'Fee (₹)'),
                ),
                TextField(
                  controller: bioCtrl,
                  maxLines: 2,
                  decoration: const InputDecoration(labelText: 'Bio / Notes'),
                ),
              ],
            ),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(ctx).pop(false),
              child: const Text('Cancel'),
            ),
            ElevatedButton(
              style: ElevatedButton.styleFrom(minimumSize: const Size(0, 40)),
              onPressed: () => Navigator.of(ctx).pop(true),
              child: Text(isEdit ? 'Save' : 'Submit'),
            ),
          ],
        ),
      ),
    );
    if (saved != true) return;
    try {
      final feeMinor = (int.tryParse(feeCtrl.text.trim()) ?? 0) * 100;
      if (isEdit) {
        final docId = (existing['doctor_id'] ?? '').toString();
        final payload = <String, dynamic>{
          'bio': bioCtrl.text.trim(),
          'consultation_fee_minor': feeMinor,
        };
        if (!isVerified) {
          payload['full_name'] = nameCtrl.text.trim();
          payload['qualifications'] = qualCtrl.text.trim();
          payload['registration_number'] = regNumCtrl.text.trim();
          payload['registration_authority'] = regAuthCtrl.text.trim();
        }
        await apiClient.patch(
          '/merchant/businesses/$_selectedBusinessId/doctors/$docId',
          data: payload,
        );
      } else {
        await apiClient.post(
          '/merchant/businesses/$_selectedBusinessId/doctors',
          data: {
            'full_name': nameCtrl.text.trim(),
            'qualifications': qualCtrl.text.trim(),
            'primary_specialization_id': specId,
            'registration_number': regNumCtrl.text.trim(),
            'registration_authority': regAuthCtrl.text.trim(),
            'bio': bioCtrl.text.trim(),
            'location_type': 'pharmacy',
            'consultation_fee_minor': feeMinor,
          },
        );
      }
      await _loadBusinessHealthcare(_selectedBusinessId!);
    } catch (_) {
      _snack('Unable to save doctor profile.');
    }
  }

  Future<void> _showInviteDoctorDialog() async {
    if (_selectedBusinessId == null) return;
    final queryCtrl = TextEditingController();
    final feeCtrl = TextEditingController(text: '300');
    List<Map<String, dynamic>> results = const [];
    bool searching = false;

    await showDialog<void>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlgState) => AlertDialog(
          title: const Text('Invite Verified Doctor'),
          content: SizedBox(
            width: 360,
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  TextField(
                    controller: queryCtrl,
                    decoration: const InputDecoration(
                      labelText: 'Search by name or reg. number',
                    ),
                  ),
                  TextField(
                    controller: feeCtrl,
                    keyboardType: TextInputType.number,
                    decoration: const InputDecoration(
                      labelText: 'Consultation Fee (₹)',
                    ),
                  ),
                  const SizedBox(height: 10),
                  ElevatedButton(
                    style: ElevatedButton.styleFrom(
                      minimumSize: const Size(0, 40),
                    ),
                    onPressed: searching
                        ? null
                        : () async {
                            setDlgState(() => searching = true);
                            try {
                              final res = await apiClient.get(
                                '/merchant/businesses/$_selectedBusinessId/doctors/search',
                                queryParameters: {'q': queryCtrl.text.trim()},
                              );
                              setDlgState(() {
                                results = ((res.data
                                            as Map<String, dynamic>)['data']
                                        as List<dynamic>? ??
                                    const [])
                                    .cast<Map<String, dynamic>>();
                              });
                            } finally {
                              setDlgState(() => searching = false);
                            }
                          },
                    child: Text(searching ? 'Searching…' : 'Search Verified Doctors'),
                  ),
                  const SizedBox(height: 10),
                  ...results.map(
                    (d) => ListTile(
                      contentPadding: EdgeInsets.zero,
                      title: Text((d['full_name'] ?? '').toString()),
                      subtitle: Text(
                        '${d['specialization_name_en']} · ${d['registration_number']}',
                      ),
                      trailing: ElevatedButton(
                        style: ElevatedButton.styleFrom(
                          minimumSize: const Size(0, 34),
                        ),
                        onPressed: () async {
                          try {
                            final feeMinor =
                                (int.tryParse(feeCtrl.text.trim()) ?? 300) *
                                    100;
                            await apiClient.post(
                              '/merchant/businesses/$_selectedBusinessId/doctor-associations',
                              data: {
                                'doctor_id': d['id'],
                                'location_type': 'pharmacy',
                                'consultation_fee_minor': feeMinor,
                              },
                            );
                            if (ctx.mounted) Navigator.of(ctx).pop();
                            _snack(
                              'Invitation sent for doctor consent & Admin approval.',
                            );
                            await _loadBusinessHealthcare(
                              _selectedBusinessId!,
                            );
                          } catch (_) {
                            _snack('Unable to send association request.');
                          }
                        },
                        child: const Text('Invite'),
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(ctx).pop(),
              child: const Text('Close'),
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _showScheduleDialog({Map<String, dynamic>? existingRule}) async {
    if (_selectedBusinessId == null) return;
    final approvedLocs =
        _doctors.where((d) => d['association_status'] == 'approved').toList();
    if (approvedLocs.isEmpty && existingRule == null) {
      _snack('No approved visiting doctors available to schedule.');
      return;
    }
    final isEdit = existingRule != null;
    String locId = isEdit
        ? (existingRule['doctor_location_id'] ?? '').toString()
        : (approvedLocs.first['location_id'] ?? '').toString();
    String recType = isEdit
        ? (existingRule['recurrence_type'] ?? 'weekly').toString()
        : 'weekly';
    final selectedDays = isEdit
        ? Set<int>.from(
            (existingRule['weekdays'] as List<dynamic>? ?? const [])
                .map((e) => (e as num).toInt()),
          )
        : <int>{1, 3, 5};
    final startCtrl = TextEditingController(
      text: isEdit ? (existingRule['start_time'] ?? '16:00').toString() : '16:00',
    );
    final endCtrl = TextEditingController(
      text: isEdit ? (existingRule['end_time'] ?? '19:00').toString() : '19:00',
    );
    final durCtrl = TextEditingController(
      text: isEdit
          ? '${existingRule['slot_duration_mins'] ?? 15}'
          : '15',
    );
    final maxCtrl = TextEditingController(
      text: isEdit
          ? '${existingRule['max_patients_per_session'] ?? 20}'
          : '20',
    );
    String bookingMode = isEdit
        ? (existingRule['booking_mode'] ?? 'combined').toString()
        : 'combined';
    final specDateCtrl = TextEditingController(
      text: isEdit ? (existingRule['specific_date'] ?? '').toString() : '',
    );

    final saved = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlgState) => AlertDialog(
          title: Text(isEdit ? 'Edit Schedule' : 'Create Schedule'),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (!isEdit)
                  DropdownButtonFormField<String>(
                    initialValue: locId,
                    decoration: const InputDecoration(labelText: 'Doctor'),
                    items: approvedLocs
                        .map(
                          (d) => DropdownMenuItem<String>(
                            value: (d['location_id'] ?? '').toString(),
                            child: Text((d['doctor_name'] ?? '').toString()),
                          ),
                        )
                        .toList(),
                    onChanged: (v) => setDlgState(() => locId = v ?? locId),
                  ),
                if (!isEdit)
                  DropdownButtonFormField<String>(
                    initialValue: recType,
                    decoration: const InputDecoration(labelText: 'Recurrence'),
                    items: const [
                      DropdownMenuItem(value: 'weekly', child: Text('Weekly')),
                      DropdownMenuItem(
                        value: 'alternate_week',
                        child: Text('Alternate Week'),
                      ),
                      DropdownMenuItem(
                        value: 'monthly',
                        child: Text('Monthly'),
                      ),
                      DropdownMenuItem(
                        value: 'specific_date',
                        child: Text('Specific Date'),
                      ),
                    ],
                    onChanged: (v) => setDlgState(() => recType = v ?? recType),
                  ),
                if (recType == 'specific_date')
                  TextField(
                    controller: specDateCtrl,
                    decoration: const InputDecoration(
                      labelText: 'Specific Date (YYYY-MM-DD)',
                    ),
                  ),
                const SizedBox(height: 8),
                Wrap(
                  spacing: 4,
                  children: [
                    for (final entry in const [
                      [0, 'Sun'],
                      [1, 'Mon'],
                      [2, 'Tue'],
                      [3, 'Wed'],
                      [4, 'Thu'],
                      [5, 'Fri'],
                      [6, 'Sat'],
                    ])
                      FilterChip(
                        label: Text(entry[1] as String),
                        selected: selectedDays.contains(entry[0] as int),
                        onSelected: (sel) => setDlgState(() {
                          if (sel) {
                            selectedDays.add(entry[0] as int);
                          } else {
                            selectedDays.remove(entry[0] as int);
                          }
                        }),
                      ),
                  ],
                ),
                TextField(
                  controller: startCtrl,
                  decoration: const InputDecoration(
                    labelText: 'Start Time (HH:MM IST)',
                  ),
                ),
                TextField(
                  controller: endCtrl,
                  decoration: const InputDecoration(
                    labelText: 'End Time (HH:MM IST)',
                  ),
                ),
                TextField(
                  controller: durCtrl,
                  keyboardType: TextInputType.number,
                  decoration: const InputDecoration(
                    labelText: 'Appointment Duration (mins)',
                  ),
                ),
                TextField(
                  controller: maxCtrl,
                  keyboardType: TextInputType.number,
                  decoration: const InputDecoration(
                    labelText: 'Max Patients per Session',
                  ),
                ),
                DropdownButtonFormField<String>(
                  initialValue: bookingMode,
                  decoration: const InputDecoration(labelText: 'Booking Mode'),
                  items: const [
                    DropdownMenuItem(
                      value: 'combined',
                      child: Text('Combined'),
                    ),
                    DropdownMenuItem(
                      value: 'appointment_only',
                      child: Text('Appointment Only'),
                    ),
                    DropdownMenuItem(
                      value: 'walk_in_only',
                      child: Text('Walk-in Only'),
                    ),
                  ],
                  onChanged: (v) =>
                      setDlgState(() => bookingMode = v ?? bookingMode),
                ),
              ],
            ),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(ctx).pop(false),
              child: const Text('Cancel'),
            ),
            ElevatedButton(
              style: ElevatedButton.styleFrom(minimumSize: const Size(0, 40)),
              onPressed: () => Navigator.of(ctx).pop(true),
              child: const Text('Save'),
            ),
          ],
        ),
      ),
    );
    if (saved != true) return;
    try {
      if (isEdit) {
        await apiClient.patch(
          '/merchant/businesses/$_selectedBusinessId/doctor-schedules/${existingRule['id']}',
          data: {
            'weekdays': selectedDays.toList()..sort(),
            'start_time': startCtrl.text.trim(),
            'end_time': endCtrl.text.trim(),
            'slot_duration_mins': int.tryParse(durCtrl.text.trim()) ?? 15,
            'max_patients_per_session': int.tryParse(maxCtrl.text.trim()) ?? 20,
            'booking_mode': bookingMode,
          },
        );
        _snack('Schedule updated.');
      } else {
        await apiClient.post(
          '/merchant/businesses/$_selectedBusinessId/doctor-schedules',
          data: {
            'doctor_location_id': locId,
            'recurrence_type': recType,
            'weekdays': selectedDays.toList()..sort(),
            if (specDateCtrl.text.trim().isNotEmpty)
              'specific_date': specDateCtrl.text.trim(),
            'start_time': startCtrl.text.trim(),
            'end_time': endCtrl.text.trim(),
            'slot_duration_mins': int.tryParse(durCtrl.text.trim()) ?? 15,
            'max_patients_per_session': int.tryParse(maxCtrl.text.trim()) ?? 20,
            'booking_mode': bookingMode,
          },
        );
        _snack('Schedule saved and Asia/Kolkata slots materialized.');
      }
      await _loadBusinessHealthcare(_selectedBusinessId!);
    } catch (e) {
      _snack(
        e is DioException && e.response?.statusCode == 409
            ? 'Schedule conflict detected with another location.'
            : 'Unable to save schedule.',
      );
    }
  }

  Future<void> _showWalkInDialog() async {
    if (_selectedBusinessId == null) return;
    final approvedLocs =
        _doctors.where((d) => d['association_status'] == 'approved').toList();
    if (approvedLocs.isEmpty) {
      _snack('No approved visiting doctors available for walk-in tokens.');
      return;
    }
    String locId = (approvedLocs.first['location_id'] ?? '').toString();
    final nameCtrl = TextEditingController();
    final ageCtrl = TextEditingController(text: 'Adult');
    final reasonCtrl = TextEditingController();

    final saved = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlgState) => AlertDialog(
          title: const Text('Generate Walk-in Token'),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              DropdownButtonFormField<String>(
                initialValue: locId,
                decoration: const InputDecoration(labelText: 'Doctor'),
                items: approvedLocs
                    .map(
                      (d) => DropdownMenuItem<String>(
                        value: (d['location_id'] ?? '').toString(),
                        child: Text((d['doctor_name'] ?? '').toString()),
                      ),
                    )
                    .toList(),
                onChanged: (v) => setDlgState(() => locId = v ?? locId),
              ),
              TextField(
                controller: nameCtrl,
                decoration: const InputDecoration(labelText: 'Patient Name'),
              ),
              TextField(
                controller: ageCtrl,
                decoration: const InputDecoration(labelText: 'Age Band'),
              ),
              TextField(
                controller: reasonCtrl,
                decoration: const InputDecoration(labelText: 'Visit Reason'),
              ),
            ],
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(ctx).pop(false),
              child: const Text('Cancel'),
            ),
            ElevatedButton(
              style: ElevatedButton.styleFrom(minimumSize: const Size(0, 40)),
              onPressed: () => Navigator.of(ctx).pop(true),
              child: const Text('Generate Token'),
            ),
          ],
        ),
      ),
    );
    if (saved != true || nameCtrl.text.trim().isEmpty) return;
    try {
      final res = await apiClient.post(
        '/merchant/businesses/$_selectedBusinessId/appointments/walk-in',
        data: {
          'doctor_location_id': locId,
          'patient_name': nameCtrl.text.trim(),
          'patient_age_band': ageCtrl.text.trim(),
          'visit_reason': reasonCtrl.text.trim(),
        },
      );
      final token = (res.data as Map<String, dynamic>)['data']
              ?['queue_token_number'] ??
          '';
      _snack('Walk-in Token #$token created.');
      setState(() => _tabIndex = 2);
      await _loadBusinessHealthcare(_selectedBusinessId!);
    } catch (_) {
      _snack('Unable to create walk-in token.');
    }
  }

  Future<void> _showExceptionDialog() async {
    if (_selectedBusinessId == null) return;
    final approvedLocs =
        _doctors.where((d) => d['association_status'] == 'approved').toList();
    if (approvedLocs.isEmpty) {
      _snack('No approved visiting doctors available.');
      return;
    }
    String locId = (approvedLocs.first['location_id'] ?? '').toString();
    final now = DateTime.now();
    final dateCtrl = TextEditingController(
      text:
          '${now.year}-${now.month.toString().padLeft(2, '0')}-${now.day.toString().padLeft(2, '0')}',
    );
    String exType = 'unavailable';
    final reasonCtrl = TextEditingController();

    final saved = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlgState) => AlertDialog(
          title: const Text('Doctor Availability Exception'),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              DropdownButtonFormField<String>(
                initialValue: locId,
                decoration: const InputDecoration(labelText: 'Doctor'),
                items: approvedLocs
                    .map(
                      (d) => DropdownMenuItem<String>(
                        value: (d['location_id'] ?? '').toString(),
                        child: Text((d['doctor_name'] ?? '').toString()),
                      ),
                    )
                    .toList(),
                onChanged: (v) => setDlgState(() => locId = v ?? locId),
              ),
              TextField(
                controller: dateCtrl,
                decoration: const InputDecoration(
                  labelText: 'Date (YYYY-MM-DD)',
                ),
              ),
              DropdownButtonFormField<String>(
                initialValue: exType,
                decoration: const InputDecoration(labelText: 'Exception Type'),
                items: const [
                  DropdownMenuItem(
                    value: 'unavailable',
                    child: Text('Doctor Unavailable'),
                  ),
                  DropdownMenuItem(value: 'holiday', child: Text('Holiday')),
                ],
                onChanged: (v) => setDlgState(() => exType = v ?? exType),
              ),
              TextField(
                controller: reasonCtrl,
                decoration: const InputDecoration(labelText: 'Reason'),
              ),
            ],
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(ctx).pop(false),
              child: const Text('Cancel'),
            ),
            ElevatedButton(
              style: ElevatedButton.styleFrom(minimumSize: const Size(0, 40)),
              onPressed: () => Navigator.of(ctx).pop(true),
              child: const Text('Save Exception'),
            ),
          ],
        ),
      ),
    );
    if (saved != true) return;
    try {
      await apiClient.post(
        '/merchant/businesses/$_selectedBusinessId/doctor-exceptions',
        data: {
          'doctor_location_id': locId,
          'exception_date': dateCtrl.text.trim(),
          'exception_type': exType,
          'reason': reasonCtrl.text.trim(),
        },
      );
      _snack('Availability exception saved.');
      await _loadBusinessHealthcare(_selectedBusinessId!);
    } catch (_) {
      _snack('Unable to save exception.');
    }
  }

  @override
  Widget build(BuildContext context) {
    final locale = ref.watch(healthcareLocaleProvider);
    final currentBiz = _businesses.firstWhere(
      (b) => (b['id'] ?? '').toString() == _selectedBusinessId,
      orElse: () => const {'name': 'Merchant Workspace'},
    );
    final approvedDocs = _doctors
        .where((d) => d['association_status'] == 'approved')
        .length;
    final completedCount = _appointments
        .where((a) => a['status'] == 'completed')
        .length;

    return Scaffold(
      backgroundColor: AbashyakaColors.pearlWhite,
      body: Column(
        children: [
          Container(
            width: double.infinity,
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
              right: 16,
              bottom: 18,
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
                    const Expanded(
                      child: Text(
                        'Merchant Workspace',
                        style: TextStyle(
                          color: Color(0xFFB8EFEB),
                          fontSize: 13.5,
                          fontWeight: FontWeight.w600,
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
                      onPressed: () {
                        if (_selectedBusinessId != null) {
                          _loadBusinessHealthcare(_selectedBusinessId!);
                        } else {
                          _loadBusinesses();
                        }
                      },
                      icon: const Icon(
                        Icons.refresh,
                        color: AbashyakaColors.pureWhite,
                      ),
                    ),
                  ],
                ),
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      if (_businesses.length > 1)
                        DropdownButton<String>(
                          value: _selectedBusinessId,
                          dropdownColor: AbashyakaColors.signatureTeal,
                          underline: const SizedBox.shrink(),
                          style: const TextStyle(
                            color: AbashyakaColors.pureWhite,
                            fontSize: 20,
                            fontWeight: FontWeight.w700,
                          ),
                          items: _businesses
                              .map(
                                (b) => DropdownMenuItem<String>(
                                  value: (b['id'] ?? '').toString(),
                                  child: Text((b['name'] ?? '').toString()),
                                ),
                              )
                              .toList(),
                          onChanged: (val) {
                            if (val == null) return;
                            setState(() => _selectedBusinessId = val);
                            _loadBusinessHealthcare(val);
                          },
                        )
                      else
                        Text(
                          (currentBiz['name'] ?? 'Pharmacy & Visiting Doctors')
                              .toString(),
                          style: const TextStyle(
                            color: AbashyakaColors.pureWhite,
                            fontSize: 20,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      const SizedBox(height: 2),
                      Text(
                        HealthcareStrings.t(locale, 'visiting_doctors'),
                        style: const TextStyle(
                          color: Color(0xFFEAF7F7),
                          fontSize: 13,
                        ),
                      ),
                    ],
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
                            const SizedBox(height: 10),
                            ElevatedButton(
                              style: ElevatedButton.styleFrom(
                                minimumSize: const Size(0, 42),
                              ),
                              onPressed: _loadBusinesses,
                              child: const Text('Retry'),
                            ),
                          ],
                        ),
                      )
                    : RefreshIndicator(
                        onRefresh: () => _selectedBusinessId != null
                            ? _loadBusinessHealthcare(_selectedBusinessId!)
                            : _loadBusinesses(),
                        child: ListView(
                          padding: const EdgeInsets.all(16),
                          children: [
                            GridView.count(
                              crossAxisCount: 2,
                              shrinkWrap: true,
                              physics: const NeverScrollableScrollPhysics(),
                              mainAxisSpacing: 10,
                              crossAxisSpacing: 10,
                              childAspectRatio: 2.05,
                              children: [
                                _actionTile(
                                  Icons.person_add_alt_1_outlined,
                                  'Add Doctor',
                                  () => _showDoctorDialog(),
                                ),
                                _actionTile(
                                  Icons.mail_outline,
                                  'Invite Doctor',
                                  _showInviteDoctorDialog,
                                ),
                                _actionTile(
                                  Icons.calendar_month_outlined,
                                  'Create Schedule',
                                  () => _showScheduleDialog(),
                                ),
                                _actionTile(
                                  Icons.confirmation_number_outlined,
                                  'Walk-in Token',
                                  _showWalkInDialog,
                                ),
                                _actionTile(
                                  Icons.event_available_outlined,
                                  'Appointments (${_appointments.length})',
                                  () => setState(() => _tabIndex = 2),
                                ),
                                _actionTile(
                                  Icons.access_time_outlined,
                                  'Doctor Availability',
                                  _showExceptionDialog,
                                ),
                              ],
                            ),
                            const SizedBox(height: 14),
                            GridView.count(
                              crossAxisCount: 2,
                              shrinkWrap: true,
                              physics: const NeverScrollableScrollPhysics(),
                              mainAxisSpacing: 10,
                              crossAxisSpacing: 10,
                              childAspectRatio: 1.9,
                              children: [
                                _kpiCard('Visiting doctors', approvedDocs),
                                _kpiCard('Active schedules', _schedules.length),
                                _kpiCard('Appointments', _appointments.length),
                                _kpiCard('Completed', completedCount),
                              ],
                            ),
                            const SizedBox(height: 14),
                            Row(
                              children: [
                                _segTab('Visiting Doctors', 0),
                                const SizedBox(width: 8),
                                _segTab('Schedules', 1),
                                const SizedBox(width: 8),
                                _segTab('Appointments', 2),
                              ],
                            ),
                            const SizedBox(height: 14),
                            if (_tabIndex == 0) ...[
                              if (_doctors.isEmpty)
                                const Padding(
                                  padding: EdgeInsets.all(16),
                                  child: Text(
                                    'No visiting doctors yet. Use Add Doctor or Invite Doctor above.',
                                  ),
                                )
                              else
                                ..._doctors.map((d) {
                                  final docId =
                                      (d['doctor_id'] ?? '').toString();
                                  final name =
                                      (d['doctor_name'] ?? '').toString();
                                  final photoUrl =
                                      (d['profile_photo_url'] ?? '').toString();
                                  final createdByMe = d['created_by_me'] == true;
                                  final booked =
                                      (d['today_booked_count'] as num? ?? 0)
                                          .toInt();
                                  final cap =
                                      (d['today_capacity'] as num? ?? 0)
                                          .toInt();
                                  final available =
                                      cap > booked ? cap - booked : 0;
                                  return Container(
                                    margin: const EdgeInsets.only(bottom: 10),
                                    padding: const EdgeInsets.all(14),
                                    decoration: BoxDecoration(
                                      color: AbashyakaColors.pureWhite,
                                      borderRadius: BorderRadius.circular(14),
                                      border: Border.all(
                                        color: const Color(0xFFDCE8E8),
                                      ),
                                    ),
                                    child: Column(
                                      crossAxisAlignment:
                                          CrossAxisAlignment.start,
                                      children: [
                                        Row(
                                          children: [
                                            CircleAvatar(
                                              radius: 20,
                                              backgroundColor:
                                                  const Color(0xFFE6F4F4),
                                              backgroundImage:
                                                  photoUrl.isNotEmpty
                                                      ? NetworkImage(photoUrl)
                                                      : null,
                                              child: photoUrl.isEmpty
                                                  ? const Icon(
                                                      Icons
                                                          .medical_services_outlined,
                                                      color: AbashyakaColors
                                                          .metallicTeal,
                                                    )
                                                  : null,
                                            ),
                                            const SizedBox(width: 12),
                                            Expanded(
                                              child: Column(
                                                crossAxisAlignment:
                                                    CrossAxisAlignment.start,
                                                children: [
                                                  Text(
                                                    name,
                                                    style: const TextStyle(
                                                      fontWeight:
                                                          FontWeight.w700,
                                                      color: Color(0xFF102A33),
                                                    ),
                                                  ),
                                                  Text(
                                                    '${d['specialization_name_en'] ?? ''} · ${d['association_status'] ?? ''}',
                                                    style: const TextStyle(
                                                      fontSize: 12.5,
                                                      color: Color(0xFF607680),
                                                    ),
                                                  ),
                                                ],
                                              ),
                                            ),
                                          ],
                                        ),
                                        if (cap > 0) ...[
                                          const SizedBox(height: 10),
                                          Row(
                                            mainAxisAlignment:
                                                MainAxisAlignment.spaceBetween,
                                            children: [
                                              Text(
                                                'Booked: $booked / $cap',
                                                style: const TextStyle(
                                                  fontSize: 12,
                                                  fontWeight: FontWeight.w600,
                                                  color: Color(0xFF102A33),
                                                ),
                                              ),
                                              Text(
                                                'Available: $available',
                                                style: const TextStyle(
                                                  fontSize: 12,
                                                  fontWeight: FontWeight.w600,
                                                  color: AbashyakaColors
                                                      .signatureTeal,
                                                ),
                                              ),
                                            ],
                                          ),
                                          const SizedBox(height: 4),
                                          LinearProgressIndicator(
                                            value: cap > 0
                                                ? (booked / cap).clamp(0.0, 1.0)
                                                : 0.0,
                                            backgroundColor:
                                                const Color(0xFFE6EFEF),
                                            color:
                                                AbashyakaColors.signatureTeal,
                                          ),
                                        ],
                                        const SizedBox(height: 10),
                                        Wrap(
                                          spacing: 8,
                                          runSpacing: 6,
                                          children: [
                                            if (createdByMe) ...[
                                              OutlinedButton(
                                                style: OutlinedButton.styleFrom(
                                                  minimumSize:
                                                      const Size(0, 36),
                                                  padding: const EdgeInsets
                                                      .symmetric(
                                                    horizontal: 14,
                                                  ),
                                                ),
                                                onPressed: () =>
                                                    _showDoctorDialog(
                                                  existing: d,
                                                ),
                                                child: const Text('Edit'),
                                              ),
                                              OutlinedButton(
                                                style: OutlinedButton.styleFrom(
                                                  minimumSize:
                                                      const Size(0, 36),
                                                  padding: const EdgeInsets
                                                      .symmetric(
                                                    horizontal: 14,
                                                  ),
                                                ),
                                                onPressed: () =>
                                                    _uploadDoctorPhoto(docId),
                                                child: const Text('Photo'),
                                              ),
                                            ],
                                            OutlinedButton(
                                              style: OutlinedButton.styleFrom(
                                                minimumSize: const Size(0, 36),
                                                padding:
                                                    const EdgeInsets.symmetric(
                                                  horizontal: 14,
                                                ),
                                              ),
                                              onPressed: () =>
                                                  _deleteDoctor(docId, name),
                                              child: const Text('Remove'),
                                            ),
                                          ],
                                        ),
                                      ],
                                    ),
                                  );
                                }),
                            ] else if (_tabIndex == 1) ...[
                              if (_schedules.isEmpty)
                                const Padding(
                                  padding: EdgeInsets.all(16),
                                  child: Text('No consultation schedules yet.'),
                                )
                              else
                                ..._schedules.map(
                                  (s) => Container(
                                    margin: const EdgeInsets.only(bottom: 10),
                                    padding: const EdgeInsets.all(14),
                                    decoration: BoxDecoration(
                                      color: AbashyakaColors.pureWhite,
                                      borderRadius: BorderRadius.circular(14),
                                      border: Border.all(
                                        color: const Color(0xFFDCE8E8),
                                      ),
                                    ),
                                    child: Row(
                                      children: [
                                        const Icon(
                                          Icons.calendar_month_outlined,
                                          color: AbashyakaColors.metallicTeal,
                                        ),
                                        const SizedBox(width: 12),
                                        Expanded(
                                          child: Column(
                                            crossAxisAlignment:
                                                CrossAxisAlignment.start,
                                            children: [
                                              Text(
                                                (s['doctor_name'] ?? '')
                                                    .toString(),
                                                style: const TextStyle(
                                                  fontWeight: FontWeight.w700,
                                                  color: Color(0xFF102A33),
                                                ),
                                              ),
                                              Text(
                                                '${s['recurrence_type']} · ${s['start_time']} - ${s['end_time']} IST · ${s['slot_duration_mins']}m',
                                                style: const TextStyle(
                                                  fontSize: 12.5,
                                                  color: Color(0xFF607680),
                                                ),
                                              ),
                                            ],
                                          ),
                                        ),
                                        OutlinedButton(
                                          style: OutlinedButton.styleFrom(
                                            minimumSize: const Size(0, 36),
                                            padding: const EdgeInsets.symmetric(
                                              horizontal: 12,
                                            ),
                                          ),
                                          onPressed: () => _showScheduleDialog(
                                            existingRule: s,
                                          ),
                                          child: const Text('Edit'),
                                        ),
                                      ],
                                    ),
                                  ),
                                ),
                            ] else ...[
                              if (_appointments.isEmpty)
                                const Padding(
                                  padding: EdgeInsets.all(16),
                                  child: Text('No appointments yet.'),
                                )
                              else
                                ..._appointments.map((ap) {
                                  final id = (ap['id'] ?? '').toString();
                                  final st = (ap['status'] ?? '').toString();
                                  final token = ap['queue_token_number'];
                                  return Container(
                                    margin: const EdgeInsets.only(bottom: 10),
                                    padding: const EdgeInsets.all(14),
                                    decoration: BoxDecoration(
                                      color: AbashyakaColors.pureWhite,
                                      borderRadius: BorderRadius.circular(14),
                                      border: Border.all(
                                        color: const Color(0xFFDCE8E8),
                                      ),
                                    ),
                                    child: Column(
                                      crossAxisAlignment:
                                          CrossAxisAlignment.start,
                                      children: [
                                        Text(
                                          '${token != null ? '#$token · ' : ''}${ap['patient_name'] ?? 'Patient'} · ${ap['doctor_name'] ?? ''}',
                                          style: const TextStyle(
                                            fontWeight: FontWeight.w700,
                                            color: Color(0xFF102A33),
                                          ),
                                        ),
                                        Text(
                                          '${ap['local_date_label'] ?? 'Walk-in'} · $st',
                                          style: const TextStyle(
                                            fontSize: 12.5,
                                            color: Color(0xFF607680),
                                          ),
                                        ),
                                        const SizedBox(height: 8),
                                        Wrap(
                                          spacing: 8,
                                          children: [
                                            if (st == 'requested') ...[
                                              ElevatedButton(
                                                style: ElevatedButton.styleFrom(
                                                  minimumSize:
                                                      const Size(0, 40),
                                                ),
                                                onPressed: () => _updateStatus(
                                                  id,
                                                  'accepted',
                                                ),
                                                child: const Text('Accept'),
                                              ),
                                              OutlinedButton(
                                                style: OutlinedButton.styleFrom(
                                                  minimumSize:
                                                      const Size(0, 40),
                                                  padding: const EdgeInsets
                                                      .symmetric(
                                                    horizontal: 14,
                                                  ),
                                                ),
                                                onPressed: () => _updateStatus(
                                                  id,
                                                  'rejected',
                                                ),
                                                child: const Text('Reject'),
                                              ),
                                            ],
                                            if (st == 'accepted' ||
                                                st == 'rescheduled')
                                              ElevatedButton(
                                                style: ElevatedButton.styleFrom(
                                                  minimumSize:
                                                      const Size(0, 40),
                                                ),
                                                onPressed: () => _updateStatus(
                                                  id,
                                                  'checked_in',
                                                ),
                                                child: const Text('Check In'),
                                              ),
                                            if (st == 'checked_in')
                                              ElevatedButton(
                                                style: ElevatedButton.styleFrom(
                                                  minimumSize:
                                                      const Size(0, 40),
                                                ),
                                                onPressed: () => _updateStatus(
                                                  id,
                                                  'in_progress',
                                                ),
                                                child: const Text('Start'),
                                              ),
                                            if (st == 'in_progress') ...[
                                              ElevatedButton(
                                                style: ElevatedButton.styleFrom(
                                                  minimumSize:
                                                      const Size(0, 40),
                                                ),
                                                onPressed: () => _updateStatus(
                                                  id,
                                                  'completed',
                                                ),
                                                child: const Text('Complete'),
                                              ),
                                              OutlinedButton(
                                                style: OutlinedButton.styleFrom(
                                                  minimumSize:
                                                      const Size(0, 40),
                                                  padding: const EdgeInsets
                                                      .symmetric(
                                                    horizontal: 14,
                                                  ),
                                                ),
                                                onPressed: () => _updateStatus(
                                                  id,
                                                  'no_show',
                                                ),
                                                child: const Text('No-show'),
                                              ),
                                            ],
                                          ],
                                        ),
                                      ],
                                    ),
                                  );
                                }),
                            ],
                          ],
                        ),
                      ),
          ),
        ],
      ),
    );
  }

  Widget _actionTile(IconData icon, String label, VoidCallback onTap) {
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(14),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
        decoration: BoxDecoration(
          color: AbashyakaColors.pureWhite,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: const Color(0xFFDCE8E8)),
        ),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(icon, color: AbashyakaColors.signatureTeal, size: 22),
            const SizedBox(height: 6),
            Text(
              label,
              textAlign: TextAlign.center,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                fontSize: 12.5,
                fontWeight: FontWeight.w600,
                color: Color(0xFF102A33),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _kpiCard(String label, int value) {
    return Container(
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: AbashyakaColors.pureWhite,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: const Color(0xFFDCE8E8)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Text(
            label,
            style: const TextStyle(fontSize: 12, color: Color(0xFF607680)),
          ),
          const SizedBox(height: 4),
          Text(
            '$value',
            style: const TextStyle(
              fontSize: 22,
              fontWeight: FontWeight.w700,
              color: AbashyakaColors.signatureTeal,
            ),
          ),
        ],
      ),
    );
  }

  Widget _segTab(String label, int idx) {
    final selected = _tabIndex == idx;
    return Expanded(
      child: InkWell(
        onTap: () => setState(() => _tabIndex = idx),
        borderRadius: BorderRadius.circular(12),
        child: Container(
          padding: const EdgeInsets.symmetric(vertical: 10),
          alignment: Alignment.center,
          decoration: BoxDecoration(
            color: selected
                ? AbashyakaColors.signatureTeal
                : AbashyakaColors.pureWhite,
            borderRadius: BorderRadius.circular(12),
            border: Border.all(color: const Color(0xFFDCE8E8)),
          ),
          child: Text(
            label,
            style: TextStyle(
              fontSize: 12.5,
              fontWeight: FontWeight.w600,
              color: selected
                  ? AbashyakaColors.pureWhite
                  : AbashyakaColors.metallicTeal,
            ),
          ),
        ),
      ),
    );
  }
}
