import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:geolocator/geolocator.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_palette.dart';
import 'package:grepmind_mobile/features/branding/abashyaka_theme.dart';
import 'package:grepmind_mobile/features/location/serviceability_service.dart';

class LocationSelectionSheet extends ConsumerStatefulWidget {
  const LocationSelectionSheet({super.key});

  static Future<void> show(BuildContext context) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (_) => const LocationSelectionSheet(),
    );
  }

  @override
  ConsumerState<LocationSelectionSheet> createState() =>
      _LocationSelectionSheetState();
}

class _LocationSelectionSheetState
    extends ConsumerState<LocationSelectionSheet> {
  final TextEditingController _searchController = TextEditingController();
  final ServiceabilityService _serviceabilityService = ServiceabilityService();

  List<LocalitySummary> _localities = [];
  bool _loading = true;
  bool _checkingGps = false;
  bool _checkingPin = false;
  bool _locationsUnavailable = false;
  int _pinCheckGeneration = 0;
  Future<void> Function()? _coverageRetry;

  // Unserviced location state
  bool _showOutsideServiceArea = false;
  String _unservicedPinCode = '';
  String _unservicedLocality = '';
  bool _notified = false;
  bool _notifying = false;

  @override
  void initState() {
    super.initState();
    _loadLocations();
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  Future<void> _loadLocations() async {
    setState(() {
      _loading = true;
      _locationsUnavailable = false;
    });
    try {
      final results = await _serviceabilityService.fetchServiceableLocalities();
      if (mounted) setState(() => _localities = results);
    } catch (_) {
      if (mounted) setState(() => _locationsUnavailable = true);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _handleGpsLocation() async {
    // Show contextual primer dialog first
    final bool? proceed = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(20)),
        title: Row(
          children: [
            Container(
              padding: const EdgeInsets.all(8),
              decoration: BoxDecoration(
                color: AbashyakaTheme.lightMint,
                borderRadius: BorderRadius.circular(10),
              ),
              child: const Icon(
                Icons.my_location_rounded,
                color: AbashyakaTheme.actionGreen,
                size: 22,
              ),
            ),
            const SizedBox(width: 10),
            const Expanded(
              child: Text(
                'Use Device Location',
                style: TextStyle(
                  fontSize: 17,
                  fontWeight: FontWeight.w800,
                  color: AbashyakaTheme.carbon,
                ),
              ),
            ),
          ],
        ),
        content: const Text(
          'Abashyaka uses your location to discover nearby local merchants, show real-time delivery estimates, and connect you with verified local service professionals.',
          style: TextStyle(fontSize: 13, color: Color(0xFF4B5563), height: 1.4),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: const Text(
              'NOT NOW',
              style: TextStyle(
                color: Color(0xFF6B7280),
                fontWeight: FontWeight.w600,
                fontSize: 13,
              ),
            ),
          ),
          ElevatedButton(
            onPressed: () => Navigator.pop(ctx, true),
            style: ElevatedButton.styleFrom(
              backgroundColor: AbashyakaTheme.vibrantGreen,
              foregroundColor: Colors.white,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(20),
              ),
              elevation: 0,
            ),
            child: const Text(
              'ALLOW LOCATION',
              style: TextStyle(fontWeight: FontWeight.w700, fontSize: 13),
            ),
          ),
        ],
      ),
    );

    if (proceed != true) return;

    setState(() => _checkingGps = true);
    try {
      var permission = await Geolocator.checkPermission();
      if (permission == LocationPermission.denied) {
        permission = await Geolocator.requestPermission();
      }

      if (permission == LocationPermission.denied ||
          permission == LocationPermission.deniedForever) {
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: const Text(
                'Location permission was denied. Please select your locality below.',
              ),
              backgroundColor: const Color(0xFF374151),
              behavior: SnackBarBehavior.floating,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(10),
              ),
            ),
          );
        }
        return;
      }

      final pos = await Geolocator.getCurrentPosition(
        timeLimit: const Duration(seconds: 6),
      );

      if (mounted) await _checkGpsCoverage(pos.latitude, pos.longitude);
    } catch (_) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: const Text(
              'GPS timed out or unavailable. Please choose your locality manually.',
            ),
            backgroundColor: const Color(0xFF374151),
            behavior: SnackBarBehavior.floating,
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(10),
            ),
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _checkingGps = false);
    }
  }

  Future<void> _checkGpsCoverage(double latitude, double longitude) async {
    setState(() {
      _coverageRetry = null;
      _checkingGps = true;
    });
    try {
      final check = await _serviceabilityService.checkServiceability(
        latitude: latitude,
        longitude: longitude,
      );

      if (!mounted) return;
      if (check.isUnavailable) {
        setState(
          () => _coverageRetry = () => _checkGpsCoverage(latitude, longitude),
        );
        return;
      }
      if (!check.serviceable) {
        setState(() {
          _showOutsideServiceArea = true;
          _unservicedPinCode = check.pinCode.isNotEmpty ? check.pinCode : 'GPS';
          _unservicedLocality = 'Current GPS Area';
          _notified = false;
        });
        return;
      }

      ref
          .read(appLocationProvider.notifier)
          .setLocation(
            AppLocation(
              cityName: check.districtName.isNotEmpty
                  ? check.districtName
                  : 'Odisha',
              localityName: check.localityName.isNotEmpty
                  ? check.localityName
                  : 'Chhatia',
              localityId: check.localityId,
              latitude: latitude,
              longitude: longitude,
              activeBusinessCount: 15,
            ),
          );

      if (mounted) {
        Navigator.pop(context);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Row(
              children: [
                const Icon(
                  Icons.check_circle_rounded,
                  color: Colors.white,
                  size: 20,
                ),
                const SizedBox(width: 8),
                Text(
                  'Location set to ${check.localityName}, ${check.districtName}',
                  style: const TextStyle(fontWeight: FontWeight.w600),
                ),
              ],
            ),
            backgroundColor: AbashyakaTheme.actionGreen,
            behavior: SnackBarBehavior.floating,
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(10),
            ),
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _checkingGps = false);
    }
  }

  Future<void> _handleManualPinSearch(String pin) async {
    final trimmed = pin.trim();
    if (trimmed.length != 6 || int.tryParse(trimmed) == null) return;

    final generation = ++_pinCheckGeneration;
    setState(() {
      _coverageRetry = null;
      _checkingPin = true;
    });
    final check = await _serviceabilityService.checkServiceability(
      pinCode: trimmed,
    );

    if (mounted && generation == _pinCheckGeneration) {
      setState(() => _checkingPin = false);
      if (check.isUnavailable) {
        setState(() => _coverageRetry = () => _handleManualPinSearch(trimmed));
        return;
      }
      if (check.serviceable) {
        ref
            .read(appLocationProvider.notifier)
            .setLocation(
              AppLocation(
                cityName: check.districtName.isNotEmpty
                    ? check.districtName
                    : 'Odisha',
                localityName: check.localityName.isNotEmpty
                    ? check.localityName
                    : 'Chhatia',
                localityId: check.localityId,
                latitude:
                    configuredLocalityCenter(
                      check.districtName,
                      check.localityName,
                    )?.latitude ??
                    0,
                longitude:
                    configuredLocalityCenter(
                      check.districtName,
                      check.localityName,
                    )?.longitude ??
                    0,
                activeBusinessCount: 15,
              ),
            );
        Navigator.pop(context);
      } else {
        setState(() {
          _showOutsideServiceArea = true;
          _unservicedPinCode = trimmed;
          _unservicedLocality = 'PIN $trimmed';
          _notified = false;
        });
      }
    }
  }

  Future<void> _handleNotifyLead() async {
    setState(() => _notifying = true);
    final notified = await _serviceabilityService.notifyInterest(
      pinCode: _unservicedPinCode,
      localityName: _unservicedLocality,
    );
    if (mounted) {
      setState(() {
        _notifying = false;
        _notified = notified;
      });
      if (!notified) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text('Could not save your request. Try again.'),
          ),
        );
      }
    }
  }

  Widget _buildCoverageUnavailable(
    Future<void> Function() retry, {
    bool canGoBack = false,
  }) {
    return Center(
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Text(
              'We couldn’t check coverage right now',
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 8),
            FilledButton(onPressed: retry, child: const Text('Retry')),
            if (canGoBack)
              TextButton(
                onPressed: () => setState(() => _coverageRetry = null),
                child: const Text('Back to location selection'),
              ),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final currentLocation = ref.watch(appLocationProvider);

    return Container(
      height: MediaQuery.of(context).size.height * 0.78,
      decoration: BoxDecoration(
        color: context.abashyaka.card,
        borderRadius: const BorderRadius.vertical(top: Radius.circular(24)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          // Drag handle
          Center(
            child: Container(
              margin: const EdgeInsets.only(top: 10, bottom: 8),
              width: 40,
              height: 4,
              decoration: BoxDecoration(
                color: context.abashyaka.border,
                borderRadius: BorderRadius.circular(2),
              ),
            ),
          ),

          // Header
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 8),
            child: Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Text(
                  'Select Your Location',
                  style: TextStyle(
                    fontSize: 18,
                    fontWeight: FontWeight.w800,
                    color: context.abashyaka.textPrimary,
                    letterSpacing: -0.2,
                  ),
                ),
                IconButton(
                  icon: const Icon(Icons.close_rounded, size: 22),
                  onPressed: () => Navigator.pop(context),
                  color: context.abashyaka.textSecondary,
                  padding: EdgeInsets.zero,
                  constraints: const BoxConstraints(),
                ),
              ],
            ),
          ),

          // Body
          Expanded(
            child: _coverageRetry != null
                ? _buildCoverageUnavailable(_coverageRetry!, canGoBack: true)
                : _showOutsideServiceArea
                ? _buildOutsideServiceAreaView()
                : _buildSelectionView(currentLocation),
          ),
        ],
      ),
    );
  }

  Widget _buildSelectionView(AppLocation currentLocation) {
    final query = _searchController.text.trim().toLowerCase();
    final filtered = _localities.where((loc) {
      if (query.isEmpty) return true;
      final matchName = loc.name.toLowerCase().contains(query);
      final matchDistrict = loc.districtName.toLowerCase().contains(query);
      final matchPin = loc.pinCodes.any((p) => p.contains(query));
      return matchName || matchDistrict || matchPin;
    }).toList();

    return Column(
      children: [
        // Search Input
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 6),
          child: Container(
            height: 48,
            padding: const EdgeInsets.symmetric(horizontal: 14),
            decoration: BoxDecoration(
              color: context.abashyaka.cardElevated,
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: context.abashyaka.border),
            ),
            child: Row(
              children: [
                Icon(
                  Icons.search_rounded,
                  color: context.abashyaka.textMuted,
                  size: 20,
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: TextField(
                    controller: _searchController,
                    onChanged: (val) {
                      ++_pinCheckGeneration;
                      setState(() => _checkingPin = false);
                      if (val.trim().length == 6) {
                        _handleManualPinSearch(val.trim());
                      }
                    },
                    decoration: InputDecoration(
                      hintText: 'Enter 6-digit PIN code or locality...',
                      hintStyle: TextStyle(
                        fontSize: 13,
                        color: context.abashyaka.textMuted,
                      ),
                      border: InputBorder.none,
                      enabledBorder: InputBorder.none,
                      focusedBorder: InputBorder.none,
                      filled: false,
                      isDense: true,
                      contentPadding: EdgeInsets.zero,
                    ),
                  ),
                ),
                if (_searchController.text.isNotEmpty)
                  GestureDetector(
                    onTap: () {
                      ++_pinCheckGeneration;
                      _searchController.clear();
                      setState(() => _checkingPin = false);
                    },
                    child: Icon(
                      Icons.cancel_rounded,
                      color: context.abashyaka.textMuted,
                      size: 18,
                    ),
                  ),
              ],
            ),
          ),
        ),

        // GPS Use Current Location row
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
          child: InkWell(
            onTap: _checkingGps ? null : _handleGpsLocation,
            borderRadius: BorderRadius.circular(14),
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Row(
                children: [
                  Container(
                    width: 38,
                    height: 38,
                    decoration: BoxDecoration(
                      color: context.abashyaka.accentSurface,
                      borderRadius: BorderRadius.circular(10),
                    ),
                    child: _checkingGps
                        ? Center(
                            child: SizedBox(
                              width: 18,
                              height: 18,
                              child: CircularProgressIndicator(
                                strokeWidth: 2,
                                color: context.abashyaka.accent,
                              ),
                            ),
                          )
                        : Icon(
                            Icons.my_location_rounded,
                            color: context.abashyaka.accent,
                            size: 20,
                          ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          'Use Current Location',
                          style: TextStyle(
                            fontSize: 14,
                            fontWeight: FontWeight.w700,
                            color: context.abashyaka.textPrimary,
                          ),
                        ),
                        const SizedBox(height: 1),
                        Text(
                          'High-accuracy GPS location detection',
                          style: TextStyle(
                            fontSize: 11,
                            color: context.abashyaka.textSecondary,
                          ),
                        ),
                      ],
                    ),
                  ),
                  Icon(
                    Icons.chevron_right_rounded,
                    color: context.abashyaka.textMuted,
                    size: 20,
                  ),
                ],
              ),
            ),
          ),
        ),

        Divider(color: context.abashyaka.border, height: 1),

        // Locality List Section
        Padding(
          padding: const EdgeInsets.fromLTRB(20, 12, 20, 6),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(
                'Available Service Areas',
                style: TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w700,
                  color: context.abashyaka.textSecondary,
                  letterSpacing: 0.3,
                ),
              ),
              Text(
                '${filtered.length} locations',
                style: TextStyle(
                  fontSize: 11,
                  fontWeight: FontWeight.w500,
                  color: context.abashyaka.textMuted,
                ),
              ),
            ],
          ),
        ),

        Expanded(
          child: _loading || _checkingPin
              ? Center(
                  child: CircularProgressIndicator(
                    strokeWidth: 2,
                    color: context.abashyaka.accent,
                  ),
                )
              : _locationsUnavailable
              ? _buildCoverageUnavailable(_loadLocations)
              : filtered.isEmpty
              ? Center(
                  child: Padding(
                    padding: const EdgeInsets.all(24),
                    child: Column(
                      mainAxisAlignment: MainAxisAlignment.center,
                      children: [
                        Icon(
                          Icons.location_off_outlined,
                          size: 44,
                          color: context.abashyaka.textMuted,
                        ),
                        const SizedBox(height: 12),
                        Text(
                          query.isEmpty
                              ? 'No locations available'
                              : 'No matching locations',
                          style: TextStyle(
                            fontSize: 14,
                            fontWeight: FontWeight.w700,
                            color: context.abashyaka.textPrimary,
                          ),
                        ),
                        const SizedBox(height: 4),
                        Text(
                          'Try searching another locality or PIN code.',
                          style: TextStyle(
                            fontSize: 12,
                            color: context.abashyaka.textSecondary,
                          ),
                        ),
                      ],
                    ),
                  ),
                )
              : ListView.separated(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 16,
                    vertical: 4,
                  ),
                  itemCount: filtered.length,
                  separatorBuilder: (_, _) =>
                      Divider(color: context.abashyaka.border, height: 1),
                  itemBuilder: (context, index) {
                    final loc = filtered[index];
                    final isSelected =
                        currentLocation.localityName.toLowerCase() ==
                        loc.name.toLowerCase();

                    return ListTile(
                      contentPadding: const EdgeInsets.symmetric(
                        horizontal: 8,
                        vertical: 2,
                      ),
                      leading: Container(
                        width: 36,
                        height: 36,
                        decoration: BoxDecoration(
                          color: isSelected
                              ? context.abashyaka.accentSurface
                              : context.abashyaka.cardElevated,
                          shape: BoxShape.circle,
                        ),
                        child: Icon(
                          isSelected
                              ? Icons.check_circle_rounded
                              : Icons.location_on_outlined,
                          color: isSelected
                              ? context.abashyaka.accent
                              : context.abashyaka.textSecondary,
                          size: 20,
                        ),
                      ),
                      title: Row(
                        children: [
                          Text(
                            loc.name,
                            style: TextStyle(
                              fontSize: 14,
                              fontWeight: isSelected
                                  ? FontWeight.w800
                                  : FontWeight.w600,
                              color: context.abashyaka.textPrimary,
                            ),
                          ),
                          const SizedBox(width: 8),
                          if (loc.deliveryEnabled)
                            Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 6,
                                vertical: 1.5,
                              ),
                              decoration: BoxDecoration(
                                color: context.abashyaka.accentSurface,
                                borderRadius: BorderRadius.circular(6),
                              ),
                              child: Text(
                                'Delivery Active',
                                style: TextStyle(
                                  fontSize: 9.5,
                                  fontWeight: FontWeight.w700,
                                  color: context.abashyaka.accent,
                                ),
                              ),
                            )
                          else
                            Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 6,
                                vertical: 1.5,
                              ),
                              decoration: BoxDecoration(
                                color: Theme.of(context)
                                    .colorScheme
                                    .errorContainer,
                                borderRadius: BorderRadius.circular(6),
                              ),
                              child: Text(
                                'Discovery Only',
                                style: TextStyle(
                                  fontSize: 9.5,
                                  fontWeight: FontWeight.w700,
                                  color: Theme.of(context)
                                      .colorScheme
                                      .onErrorContainer,
                                ),
                              ),
                            ),
                        ],
                      ),
                      subtitle: Text(
                        '${loc.districtName}, Odisha · ${loc.pinCodes.isNotEmpty ? loc.pinCodes.join(", ") : "Postal Zone"}',
                        style: TextStyle(
                          fontSize: 11.5,
                          color: context.abashyaka.textSecondary,
                        ),
                      ),
                      trailing: isSelected
                          ? Icon(
                              Icons.check_rounded,
                              color: context.abashyaka.accent,
                              size: 20,
                            )
                          : null,
                      onTap: () {
                        ref
                            .read(appLocationProvider.notifier)
                            .setLocation(
                              AppLocation(
                                cityName: loc.districtName,
                                localityName: loc.name,
                                localityId: loc.id,
                                latitude: loc.latitude ?? 0,
                                longitude: loc.longitude ?? 0,
                                activeBusinessCount: 15,
                              ),
                            );
                        Navigator.pop(context);
                      },
                    );
                  },
                ),
        ),
      ],
    );
  }

  // Authoritative "Outside Service Area" 2027 screen per PP-02 Spec
  Widget _buildOutsideServiceAreaView() {
    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(24, 16, 24, 28),
      child: Column(
        children: [
          // 3D Store Illustration with Pin
          Container(
            width: double.infinity,
            height: 180,
            decoration: BoxDecoration(
              color: context.abashyaka.cardElevated,
              borderRadius: BorderRadius.circular(20),
              border: Border.all(color: context.abashyaka.border),
            ),
            child: Stack(
              alignment: Alignment.center,
              children: [
                Positioned(
                  child: Container(
                    width: 90,
                    height: 90,
                    decoration: const BoxDecoration(
                      color: AbashyakaTheme.warmPeach,
                      shape: BoxShape.circle,
                    ),
                  ),
                ),
                Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    Container(
                      padding: const EdgeInsets.all(16),
                      decoration: BoxDecoration(
                        color: Colors.white,
                        borderRadius: BorderRadius.circular(24),
                        boxShadow: [
                          BoxShadow(
                            color: Colors.black.withValues(alpha: 0.08),
                            blurRadius: 14,
                            offset: const Offset(0, 4),
                          ),
                        ],
                      ),
                      child: Icon(
                        Icons.storefront_rounded,
                        size: 48,
                        color: context.abashyaka.accent,
                      ),
                    ),
                    const SizedBox(height: 8),
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 10,
                        vertical: 3,
                      ),
                      decoration: BoxDecoration(
                        color: context.abashyaka.warningSurface,
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(
                          color: context.abashyaka.warning.withValues(
                            alpha: 0.25,
                          ),
                        ),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(
                            Icons.location_on,
                            size: 14,
                            color: context.abashyaka.warning,
                          ),
                          const SizedBox(width: 4),
                          Text(
                            'Coverage Boundary',
                            style: TextStyle(
                              fontSize: 10.5,
                              fontWeight: FontWeight.w700,
                              color: context.abashyaka.warning,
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

          const SizedBox(height: 20),

          // Amber badge
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
            decoration: BoxDecoration(
              color: context.abashyaka.warningSurface,
              borderRadius: BorderRadius.circular(20),
            ),
            child: Text(
              'Expanding our coverage',
              style: TextStyle(
                fontSize: 11,
                fontWeight: FontWeight.w700,
                color: context.abashyaka.warning,
              ),
            ),
          ),

          const SizedBox(height: 12),

          // Heading
          Text(
            "We're not in your area just yet.",
            style: TextStyle(
              fontSize: 20,
              fontWeight: FontWeight.w800,
              color: context.abashyaka.textPrimary,
              letterSpacing: -0.3,
            ),
            textAlign: TextAlign.center,
          ),

          const SizedBox(height: 8),

          // Body text
          Text(
            'Abashyaka is growing neighbourhood by neighbourhood. We’re working to bring trusted local shops and convenient services closer to you.',
            style: TextStyle(
              fontSize: 13,
              color: context.abashyaka.textSecondary,
              height: 1.45,
            ),
            textAlign: TextAlign.center,
          ),

          const SizedBox(height: 20),

          // Selected Location Card
          Container(
            width: double.infinity,
            padding: const EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: context.abashyaka.card,
              borderRadius: BorderRadius.circular(16),
              border: Border.all(color: context.abashyaka.border),
            ),
            child: Row(
              children: [
                Container(
                  width: 36,
                  height: 36,
                  decoration: BoxDecoration(
                    color: context.abashyaka.cardElevated,
                    borderRadius: BorderRadius.circular(10),
                  ),
                  child: Icon(
                    Icons.location_on_outlined,
                    color: context.abashyaka.textSecondary,
                    size: 20,
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        'Your selected location',
                        style: TextStyle(
                          fontSize: 11,
                          color: context.abashyaka.textSecondary,
                          fontWeight: FontWeight.w500,
                        ),
                      ),
                      Text(
                        _unservicedPinCode.isNotEmpty
                            ? 'PIN $_unservicedPinCode · Outside service area'
                            : 'Currently outside our service area',
                        style: TextStyle(
                          fontSize: 13,
                          fontWeight: FontWeight.w700,
                          color: context.abashyaka.textPrimary,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),

          const SizedBox(height: 24),

          // Primary Button: Notify me when available
          SizedBox(
            width: double.infinity,
            height: 52,
            child: ElevatedButton(
              onPressed: _notified || _notifying ? null : _handleNotifyLead,
              style: ElevatedButton.styleFrom(
                backgroundColor: _notified
                    ? AbashyakaTheme.actionGreen
                    : AbashyakaTheme.vibrantGreen,
                foregroundColor: Colors.white,
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(28),
                ),
                elevation: 0,
              ),
              child: _notifying
                  ? const SizedBox(
                      width: 20,
                      height: 20,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        color: Colors.white,
                      ),
                    )
                  : Text(
                      _notified
                          ? '✓ We will notify you!'
                          : 'Notify me when available',
                      style: const TextStyle(
                        fontSize: 14,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
            ),
          ),

          const SizedBox(height: 12),

          // Secondary Button: Change location
          SizedBox(
            width: double.infinity,
            height: 48,
            child: OutlinedButton(
              onPressed: () {
                setState(() {
                  _showOutsideServiceArea = false;
                  _searchController.clear();
                });
              },
              style: OutlinedButton.styleFrom(
                foregroundColor: AbashyakaTheme.actionGreen,
                side: const BorderSide(color: Color(0xFFD1D5DB)),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(28),
                ),
              ),
              child: const Text(
                'Change location',
                style: TextStyle(fontSize: 13, fontWeight: FontWeight.w700),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
