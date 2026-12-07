import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/healthcare_strings.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_colors.dart';

class AppointmentHistoryScreen extends ConsumerStatefulWidget {
  const AppointmentHistoryScreen({super.key});

  @override
  ConsumerState<AppointmentHistoryScreen> createState() =>
      _AppointmentHistoryScreenState();
}

class _AppointmentHistoryScreenState
    extends ConsumerState<AppointmentHistoryScreen> {
  bool _loading = true;
  String? _error;
  List<Map<String, dynamic>> _items = const [];

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final res = await apiClient.get('/customer/appointments');
      final rows = ((res.data as Map<String, dynamic>)['data'] as List<dynamic>? ??
              const [])
          .cast<Map<String, dynamic>>();
      if (!mounted) return;
      setState(() {
        _items = rows;
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _error = 'Unable to load appointments.';
        _loading = false;
      });
    }
  }

  Future<void> _cancel(String id) async {
    try {
      await apiClient.post('/customer/appointments/$id/cancel');
      await _load();
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Could not cancel appointment.')),
      );
    }
  }

  Future<void> _confirmReschedule(String id) async {
    try {
      await apiClient.post('/customer/appointments/$id/confirm-reschedule');
      await _load();
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Could not confirm rescheduled time.')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final locale = ref.watch(healthcareLocaleProvider);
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
                Expanded(
                  child: Text(
                    HealthcareStrings.t(locale, 'my_appointments'),
                    style: const TextStyle(
                      color: AbashyakaColors.pureWhite,
                      fontSize: 18,
                      fontWeight: FontWeight.w700,
                    ),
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
                              onPressed: _load,
                              child: const Text('Retry'),
                            ),
                          ],
                        ),
                      )
                    : RefreshIndicator(
                        onRefresh: _load,
                        child: _items.isEmpty
                            ? ListView(
                                children: const [
                                  SizedBox(height: 100),
                                  Center(
                                    child: Text('No doctor appointments yet.'),
                                  ),
                                ],
                              )
                            : ListView.builder(
                                padding: const EdgeInsets.all(16),
                                itemCount: _items.length,
                                itemBuilder: (_, idx) {
                                  final ap = _items[idx];
                                  final id = (ap['id'] ?? '').toString();
                                  final status =
                                      (ap['status'] ?? '').toString();
                                  final feeMinor =
                                      (ap['consultation_fee_minor'] as num?)
                                              ?.toInt() ??
                                          0;
                                  return Container(
                                    margin: const EdgeInsets.only(bottom: 12),
                                    padding: const EdgeInsets.all(16),
                                    decoration: BoxDecoration(
                                      color: AbashyakaColors.pureWhite,
                                      borderRadius: BorderRadius.circular(16),
                                      border: Border.all(
                                        color: const Color(0xFFDCE8E8),
                                      ),
                                    ),
                                    child: Column(
                                      crossAxisAlignment:
                                          CrossAxisAlignment.start,
                                      children: [
                                        Row(
                                          mainAxisAlignment:
                                              MainAxisAlignment.spaceBetween,
                                          children: [
                                            Expanded(
                                              child: Text(
                                                (ap['doctor_name'] ?? '')
                                                    .toString(),
                                                style: const TextStyle(
                                                  fontSize: 15.5,
                                                  fontWeight: FontWeight.w700,
                                                  color: Color(0xFF102A33),
                                                ),
                                              ),
                                            ),
                                            Container(
                                              padding:
                                                  const EdgeInsets.symmetric(
                                                horizontal: 10,
                                                vertical: 4,
                                              ),
                                              decoration: BoxDecoration(
                                                color: const Color(0xFFEAF7F7),
                                                borderRadius:
                                                    BorderRadius.circular(20),
                                              ),
                                              child: Text(
                                                status.replaceAll('_', ' '),
                                                style: const TextStyle(
                                                  fontSize: 11.5,
                                                  fontWeight: FontWeight.w700,
                                                  color: AbashyakaColors
                                                      .signatureTeal,
                                                ),
                                              ),
                                            ),
                                          ],
                                        ),
                                        const SizedBox(height: 4),
                                        Text(
                                          '${ap['specialization_name_en'] ?? ''} · ${ap['business_name'] ?? ''}',
                                          style: const TextStyle(
                                            fontSize: 13,
                                            color: Color(0xFF607680),
                                          ),
                                        ),
                                        if (ap['local_date_label'] != null)
                                          Padding(
                                            padding:
                                                const EdgeInsets.only(top: 6),
                                            child: Text(
                                              ap['local_date_label'].toString(),
                                              style: const TextStyle(
                                                fontSize: 13.5,
                                                fontWeight: FontWeight.w600,
                                                color:
                                                    AbashyakaColors.metallicTeal,
                                              ),
                                            ),
                                          ),
                                        const SizedBox(height: 8),
                                        Text(
                                          '₹${(feeMinor / 100).round()} · ${HealthcareStrings.t(locale, 'pay_at_location')}',
                                          style: const TextStyle(
                                            fontSize: 12.5,
                                            color: Color(0xFF607680),
                                          ),
                                        ),
                                        if (status == 'requested' ||
                                            status == 'accepted' ||
                                            status == 'rescheduled')
                                          Padding(
                                            padding: const EdgeInsets.only(
                                              top: 10,
                                            ),
                                            child: Row(
                                              children: [
                                                if (status == 'rescheduled')
                                                  Padding(
                                                    padding:
                                                        const EdgeInsets.only(
                                                      right: 8,
                                                    ),
                                                    child: ElevatedButton(
                                                      onPressed: () =>
                                                          _confirmReschedule(
                                                              id),
                                                      style: ElevatedButton
                                                          .styleFrom(
                                                        backgroundColor:
                                                            AbashyakaColors
                                                                .signatureTeal,
                                                        foregroundColor:
                                                            AbashyakaColors
                                                                .pureWhite,
                                                      ),
                                                      child: Text(
                                                        HealthcareStrings.t(
                                                          locale,
                                                          'confirm_reschedule',
                                                        ),
                                                      ),
                                                    ),
                                                  ),
                                                OutlinedButton(
                                                  onPressed: () => _cancel(id),
                                                  child: Text(
                                                    HealthcareStrings.t(
                                                      locale,
                                                      'cancel',
                                                    ),
                                                  ),
                                                ),
                                              ],
                                            ),
                                          ),
                                      ],
                                    ),
                                  );
                                },
                              ),
                      ),
          ),
        ],
      ),
    );
  }
}
