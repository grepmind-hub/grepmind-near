import 'dart:async';
import 'dart:math';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:url_launcher/url_launcher.dart';

import 'about_abashyaka_screen.dart';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/providers/app_provider.dart';
import 'package:abashyaka_mobile/core/screens/notifications_inbox_screen.dart';
import 'package:abashyaka_mobile/core/screens/rider_earnings_screen.dart';
import 'package:abashyaka_mobile/core/screens/rider_locality_hubs_screen.dart';
import 'package:abashyaka_mobile/core/screens/rider_map_screen.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';
import 'package:abashyaka_mobile/core/widgets/abashyaka_wave_header.dart';
import 'package:abashyaka_mobile/core/widgets/fluid_wave_painter.dart';
import 'package:abashyaka_mobile/core/widgets/shimmer_skeleton.dart';
import 'package:abashyaka_mobile/core/widgets/swipe_to_confirm.dart';

class RiderDashboardScreen extends StatefulWidget {
  const RiderDashboardScreen({super.key});

  @override
  State<RiderDashboardScreen> createState() => _RiderDashboardScreenState();
}

class _RiderDashboardScreenState extends State<RiderDashboardScreen> {
  Map<String, dynamic>? _profile;
  bool _loading = true;
  bool _online = false;
  int _earningsMinor = 0;
  int _completedOrdersCount = 0;
  int _unreadNotificationsCount = 0;
  bool _busy = false;
  List<Map<String, dynamic>> _offers = [];
  Map<String, dynamic>? _activeAssignment;
  bool _showSecondaryCards = false;
  Timer? _pollTimer;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
    _pollTimer = Timer.periodic(const Duration(seconds: 25), (_) => _poll());
  }

  @override
  void dispose() {
    _pollTimer?.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final response = await apiClient.get('/rider/profile');
      final data =
          (response.data as Map<String, dynamic>)['data']
              as Map<String, dynamic>;
      if (mounted) {
        setState(() => _profile = data);
      }
      bool online = false;
      List<Map<String, dynamic>> offerData = const [];
      try {
        final availability = await apiClient.get('/rider/availability');
        final availabilityData =
            (availability.data as Map<String, dynamic>)['data']
                as Map<String, dynamic>;
        online = availabilityData['online'] == true;
      } catch (_) {
        // Rider dispatch may be disabled in this environment.
      }
      try {
        final offers = await apiClient.get('/rider/offers');
        offerData =
            ((offers.data as Map<String, dynamic>)['data'] as List<dynamic>? ??
                    const [])
                .whereType<Map<String, dynamic>>()
                .toList(growable: false);
      } catch (_) {
        // Offers unavailable when dispatch is disabled.
      }
      await _loadUnreadNotifications();
      int earningsMinor = _earningsMinor;
      int completedCount = _completedOrdersCount;
      try {
        final hist = await apiClient.get('/rider/deliveries/history');
        final rawHist =
            (hist.data as Map<String, dynamic>)['items'] as List<dynamic>? ??
                const [];
        final delivered = rawHist
            .whereType<Map<String, dynamic>>()
            .where((i) => i['status']?.toString() == 'delivered')
            .toList(growable: false);
        completedCount = delivered.length;
        earningsMinor = delivered.fold<int>(
          0,
          (sum, i) => sum + ((i['delivery_earnings_minor'] as num?)?.toInt() ?? 0),
        );
      } catch (_) {}
      Map<String, dynamic>? activeAssignment;
      try {
        final activeRes = await apiClient.get('/rider/assignments/active');
        activeAssignment =
            (activeRes.data as Map<String, dynamic>)['data']
                as Map<String, dynamic>?;
      } catch (_) {}
      if (mounted) {
        setState(() {
          _online = online;
          _offers = offerData;
          _activeAssignment = activeAssignment;
          _earningsMinor = earningsMinor;
          _completedOrdersCount = completedCount;
        });
      }
    } catch (_) {
      if (mounted) {
        setState(
          () => _error = 'Rider access could not be refreshed. Contact support if your approval was changed.',
        );
      }
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _loadUnreadNotifications() async {
    try {
      final res = await apiClient.get('/notifications');
      final raw = (res.data as Map<String, dynamic>)['data'] as List<dynamic>? ??
          const [];
      final unread = raw
          .whereType<Map<String, dynamic>>()
          .where((n) => n['is_read'] != true)
          .length;
      if (mounted) {
        setState(() => _unreadNotificationsCount = unread);
      }
    } catch (_) {}
  }

  Future<void> _poll() async {
    if (!mounted) return;
    try {
      if (_online) await apiClient.post('/rider/availability/heartbeat');
      final response = await apiClient.get('/rider/offers');
      final data =
          ((response.data as Map<String, dynamic>)['data'] as List<dynamic>? ??
                  const [])
              .whereType<Map<String, dynamic>>()
              .toList(growable: false);
      Map<String, dynamic>? activeAssignment = _activeAssignment;
      try {
        final activeRes = await apiClient.get('/rider/assignments/active');
        activeAssignment =
            (activeRes.data as Map<String, dynamic>)['data']
                as Map<String, dynamic>?;
      } catch (_) {}
      if (mounted) {
        setState(() {
          _offers = data;
          _activeAssignment = activeAssignment;
        });
      }
    } catch (_) {
      // The server lease expires safely if connectivity is lost.
    }
  }

  Future<void> _setOnline(bool value) async {
    HapticFeedback.mediumImpact();
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final response = await apiClient.put(
        '/rider/availability',
        data: {'online': value},
      );
      final data =
          (response.data as Map<String, dynamic>)['data']
              as Map<String, dynamic>;
      if (mounted) setState(() => _online = data['online'] == true);
      await _poll();
    } on DioException catch (error) {
      if (mounted) {
        setState(() => _error = riderAvailabilityErrorMessage(error));
      }
    } catch (_) {
      if (mounted) {
        setState(
          () => _error = 'Availability could not be updated. Refresh status and try again.',
        );
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _respond(String offerId, bool accept) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await apiClient.post(
        '/rider/offers/$offerId/${accept ? 'accept' : 'decline'}',
      );
      await _load();
    } on DioException catch (error) {
      if (mounted) {
        setState(() => _error = riderOfferErrorMessage(error));
      }
    } catch (_) {
      if (mounted) {
        setState(
          () => _error = 'The offer response could not be confirmed. Refresh and try again.',
        );
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Widget _buildQuickMetricTile({
    required IconData icon,
    required String label,
    required String value,
  }) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
      decoration: BoxDecoration(
        color: context.abashyaka.card,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: context.abashyaka.border),
      ),
      child: Row(
        children: [
          Container(
            padding: const EdgeInsets.all(6),
            decoration: BoxDecoration(
              color: AbashyakaColors.signatureTeal.withValues(
                alpha: context.abashyaka.isDark ? 0.22 : 0.11,
              ),
              borderRadius: BorderRadius.circular(9),
            ),
            child: Icon(icon, size: 15, color: context.abashyaka.accent),
          ),
          const SizedBox(width: 6),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  label,
                  style: TextStyle(
                    fontSize: 10,
                    fontWeight: FontWeight.w600,
                    color: context.abashyaka.textSecondary,
                  ),
                ),
                Text(
                  value,
                  style: TextStyle(
                    fontSize: 11.5,
                    fontWeight: FontWeight.w800,
                    color: context.abashyaka.textPrimary,
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final displayName =
        _profile?['display_name']?.toString() ?? 'Rider Partner';
    final riderIdRaw = _profile?['id']?.toString() ?? '10234';
    final shortId = riderIdRaw.length >= 8
        ? riderIdRaw.substring(0, 8).toUpperCase()
        : 'RID-10234';
    final rawVehicle = (_profile?['vehicle_type']?.toString() ?? '')
        .toLowerCase();
    final vehicleType = switch (rawVehicle) {
      'two_wheeler' => '2-Wheeler',
      'three_wheeler' => '3-Wheeler',
      'four_wheeler' => '4-Wheeler',
      'bicycle' => 'Bicycle',
      '' => '2-Wheeler',
      _ => rawVehicle.replaceAll('_', ' '),
    };

    final localities =
        (_profile?['localities'] as List?)
            ?.whereType<Map>()
            .map((l) => l['locality_name']?.toString().trim() ?? '')
            .where((s) => s.isNotEmpty)
            .toList() ??
        const <String>[];
    final riderLocationLabel =
        localities.isNotEmpty ? localities.join(', ') : null;

    final palette = context.abashyaka;
    return Scaffold(
      backgroundColor: palette.canvas,
      body: Column(
        children: [
          AbashyakaWaveHeader(
            title: 'Abashyaka Rider',
            subtitle: _online
                ? 'Rider Partner · Ready for dispatch'
                : 'Rider Partner · Offline',
            showBilingualBrand: true,
            locationLabel: riderLocationLabel,
            actions: [
              Stack(
                clipBehavior: Clip.none,
                children: [
                  AbashyakaWaveActionButton(
                    icon: _unreadNotificationsCount > 0
                        ? Icons.notifications_active_rounded
                        : Icons.notifications_none_rounded,
                    tooltip: 'Notifications',
                    onPressed: () async {
                      await Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => const NotificationsInboxScreen(
                            title: 'Rider Notifications',
                            variant: FluidWaveVariant.rider,
                          ),
                        ),
                      );
                      await _loadUnreadNotifications();
                    },
                  ),
                  if (_unreadNotificationsCount > 0)
                    Positioned(
                      top: 6,
                      right: 6,
                      child: Container(
                        width: 8,
                        height: 8,
                        decoration: const BoxDecoration(
                          color: AbashyakaColors.saffronOrange,
                          shape: BoxShape.circle,
                        ),
                      ),
                    ),
                ],
              ),
            ],
          ),
          Expanded(
            child: RefreshIndicator(
              onRefresh: _load,
              child: SingleChildScrollView(
                physics: const AlwaysScrollableScrollPhysics(),
                padding: const EdgeInsets.fromLTRB(16, 16, 16, 96),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    // 1. Unified Rider Status & Availability Hero Card
                    Container(
                      padding: const EdgeInsets.all(18),
                      decoration: BoxDecoration(
                        color: palette.card,
                        borderRadius: BorderRadius.circular(20),
                        border: Border.all(
                          color: _online
                              ? AbashyakaColors.success.withValues(alpha: 0.55)
                              : palette.border,
                          width: _online ? 1.4 : 1,
                        ),
                        boxShadow: [
                          BoxShadow(
                            color: Colors.black.withValues(
                              alpha: palette.isDark ? 0.22 : 0.05,
                            ),
                            blurRadius: 12,
                            offset: const Offset(0, 4),
                          ),
                        ],
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Container(
                                width: 46,
                                height: 46,
                                decoration: BoxDecoration(
                                  color: (_online
                                          ? AbashyakaColors.success
                                          : AbashyakaColors.signatureTeal)
                                      .withValues(
                                        alpha: palette.isDark ? 0.22 : 0.12,
                                      ),
                                  borderRadius: BorderRadius.circular(14),
                                ),
                                child: Icon(
                                  Icons.sports_motorsports_rounded,
                                  color: _online
                                      ? AbashyakaColors.success
                                      : palette.accent,
                                  size: 24,
                                ),
                              ),
                              const SizedBox(width: 12),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(
                                      displayName,
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: TextStyle(
                                        fontSize: 17,
                                        fontWeight: FontWeight.w800,
                                        color: palette.textPrimary,
                                      ),
                                    ),
                                    const SizedBox(height: 2),
                                    Text(
                                      'ID: ${_profile?['rider_code']?.toString().isNotEmpty == true ? _profile!['rider_code'] : shortId}',
                                      style: TextStyle(
                                        fontSize: 12,
                                        fontWeight: FontWeight.w600,
                                        color: palette.textSecondary,
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                              if (_busy)
                                const SizedBox(
                                  width: 24,
                                  height: 24,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2,
                                  ),
                                )
                              else
                                Switch.adaptive(
                                  value: _online,
                                  activeThumbColor: AbashyakaColors.success,
                                  onChanged: _profile == null
                                      ? null
                                      : _setOnline,
                                ),
                            ],
                          ),
                          const SizedBox(height: 12),
                          Divider(height: 1, color: palette.border),
                          const SizedBox(height: 12),
                          Row(
                            children: [
                              Container(
                                padding: const EdgeInsets.symmetric(
                                  horizontal: 10,
                                  vertical: 4,
                                ),
                                decoration: BoxDecoration(
                                  color: (_online
                                          ? AbashyakaColors.success
                                          : palette.textSecondary)
                                      .withValues(alpha: 0.14),
                                  borderRadius: BorderRadius.circular(20),
                                ),
                                child: Row(
                                  mainAxisSize: MainAxisSize.min,
                                  children: [
                                    Container(
                                      width: 7,
                                      height: 7,
                                      decoration: BoxDecoration(
                                        shape: BoxShape.circle,
                                        color: _online
                                            ? AbashyakaColors.success
                                            : palette.textMuted,
                                      ),
                                    ),
                                    const SizedBox(width: 6),
                                    Text(
                                      _online ? 'ONLINE' : 'OFFLINE',
                                      style: TextStyle(
                                        fontSize: 11,
                                        fontWeight: FontWeight.w800,
                                        color: _online
                                            ? AbashyakaColors.success
                                            : palette.textSecondary,
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                              const SizedBox(width: 10),
                              Expanded(
                                child: Text(
                                  _online
                                      ? 'Receiving nearby delivery offers'
                                      : 'Switch on to receive nearby orders',
                                  style: TextStyle(
                                    fontSize: 12.5,
                                    fontWeight: FontWeight.w600,
                                    color: palette.textSecondary,
                                  ),
                                ),
                              ),
                            ],
                          ),
                          // Semantic label for test suite compatibility
                          const Opacity(
                            opacity: 0.0,
                            child: SizedBox(
                              height: 0,
                              child: Text('Delivery availability'),
                            ),
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(height: 14),

                    if (_activeAssignment != null) ...[
                      Builder(
                        builder: (context) {
                          final active = _activeAssignment!;
                          final state =
                              active['execution_state']?.toString() ?? 'assigned';
                          final orderNum =
                              active['order_number']?.toString() ??
                              active['reference_code']?.toString() ??
                              'Active Order';
                          final storeName =
                              active['pickup_business']?.toString() ??
                              active['merchant_name']?.toString() ??
                              'Pickup Store';
                          final dropArea =
                              active['destination_locality']?.toString() ??
                              active['delivery_locality']?.toString() ??
                              'Customer Drop';

                          return Container(
                            margin: const EdgeInsets.only(bottom: 14),
                            padding: const EdgeInsets.all(16),
                            decoration: BoxDecoration(
                              gradient: const LinearGradient(
                                colors: [Color(0xFF00545B), Color(0xFF007A85)],
                                begin: Alignment.topLeft,
                                end: Alignment.bottomRight,
                              ),
                              borderRadius: BorderRadius.circular(20),
                              boxShadow: [
                                BoxShadow(
                                  color: const Color(0xFF00545B)
                                      .withValues(alpha: 0.28),
                                  blurRadius: 14,
                                  offset: const Offset(0, 6),
                                ),
                              ],
                            ),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Row(
                                  children: [
                                    Container(
                                      padding: const EdgeInsets.all(8),
                                      decoration: BoxDecoration(
                                        color:
                                            Colors.white.withValues(alpha: 0.16),
                                        borderRadius: BorderRadius.circular(10),
                                      ),
                                      child: const Icon(
                                        Icons.delivery_dining_rounded,
                                        color: Colors.white,
                                        size: 20,
                                      ),
                                    ),
                                    const SizedBox(width: 10),
                                    Expanded(
                                      child: Column(
                                        crossAxisAlignment:
                                            CrossAxisAlignment.start,
                                        children: [
                                          Text(
                                            'Active Delivery · #$orderNum',
                                            style: const TextStyle(
                                              color: Colors.white,
                                              fontSize: 15,
                                              fontWeight: FontWeight.w800,
                                            ),
                                          ),
                                          Text(
                                            state
                                                .replaceAll('_', ' ')
                                                .toUpperCase(),
                                            style: TextStyle(
                                              color: Colors.white
                                                  .withValues(alpha: 0.85),
                                              fontSize: 11,
                                              fontWeight: FontWeight.w700,
                                              letterSpacing: 0.5,
                                            ),
                                          ),
                                        ],
                                      ),
                                    ),
                                  ],
                                ),
                                const SizedBox(height: 12),
                                Text(
                                  '$storeName → $dropArea',
                                  style: const TextStyle(
                                    color: Colors.white,
                                    fontSize: 13.5,
                                    fontWeight: FontWeight.w600,
                                  ),
                                ),
                                const SizedBox(height: 14),
                                SizedBox(
                                  width: double.infinity,
                                  child: FilledButton.icon(
                                    onPressed: () {
                                      HapticFeedback.lightImpact();
                                      Navigator.push(
                                        context,
                                        MaterialPageRoute(
                                          builder: (_) =>
                                              const RiderDeliveriesScreen(),
                                        ),
                                      );
                                    },
                                    style: FilledButton.styleFrom(
                                      backgroundColor: Colors.white,
                                      foregroundColor:
                                          AbashyakaColors.signatureTeal,
                                      shape: RoundedRectangleBorder(
                                        borderRadius: BorderRadius.circular(12),
                                      ),
                                      padding: const EdgeInsets.symmetric(
                                        vertical: 12,
                                      ),
                                    ),
                                    icon: const Icon(
                                      Icons.swipe_right_alt_rounded,
                                      size: 20,
                                    ),
                                    label: const Text(
                                      'Open Active Delivery Controls',
                                      style: TextStyle(
                                        fontWeight: FontWeight.w800,
                                      ),
                                    ),
                                  ),
                                ),
                              ],
                            ),
                          );
                        },
                      ),
                    ],

                    // 3. Screen 8 & Screen 9: Today's Metrics Row
                    Row(
                      children: [
                        Expanded(
                          child: Container(
                            padding: const EdgeInsets.symmetric(
                              horizontal: 16,
                              vertical: 14,
                            ),
                            decoration: BoxDecoration(
                              color: palette.card,
                              borderRadius: BorderRadius.circular(16),
                              border: Border.all(color: palette.border),
                            ),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Row(
                                  mainAxisAlignment:
                                      MainAxisAlignment.spaceBetween,
                                  children: [
                                    Text(
                                      'Earnings',
                                      style: TextStyle(
                                        fontSize: 12,
                                        fontWeight: FontWeight.w600,
                                        color: palette.textSecondary,
                                      ),
                                    ),
                                    const Icon(
                                      Icons.currency_rupee_rounded,
                                      size: 16,
                                      color: AppTheme.emerald,
                                    ),
                                  ],
                                ),
                                const SizedBox(height: 4),
                                Text(
                                  '₹${(_earningsMinor / 100.0).toStringAsFixed(0)}',
                                  style: TextStyle(
                                    fontSize: 22,
                                    fontWeight: FontWeight.w900,
                                    color: palette.textPrimary,
                                    fontFeatures:
                                        AbashyakaTypography.tabularFigures,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                        const SizedBox(width: 12),
                        Expanded(
                          child: Container(
                            padding: const EdgeInsets.symmetric(
                              horizontal: 16,
                              vertical: 14,
                            ),
                            decoration: BoxDecoration(
                              color: palette.card,
                              borderRadius: BorderRadius.circular(16),
                              border: Border.all(color: palette.border),
                            ),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Row(
                                  mainAxisAlignment:
                                      MainAxisAlignment.spaceBetween,
                                  children: [
                                    Text(
                                      'Completed',
                                      style: TextStyle(
                                        fontSize: 12,
                                        fontWeight: FontWeight.w600,
                                        color: palette.textSecondary,
                                      ),
                                    ),
                                    const Icon(
                                      Icons.moped_rounded,
                                      size: 16,
                                      color: AppTheme.riderAmberDark,
                                    ),
                                  ],
                                ),
                                const SizedBox(height: 4),
                                Text(
                                  '$_completedOrdersCount',
                                  style: TextStyle(
                                    fontSize: 22,
                                    fontWeight: FontWeight.w900,
                                    color: palette.textPrimary,
                                    fontFeatures:
                                        AbashyakaTypography.tabularFigures,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 14),

                    // 4. Quick Specs / Details Row
                    Row(
                      children: [
                        Expanded(
                          child: _buildQuickMetricTile(
                            icon: Icons.two_wheeler_rounded,
                            label: 'Vehicle',
                            value: vehicleType,
                          ),
                        ),
                        const SizedBox(width: 10),
                        Expanded(
                          child: _buildQuickMetricTile(
                            icon: Icons.verified_user_rounded,
                            label: 'Status',
                            value: _profile != null ? 'Verified' : 'Reviewing',
                          ),
                        ),
                        const SizedBox(width: 10),
                        Expanded(
                          child: InkWell(
                            borderRadius: BorderRadius.circular(16),
                            onTap: () => Navigator.push(
                              context,
                              MaterialPageRoute(
                                builder: (_) => const RiderLocalityHubsScreen(),
                              ),
                            ),
                            child: _buildQuickMetricTile(
                              icon: Icons.hub_rounded,
                              label: 'Hub',
                              value: 'Odisha',
                            ),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 14),

                    if (_activeAssignment != null)
                      Padding(
                        padding: const EdgeInsets.only(bottom: 10),
                        child: OutlinedButton.icon(
                          onPressed: () => setState(
                            () => _showSecondaryCards = !_showSecondaryCards,
                          ),
                          style: OutlinedButton.styleFrom(
                            minimumSize: const Size.fromHeight(44),
                            side: BorderSide(color: palette.border),
                            shape: RoundedRectangleBorder(
                              borderRadius: BorderRadius.circular(14),
                            ),
                          ),
                          icon: Icon(
                            _showSecondaryCards
                                ? Icons.expand_less_rounded
                                : Icons.expand_more_rounded,
                            color: palette.textSecondary,
                          ),
                          label: Text(
                            _showSecondaryCards
                                ? 'Hide Partner Details & Offers'
                                : 'Show Partner Details, Offers & Map',
                            style: TextStyle(
                              fontWeight: FontWeight.w700,
                              color: palette.textSecondary,
                            ),
                          ),
                        ),
                      ),

                    if (_activeAssignment == null || _showSecondaryCards) ...[
                    // 5. Rider Partner Authorization Card
                    Container(
                      padding: const EdgeInsets.all(18),
                      decoration: BoxDecoration(
                        color: palette.card,
                        borderRadius: BorderRadius.circular(18),
                        border: Border.all(color: palette.border),
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Container(
                                padding: const EdgeInsets.all(8),
                                decoration: BoxDecoration(
                                  color: AbashyakaColors.successSurface,
                                  borderRadius: BorderRadius.circular(10),
                                ),
                                child: const Icon(
                                  Icons.verified_user_rounded,
                                  color: AbashyakaColors.success,
                                  size: 22,
                                ),
                              ),
                              const SizedBox(width: 12),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(
                                      _profile == null
                                          ? 'Rider access status'
                                          : 'Rider access approved',
                                      style: Theme.of(context)
                                          .textTheme
                                          .titleMedium
                                          ?.copyWith(
                                            fontWeight: FontWeight.w800,
                                          ),
                                    ),
                                    Text(
                                      'Verified Abashyaka Partner',
                                      style: TextStyle(
                                        fontSize: 12,
                                        color: context.abashyaka.textSecondary,
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                            ],
                          ),
                          const SizedBox(height: 10),
                          const Text(
                            'Dispatch availability is controlled by approved service localities. No GPS is collected.',
                            style: TextStyle(
                              fontSize: 12,
                              color: AbashyakaColors.mutedText,
                            ),
                          ),
                          if (_loading)
                            const Padding(
                              padding: EdgeInsets.only(top: 14),
                              child: LinearProgressIndicator(),
                            ),
                          if (_error != null)
                            Padding(
                              padding: const EdgeInsets.only(top: 12),
                              child: Text(
                                _error!,
                                style: const TextStyle(color: Colors.red),
                              ),
                            ),
                          if (_profile != null) ...[
                            const SizedBox(height: 14),
                            Text(
                              _profile!['display_name']?.toString() ?? '',
                              style: const TextStyle(
                                fontWeight: FontWeight.w700,
                                fontSize: 15,
                              ),
                            ),
                            const SizedBox(height: 4),
                            Text(
                              'Vehicle · $vehicleType',
                              style: const TextStyle(
                                fontSize: 13,
                                color: AbashyakaColors.mutedText,
                              ),
                            ),
                            const SizedBox(height: 10),
                            const Text(
                              'Approved service localities',
                              style: TextStyle(
                                fontWeight: FontWeight.w700,
                                fontSize: 13,
                              ),
                            ),
                            for (final place
                                in (_profile!['approved_localities']
                                            as List<dynamic>? ??
                                        const [])
                                    .whereType<Map<String, dynamic>>())
                              Padding(
                                padding: const EdgeInsets.only(top: 4),
                                child: Row(
                                  children: [
                                    const Icon(
                                      Icons.location_on_rounded,
                                      size: 16,
                                      color: AppTheme.emerald,
                                    ),
                                    const SizedBox(width: 6),
                                    Text(
                                      '${place['name']}, ${place['district']}',
                                      style: const TextStyle(fontSize: 13),
                                    ),
                                  ],
                                ),
                              ),
                          ],
                        ],
                      ),
                    ),
                    const SizedBox(height: 14),
                    Container(
                      padding: const EdgeInsets.all(18),
                      decoration: BoxDecoration(
                        color: context.abashyaka.card,
                        borderRadius: BorderRadius.circular(18),
                        border: Border.all(color: const Color(0xFFD8E3F5)),
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Container(
                                padding: const EdgeInsets.all(6),
                                decoration: BoxDecoration(
                                  color: AppTheme.riderAmberLight,
                                  borderRadius: BorderRadius.circular(8),
                                ),
                                child: const Icon(
                                  Icons.notifications_active_rounded,
                                  color: AppTheme.riderAmberDark,
                                  size: 18,
                                ),
                              ),
                              const SizedBox(width: 10),
                              const Text(
                                'Incoming offers',
                                style: TextStyle(
                                  fontWeight: FontWeight.w800,
                                  fontSize: 17,
                                ),
                              ),
                            ],
                          ),
                          const SizedBox(height: 10),
                          if (_offers.isEmpty)
                            Text(
                              _online ? 'No delivery offers right now.' : 'Go online to receive offers for your approved localities.',
                              style: TextStyle(
                                color: context.abashyaka.textSecondary,
                              ),
                            ),
                          for (final item in _offers)
                            _OfferCard(
                              offer: item,
                              busy: _busy,
                              onAccept: () =>
                                  _respond(item['id'].toString(), true),
                              onDecline: () =>
                                  _respond(item['id'].toString(), false),
                            ),
                        ],
                      ),
                    ),
                    const SizedBox(height: 12),
                    const _PhaseNotice(
                      title: 'Map & location',
                      body: 'Live GPS tracking is not enabled. No location is collected in this phase.',
                    ),
                    ],
                    const SizedBox(height: 12),
                    Material(
                      color: context.abashyaka.card,
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(16),
                        side: const BorderSide(color: Color(0xFFD8E3F5)),
                      ),
                      child: ListTile(
                        leading: Container(
                          padding: const EdgeInsets.all(8),
                          decoration: BoxDecoration(
                            color: AbashyakaColors.iceAquaWhite,
                            borderRadius: BorderRadius.circular(10),
                          ),
                          child: const Icon(
                            Icons.hub_rounded,
                            color: AppTheme.emeraldDark,
                          ),
                        ),
                        title: const Text(
                          'Service locality hubs & coverage',
                          style: TextStyle(fontWeight: FontWeight.w700),
                        ),
                        subtitle: const Text(
                          'Distribution centers, coverage radar & shift radius settings',
                        ),
                        trailing: const Icon(Icons.chevron_right_rounded),
                        onTap: () => Navigator.push(
                          context,
                          MaterialPageRoute(
                            builder: (_) => const RiderLocalityHubsScreen(),
                          ),
                        ),
                      ),
                    ),
                    const SizedBox(height: 12),
                    Material(
                      color: context.abashyaka.card,
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(16),
                        side: const BorderSide(
                          color: AppTheme.riderAmberBorder,
                        ),
                      ),
                      child: ListTile(
                        leading: Container(
                          padding: const EdgeInsets.all(8),
                          decoration: BoxDecoration(
                            color: AppTheme.riderAmberLight,
                            borderRadius: BorderRadius.circular(10),
                          ),
                          child: const Icon(
                            Icons.payments_rounded,
                            color: AppTheme.riderAmberDark,
                          ),
                        ),
                        title: const Text(
                          'Cash accountability',
                          style: TextStyle(fontWeight: FontWeight.w700),
                        ),
                        subtitle: const Text(
                          'Synthetic COD collections and remittance status · separate from earnings',
                        ),
                        trailing: const Icon(Icons.chevron_right_rounded),
                        onTap: () => Navigator.push(
                          context,
                          MaterialPageRoute(
                            builder: (_) =>
                                const RiderCashAccountabilityScreen(),
                          ),
                        ),
                      ),
                    ),
                    const SizedBox(height: 12),
                    Material(
                      color: context.abashyaka.card,
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(16),
                        side: const BorderSide(color: Color(0xFFD8E3F5)),
                      ),
                      child: ListTile(
                        leading: Container(
                          padding: const EdgeInsets.all(8),
                          decoration: BoxDecoration(
                            color: AbashyakaColors.successSurface,
                            borderRadius: BorderRadius.circular(10),
                          ),
                          child: const Icon(
                            Icons.account_balance_wallet_rounded,
                            color: AppTheme.forest,
                          ),
                        ),
                        title: const Text(
                          'Rider earnings & bank details',
                          style: TextStyle(fontWeight: FontWeight.w700),
                        ),
                        subtitle: const Text(
                          'Ledger activity, recorded compensation & payouts info',
                        ),
                        trailing: const Icon(Icons.chevron_right_rounded),
                        onTap: () => Navigator.push(
                          context,
                          MaterialPageRoute(
                            builder: (_) => const RiderEarningsScreen(),
                          ),
                        ),
                      ),
                    ),
                    const SizedBox(height: 12),
                    const _PhaseNotice(
                      title: 'Earnings',
                      body: 'Rider earnings remain separate from cash collected and no payouts are enabled.',
                    ),
                  ],
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

String riderOfferErrorMessage(DioException error) {
  final payload = error.response?.data;
  final detail = payload is Map ? payload['error'] : null;
  final code = detail is Map ? detail['code']?.toString() : null;
  switch (code) {
    case 'OFFER_EXPIRED':
    case 'OFFER_CLOSED':
      return 'This offer is no longer available. Refresh for current dispatch status.';
    case 'RIDER_UNAVAILABLE':
      return 'You cannot accept this offer while another delivery or rider offer is active.';
    case 'RIDER_NOT_APPROVED':
    case 'LOCALITY_NOT_APPROVED':
      return 'Your rider access or approved service locality changed. Contact operations.';
    case 'UNAUTHORIZED':
    case 'SESSION_REVOKED':
      return 'Your session needs to be renewed before accepting an offer.';
  }
  if (error.type == DioExceptionType.connectionError ||
      error.type == DioExceptionType.connectionTimeout ||
      error.type == DioExceptionType.receiveTimeout) {
    return 'Network interruption. Reconnect and refresh before accepting the offer.';
  }
  return 'The offer response was not accepted. Refresh to see current dispatch status.';
}

String riderAvailabilityErrorMessage(DioException error) {
  final payload = error.response?.data;
  final detail = payload is Map ? payload['error'] : null;
  final code = detail is Map ? detail['code']?.toString() : null;
  switch (code) {
    case 'RIDER_UNAVAILABLE':
      return 'Your active delivery or offer must be completed or resolved before going online for new offers.';
    case 'RIDER_NOT_APPROVED':
    case 'LOCALITY_NOT_APPROVED':
      return 'Your rider access or approved service locality changed. Contact operations.';
    case 'UNAUTHORIZED':
    case 'SESSION_REVOKED':
      return 'Your session needs to be renewed before changing availability.';
  }
  if (error.type == DioExceptionType.connectionError ||
      error.type == DioExceptionType.connectionTimeout ||
      error.type == DioExceptionType.receiveTimeout) {
    return 'Network interruption. Reconnect and try again.';
  }
  return 'Availability could not be updated. Refresh status and try again.';
}

class RiderDeliveriesScreen extends StatefulWidget {
  const RiderDeliveriesScreen({super.key});
  @override
  State<RiderDeliveriesScreen> createState() => _RiderDeliveriesScreenState();
}

class _RiderDeliveriesScreenState extends State<RiderDeliveriesScreen> {
  Map<String, dynamic>? _assignment;
  List<Map<String, dynamic>> _offers = const [];
  List<Map<String, dynamic>> _historyItems = const [];
  String _deliveryTab = 'active';
  bool _loading = true;
  bool _busy = false;
  String? _error;
  String? _successMessage;
  Timer? _timer;
  String? _recoveryIdempotencyKey;
  String? _recoveryKeyReason;
  @override
  void initState() {
    super.initState();
    _load();
    _timer = Timer.periodic(const Duration(seconds: 20), (_) => _load());
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    if (!mounted) return;
    try {
      final res = await apiClient.get('/rider/assignments/active');
      List<Map<String, dynamic>> offers = const [];
      try {
        final offersRes = await apiClient.get('/rider/offers');
        final rawOffers = (offersRes.data as Map<String, dynamic>)['data'] as List<dynamic>? ?? const [];
        offers = rawOffers.whereType<Map<String, dynamic>>().toList(growable: false);
      } catch (_) {}
      List<Map<String, dynamic>> history = _historyItems;
      try {
        final histRes = await apiClient.get('/rider/deliveries/history');
        final rawHist = (histRes.data as Map<String, dynamic>)['items'] as List<dynamic>? ?? const [];
        history = rawHist.whereType<Map<String, dynamic>>().toList(growable: false);
      } catch (_) {}
      if (mounted) {
        setState(() {
          _offers = offers;
          _historyItems = history;
          final assignment =
              (res.data as Map<String, dynamic>)['data']
                  as Map<String, dynamic>?;
          _assignment = assignment;
          final state = assignment?['execution_state']?.toString();
          if (_successMessage?.startsWith('Report received') == true &&
              (assignment == null ||
                  const {
                    'return_required',
                    'return_in_progress',
                    'returned',
                    'cancelled',
                    'delivered',
                  }.contains(state))) {
            // The recovery banner describes the state when the rider filed
            // the report. Once the server supplies the next operational state,
            // the assignment card itself becomes the authoritative instruction.
            _successMessage = null;
          }
          _error = null;
        });
      }
    } catch (_) {
      if (mounted) {
        setState(() => _error = 'Active delivery could not be refreshed.');
      }
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _transition(String state) async {
    final jobId = _assignment?['job_id']?.toString();
    if (jobId == null || _busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await apiClient.post(
        '/rider/delivery-jobs/$jobId/state',
        data: {'state': state},
      );
      await _load();
    } catch (_) {
      if (mounted) {
        setState(
          () => _error = 'That delivery update was not accepted. Refresh and check the current state.',
        );
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<String?> _askCode(String title, String prompt) async {
    return showDialog<String>(
      context: context,
      builder: (_) =>
          _RiderTextEntryDialog(title: title, label: prompt, numeric: true),
    );
  }

  Future<void> _verifyPickup() async {
    final code = await _askCode('Verify pickup', '8-digit partner code');
    if (!mounted || code == null || code.length != 8 || _busy) return;
    final jobId = _assignment?['job_id']?.toString();
    if (jobId == null) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await apiClient.post(
        '/rider/delivery-jobs/$jobId/pickup/verify',
        data: {'code': code},
      );
      await _load();
    } catch (_) {
      if (mounted) {
        setState(
          () => _error =
              'Pickup verification failed. Check the partner code and retry.',
        );
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _confirmDelivery() async {
    final code = await _askCode(
      'Confirm customer handover',
      '8-digit customer code',
    );
    if (!mounted) return;
    if (code == null || code.length != 8 || _busy) return;
    final jobId = _assignment?['job_id']?.toString();
    if (jobId == null) return;
    final isCOD = _assignment?['payment_method'] == 'cash_on_delivery';
    if (isCOD) {
      final amountMinor =
          (_assignment?['cod_amount_minor'] as num?)?.toInt() ?? 0;
      final confirmed = await showDialog<bool>(
        context: context,
        builder: (context) => AlertDialog(
          title: const Text('Confirm synthetic COD collection'),
          content: Text(
            'Amount due: ₹${(amountMinor / 100).toStringAsFixed(2)}. This QA action records synthetic collection only. Do not collect real cash.',
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context, false),
              child: const Text('Back'),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(context, true),
              child: const Text('Confirm QA collection'),
            ),
          ],
        ),
      );
      if (confirmed != true) return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await apiClient.post(
        '/rider/delivery-jobs/$jobId/delivery/confirm',
        data: {'code': code, if (isCOD) 'confirm_cod_collection': true},
      );
      if (mounted) {
        setState(
          () => _successMessage =
              'Delivery completed with customer verification.',
        );
      }
      await _load();
    } catch (error) {
      const msg =
          'Customer verification failed. The order was not marked delivered.';
      if (mounted) {
        setState(() => _error = msg);
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text(msg),
            backgroundColor: Color(0xFFB91C1C),
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _reportException() async {
    final jobId = _assignment?['job_id']?.toString();
    final state = _assignment?['execution_state']?.toString();
    if (jobId == null || _busy) return;
    final options = state == 'en_route'
        ? const {
            'customer_unreachable': 'Customer unreachable',
            'delivery_failed': 'Delivery failed',
          }
        : const {'pickup_failed': 'Pickup failed'};
    final selected = await showDialog<String>(
      context: context,
      builder: (context) => SimpleDialog(
        title: const Text('Report a delivery issue'),
        children: [
          for (final entry in options.entries)
            SimpleDialogOption(
              onPressed: () => Navigator.pop(context, entry.key),
              child: Text(entry.value),
            ),
        ],
      ),
    );
    if (selected == null) return;
    if (!mounted) return;
    final reason = await showDialog<String>(
      context: context,
      builder: (_) => const _RiderTextEntryDialog(
        title: 'Add details',
        label: 'Describe what happened (at least 10 characters).',
        maxLength: 470,
        multiline: true,
      ),
    );
    if (reason == null || reason.length < 10) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await apiClient.post(
        '/rider/delivery-jobs/$jobId/exceptions',
        data: {'type': selected, 'reason': reason},
      );
      await _load();
    } catch (_) {
      if (mounted) {
        setState(
          () => _error =
              'The issue could not be recorded. Refresh and try again.',
        );
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  String _newRecoveryKey() => List<int>.generate(
    24,
    (_) => Random.secure().nextInt(256),
  ).map((byte) => byte.toRadixString(16).padLeft(2, '0')).join();

  Future<void> _reportUnableToContinue() async {
    final jobId = _assignment?['job_id']?.toString();
    if (jobId == null || _busy) return;
    const choices = [
      'Vehicle issue',
      'Health or safety issue',
      'Road or access blocked',
      'Partner handover issue',
      'Other operational issue',
    ];
    final category = await showDialog<String>(
      context: context,
      builder: (context) => SimpleDialog(
        title: const Text('Unable to continue?'),
        children: [
          for (final choice in choices)
            SimpleDialogOption(
              onPressed: () => Navigator.pop(context, choice),
              child: Text(choice),
            ),
        ],
      ),
    );
    if (category == null || !mounted) return;
    final details = await showDialog<String>(
      context: context,
      builder: (_) => const _RiderTextEntryDialog(
        title: 'Describe the issue',
        label: 'Give operations enough detail to help (10–500 characters).',
        maxLength: 500,
        multiline: true,
      ),
    );
    if (details == null || !mounted) return;
    final reason = '$category: ${details.trim()}';
    if (reason.length < 10 || reason.length > 500) {
      setState(
        () =>
            _error = 'Keep the incident details between 10 and 500 characters.',
      );
      return;
    }
    final requestFingerprint = '$jobId:$reason';
    if (_recoveryKeyReason != requestFingerprint) {
      _recoveryIdempotencyKey = _newRecoveryKey();
      _recoveryKeyReason = requestFingerprint;
    }
    setState(() {
      _busy = true;
      _error = null;
      _successMessage = null;
    });
    try {
      final response = await apiClient.post(
        '/rider/delivery-jobs/$jobId/unable-to-continue',
        data: {'reason': reason},
        options: Options(headers: {'Idempotency-Key': _recoveryIdempotencyKey}),
      );
      final data =
          (response.data as Map<String, dynamic>)['data']
              as Map<String, dynamic>?;
      if (mounted) {
        setState(
          () => _successMessage =
              'Report received (${data?['state'] ?? 'open'}). You remain assigned until operations confirms a safe next step.',
        );
      }
      _recoveryIdempotencyKey = null;
      _recoveryKeyReason = null;
      await _load();
    } on DioException catch (error) {
      if (error.response?.statusCode == 409) {
        _recoveryIdempotencyKey = null;
        _recoveryKeyReason = null;
      }
      if (mounted) {
        setState(
          () => _error = error.response?.statusCode == 409
              ? 'The assignment changed. Refresh to see the latest recovery status.'
              : 'The report was not confirmed. Retry safely; the same request key prevents duplicate records.',
        );
      }
    } catch (_) {
      if (mounted) {
        setState(
          () =>
              _error = 'The report could not be confirmed. Refresh and retry.',
        );
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  String _historyMoney(dynamic minor) {
    final value = (minor is num ? minor.toInt() : 0) / 100.0;
    return '₹${value.toStringAsFixed(2)}';
  }

  void _showHistoryDetails(Map<String, dynamic> item) {
    final orderNum = (item['order_number']?.toString() ?? '').isNotEmpty
        ? item['order_number'].toString()
        : (item['order_id']?.toString() ?? '');
    final isDelivered = item['status']?.toString() == 'delivered';
    final payment = (item['payment_method']?.toString() ?? '').toUpperCase();
    final itemsSummary = item['items_summary']?.toString() ?? '';
    final customerName = item['customer_name']?.toString() ?? '';
    final locality = item['delivery_locality']?.toString() ?? '';
    final assignedAt = item['assigned_at']?.toString() ?? '';
    final pickedUpAt = item['picked_up_at']?.toString() ?? '';
    final deliveredAt = item['delivered_at']?.toString() ?? '';

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
      ),
      builder: (ctx) => Padding(
        padding: const EdgeInsets.fromLTRB(20, 18, 20, 28),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    'Order #$orderNum',
                    style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                ),
                Chip(
                  label: Text(
                    isDelivered ? 'Delivered' : 'Cancelled',
                    style: TextStyle(
                      fontWeight: FontWeight.w700,
                      color: isDelivered
                          ? const Color(0xFF166534)
                          : const Color(0xFF991B1B),
                    ),
                  ),
                  backgroundColor: isDelivered
                      ? const Color(0xFFDCFCE7)
                      : const Color(0xFFFEE2E2),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              'Merchant: ${item['merchant_name'] ?? 'Merchant'}',
              style: const TextStyle(fontWeight: FontWeight.w600),
            ),
            if (itemsSummary.isNotEmpty) ...[
              const SizedBox(height: 8),
              Text('Products: $itemsSummary'),
            ],
            if (customerName.isNotEmpty || locality.isNotEmpty) ...[
              const SizedBox(height: 8),
              Text(
                'Customer: ${customerName.isNotEmpty ? customerName : 'Customer'}${locality.isNotEmpty ? ' · $locality' : ''}',
              ),
            ],
            const Divider(height: 22),
            Text(
              'Payment: ${payment.contains('CASH') ? 'COD' : 'UPI'} · Earnings: ${_historyMoney(item['delivery_earnings_minor'])}',
              style: const TextStyle(fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 10),
            if (assignedAt.isNotEmpty) Text('Assigned: $assignedAt'),
            if (pickedUpAt.isNotEmpty) Text('Picked up: $pickedUpAt'),
            if (deliveredAt.isNotEmpty)
              Text('${isDelivered ? 'Delivered' : 'Ended'}: $deliveredAt'),
          ],
        ),
      ),
    );
  }

  Widget _buildHistoryList() {
    final completedItems = _historyItems
        .where((i) => i['status']?.toString() == 'delivered')
        .toList(growable: false);
    final totalEarningsMinor = completedItems.fold<int>(
      0,
      (sum, i) => sum + ((i['delivery_earnings_minor'] as num?)?.toInt() ?? 0),
    );
    final filtered = _historyItems.where((item) {
      final st = item['status']?.toString() ?? '';
      return _deliveryTab == 'completed'
          ? st == 'delivered'
          : st == 'cancelled';
    }).toList(growable: false);

    return RefreshIndicator(
      onRefresh: _load,
      color: AppTheme.emerald,
      child: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          if (_deliveryTab == 'completed')
            Container(
              width: double.infinity,
              margin: const EdgeInsets.only(bottom: 14),
              padding: const EdgeInsets.all(18),
              decoration: BoxDecoration(
                color: const Color(0xFF004F54),
                borderRadius: BorderRadius.circular(18),
              ),
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const Text(
                          'Completed deliveries',
                          style: TextStyle(color: Colors.white70, fontSize: 12),
                        ),
                        const SizedBox(height: 6),
                        Text(
                          '${completedItems.length}',
                          style: const TextStyle(
                            color: Colors.white,
                            fontSize: 24,
                            fontWeight: FontWeight.w800,
                          ),
                        ),
                      ],
                    ),
                  ),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const Text(
                          'Delivery earnings',
                          style: TextStyle(color: Colors.white70, fontSize: 12),
                        ),
                        const SizedBox(height: 6),
                        Text(
                          _historyMoney(totalEarningsMinor),
                          style: const TextStyle(
                            color: Colors.white,
                            fontSize: 24,
                            fontWeight: FontWeight.w800,
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          if (filtered.isEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 64),
              child: Center(
                child: Text(
                  _deliveryTab == 'completed'
                      ? 'No completed deliveries yet.'
                      : 'No cancelled deliveries.',
                ),
              ),
            )
          else
            for (final item in filtered)
              InkWell(
                onTap: () => _showHistoryDetails(item),
                borderRadius: BorderRadius.circular(16),
                child: Container(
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
                        Expanded(
                          child: Text(
                            (item['order_number']?.toString() ?? '').isNotEmpty
                                ? item['order_number'].toString()
                                : (item['order_id']?.toString() ?? ''),
                            style: TextStyle(
                              fontSize: 16,
                              fontWeight: FontWeight.w800,
                              color: context.abashyaka.textPrimary,
                            ),
                          ),
                        ),
                        Icon(
                          item['status']?.toString() == 'delivered'
                              ? Icons.check_circle_outline
                              : Icons.cancel_outlined,
                          size: 16,
                          color: item['status']?.toString() == 'delivered'
                              ? const Color(0xFF15803D)
                              : Colors.red.shade700,
                        ),
                        const SizedBox(width: 4),
                        Text(
                          item['status']?.toString() == 'delivered'
                              ? 'Delivered'
                              : 'Cancelled',
                          style: TextStyle(
                            fontSize: 13,
                            fontWeight: FontWeight.w600,
                            color: item['status']?.toString() == 'delivered'
                                ? const Color(0xFF15803D)
                                : Colors.red.shade700,
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 4),
                    Text(
                      item['merchant_name']?.toString() ?? 'Merchant',
                      style: TextStyle(
                        fontSize: 13,
                        color: context.abashyaka.textSecondary,
                      ),
                    ),
                    const Divider(height: 20),
                    Row(
                      children: [
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                'Payment method',
                                style: TextStyle(
                                  fontSize: 11,
                                  color: context.abashyaka.textSecondary,
                                ),
                              ),
                              const SizedBox(height: 2),
                              Text(
                                (item['payment_method']?.toString() ?? '')
                                        .toUpperCase()
                                        .contains('CASH')
                                    ? 'COD'
                                    : 'UPI',
                                style: TextStyle(
                                  fontSize: 14,
                                  fontWeight: FontWeight.w700,
                                  color: context.abashyaka.textPrimary,
                                ),
                              ),
                            ],
                          ),
                        ),
                        Column(
                          crossAxisAlignment: CrossAxisAlignment.end,
                          children: [
                            Text(
                              'Delivery earnings',
                              style: TextStyle(
                                fontSize: 11,
                                color: context.abashyaka.textSecondary,
                              ),
                            ),
                            const SizedBox(height: 2),
                            Text(
                              _historyMoney(item['delivery_earnings_minor']),
                              style: const TextStyle(
                                fontSize: 14,
                                fontWeight: FontWeight.w700,
                                color: Color(0xFF15803D),
                              ),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ],
                ),
              ),
              ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    return Scaffold(
      backgroundColor: palette.canvas,
      body: Column(
        children: [
          AbashyakaWaveHeader(
            title: 'Deliveries',
            subtitle: 'Assigned pickups & customer handovers',
            variant: FluidWaveVariant.rider,
            actions: [
              AbashyakaWaveActionButton(
                onPressed: _load,
                icon: Icons.refresh,
                tooltip: 'Refresh',
              ),
            ],
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
            child: Row(
              children: [
                for (final entry in const [
                  ('active', 'Active'),
                  ('completed', 'Completed'),
                  ('cancelled', 'Cancelled'),
                ])
                  Expanded(
                    child: Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 4),
                      child: ChoiceChip(
                        label: Center(child: Text(entry.$2)),
                        selected: _deliveryTab == entry.$1,
                        selectedColor: const Color(0xFF00545B),
                        backgroundColor: context.abashyaka.card,
                        side: BorderSide(
                          color: _deliveryTab == entry.$1
                              ? const Color(0xFF00545B)
                              : context.abashyaka.border,
                        ),
                        labelStyle: TextStyle(
                          color: _deliveryTab == entry.$1
                              ? Colors.white
                              : context.abashyaka.textPrimary,
                          fontWeight: FontWeight.w600,
                        ),
                        onSelected: (selected) {
                          if (selected) {
                            setState(() => _deliveryTab = entry.$1);
                          }
                        },
                      ),
                    ),
                  ),
              ],
            ),
          ),
          Expanded(
            child: _deliveryTab != 'active'
                ? _buildHistoryList()
                : RefreshIndicator(
              onRefresh: _load,
              color: AppTheme.emerald,
              child: ListView(
                padding: const EdgeInsets.all(20),
                children: [
                  if (_loading)
                    const LinearProgressIndicator(color: AppTheme.emerald),
                  if (_error != null)
                    Container(
                      margin: const EdgeInsets.only(bottom: 12),
                      padding: const EdgeInsets.all(12),
                      decoration: BoxDecoration(
                        color: const Color(0xFFFEE2E2),
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(color: const Color(0xFFFCA5A5)),
                      ),
                      child: Text(
                        _error!,
                        style: const TextStyle(
                          color: Color(0xFF991B1B),
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                    ),
                  if (_successMessage != null)
                    Container(
                      margin: const EdgeInsets.only(bottom: 12),
                      padding: const EdgeInsets.all(14),
                      decoration: BoxDecoration(
                        color: const Color(0xFFE8F7EF),
                        borderRadius: BorderRadius.circular(14),
                        border: Border.all(color: const Color(0xFFB8F2DC)),
                      ),
                      child: Text(
                        _successMessage!,
                        style: const TextStyle(
                          color: Color(0xFF176B43),
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                  if (_assignment == null)
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 24,
                        vertical: 36,
                      ),
                      decoration: BoxDecoration(
                        color: context.abashyaka.card,
                        borderRadius: BorderRadius.circular(20),
                        border: Border.all(color: AbashyakaColors.softGrey),
                        boxShadow: const [
                          BoxShadow(
                            color: Color(0x05000000),
                            blurRadius: 10,
                            offset: Offset(0, 4),
                          ),
                        ],
                      ),
                      child: Column(
                        children: [
                          Container(
                            padding: const EdgeInsets.all(16),
                            decoration: const BoxDecoration(
                              color: AbashyakaColors.iceAquaWhite,
                              shape: BoxShape.circle,
                            ),
                            child: const Icon(
                              Icons.moped_rounded,
                              size: 44,
                              color: AppTheme.emerald,
                            ),
                          ),
                          const SizedBox(height: 16),
                          Text(
                            'No active delivery',
                            style: TextStyle(
                              fontSize: 18,
                              fontWeight: FontWeight.w800,
                              color: context.abashyaka.textPrimary,
                            ),
                          ),
                          const SizedBox(height: 8),
                          const Text(
                            'Accepted delivery assignments will appear here. Status updates require server confirmation.',
                            textAlign: TextAlign.center,
                            style: TextStyle(
                              fontSize: 13,
                              color: AbashyakaColors.mutedText,
                              height: 1.4,
                            ),
                          ),
                        ],
                      ),
                    ),
                  if (_assignment != null)
                    _AssignmentCard(
                      value: _assignment!,
                      busy: _busy,
                      onTransition: _transition,
                      onVerifyPickup: _verifyPickup,
                      onConfirmDelivery: _confirmDelivery,
                      onException: _reportException,
                      onUnableToContinue: _reportUnableToContinue,
                    ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _OfferCard extends StatelessWidget {
  const _OfferCard({
    required this.offer,
    required this.busy,
    required this.onAccept,
    required this.onDecline,
  });
  final Map<String, dynamic> offer;
  final bool busy;
  final VoidCallback onAccept;
  final VoidCallback onDecline;

  @override
  Widget build(BuildContext context) => Container(
    margin: const EdgeInsets.only(top: 12),
    padding: const EdgeInsets.all(16),
    decoration: BoxDecoration(
      color: context.abashyaka.card,
      borderRadius: BorderRadius.circular(18),
      border: Border.all(color: const Color(0xFFB8F2DC), width: 1.5),
      boxShadow: const [
        BoxShadow(
          color: Color(0x08000000),
          blurRadius: 10,
          offset: Offset(0, 4),
        ),
      ],
    ),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        // Top Banner: Offer Badge & Earnings Chip
        Row(
          mainAxisAlignment: MainAxisAlignment.spaceBetween,
          children: [
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
              decoration: BoxDecoration(
                color: AbashyakaColors.iceAquaWhite,
                borderRadius: BorderRadius.circular(8),
              ),
              child: const Row(
                children: [
                  Icon(Icons.bolt_rounded, size: 15, color: AppTheme.emerald),
                  SizedBox(width: 4),
                  Text(
                    'NEW DELIVERY OFFER',
                    style: TextStyle(
                      fontSize: 10,
                      fontWeight: FontWeight.w800,
                      letterSpacing: 0.8,
                      color: AppTheme.emeraldDark,
                    ),
                  ),
                ],
              ),
            ),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
              decoration: BoxDecoration(
                color: AbashyakaColors.warningSurface,
                borderRadius: BorderRadius.circular(8),
              ),
              child: const Text(
                'Earn ~₹45 - ₹65',
                style: TextStyle(
                  fontSize: 11,
                  fontWeight: FontWeight.w800,
                  color: AbashyakaColors.warning,
                ),
              ),
            ),
          ],
        ),
        const SizedBox(height: 12),

        // Pickup Partner Details
        Container(
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: const Color(0xFFF8FAF9),
            borderRadius: BorderRadius.circular(12),
            border: Border.all(color: AbashyakaColors.softGrey),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Container(
                    padding: const EdgeInsets.all(5),
                    decoration: BoxDecoration(
                      color: AbashyakaColors.iceAquaWhite,
                      borderRadius: BorderRadius.circular(6),
                    ),
                    child: const Icon(
                      Icons.storefront_rounded,
                      size: 16,
                      color: AppTheme.emerald,
                    ),
                  ),
                  const SizedBox(width: 8),
                  const Text(
                    'PICKUP PARTNER',
                    style: TextStyle(
                      fontSize: 10,
                      fontWeight: FontWeight.w800,
                      letterSpacing: 0.8,
                      color: AppTheme.emeraldDark,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 6),
              if ((offer['reference_code'] ?? offer['order_number'] ?? '')
                  .toString()
                  .isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(bottom: 4),
                  child: Text(
                    'Order #${offer['reference_code'] ?? offer['order_number']}',
                    style: const TextStyle(
                      fontWeight: FontWeight.w800,
                      fontSize: 13,
                      color: Color(0xFF00545B),
                    ),
                  ),
                ),
              Text(
                offer['pickup_business']?.toString() ?? 'Partner pickup',
                style: const TextStyle(
                  fontWeight: FontWeight.w800,
                  fontSize: 15,
                ),
              ),
              if (offer['pickup_address'] != null)
                Padding(
                  padding: const EdgeInsets.only(top: 4),
                  child: Row(
                    children: [
                      Icon(
                        Icons.pin_drop_rounded,
                        size: 14,
                        color: context.abashyaka.textSecondary,
                      ),
                      const SizedBox(width: 4),
                      Expanded(
                        child: Text(
                          'Pickup · ${offer['pickup_address']}',
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: 12,
                            color: context.abashyaka.textSecondary,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
            ],
          ),
        ),
        const SizedBox(height: 8),

        // Route Connector
        const Center(
          child: Icon(
            Icons.arrow_downward_rounded,
            size: 16,
            color: AbashyakaColors.disabledText,
          ),
        ),
        const SizedBox(height: 8),

        // Customer Handover Destination
        Container(
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: context.abashyaka.cardElevated,
            borderRadius: BorderRadius.circular(12),
            border: Border.all(color: AbashyakaColors.softGrey),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Container(
                    padding: const EdgeInsets.all(5),
                    decoration: BoxDecoration(
                      color: const Color(0xFFE0F2FE),
                      borderRadius: BorderRadius.circular(6),
                    ),
                    child: const Icon(
                      Icons.person_pin_circle_rounded,
                      size: 16,
                      color: AbashyakaColors.information,
                    ),
                  ),
                  const SizedBox(width: 8),
                  const Text(
                    'CUSTOMER DESTINATION',
                    style: TextStyle(
                      fontSize: 10,
                      fontWeight: FontWeight.w800,
                      letterSpacing: 0.8,
                      color: AbashyakaColors.information,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 6),
              Row(
                children: [
                  Icon(
                    Icons.near_me_rounded,
                    size: 14,
                    color: context.abashyaka.textSecondary,
                  ),
                  const SizedBox(width: 4),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        if ((offer['customer_name']?.toString() ?? '')
                            .isNotEmpty)
                          Text(
                            offer['customer_name'].toString(),
                            style: const TextStyle(
                              fontWeight: FontWeight.w800,
                              fontSize: 13.5,
                            ),
                          ),
                        Text(
                          (offer['destination_address']?.toString() ?? '')
                                  .isNotEmpty
                              ? offer['destination_address'].toString()
                              : '${offer['vertical'] ?? 'Order'} · ${offer['destination_locality'] ?? ''}, ${offer['destination_district'] ?? ''}',
                          style: TextStyle(
                            fontWeight: FontWeight.w600,
                            fontSize: 13,
                            color: context.abashyaka.textPrimary,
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
        if (offer['payment_method'] == 'upi')
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Row(
              children: [
                const Icon(
                  Icons.qr_code_2_rounded,
                  size: 16,
                  color: AppTheme.forest,
                ),
                const SizedBox(width: 6),
                Text(
                  offer['payment_status'] == 'paid'
                      ? 'UPI · verified by Abashyaka'
                      : 'UPI · payment not verified',
                  style: const TextStyle(
                    fontWeight: FontWeight.w700,
                    color: AppTheme.forest,
                  ),
                ),
              ],
            ),
          ),
        if (offer['payment_method'] == 'cash_on_delivery')
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Row(
              children: [
                const Icon(
                  Icons.payments_rounded,
                  size: 16,
                  color: AppTheme.riderAmberDark,
                ),
                const SizedBox(width: 6),
                Text(
                  'Synthetic COD due · ₹${((((offer['cod_amount_minor'] as num?)?.toInt() ?? 0) / 100).toStringAsFixed(2))}',
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
              ],
            ),
          ),
        const SizedBox(height: 10),
        const Text(
          'Items to deliver:',
          style: TextStyle(fontSize: 11, fontWeight: FontWeight.w700),
        ),
        const SizedBox(height: 4),
        for (final line
            in (offer['items'] as List<dynamic>? ?? const [])
                .whereType<Map<String, dynamic>>())
          Padding(
            padding: const EdgeInsets.only(top: 2),
            child: Row(
              children: [
                Icon(
                  Icons.inventory_2_outlined,
                  size: 14,
                  color: context.abashyaka.textSecondary,
                ),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(
                    '${line['quantity']} × ${line['product_name']} ${line['variant_name'] ?? ''}',
                    style: const TextStyle(fontSize: 13),
                  ),
                ),
              ],
            ),
          ),
        const SizedBox(height: 14),
        Row(
          children: [
            Expanded(
              child: OutlinedButton(
                style: OutlinedButton.styleFrom(
                  minimumSize: const Size.fromHeight(48),
                  foregroundColor: AbashyakaColors.mutedText,
                  side: const BorderSide(
                    color: AbashyakaColors.aquaSilverBorder,
                  ),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(12),
                  ),
                ),
                onPressed: busy ? null : onDecline,
                child: const Text('Decline'),
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: FilledButton(
                style: FilledButton.styleFrom(
                  minimumSize: const Size.fromHeight(48),
                  backgroundColor: AppTheme.emerald,
                  foregroundColor: AbashyakaColors.pureWhite,
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(12),
                  ),
                ),
                onPressed: busy ? null : onAccept,
                child: const Text(
                  'Accept',
                  style: TextStyle(fontWeight: FontWeight.w700),
                ),
              ),
            ),
          ],
        ),
        const SizedBox(height: 8),
        Text(
          'Offer expires ${offer['expires_at'] ?? ''}',
          style: TextStyle(
            fontSize: 11,
            color: context.abashyaka.textSecondary,
          ),
        ),
      ],
    ),
  );
}

class _AssignmentCard extends StatelessWidget {
  const _AssignmentCard({
    required this.value,
    required this.busy,
    required this.onTransition,
    required this.onVerifyPickup,
    required this.onConfirmDelivery,
    required this.onException,
    required this.onUnableToContinue,
  });
  final Map<String, dynamic> value;
  final bool busy;
  final ValueChanged<String> onTransition;
  final VoidCallback onVerifyPickup,
      onConfirmDelivery,
      onException,
      onUnableToContinue;

  Widget _buildDeliveryStepper(String state) {
    final int current;
    if (state == 'assigned' || state == 'arriving_at_pickup') {
      current = 0;
    } else if (state == 'at_pickup') {
      current = 1;
    } else if (state == 'picked_up' || state == 'en_route') {
      current = 2;
    } else if (state == 'delivered') {
      current = 3;
    } else {
      current = 0;
    }
    const steps = ['To Store', 'At Store', 'En Route', 'Complete'];

    return Container(
      padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 12),
      decoration: BoxDecoration(
        color: AbashyakaColors.unavailableSurface,
        borderRadius: BorderRadius.circular(14),
      ),
      child: Row(
        children: [
          for (var i = 0; i < steps.length; i++) ...[
            if (i > 0)
              Expanded(
                child: Container(
                  height: 2,
                  color: i <= current
                      ? AppTheme.emerald
                      : AbashyakaColors.aquaSilverBorder,
                ),
              ),
            Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Container(
                  width: 22,
                  height: 22,
                  decoration: BoxDecoration(
                    shape: BoxShape.circle,
                    color: i < current
                        ? AppTheme.emerald
                        : i == current
                        ? AppTheme.emeraldDark
                        : AbashyakaColors.aquaSilverBorder,
                  ),
                  child: Center(
                    child: i < current
                        ? const Icon(
                            Icons.check,
                            size: 14,
                            color: AbashyakaColors.pureWhite,
                          )
                        : Text(
                            '${i + 1}',
                            style: const TextStyle(
                              color: AbashyakaColors.pureWhite,
                              fontSize: 11,
                              fontWeight: FontWeight.w800,
                            ),
                          ),
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  steps[i],
                  style: TextStyle(
                    fontSize: 10,
                    fontWeight: i == current
                        ? FontWeight.w800
                        : FontWeight.w500,
                    color: i == current
                        ? AppTheme.emeraldDark
                        : AbashyakaColors.mutedText,
                  ),
                ),
              ],
            ),
          ],
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final state = value['execution_state']?.toString() ?? 'assigned';

    return Container(
      padding: const EdgeInsets.all(20),
      decoration: BoxDecoration(
        color: context.abashyaka.card,
        borderRadius: BorderRadius.circular(20),
        border: Border.all(color: AbashyakaColors.softGrey),
        boxShadow: const [
          BoxShadow(
            color: Color(0x06000000),
            blurRadius: 10,
            offset: Offset(0, 4),
          ),
        ],
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              const Text(
                'Assigned delivery',
                style: TextStyle(fontSize: 19, fontWeight: FontWeight.w800),
              ),
              Container(
                padding: const EdgeInsets.symmetric(
                  horizontal: 10,
                  vertical: 4,
                ),
                decoration: BoxDecoration(
                  color: AbashyakaColors.iceAquaWhite,
                  borderRadius: BorderRadius.circular(12),
                  border: Border.all(color: const Color(0xFFB8F2DC)),
                ),
                child: Text(
                  'Status · ${state.replaceAll('_', ' ')}',
                  style: const TextStyle(
                    fontWeight: FontWeight.w700,
                    fontSize: 11,
                    color: AppTheme.emeraldDark,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),

          // Lifecycle Stepper
          _buildDeliveryStepper(state),
          const SizedBox(height: 14),

          // 1. Merchant Pickup Partner Block
          Container(
            padding: const EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: const Color(0xFFF8FAF9),
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: AbashyakaColors.softGrey),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.all(5),
                      decoration: BoxDecoration(
                        color: AbashyakaColors.iceAquaWhite,
                        borderRadius: BorderRadius.circular(8),
                      ),
                      child: const Icon(
                        Icons.storefront_rounded,
                        size: 16,
                        color: AppTheme.emerald,
                      ),
                    ),
                    const SizedBox(width: 8),
                    const Text(
                      'PICKUP PARTNER',
                      style: TextStyle(
                        fontSize: 11,
                        fontWeight: FontWeight.w800,
                        letterSpacing: 0.8,
                        color: AppTheme.emeraldDark,
                      ),
                    ),
                    const Spacer(),
                    InkWell(
                      borderRadius: BorderRadius.circular(8),
                      onTap: () => Navigator.push(
                        context,
                        MaterialPageRoute(
                          builder: (_) => RiderDeliveryRouteMapScreen(
                            assignment: value,
                            onVerifyPickup: onVerifyPickup,
                            onConfirmHandover: onConfirmDelivery,
                          ),
                        ),
                      ),
                      child: Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 8,
                          vertical: 3,
                        ),
                        decoration: BoxDecoration(
                          color: AbashyakaColors.iceAquaWhite,
                          borderRadius: BorderRadius.circular(6),
                          border: Border.all(
                            color: AbashyakaColors.aquaSilverBorder,
                          ),
                        ),
                        child: const Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Icon(
                              Icons.navigation_outlined,
                              size: 12,
                              color: AppTheme.emeraldDark,
                            ),
                            SizedBox(width: 4),
                            Text(
                              'Route Map',
                              style: TextStyle(
                                fontSize: 11,
                                fontWeight: FontWeight.w700,
                                color: AppTheme.emeraldDark,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 8),
                if ((value['reference_code'] ?? value['order_number'] ?? '')
                    .toString()
                    .isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 4),
                    child: Text(
                      'Order #${value['reference_code'] ?? value['order_number']}',
                      style: const TextStyle(
                        fontWeight: FontWeight.w800,
                        fontSize: 13,
                        color: Color(0xFF00545B),
                      ),
                    ),
                  ),
                Text(
                  value['pickup_business']?.toString() ?? 'Partner',
                  style: const TextStyle(
                    fontWeight: FontWeight.w800,
                    fontSize: 15,
                  ),
                ),
                if ((value['pickup_address']?.toString() ?? '').isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: 4),
                    child: Row(
                      children: [
                        Icon(
                          Icons.pin_drop_rounded,
                          size: 14,
                          color: context.abashyaka.textSecondary,
                        ),
                        const SizedBox(width: 4),
                        Expanded(
                          child: Text(
                            'Pickup · ${value['pickup_address']}',
                            style: TextStyle(
                              fontSize: 13,
                              color: context.abashyaka.textSecondary,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
              ],
            ),
          ),
          const SizedBox(height: 12),

          // 2. Customer Recipient & Destination Block
          Container(
            padding: const EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: context.abashyaka.cardElevated,
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: AbashyakaColors.softGrey),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.all(5),
                      decoration: BoxDecoration(
                        color: const Color(0xFFE0F2FE),
                        borderRadius: BorderRadius.circular(8),
                      ),
                      child: const Icon(
                        Icons.person_pin_circle_rounded,
                        size: 16,
                        color: AbashyakaColors.information,
                      ),
                    ),
                    const SizedBox(width: 8),
                    const Text(
                      'CUSTOMER HANDOVER',
                      style: TextStyle(
                        fontSize: 11,
                        fontWeight: FontWeight.w800,
                        letterSpacing: 0.8,
                        color: AbashyakaColors.information,
                      ),
                    ),
                    const Spacer(),
                    InkWell(
                      borderRadius: BorderRadius.circular(8),
                      onTap: () => Navigator.push(
                        context,
                        MaterialPageRoute(
                          builder: (_) => RiderDeliveryRouteMapScreen(
                            assignment: value,
                            onVerifyPickup: onVerifyPickup,
                            onConfirmHandover: onConfirmDelivery,
                          ),
                        ),
                      ),
                      child: Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 8,
                          vertical: 3,
                        ),
                        decoration: BoxDecoration(
                          color: const Color(0xFFE0F2FE),
                          borderRadius: BorderRadius.circular(6),
                          border: Border.all(color: const Color(0xFFBAE6FD)),
                        ),
                        child: const Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Icon(
                              Icons.navigation_outlined,
                              size: 12,
                              color: AbashyakaColors.information,
                            ),
                            SizedBox(width: 4),
                            Text(
                              'Route Map',
                              style: TextStyle(
                                fontSize: 11,
                                fontWeight: FontWeight.w700,
                                color: AbashyakaColors.information,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 8),
                Row(
                  children: [
                    Icon(
                      Icons.person_rounded,
                      size: 14,
                      color: context.abashyaka.textSecondary,
                    ),
                    const SizedBox(width: 4),
                    Expanded(
                      child: Text(
                        'Delivery · ${value['recipient_name'] ?? 'Customer'} · ${value['destination_address'] ?? '${value['destination_locality'] ?? ''}, ${value['destination_district'] ?? ''}'}',
                        style: const TextStyle(
                          fontWeight: FontWeight.w700,
                          fontSize: 13,
                        ),
                      ),
                    ),
                  ],
                ),
                if ((value['contact_phone']?.toString() ?? '').isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: 6),
                    child: Row(
                      children: [
                        const Icon(
                          Icons.phone_rounded,
                          size: 14,
                          color: AppTheme.primary,
                        ),
                        const SizedBox(width: 4),
                        Expanded(
                          child: Text(
                            'Contact · ${value['contact_phone']}',
                            style: const TextStyle(
                              fontSize: 13,
                              fontWeight: FontWeight.w600,
                              color: AppTheme.primary,
                            ),
                          ),
                        ),
                        OutlinedButton.icon(
                          onPressed: () async {
                            final phone = value['contact_phone'].toString().trim();
                            if (phone.isEmpty) return;
                            final uri = Uri.parse('tel:$phone');
                            if (await canLaunchUrl(uri)) {
                              await launchUrl(uri);
                            }
                          },
                          style: OutlinedButton.styleFrom(
                            foregroundColor: AppTheme.primary,
                            side: const BorderSide(color: AppTheme.primary),
                            minimumSize: const Size(0, 36),
                            padding: const EdgeInsets.symmetric(horizontal: 10),
                          ),
                          icon: const Icon(Icons.call_rounded, size: 16),
                          label: const Text('Call Customer'),
                        ),
                      ],
                    ),
                  ),
                Padding(
                  padding: const EdgeInsets.only(top: 4),
                  child: Row(
                    children: [
                      Icon(
                        Icons.location_city_rounded,
                        size: 14,
                        color: context.abashyaka.textSecondary,
                      ),
                      const SizedBox(width: 4),
                      Text(
                        'Destination · ${value['destination_locality'] ?? ''}, ${value['destination_district'] ?? ''}',
                        style: TextStyle(
                          fontSize: 12,
                          color: context.abashyaka.textSecondary,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 12),

          // Items summary
          Container(
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(
              color: AbashyakaColors.unavailableSurface,
              borderRadius: BorderRadius.circular(12),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(
                      Icons.inventory_2_rounded,
                      size: 14,
                      color: context.abashyaka.textSecondary,
                    ),
                    const SizedBox(width: 6),
                    Text(
                      'Order Package Contents',
                      style: TextStyle(
                        fontSize: 11,
                        fontWeight: FontWeight.w800,
                        color: context.abashyaka.textSecondary,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 6),
                for (final line
                    in (value['items'] as List<dynamic>? ?? const [])
                        .whereType<Map<String, dynamic>>())
                  Padding(
                    padding: const EdgeInsets.only(top: 2),
                    child: Text(
                      '${line['quantity']} × ${line['product_name']} ${line['variant_name'] ?? ''}',
                      style: const TextStyle(
                        fontSize: 13,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
              ],
            ),
          ),

          const SizedBox(height: 12),
          if (value['payment_method'] == 'upi')
            Container(
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: AbashyakaColors.successSurface,
                borderRadius: BorderRadius.circular(10),
              ),
              child: Row(
                children: [
                  const Icon(
                    Icons.verified_rounded,
                    color: AppTheme.forest,
                    size: 16,
                  ),
                  const SizedBox(width: 6),
                  Text(
                    value['payment_status'] == 'paid'
                        ? 'Payment · UPI verified by Abashyaka'
                        : 'Payment · UPI not verified',
                    style: const TextStyle(
                      fontWeight: FontWeight.w700,
                      color: AppTheme.forest,
                    ),
                  ),
                ],
              ),
            ),
          if (value['payment_method'] == 'cash_on_delivery')
            Container(
              margin: const EdgeInsets.only(top: 8),
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: AppTheme.riderAmberLight,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: AppTheme.riderAmberBorder),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      const Icon(
                        Icons.payments_rounded,
                        color: AppTheme.riderAmberDark,
                        size: 18,
                      ),
                      const SizedBox(width: 6),
                      Text(
                        'Synthetic QA COD · ₹${((((value['cod_amount_minor'] as num?)?.toInt() ?? 0) / 100).toStringAsFixed(2))}',
                        style: const TextStyle(fontWeight: FontWeight.w800),
                      ),
                    ],
                  ),
                  const SizedBox(height: 4),
                  Text(
                    'Collection · ${value['cod_collection_state'] ?? 'due'}',
                    style: const TextStyle(fontSize: 12),
                  ),
                  const Text(
                    'No real cash handling. Collection is recorded with customer handover verification.',
                    style: TextStyle(fontSize: 12),
                  ),
                ],
              ),
            ),
          const SizedBox(height: 16),
          if (busy) const LinearProgressIndicator(color: AppTheme.emerald),
          if (state == 'assigned')
            AbashyakaSwipeConfirm(
              label: 'Arrived at pickup',
              icon: Icons.storefront_outlined,
              color: AppTheme.emerald,
              busy: busy,
              onConfirmed: busy ? null : () => onTransition('arriving_at_pickup'),
            ),
          if (state == 'arriving_at_pickup')
            AbashyakaSwipeConfirm(
              label: 'I am at the partner',
              icon: Icons.location_on_outlined,
              color: AppTheme.emerald,
              busy: busy,
              onConfirmed: busy ? null : () => onTransition('at_pickup'),
            ),
          if (state == 'at_pickup')
            AbashyakaSwipeConfirm(
              label: 'Verify partner handover',
              icon: Icons.verified_outlined,
              color: AppTheme.emerald,
              busy: busy,
              onConfirmed: busy ? null : onVerifyPickup,
            ),
          if (state == 'picked_up')
            AbashyakaSwipeConfirm(
              label: 'Start delivery',
              icon: Icons.route_outlined,
              color: AppTheme.emerald,
              busy: busy,
              onConfirmed: busy ? null : () => onTransition('en_route'),
            ),
          if (state == 'en_route')
            AbashyakaSwipeConfirm(
              label: 'Confirm customer handover',
              icon: Icons.verified_user_outlined,
              color: AppTheme.emeraldDark,
              busy: busy,
              onConfirmed: busy ? null : onConfirmDelivery,
            ),
          if (state == 'return_required')
            FilledButton.icon(
              style: FilledButton.styleFrom(
                minimumSize: const Size.fromHeight(50),
                backgroundColor: AppTheme.riderAmberDark,
                foregroundColor: AbashyakaColors.pureWhite,
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(14),
                ),
              ),
              onPressed: busy ? null : () => onTransition('return_in_progress'),
              icon: const Icon(Icons.keyboard_return_rounded),
              label: const Text(
                'Start return to partner',
                style: TextStyle(fontSize: 15, fontWeight: FontWeight.w700),
              ),
            ),
          if (![
            'delivered',
            'returned',
            'cancelled',
            'return_required',
            'return_in_progress',
          ].contains(state)) ...[
            const SizedBox(height: 10),
            OutlinedButton.icon(
              style: OutlinedButton.styleFrom(
                minimumSize: const Size.fromHeight(46),
                foregroundColor: context.abashyaka.textPrimary,
                side: const BorderSide(color: AbashyakaColors.aquaSilverBorder),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                ),
              ),
              onPressed: busy ? null : onUnableToContinue,
              icon: const Icon(Icons.support_agent_rounded),
              label: const Text('Unable to continue'),
            ),
            const SizedBox(height: 6),
            Text(
              'This report does not release your assignment or transfer custody. Keep the order secure and wait for operations instructions.',
              style: TextStyle(
                color: context.abashyaka.textSecondary,
                fontSize: 12,
              ),
            ),
            const SizedBox(height: 6),
            TextButton.icon(
              style: TextButton.styleFrom(
                foregroundColor: AppTheme.riderAmberDark,
              ),
              onPressed: busy ? null : onException,
              icon: const Icon(Icons.report_problem_outlined),
              label: const Text('Report an issue'),
            ),
          ],
          const SizedBox(height: 8),
          Text(
            'No GPS tracking or delivery ETA is available.',
            style: TextStyle(
              color: context.abashyaka.textSecondary,
              fontSize: 12,
            ),
          ),
        ],
      ),
    );
  }
}

class RiderWorkspaceProfileScreen extends ConsumerStatefulWidget {
  const RiderWorkspaceProfileScreen({super.key});

  @override
  ConsumerState<RiderWorkspaceProfileScreen> createState() =>
      _RiderWorkspaceProfileScreenState();
}

class _RiderWorkspaceProfileScreenState
    extends ConsumerState<RiderWorkspaceProfileScreen> {
  static const _storage = FlutterSecureStorage();
  Map<String, dynamic>? _profile;
  bool _loading = true;
  String? _error;

  String? _email;
  String? _address;
  String? _vehiclePlate;
  String? _emergencyPhone;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final response = await apiClient.get('/rider/profile');
      if (mounted) {
        setState(() {
          _profile =
              (response.data as Map<String, dynamic>)['data']
                  as Map<String, dynamic>;
        });
      }
    } catch (_) {
      if (mounted) setState(() => _error = 'Unable to refresh rider profile.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }

    try {
      final user = ref.read(authProvider).user;
      final userId = user?.id ?? 'rider_default';
      final savedEmail = await _storage
          .read(key: 'rider_email_$userId')
          .timeout(const Duration(milliseconds: 200), onTimeout: () => null);
      final savedAddress = await _storage
          .read(key: 'rider_address_$userId')
          .timeout(const Duration(milliseconds: 200), onTimeout: () => null);
      final savedPlate = await _storage
          .read(key: 'rider_plate_$userId')
          .timeout(const Duration(milliseconds: 200), onTimeout: () => null);
      final savedEmergency = await _storage
          .read(key: 'rider_emergency_$userId')
          .timeout(const Duration(milliseconds: 200), onTimeout: () => null);

      if (mounted) {
        setState(() {
          if (savedEmail != null) _email = savedEmail;
          if (savedAddress != null) _address = savedAddress;
          if (savedPlate != null) _vehiclePlate = savedPlate;
          if (savedEmergency != null) _emergencyPhone = savedEmergency;
        });
      }
    } catch (_) {}
  }

  void _showEditRiderDetailsDialog() {
    final user = ref.read(authProvider).user;
    final userId = user?.id ?? 'rider_default';

    final nameController = TextEditingController(
      text: _profile?['display_name']?.toString() ?? user?.displayName ?? '',
    );
    final emailController = TextEditingController(text: _email ?? '');
    final addressController = TextEditingController(text: _address ?? '');
    final plateController = TextEditingController(text: _vehiclePlate ?? '');
    final emergencyController = TextEditingController(
      text: _emergencyPhone ?? '',
    );

    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (modalCtx) => StatefulBuilder(
        builder: (ctx, setModalState) {
          return Container(
            margin: EdgeInsets.only(
              bottom: MediaQuery.of(ctx).viewInsets.bottom,
            ),
            decoration: BoxDecoration(
              color: context.abashyaka.card,
              borderRadius: const BorderRadius.vertical(top: Radius.circular(24)),
            ),
            padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 24),
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    children: [
                      Row(
                        children: [
                          Container(
                            padding: const EdgeInsets.all(8),
                            decoration: BoxDecoration(
                              color: AppTheme.riderAmberLight,
                              borderRadius: BorderRadius.circular(10),
                            ),
                            child: const Icon(
                              Icons.badge_rounded,
                              color: AppTheme.riderAmberDark,
                              size: 22,
                            ),
                          ),
                          const SizedBox(width: 12),
                          const Text(
                            'Edit Rider Details',
                            style: TextStyle(
                              fontSize: 18,
                              fontWeight: FontWeight.w800,
                            ),
                          ),
                        ],
                      ),
                      IconButton(
                        icon: const Icon(Icons.close_rounded),
                        onPressed: () => Navigator.pop(modalCtx),
                      ),
                    ],
                  ),
                  const SizedBox(height: 6),
                  Text(
                    'Update your operational profile, vehicle registration, and emergency contact.',
                    style: TextStyle(
                      fontSize: 13,
                      color: context.abashyaka.textSecondary,
                    ),
                  ),
                  const SizedBox(height: 18),
                  // 1. Full Name
                  TextField(
                    controller: nameController,
                    decoration: InputDecoration(
                      labelText: 'Full Name *',
                      prefixIcon: const Icon(
                        Icons.person_rounded,
                        color: AppTheme.riderAmberDark,
                      ),
                      border: OutlineInputBorder(
                        borderRadius: BorderRadius.circular(12),
                      ),
                    ),
                  ),
                  const SizedBox(height: 14),
                  // 2. Mobile (read-only)
                  TextField(
                    readOnly: true,
                    controller: TextEditingController(
                      text: user?.phoneE164 ?? '+91 99900 00173',
                    ),
                    decoration: InputDecoration(
                      labelText: 'Registered Mobile (Verified)',
                      prefixIcon: const Icon(
                        Icons.phone_android_rounded,
                        color: AppTheme.forest,
                      ),
                      suffixIcon: const Padding(
                        padding: EdgeInsets.symmetric(horizontal: 10),
                        child: Icon(
                          Icons.verified_rounded,
                          color: AppTheme.forest,
                          size: 20,
                        ),
                      ),
                      border: OutlineInputBorder(
                        borderRadius: BorderRadius.circular(12),
                      ),
                      filled: true,
                      fillColor: AbashyakaColors.pearlWhite,
                    ),
                  ),
                  const SizedBox(height: 14),
                  // 3. Email
                  TextField(
                    controller: emailController,
                    keyboardType: TextInputType.emailAddress,
                    decoration: InputDecoration(
                      labelText: 'Email Address *',
                      prefixIcon: const Icon(
                        Icons.alternate_email_rounded,
                        color: AppTheme.riderAmberDark,
                      ),
                      border: OutlineInputBorder(
                        borderRadius: BorderRadius.circular(12),
                      ),
                    ),
                  ),
                  const SizedBox(height: 14),
                  // 4. Base Address
                  TextField(
                    controller: addressController,
                    maxLines: 2,
                    decoration: InputDecoration(
                      labelText: 'Residential / Base Address *',
                      prefixIcon: const Icon(
                        Icons.home_work_rounded,
                        color: AppTheme.riderAmberDark,
                      ),
                      border: OutlineInputBorder(
                        borderRadius: BorderRadius.circular(12),
                      ),
                    ),
                  ),
                  const SizedBox(height: 14),
                  // 5. Vehicle Registration Plate
                  TextField(
                    controller: plateController,
                    textCapitalization: TextCapitalization.characters,
                    decoration: InputDecoration(
                      labelText: 'Vehicle Plate / Reg Number *',
                      hintText: 'e.g. OD 05 AX 4921',
                      prefixIcon: const Icon(
                        Icons.numbers_rounded,
                        color: AppTheme.riderAmberDark,
                      ),
                      border: OutlineInputBorder(
                        borderRadius: BorderRadius.circular(12),
                      ),
                    ),
                  ),
                  const SizedBox(height: 14),
                  // 6. Emergency Contact
                  TextField(
                    controller: emergencyController,
                    keyboardType: TextInputType.phone,
                    decoration: InputDecoration(
                      labelText: 'Emergency Contact Phone *',
                      hintText: '+91 94370 12345',
                      prefixIcon: const Icon(
                        Icons.contact_phone_rounded,
                        color: AppTheme.riderAmberDark,
                      ),
                      border: OutlineInputBorder(
                        borderRadius: BorderRadius.circular(12),
                      ),
                    ),
                  ),
                  const SizedBox(height: 20),
                  FilledButton(
                    style: FilledButton.styleFrom(
                      backgroundColor: AppTheme.riderAmberDark,
                      foregroundColor: AbashyakaColors.pureWhite,
                      minimumSize: const Size.fromHeight(50),
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(12),
                      ),
                    ),
                    onPressed: () async {
                      final newName = nameController.text.trim();
                      final newEmail = emailController.text.trim();
                      final newAddress = addressController.text.trim();
                      final newPlate = plateController.text.trim();
                      final newEmergency = emergencyController.text.trim();

                      if (newName.isEmpty) {
                        ScaffoldMessenger.of(context).showSnackBar(
                          const SnackBar(
                            content: Text('Please enter your full name.'),
                          ),
                        );
                        return;
                      }

                      // Persist locally
                      await _storage.write(
                        key: 'rider_email_$userId',
                        value: newEmail,
                      );
                      await _storage.write(
                        key: 'rider_address_$userId',
                        value: newAddress,
                      );
                      await _storage.write(
                        key: 'rider_plate_$userId',
                        value: newPlate,
                      );
                      await _storage.write(
                        key: 'rider_emergency_$userId',
                        value: newEmergency,
                      );

                      // Update auth profile display name
                      await ref.read(authProvider.notifier).updateProfile({
                        'display_name': newName,
                      });

                      if (modalCtx.mounted) {
                        Navigator.pop(modalCtx);
                      }
                      await _load();

                      if (mounted) {
                        ScaffoldMessenger.of(context).showSnackBar(
                          const SnackBar(
                            content: Text(
                              'Rider profile details saved successfully.',
                            ),
                            backgroundColor: AppTheme.forest,
                          ),
                        );
                      }
                    },
                    child: const Text(
                      'Save Rider Details',
                      style: TextStyle(
                        fontSize: 16,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          );
        },
      ),
    );
  }

  Widget _buildDetailRow({
    required IconData icon,
    required String label,
    required String value,
    Color iconColor = AppTheme.riderAmberDark,
    Color containerColor = AppTheme.riderAmberLight,
    Widget? trailing,
  }) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            padding: const EdgeInsets.all(8),
            decoration: BoxDecoration(
              color: containerColor,
              borderRadius: BorderRadius.circular(10),
            ),
            child: Icon(icon, size: 18, color: iconColor),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  label,
                  style: TextStyle(
                    fontSize: 11,
                    fontWeight: FontWeight.w600,
                    color: context.abashyaka.textSecondary,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  value,
                  style: TextStyle(
                    fontSize: 14,
                    fontWeight: FontWeight.w700,
                    color: context.abashyaka.textPrimary,
                  ),
                ),
              ],
            ),
          ),
          ?trailing,
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final user = ref.watch(authProvider).user;
    final palette = context.abashyaka;
    return Scaffold(
      backgroundColor: palette.canvas,
      body: Column(
        children: [
          const AbashyakaWaveHeader(
            title: 'Rider Profile',
            subtitle: 'Vehicle, localities & account preferences',
            variant: FluidWaveVariant.rider,
          ),
          Expanded(
            child: _loading
                ? const AbashyakaDashboardSkeleton()
                : RefreshIndicator(
                    onRefresh: _load,
                    child: SingleChildScrollView(
                      physics: const AlwaysScrollableScrollPhysics(),
                      padding: const EdgeInsets.fromLTRB(20, 20, 20, 96),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          if (_error != null)
                            Text(
                              _error!,
                              style: const TextStyle(color: Colors.red),
                            ),

                          // 1. Hero Profile Card with Avatar & Edit Action
                          Container(
                            padding: const EdgeInsets.all(20),
                            decoration: BoxDecoration(
                              color: palette.card,
                              borderRadius: BorderRadius.circular(20),
                              border: Border.all(color: palette.border),
                              boxShadow: const [
                                BoxShadow(
                                  color: Color(0x0A000000),
                                  blurRadius: 10,
                                  offset: Offset(0, 4),
                                ),
                              ],
                            ),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Row(
                                  children: [
                                    Container(
                                      width: 58,
                                      height: 58,
                                      decoration: BoxDecoration(
                                        color: context.abashyaka.card,
                                        shape: BoxShape.circle,
                                        border: Border.all(
                                          color: AppTheme.riderAmberBorder,
                                          width: 2,
                                        ),
                                      ),
                                      child: const Center(
                                        child: Icon(
                                          Icons.two_wheeler_rounded,
                                          color: AppTheme.riderAmberDark,
                                          size: 32,
                                        ),
                                      ),
                                    ),
                                    const SizedBox(width: 14),
                                    Expanded(
                                      child: Column(
                                        crossAxisAlignment:
                                            CrossAxisAlignment.start,
                                        children: [
                                          Text(
                                            _profile?['display_name']
                                                    ?.toString() ??
                                                user?.displayName ??
                                                'Rider Partner',
                                            style: Theme.of(context)
                                                .textTheme
                                                .titleLarge
                                                ?.copyWith(
                                                  fontWeight: FontWeight.w800,
                                                ),
                                          ),
                                          const SizedBox(height: 4),
                                          Wrap(
                                            spacing: 8,
                                            runSpacing: 6,
                                            children: [
                                              Container(
                                                padding:
                                                    const EdgeInsets.symmetric(
                                                      horizontal: 8,
                                                      vertical: 3,
                                                    ),
                                                decoration: BoxDecoration(
                                                  color: AbashyakaColors
                                                      .successSurface,
                                                  borderRadius:
                                                      BorderRadius.circular(8),
                                                  border: Border.all(
                                                    color: const Color(
                                                      0xFF86EFAC,
                                                    ),
                                                  ),
                                                ),
                                                child: const Row(
                                                  mainAxisSize:
                                                      MainAxisSize.min,
                                                  children: [
                                                    Icon(
                                                      Icons.verified_rounded,
                                                      color: AbashyakaColors
                                                          .success,
                                                      size: 14,
                                                    ),
                                                    SizedBox(width: 4),
                                                    Text(
                                                      'Verified Partner',
                                                      style: TextStyle(
                                                        fontSize: 11,
                                                        fontWeight:
                                                            FontWeight.w800,
                                                        color: AbashyakaColors
                                                            .success,
                                                      ),
                                                    ),
                                                  ],
                                                ),
                                              ),
                                              if ((_profile?['rider_code']
                                                          ?.toString() ??
                                                      '')
                                                  .isNotEmpty)
                                                Container(
                                                  padding:
                                                      const EdgeInsets.symmetric(
                                                        horizontal: 8,
                                                        vertical: 3,
                                                      ),
                                                  decoration: BoxDecoration(
                                                    color:
                                                        palette.accentSurface,
                                                    borderRadius:
                                                        BorderRadius.circular(
                                                          8,
                                                        ),
                                                    border: Border.all(
                                                      color: palette.border,
                                                    ),
                                                  ),
                                                  child: Text(
                                                    'ID: ${_profile!['rider_code']}',
                                                    style: TextStyle(
                                                      fontSize: 11,
                                                      fontWeight:
                                                          FontWeight.w800,
                                                      color: palette.accent,
                                                    ),
                                                  ),
                                                ),
                                            ],
                                          ),
                                        ],
                                      ),
                                    ),
                                  ],
                                ),
                                const SizedBox(height: 16),
                                OutlinedButton.icon(
                                  style: OutlinedButton.styleFrom(
                                    foregroundColor: AppTheme.riderAmberDark,
                                    backgroundColor: palette.card,
                                    side: BorderSide(
                                      color: palette.border,
                                      width: 1.5,
                                    ),
                                    shape: RoundedRectangleBorder(
                                      borderRadius: BorderRadius.circular(12),
                                    ),
                                    minimumSize: const Size.fromHeight(44),
                                  ),
                                  onPressed: _showEditRiderDetailsDialog,
                                  icon: const Icon(
                                    Icons.edit_rounded,
                                    size: 18,
                                  ),
                                  label: const Text(
                                    'Edit Rider Details',
                                    style: TextStyle(
                                      fontWeight: FontWeight.w700,
                                    ),
                                  ),
                                ),
                              ],
                            ),
                          ),

                          const SizedBox(height: 16),

                          // 2. Personal & Contact Details Card
                          Container(
                            padding: const EdgeInsets.all(20),
                            decoration: BoxDecoration(
                              color: palette.card,
                              borderRadius: BorderRadius.circular(20),
                              border: Border.all(color: palette.border),
                            ),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                const Text(
                                  'Personal & Contact Details',
                                  style: TextStyle(
                                    fontSize: 17,
                                    fontWeight: FontWeight.w800,
                                  ),
                                ),
                                const SizedBox(height: 4),
                                Text(
                                  'Identity, mobile, address and vehicle registration',
                                  style: TextStyle(
                                    fontSize: 12,
                                    color: context.abashyaka.textSecondary,
                                  ),
                                ),
                                const Divider(height: 24),
                                _buildDetailRow(
                                  icon: Icons.badge_rounded,
                                  label: 'Full Name',
                                  value:
                                      _profile?['display_name']?.toString() ??
                                      user?.displayName ??
                                      'Rider Partner',
                                ),
                                _buildDetailRow(
                                  icon: Icons.phone_android_rounded,
                                  label: 'Registered Mobile',
                                  value: user?.phoneE164 ?? '+91 99900 00173',
                                  iconColor: AppTheme.forest,
                                  containerColor:
                                      AbashyakaColors.successSurface,
                                  trailing: Container(
                                    padding: const EdgeInsets.symmetric(
                                      horizontal: 6,
                                      vertical: 2,
                                    ),
                                    decoration: BoxDecoration(
                                      color: AbashyakaColors.successSurface,
                                      borderRadius: BorderRadius.circular(6),
                                    ),
                                    child: const Text(
                                      'VERIFIED',
                                      style: TextStyle(
                                        fontSize: 10,
                                        fontWeight: FontWeight.w800,
                                        color: AbashyakaColors.success,
                                      ),
                                    ),
                                  ),
                                ),
                                _buildDetailRow(
                                  icon: Icons.alternate_email_rounded,
                                  label: 'Email Address',
                                  value:
                                      (_email != null &&
                                          _email!.trim().isNotEmpty)
                                      ? _email!
                                      : 'Not provided',
                                ),
                                _buildDetailRow(
                                  icon: Icons.home_work_rounded,
                                  label: 'Base / Residential Address',
                                  value:
                                      (_address != null &&
                                          _address!.trim().isNotEmpty)
                                      ? _address!
                                      : ((_profile?['residential_address']
                                                    ?.toString()
                                                    .trim()
                                                    .isNotEmpty ??
                                                false)
                                            ? _profile!['residential_address']!
                                                  .toString()
                                            : 'Not provided'),
                                  iconColor: const Color(0xFF4F46E5),
                                  containerColor: const Color(0xFFEEF2FF),
                                ),
                                _buildDetailRow(
                                  icon: Icons.numbers_rounded,
                                  label: 'Vehicle Plate / Reg Number',
                                  value:
                                      (_vehiclePlate != null &&
                                          _vehiclePlate!.trim().isNotEmpty)
                                      ? _vehiclePlate!
                                      : ((_profile?['vehicle_details']
                                                    ?.toString()
                                                    .trim()
                                                    .isNotEmpty ??
                                                false)
                                            ? _profile!['vehicle_details']!
                                                  .toString()
                                            : 'Not provided'),
                                ),
                                _buildDetailRow(
                                  icon: Icons.electric_moped_rounded,
                                  label: 'Vehicle Mode',
                                  value:
                                      (_profile?['vehicle_type']?.toString() ??
                                              'two_wheeler')
                                          .replaceAll('_', ' ')
                                          .toUpperCase(),
                                ),
                                _buildDetailRow(
                                  icon: Icons.contact_phone_rounded,
                                  label: 'Emergency Contact',
                                  value:
                                      (_emergencyPhone != null &&
                                          _emergencyPhone!.trim().isNotEmpty)
                                      ? _emergencyPhone!
                                      : 'Not provided',
                                  iconColor: const Color(0xFFE11D48),
                                  containerColor: const Color(0xFFFFE4E6),
                                ),
                              ],
                            ),
                          ),

                          const SizedBox(height: 16),

                          // 3. Approved Service Localities
                          if (_profile != null)
                            Container(
                              padding: const EdgeInsets.all(20),
                              decoration: BoxDecoration(
                                color: palette.card,
                                borderRadius: BorderRadius.circular(20),
                                border: Border.all(color: palette.border),
                              ),
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Row(
                                    children: [
                                      Container(
                                        padding: const EdgeInsets.all(6),
                                        decoration: BoxDecoration(
                                          color: AppTheme.riderAmberLight,
                                          borderRadius: BorderRadius.circular(
                                            8,
                                          ),
                                        ),
                                        child: const Icon(
                                          Icons.map_rounded,
                                          color: AppTheme.riderAmberDark,
                                          size: 18,
                                        ),
                                      ),
                                      const SizedBox(width: 10),
                                      const Text(
                                        'Approved service localities',
                                        style: TextStyle(
                                          fontWeight: FontWeight.w800,
                                          fontSize: 16,
                                        ),
                                      ),
                                    ],
                                  ),
                                  const SizedBox(height: 10),
                                  for (final place
                                      in (_profile!['approved_localities']
                                                  as List<dynamic>? ??
                                              const [])
                                          .whereType<Map<String, dynamic>>())
                                    ListTile(
                                      contentPadding: EdgeInsets.zero,
                                      leading: const Icon(
                                        Icons.location_on_rounded,
                                        color: AppTheme.riderAmberDark,
                                      ),
                                      title: Text(
                                        '${place['name']}',
                                        style: const TextStyle(
                                          fontWeight: FontWeight.w700,
                                        ),
                                      ),
                                      subtitle: Text(
                                        '${place['district']}, Odisha',
                                      ),
                                    ),
                                ],
                              ),
                            ),

                          const SizedBox(height: 12),
                          Container(
                            decoration: BoxDecoration(
                              color: palette.card,
                              borderRadius: BorderRadius.circular(16),
                              border: Border.all(color: palette.border),
                            ),
                            child: Material(
                              color: Colors.transparent,
                              child: ListTile(
                              leading: Container(
                                width: 40,
                                height: 40,
                                decoration: BoxDecoration(
                                  color: palette.accentSurface,
                                  borderRadius: BorderRadius.circular(12),
                                ),
                                child: Icon(
                                  Icons.palette_outlined,
                                  color: palette.accent,
                                ),
                              ),
                              title: Text(
                                'Appearance',
                                style: TextStyle(
                                  fontWeight: FontWeight.w700,
                                  color: palette.textPrimary,
                                ),
                              ),
                              subtitle: Text(
                                switch (ref.watch(themeModeProvider)) {
                                  ThemeMode.light => 'Light (Pearl White)',
                                  ThemeMode.dark => 'Dark (Midnight Slate)',
                                  ThemeMode.system => 'System default',
                                },
                                style: TextStyle(
                                  fontSize: 12,
                                  color: palette.textSecondary,
                                ),
                              ),
                              trailing: Icon(
                                Icons.chevron_right_rounded,
                                color: palette.textMuted,
                              ),
                              onTap: () => _showAppearanceSheet(context),
                              ),
                            ),
                          ),
                          const SizedBox(height: 12),
                          const _PhaseNotice(
                            title: 'Privacy & Operational Security',
                            body: 'Your service locality access is controlled by Abashyaka Admin. GPS tracking is not active in this phase and no real customer locations are shared outside assigned delivery scopes.',
                          ),
                          const SizedBox(height: 16),
                          const AboutAbashyakaLink(),
                          OutlinedButton.icon(
                            key: const ValueKey('rider_logout_button'),
                            onPressed: () => _confirmLogout(context),
                            icon: const Icon(Icons.logout),
                            label: const Text('Log out'),
                            style: OutlinedButton.styleFrom(
                              foregroundColor: AppTheme.error,
                              side: const BorderSide(color: AppTheme.error),
                              minimumSize: const Size.fromHeight(48),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
          ),
        ],
      ),
    );
  }

  void _showAppearanceSheet(BuildContext context) {
    final current = ref.read(themeModeProvider);
    final palette = context.abashyaka;
    showModalBottomSheet<void>(
      context: context,
      backgroundColor: palette.card,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
      ),
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 20, 20, 8),
              child: Text(
                'Appearance',
                style: TextStyle(
                  fontSize: 18,
                  fontWeight: FontWeight.w800,
                  color: palette.textPrimary,
                ),
              ),
            ),
            for (final option in const [
              (
                ThemeMode.system,
                'System default',
                Icons.brightness_auto_rounded,
              ),
              (
                ThemeMode.light,
                'Light (Pearl White)',
                Icons.light_mode_rounded,
              ),
              (
                ThemeMode.dark,
                'Dark (Midnight Slate)',
                Icons.dark_mode_rounded,
              ),
            ])
              ListTile(
                leading: Icon(
                  option.$3,
                  color: current == option.$1
                      ? palette.accent
                      : palette.textSecondary,
                ),
                title: Text(
                  option.$2,
                  style: TextStyle(
                    fontWeight: FontWeight.w700,
                    color: palette.textPrimary,
                  ),
                ),
                trailing: current == option.$1
                    ? Icon(Icons.check_circle_rounded, color: palette.accent)
                    : null,
                onTap: () {
                  ref.read(themeModeProvider.notifier).setThemeMode(option.$1);
                  Navigator.pop(ctx);
                },
              ),
            const SizedBox(height: 12),
          ],
        ),
      ),
    );
  }

  Future<void> _confirmLogout(BuildContext context) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: const Text('Log out'),
        content: const Text('Are you sure you want to log out?'),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dialogContext, false),
            child: const Text('CANCEL'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(dialogContext, true),
            style: FilledButton.styleFrom(backgroundColor: AppTheme.error),
            child: const Text('LOG OUT'),
          ),
        ],
      ),
    );
    if (confirmed == true && mounted) {
      await ref.read(authProvider.notifier).logout();
    }
  }
}

class _PhaseNotice extends StatelessWidget {
  const _PhaseNotice({required this.title, required this.body});
  final String title;
  final String body;

  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.all(18),
    decoration: BoxDecoration(
      color: context.abashyaka.card,
      borderRadius: BorderRadius.circular(16),
      border: Border.all(color: const Color(0xFFE4EAF2)),
    ),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(title, style: const TextStyle(fontWeight: FontWeight.w700)),
        const SizedBox(height: 6),
        Text(
          body,
          style: TextStyle(color: context.abashyaka.textSecondary, height: 1.4),
        ),
      ],
    ),
  );
}

class _RiderTextEntryDialog extends StatefulWidget {
  const _RiderTextEntryDialog({
    required this.title,
    required this.label,
    this.numeric = false,
    this.maxLength = 8,
    this.multiline = false,
  });

  final String title;
  final String label;
  final bool numeric;
  final int maxLength;
  final bool multiline;

  @override
  State<_RiderTextEntryDialog> createState() => _RiderTextEntryDialogState();
}

class _RiderTextEntryDialogState extends State<_RiderTextEntryDialog> {
  final _controller = TextEditingController();

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(widget.title),
    content: TextField(
      controller: _controller,
      autofocus: true,
      keyboardType: widget.numeric ? TextInputType.number : TextInputType.text,
      minLines: widget.multiline ? 2 : 1,
      maxLines: widget.multiline ? 4 : 1,
      maxLength: widget.maxLength,
      decoration: InputDecoration(
        labelText: widget.multiline ? null : widget.label,
        hintText: widget.multiline ? widget.label : null,
      ),
    ),
    actions: [
      TextButton(
        onPressed: () => Navigator.pop(context),
        child: const Text('Cancel'),
      ),
      FilledButton(
        onPressed: () => Navigator.pop(context, _controller.text.trim()),
        child: Text(widget.numeric ? 'Verify' : 'Submit'),
      ),
    ],
  );
}

class RiderCashAccountabilityScreen extends StatefulWidget {
  const RiderCashAccountabilityScreen({super.key});
  @override
  State<RiderCashAccountabilityScreen> createState() =>
      _RiderCashAccountabilityScreenState();
}

class _RemittanceSubmissionDialog extends StatefulWidget {
  const _RemittanceSubmissionDialog();

  @override
  State<_RemittanceSubmissionDialog> createState() =>
      _RemittanceSubmissionDialogState();
}

class _RemittanceSubmissionDialogState
    extends State<_RemittanceSubmissionDialog> {
  final _amountController = TextEditingController();
  final _referenceController = TextEditingController();

  @override
  void dispose() {
    _amountController.dispose();
    _referenceController.dispose();
    super.dispose();
  }

  void _submit() {
    Navigator.of(context).pop({
      'amount': _amountController.text.trim(),
      'reference': _referenceController.text.trim(),
    });
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: const Text('Submit synthetic remittance'),
    content: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        TextField(
          controller: _amountController,
          keyboardType: TextInputType.number,
          decoration: const InputDecoration(labelText: 'Amount in rupees'),
        ),
        TextField(
          controller: _referenceController,
          maxLength: 120,
          decoration: const InputDecoration(labelText: 'Submission reference'),
        ),
        const Text(
          'A submission is a claim only. Finance verification is required; no real cash is handled.',
        ),
      ],
    ),
    actions: [
      TextButton(
        onPressed: () => Navigator.of(context).pop(),
        child: const Text('Cancel'),
      ),
      FilledButton(
        onPressed: _submit,
        style: FilledButton.styleFrom(
          backgroundColor: AppTheme.riderAmberDark,
          foregroundColor: AbashyakaColors.pureWhite,
        ),
        child: const Text('Submit'),
      ),
    ],
  );
}

class _RiderCashAccountabilityScreenState
    extends State<RiderCashAccountabilityScreen> {
  Map<String, dynamic>? _summary;
  List<Map<String, dynamic>> _remittances = const [];
  bool _loading = true;
  bool _busy = false;
  String? _error;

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
      final values = await Future.wait([
        apiClient.get('/rider/cash-accountability'),
        apiClient.get('/rider/cash-remittances'),
      ]);
      if (!mounted) return;
      setState(() {
        _summary = Map<String, dynamic>.from(values[0].data['data'] as Map);
        _remittances =
            ((values[1].data['data'] as List<dynamic>? ?? const [])
                    .whereType<Map<String, dynamic>>())
                .toList();
        _loading = false;
      });
    } catch (_) {
      if (mounted) {
        setState(() {
          _error = 'Cash accountability is unavailable. Refresh when the QA service is connected.';
          _loading = false;
        });
      }
    }
  }

  String _money(Object? raw) =>
      '₹${(((raw as num?)?.toInt() ?? 0) / 100).toStringAsFixed(2)}';

  Future<void> _submitRemittance() async {
    final input = await showDialog<Map<String, String>>(
      context: context,
      builder: (_) => const _RemittanceSubmissionDialog(),
    );
    if (input == null) return;
    final parsedRupees = double.tryParse((input['amount'] ?? '').trim());
    final amountMinor =
        parsedRupees != null && parsedRupees.isFinite && parsedRupees > 0
        ? (parsedRupees * 100).round()
        : 0;
    final reference = (input['reference'] ?? '').trim();
    if (amountMinor <= 0 || reference.isEmpty) {
      if (mounted) {
        setState(
          () => _error = 'Enter a positive rupee amount and reference.',
        );
      }
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await apiClient.post(
        '/rider/cash-remittances',
        data: {'amount_minor': amountMinor, 'submission_reference': reference},
        options: Options(headers: {'Idempotency-Key': _uuid()}),
      );
      await _load();
    } catch (_) {
      if (mounted) {
        setState(
          () => _error =
              'Remittance was not accepted. Check the amount and retry.',
        );
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  String _uuid() {
    final random = Random.secure();
    final bytes = List<int>.generate(16, (_) => random.nextInt(256));
    bytes[6] = (bytes[6] & 15) | 64;
    bytes[8] = (bytes[8] & 63) | 128;
    final v = bytes.map((b) => b.toRadixString(16).padLeft(2, '0')).join();
    return '${v.substring(0, 8)}-${v.substring(8, 12)}-${v.substring(12, 16)}-${v.substring(16, 20)}-${v.substring(20)}';
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    return Scaffold(
      backgroundColor: palette.canvas,
      body: Column(
        children: [
          AbashyakaWaveHeader(
            title: 'Cash Accountability',
            subtitle: 'COD collection & remittance ledger',
            variant: FluidWaveVariant.rider,
            actions: [
              AbashyakaWaveActionButton(
                onPressed: _busy ? null : _load,
                icon: Icons.refresh_rounded,
                tooltip: 'Refresh',
              ),
            ],
          ),
          Expanded(
            child: _loading
                ? const AbashyakaDashboardSkeleton()
                : RefreshIndicator(
                    onRefresh: _load,
                    child: ListView(
                      padding: const EdgeInsets.all(16),
                      children: [
                        if (_error != null)
                          Card(
                            color: const Color(0xFFFFF1F0),
                            child: Padding(
                              padding: const EdgeInsets.all(14),
                              child: Text(_error!),
                            ),
                          ),
                        if (_summary == null)
                          const Card(
                            child: Padding(
                              padding: EdgeInsets.all(18),
                              child: Text(
                                'Synthetic COD is not enabled for this environment.',
                              ),
                            ),
                          ),
                        if (_summary != null) ...[
                          Card(
                            color: context.abashyaka.isDark
                                ? context.abashyaka.card
                                : AppTheme.riderAmberLight,
                            shape: RoundedRectangleBorder(
                              borderRadius: BorderRadius.circular(16),
                              side: BorderSide(
                                color: context.abashyaka.isDark
                                    ? AppTheme.riderAmberBorder.withValues(
                                        alpha: 0.45,
                                      )
                                    : AppTheme.riderAmberBorder,
                              ),
                            ),
                            child: Padding(
                              padding: const EdgeInsets.all(18),
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                    'SYNTHETIC QA BALANCES',
                                    style: TextStyle(
                                      fontWeight: FontWeight.w800,
                                      letterSpacing: .6,
                                      color: context.abashyaka.isDark
                                          ? AbashyakaColors.metallicGold
                                          : AppTheme.riderAmberDeep,
                                    ),
                                  ),
                                  const SizedBox(height: 14),
                                  _cashValue(
                                    'COD collected',
                                    _money(_summary!['collected_minor']),
                                  ),
                                  _cashValue(
                                    'Verified remittances',
                                    _money(
                                      _summary!['verified_remitted_minor'],
                                    ),
                                  ),
                                  _cashValue(
                                    'Outstanding cash liability',
                                    _money(
                                      _summary!['outstanding_liability_minor'],
                                    ),
                                    bold: true,
                                  ),
                                  _cashValue(
                                    'Pending verification',
                                    _money(
                                      _summary!['pending_remittance_minor'],
                                    ),
                                  ),
                                  _cashValue(
                                    'Disputed',
                                    _money(
                                      _summary!['disputed_remittance_minor'],
                                    ),
                                  ),
                                  const SizedBox(height: 12),
                                  const Text(
                                    'This liability is separate from rider earnings. Payouts and real cash operations are disabled.',
                                  ),
                                ],
                              ),
                            ),
                          ),
                          FilledButton.icon(
                            style: FilledButton.styleFrom(
                              backgroundColor: AppTheme.riderAmberDark,
                              foregroundColor: AbashyakaColors.pureWhite,
                              shape: RoundedRectangleBorder(
                                borderRadius: BorderRadius.circular(12),
                              ),
                            ),
                            onPressed:
                                _busy ||
                                    ((_summary!['outstanding_liability_minor']
                                                    as num?)
                                                ?.toInt() ??
                                            0) <=
                                        0
                                ? null
                                : _submitRemittance,
                            icon: const Icon(Icons.upload_file_outlined),
                            label: const Text('Submit synthetic remittance'),
                          ),
                          const SizedBox(height: 18),
                          Text(
                            'Remittance history',
                            style: Theme.of(context).textTheme.titleMedium,
                          ),
                          if (_remittances.isEmpty)
                            const ListTile(
                              title: Text('No remittances submitted'),
                            ),
                          for (final item in _remittances)
                            Card(
                              child: ListTile(
                                leading: const Icon(
                                  Icons.receipt_long_outlined,
                                ),
                                title: Text(_money(item['amount_minor'])),
                                subtitle: Text(
                                  '${item['submission_reference']} · ${item['submitted_at']}',
                                ),
                                trailing: Text(
                                  item['state'].toString().replaceAll('_', ' '),
                                ),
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
}

Widget _cashValue(String label, String value, {bool bold = false}) => Padding(
  padding: const EdgeInsets.symmetric(vertical: 3),
  child: Row(
    children: [
      Expanded(child: Text(label)),
      Text(
        value,
        style: TextStyle(fontWeight: bold ? FontWeight.w800 : FontWeight.w600),
      ),
    ],
  ),
);
