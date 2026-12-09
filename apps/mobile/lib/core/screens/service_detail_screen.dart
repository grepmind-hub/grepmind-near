import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/service_strings.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/screens/booking_scheduler_screen.dart';
import 'package:grepmind_mobile/core/screens/service_pro_screen.dart';
import 'package:grepmind_mobile/core/screens/service_request_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/premium_card.dart';
import 'package:grepmind_mobile/core/widgets/premium_network_image.dart';

/// Phase 8B service details (Task 7 item 7).
///
/// Shows one catalog service with pricing model, duration, exclusions and
/// context CTAs: Request Service (quotation/urgent) or Book Appointment.
class ServiceDetailScreen extends ConsumerStatefulWidget {
  final Business business;
  final Service? service;
  final String? serviceId;

  const ServiceDetailScreen({
    super.key,
    required this.business,
    this.service,
    this.serviceId,
  });

  @override
  ConsumerState<ServiceDetailScreen> createState() =>
      _ServiceDetailScreenState();
}

class _ServiceDetailScreenState extends ConsumerState<ServiceDetailScreen> {
  Service? _service;
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _service = widget.service;
    WidgetsBinding.instance.addPostFrameCallback((_) => _load());
  }

  Future<void> _load() async {
    // Widget-provided service with pricing and description is enough to render.
    if (_service != null &&
        (_service!.pricingModel != null ||
            (_service!.description?.isNotEmpty ?? false))) {
      setState(() => _loading = false);
      return;
    }
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final state = ref.read(businessDetailProvider.notifier);
      await state.load(widget.business.id);
      final detailState = ref.read(businessDetailProvider);
      if (detailState.error != null) {
        // Keep widget-provided service even if catalog refresh fails.
        if (_service != null) {
          if (!mounted) return;
          setState(() {
            _loading = false;
            _error = null;
          });
          return;
        }
        throw Exception(detailState.error);
      }
      final services = detailState.services;
      Service? found;
      if (widget.serviceId != null) {
        found = services.where((s) => s.id == widget.serviceId).firstOrNull;
      } else if (_service != null) {
        found = services.where((s) => s.id == _service!.id).firstOrNull;
      } else if (services.length == 1) {
        found = services.first;
      }
      if (!mounted) return;
      setState(() {
        _service = found ?? _service;
        _loading = false;
        if (found == null && services.isEmpty && _service == null) {
          _error = 'unavailable';
        }
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        if (_service == null) {
          _error = 'load_failed';
        }
      });
    }
  }

  void _requestService() {
    Navigator.push(
      context,
      MaterialPageRoute(
        builder: (_) => ServiceRequestScreen(
          businessId: widget.business.id,
          businessName: widget.business.name,
          initialServiceId: _service?.id ?? widget.serviceId,
          initialServiceName: _service?.name,
          prefillDescription: _service?.description,
        ),
      ),
    );
  }

  void _bookAppointment() {
    Navigator.push(
      context,
      MaterialPageRoute(
        builder: (_) => BookingSchedulerScreen(
          business: widget.business,
          selectedService: _service,
        ),
      ),
    );
  }

  void _openProfessional() {
    if (widget.business.shouldOpenServiceProfile) {
      Navigator.push(
        context,
        MaterialPageRoute(
          builder: (_) => ServiceProScreen(business: widget.business),
        ),
      );
    }
  }

  String _t(String key) => ServiceStrings.t(resolveServiceLocale(ref), key);

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    final service = _service;
    final biz = widget.business;

    return Scaffold(
      backgroundColor: AppTheme.background,
      appBar: AppBar(
        title: Text(_t('service_details')),
        backgroundColor: AppTheme.actionGreen,
        foregroundColor: Colors.white,
      ),
      body: _loading
          ? const Center(
              child: CircularProgressIndicator(color: AppTheme.emerald),
            )
          : SingleChildScrollView(
              padding: const EdgeInsets.all(kScreenPadding),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  PremiumCard(
                    padding: const EdgeInsets.all(18),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        if ((service?.imageUrl?.isNotEmpty ?? false) ||
                            (biz.coverPhotoUrl?.isNotEmpty ?? false)) ...[
                          ClipRRect(
                            borderRadius: BorderRadius.circular(14),
                            child: SizedBox(
                              height: 170,
                              width: double.infinity,
                              child: PremiumNetworkImage(
                                imageUrl:
                                    (service?.imageUrl?.isNotEmpty ?? false)
                                    ? service!.imageUrl!
                                    : biz.coverPhotoUrl!,
                              ),
                            ),
                          ),
                          const SizedBox(height: 14),
                        ],
                        Text(
                          service?.name ?? biz.name,
                          style: const TextStyle(
                            fontSize: 20,
                            fontWeight: FontWeight.w800,
                            color: AppTheme.mainText,
                          ),
                        ),
                        const SizedBox(height: 6),
                        Text(
                          biz.name,
                          style: const TextStyle(
                            fontSize: 14,
                            color: AppTheme.secondaryText,
                          ),
                        ),
                        if (biz.locality != null &&
                            biz.locality!.isNotEmpty) ...[
                          const SizedBox(height: 4),
                          Text(
                            '${biz.locality}${biz.city != null ? ', ${biz.city}' : ''}',
                            style: const TextStyle(
                              fontSize: 12,
                              color: AppTheme.hintText,
                            ),
                          ),
                        ],
                        const SizedBox(height: 14),
                        Wrap(
                          spacing: 8,
                          runSpacing: 8,
                          children: [
                            _InfoChip(
                              icon: Icons.currency_rupee_rounded,
                              label: service?.pricingModel != null
                                  ? _localizedPricingLabel(
                                      service!.pricingModel!,
                                    )
                                  : _t('price_on_request'),
                              value: service?.priceText ?? '—',
                            ),
                            if (service?.durationMins != null)
                              _InfoChip(
                                icon: Icons.schedule_rounded,
                                label: _t('duration'),
                                value: '${service!.durationMins} min',
                              ),
                            if (service?.serviceMode != null)
                              _InfoChip(
                                icon: Icons.home_outlined,
                                label: _t('mode'),
                                value: _modeLabel(service!.serviceMode!),
                              ),
                            if (service?.urgentAvailable == true)
                              _InfoChip(
                                icon: Icons.flash_on_rounded,
                                label: _t('urgent'),
                                value: _t('available'),
                              ),
                          ],
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(height: 14),
                  if (_error != null)
                    PremiumCard(
                      child: Column(
                        children: [
                          Text(
                            _error == 'unavailable'
                                ? _t('service_unavailable')
                                : _error == 'load_failed'
                                ? _t('service_load_failed')
                                : _error!,
                            style: const TextStyle(
                              color: AppTheme.secondaryText,
                            ),
                          ),
                          TextButton(
                            onPressed: _load,
                            child: Text(_t('retry')),
                          ),
                        ],
                      ),
                    )
                  else ...[
                    PremiumCard(
                      padding: const EdgeInsets.all(18),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            _t('about_service'),
                            style: const TextStyle(
                              fontSize: 16,
                              fontWeight: FontWeight.w800,
                              color: AppTheme.mainText,
                            ),
                          ),
                          const SizedBox(height: 8),
                          Text(
                            (service?.description?.isNotEmpty ?? false)
                                ? service!.description!
                                : _t('contact_scope'),
                            style: const TextStyle(
                              fontSize: 14,
                              height: 1.45,
                              color: AppTheme.secondaryText,
                            ),
                          ),
                          if (service?.exclusions?.isNotEmpty == true) ...[
                            const SizedBox(height: 14),
                            Text(
                              _t('not_included'),
                              style: const TextStyle(
                                fontSize: 14,
                                fontWeight: FontWeight.w700,
                                color: AppTheme.mainText,
                              ),
                            ),
                            const SizedBox(height: 6),
                            Text(
                              service!.exclusions!,
                              style: const TextStyle(
                                fontSize: 13,
                                color: AppTheme.secondaryText,
                              ),
                            ),
                          ],
                          if (service?.isQuotationBased == true) ...[
                            const SizedBox(height: 14),
                            Container(
                              width: double.infinity,
                              padding: const EdgeInsets.all(12),
                              decoration: BoxDecoration(
                                color: palette.successSurface,
                                borderRadius: BorderRadius.circular(12),
                              ),
                              child: Text(
                                _t('quotation_based_note'),
                                style: const TextStyle(
                                  fontSize: 12.5,
                                  color: AppTheme.mainText,
                                ),
                              ),
                            ),
                          ],
                        ],
                      ),
                    ),
                    const SizedBox(height: 14),
                    PremiumCard(
                      padding: const EdgeInsets.all(14),
                      child: Material(
                        color: Colors.transparent,
                        child: ListTile(
                          contentPadding: EdgeInsets.zero,
                          leading: CircleAvatar(
                            backgroundColor: palette.canvas,
                            child: Icon(
                              biz.shouldOpenServiceProfile
                                  ? Icons.handyman_outlined
                                  : Icons.storefront_outlined,
                              color: AppTheme.emerald,
                            ),
                          ),
                          title: Text(
                            biz.name,
                            style: const TextStyle(
                              fontWeight: FontWeight.w700,
                              color: AppTheme.mainText,
                            ),
                          ),
                          subtitle: Text(
                            _t('view_profile'),
                            style: const TextStyle(
                              fontSize: 12,
                              color: AppTheme.secondaryText,
                            ),
                          ),
                          trailing: const Icon(Icons.chevron_right_rounded),
                          onTap: _openProfessional,
                        ),
                      ),
                    ),
                  ],
                  const SizedBox(height: 80),
                ],
              ),
            ),
      bottomNavigationBar: SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
          child: Row(
            children: [
              Expanded(
                child: OutlinedButton.icon(
                  onPressed: _loading || _error != null
                      ? null
                      : _bookAppointment,
                  icon: const Icon(Icons.calendar_month_rounded, size: 18),
                  label: Text(_t('book')),
                  style: OutlinedButton.styleFrom(
                    foregroundColor: AppTheme.emerald,
                    side: const BorderSide(color: AppTheme.emerald),
                    minimumSize: const Size(0, 48),
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(14),
                    ),
                  ),
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                flex: 2,
                child: ElevatedButton.icon(
                  onPressed: _loading || _error != null
                      ? null
                      : _requestService,
                  icon: const Icon(Icons.build_outlined, size: 18),
                  label: Text(
                    service?.isQuotationBased == true
                        ? _t('get_quotation')
                        : _t('request_service'),
                  ),
                  style: ElevatedButton.styleFrom(
                    backgroundColor: AppTheme.emerald,
                    foregroundColor: Colors.white,
                    minimumSize: const Size(0, 48),
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(14),
                    ),
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  String _modeLabel(String mode) {
    return switch (mode) {
      'doorstep' => _t('mode_doorstep'),
      'workshop' => _t('mode_workshop'),
      'business_location' => _t('mode_business_location'),
      'urgent' => _t('mode_urgent'),
      _ => mode,
    };
  }

  String _localizedPricingLabel(String model) {
    return switch (model) {
      'visit_charge' => _t('pricing_visit_charge'),
      'hourly' => _t('pricing_hourly'),
      'unit' => _t('pricing_unit'),
      'quotation' => _t('pricing_quotation'),
      'appointment' => _t('pricing_appointment'),
      'fixed' => _t('pricing_fixed'),
      _ => _t('price_on_request'),
    };
  }
}

class _InfoChip extends StatelessWidget {
  const _InfoChip({
    required this.icon,
    required this.label,
    required this.value,
  });

  final IconData icon;
  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: const Color(0xFFF8FAFC),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: const Color(0xFFE2E8F0)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 16, color: AppTheme.emerald),
          const SizedBox(width: 6),
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                label,
                style: const TextStyle(fontSize: 10, color: AppTheme.hintText),
              ),
              Text(
                value,
                style: const TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w700,
                  color: AppTheme.mainText,
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
