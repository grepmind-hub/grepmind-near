import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:url_launcher/url_launcher.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/providers/app_provider.dart';
import 'package:abashyaka_mobile/core/screens/transport_driver_workspace_screen.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';

const _kTransportTeal = Color(0xFF0F766E);

/// Unified Transport & Vehicles Landing Screen (Passenger Ride + Goods Transport)
class LocalTransportScreen extends ConsumerWidget {
  const LocalTransportScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final palette = context.abashyaka;
    final location = ref.watch(appLocationProvider);
    final pickupLabel = location.localityName.isNotEmpty
        ? '${location.localityName}, ${location.cityName}'
        : location.cityName;

    return Scaffold(
      backgroundColor: palette.canvas,
      appBar: AppBar(
        backgroundColor: _kTransportTeal,
        foregroundColor: Colors.white,
        title: const Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              'Transport & Vehicles',
              style: TextStyle(fontSize: 17, fontWeight: FontWeight.w800),
            ),
            Text(
              'ଯାତାୟାତ ଓ ପରିବହନ · Find vehicles near you',
              style: TextStyle(fontSize: 11, color: Colors.white70),
            ),
          ],
        ),
        actions: [
          IconButton(
            tooltip: 'My Rides & Bookings',
            icon: const Icon(Icons.receipt_long_outlined),
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => const TransportCustomerBookingsScreen(),
              ),
            ),
          ),
        ],
      ),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          // Pickup location banner
          Container(
            padding: const EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: palette.card,
              borderRadius: BorderRadius.circular(16),
              border: Border.all(color: palette.border),
            ),
            child: Row(
              children: [
                const Icon(
                  Icons.my_location_rounded,
                  color: _kTransportTeal,
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        'Your pickup location',
                        style: TextStyle(
                          fontSize: 11,
                          color: palette.textSecondary,
                        ),
                      ),
                      Text(
                        pickupLabel,
                        style: TextStyle(
                          fontSize: 15,
                          fontWeight: FontWeight.w800,
                          color: palette.textPrimary,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 18),

          _SegmentCard(
            title: 'Passenger Ride',
            subtitle: 'Auto, Cab, SUV & Traveller',
            ctaLabel: 'Find a ride',
            icon: Icons.local_taxi_rounded,
            palette: palette,
            onTap: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => const TransportDiscoveryScreen(segment: 'passenger'),
              ),
            ),
          ),
          const SizedBox(height: 14),
          _SegmentCard(
            title: 'Goods Transport',
            subtitle: 'Pickup, Mini Truck & Cargo',
            ctaLabel: 'Find a vehicle',
            icon: Icons.local_shipping_rounded,
            palette: palette,
            onTap: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => const TransportDiscoveryScreen(segment: 'goods'),
              ),
            ),
          ),
          const SizedBox(height: 22),

          // Quick links for Bookings & Driver Workspace
          Row(
            children: [
              Expanded(
                child: OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                    foregroundColor: palette.textPrimary,
                    side: BorderSide(color: palette.border),
                    minimumSize: const Size(0, 48),
                  ),
                  onPressed: () => Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => const TransportCustomerBookingsScreen(),
                    ),
                  ),
                  icon: const Icon(Icons.history_rounded),
                  label: const Text('My Bookings'),
                ),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: FilledButton.icon(
                  style: FilledButton.styleFrom(
                    backgroundColor: _kTransportTeal,
                    foregroundColor: Colors.white,
                    minimumSize: const Size(0, 48),
                  ),
                  onPressed: () => Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => const TransportDriverWorkspaceScreen(),
                    ),
                  ),
                  icon: const Icon(Icons.drive_eta_rounded),
                  label: const Text('Driver Mode'),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _SegmentCard extends StatelessWidget {
  const _SegmentCard({
    required this.title,
    required this.subtitle,
    required this.ctaLabel,
    required this.icon,
    required this.palette,
    required this.onTap,
  });

  final String title;
  final String subtitle;
  final String ctaLabel;
  final IconData icon;
  final AbashyakaPalette palette;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(18),
      child: Container(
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
                  width: 52,
                  height: 52,
                  decoration: BoxDecoration(
                    color: _kTransportTeal.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.circular(14),
                  ),
                  child: Icon(icon, color: _kTransportTeal, size: 28),
                ),
                const SizedBox(width: 14),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        title,
                        style: TextStyle(
                          fontSize: 17,
                          fontWeight: FontWeight.w800,
                          color: palette.textPrimary,
                        ),
                      ),
                      const SizedBox(height: 3),
                      Text(
                        subtitle,
                        style: TextStyle(
                          fontSize: 13,
                          color: palette.textSecondary,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 14),
            SizedBox(
              width: double.infinity,
              child: FilledButton(
                style: FilledButton.styleFrom(
                  backgroundColor: _kTransportTeal,
                  foregroundColor: Colors.white,
                  minimumSize: const Size(0, 48),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(12),
                  ),
                ),
                onPressed: onTap,
                child: Text(ctaLabel, style: const TextStyle(fontWeight: FontWeight.w700)),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Discovery Screen for Nearby Available Passenger or Goods Vehicles
class TransportDiscoveryScreen extends ConsumerStatefulWidget {
  const TransportDiscoveryScreen({super.key, required this.segment});
  final String segment;

  @override
  ConsumerState<TransportDiscoveryScreen> createState() =>
      _TransportDiscoveryScreenState();
}

class _TransportDiscoveryScreenState
    extends ConsumerState<TransportDiscoveryScreen> {
  bool _loading = true;
  String? _error;
  List<Map<String, dynamic>> _categories = const [];
  List<Map<String, dynamic>> _vehicles = const [];
  String _selectedCategory = 'all';
  double _radiusKm = 5;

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
    final loc = ref.read(appLocationProvider);
    try {
      final catRes = await apiClient.get(
        '/transport/categories',
        queryParameters: {'segment': widget.segment},
      );
      final vehRes = await apiClient.get(
        '/transport/vehicles/nearby',
        queryParameters: {
          'segment': widget.segment,
          'lat': loc.latitude,
          'lng': loc.longitude,
          'radius_km': _radiusKm,
          if (_selectedCategory != 'all') 'category_slug': _selectedCategory,
        },
      );
      if (!mounted) return;
      setState(() {
        _categories =
            ((catRes.data as Map<String, dynamic>)['data'] as List? ?? [])
                .whereType<Map<String, dynamic>>()
                .toList(growable: false);
        _vehicles =
            ((vehRes.data as Map<String, dynamic>)['data'] as List? ?? [])
                .whereType<Map<String, dynamic>>()
                .toList(growable: false);
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _error = 'Could not load nearby vehicles. Check connection and retry.';
      });
    }
  }

  Future<void> _callDriver(String phone) async {
    final uri = Uri.parse('tel:$phone');
    if (await canLaunchUrl(uri)) {
      await launchUrl(uri);
    }
  }

  Future<void> _openBookingSheet(Map<String, dynamic> vehicle) async {
    final loc = ref.read(appLocationProvider);
    final pickupCtrl = TextEditingController(
      text: loc.localityName.isNotEmpty
          ? '${loc.localityName}, ${loc.cityName}'
          : loc.cityName,
    );
    final destCtrl = TextEditingController();
    final notesCtrl = TextEditingController();
    final weightCtrl = TextEditingController();
    final dimCtrl = TextEditingController();
    int passengers = 1;
    String goodsType = 'Household items';
    bool loadingAssist = false;
    bool unloadingAssist = false;

    final submitted = await showModalBottomSheet<bool>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) => Padding(
          padding: EdgeInsets.fromLTRB(
            20,
            16,
            20,
            MediaQuery.of(ctx).viewInsets.bottom + 20,
          ),
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  widget.segment == 'goods'
                      ? 'Book ${vehicle['category_name']}'
                      : 'Request ${vehicle['category_name']}',
                  style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w800),
                ),
                const SizedBox(height: 12),
                TextField(
                  controller: pickupCtrl,
                  decoration: const InputDecoration(labelText: 'Pickup Location *'),
                ),
                const SizedBox(height: 10),
                TextField(
                  controller: destCtrl,
                  decoration: const InputDecoration(labelText: 'Destination *'),
                ),
                const SizedBox(height: 10),
                if (widget.segment == 'passenger')
                  Row(
                    children: [
                      const Text('Passengers: '),
                      IconButton(
                        onPressed: passengers > 1
                            ? () => setSheet(() => passengers--)
                            : null,
                        icon: const Icon(Icons.remove_circle_outline),
                      ),
                      Text('$passengers', style: const TextStyle(fontWeight: FontWeight.w800)),
                      IconButton(
                        onPressed: () => setSheet(() => passengers++),
                        icon: const Icon(Icons.add_circle_outline),
                      ),
                    ],
                  )
                else ...[
                  DropdownButtonFormField<String>(
                    initialValue: goodsType,
                    decoration: const InputDecoration(labelText: 'Type of Goods *'),
                    items: const [
                      'Household items',
                      'Furniture',
                      'Electronics',
                      'Agricultural produce',
                      'Construction materials',
                      'Commercial goods',
                    ]
                        .map((g) => DropdownMenuItem(value: g, child: Text(g)))
                        .toList(),
                    onChanged: (v) {
                      if (v != null) setSheet(() => goodsType = v);
                    },
                  ),
                  const SizedBox(height: 10),
                  TextField(
                    controller: weightCtrl,
                    keyboardType: TextInputType.number,
                    decoration: const InputDecoration(labelText: 'Approximate Weight (kg)'),
                  ),
                  const SizedBox(height: 10),
                  TextField(
                    controller: dimCtrl,
                    decoration: const InputDecoration(labelText: 'Load Dimensions (optional)'),
                  ),
                  CheckboxListTile(
                    contentPadding: EdgeInsets.zero,
                    value: loadingAssist,
                    onChanged: (v) => setSheet(() => loadingAssist = v ?? false),
                    title: const Text('Loading assistance needed'),
                  ),
                  CheckboxListTile(
                    contentPadding: EdgeInsets.zero,
                    value: unloadingAssist,
                    onChanged: (v) => setSheet(() => unloadingAssist = v ?? false),
                    title: const Text('Unloading assistance needed'),
                  ),
                ],
                TextField(
                  controller: notesCtrl,
                  decoration: const InputDecoration(labelText: 'Additional Notes'),
                ),
                const SizedBox(height: 16),
                SizedBox(
                  width: double.infinity,
                  child: FilledButton(
                    style: FilledButton.styleFrom(
                      backgroundColor: _kTransportTeal,
                      foregroundColor: Colors.white,
                      minimumSize: const Size(0, 48),
                      padding: const EdgeInsets.symmetric(vertical: 14),
                    ),
                    onPressed: () async {
                      if (pickupCtrl.text.trim().isEmpty ||
                          destCtrl.text.trim().isEmpty) {
                        return;
                      }
                      await apiClient.post(
                        '/transport/bookings',
                        data: {
                          'vehicle_id': vehicle['vehicle_id'],
                          'pickup_address': pickupCtrl.text.trim(),
                          'pickup_locality': loc.localityName,
                          'pickup_lat': loc.latitude,
                          'pickup_lng': loc.longitude,
                          'destination_address': destCtrl.text.trim(),
                          'passenger_count': passengers,
                          if (widget.segment == 'goods') ...{
                            'goods_type': goodsType,
                            'approx_weight_kg':
                                double.tryParse(weightCtrl.text.trim()) ?? 0,
                            'load_dimensions': dimCtrl.text.trim(),
                            'loading_assistance': loadingAssist,
                            'unloading_assistance': unloadingAssist,
                          },
                          'notes': notesCtrl.text.trim(),
                        },
                      );
                      if (ctx.mounted) Navigator.pop(ctx, true);
                    },
                    child: const Text('Submit Request'),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
    if (submitted == true && mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Request sent! Driver will respond with a fare quote.'),
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    final isGoods = widget.segment == 'goods';
    return Scaffold(
      backgroundColor: palette.canvas,
      appBar: AppBar(
        backgroundColor: _kTransportTeal,
        foregroundColor: Colors.white,
        iconTheme: const IconThemeData(color: Colors.white),
        titleTextStyle: const TextStyle(
          color: Colors.white,
          fontSize: 18,
          fontWeight: FontWeight.w800,
        ),
        title: Text(isGoods ? 'Goods Transport' : 'Local Cab & Auto'),
        actions: [
          PopupMenuButton<double>(
            initialValue: _radiusKm,
            onSelected: (r) {
              setState(() => _radiusKm = r);
              _load();
            },
            itemBuilder: (_) => const [
              PopupMenuItem(value: 3, child: Text('Within 3 km')),
              PopupMenuItem(value: 5, child: Text('Within 5 km')),
              PopupMenuItem(value: 10, child: Text('Within 10 km')),
              PopupMenuItem(value: 15, child: Text('Within 15 km')),
            ],
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12),
              child: Center(
                child: Text('${_radiusKm.toInt()} km', style: const TextStyle(fontWeight: FontWeight.w700)),
              ),
            ),
          ),
        ],
      ),
      body: Column(
        children: [
          Container(
            width: double.infinity,
            margin: const EdgeInsets.all(14),
            padding: const EdgeInsets.all(16),
            decoration: BoxDecoration(
              color: _kTransportTeal,
              borderRadius: BorderRadius.circular(18),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  isGoods ? 'Move anything, locally' : 'Your local ride is here',
                  style: const TextStyle(color: Colors.white, fontSize: 17, fontWeight: FontWeight.w800),
                ),
                const SizedBox(height: 4),
                Text(
                  '${_vehicles.length} vehicles available within ${_radiusKm.toInt()} km',
                  style: const TextStyle(color: Colors.white70, fontSize: 13),
                ),
              ],
            ),
          ),
          SizedBox(
            height: 44,
            child: ListView(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 14),
              children: [
                Padding(
                  padding: const EdgeInsets.only(right: 8),
                  child: ChoiceChip(
                    label: const Text('All'),
                    selected: _selectedCategory == 'all',
                    onSelected: (_) {
                      setState(() => _selectedCategory = 'all');
                      _load();
                    },
                  ),
                ),
                for (final c in _categories)
                  Padding(
                    padding: const EdgeInsets.only(right: 8),
                    child: ChoiceChip(
                      label: Text(c['name'].toString()),
                      selected: _selectedCategory == c['slug'],
                      onSelected: (_) {
                        setState(() => _selectedCategory = c['slug'].toString());
                        _load();
                      },
                    ),
                  ),
              ],
            ),
          ),
          const SizedBox(height: 8),
          Expanded(
            child: _loading
                ? const Center(child: CircularProgressIndicator())
                : _error != null
                ? Center(child: Text(_error!))
                : _vehicles.isEmpty
                ? Center(
                    child: Padding(
                      padding: const EdgeInsets.all(24),
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(Icons.directions_car_outlined, size: 44, color: palette.textSecondary),
                          const SizedBox(height: 10),
                          Text(
                            'No available vehicles found within ${_radiusKm.toInt()} km.',
                            textAlign: TextAlign.center,
                            style: TextStyle(color: palette.textSecondary, fontSize: 14),
                          ),
                          if (_radiusKm < 15) ...[
                            const SizedBox(height: 12),
                            FilledButton(
                              style: FilledButton.styleFrom(
                                backgroundColor: _kTransportTeal,
                                foregroundColor: Colors.white,
                                minimumSize: const Size(0, 44),
                              ),
                              onPressed: () {
                                setState(() => _radiusKm = _radiusKm < 10 ? 10 : 15);
                                _load();
                              },
                              child: Text(_radiusKm < 10 ? 'Expand search to 10 km' : 'Expand search to 15 km'),
                            ),
                          ],
                        ],
                      ),
                    ),
                  )
                : RefreshIndicator(
                    onRefresh: _load,
                    child: ListView.builder(
                      padding: const EdgeInsets.all(14),
                      itemCount: _vehicles.length,
                      itemBuilder: (context, i) {
                        final v = _vehicles[i];
                        final frontPhoto = (v['front_photo_url'] ?? '').toString();
                        final baseOrigin = apiClient.dio.options.baseUrl.replaceAll('/api/v1', '');
                        final photoFull = frontPhoto.isEmpty
                            ? ''
                            : (frontPhoto.startsWith('http') ? frontPhoto : '$baseOrigin$frontPhoto');
                        return Card(
                          color: palette.card,
                          margin: const EdgeInsets.only(bottom: 12),
                          shape: RoundedRectangleBorder(
                            borderRadius: BorderRadius.circular(16),
                            side: BorderSide(color: palette.border),
                          ),
                          child: Padding(
                            padding: const EdgeInsets.all(14),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Row(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    if (photoFull.isNotEmpty) ...[
                                      ClipRRect(
                                        borderRadius: BorderRadius.circular(12),
                                        child: Image.network(
                                          photoFull,
                                          width: 56,
                                          height: 56,
                                          fit: BoxFit.cover,
                                          errorBuilder: (_, _, _) => const SizedBox.shrink(),
                                        ),
                                      ),
                                      const SizedBox(width: 12),
                                    ],
                                    Expanded(
                                      child: Column(
                                        crossAxisAlignment: CrossAxisAlignment.start,
                                        children: [
                                          Row(
                                            mainAxisAlignment: MainAxisAlignment.spaceBetween,
                                            children: [
                                              Expanded(
                                                child: Text(
                                                  (v['make_model'] ?? '').toString().isNotEmpty
                                                      ? '${v['make_model']} — ${v['category_name']}'
                                                      : v['category_name'].toString(),
                                                  style: TextStyle(
                                                    fontSize: 15,
                                                    fontWeight: FontWeight.w800,
                                                    color: palette.textPrimary,
                                                  ),
                                                ),
                                              ),
                                              Text(
                                                '● Available',
                                                style: TextStyle(
                                                  fontSize: 12,
                                                  fontWeight: FontWeight.w700,
                                                  color: Colors.green.shade500,
                                                ),
                                              ),
                                            ],
                                          ),
                                          const SizedBox(height: 4),
                                          Text(
                                            '${v['driver_name']} · ${v['masked_plate']}',
                                            style: TextStyle(color: palette.textSecondary, fontSize: 13),
                                          ),
                                          const SizedBox(height: 2),
                                          Text(
                                            isGoods
                                                ? '${v['distance_km']} km away · Load capacity: ${v['load_capacity_kg']} kg'
                                                : '${v['distance_km']} km away · ${v['seat_capacity']} seats',
                                            style: TextStyle(color: palette.textSecondary, fontSize: 12),
                                          ),
                                        ],
                                      ),
                                    ),
                                  ],
                                ),
                                const SizedBox(height: 12),
                                Row(
                                  children: [
                                    Expanded(
                                      child: OutlinedButton.icon(
                                        style: OutlinedButton.styleFrom(
                                          foregroundColor: palette.textPrimary,
                                          side: BorderSide(color: palette.border),
                                          minimumSize: const Size(0, 48),
                                        ),
                                        onPressed: () => _callDriver(v['driver_phone'].toString()),
                                        icon: const Icon(Icons.call_outlined, size: 16),
                                        label: const Text('Call driver', style: TextStyle(fontWeight: FontWeight.w700)),
                                      ),
                                    ),
                                    const SizedBox(width: 10),
                                    Expanded(
                                      child: FilledButton(
                                        style: FilledButton.styleFrom(
                                          backgroundColor: _kTransportTeal,
                                          foregroundColor: Colors.white,
                                          minimumSize: const Size(0, 48),
                                        ),
                                        onPressed: () => _openBookingSheet(v),
                                        child: Text(
                                          isGoods ? 'Book vehicle' : 'Request ride',
                                          style: const TextStyle(fontWeight: FontWeight.w700),
                                        ),
                                      ),
                                    ),
                                  ],
                                ),
                              ],
                            ),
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

/// Customer's Transport Bookings (Confirm Fare Quote, View Pickup Code, Rate Driver)
class TransportCustomerBookingsScreen extends StatefulWidget {
  const TransportCustomerBookingsScreen({super.key});

  @override
  State<TransportCustomerBookingsScreen> createState() =>
      _TransportCustomerBookingsScreenState();
}

class _TransportCustomerBookingsScreenState
    extends State<TransportCustomerBookingsScreen> {
  bool _loading = true;
  List<Map<String, dynamic>> _bookings = const [];
  final Map<String, String> _pickupCodes = {};

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final res = await apiClient.get('/transport/bookings');
      final rows = ((res.data as Map<String, dynamic>)['data'] as List? ?? [])
          .whereType<Map<String, dynamic>>()
          .toList(growable: false);
      if (!mounted) return;
      setState(() {
        _bookings = rows;
        _loading = false;
      });
    } catch (_) {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _confirmFare(String id) async {
    final res = await apiClient.post('/transport/bookings/$id/confirm');
    final code = ((res.data as Map<String, dynamic>)['data']
        as Map<String, dynamic>)['pickup_code']
        ?.toString();
    if (code != null) {
      _pickupCodes[id] = code;
    }
    await _load();
  }

  Future<void> _rateDriver(String id) async {
    int rating = 5;
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlg) => AlertDialog(
          title: const Text('Rate Driver'),
          content: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: List.generate(
              5,
              (i) => IconButton(
                onPressed: () => setDlg(() => rating = i + 1),
                icon: Icon(
                  i < rating ? Icons.star : Icons.star_border,
                  color: Colors.amber,
                ),
              ),
            ),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
            FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Submit')),
          ],
        ),
      ),
    );
    if (ok == true) {
      await apiClient.post('/transport/bookings/$id/rate', data: {'rating': rating});
      await _load();
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    return Scaffold(
      backgroundColor: palette.canvas,
      appBar: AppBar(
        backgroundColor: _kTransportTeal,
        foregroundColor: Colors.white,
        title: const Text('My Transport Bookings'),
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _bookings.isEmpty
          ? Center(
              child: Text('No transport bookings yet.', style: TextStyle(color: palette.textSecondary)),
            )
          : RefreshIndicator(
              onRefresh: _load,
              child: ListView.builder(
                padding: const EdgeInsets.all(14),
                itemCount: _bookings.length,
                itemBuilder: (_, i) {
                  final b = _bookings[i];
                  final id = b['id'].toString();
                  final status = b['status'].toString();
                  final quote = (b['quoted_fare_minor'] as num?)?.toInt() ?? 0;
                  final code = _pickupCodes[id];
                  return Card(
                    color: palette.card,
                    margin: const EdgeInsets.only(bottom: 12),
                    child: Padding(
                      padding: const EdgeInsets.all(14),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            mainAxisAlignment: MainAxisAlignment.spaceBetween,
                            children: [
                              Text(b['reference_code'].toString(), style: const TextStyle(fontWeight: FontWeight.w800)),
                              Chip(label: Text(status.toUpperCase())),
                            ],
                          ),
                          Text('${b['category_name']} · ${b['driver_name']} (${b['vehicle_plate']})'),
                          Text('${b['pickup_address']} → ${b['destination_address']}', style: TextStyle(color: palette.textSecondary)),
                          if (quote > 0)
                            Text(
                              'Driver Quote: ₹${(quote / 100).toStringAsFixed(0)}',
                              style: const TextStyle(fontWeight: FontWeight.w800, color: _kTransportTeal),
                            ),
                          if (code != null)
                            Container(
                              margin: const EdgeInsets.only(top: 8),
                              padding: const EdgeInsets.all(10),
                              decoration: BoxDecoration(
                                color: Colors.teal.shade50,
                                borderRadius: BorderRadius.circular(10),
                              ),
                              child: Text(
                                'Pickup Confirmation Code: $code',
                                style: TextStyle(fontWeight: FontWeight.w900, color: Colors.teal.shade900),
                              ),
                            ),
                          const SizedBox(height: 10),
                          Wrap(
                            spacing: 8,
                            children: [
                              if (status == 'quoted')
                                FilledButton(
                                  style: FilledButton.styleFrom(
                                    backgroundColor: _kTransportTeal,
                                    foregroundColor: Colors.white,
                                    minimumSize: const Size(0, 44),
                                  ),
                                  onPressed: () => _confirmFare(id),
                                  child: const Text('Confirm Fare'),
                                ),
                              if (status == 'requested' || status == 'quoted' || status == 'confirmed')
                                OutlinedButton(
                                  style: OutlinedButton.styleFrom(
                                    foregroundColor: palette.textPrimary,
                                    side: BorderSide(color: palette.border),
                                    minimumSize: const Size(0, 44),
                                  ),
                                  onPressed: () async {
                                    await apiClient.post('/transport/bookings/$id/cancel');
                                    await _load();
                                  },
                                  child: const Text('Cancel'),
                                ),
                              if (status == 'completed' && b['customer_rating'] == null)
                                FilledButton(
                                  style: FilledButton.styleFrom(
                                    backgroundColor: _kTransportTeal,
                                    foregroundColor: Colors.white,
                                    minimumSize: const Size(0, 44),
                                  ),
                                  onPressed: () => _rateDriver(id),
                                  child: const Text('Rate Driver'),
                                ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  );
                },
              ),
            ),
    );
  }
}
