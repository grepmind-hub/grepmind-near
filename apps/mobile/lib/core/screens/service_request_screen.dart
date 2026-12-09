import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';
import 'package:grepmind_mobile/core/l10n/service_strings.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/models/customer_address.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/screens/customer_addresses_screen.dart';
import 'package:grepmind_mobile/core/screens/service_request_status_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/premium_card.dart';
import 'package:grepmind_mobile/core/widgets/screen_illustration_card.dart';

/// Service request submission with address, problem photos, and pre-submit review.
class ServiceRequestScreen extends ConsumerStatefulWidget {
  final String businessId;
  final String businessName;
  final String? initialServiceId;
  final String? initialServiceName;
  final String? prefillDescription;

  const ServiceRequestScreen({
    super.key,
    required this.businessId,
    required this.businessName,
    this.initialServiceId,
    this.initialServiceName,
    this.prefillDescription,
  });

  @override
  ConsumerState<ServiceRequestScreen> createState() =>
      _ServiceRequestScreenState();
}

class _ServiceRequestScreenState extends ConsumerState<ServiceRequestScreen> {
  final _descController = TextEditingController();
  final _freeAddressController = TextEditingController();
  final _picker = ImagePicker();

  String? _selectedServiceId;
  DateTime? _requestedFor;
  CustomerAddress? _address;
  final List<_ProblemPhoto> _photos = [];
  bool _isLoading = false;
  bool _uploadingPhoto = false;
  bool _showReview = false;

  @override
  void initState() {
    super.initState();
    _selectedServiceId = widget.initialServiceId;
    if (widget.prefillDescription != null &&
        widget.prefillDescription!.trim().isNotEmpty) {
      _descController.text = widget.prefillDescription!.trim();
    }
    WidgetsBinding.instance.addPostFrameCallback((_) {
      ref.read(businessDetailProvider.notifier).load(widget.businessId);
    });
  }

  @override
  void dispose() {
    _descController.dispose();
    _freeAddressController.dispose();
    super.dispose();
  }

  Future<void> _chooseAddress() async {
    final selected = await Navigator.push<CustomerAddress>(
      context,
      MaterialPageRoute(
        builder: (_) => const CustomerAddressesScreen(selectAddress: true),
      ),
    );
    if (selected != null && mounted) {
      setState(() => _address = selected);
    }
  }

  Future<void> _addPhoto() async {
    if (_photos.length >= 6 || _uploadingPhoto) return;
    try {
      final picked = await _picker.pickImage(
        source: ImageSource.gallery,
        maxWidth: 1600,
        imageQuality: 80,
      );
      if (picked == null) return;
      setState(() => _uploadingPhoto = true);
      final bytes = await picked.readAsBytes();
      final upload = await apiClient.uploadMedia(
        bytes: bytes,
        filename: picked.name,
        purpose: 'service_request',
      );
      final url = (upload['url'] ?? upload['public_url']) as String?;
      if (url == null || url.isEmpty) {
        throw const FormatException('Upload response missing URL');
      }
      if (!mounted) return;
      setState(() {
        _photos.add(_ProblemPhoto(url: url, localPath: picked.path));
      });
    } catch (_) {
      if (mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text(_t('photo_upload_failed'))));
      }
    } finally {
      if (mounted) setState(() => _uploadingPhoto = false);
    }
  }

  void _removePhoto(int index) {
    setState(() => _photos.removeAt(index));
  }

  Map<String, dynamic>? _buildServiceAddress() {
    if (_address != null) {
      return {
        'label': _address!.label,
        'recipient_name': _address!.recipientName,
        'address_line1': _address!.addressLine1,
        'locality': _address!.locality,
        'city': _address!.city,
        'postal_code': _address!.postalCode,
        'address_id': _address!.id,
      };
    }
    final freeText = _freeAddressController.text.trim();
    if (freeText.isNotEmpty) {
      return {'address_line1': freeText};
    }
    return null;
  }

  String get _addressSummary {
    if (_address != null) {
      final a = _address!;
      return '${a.label} · ${a.addressLine1}, ${a.locality}';
    }
    final freeText = _freeAddressController.text.trim();
    if (freeText.isNotEmpty) return freeText;
    return _t('address_not_set');
  }

  void _onContinue() {
    if (_descController.text.trim().isEmpty) {
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text(_t('need_description'))));
      return;
    }
    setState(() => _showReview = true);
  }

  Future<void> _submit() async {
    setState(() => _isLoading = true);
    try {
      final serviceAddress = _buildServiceAddress();
      final res = await apiClient.post(
        '/businesses/${widget.businessId}/requests',
        data: {
          'service_id': _selectedServiceId,
          'description': _descController.text.trim(),
          'requested_for': _requestedFor?.toIso8601String(),
          if (_photos.isNotEmpty)
            'problem_media_urls': _photos.map((p) => p.url).toList(),
          'service_address': ?serviceAddress,
        },
      );
      final data = res.data as Map<String, dynamic>;
      final reqId = (data['data'] as Map<String, dynamic>?)?['id'] as String?;
      if (reqId == null || reqId.isEmpty) {
        throw const FormatException('Request response did not include an ID.');
      }

      if (mounted) {
        final businessDetailState = ref.read(businessDetailProvider);
        final biz = businessDetailState.detail;
        final selectedSvc = businessDetailState.services
            .where((s) => s.id == _selectedServiceId)
            .firstOrNull;
        Navigator.pushReplacement(
          context,
          MaterialPageRoute(
            builder: (_) => ServiceRequestStatusScreen(
              business: biz,
              requestId: reqId,
              businessName: widget.businessName,
              serviceName:
                  selectedSvc?.name ??
                  widget.initialServiceName ??
                  _descController.text.trim(),
              appointmentTime: _requestedFor,
              initialStatus: 'requested',
            ),
          ),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text(_t('submit_failed'))));
      }
    } finally {
      if (mounted) setState(() => _isLoading = false);
    }
  }

  String _t(String key) => ServiceStrings.t(resolveServiceLocale(ref), key);

  @override
  Widget build(BuildContext context) {
    final businessDetailState = ref.watch(businessDetailProvider);
    final services = businessDetailState.services;

    return Scaffold(
      backgroundColor: AppTheme.background,
      appBar: AppBar(
        title: Text(
          _showReview
              ? _t('request_title_review')
              : '${_t('request_title_from')} ${widget.businessName}',
        ),
        backgroundColor: AppTheme.actionGreen,
        foregroundColor: Colors.white,
        leading: IconButton(
          icon: const Icon(Icons.arrow_back_rounded),
          onPressed: () {
            if (_showReview) {
              setState(() => _showReview = false);
            } else {
              Navigator.maybePop(context);
            }
          },
        ),
      ),
      body: SingleChildScrollView(
        padding: const EdgeInsets.all(kScreenPadding),
        child: _showReview ? _buildReview(services) : _buildForm(services),
      ),
      bottomNavigationBar: SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
          child: SizedBox(
            width: double.infinity,
            height: 52,
            child: ElevatedButton(
              style: ElevatedButton.styleFrom(
                backgroundColor: AppTheme.emerald,
                foregroundColor: Colors.white,
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(16),
                ),
              ),
              onPressed: _isLoading
                  ? null
                  : (_showReview ? _submit : _onContinue),
              child: _isLoading
                  ? const SizedBox(
                      width: 20,
                      height: 20,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : Text(
                      _showReview
                          ? _t('submit_request')
                          : _t('review_request_cta'),
                      key: const Key('service_request_cta'),
                    ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildForm(List<Service> services) {
    return PremiumCard(
      padding: const EdgeInsets.all(22),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ScreenIllustrationCard(
            illustration: ScreenIllustration.booking,
            title: _t('tell_us'),
            subtitle: _t('tell_us_sub'),
            icon: Icons.handyman_outlined,
            compact: true,
          ),
          const SizedBox(height: 18),
          Text(
            _t('need_help'),
            style: const TextStyle(
              fontSize: 18,
              fontWeight: FontWeight.w700,
              color: AppTheme.mainText,
            ),
          ),
          const SizedBox(height: 16),
          if (services.isNotEmpty)
            DropdownButtonFormField<String>(
              hint: Text(_t('select_service')),
              initialValue: _selectedServiceId,
              items: services
                  .map(
                    (s) => DropdownMenuItem(value: s.id, child: Text(s.name)),
                  )
                  .toList(),
              onChanged: (v) => setState(() => _selectedServiceId = v),
              decoration: InputDecoration(
                labelText: _t('service_type'),
                border: const OutlineInputBorder(),
              ),
            )
          else
            TextField(
              decoration: InputDecoration(
                labelText: widget.initialServiceName != null
                    ? '${_t('label_service')}: ${widget.initialServiceName}'
                    : _t('service_fallback'),
                border: const OutlineInputBorder(),
              ),
              readOnly: true,
            ),
          const SizedBox(height: 16),
          TextField(
            controller: _descController,
            key: const Key('service_request_description'),
            maxLines: 4,
            decoration: InputDecoration(
              labelText: _t('describe_problem'),
              hintText: _t('describe_hint'),
              border: const OutlineInputBorder(),
              alignLabelWithHint: true,
            ),
          ),
          const SizedBox(height: 16),
          // Address
          Material(
            color: Colors.transparent,
            child: ListTile(
              key: const Key('service_request_address'),
              leading: const Icon(
                Icons.location_on_outlined,
                color: AppTheme.emerald,
              ),
              title: Text(_t('service_address')),
              subtitle: Text(
                _addressSummary,
                style: const TextStyle(color: AppTheme.secondaryText),
              ),
              trailing: const Icon(Icons.chevron_right),
              onTap: _chooseAddress,
            ),
          ),
          TextField(
            controller: _freeAddressController,
            enabled: _address == null,
            decoration: InputDecoration(
              labelText: _t('address_optional'),
              hintText: _t('address_hint'),
              border: const OutlineInputBorder(),
            ),
          ),
          const SizedBox(height: 16),
          // Photos
          Row(
            children: [
              Text(
                _t('problem_photos'),
                style: const TextStyle(
                  fontSize: 14,
                  fontWeight: FontWeight.w700,
                  color: AppTheme.mainText,
                ),
              ),
              const Spacer(),
              Text(
                '${_photos.length}/6',
                style: const TextStyle(fontSize: 12, color: AppTheme.hintText),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (var i = 0; i < _photos.length; i++)
                Stack(
                  children: [
                    ClipRRect(
                      borderRadius: BorderRadius.circular(10),
                      child: Image.file(
                        File(_photos[i].localPath),
                        width: 72,
                        height: 72,
                        fit: BoxFit.cover,
                      ),
                    ),
                    Positioned(
                      top: 2,
                      right: 2,
                      child: GestureDetector(
                        onTap: () => _removePhoto(i),
                        child: Container(
                          padding: const EdgeInsets.all(2),
                          decoration: const BoxDecoration(
                            color: Colors.black54,
                            shape: BoxShape.circle,
                          ),
                          child: const Icon(
                            Icons.close,
                            size: 14,
                            color: Colors.white,
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
              InkWell(
                key: const Key('service_request_add_photo'),
                onTap: _addPhoto,
                borderRadius: BorderRadius.circular(10),
                child: Container(
                  width: 72,
                  height: 72,
                  decoration: BoxDecoration(
                    color: const Color(0xFFF8FAFC),
                    borderRadius: BorderRadius.circular(10),
                    border: Border.all(color: const Color(0xFFE2E8F0)),
                  ),
                  child: _uploadingPhoto
                      ? const Padding(
                          padding: EdgeInsets.all(20),
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(
                          Icons.add_a_photo_outlined,
                          color: AppTheme.emerald,
                        ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 16),
          Material(
            color: Colors.transparent,
            child: ListTile(
              leading: const Icon(
                Icons.calendar_today_outlined,
                color: AppTheme.emerald,
              ),
              title: Text(_t('preferred_date')),
              subtitle: Text(
                _requestedFor == null
                    ? _t('select_when')
                    : _requestedFor.toString().split(' ').first,
                style: const TextStyle(color: AppTheme.secondaryText),
              ),
              trailing: const Icon(Icons.chevron_right),
              onTap: () async {
                final picked = await showDatePicker(
                  context: context,
                  initialDate: DateTime.now(),
                  firstDate: DateTime.now(),
                  lastDate: DateTime.now().add(const Duration(days: 30)),
                );
                if (picked != null) setState(() => _requestedFor = picked);
              },
            ),
          ),
          const SizedBox(height: 8),
          Text(
            _t('direct_pay_note'),
            style: const TextStyle(fontSize: 12, color: AppTheme.hintText),
          ),
        ],
      ),
    );
  }

  Widget _buildReview(List<Service> services) {
    final selectedSvc = services
        .where((s) => s.id == _selectedServiceId)
        .firstOrNull;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          _t('review_title'),
          style: const TextStyle(
            fontSize: 20,
            fontWeight: FontWeight.w800,
            color: AppTheme.mainText,
          ),
        ),
        const SizedBox(height: 6),
        Text(
          _t('review_sub'),
          style: const TextStyle(fontSize: 13, color: AppTheme.secondaryText),
        ),
        const SizedBox(height: 16),
        PremiumCard(
          padding: const EdgeInsets.all(18),
          child: Column(
            children: [
              _ReviewRow(
                label: _t('label_business'),
                value: widget.businessName,
                icon: Icons.storefront_outlined,
              ),
              _ReviewRow(
                label: _t('label_service'),
                value:
                    selectedSvc?.name ??
                    widget.initialServiceName ??
                    _t('custom_request'),
                icon: Icons.handyman_outlined,
              ),
              if (selectedSvc != null)
                _ReviewRow(
                  label: _t('label_price'),
                  value:
                      '${selectedSvc.priceText} · ${selectedSvc.pricingModelLabel}',
                  icon: Icons.currency_rupee_rounded,
                ),
              _ReviewRow(
                label: _t('label_address'),
                value: _addressSummary,
                icon: Icons.location_on_outlined,
              ),
              if (_requestedFor != null)
                _ReviewRow(
                  label: _t('preferred_date'),
                  value: _requestedFor.toString().split(' ').first,
                  icon: Icons.calendar_today_outlined,
                ),
              _ReviewRow(
                label: _t('label_photos'),
                value: _photos.isEmpty
                    ? _t('none')
                    : '${_photos.length} ${_t('photos_attached')}',
                icon: Icons.photo_camera_outlined,
              ),
            ],
          ),
        ),
        const SizedBox(height: 14),
        PremiumCard(
          padding: const EdgeInsets.all(18),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                _t('problem_description'),
                style: const TextStyle(
                  fontSize: 14,
                  fontWeight: FontWeight.w700,
                  color: AppTheme.mainText,
                ),
              ),
              const SizedBox(height: 8),
              Text(
                _descController.text.trim(),
                style: const TextStyle(
                  fontSize: 14,
                  height: 1.4,
                  color: AppTheme.secondaryText,
                ),
              ),
            ],
          ),
        ),
        if (_photos.isNotEmpty) ...[
          const SizedBox(height: 14),
          PremiumCard(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  _t('photos'),
                  style: const TextStyle(
                    fontSize: 14,
                    fontWeight: FontWeight.w700,
                    color: AppTheme.mainText,
                  ),
                ),
                const SizedBox(height: 10),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: _photos
                      .map(
                        (p) => ClipRRect(
                          borderRadius: BorderRadius.circular(8),
                          child: Image.file(
                            File(p.localPath),
                            width: 64,
                            height: 64,
                            fit: BoxFit.cover,
                          ),
                        ),
                      )
                      .toList(),
                ),
              ],
            ),
          ),
        ],
        const SizedBox(height: 14),
        Container(
          width: double.infinity,
          padding: const EdgeInsets.all(14),
          decoration: BoxDecoration(
            color: context.abashyaka.successSurface,
            borderRadius: BorderRadius.circular(14),
          ),
          child: Text(
            _t('payment_note'),
            style: const TextStyle(fontSize: 12.5, color: AppTheme.mainText),
          ),
        ),
      ],
    );
  }
}

class _ProblemPhoto {
  const _ProblemPhoto({required this.url, required this.localPath});

  final String url;
  final String localPath;
}

class _ReviewRow extends StatelessWidget {
  const _ReviewRow({
    required this.label,
    required this.value,
    required this.icon,
  });

  final String label;
  final String value;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, size: 18, color: AppTheme.emerald),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  label,
                  style: const TextStyle(
                    fontSize: 11,
                    color: AppTheme.hintText,
                  ),
                ),
                Text(
                  value,
                  style: const TextStyle(
                    fontSize: 14,
                    fontWeight: FontWeight.w600,
                    color: AppTheme.mainText,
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
