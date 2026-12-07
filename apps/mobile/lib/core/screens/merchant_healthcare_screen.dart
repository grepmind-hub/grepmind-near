import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_colors.dart';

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

  Future<void> _updateStatus(String reqId, String status) async {
    if (_selectedBusinessId == null) return;
    try {
      await apiClient.patch(
        '/merchant/businesses/$_selectedBusinessId/appointments/$reqId/status',
        data: {'status': status},
      );
      await _loadBusinessHealthcare(_selectedBusinessId!);
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Unable to update appointment status.')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final currentBiz = _businesses.firstWhere(
      (b) => (b['id'] ?? '').toString() == _selectedBusinessId,
      orElse: () => const {'name': 'Merchant Workspace'},
    );
    final approvedDocs = _doctors
        .where((d) => d['association_status'] == 'approved')
        .length;
    final completedCount =
        _appointments.where((a) => a['status'] == 'completed').length;

    return Scaffold(
      backgroundColor: AbashyakaColors.pearlWhite,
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
                      const Text(
                        'Pharmacy & Visiting Doctors',
                        style: TextStyle(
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
                    ? Center(child: Text(_error!))
                    : ListView(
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
                              _kpiCard('Visiting doctors', approvedDocs),
                              _kpiCard('Active schedules', _schedules.length),
                              _kpiCard('Appointments', _appointments.length),
                              _kpiCard('Completed', completedCount),
                            ],
                          ),
                          const SizedBox(height: 16),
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
                          if (_tabIndex == 0)
                            ..._doctors.map(
                              (d) => _menuCard(
                                Icons.medical_services_outlined,
                                (d['doctor_name'] ?? '').toString(),
                                '${d['specialization_name_en'] ?? ''} · ${d['association_status'] ?? ''}',
                              ),
                            )
                          else if (_tabIndex == 1)
                            ..._schedules.map(
                              (s) => _menuCard(
                                Icons.calendar_month_outlined,
                                (s['doctor_name'] ?? '').toString(),
                                '${s['recurrence_type']} · ${s['start_time']} - ${s['end_time']} IST',
                              ),
                            )
                          else
                            ..._appointments.map((ap) {
                              final id = (ap['id'] ?? '').toString();
                              final st = (ap['status'] ?? '').toString();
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
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(
                                      '${ap['patient_name'] ?? 'Patient'} · ${ap['doctor_name'] ?? ''}',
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
                                        if (st == 'requested')
                                          ElevatedButton(
                                            style: ElevatedButton.styleFrom(
                                              minimumSize: const Size(0, 40),
                                            ),
                                            onPressed: () =>
                                                _updateStatus(id, 'accepted'),
                                            child: const Text('Confirm'),
                                          ),
                                        if (st == 'accepted')
                                          ElevatedButton(
                                            style: ElevatedButton.styleFrom(
                                              minimumSize: const Size(0, 40),
                                            ),
                                            onPressed: () =>
                                                _updateStatus(id, 'checked_in'),
                                            child: const Text('Check In'),
                                          ),
                                        if (st == 'checked_in')
                                          ElevatedButton(
                                            style: ElevatedButton.styleFrom(
                                              minimumSize: const Size(0, 40),
                                            ),
                                            onPressed: () =>
                                                _updateStatus(id, 'in_progress'),
                                            child: const Text('Start'),
                                          ),
                                        if (st == 'in_progress')
                                          ElevatedButton(
                                            style: ElevatedButton.styleFrom(
                                              minimumSize: const Size(0, 40),
                                            ),
                                            onPressed: () =>
                                                _updateStatus(id, 'completed'),
                                            child: const Text('Complete'),
                                          ),
                                      ],
                                    ),
                                  ],
                                ),
                              );
                            }),
                        ],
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
            style: const TextStyle(fontSize: 12.5, color: Color(0xFF607680)),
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

  Widget _menuCard(IconData icon, String title, String subtitle) {
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: AbashyakaColors.pureWhite,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: const Color(0xFFDCE8E8)),
      ),
      child: Row(
        children: [
          Icon(icon, color: AbashyakaColors.metallicTeal),
          const SizedBox(width: 12),
          Expanded(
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
                Text(
                  subtitle,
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
    );
  }
}
