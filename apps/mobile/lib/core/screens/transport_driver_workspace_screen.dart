import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:geolocator/geolocator.dart';
import 'package:image_picker/image_picker.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/providers/app_provider.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';

const _kTransportTeal = Color(0xFF0F766E);

class TransportDriverWorkspaceScreen extends ConsumerStatefulWidget {
  const TransportDriverWorkspaceScreen({super.key});

  @override
  ConsumerState<TransportDriverWorkspaceScreen> createState() =>
      _TransportDriverWorkspaceScreenState();
}

class _TransportDriverWorkspaceScreenState
    extends ConsumerState<TransportDriverWorkspaceScreen> {
  bool _loading = true;
  String? _error;
  bool _registered = false;
  bool _editMode = false;
  String? _editingVehicleId;
  Map<String, dynamic>? _driver;
  List<Map<String, dynamic>> _vehicles = const [];
  String? _selectedVehicleId;
  int _todaysRides = 0;
  int _pendingRequests = 0;
  List<Map<String, dynamic>> _bookings = const [];
  List<Map<String, dynamic>> _categories = const [];
  Timer? _heartbeatTimer;

  // Onboarding / Edit form controllers
  final _nameCtrl = TextEditingController();
  final _phoneCtrl = TextEditingController();
  final _dlCtrl = TextEditingController();
  final _dlCatCtrl = TextEditingController(text: 'LMV-TR');
  final _regCtrl = TextEditingController();
  final _modelCtrl = TextEditingController();
  final _rcCtrl = TextEditingController();
  final _insCtrl = TextEditingController();
  final _permitCtrl = TextEditingController();
  final _localitiesCtrl = TextEditingController(text: 'Chhatia, Kuanpal');
  String _selectedCatSlug = 'auto_rickshaw';

  // Uploaded photo paths (/media/transport/...)
  String _driverPhotoUrl = '';
  String _frontPhotoUrl = '';
  String _sidePhotoUrl = '';
  String _interiorPhotoUrl = '';
  String? _uploadingSlot;
  bool _submitting = false;

  @override
  void initState() {
    super.initState();
    final user = ref.read(authProvider).user;
    if (user != null) {
      _nameCtrl.text = user.displayName ?? '';
      _phoneCtrl.text = user.phoneE164;
    }
    _loadAll();
  }

  @override
  void dispose() {
    _heartbeatTimer?.cancel();
    _nameCtrl.dispose();
    _phoneCtrl.dispose();
    _dlCtrl.dispose();
    _dlCatCtrl.dispose();
    _regCtrl.dispose();
    _modelCtrl.dispose();
    _rcCtrl.dispose();
    _insCtrl.dispose();
    _permitCtrl.dispose();
    _localitiesCtrl.dispose();
    super.dispose();
  }

  Future<void> _loadAll() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final catRes = await apiClient.get('/transport/categories');
      final cats = ((catRes.data as Map<String, dynamic>)['data'] as List? ?? [])
          .whereType<Map<String, dynamic>>()
          .toList(growable: false);

      final profRes = await apiClient.get('/transport/driver/profile');
      final profData =
          (profRes.data as Map<String, dynamic>)['data'] as Map<String, dynamic>;
      final registered = profData['registered'] == true;
      List<Map<String, dynamic>> bookings = const [];
      List<Map<String, dynamic>> vehicles = const [];
      if (registered) {
        vehicles = (profData['vehicles'] as List? ?? [])
            .whereType<Map<String, dynamic>>()
            .toList(growable: false);
        final bookRes = await apiClient.get('/transport/driver/bookings');
        bookings =
            ((bookRes.data as Map<String, dynamic>)['data'] as List? ?? [])
                .whereType<Map<String, dynamic>>()
                .toList(growable: false);
      }
      if (!mounted) return;
      setState(() {
        _categories = cats;
        if (cats.isNotEmpty &&
            !cats.any((c) => c['slug'] == _selectedCatSlug)) {
          _selectedCatSlug = cats.first['slug'].toString();
        }
        _registered = registered;
        _driver = profData['driver'] as Map<String, dynamic>?;
        _vehicles = vehicles;
        if (vehicles.isNotEmpty &&
            (_selectedVehicleId == null ||
                !vehicles.any((v) => v['id'] == _selectedVehicleId))) {
          _selectedVehicleId = vehicles.first['id'].toString();
        }
        _todaysRides = (profData['todays_rides'] as num?)?.toInt() ?? 0;
        _pendingRequests = (profData['pending_requests'] as num?)?.toInt() ?? 0;
        _bookings = bookings;
        _loading = false;
      });
      _syncHeartbeatTimer();
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _error = 'Could not load Driver Workspace. Please retry.';
      });
    }
  }

  Map<String, dynamic>? get _activeVehicle {
    for (final v in _vehicles) {
      if (v['id'] == _selectedVehicleId) return v;
    }
    return _vehicles.isNotEmpty ? _vehicles.first : null;
  }

  void _enterEditMode() {
    final drv = _driver;
    final v = _activeVehicle;
    if (drv != null) {
      _nameCtrl.text = (drv['full_name'] ?? '').toString();
      _phoneCtrl.text = (drv['phone_e164'] ?? '').toString();
      _dlCtrl.text = (drv['dl_number'] ?? '').toString();
      _dlCatCtrl.text = (drv['dl_category'] ?? 'LMV-TR').toString();
      _driverPhotoUrl = (drv['photo_url'] ?? '').toString();
    }
    if (v != null) {
      _editingVehicleId = v['id'].toString();
      _selectedCatSlug = (v['category_slug'] ?? _selectedCatSlug).toString();
      _regCtrl.text = (v['registration_number'] ?? '').toString();
      _modelCtrl.text = (v['make_model'] ?? '').toString();
      _rcCtrl.text = (v['rc_number'] ?? '').toString();
      _insCtrl.text = (v['insurance_policy'] ?? '').toString();
      _permitCtrl.text = (v['permit_number'] ?? '').toString();
      _frontPhotoUrl = (v['front_photo_key'] ?? '').toString();
      _sidePhotoUrl = (v['side_photo_key'] ?? '').toString();
      _interiorPhotoUrl = (v['interior_photo_key'] ?? '').toString();
      final locs = (v['service_localities'] as List?)?.join(', ') ?? '';
      if (locs.isNotEmpty) _localitiesCtrl.text = locs;
    }
    setState(() => _editMode = true);
  }

  Future<void> _pickAndUploadPhoto(String slot) async {
    final source = await showModalBottomSheet<ImageSource>(
      context: context,
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              leading: const Icon(Icons.camera_alt_outlined),
              title: const Text('Take Photo (Camera)'),
              onTap: () => Navigator.pop(ctx, ImageSource.camera),
            ),
            ListTile(
              leading: const Icon(Icons.photo_library_outlined),
              title: const Text('Choose from Gallery'),
              onTap: () => Navigator.pop(ctx, ImageSource.gallery),
            ),
          ],
        ),
      ),
    );
    if (source == null) return;
    final picked = await ImagePicker().pickImage(
      source: source,
      maxWidth: 1440,
      imageQuality: 82,
    );
    if (picked == null) return;

    setState(() => _uploadingSlot = slot);
    try {
      final formData = FormData.fromMap({
        'purpose': 'transport',
        'file': await MultipartFile.fromFile(picked.path),
      });
      final res = await apiClient.dio.post('/media/upload', data: formData);
      final url = (res.data as Map<String, dynamic>)['url']?.toString() ?? '';
      if (url.isNotEmpty && mounted) {
        setState(() {
          switch (slot) {
            case 'driver':
              _driverPhotoUrl = url;
            case 'front':
              _frontPhotoUrl = url;
            case 'side':
              _sidePhotoUrl = url;
            case 'interior':
              _interiorPhotoUrl = url;
          }
        });
      }
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Photo upload failed: $e')),
      );
    } finally {
      if (mounted) setState(() => _uploadingSlot = null);
    }
  }

  void _syncHeartbeatTimer() {
    _heartbeatTimer?.cancel();
    final active = _activeVehicle;
    if (active != null && active['availability_status'] == 'available') {
      _heartbeatTimer = Timer.periodic(
        const Duration(seconds: 60),
        (_) => _pushAvailability('available', silent: true),
      );
    }
  }

  Future<({double lat, double lng})> _resolveCoordinates() async {
    try {
      var perm = await Geolocator.checkPermission();
      if (perm == LocationPermission.denied) {
        perm = await Geolocator.requestPermission();
      }
      if (perm == LocationPermission.whileInUse ||
          perm == LocationPermission.always) {
        final pos = await Geolocator.getCurrentPosition(
          desiredAccuracy: LocationAccuracy.medium,
          timeLimit: const Duration(seconds: 6),
        );
        return (lat: pos.latitude, lng: pos.longitude);
      }
    } catch (_) {}
    final loc = ref.read(appLocationProvider);
    return (lat: loc.latitude, lng: loc.longitude);
  }

  Future<void> _pushAvailability(String status, {bool silent = false}) async {
    final v = _activeVehicle;
    if (v == null) return;
    try {
      final coords = status == 'available' ? await _resolveCoordinates() : null;
      await apiClient.patch(
        '/transport/driver/availability',
        data: {
          'vehicle_id': v['id'],
          'status': status,
          if (coords != null) 'lat': coords.lat,
          if (coords != null) 'lng': coords.lng,
        },
      );
      if (!silent) {
        await _loadAll();
      }
    } catch (e) {
      if (!mounted || silent) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Could not update availability: $e')),
      );
    }
  }

  Future<void> _submitOnboarding() async {
    if (_nameCtrl.text.trim().isEmpty ||
        _phoneCtrl.text.trim().isEmpty ||
        _dlCtrl.text.trim().isEmpty ||
        _regCtrl.text.trim().isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Please enter name, phone, DL number, and vehicle number.'),
        ),
      );
      return;
    }
    setState(() => _submitting = true);
    final payload = {
      'full_name': _nameCtrl.text.trim(),
      'phone_e164': _phoneCtrl.text.trim(),
      'photo_url': _driverPhotoUrl,
      'dl_number': _dlCtrl.text.trim(),
      'dl_category': _dlCatCtrl.text.trim(),
      'category_slug': _selectedCatSlug,
      'registration_number': _regCtrl.text.trim(),
      'make_model': _modelCtrl.text.trim(),
      'rc_number': _rcCtrl.text.trim(),
      'insurance_policy': _insCtrl.text.trim(),
      'permit_number': _permitCtrl.text.trim(),
      'front_photo_key': _frontPhotoUrl,
      'side_photo_key': _sidePhotoUrl,
      'interior_photo_key': _interiorPhotoUrl,
      'service_localities': _localitiesCtrl.text
          .split(',')
          .map((s) => s.trim())
          .where((s) => s.isNotEmpty)
          .toList(),
    };
    try {
      if (_editMode && _editingVehicleId != null) {
        await apiClient.patch(
          '/transport/driver/vehicles/$_editingVehicleId',
          data: payload,
        );
      } else {
        await apiClient.post('/transport/driver/onboard', data: payload);
      }
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            _editMode
                ? 'Updated details submitted for Admin verification.'
                : 'Registration submitted for Admin verification.',
          ),
        ),
      );
      setState(() => _editMode = false);
      await _loadAll();
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Submission failed: $e')),
      );
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  Future<void> _quoteBooking(String bookingId) async {
    final fareCtrl = TextEditingController();
    final notesCtrl = TextEditingController();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Send Fare Quote'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            TextField(
              controller: fareCtrl,
              keyboardType: TextInputType.number,
              decoration: const InputDecoration(
                labelText: 'Quoted Fare (₹)',
                hintText: 'e.g. 150',
              ),
            ),
            const SizedBox(height: 10),
            TextField(
              controller: notesCtrl,
              decoration: const InputDecoration(
                labelText: 'Notes (optional)',
                hintText: 'Includes waiting / toll etc.',
              ),
            ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('Send Quote'),
          ),
        ],
      ),
    );
    if (ok != true) return;
    final rupees = double.tryParse(fareCtrl.text.trim()) ?? 0;
    if (rupees <= 0) return;
    await apiClient.post(
      '/transport/driver/bookings/$bookingId/quote',
      data: {
        'quoted_fare_minor': (rupees * 100).round(),
        'quotation_notes': notesCtrl.text.trim(),
      },
    );
    await _loadAll();
  }

  Future<void> _startWithOtp(String bookingId) async {
    final otpCtrl = TextEditingController();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Enter Customer Pickup Code'),
        content: TextField(
          controller: otpCtrl,
          keyboardType: TextInputType.number,
          maxLength: 4,
          decoration: const InputDecoration(
            labelText: '4-digit Pickup Code',
            hintText: '1234',
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('Start Trip'),
          ),
        ],
      ),
    );
    if (ok != true || otpCtrl.text.trim().length != 4) return;
    try {
      await apiClient.post(
        '/transport/driver/bookings/$bookingId/start',
        data: {'pickup_code': otpCtrl.text.trim()},
      );
      await _loadAll();
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Invalid pickup code or state: $e')),
      );
    }
  }

  String _resolveMediaUrl(String path) {
    if (path.isEmpty) return '';
    if (path.startsWith('http://') || path.startsWith('https://')) return path;
    final base = apiClient.dio.options.baseUrl.replaceAll('/api/v1', '');
    return '$base$path';
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    return Scaffold(
      backgroundColor: palette.canvas,
      appBar: AppBar(
        backgroundColor: _kTransportTeal,
        foregroundColor: Colors.white,
        title: const Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text('Driver Workspace', style: TextStyle(fontSize: 17, fontWeight: FontWeight.w800)),
            Text('Manage your vehicle & rides', style: TextStyle(fontSize: 11, color: Colors.white70)),
          ],
        ),
        actions: [
          if (_registered && !_editMode)
            IconButton(
              tooltip: 'Edit / Resubmit Details',
              onPressed: _enterEditMode,
              icon: const Icon(Icons.edit_outlined),
            ),
          IconButton(onPressed: _loadAll, icon: const Icon(Icons.refresh)),
        ],
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _error != null
          ? Center(child: Text(_error!))
          : (!_registered || _editMode)
          ? _buildOnboardingForm(palette)
          : _buildWorkspace(palette),
    );
  }

  Widget _photoUploadTile(String label, String slot, String currentPath, AbashyakaPalette palette) {
    final fullUrl = _resolveMediaUrl(currentPath);
    final uploading = _uploadingSlot == slot;
    return InkWell(
      onTap: uploading ? null : () => _pickAndUploadPhoto(slot),
      borderRadius: BorderRadius.circular(12),
      child: Container(
        padding: const EdgeInsets.all(10),
        decoration: BoxDecoration(
          color: palette.card,
          borderRadius: BorderRadius.circular(12),
          border: Border.all(color: palette.border),
        ),
        child: Row(
          children: [
            Container(
              width: 48,
              height: 48,
              decoration: BoxDecoration(
                color: _kTransportTeal.withValues(alpha: 0.1),
                borderRadius: BorderRadius.circular(10),
              ),
              clipBehavior: Clip.antiAlias,
              child: uploading
                  ? const Center(child: SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2)))
                  : fullUrl.isNotEmpty
                  ? Image.network(fullUrl, fit: BoxFit.cover, errorBuilder: (_, _, _) => const Icon(Icons.broken_image_outlined))
                  : const Icon(Icons.add_a_photo_outlined, color: _kTransportTeal),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(label, style: TextStyle(fontWeight: FontWeight.w700, fontSize: 13, color: palette.textPrimary)),
                  Text(
                    fullUrl.isNotEmpty ? 'Uploaded · Tap to replace (Camera / Gallery)' : 'Tap to upload (Camera or Gallery)',
                    style: TextStyle(fontSize: 11, color: palette.textSecondary),
                  ),
                ],
              ),
            ),
            Icon(Icons.chevron_right, color: palette.textSecondary),
          ],
        ),
      ),
    );
  }

  Widget _buildOnboardingForm(AbashyakaPalette palette) {
    return SingleChildScrollView(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            padding: const EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: _kTransportTeal,
              borderRadius: BorderRadius.circular(16),
            ),
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    _editMode
                        ? 'Edit & Resubmit your Driver and Vehicle details or photos for Admin verification.'
                        : 'Register as a Local Passenger or Goods Driver. Admin approval is required before your vehicle appears to customers.',
                    style: const TextStyle(color: Colors.white, fontSize: 13),
                  ),
                ),
                if (_editMode)
                  TextButton(
                    onPressed: () => setState(() => _editMode = false),
                    child: const Text('Cancel', style: TextStyle(color: Colors.white)),
                  ),
              ],
            ),
          ),
          const SizedBox(height: 16),
          Text('Photos (Camera or Gallery)', style: TextStyle(fontWeight: FontWeight.w800, color: palette.textPrimary)),
          const SizedBox(height: 8),
          _photoUploadTile('Driver Photo', 'driver', _driverPhotoUrl, palette),
          const SizedBox(height: 8),
          _photoUploadTile('Vehicle Front Photo', 'front', _frontPhotoUrl, palette),
          const SizedBox(height: 8),
          _photoUploadTile('Vehicle Side Photo', 'side', _sidePhotoUrl, palette),
          const SizedBox(height: 8),
          _photoUploadTile('Vehicle Interior Photo', 'interior', _interiorPhotoUrl, palette),
          const SizedBox(height: 16),
          TextField(controller: _nameCtrl, decoration: const InputDecoration(labelText: 'Driver Full Name *')),
          const SizedBox(height: 10),
          TextField(controller: _phoneCtrl, decoration: const InputDecoration(labelText: 'Phone (+91...) *')),
          const SizedBox(height: 10),
          TextField(controller: _dlCtrl, decoration: const InputDecoration(labelText: 'Driving Licence Number *')),
          const SizedBox(height: 10),
          TextField(controller: _dlCatCtrl, decoration: const InputDecoration(labelText: 'DL Category (e.g. LMV-TR, TRANS)')),
          const SizedBox(height: 10),
          DropdownButtonFormField<String>(
            initialValue: _selectedCatSlug,
            decoration: const InputDecoration(labelText: 'Vehicle Category *'),
            items: _categories
                .map((c) => DropdownMenuItem<String>(
                      value: c['slug'].toString(),
                      child: Text('${c['name']} (${c['segment']})'),
                    ))
                .toList(),
            onChanged: (v) {
              if (v != null) setState(() => _selectedCatSlug = v);
            },
          ),
          const SizedBox(height: 10),
          TextField(controller: _regCtrl, decoration: const InputDecoration(labelText: 'Vehicle Registration Number * (e.g. OD 04 AB 2841)')),
          const SizedBox(height: 10),
          TextField(controller: _modelCtrl, decoration: const InputDecoration(labelText: 'Make / Model (e.g. Bajaj RE / Tata Ace)')),
          const SizedBox(height: 10),
          TextField(controller: _rcCtrl, decoration: const InputDecoration(labelText: 'RC Number')),
          const SizedBox(height: 10),
          TextField(controller: _insCtrl, decoration: const InputDecoration(labelText: 'Insurance Policy Number')),
          const SizedBox(height: 10),
          TextField(controller: _permitCtrl, decoration: const InputDecoration(labelText: 'Commercial Permit Number')),
          const SizedBox(height: 10),
          TextField(controller: _localitiesCtrl, decoration: const InputDecoration(labelText: 'Service Localities (comma-separated)')),
          const SizedBox(height: 20),
          SizedBox(
            width: double.infinity,
            child: FilledButton(
              style: FilledButton.styleFrom(
                backgroundColor: _kTransportTeal,
                foregroundColor: Colors.white,
                minimumSize: const Size(0, 48),
                padding: const EdgeInsets.symmetric(vertical: 14),
              ),
              onPressed: _submitting ? null : _submitOnboarding,
              child: Text(_submitting ? 'Submitting...' : (_editMode ? 'Save & Resubmit for Approval' : 'Submit for Admin Approval')),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildWorkspace(AbashyakaPalette palette) {
    final driverStatus = (_driver?['verification_status'] ?? 'pending').toString();
    final v = _activeVehicle;
    final avail = (v?['availability_status'] ?? 'offline').toString();
    final isApproved =
        driverStatus == 'approved' && v?['verification_status'] == 'approved';

    return RefreshIndicator(
      onRefresh: _loadAll,
      child: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          if (!isApproved)
            Container(
              padding: const EdgeInsets.all(14),
              margin: const EdgeInsets.only(bottom: 14),
              decoration: BoxDecoration(
                color: Colors.amber.shade50,
                borderRadius: BorderRadius.circular(14),
                border: Border.all(color: Colors.amber.shade300),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    'Verification Status: Driver ($driverStatus) · Vehicle (${v?['verification_status'] ?? 'pending'}). Admin approval is required before going online.',
                    style: TextStyle(color: Colors.amber.shade900, fontWeight: FontWeight.w600, fontSize: 13),
                  ),
                  const SizedBox(height: 8),
                  OutlinedButton.icon(
                    onPressed: _enterEditMode,
                    icon: const Icon(Icons.edit_outlined, size: 16),
                    label: const Text('Edit & Resubmit Details / Photos'),
                  ),
                ],
              ),
            ),

          // Availability banner
          Container(
            padding: const EdgeInsets.all(16),
            decoration: BoxDecoration(
              color: avail == 'available'
                  ? _kTransportTeal
                  : palette.card,
              borderRadius: BorderRadius.circular(18),
              border: Border.all(color: palette.border),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  avail == 'available'
                      ? 'You are available'
                      : avail == 'busy'
                      ? 'Marked Busy (Phone / Occupied)'
                      : avail == 'ride_reserved'
                      ? 'Ride Reserved'
                      : 'You are Offline',
                  style: TextStyle(
                    fontSize: 16,
                    fontWeight: FontWeight.w800,
                    color: avail == 'available' ? Colors.white : palette.textPrimary,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  avail == 'available'
                      ? 'Nearby customers can discover your vehicle.'
                      : 'Switch Available to appear in nearby searches.',
                  style: TextStyle(
                    fontSize: 12,
                    color: avail == 'available' ? Colors.white70 : palette.textSecondary,
                  ),
                ),
                const SizedBox(height: 12),
                Wrap(
                  spacing: 8,
                  children: [
                    ChoiceChip(
                      label: const Text('Available'),
                      selected: avail == 'available',
                      onSelected: isApproved ? (_) => _pushAvailability('available') : null,
                    ),
                    ChoiceChip(
                      label: const Text('Mark Busy'),
                      selected: avail == 'busy',
                      onSelected: isApproved ? (_) => _pushAvailability('busy') : null,
                    ),
                    ChoiceChip(
                      label: const Text('Offline'),
                      selected: avail == 'offline',
                      onSelected: isApproved ? (_) => _pushAvailability('offline') : null,
                    ),
                  ],
                ),
              ],
            ),
          ),

          const SizedBox(height: 14),
          if (v != null)
            Card(
              color: palette.card,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(16),
                side: BorderSide(color: palette.border),
              ),
              child: ListTile(
                leading: const Icon(Icons.directions_car_filled_rounded, color: _kTransportTeal, size: 32),
                title: Text(
                  '${v['category_name']} · ${v['segment'] == 'goods' ? '${v['load_capacity_kg']} kg' : '${v['seat_capacity']} seats'}',
                  style: TextStyle(fontWeight: FontWeight.w800, color: palette.textPrimary),
                ),
                subtitle: Text(
                  '${v['registration_number']} · ${v['make_model'] ?? ''}',
                  style: TextStyle(color: palette.textSecondary),
                ),
                trailing: IconButton(
                  tooltip: 'Edit Vehicle & Photos',
                  icon: const Icon(Icons.edit_outlined),
                  onPressed: _enterEditMode,
                ),
              ),
            ),

          const SizedBox(height: 10),
          Row(
            children: [
              Expanded(
                child: _StatTile(label: "Today's rides", value: '$_todaysRides', palette: palette),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: _StatTile(label: 'Active requests', value: '$_pendingRequests', palette: palette),
              ),
            ],
          ),

          const SizedBox(height: 18),
          Text(
            'Ride & Cargo Requests',
            style: TextStyle(fontSize: 15, fontWeight: FontWeight.w800, color: palette.textPrimary),
          ),
          const SizedBox(height: 8),
          if (_bookings.isEmpty)
            Text('No transport requests yet.', style: TextStyle(color: palette.textSecondary))
          else
            for (final b in _bookings) _buildBookingCard(b, palette),
        ],
      ),
    );
  }

  Widget _buildBookingCard(Map<String, dynamic> b, AbashyakaPalette palette) {
    final status = (b['status'] ?? '').toString();
    final id = b['id'].toString();
    final quotedMinor = (b['quoted_fare_minor'] as num?)?.toInt() ?? 0;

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
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Text(
                  '${b['reference_code']} · ${b['segment'].toString().toUpperCase()}',
                  style: TextStyle(fontWeight: FontWeight.w800, fontSize: 12, color: palette.textSecondary),
                ),
                Chip(label: Text(status.toUpperCase())),
              ],
            ),
            const SizedBox(height: 6),
            Text('Pickup: ${b['pickup_address']}', style: TextStyle(fontWeight: FontWeight.w700, color: palette.textPrimary)),
            Text('Destination: ${b['destination_address']}', style: TextStyle(color: palette.textSecondary)),
            if (b['segment'] == 'goods')
              Text(
                'Load: ${b['goods_type']} · ${b['approx_weight_kg']} kg',
                style: TextStyle(fontSize: 12, color: palette.textSecondary),
              )
            else
              Text(
                'Passengers: ${b['passenger_count']}',
                style: TextStyle(fontSize: 12, color: palette.textSecondary),
              ),
            if (quotedMinor > 0)
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Text(
                  'Quoted Fare: ₹${(quotedMinor / 100).toStringAsFixed(0)}',
                  style: const TextStyle(fontWeight: FontWeight.w800, color: _kTransportTeal),
                ),
              ),
            const SizedBox(height: 10),
            Wrap(
              spacing: 8,
              children: [
                if (status == 'requested') ...[
                  FilledButton(
                    style: FilledButton.styleFrom(
                      backgroundColor: _kTransportTeal,
                      foregroundColor: Colors.white,
                      minimumSize: const Size(0, 44),
                    ),
                    onPressed: () => _quoteBooking(id),
                    child: const Text('Send Fare Quote'),
                  ),
                  OutlinedButton(
                    onPressed: () async {
                      await apiClient.post('/transport/driver/bookings/$id/decline');
                      await _loadAll();
                    },
                    child: const Text('Decline'),
                  ),
                ],
                if (status == 'confirmed')
                  OutlinedButton(
                    onPressed: () async {
                      await apiClient.post('/transport/driver/bookings/$id/arrive');
                      await _loadAll();
                    },
                    child: const Text('Mark Arrived'),
                  ),
                if (status == 'confirmed' || status == 'arrived')
                  FilledButton(
                    style: FilledButton.styleFrom(
                      backgroundColor: _kTransportTeal,
                      foregroundColor: Colors.white,
                      minimumSize: const Size(0, 44),
                    ),
                    onPressed: () => _startWithOtp(id),
                    child: const Text('Start Trip (OTP)'),
                  ),
                if (status == 'in_progress')
                  FilledButton(
                    style: FilledButton.styleFrom(
                      backgroundColor: Colors.green.shade700,
                      foregroundColor: Colors.white,
                      minimumSize: const Size(0, 44),
                    ),
                    onPressed: () async {
                      await apiClient.post('/transport/driver/bookings/$id/complete');
                      await _loadAll();
                    },
                    child: const Text('Complete Trip'),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _StatTile extends StatelessWidget {
  const _StatTile({required this.label, required this.value, required this.palette});
  final String label;
  final String value;
  final AbashyakaPalette palette;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: palette.card,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: palette.border),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label, style: TextStyle(fontSize: 12, color: palette.textSecondary)),
          const SizedBox(height: 4),
          Text(value, style: TextStyle(fontSize: 22, fontWeight: FontWeight.w900, color: palette.textPrimary)),
        ],
      ),
    );
  }
}
