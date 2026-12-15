import 'package:firebase_messaging/firebase_messaging.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:geolocator/geolocator.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/providers/app_provider.dart';
import 'package:abashyaka_mobile/core/screens/onboarding_screen.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';
import 'package:abashyaka_mobile/core/widgets/abashyaka_logo_mark.dart';

const _kDeepTeal = Color(0xFF00545B);
const _kVibrantTeal = Color(0xFF008C95);
const _kMintWave = Color(0xFF28B7A4);

enum _AvailabilityStep { choose, partial, available, unavailable, networkError }

class PreLoginAvailabilityScreen extends ConsumerStatefulWidget {
  const PreLoginAvailabilityScreen({super.key});

  @override
  ConsumerState<PreLoginAvailabilityScreen> createState() =>
      _PreLoginAvailabilityScreenState();
}

class _PreLoginAvailabilityScreenState
    extends ConsumerState<PreLoginAvailabilityScreen> {
  final _pinCtrl = TextEditingController();
  final _notifyPhoneCtrl = TextEditingController();

  _AvailabilityStep _step = _AvailabilityStep.choose;
  bool _checking = false;
  bool _isOdia = false;
  bool _consentGiven = false;
  bool _submittingNotify = false;
  bool _notifySubmitted = false;

  String _status = '';
  String _localityId = '';
  String _localityName = '';
  String _districtName = '';
  String _stateName = 'Odisha';
  String _pinCode = '';
  double? _lat;
  double? _lng;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _requestLocationOnStart();
    });
  }

  Future<void> _requestLocationOnStart() async {
    try {
      var serviceEnabled = await Geolocator.isLocationServiceEnabled();
      if (!serviceEnabled && mounted) {
        final openSettings = await showDialog<bool>(
          context: context,
          builder: (ctx) => AlertDialog(
            title: Text(
              _t('Enable Location', 'ଲୋକେସନ୍ ଅନ୍ କରନ୍ତୁ'),
            ),
            content: Text(
              _t(
                'Please enable device location (GPS) so Abashyaka can verify service availability and PIN code in your area.',
                'ଆପଣଙ୍କ ଅଞ୍ଚଳରେ ସେବା ଉପଲବ୍ଧତା ଏବଂ ପିନ୍ କୋଡ୍ ଯାଞ୍ଚ କରିବା ପାଇଁ ଦୟାକରି ମୋବାଇଲ୍ ଲୋକେସନ୍ (GPS) ଅନ୍ କରନ୍ତୁ।',
              ),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(ctx, false),
                child: Text(_t('Not now', 'ପରେ')),
              ),
              FilledButton(
                onPressed: () => Navigator.pop(ctx, true),
                child: Text(_t('Enable GPS', 'GPS ଅନ୍ କରନ୍ତୁ')),
              ),
            ],
          ),
        );
        if (openSettings == true) {
          await Geolocator.openLocationSettings();
          serviceEnabled = await Geolocator.isLocationServiceEnabled();
        }
      }

      var perm = await Geolocator.checkPermission();
      if (perm == LocationPermission.denied) {
        perm = await Geolocator.requestPermission();
      }
      if (serviceEnabled &&
          (perm == LocationPermission.always ||
              perm == LocationPermission.whileInUse)) {
        final pos = await Geolocator.getCurrentPosition(
          desiredAccuracy: LocationAccuracy.medium,
          timeLimit: const Duration(seconds: 6),
        );
        if (mounted) {
          setState(() {
            _lat = pos.latitude;
            _lng = pos.longitude;
          });
        }
      }
    } catch (_) {
      // Non-fatal: user can still enter PIN code or pick locality manually.
    }
  }
  Map<String, dynamic> _capabilities = const {};
  List<Map<String, dynamic>> _matchingLocalities = const [];

  @override
  void dispose() {
    _pinCtrl.dispose();
    _notifyPhoneCtrl.dispose();
    super.dispose();
  }

  String _t(String en, String or) => _isOdia ? or : en;

  Future<void> _checkAvailability({
    String? pinCode,
    String? localityId,
    double? lat,
    double? lng,
  }) async {
    setState(() {
      _checking = true;
      _notifySubmitted = false;
    });
    try {
      final res = await apiClient.post(
        '/serviceability/check',
        data: {
          if ((pinCode ?? '').isNotEmpty) 'pin_code': pinCode,
          if ((localityId ?? '').isNotEmpty) 'locality_id': localityId,
          'latitude': ?lat,
          'longitude': ?lng,
        },
      );
      final data =
          (res.data as Map<String, dynamic>)['data'] as Map<String, dynamic>;
      final status = (data['status'] ?? 'outside_service_area').toString();
      final serviceable = data['serviceable'] == true;

      if (!mounted) return;
      setState(() {
        _checking = false;
        _status = status;
        _localityId = (data['locality_id'] ?? '').toString();
        _localityName = (data['locality_name'] ?? '').toString();
        _districtName = (data['district_name'] ?? '').toString();
        _stateName = (data['state_name'] ?? 'Odisha').toString();
        _pinCode = (data['pin_code'] ?? pinCode ?? '').toString();
        _lat = lat;
        _lng = lng;
        _capabilities =
            (data['capabilities'] as Map<String, dynamic>?) ?? const {};
        _matchingLocalities =
            (data['matching_localities'] as List<dynamic>? ?? const [])
                .whereType<Map<String, dynamic>>()
                .toList(growable: false);

        if (status == 'partial' && _matchingLocalities.isNotEmpty) {
          _step = _AvailabilityStep.partial;
        } else if (serviceable && status == 'active') {
          _step = _AvailabilityStep.available;
        } else {
          _step = _AvailabilityStep.unavailable;
        }
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _checking = false;
        _step = _AvailabilityStep.networkError;
      });
    }
  }

  Future<void> _useCurrentGps() async {
    setState(() => _checking = true);
    try {
      var perm = await Geolocator.checkPermission();
      if (perm == LocationPermission.denied) {
        perm = await Geolocator.requestPermission();
      }
      if (perm == LocationPermission.denied ||
          perm == LocationPermission.deniedForever) {
        if (!mounted) return;
        setState(() => _checking = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(
              _t(
                'Location permission denied. Enter your 6-digit PIN code or select locality manually.',
                'ଅବସ୍ଥାନ ଅନୁମତି ମନା ହୋଇଛି। ୬-ଅଙ୍କ ବିଶିଷ୍ଟ ପିନ୍ କୋଡ୍ ଦିଅନ୍ତୁ କିମ୍ବା ଅଞ୍ଚଳ ବାଛନ୍ତୁ।',
              ),
            ),
          ),
        );
        return;
      }
      final pos = await Geolocator.getCurrentPosition(
        desiredAccuracy: LocationAccuracy.medium,
        timeLimit: const Duration(seconds: 8),
      );
      await _checkAvailability(lat: pos.latitude, lng: pos.longitude);
    } catch (_) {
      if (!mounted) return;
      setState(() => _checking = false);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            _t(
              'Could not detect GPS location. Try PIN code or locality picker.',
              'GPS ଅବସ୍ଥାନ ମିଳିଲା ନାହିଁ। ପିନ୍ କୋଡ୍ କିମ୍ବା ଅଞ୍ଚଳ ବାଛନ୍ତୁ।',
            ),
          ),
        ),
      );
    }
  }

  Future<void> _openManualLocalityPicker() async {
    setState(() => _checking = true);
    final typedPin = _pinCtrl.text.trim();
    final filterPin = typedPin.length == 6 ? typedPin : '';
    try {
      final res = await apiClient.get(
        '/serviceability/locations',
        queryParameters: {
          'active_only': 'true',
          if (filterPin.isNotEmpty) 'pin_code': filterPin,
        },
      );
      final districts = ((res.data as Map<String, dynamic>)['data'] as List? ?? [])
          .whereType<Map<String, dynamic>>()
          .toList(growable: false);
      if (!mounted) return;
      setState(() => _checking = false);

      final selected = await showModalBottomSheet<({String id, String pin})>(
        context: context,
        isScrollControlled: true,
        builder: (ctx) {
          String query = '';
          return StatefulBuilder(
            builder: (ctx, setSheet) {
              final entries = <({String id, String name, String district, List<String> pins})>[];
              for (final d in districts) {
                final dName = (d['name'] ?? '').toString();
                final locs = (d['localities'] as List? ?? [])
                    .whereType<Map<String, dynamic>>();
                for (final l in locs) {
                  final lName = (l['name'] ?? '').toString();
                  final lId = (l['id'] ?? '').toString();
                  final pins = (l['pin_codes'] as List? ?? [])
                      .map((e) => e.toString())
                      .where((e) => e.isNotEmpty)
                      .toList(growable: false);
                  if (lId.isEmpty) continue;
                  if (filterPin.isNotEmpty && !pins.contains(filterPin)) {
                    continue;
                  }
                  final q = query.trim().toLowerCase();
                  if (q.isEmpty ||
                      lName.toLowerCase().contains(q) ||
                      dName.toLowerCase().contains(q) ||
                      pins.any((p) => p.contains(q))) {
                    entries.add((id: lId, name: lName, district: dName, pins: pins));
                  }
                }
              }
              return SafeArea(
                child: SizedBox(
                  height: MediaQuery.of(ctx).size.height * 0.65,
                  child: Column(
                    children: [
                      Padding(
                        padding: const EdgeInsets.fromLTRB(16, 14, 16, 8),
                        child: TextField(
                          onChanged: (v) => setSheet(() => query = v),
                          decoration: InputDecoration(
                            hintText: _t('Search locality, district or PIN...', 'ଅଞ୍ଚଳ, ଜିଲ୍ଲା କିମ୍ବା ପିନ୍ ଖୋଜନ୍ତୁ...'),
                            prefixIcon: const Icon(Icons.search),
                            border: OutlineInputBorder(
                              borderRadius: BorderRadius.circular(12),
                            ),
                          ),
                        ),
                      ),
                      Expanded(
                        child: entries.isEmpty
                            ? Center(
                                child: Padding(
                                  padding: const EdgeInsets.all(24),
                                  child: Text(
                                    filterPin.isNotEmpty
                                        ? _t(
                                            'No enabled service localities found for PIN $filterPin.',
                                            'ପିନ୍ $filterPin ପାଇଁ କୌଣସି ସକ୍ରିୟ ସେବା ଅଞ୍ଚଳ ମିଳିଲା ନାହିଁ।',
                                          )
                                        : _t('No matching localities.', 'କୌଣସି ଅଞ୍ଚଳ ମିଳିଲା ନାହିଁ।'),
                                    textAlign: TextAlign.center,
                                  ),
                                ),
                              )
                            : ListView.builder(
                                itemCount: entries.length,
                                itemBuilder: (_, i) {
                                  final e = entries[i];
                                  final pinLabel = e.pins.isNotEmpty
                                      ? ' · PIN: ${e.pins.join(', ')}'
                                      : '';
                                  return ListTile(
                                    leading: const Icon(Icons.location_on_outlined, color: _kVibrantTeal),
                                    title: Text(e.name, style: const TextStyle(fontWeight: FontWeight.w700)),
                                    subtitle: Text('${e.district}$pinLabel'),
                                    onTap: () => Navigator.pop(ctx, (
                                      id: e.id,
                                      pin: filterPin.isNotEmpty
                                          ? filterPin
                                          : (e.pins.isNotEmpty ? e.pins.first : ''),
                                    )),
                                  );
                                },
                              ),
                      ),
                    ],
                  ),
                ),
              );
            },
          );
        },
      );
      if (selected != null && selected.id.isNotEmpty) {
        await _checkAvailability(
          localityId: selected.id,
          pinCode: selected.pin,
          lat: _lat,
          lng: _lng,
        );
      }
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _checking = false;
        _step = _AvailabilityStep.networkError;
      });
    }
  }

  Future<void> _submitNotifyMe() async {
    if (!_consentGiven) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            _t(
              'Please tick the consent box to receive launch updates.',
              'ସୂଚନା ପାଇବାକୁ ଦୟାକରି ସମ୍ମତି ବକ୍ସରେ ଟିକ୍ କରନ୍ତୁ।',
            ),
          ),
        ),
      );
      return;
    }
    setState(() => _submittingNotify = true);
    String fcmToken = '';
    try {
      // ignore: deprecated_member_use
      fcmToken = (await FirebaseMessaging.instance.getToken()) ?? '';
    } catch (_) {}
    final phone = _notifyPhoneCtrl.text.trim();
    if (phone.isEmpty && fcmToken.isEmpty) {
      if (mounted) {
        setState(() => _submittingNotify = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(
              _t(
                'Enter your mobile number so we can notify you at launch.',
                'ଆରମ୍ଭ ହେବା ପରେ ସୂଚନା ପାଇବାକୁ ଆପଣଙ୍କ ମୋବାଇଲ୍ ନମ୍ବର ଦିଅନ୍ତୁ।',
              ),
            ),
          ),
        );
      }
      return;
    }
    try {
      await apiClient.post(
        '/serviceability/notify-interest',
        data: {
          'pin_code': _pinCode,
          'locality_name': _localityName,
          'district_name': _districtName,
          'city': _districtName,
          'notification_phone': phone,
          'fcm_token': fcmToken,
          'consent_given': true,
          if (_lat != null) 'latitude': _lat,
          if (_lng != null) 'longitude': _lng,
        },
      );
      if (!mounted) return;
      setState(() {
        _submittingNotify = false;
        _notifySubmitted = true;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() => _submittingNotify = false);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(_t('Could not save notification request. Please retry.', 'ଅନୁରୋଧ ସଂରକ୍ଷଣ ହୋଇପାରିଲା ନାହିଁ।')),
        ),
      );
    }
  }

  void _proceedToLogin() {
    if (_step == _AvailabilityStep.available && _localityName.isNotEmpty) {
      final current = ref.read(appLocationProvider);
      ref.read(appLocationProvider.notifier).setLocation(
            AppLocation(
              cityName: _districtName.isNotEmpty ? _districtName : current.cityName,
              localityName: _localityName,
              localityId: _localityId,
              latitude: _lat ?? current.latitude,
              longitude: _lng ?? current.longitude,
            ),
          );
    }
    Navigator.of(context).pushReplacement(
      MaterialPageRoute<void>(builder: (_) => const OnboardingScreen()),
    );
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    return Scaffold(
      backgroundColor: palette.canvas,
      body: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(20, 14, 20, 24),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              // Top Brand Header + Language Switch
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Row(
                    children: [
                      const AbashyakaLogoMark(size: 36),
                      const SizedBox(width: 10),
                      Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            'Abashyaka | ଆବଶ୍ୟକ',
                            style: TextStyle(
                              fontSize: 16,
                              fontWeight: FontWeight.w900,
                              color: palette.textPrimary,
                            ),
                          ),
                          Text(
                            'Everything You Need, Locally.',
                            style: TextStyle(
                              fontSize: 11,
                              color: palette.textSecondary,
                            ),
                          ),
                        ],
                      ),
                    ],
                  ),
                  TextButton(
                    onPressed: () => setState(() => _isOdia = !_isOdia),
                    child: Text(
                      _isOdia ? 'EN' : 'ଓଡ଼ିଆ',
                      style: const TextStyle(
                        fontWeight: FontWeight.w800,
                        color: _kVibrantTeal,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 20),

              if (_step == _AvailabilityStep.choose) _buildChooseStep(palette),
              if (_step == _AvailabilityStep.partial) _buildPartialStep(palette),
              if (_step == _AvailabilityStep.available) _buildAvailableStep(palette),
              if (_step == _AvailabilityStep.unavailable) _buildUnavailableStep(palette),
              if (_step == _AvailabilityStep.networkError) _buildNetworkErrorStep(palette),

              const SizedBox(height: 22),
              Divider(color: palette.border),
              TextButton.icon(
                onPressed: () => Navigator.of(context).pushReplacement(
                  MaterialPageRoute<void>(
                    builder: (_) => const OnboardingScreen(initialMerchantMode: true),
                  ),
                ),
                icon: const Icon(Icons.badge_outlined, size: 18, color: _kVibrantTeal),
                label: Text(
                  _t(
                    'Merchant, Rider, Doctor or Driver? Partner Login →',
                    'ବ୍ୟବସାୟୀ, ରାଇଡର୍, ଡାକ୍ତର କିମ୍ବା ଡ୍ରାଇଭର୍? ପାର୍ଟନର୍ ଲଗିନ୍ →',
                  ),
                  style: const TextStyle(
                    fontWeight: FontWeight.w700,
                    color: _kVibrantTeal,
                    fontSize: 12.5,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildChooseStep(AbashyakaPalette palette) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Container(
          padding: const EdgeInsets.all(20),
          decoration: BoxDecoration(
            gradient: const LinearGradient(
              colors: [_kDeepTeal, _kVibrantTeal],
              begin: Alignment.topLeft,
              end: Alignment.bottomRight,
            ),
            borderRadius: BorderRadius.circular(22),
          ),
          child: Column(
            children: [
              Container(
                width: 68,
                height: 68,
                decoration: BoxDecoration(
                  color: Colors.white.withValues(alpha: 0.16),
                  shape: BoxShape.circle,
                ),
                child: const Icon(Icons.location_on_rounded, color: Colors.white, size: 36),
              ),
              const SizedBox(height: 12),
              Text(
                _t('Check service availability in your area', 'ଆପଣଙ୍କ ଅଞ୍ଚଳରେ ସେବା ଉପଲବ୍ଧତା ଯାଞ୍ଚ କରନ୍ତୁ'),
                textAlign: TextAlign.center,
                style: const TextStyle(
                  color: Colors.white,
                  fontSize: 19,
                  fontWeight: FontWeight.w800,
                ),
              ),
              const SizedBox(height: 6),
              Text(
                _t(
                  'Enter your 6-digit PIN code or use GPS to see if Abashyaka serves your locality.',
                  'ଆବଶ୍ୟକ ଆପଣଙ୍କ ଅଞ୍ଚଳରେ ସେବା ଦେଉଛି କି ନାହିଁ ଜାଣିବାକୁ ପିନ୍ କୋଡ୍ କିମ୍ବା GPS ବ୍ୟବହାର କରନ୍ତୁ।',
                ),
                textAlign: TextAlign.center,
                style: const TextStyle(color: Colors.white70, fontSize: 12.5),
              ),
            ],
          ),
        ),
        const SizedBox(height: 18),

        TextField(
          controller: _pinCtrl,
          keyboardType: TextInputType.number,
          maxLength: 6,
          inputFormatters: [FilteringTextInputFormatter.digitsOnly],
          decoration: InputDecoration(
            labelText: _t('Enter 6-digit pincode', '୬-ଅଙ୍କ ବିଶିଷ୍ଟ ପିନ୍ କୋଡ୍ ଦିଅନ୍ତୁ'),
            prefixIcon: const Icon(Icons.pin_drop_outlined, color: _kVibrantTeal),
            counterText: '',
            filled: true,
            fillColor: palette.card,
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(14)),
          ),
        ),
        const SizedBox(height: 12),
        FilledButton(
          style: FilledButton.styleFrom(
            backgroundColor: _kDeepTeal,
            foregroundColor: Colors.white,
            minimumSize: const Size(0, 48),
            shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
          ),
          onPressed: _checking
              ? null
              : () async {
                  final pin = _pinCtrl.text.trim();
                  if (pin.length != 6) {
                    ScaffoldMessenger.of(context).showSnackBar(
                      SnackBar(content: Text(_t('Please enter a valid 6-digit PIN code.', 'ଦୟାକରି ୬-ଅଙ୍କ ବିଶିଷ୍ଟ ପିନ୍ କୋଡ୍ ଦିଅନ୍ତୁ।'))),
                    );
                    return;
                  }
                  if (_lat == null || _lng == null) {
                    await _requestLocationOnStart();
                  }
                  await _checkAvailability(
                    pinCode: pin,
                    lat: _lat,
                    lng: _lng,
                  );
                },
          child: Text(
            _checking ? _t('Checking...', 'ଯାଞ୍ଚ ହେଉଛି...') : _t('Check Availability', 'ଉପଲବ୍ଧତା ଯାଞ୍ଚ କରନ୍ତୁ'),
            style: const TextStyle(fontWeight: FontWeight.w800),
          ),
        ),
        const SizedBox(height: 10),
        OutlinedButton.icon(
          style: OutlinedButton.styleFrom(
            foregroundColor: _kVibrantTeal,
            side: const BorderSide(color: _kVibrantTeal),
            minimumSize: const Size(0, 48),
            shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
          ),
          onPressed: _checking ? null : _useCurrentGps,
          icon: const Icon(Icons.my_location_rounded, size: 18),
          label: Text(_t('Use my current location', 'ମୋର ବର୍ତ୍ତମାନର ଅବସ୍ଥାନ ବ୍ୟବହାର କରନ୍ତୁ'), style: const TextStyle(fontWeight: FontWeight.w700)),
        ),
        const SizedBox(height: 10),
        OutlinedButton.icon(
          style: OutlinedButton.styleFrom(
            foregroundColor: palette.textPrimary,
            side: BorderSide(color: palette.border),
            minimumSize: const Size(0, 48),
            shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
          ),
          onPressed: _checking ? null : _openManualLocalityPicker,
          icon: const Icon(Icons.map_outlined, size: 18),
          label: Text(_t('Choose locality / village', 'ଅଞ୍ଚଳ / ଗ୍ରାମ ବାଛନ୍ତୁ'), style: const TextStyle(fontWeight: FontWeight.w700)),
        ),
        const SizedBox(height: 20),

        Row(
          mainAxisAlignment: MainAxisAlignment.spaceAround,
          children: [
            _PreviewBadge(icon: Icons.storefront_outlined, label: _t('Local Stores', 'ଦୋକାନ'), palette: palette),
            _PreviewBadge(icon: Icons.restaurant_outlined, label: _t('Food & Dining', 'ଖାଦ୍ୟ'), palette: palette),
            _PreviewBadge(icon: Icons.shopping_bag_outlined, label: _t('Daily Needs', 'ଦୈନନ୍ଦିନ'), palette: palette),
            _PreviewBadge(icon: Icons.local_taxi_outlined, label: _t('Transport', 'ପରିବହନ'), palette: palette),
          ],
        ),
      ],
    );
  }

  Widget _buildPartialStep(AbashyakaPalette palette) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          _t('Select your locality in PIN $_pinCode', 'ପିନ୍ $_pinCode ରେ ଆପଣଙ୍କ ଅଞ୍ଚଳ ବାଛନ୍ତୁ'),
          style: TextStyle(fontSize: 18, fontWeight: FontWeight.w800, color: palette.textPrimary),
        ),
        const SizedBox(height: 6),
        Text(
          _t('This PIN code covers multiple localities. Choose yours to verify exact availability.', 'ଏହି ପିନ୍ କୋଡ୍ ଅଧୀନରେ ଏକାଧିକ ଅଞ୍ଚଳ ଅଛି। ଆପଣଙ୍କ ଅଞ୍ଚଳ ବାଛନ୍ତୁ।'),
          style: TextStyle(fontSize: 13, color: palette.textSecondary),
        ),
        const SizedBox(height: 14),
        for (final loc in _matchingLocalities)
          Card(
            color: palette.card,
            margin: const EdgeInsets.only(bottom: 10),
            child: ListTile(
              leading: const Icon(Icons.location_on_rounded, color: _kVibrantTeal),
              title: Text((loc['name'] ?? '').toString(), style: const TextStyle(fontWeight: FontWeight.w800)),
              subtitle: Text('${loc['district_name']}, ${loc['state_name']}'),
              trailing: const Icon(Icons.chevron_right),
              onTap: () => _checkAvailability(localityId: loc['id'].toString(), pinCode: _pinCode),
            ),
          ),
        const SizedBox(height: 8),
        TextButton(
          onPressed: () => setState(() => _step = _AvailabilityStep.choose),
          child: Text(_t('← Back to PIN / GPS', '← ପିନ୍ / GPS କୁ ଫେରନ୍ତୁ')),
        ),
      ],
    );
  }

  Widget _buildAvailableStep(AbashyakaPalette palette) {
    final enabledServices = <({IconData icon, String label})>[
      if (_capabilities['merchant_discovery'] == true) (icon: Icons.storefront_rounded, label: _t('Shopping', 'ସପିଂ')),
      if (_capabilities['food_delivery'] == true) (icon: Icons.restaurant_rounded, label: _t('Food', 'ଖାଦ୍ୟ')),
      if (_capabilities['grocery_delivery'] == true) (icon: Icons.shopping_basket_rounded, label: _t('Grocery', 'ଗ୍ରୋସରୀ')),
      if (_capabilities['medicines_delivery'] == true) (icon: Icons.medical_services_rounded, label: _t('Medicines', 'ଔଷଧ')),
      if (_capabilities['local_services'] == true) (icon: Icons.build_rounded, label: _t('Services', 'ସେବା')),
      if (_capabilities['transport'] == true) (icon: Icons.local_taxi_rounded, label: _t('Transport', 'ପରିବହନ')),
    ];

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Center(
          child: Container(
            width: 72,
            height: 72,
            decoration: BoxDecoration(
              color: const Color(0xFF10B981).withValues(alpha: 0.14),
              shape: BoxShape.circle,
            ),
            child: const Icon(Icons.check_circle_rounded, color: Color(0xFF10B981), size: 46),
          ),
        ),
        const SizedBox(height: 14),
        Text(
          _t('Great! We are in your area.', 'ବଢ଼ିଆ! ଆମେ ଆପଣଙ୍କ ଅଞ୍ଚଳରେ ଅଛୁ।'),
          textAlign: TextAlign.center,
          style: TextStyle(fontSize: 22, fontWeight: FontWeight.w900, color: palette.textPrimary),
        ),
        const SizedBox(height: 14),
        Container(
          padding: const EdgeInsets.all(14),
          decoration: BoxDecoration(
            color: palette.card,
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: palette.border),
          ),
          child: Row(
            children: [
              const Icon(Icons.location_on_rounded, color: _kVibrantTeal),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  '$_localityName, $_districtName, $_stateName${_pinCode.isNotEmpty ? ' – $_pinCode' : ''}',
                  style: TextStyle(fontWeight: FontWeight.w700, color: palette.textPrimary),
                ),
              ),
              TextButton(
                onPressed: () => setState(() => _step = _AvailabilityStep.choose),
                child: Text(_t('Change', 'ବଦଳାନ୍ତୁ'), style: const TextStyle(color: _kVibrantTeal, fontWeight: FontWeight.w800)),
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),
        Text(
          _t('Available services at your location:', 'ଆପଣଙ୍କ ଅଞ୍ଚଳରେ ଉପଲବ୍ଧ ସେବା:'),
          textAlign: TextAlign.center,
          style: TextStyle(fontSize: 13, color: palette.textSecondary),
        ),
        const SizedBox(height: 12),
        Wrap(
          alignment: WrapAlignment.center,
          spacing: 14,
          runSpacing: 12,
          children: [
            for (final s in enabledServices)
              _PreviewBadge(icon: s.icon, label: s.label, palette: palette),
          ],
        ),
        const SizedBox(height: 22),
        FilledButton(
          style: FilledButton.styleFrom(
            backgroundColor: _kDeepTeal,
            foregroundColor: Colors.white,
            minimumSize: const Size(0, 48),
            shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
          ),
          onPressed: _proceedToLogin,
          child: Text(_t('Continue to Login', 'ଲଗିନ୍ କୁ ଯାଆନ୍ତୁ'), style: const TextStyle(fontWeight: FontWeight.w800)),
        ),
        const SizedBox(height: 10),
        OutlinedButton(
          style: OutlinedButton.styleFrom(
            foregroundColor: palette.textPrimary,
            side: BorderSide(color: palette.border),
            minimumSize: const Size(0, 48),
            shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
          ),
          onPressed: _proceedToLogin,
          child: Text(_t('Create New Account', 'ନୂଆ ଖାତା ଖୋଲନ୍ତୁ'), style: const TextStyle(fontWeight: FontWeight.w700)),
        ),
      ],
    );
  }

  Widget _buildUnavailableStep(AbashyakaPalette palette) {
    final isComingSoon = _status == 'coming_soon';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Center(
          child: Container(
            width: 76,
            height: 76,
            decoration: BoxDecoration(
              color: _kMintWave.withValues(alpha: 0.14),
              shape: BoxShape.circle,
            ),
            child: Icon(
              isComingSoon ? Icons.schedule_rounded : Icons.explore_outlined,
              color: _kDeepTeal,
              size: 40,
            ),
          ),
        ),
        const SizedBox(height: 14),
        Text(
          isComingSoon
              ? _t("We're on our way!", 'ଆମେ ଶୀଘ୍ର ଆପଣଙ୍କ ଅଞ୍ଚଳକୁ ଆସିବୁ।')
              : _t('Service not available yet', 'ଏହି ଅଞ୍ଚଳରେ ସେବା ଏପର୍ଯ୍ୟନ୍ତ ଉପଲବ୍ଧ ନାହିଁ'),
          textAlign: TextAlign.center,
          style: TextStyle(fontSize: 21, fontWeight: FontWeight.w900, color: palette.textPrimary),
        ),
        const SizedBox(height: 8),
        Text(
          _t(
            "Abashyaka hasn't reached your neighbourhood yet. We're working to bring local shopping, food, transport and everyday services closer to you.",
            'ଆବଶ୍ୟକ ଏପର୍ଯ୍ୟନ୍ତ ଆପଣଙ୍କ ଅଞ୍ଚଳରେ ପହଞ୍ଚିନାହିଁ। ଆମେ ଶୀଘ୍ର ଆପଣଙ୍କ ନିକଟରେ ସ୍ଥାନୀୟ ଦୋକାନ, ଖାଦ୍ୟ, ପରିବହନ ଓ ସେବା ଆଣିବୁ।',
          ),
          textAlign: TextAlign.center,
          style: TextStyle(fontSize: 13, color: palette.textSecondary),
        ),
        const SizedBox(height: 14),
        Container(
          padding: const EdgeInsets.all(14),
          decoration: BoxDecoration(
            color: palette.card,
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: palette.border),
          ),
          child: Row(
            children: [
              const Icon(Icons.location_on_outlined, color: _kVibrantTeal),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  _localityName.isNotEmpty
                      ? '$_localityName, $_districtName${_pinCode.isNotEmpty ? ' – $_pinCode' : ''}'
                      : (_pinCode.isNotEmpty ? 'PIN code: $_pinCode' : 'Selected GPS location'),
                  style: TextStyle(fontWeight: FontWeight.w700, color: palette.textPrimary),
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),

        if (_notifySubmitted)
          Container(
            padding: const EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: const Color(0xFF10B981).withValues(alpha: 0.12),
              borderRadius: BorderRadius.circular(14),
            ),
            child: Text(
              _t(
                "Thank you! You're registered to receive a notification when Abashyaka launches here.",
                'ଧନ୍ୟବାଦ! ଏହି ଅଞ୍ଚଳରେ ଆରମ୍ଭ ହେବା ପରେ ଆପଣଙ୍କୁ ସୂଚନା ଦିଆଯିବ।',
              ),
              textAlign: TextAlign.center,
              style: const TextStyle(fontWeight: FontWeight.w700, color: Color(0xFF047857)),
            ),
          )
        else ...[
          TextField(
            controller: _notifyPhoneCtrl,
            keyboardType: TextInputType.phone,
            decoration: InputDecoration(
              labelText: _t('Mobile number for launch alert (optional if push enabled)', 'ସୂଚନା ପାଇଁ ମୋବାଇଲ୍ ନମ୍ବର'),
              prefixIcon: const Icon(Icons.phone_outlined),
              filled: true,
              fillColor: palette.card,
              border: OutlineInputBorder(borderRadius: BorderRadius.circular(14)),
            ),
          ),
          CheckboxListTile(
            contentPadding: EdgeInsets.zero,
            value: _consentGiven,
            onChanged: (v) => setState(() => _consentGiven = v ?? false),
            title: Text(
              _t(
                'I consent to receive a one-time launch notification when Abashyaka becomes active in my area.',
                'ମୋ ଅଞ୍ଚଳରେ ଆବଶ୍ୟକ ଆରମ୍ଭ ହେଲେ ସୂଚନା ପାଇବାକୁ ମୁଁ ସମ୍ମତି ଦେଉଛି।',
              ),
              style: TextStyle(fontSize: 12, color: palette.textSecondary),
            ),
          ),
          FilledButton.icon(
            style: FilledButton.styleFrom(
              backgroundColor: _kDeepTeal,
              foregroundColor: Colors.white,
              minimumSize: const Size(0, 48),
              shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
            ),
            onPressed: _submittingNotify ? null : _submitNotifyMe,
            icon: const Icon(Icons.notifications_active_outlined, size: 18),
            label: Text(
              _submittingNotify ? _t('Saving...', 'ସଂରକ୍ଷଣ ହେଉଛି...') : _t('Notify Me When Available', 'ଉପଲବ୍ଧ ହେଲେ ଜଣାନ୍ତୁ'),
              style: const TextStyle(fontWeight: FontWeight.w800),
            ),
          ),
        ],
        const SizedBox(height: 10),
        OutlinedButton.icon(
          style: OutlinedButton.styleFrom(
            foregroundColor: palette.textPrimary,
            side: BorderSide(color: palette.border),
            minimumSize: const Size(0, 48),
            shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
          ),
          onPressed: () => setState(() => _step = _AvailabilityStep.choose),
          icon: const Icon(Icons.pin_drop_outlined, size: 18),
          label: Text(_t('Try another PIN or location', 'ଅନ୍ୟ ପିନ୍ କିମ୍ବା ଅଞ୍ଚଳ ଚେଷ୍ଟା କରନ୍ତୁ'), style: const TextStyle(fontWeight: FontWeight.w700)),
        ),
      ],
    );
  }

  Widget _buildNetworkErrorStep(AbashyakaPalette palette) {
    return Container(
      padding: const EdgeInsets.all(20),
      decoration: BoxDecoration(
        color: palette.card,
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: palette.border),
      ),
      child: Column(
        children: [
          const Icon(Icons.wifi_off_rounded, size: 44, color: _kVibrantTeal),
          const SizedBox(height: 10),
          Text(
            _t('Temporary Connection Issue', 'ଅସ୍ଥାୟୀ ନେଟୱାର୍କ ସମସ୍ୟା'),
            style: TextStyle(fontSize: 17, fontWeight: FontWeight.w800, color: palette.textPrimary),
          ),
          const SizedBox(height: 6),
          Text(
            _t(
              'We could not verify service availability right now. Please check your connection and retry.',
              'ବର୍ତ୍ତମାନ ସେବା ଉପଲବ୍ଧତା ଯାଞ୍ଚ ହୋଇପାରିଲା ନାହିଁ। ଦୟାକରି ପୁଣି ଚେଷ୍ଟା କରନ୍ତୁ।',
            ),
            textAlign: TextAlign.center,
            style: TextStyle(fontSize: 13, color: palette.textSecondary),
          ),
          const SizedBox(height: 14),
          FilledButton(
            style: FilledButton.styleFrom(
              backgroundColor: _kDeepTeal,
              foregroundColor: Colors.white,
              minimumSize: const Size(160, 48),
            ),
            onPressed: () => setState(() => _step = _AvailabilityStep.choose),
            child: Text(_t('Retry', 'ପୁଣି ଚେଷ୍ଟା କରନ୍ତୁ')),
          ),
        ],
      ),
    );
  }
}

class _PreviewBadge extends StatelessWidget {
  const _PreviewBadge({required this.icon, required this.label, required this.palette});
  final IconData icon;
  final String label;
  final AbashyakaPalette palette;

  @override
  Widget build(BuildContext context) {
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Container(
          width: 46,
          height: 46,
          decoration: BoxDecoration(
            color: _kVibrantTeal.withValues(alpha: 0.12),
            shape: BoxShape.circle,
          ),
          child: Icon(icon, color: _kDeepTeal, size: 22),
        ),
        const SizedBox(height: 6),
        Text(label, style: TextStyle(fontSize: 11.5, fontWeight: FontWeight.w700, color: palette.textPrimary)),
      ],
    );
  }
}
