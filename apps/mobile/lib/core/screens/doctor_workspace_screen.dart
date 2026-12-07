import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_colors.dart';
import 'package:image_picker/image_picker.dart';

class DoctorWorkspaceScreen extends ConsumerStatefulWidget {
  const DoctorWorkspaceScreen({super.key});

  @override
  ConsumerState<DoctorWorkspaceScreen> createState() =>
      _DoctorWorkspaceScreenState();
}

class _DoctorWorkspaceScreenState extends ConsumerState<DoctorWorkspaceScreen> {
  bool _loading = true;
  String? _error;
  Map<String, dynamic>? _profile;
  List<Map<String, dynamic>> _locations = const [];
  List<Map<String, dynamic>> _schedules = const [];
  List<Map<String, dynamic>> _appointments = const [];
  String _activeSection = 'overview';

  @override
  void initState() {
    super.initState();
    _loadAll();
  }

  Future<void> _loadAll() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final results = await Future.wait([
        apiClient.get('/doctor/me/profile'),
        apiClient.get('/doctor/me/locations'),
        apiClient.get('/doctor/me/schedules'),
        apiClient.get('/doctor/me/appointments'),
      ]);
      if (!mounted) return;
      setState(() {
        _profile = Map<String, dynamic>.from(
          (results[0].data as Map<String, dynamic>)['data'] as Map,
        );
        _locations =
            ((results[1].data as Map<String, dynamic>)['data'] as List<dynamic>? ??
                    const [])
                .cast<Map<String, dynamic>>();
        _schedules =
            ((results[2].data as Map<String, dynamic>)['data'] as List<dynamic>? ??
                    const [])
                .cast<Map<String, dynamic>>();
        _appointments =
            ((results[3].data as Map<String, dynamic>)['data'] as List<dynamic>? ??
                    const [])
                .cast<Map<String, dynamic>>();
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _error = 'No verified or linked doctor profile found for this account.';
        _loading = false;
      });
    }
  }

  Future<void> _uploadPhoto() async {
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
      await apiClient.post('/doctor/me/photo', data: form);
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Profile photo updated.')),
      );
      await _loadAll();
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Unable to upload profile photo.')),
      );
    }
  }

  Future<void> _removePhoto() async {
    try {
      await apiClient.delete('/doctor/me/photo');
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Profile photo removed.')),
      );
      await _loadAll();
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Unable to remove profile photo.')),
      );
    }
  }

  Future<void> _respondInvitation(String locId, String action) async {
    try {
      await apiClient.post(
        '/doctor/me/associations/$locId/respond',
        data: {'action': action},
      );
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            action == 'accept'
                ? 'Association accepted and queued for Admin approval.'
                : 'Association invitation declined.',
          ),
        ),
      );
      await _loadAll();
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Unable to update invitation.')),
      );
    }
  }

  Future<void> _updateAppointmentStatus(String reqId, String status) async {
    try {
      await apiClient.patch(
        '/doctor/me/appointments/$reqId/status',
        data: {'status': status},
      );
      await _loadAll();
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Unable to update appointment status.')),
      );
    }
  }

  Future<void> _editProfileDialog() async {
    final p = _profile;
    if (p == null) return;
    final bioCtrl = TextEditingController(text: (p['bio'] ?? '').toString());
    final expCtrl = TextEditingController(
      text: (p['experience_years'] ?? '').toString(),
    );
    final langsCtrl = TextEditingController(
      text: ((p['languages_spoken'] as List<dynamic>? ?? const ['English', 'Odia'])
          .join(', ')),
    );
    String opStatus = (p['operational_status'] ?? 'active').toString();
    if (opStatus != 'active' && opStatus != 'unavailable') {
      opStatus = 'active';
    }

    final saved = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlgState) => AlertDialog(
          title: const Text('My Professional Profile'),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  '${p['full_name']} (${p['qualifications']})\nReg: ${p['registration_number']} · ${p['registration_authority']}',
                  style: const TextStyle(
                    fontSize: 12,
                    color: Color(0xFF607680),
                  ),
                ),
                const SizedBox(height: 6),
                const Text(
                  'Verified credentials are locked by Admin.',
                  style: TextStyle(fontSize: 11.5, color: Color(0xFF92400E)),
                ),
                const SizedBox(height: 10),
                DropdownButtonFormField<String>(
                  initialValue: opStatus,
                  decoration: const InputDecoration(
                    labelText: 'Operational Status',
                  ),
                  items: const [
                    DropdownMenuItem(value: 'active', child: Text('Active')),
                    DropdownMenuItem(
                      value: 'unavailable',
                      child: Text('Temporarily Unavailable'),
                    ),
                  ],
                  onChanged: (v) =>
                      setDlgState(() => opStatus = v ?? opStatus),
                ),
                TextField(
                  controller: expCtrl,
                  keyboardType: TextInputType.number,
                  decoration: const InputDecoration(
                    labelText: 'Experience (years)',
                  ),
                ),
                TextField(
                  controller: langsCtrl,
                  decoration: const InputDecoration(
                    labelText: 'Languages (comma separated)',
                  ),
                ),
                TextField(
                  controller: bioCtrl,
                  maxLines: 3,
                  decoration: const InputDecoration(labelText: 'Bio'),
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
      final langs = langsCtrl.text
          .split(',')
          .map((e) => e.trim())
          .where((e) => e.isNotEmpty)
          .toList();
      await apiClient.patch(
        '/doctor/me/profile',
        data: {
          'bio': bioCtrl.text.trim(),
          'operational_status': opStatus,
          if (int.tryParse(expCtrl.text.trim()) != null)
            'experience_years': int.parse(expCtrl.text.trim()),
          if (langs.isNotEmpty) 'languages_spoken': langs,
        },
      );
      await _loadAll();
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Unable to update profile.')),
      );
    }
  }

  Future<void> _createScheduleDialog() async {
    final approvedLocs = _locations
        .where((l) => l['association_status'] == 'approved')
        .toList();
    if (approvedLocs.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('No approved consultation locations available yet.'),
        ),
      );
      return;
    }
    String locId = (approvedLocs.first['location_id'] ?? '').toString();
    String recType = 'weekly';
    final selectedDays = <int>{1, 3, 5};
    final startCtrl = TextEditingController(text: '16:00');
    final endCtrl = TextEditingController(text: '19:00');
    final durCtrl = TextEditingController(text: '15');
    String bookingMode = 'combined';

    final saved = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlgState) => AlertDialog(
          title: const Text('Create Consultation Schedule'),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                DropdownButtonFormField<String>(
                  initialValue: locId,
                  decoration: const InputDecoration(labelText: 'Location'),
                  items: approvedLocs
                      .map(
                        (l) => DropdownMenuItem<String>(
                          value: (l['location_id'] ?? '').toString(),
                          child: Text((l['business_name'] ?? '').toString()),
                        ),
                      )
                      .toList(),
                  onChanged: (v) => setDlgState(() => locId = v ?? locId),
                ),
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
                  ],
                  onChanged: (v) => setDlgState(() => recType = v ?? recType),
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
                    labelText: 'Slot Duration (mins)',
                  ),
                ),
                DropdownButtonFormField<String>(
                  initialValue: bookingMode,
                  decoration: const InputDecoration(labelText: 'Booking Mode'),
                  items: const [
                    DropdownMenuItem(
                      value: 'combined',
                      child: Text('Combined (Walk-in & Appointment)'),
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
              child: const Text('Save Schedule'),
            ),
          ],
        ),
      ),
    );
    if (saved != true) return;
    try {
      await apiClient.post(
        '/doctor/me/schedules',
        data: {
          'doctor_location_id': locId,
          'recurrence_type': recType,
          'weekdays': selectedDays.toList()..sort(),
          'start_time': startCtrl.text.trim(),
          'end_time': endCtrl.text.trim(),
          'slot_duration_mins': int.tryParse(durCtrl.text.trim()) ?? 15,
          'booking_mode': bookingMode,
        },
      );
      await _loadAll();
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            e is DioException && e.response?.statusCode == 409
                ? 'Schedule conflict detected across locations.'
                : 'Unable to create schedule.',
          ),
        ),
      );
    }
  }

  Future<void> _unavailabilityDialog() async {
    final approvedLocs = _locations
        .where((l) => l['association_status'] == 'approved')
        .toList();
    if (approvedLocs.isEmpty) return;
    String locId = (approvedLocs.first['location_id'] ?? '').toString();
    final now = DateTime.now();
    final dateCtrl = TextEditingController(
      text:
          '${now.year}-${now.month.toString().padLeft(2, '0')}-${now.day.toString().padLeft(2, '0')}',
    );
    final reasonCtrl = TextEditingController();
    final saved = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlgState) => AlertDialog(
          title: const Text('Temporary Unavailability'),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              DropdownButtonFormField<String>(
                initialValue: locId,
                decoration: const InputDecoration(labelText: 'Location'),
                items: approvedLocs
                    .map(
                      (l) => DropdownMenuItem<String>(
                        value: (l['location_id'] ?? '').toString(),
                        child: Text((l['business_name'] ?? '').toString()),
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
              child: const Text('Mark Unavailable'),
            ),
          ],
        ),
      ),
    );
    if (saved != true) return;
    try {
      await apiClient.post(
        '/doctor/me/schedule-exceptions',
        data: {
          'doctor_location_id': locId,
          'exception_date': dateCtrl.text.trim(),
          'exception_type': 'unavailable',
          'reason': reasonCtrl.text.trim(),
        },
      );
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Marked unavailable for selected date.')),
      );
      await _loadAll();
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Unable to mark unavailability.')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = _profile;
    final photoUrl = (p?['profile_photo_url'] ?? '').toString();
    final approvedLocs =
        _locations.where((l) => l['association_status'] == 'approved').length;
    final pendingInvites = _locations
        .where((l) => l['association_status'] == 'pending_doctor_consent')
        .toList();
    final activeAppts = _appointments
        .where(
          (a) =>
              a['status'] == 'requested' ||
              a['status'] == 'accepted' ||
              a['status'] == 'checked_in' ||
              a['status'] == 'in_progress' ||
              a['status'] == 'rescheduled',
        )
        .toList();
    final historyAppts = _appointments
        .where(
          (a) =>
              a['status'] == 'completed' ||
              a['status'] == 'cancelled' ||
              a['status'] == 'rejected' ||
              a['status'] == 'no_show' ||
              a['status'] == 'doctor_unavailable',
        )
        .toList();
    final completedCount =
        _appointments.where((a) => a['status'] == 'completed').length;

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
                        'Doctor Workspace',
                        style: TextStyle(
                          color: AbashyakaColors.pureWhite,
                          fontSize: 18,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                    IconButton(
                      onPressed: _loadAll,
                      icon: const Icon(
                        Icons.refresh,
                        color: AbashyakaColors.pureWhite,
                      ),
                    ),
                  ],
                ),
                if (p != null)
                  Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 10),
                    child: Row(
                      children: [
                        CircleAvatar(
                          radius: 26,
                          backgroundColor: const Color(0xFF1F6E75),
                          backgroundImage: photoUrl.isNotEmpty
                              ? NetworkImage(photoUrl)
                              : null,
                          child: photoUrl.isEmpty
                              ? const Icon(
                                  Icons.medical_services_outlined,
                                  color: AbashyakaColors.pureWhite,
                                )
                              : null,
                        ),
                        const SizedBox(width: 12),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                (p['full_name'] ?? '').toString(),
                                style: const TextStyle(
                                  color: AbashyakaColors.pureWhite,
                                  fontSize: 17,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                              Text(
                                (p['qualifications'] ?? '').toString(),
                                style: const TextStyle(
                                  color: Color(0xFFEAF7F7),
                                  fontSize: 12.5,
                                ),
                              ),
                              const SizedBox(height: 3),
                              Row(
                                children: [
                                  const Icon(
                                    Icons.verified_outlined,
                                    size: 14,
                                    color: Color(0xFFB8EFEB),
                                  ),
                                  const SizedBox(width: 4),
                                  Text(
                                    p['verification_status'] == 'verified'
                                        ? 'Verified profile · ${p['operational_status']}'
                                        : '${p['verification_status']}',
                                    style: const TextStyle(
                                      color: Color(0xFFB8EFEB),
                                      fontSize: 12,
                                      fontWeight: FontWeight.w600,
                                    ),
                                  ),
                                ],
                              ),
                            ],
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
                        child: Padding(
                          padding: const EdgeInsets.all(24),
                          child: Column(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Text(_error!, textAlign: TextAlign.center),
                              const SizedBox(height: 12),
                              ElevatedButton(
                                style: ElevatedButton.styleFrom(
                                  minimumSize: const Size(0, 42),
                                ),
                                onPressed: _loadAll,
                                child: const Text('Retry'),
                              ),
                            ],
                          ),
                        ),
                      )
                    : RefreshIndicator(
                        onRefresh: _loadAll,
                        child: ListView(
                          padding: const EdgeInsets.all(16),
                          children: [
                            GridView.count(
                              crossAxisCount: 2,
                              shrinkWrap: true,
                              physics: const NeverScrollableScrollPhysics(),
                              mainAxisSpacing: 10,
                              crossAxisSpacing: 10,
                              childAspectRatio: 1.75,
                              children: [
                                _kpiCard(
                                  "Active appointments",
                                  activeAppts.length,
                                ),
                                _kpiCard('Consultation locations', approvedLocs),
                                _kpiCard(
                                  'Pending invitations',
                                  pendingInvites.length,
                                ),
                                _kpiCard('Completed', completedCount),
                              ],
                            ),
                            const SizedBox(height: 14),
                            if (_schedules.isNotEmpty) ...[
                              const Text(
                                "Today's schedule",
                                style: TextStyle(
                                  fontSize: 15,
                                  fontWeight: FontWeight.w700,
                                  color: Color(0xFF102A33),
                                ),
                              ),
                              const SizedBox(height: 8),
                              Container(
                                padding: const EdgeInsets.all(14),
                                decoration: BoxDecoration(
                                  color: AbashyakaColors.pureWhite,
                                  borderRadius: BorderRadius.circular(14),
                                  border: Border.all(
                                    color: const Color(0xFFDCE8E8),
                                  ),
                                ),
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(
                                      (_schedules.first['business_name'] ?? '')
                                          .toString(),
                                      style: const TextStyle(
                                        fontWeight: FontWeight.w700,
                                        color: Color(0xFF102A33),
                                      ),
                                    ),
                                    Text(
                                      '${_schedules.first['start_time']} – ${_schedules.first['end_time']} IST · ${activeAppts.length} active appointments',
                                      style: const TextStyle(
                                        fontSize: 12.5,
                                        color: AbashyakaColors.signatureTeal,
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                              const SizedBox(height: 14),
                            ],
                            _menuTile(
                              Icons.person_outline,
                              'My Professional Profile',
                              'Edit bio, languages & photo',
                              () => setState(() => _activeSection = 'profile'),
                            ),
                            _menuTile(
                              Icons.local_hospital_outlined,
                              'Consultation Locations ($approvedLocs)',
                              'Approved clinics & pharmacies',
                              () => setState(() => _activeSection = 'locations'),
                            ),
                            _menuTile(
                              Icons.mail_outline,
                              'Pharmacy Invitations (${pendingInvites.length})',
                              'Accept or decline location consent',
                              () =>
                                  setState(() => _activeSection = 'invitations'),
                            ),
                            _menuTile(
                              Icons.calendar_month_outlined,
                              'Manage Schedules (${_schedules.length})',
                              'Add or view recurring schedules',
                              () => setState(() => _activeSection = 'schedules'),
                            ),
                            _menuTile(
                              Icons.event_available_outlined,
                              'Appointments (${activeAppts.length})',
                              'Accept, check in & complete visits',
                              () =>
                                  setState(() => _activeSection = 'appointments'),
                            ),
                            _menuTile(
                              Icons.event_busy_outlined,
                              'Temporary Unavailability',
                              'Mark leave dates or unavailable status',
                              _unavailabilityDialog,
                            ),
                            _menuTile(
                              Icons.history_outlined,
                              'Consultation History (${historyAppts.length})',
                              'Completed & past visits',
                              () => setState(() => _activeSection = 'history'),
                            ),
                            const SizedBox(height: 12),
                            if (_activeSection == 'profile') ...[
                              _sectionCard(
                                title: 'Profile Actions',
                                child: Wrap(
                                  spacing: 8,
                                  runSpacing: 8,
                                  children: [
                                    ElevatedButton(
                                      style: ElevatedButton.styleFrom(
                                        minimumSize: const Size(0, 40),
                                      ),
                                      onPressed: _editProfileDialog,
                                      child: const Text('Edit Profile'),
                                    ),
                                    OutlinedButton(
                                      style: OutlinedButton.styleFrom(
                                        minimumSize: const Size(0, 40),
                                      ),
                                      onPressed: _uploadPhoto,
                                      child: const Text('Upload Photo'),
                                    ),
                                    if (photoUrl.isNotEmpty)
                                      OutlinedButton(
                                        style: OutlinedButton.styleFrom(
                                          minimumSize: const Size(0, 40),
                                        ),
                                        onPressed: _removePhoto,
                                        child: const Text('Remove Photo'),
                                      ),
                                  ],
                                ),
                              ),
                            ] else if (_activeSection == 'locations') ...[
                              ..._locations.map(
                                (l) => _sectionCard(
                                  title: (l['business_name'] ?? '').toString(),
                                  subtitle:
                                      '${l['locality']}, ${l['city']} · ${l['association_status']} · ₹${((l['consultation_fee_minor'] as num? ?? 0) / 100).round()}',
                                ),
                              ),
                            ] else if (_activeSection == 'invitations') ...[
                              if (pendingInvites.isEmpty)
                                const Text('No pending pharmacy invitations.')
                              else
                                ...pendingInvites.map(
                                  (inv) => _sectionCard(
                                    title:
                                        (inv['business_name'] ?? '').toString(),
                                    subtitle:
                                        '${inv['locality']} · Fee ₹${((inv['consultation_fee_minor'] as num? ?? 0) / 100).round()}',
                                    child: Row(
                                      children: [
                                        ElevatedButton(
                                          style: ElevatedButton.styleFrom(
                                            minimumSize: const Size(0, 38),
                                          ),
                                          onPressed: () => _respondInvitation(
                                            (inv['location_id'] ?? '')
                                                .toString(),
                                            'accept',
                                          ),
                                          child: const Text('Accept'),
                                        ),
                                        const SizedBox(width: 8),
                                        OutlinedButton(
                                          style: OutlinedButton.styleFrom(
                                            minimumSize: const Size(0, 38),
                                          ),
                                          onPressed: () => _respondInvitation(
                                            (inv['location_id'] ?? '')
                                                .toString(),
                                            'reject',
                                          ),
                                          child: const Text('Decline'),
                                        ),
                                      ],
                                    ),
                                  ),
                                ),
                            ] else if (_activeSection == 'schedules') ...[
                              ElevatedButton.icon(
                                style: ElevatedButton.styleFrom(
                                  minimumSize: const Size(0, 42),
                                ),
                                onPressed: _createScheduleDialog,
                                icon: const Icon(Icons.add),
                                label: const Text('New Schedule Rule'),
                              ),
                              const SizedBox(height: 10),
                              ..._schedules.map(
                                (s) => _sectionCard(
                                  title: (s['business_name'] ?? '').toString(),
                                  subtitle:
                                      '${s['recurrence_type']} · ${s['start_time']}–${s['end_time']} IST (${s['booking_mode']})',
                                ),
                              ),
                            ] else if (_activeSection == 'appointments') ...[
                              if (activeAppts.isEmpty)
                                const Text('No active appointments.')
                              else
                                ...activeAppts.map((ap) {
                                  final id = (ap['id'] ?? '').toString();
                                  final st = (ap['status'] ?? '').toString();
                                  return _sectionCard(
                                    title:
                                        '${ap['patient_name'] ?? 'Patient'} · ${ap['business_name']}',
                                    subtitle:
                                        '${ap['local_date_label'] ?? 'Walk-in'} · $st',
                                    child: Wrap(
                                      spacing: 8,
                                      children: [
                                        if (st == 'requested') ...[
                                          ElevatedButton(
                                            style: ElevatedButton.styleFrom(
                                              minimumSize: const Size(0, 36),
                                            ),
                                            onPressed: () =>
                                                _updateAppointmentStatus(
                                              id,
                                              'accepted',
                                            ),
                                            child: const Text('Accept'),
                                          ),
                                          OutlinedButton(
                                            style: OutlinedButton.styleFrom(
                                              minimumSize: const Size(0, 36),
                                            ),
                                            onPressed: () =>
                                                _updateAppointmentStatus(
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
                                              minimumSize: const Size(0, 36),
                                            ),
                                            onPressed: () =>
                                                _updateAppointmentStatus(
                                              id,
                                              'checked_in',
                                            ),
                                            child: const Text('Check In'),
                                          ),
                                        if (st == 'checked_in')
                                          ElevatedButton(
                                            style: ElevatedButton.styleFrom(
                                              minimumSize: const Size(0, 36),
                                            ),
                                            onPressed: () =>
                                                _updateAppointmentStatus(
                                              id,
                                              'in_progress',
                                            ),
                                            child: const Text('Start'),
                                          ),
                                        if (st == 'in_progress')
                                          ElevatedButton(
                                            style: ElevatedButton.styleFrom(
                                              minimumSize: const Size(0, 36),
                                            ),
                                            onPressed: () =>
                                                _updateAppointmentStatus(
                                              id,
                                              'completed',
                                            ),
                                            child: const Text('Complete'),
                                          ),
                                      ],
                                    ),
                                  );
                                }),
                            ] else if (_activeSection == 'history') ...[
                              if (historyAppts.isEmpty)
                                const Text('No consultation history yet.')
                              else
                                ...historyAppts.map(
                                  (ap) => _sectionCard(
                                    title:
                                        '${ap['patient_name'] ?? 'Patient'} · ${ap['business_name']}',
                                    subtitle:
                                        '${ap['local_date_label'] ?? 'Walk-in'} · ${ap['status']}',
                                  ),
                                ),
                            ],
                          ],
                        ),
                      ),
          ),
        ],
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

  Widget _menuTile(
    IconData icon,
    String title,
    String subtitle,
    VoidCallback onTap,
  ) {
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(14),
      child: Container(
        margin: const EdgeInsets.only(bottom: 8),
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
        decoration: BoxDecoration(
          color: AbashyakaColors.pureWhite,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: const Color(0xFFDCE8E8)),
        ),
        child: Row(
          children: [
            Icon(icon, color: AbashyakaColors.signatureTeal, size: 20),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    title,
                    style: const TextStyle(
                      fontWeight: FontWeight.w600,
                      color: Color(0xFF102A33),
                    ),
                  ),
                  Text(
                    subtitle,
                    style: const TextStyle(
                      fontSize: 11.5,
                      color: Color(0xFF607680),
                    ),
                  ),
                ],
              ),
            ),
            const Icon(Icons.chevron_right, color: Color(0xFF8AA0A8)),
          ],
        ),
      ),
    );
  }

  Widget _sectionCard({
    required String title,
    String? subtitle,
    Widget? child,
  }) {
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: AbashyakaColors.pureWhite,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: const Color(0xFFDCE8E8)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: const TextStyle(
              fontWeight: FontWeight.w700,
              color: Color(0xFF102A33),
            ),
          ),
          if (subtitle != null) ...[
            const SizedBox(height: 2),
            Text(
              subtitle,
              style: const TextStyle(fontSize: 12.5, color: Color(0xFF607680)),
            ),
          ],
          if (child != null) ...[
            const SizedBox(height: 10),
            child,
          ],
        ],
      ),
    );
  }
}
