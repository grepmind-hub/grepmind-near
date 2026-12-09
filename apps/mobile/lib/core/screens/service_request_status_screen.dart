import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';
import 'package:url_launcher/url_launcher.dart';
import 'package:grepmind_mobile/core/l10n/service_strings.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/widgets/abashyaka_premium_header.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_painter.dart';
import 'package:grepmind_mobile/core/widgets/metallic_button.dart';
import 'package:grepmind_mobile/core/widgets/premium_card.dart';

/// Screen 18: Service Request Status Tracker
/// Phase 8B.7 adds quotation review, customer reschedule, completion
/// confirmation, reviews and dispute/support submission.
class ServiceRequestStatusScreen extends ConsumerStatefulWidget {
  final ServiceRequest? request;
  final Business? business;
  final String? requestId;
  final String? businessName;
  final String? serviceName;
  final DateTime? appointmentTime;
  final String? initialStatus;

  const ServiceRequestStatusScreen({
    super.key,
    this.request,
    this.business,
    this.requestId,
    this.businessName,
    this.serviceName,
    this.appointmentTime,
    this.initialStatus,
  });

  @override
  ConsumerState<ServiceRequestStatusScreen> createState() =>
      _ServiceRequestStatusScreenState();
}

class _ServiceRequestStatusScreenState
    extends ConsumerState<ServiceRequestStatusScreen> {
  late String _currentStatus;
  late final String _bookingId;
  DateTime? _scheduledTime;
  bool _isConfirmingReschedule = false;
  bool _isActing = false;

  // Phase 8B.7 detail fields (populated by live fetch when available).
  String? _referenceCode;
  String? _businessId;
  String? _slotId;
  String? _rescheduleInitiatedBy;
  List<Map<String, dynamic>> _quotations = const [];
  bool _quotationsLoaded = false;

  Timer? _statusPollTimer;

  static const _terminalStatuses = {
    'completed',
    'cancelled',
    'declined',
    'rejected',
    'no_show',
  };

  static const _quotationFlowStatuses = {
    'inspection_completed',
    'quotation_submitted',
    'quotation_approved',
    'quotation_rejected',
    'in_progress',
    'completed',
    'disputed',
  };

  static const _cancelableStatuses = {
    'requested',
    'accepted',
    'rescheduled',
    'scheduled',
    'professional_travelling',
    'arrived',
    'inspection_completed',
    'quotation_submitted',
    'quotation_approved',
    'quotation_rejected',
  };

  static const _reschedulableStatuses = {'requested', 'accepted', 'scheduled'};

  @override
  void initState() {
    super.initState();
    _currentStatus =
        widget.initialStatus ?? widget.request?.status ?? 'requested';
    final requestID = widget.requestId ?? widget.request?.id;
    _bookingId = requestID ?? 'Unavailable';
    _scheduledTime = widget.appointmentTime ?? widget.request?.requestedFor;
    _slotId = widget.request?.slotId;
    _businessId = widget.business?.id ?? widget.request?.businessId;

    _fetchLiveStatus();
    _fetchQuotationsIfRelevant(_currentStatus);
    _startLiveTracking();
  }

  void _startLiveTracking() {
    _statusPollTimer?.cancel();
    _statusPollTimer = Timer.periodic(const Duration(seconds: 4), (_) {
      if (!mounted) return;
      _fetchLiveStatus();
    });
  }

  @override
  void dispose() {
    _statusPollTimer?.cancel();
    super.dispose();
  }

  String get _requestId => widget.requestId ?? widget.request?.id ?? '';

  Future<void> _fetchLiveStatus() async {
    if (_requestId.isEmpty) return;
    try {
      final res = await apiClient.get('/requests/$_requestId');
      final data = res.data as Map<String, dynamic>;
      final reqData = data['data'] as Map<String, dynamic>?;
      if (reqData != null && reqData['status'] != null) {
        if (mounted) {
          final newStatus = reqData['status'] as String;
          final rawRequestedFor = reqData['requested_for'] as String?;
          final parsedRequestedFor = rawRequestedFor == null
              ? null
              : DateTime.tryParse(rawRequestedFor)?.toLocal();
          final initiator =
              reqData['reschedule_initiated_by'] as String? ??
              _rescheduleInitiatedBy;
          final statusChanged = _currentStatus != newStatus;
          if (statusChanged ||
              (parsedRequestedFor != null &&
                  parsedRequestedFor != _scheduledTime)) {
            setState(() {
              _currentStatus = newStatus;
              if (parsedRequestedFor != null) {
                _scheduledTime = parsedRequestedFor;
              }
              _rescheduleInitiatedBy = initiator;
              _referenceCode =
                  (reqData['reference_code'] as String?)?.isNotEmpty == true
                  ? reqData['reference_code'] as String
                  : _referenceCode;
              _businessId = (reqData['business_id'] as String?) ?? _businessId;
              _slotId = reqData['slot_id'] as String? ?? _slotId;
            });
            if (statusChanged) {
              _fetchQuotationsIfRelevant(newStatus);
            }
          }
          if (_terminalStatuses.contains(newStatus)) {
            _statusPollTimer?.cancel();
          }
        }
      }
    } catch (_) {}
  }

  Future<void> _fetchQuotationsIfRelevant(String status) async {
    if (_requestId.isEmpty) return;
    if (!_quotationFlowStatuses.contains(status)) return;
    try {
      final res = await apiClient.get('/requests/$_requestId/quotations');
      final raw = (res.data as Map<String, dynamic>)['data'];
      if (!mounted) return;
      if (raw is List) {
        setState(() {
          _quotations = raw.cast<Map<String, dynamic>>();
          _quotationsLoaded = true;
        });
      } else if (!_quotationsLoaded) {
        setState(() => _quotationsLoaded = true);
      }
    } catch (_) {
      if (mounted && !_quotationsLoaded) {
        setState(() => _quotationsLoaded = true);
      }
    }
  }

  Map<String, dynamic>? get _latestQuotation =>
      _quotations.isNotEmpty ? _quotations.first : null;

  static String _minorToRupees(int minor) {
    final rupees = minor ~/ 100;
    final paise = minor % 100;
    if (paise == 0) return '₹$rupees';
    return '₹$rupees.${paise.toString().padLeft(2, '0')}';
  }

  Future<void> _confirmProposedTime() async {
    final requestId = widget.requestId ?? widget.request?.id;
    if (requestId == null || requestId.isEmpty || _isConfirmingReschedule) {
      return;
    }
    setState(() => _isConfirmingReschedule = true);
    try {
      await apiClient.post('/requests/$requestId/confirm-reschedule');
      if (!mounted) return;
      setState(() => _currentStatus = 'accepted');
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text(_t('reschedule_confirmed'))));
    } catch (_) {
      if (mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text(_t('confirm_time_failed'))));
      }
    } finally {
      if (mounted) setState(() => _isConfirmingReschedule = false);
    }
  }

  Future<void> _approveQuotation(String quotationId) async {
    if (_isActing) return;
    setState(() => _isActing = true);
    try {
      await apiClient.post('/quotations/$quotationId/approve');
      if (!mounted) return;
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text(_t('quotation_approved_ok'))));
      await _fetchQuotationsIfRelevant('quotation_approved');
      await _fetchLiveStatus();
    } catch (_) {
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(_t('quotation_approve_failed'))));
      }
    } finally {
      if (mounted) setState(() => _isActing = false);
    }
  }

  Future<void> _rejectQuotation(String quotationId, String reason) async {
    if (_isActing) return;
    setState(() => _isActing = true);
    try {
      await apiClient.post(
        '/quotations/$quotationId/reject',
        data: {if (reason.trim().isNotEmpty) 'reason': reason.trim()},
      );
      if (!mounted) return;
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text(_t('quotation_declined_ok'))));
      await _fetchQuotationsIfRelevant('quotation_rejected');
      await _fetchLiveStatus();
    } catch (_) {
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(_t('quotation_decline_failed'))));
      }
    } finally {
      if (mounted) setState(() => _isActing = false);
    }
  }

  Future<void> _submitReschedule({
    String? slotId,
    DateTime? requestedFor,
  }) async {
    if (_requestId.isEmpty || _isActing) return;
    setState(() => _isActing = true);
    try {
      final data = <String, dynamic>{
        if (requestedFor != null)
          'requested_for': requestedFor.toUtc().toIso8601String(),
      };
      if (slotId != null) data['slot_id'] = slotId;
      await apiClient.post('/requests/$_requestId/reschedule', data: data);
      if (!mounted) return;
      setState(() {
        _currentStatus = 'rescheduled';
        _rescheduleInitiatedBy = 'customer';
        if (requestedFor != null) _scheduledTime = requestedFor.toLocal();
      });
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text(_t('reschedule_proposed_ok'))));
      await _fetchLiveStatus();
    } catch (_) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(_t('reschedule_propose_failed'))),
        );
      }
    } finally {
      if (mounted) setState(() => _isActing = false);
    }
  }

  Future<void> _submitReview(int rating, String comment) async {
    if (_requestId.isEmpty || _isActing) return;
    setState(() => _isActing = true);
    try {
      await apiClient.post(
        '/requests/$_requestId/review',
        data: {'rating': rating, 'comment': comment.trim()},
      );
      if (!mounted) return;
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text(_t('review_thanks'))));
    } on DioException catch (e) {
      if (!mounted) return;
      final message = e.response?.statusCode == 409
          ? _t('review_duplicate')
          : _t('review_failed');
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text(message)));
    } finally {
      if (mounted) setState(() => _isActing = false);
    }
  }

  Future<void> _submitSupport(String reason, bool dispute) async {
    if (_requestId.isEmpty || _isActing) return;
    setState(() => _isActing = true);
    try {
      await apiClient.post(
        '/requests/$_requestId/support',
        data: {'reason': reason.trim(), 'dispute': dispute},
      );
      if (!mounted) return;
      final messenger = ScaffoldMessenger.of(context);
      if (dispute) {
        setState(() => _currentStatus = 'disputed');
      }
      messenger.showSnackBar(
        SnackBar(
          content: Text(
            dispute ? _t('support_dispute_ok') : _t('support_report_ok'),
          ),
        ),
      );
      if (dispute) await _fetchLiveStatus();
    } catch (_) {
      if (mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text(_t('support_failed'))));
      }
    } finally {
      if (mounted) setState(() => _isActing = false);
    }
  }

  String get _providerName {
    if (widget.business?.name != null && widget.business!.name.isNotEmpty) {
      return widget.business!.name;
    }
    if (widget.businessName != null && widget.businessName!.isNotEmpty) {
      return widget.businessName!;
    }
    return _t('provider_unavailable');
  }

  String get _providerShortName {
    final parts = _providerName.split(' ');
    return parts.isNotEmpty ? parts.first : 'Provider';
  }

  String get _serviceTitle {
    if (widget.serviceName != null && widget.serviceName!.isNotEmpty) {
      return widget.serviceName!;
    }
    if (widget.request?.description != null &&
        widget.request!.description.isNotEmpty) {
      return widget.request!.description;
    }
    return _t('service_unavailable_fallback');
  }

  Future<void> _makePhoneCall(String phone) async {
    final uri = Uri.parse('tel:$phone');
    if (await canLaunchUrl(uri)) {
      await launchUrl(uri);
    } else if (mounted) {
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text('${_t('calling')} $phone...')));
    }
  }

  Future<void> _openWhatsApp(String phone) async {
    final cleanPhone = phone.replaceAll(RegExp(r'[^0-9+]'), '');
    final uri = Uri.parse(
      'https://wa.me/$cleanPhone?text=Hi%20$_providerShortName,%20regarding%20my%20service%20request%20$_bookingId',
    );
    if (await canLaunchUrl(uri)) {
      await launchUrl(uri, mode: LaunchMode.externalApplication);
    } else if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('${_t('opening_whatsapp')} $cleanPhone...')),
      );
    }
  }

  void _showCancelConfirmationModal() {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: AbashyakaColors.pureWhite,
      showDragHandle: true,
      useSafeArea: true,
      builder: (ctx) => SafeArea(
        top: false,
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(
            AbashyakaSpacing.lg,
            0,
            AbashyakaSpacing.lg,
            AbashyakaSpacing.lg,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Container(
                    padding: const EdgeInsets.all(10),
                    decoration: BoxDecoration(
                      color: AppTheme.errorContainer,
                      borderRadius: BorderRadius.circular(12),
                    ),
                    child: const Icon(
                      Icons.warning_amber_rounded,
                      color: AppTheme.error,
                      size: 24,
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          _t('cancel_title'),
                          style: const TextStyle(
                            fontSize: 18,
                            fontWeight: FontWeight.w800,
                            color: AppTheme.mainText,
                          ),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          _t('cancel_sub'),
                          style: const TextStyle(
                            fontSize: 12,
                            color: AppTheme.secondaryText,
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 18),
              Text(
                _t('cancel_reason_label'),
                style: const TextStyle(
                  fontSize: 13,
                  fontWeight: FontWeight.w700,
                  color: AppTheme.mainText,
                ),
              ),
              const SizedBox(height: 10),
              ...ServiceStrings.cancelReasonKeys.map(
                (reasonKey) => Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: InkWell(
                    onTap: () async {
                      if (widget.requestId == null) return;
                      try {
                        await apiClient.post(
                          '/requests/${widget.requestId}/cancel',
                          data: {
                            'reason': ServiceStrings.cancelReasonPayload(
                              resolveServiceLocale(ref),
                              reasonKey,
                            ),
                          },
                        );
                        if (!mounted || !ctx.mounted) return;
                        Navigator.of(ctx).pop();
                        setState(() => _currentStatus = 'cancelled');
                      } catch (_) {
                        if (!ctx.mounted) return;
                        ScaffoldMessenger.of(ctx).showSnackBar(
                          SnackBar(content: Text(_t('cancel_cannot'))),
                        );
                      }
                    },
                    borderRadius: BorderRadius.circular(10),
                    child: Container(
                      width: double.infinity,
                      constraints: const BoxConstraints(
                        minHeight: AbashyakaSpacing.touchTargetMin,
                      ),
                      padding: const EdgeInsets.symmetric(
                        horizontal: 14,
                        vertical: 12,
                      ),
                      decoration: BoxDecoration(
                        color: AppTheme.background,
                        borderRadius: BorderRadius.circular(10),
                        border: Border.all(color: AppTheme.border),
                      ),
                      child: Text(
                        _t(reasonKey),
                        style: const TextStyle(
                          fontSize: 13,
                          color: AppTheme.mainText,
                          fontWeight: FontWeight.w500,
                        ),
                      ),
                    ),
                  ),
                ),
              ),
              const SizedBox(height: 12),
              SizedBox(
                width: double.infinity,
                child: OutlinedButton(
                  style: OutlinedButton.styleFrom(
                    minimumSize: const Size(0, AbashyakaSpacing.touchTargetMin),
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(12),
                    ),
                    side: const BorderSide(color: AppTheme.border),
                  ),
                  onPressed: () => Navigator.of(ctx).pop(),
                  child: Text(
                    _t('keep_request'),
                    style: const TextStyle(
                      fontWeight: FontWeight.w700,
                      color: AppTheme.mainText,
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

  void _showSupportModal() {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: AbashyakaColors.pureWhite,
      showDragHandle: true,
      useSafeArea: true,
      builder: (ctx) => SafeArea(
        top: false,
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(
            AbashyakaSpacing.lg,
            0,
            AbashyakaSpacing.lg,
            AbashyakaSpacing.lg,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                _t('support_heading'),
                style: const TextStyle(
                  fontSize: 18,
                  fontWeight: FontWeight.w800,
                  color: AppTheme.mainText,
                ),
              ),
              const SizedBox(height: 6),
              Text(
                _t('support_sub'),
                style: TextStyle(fontSize: 13, color: AppTheme.secondaryText),
              ),
              const SizedBox(height: 18),
              ListTile(
                key: const Key('open_report_from_support'),
                leading: Container(
                  padding: const EdgeInsets.all(8),
                  decoration: BoxDecoration(
                    color: AppTheme.errorContainer,
                    borderRadius: BorderRadius.circular(10),
                  ),
                  child: const Icon(
                    Icons.report_gmailerrorred_rounded,
                    color: AppTheme.error,
                  ),
                ),
                title: Text(
                  _t('support_report'),
                  style: TextStyle(fontWeight: FontWeight.w700, fontSize: 14),
                ),
                subtitle: Text(
                  _t('support_report_sub'),
                  style: TextStyle(fontSize: 12),
                ),
                trailing: const Icon(Icons.arrow_forward_ios_rounded, size: 14),
                onTap: () {
                  Navigator.of(ctx).pop();
                  _showReportSheet();
                },
              ),
              const Divider(height: 12),
              ListTile(
                leading: Container(
                  padding: const EdgeInsets.all(8),
                  decoration: BoxDecoration(
                    color: AppTheme.primaryContainer,
                    borderRadius: BorderRadius.circular(10),
                  ),
                  child: const Icon(
                    Icons.headset_mic_rounded,
                    color: AppTheme.primary,
                  ),
                ),
                title: Text(
                  _t('support_call'),
                  style: TextStyle(fontWeight: FontWeight.w700, fontSize: 14),
                ),
                subtitle: Text(
                  _t('support_call_sub'),
                  style: TextStyle(fontSize: 12),
                ),
                trailing: const Icon(Icons.arrow_forward_ios_rounded, size: 14),
              ),
              const Divider(height: 12),
              ListTile(
                leading: Container(
                  padding: const EdgeInsets.all(8),
                  decoration: BoxDecoration(
                    color: AppTheme.primaryContainer,
                    borderRadius: BorderRadius.circular(10),
                  ),
                  child: const Icon(
                    Icons.chat_outlined,
                    color: AppTheme.deepEmerald,
                  ),
                ),
                title: Text(
                  _t('support_chat'),
                  style: TextStyle(fontWeight: FontWeight.w700, fontSize: 14),
                ),
                subtitle: Text(
                  _t('support_chat_sub'),
                  style: TextStyle(fontSize: 12),
                ),
                trailing: const Icon(Icons.arrow_forward_ios_rounded, size: 14),
              ),
            ],
          ),
        ),
      ),
    );
  }

  /// Customer review sheet (Task 7 item 17).
  void _showReviewSheet() {
    var rating = 0;
    final commentController = TextEditingController();
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: AbashyakaColors.pureWhite,
      showDragHandle: true,
      useSafeArea: true,
      builder: (ctx) => _SheetControllerScope(
        controller: commentController,
        child: StatefulBuilder(
          builder: (ctx, setSheetState) => SafeArea(
            top: false,
            child: SingleChildScrollView(
              padding: EdgeInsets.fromLTRB(
                AbashyakaSpacing.lg,
                0,
                AbashyakaSpacing.lg,
                MediaQuery.viewInsetsOf(ctx).bottom + AbashyakaSpacing.lg,
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    _t('review_title_rate'),
                    style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w800,
                      color: AppTheme.mainText,
                    ),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    '${_t('review_how')} $_providerShortName?',
                    style: const TextStyle(
                      fontSize: 13,
                      color: AppTheme.secondaryText,
                    ),
                  ),
                  const SizedBox(height: 16),
                  Row(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      for (var star = 1; star <= 5; star++)
                        IconButton(
                          key: Key('review_star_$star'),
                          onPressed: () => setSheetState(() => rating = star),
                          icon: Icon(
                            star <= rating
                                ? Icons.star_rounded
                                : Icons.star_outline_rounded,
                            size: 36,
                            color: star <= rating
                                ? AbashyakaColors.ratingText
                                : AppTheme.secondaryText,
                          ),
                        ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  TextField(
                    key: const Key('review_comment'),
                    controller: commentController,
                    maxLines: 3,
                    maxLength: 1000,
                    decoration: InputDecoration(
                      labelText: _t('review_experience'),
                      border: const OutlineInputBorder(),
                      alignLabelWithHint: true,
                    ),
                  ),
                  const SizedBox(height: 16),
                  SizedBox(
                    width: double.infinity,
                    child: MetallicButton(
                      buttonKey: const Key('review_submit'),
                      text: _t('review_submit'),
                      isLoading: _isActing,
                      onPressed: () async {
                        if (rating < 1) {
                          ScaffoldMessenger.of(ctx).showSnackBar(
                            SnackBar(content: Text(_t('review_choose_star'))),
                          );
                          return;
                        }
                        await _submitReview(rating, commentController.text);
                        if (ctx.mounted) Navigator.of(ctx).pop();
                      },
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  /// Complaint / dispute sheet (Task 7 item 18).
  void _showReportSheet() {
    final reasonController = TextEditingController();
    var dispute = false;
    final canDispute =
        _currentStatus == 'in_progress' || _currentStatus == 'completed';
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: AbashyakaColors.pureWhite,
      showDragHandle: true,
      useSafeArea: true,
      builder: (ctx) => _SheetControllerScope(
        controller: reasonController,
        child: StatefulBuilder(
          builder: (ctx, setSheetState) => SafeArea(
            top: false,
            child: SingleChildScrollView(
              padding: EdgeInsets.fromLTRB(
                AbashyakaSpacing.lg,
                0,
                AbashyakaSpacing.lg,
                MediaQuery.viewInsetsOf(ctx).bottom + AbashyakaSpacing.lg,
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    _t('report_title'),
                    style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w800,
                      color: AppTheme.mainText,
                    ),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    _t('report_sub'),
                    style: TextStyle(
                      fontSize: 13,
                      color: AppTheme.secondaryText,
                    ),
                  ),
                  const SizedBox(height: 16),
                  TextField(
                    key: const Key('support_reason'),
                    controller: reasonController,
                    maxLines: 4,
                    maxLength: 1000,
                    decoration: InputDecoration(
                      labelText: _t('report_label'),
                      border: const OutlineInputBorder(),
                      alignLabelWithHint: true,
                    ),
                  ),
                  if (canDispute)
                    CheckboxListTile(
                      key: const Key('support_dispute_toggle'),
                      contentPadding: EdgeInsets.zero,
                      title: Text(
                        _t('report_dispute'),
                        style: const TextStyle(fontSize: 13),
                      ),
                      subtitle: Text(
                        _t('report_dispute_sub'),
                        style: const TextStyle(fontSize: 12),
                      ),
                      value: dispute,
                      onChanged: (value) =>
                          setSheetState(() => dispute = value ?? false),
                    ),
                  const SizedBox(height: 12),
                  SizedBox(
                    width: double.infinity,
                    child: MetallicButton(
                      buttonKey: const Key('support_submit'),
                      text: dispute
                          ? _t('report_submit_dispute')
                          : _t('report_submit'),
                      isLoading: _isActing,
                      onPressed: () async {
                        final reason = reasonController.text.trim();
                        if (reason.length < 5) {
                          ScaffoldMessenger.of(ctx).showSnackBar(
                            SnackBar(content: Text(_t('report_too_short'))),
                          );
                          return;
                        }
                        await _submitSupport(reason, dispute);
                        if (ctx.mounted) Navigator.of(ctx).pop();
                      },
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  /// Customer-initiated reschedule sheet (Task 7 item 15).
  void _showRescheduleSheet() {
    if (_slotId != null) {
      _showSlotRescheduleSheet();
      return;
    }
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: AbashyakaColors.pureWhite,
      showDragHandle: true,
      useSafeArea: true,
      builder: (ctx) => SafeArea(
        top: false,
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(
            AbashyakaSpacing.lg,
            0,
            AbashyakaSpacing.lg,
            AbashyakaSpacing.lg,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                _t('resched_title'),
                style: const TextStyle(
                  fontSize: 18,
                  fontWeight: FontWeight.w800,
                  color: AppTheme.mainText,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                _t('resched_sub'),
                style: TextStyle(fontSize: 13, color: AppTheme.secondaryText),
              ),
              const SizedBox(height: 16),
              SizedBox(
                width: double.infinity,
                child: OutlinedButton.icon(
                  key: const Key('reschedule_pick_time'),
                  style: _outlineStyle(),
                  onPressed: () async {
                    final now = DateTime.now();
                    final date = await showDatePicker(
                      context: ctx,
                      initialDate: now,
                      firstDate: now,
                      lastDate: now.add(const Duration(days: 60)),
                    );
                    if (date == null || !ctx.mounted) return;
                    final time = await showTimePicker(
                      context: ctx,
                      initialTime: TimeOfDay.fromDateTime(
                        now.add(const Duration(hours: 1)),
                      ),
                    );
                    if (time == null || !ctx.mounted) return;
                    final proposed = DateTime(
                      date.year,
                      date.month,
                      date.day,
                      time.hour,
                      time.minute,
                    );
                    Navigator.of(ctx).pop();
                    await _submitReschedule(requestedFor: proposed);
                  },
                  icon: const Icon(Icons.event_rounded),
                  label: Text(_t('resched_choose_time')),
                ),
              ),
              const SizedBox(height: 12),
              SizedBox(
                width: double.infinity,
                child: OutlinedButton(
                  style: _outlineStyle(),
                  onPressed: () => Navigator.of(ctx).pop(),
                  child: Text(_t('resched_keep_time')),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _showSlotRescheduleSheet() async {
    final bizId = _businessId;
    if (bizId == null || bizId.isEmpty) return;
    List<Map<String, dynamic>> slots = const [];
    var loading = true;
    var error = false;
    String? selectedDate;
    String? selectedSlotId;

    Future<void> load() async {
      loading = true;
      error = false;
      try {
        final now = DateTime.now();
        final res = await apiClient.get(
          '/businesses/$bizId/availability',
          queryParameters: {
            'from': now.toUtc().toIso8601String(),
            'to': now.add(const Duration(days: 14)).toUtc().toIso8601String(),
          },
        );
        final raw = (res.data as Map<String, dynamic>)['data'];
        slots = raw is List ? raw.cast<Map<String, dynamic>>() : const [];
      } catch (_) {
        error = true;
      }
      loading = false;
      if (slots.isNotEmpty) {
        selectedDate = selectedDate ?? slots.first['local_date'] as String?;
      }
    }

    await load();
    if (!mounted) return;

    await showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: AbashyakaColors.pureWhite,
      showDragHandle: true,
      useSafeArea: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheetState) {
          final dates =
              slots
                  .map((s) => s['local_date'] as String?)
                  .whereType<String>()
                  .toSet()
                  .toList()
                ..sort();
          final daySlots = slots
              .where((s) => s['local_date'] == selectedDate)
              .toList();
          return SafeArea(
            top: false,
            child: SingleChildScrollView(
              padding: const EdgeInsets.fromLTRB(
                AbashyakaSpacing.lg,
                0,
                AbashyakaSpacing.lg,
                AbashyakaSpacing.lg,
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    _t('resched_choose_slot'),
                    style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w800,
                      color: AppTheme.mainText,
                    ),
                  ),
                  const SizedBox(height: 12),
                  if (loading)
                    const Padding(
                      padding: EdgeInsets.all(16),
                      child: Center(child: CircularProgressIndicator()),
                    )
                  else if (error)
                    Text(
                      _t('resched_load_failed'),
                      style: TextStyle(color: AppTheme.error),
                    )
                  else if (slots.isEmpty)
                    Text(
                      _t('resched_no_slots'),
                      style: TextStyle(color: AppTheme.secondaryText),
                    )
                  else ...[
                    SizedBox(
                      height: 44,
                      child: ListView.separated(
                        scrollDirection: Axis.horizontal,
                        itemCount: dates.length,
                        separatorBuilder: (_, _) => const SizedBox(width: 8),
                        itemBuilder: (ctx, index) {
                          final date = dates[index];
                          final selected = date == selectedDate;
                          return ChoiceChip(
                            key: Key('reschedule_date_$date'),
                            label: Text(date),
                            selected: selected,
                            onSelected: (_) =>
                                setSheetState(() => selectedDate = date),
                          );
                        },
                      ),
                    ),
                    const SizedBox(height: 12),
                    Wrap(
                      spacing: 8,
                      runSpacing: 8,
                      children: [
                        for (final slot in daySlots)
                          ActionChip(
                            key: Key('reschedule_slot_${slot['id']}'),
                            label: Text(
                              '${slot['local_starts_at']} – ${slot['local_ends_at']}',
                            ),
                            onPressed: selectedSlotId == slot['id']
                                ? null
                                : () => setSheetState(
                                    () =>
                                        selectedSlotId = slot['id'] as String?,
                                  ),
                          ),
                      ],
                    ),
                  ],
                  const SizedBox(height: 16),
                  SizedBox(
                    width: double.infinity,
                    child: MetallicButton(
                      buttonKey: const Key('reschedule_confirm_slot'),
                      text: _t('resched_propose_slot'),
                      isLoading: _isActing,
                      onPressed: selectedSlotId == null || loading
                          ? null
                          : () async {
                              Navigator.of(ctx).pop();
                              await _submitReschedule(slotId: selectedSlotId);
                            },
                    ),
                  ),
                  const SizedBox(height: 8),
                  SizedBox(
                    width: double.infinity,
                    child: OutlinedButton(
                      style: _outlineStyle(),
                      onPressed: () => Navigator.of(ctx).pop(),
                      child: Text(_t('resched_keep_slot')),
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

  List<(String, String)> _pipelineForLocale() {
    final locale = resolveServiceLocale(ref);
    String s(String key) => ServiceStrings.t(locale, key);
    return [
      ('requested', s('st_requested')),
      ('accepted', s('pipe_accepted')),
      ('scheduled', s('st_scheduled')),
      ('professional_travelling', s('st_travelling')),
      ('arrived', s('st_arrived')),
      ('inspection_completed', s('st_inspection')),
      ('in_progress', s('st_in_progress')),
      ('completed', s('st_completed')),
    ];
  }

  List<(String, String)> _quotationStepsForLocale() {
    final locale = resolveServiceLocale(ref);
    return [
      ('quotation_submitted', ServiceStrings.t(locale, 'st_quote_submitted')),
      ('quotation_approved', ServiceStrings.t(locale, 'st_quote_approved')),
    ];
  }

  String _t(String key) => ServiceStrings.t(resolveServiceLocale(ref), key);

  @override
  Widget build(BuildContext context) {
    final status = _statusPresentation();
    final scale = MediaQuery.textScalerOf(context).scale(16);
    final fixedActions =
        MediaQuery.sizeOf(context).height >= 480 && scale <= 24;
    final actions = _buildBottomActions(context, scale);

    return Scaffold(
      backgroundColor: AbashyakaColors.pearlWhite,
      appBar: AppBar(
        backgroundColor: AbashyakaColors.pearlWhite,
        systemOverlayStyle: SystemUiOverlayStyle.dark,
        leading: BackButton(onPressed: () => Navigator.of(context).pop()),
        title: Text(_t('tracker_title'), maxLines: 2),
        actions: [
          IconButton(
            icon: const Icon(Icons.help_outline_rounded),
            tooltip: _t('help_support'),
            onPressed: _showSupportModal,
          ),
          IconButton(
            icon: const Icon(Icons.share_outlined),
            tooltip: _t('share_details'),
            onPressed: () {
              ScaffoldMessenger.of(context).showSnackBar(
                SnackBar(content: Text('${_t('shared_link')} $_bookingId')),
              );
            },
          ),
        ],
      ),
      bottomNavigationBar: fixedActions ? actions : null,
      body: SafeArea(
        top: false,
        child: ListView(
          children: [
            AbashyakaPremiumHeader(
              variant: FluidWaveVariant.tracking,
              bottom: _buildStatusCard(status),
            ),
            Padding(
              padding: const EdgeInsets.all(AbashyakaSpacing.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  _buildTimeline(status),
                  const SizedBox(height: AbashyakaSpacing.md),
                  if (_shouldShowQuotationSection) ...[
                    _buildQuotationSection(),
                    const SizedBox(height: AbashyakaSpacing.md),
                  ],
                  if (_currentStatus == 'completed') ...[
                    _buildCompletionCard(),
                    const SizedBox(height: AbashyakaSpacing.md),
                  ],
                  _buildProfessionalCard(),
                  const SizedBox(height: AbashyakaSpacing.md),
                  _buildReceipt(),
                ],
              ),
            ),
            if (!fixedActions) actions,
          ],
        ),
      ),
    );
  }

  bool get _shouldShowQuotationSection =>
      _quotations.isNotEmpty ||
      const {
        'quotation_submitted',
        'quotation_approved',
        'quotation_rejected',
      }.contains(_currentStatus);

  ({String title, String description, IconData icon, Color color})
  _statusPresentation() {
    final (title, description, icon, color) = switch (_currentStatus) {
      'requested' => (
        _t('st_requested'),
        _t('st_requested_desc'),
        Icons.hourglass_top_rounded,
        AbashyakaColors.signatureTeal,
      ),
      'accepted' => (
        _t('st_accepted'),
        _t('st_accepted_desc'),
        Icons.event_available_outlined,
        AbashyakaColors.signatureTeal,
      ),
      'scheduled' => (
        _t('st_scheduled'),
        _t('st_scheduled_desc'),
        Icons.event_rounded,
        AbashyakaColors.signatureTeal,
      ),
      'rescheduled' => (
        _t('st_rescheduled_customer'),
        _rescheduleInitiatedBy == 'customer'
            ? _t('st_rescheduled_customer_desc')
            : _t('st_rescheduled_merchant_desc'),
        Icons.event_repeat_rounded,
        AbashyakaColors.ratingText,
      ),
      'professional_travelling' || 'en_route' => (
        _t('st_travelling'),
        _t('st_travelling_desc'),
        Icons.navigation_outlined,
        AbashyakaColors.signatureTeal,
      ),
      'arrived' => (
        _t('st_arrived'),
        _t('st_arrived_desc'),
        Icons.location_on_outlined,
        AbashyakaColors.signatureTeal,
      ),
      'inspection_completed' => (
        _t('st_inspection'),
        _t('st_inspection_desc'),
        Icons.fact_check_rounded,
        AbashyakaColors.signatureTeal,
      ),
      'quotation_submitted' => (
        _t('st_quote_submitted'),
        _t('st_quote_submitted_desc'),
        Icons.request_quote_outlined,
        AbashyakaColors.ratingText,
      ),
      'quotation_approved' => (
        _t('st_quote_approved'),
        _t('st_quote_approved_desc'),
        Icons.thumb_up_alt_outlined,
        AbashyakaColors.signatureTeal,
      ),
      'quotation_rejected' => (
        _t('st_quote_rejected'),
        _t('st_quote_rejected_desc'),
        Icons.thumb_down_alt_outlined,
        AbashyakaColors.ratingText,
      ),
      'in_progress' => (
        _t('st_in_progress'),
        _t('st_in_progress_desc'),
        Icons.build_outlined,
        AbashyakaColors.signatureTeal,
      ),
      'completed' => (
        _t('st_completed'),
        _t('st_completed_desc'),
        Icons.task_alt_rounded,
        AbashyakaColors.signatureTeal,
      ),
      'declined' => (
        _t('st_declined'),
        _t('st_declined_desc'),
        Icons.block_outlined,
        AbashyakaColors.error,
      ),
      'rejected' => (
        _t('st_rejected'),
        _t('st_rejected_desc'),
        Icons.block_rounded,
        AbashyakaColors.error,
      ),
      'no_show' => (
        _t('st_no_show'),
        _t('st_no_show_desc'),
        Icons.person_off_outlined,
        AbashyakaColors.error,
      ),
      'disputed' => (
        _t('st_disputed'),
        _t('st_disputed_desc'),
        Icons.gavel_outlined,
        AbashyakaColors.error,
      ),
      'cancelled' => (
        _t('st_cancelled'),
        _t('st_cancelled_desc'),
        Icons.cancel_outlined,
        AbashyakaColors.error,
      ),
      _ => (
        _t('st_unavailable'),
        _t('st_unavailable_desc'),
        Icons.info_outline,
        AbashyakaColors.graphiteCharcoal,
      ),
    };

    return (title: title, description: description, icon: icon, color: color);
  }

  Widget _buildStatusCard(
    ({String title, String description, IconData icon, Color color}) status,
  ) {
    return PremiumCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              _iconTile(status.icon, status.color),
              const SizedBox(width: AbashyakaSpacing.sm),
              Expanded(
                child: Semantics(
                  header: true,
                  liveRegion: true,
                  child: Text(
                    status.title,
                    style: const TextStyle(
                      fontSize: 22,
                      fontWeight: FontWeight.w800,
                      color: AbashyakaColors.premiumObsidian,
                    ),
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: AbashyakaSpacing.sm),
          Text(
            status.description,
            style: const TextStyle(color: AbashyakaColors.graphiteCharcoal),
          ),
          if (_currentStatus == 'rescheduled' && _scheduledTime != null) ...[
            const SizedBox(height: AbashyakaSpacing.sm),
            _receiptField(
              'Proposed Appointment',
              DateFormat('EEE, MMM d, yyyy · h:mm a').format(_scheduledTime!),
            ),
          ],
          const SizedBox(height: AbashyakaSpacing.xs),
          Text(
            'Booking ID $_bookingId',
            style: const TextStyle(
              fontSize: 12,
              color: AbashyakaColors.graphiteCharcoal,
            ),
          ),
          if (_referenceCode != null && _referenceCode!.isNotEmpty)
            Text(
              'Reference $_referenceCode',
              style: const TextStyle(
                fontSize: 12,
                color: AbashyakaColors.graphiteCharcoal,
              ),
            ),
        ],
      ),
    );
  }

  Widget _buildTimeline(
    ({String title, String description, IconData icon, Color color}) status,
  ) {
    final closed = const {
      'cancelled',
      'declined',
      'rejected',
      'no_show',
    }.contains(_currentStatus);
    final submitted = widget.request?.createdAt;
    final showQuotationSteps =
        _quotations.isNotEmpty ||
        const {
          'quotation_submitted',
          'quotation_approved',
          'quotation_rejected',
        }.contains(_currentStatus);

    final steps = <(String, String)>[];
    if (!closed) {
      for (final stage in _pipelineForLocale()) {
        if (stage.$1 == 'in_progress' && showQuotationSteps) {
          steps.addAll(_quotationStepsForLocale());
        }
        steps.add(stage);
      }
      if (_currentStatus == 'rescheduled') {
        final acceptedIndex = steps.indexWhere((step) => step.$1 == 'accepted');
        if (acceptedIndex >= 0) {
          steps.insert(acceptedIndex + 1, ('rescheduled', status.title));
        }
      }
      if (_currentStatus == 'disputed') {
        steps.add(('disputed', status.title));
      }
    } else {
      final locale = resolveServiceLocale(ref);
      steps.add(('requested', ServiceStrings.t(locale, 'st_requested')));
      steps.add((_currentStatus, status.title));
    }

    return PremiumCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _heading(
            closed || _currentStatus == 'completed'
                ? _t('request_timeline')
                : _t('live_timeline'),
          ),
          const SizedBox(height: AbashyakaSpacing.sm),
          for (final (index, step) in steps.indexed)
            _timelineRow(
              title: step.$2,
              current: step.$1 == _currentStatus,
              color: status.color,
              first: index == 0,
              last: index == steps.length - 1,
              detail: step.$1 == 'requested' && submitted != null
                  ? DateFormat('MMM d, h:mm a').format(submitted.toLocal())
                  : null,
            ),
        ],
      ),
    );
  }

  Widget _timelineRow({
    required String title,
    required bool current,
    required Color color,
    required bool first,
    required bool last,
    String? detail,
  }) {
    return Stack(
      children: [
        PositionedDirectional(
          start: 11,
          top: first ? 20 : 0,
          bottom: last ? null : 0,
          height: last ? 20 : null,
          child: const ColoredBox(
            color: AbashyakaColors.silverGlass,
            child: SizedBox(width: 2),
          ),
        ),
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(
              padding: const EdgeInsets.only(top: AbashyakaSpacing.xs),
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: current ? color : AbashyakaColors.pureWhite,
                  shape: BoxShape.circle,
                  border: Border.all(
                    color: current ? color : AbashyakaColors.silverGlass,
                    width: 2,
                  ),
                ),
                child: SizedBox.square(
                  dimension: 24,
                  child: current
                      ? const Icon(
                          Icons.circle,
                          size: 8,
                          color: AbashyakaColors.pureWhite,
                        )
                      : null,
                ),
              ),
            ),
            const SizedBox(width: AbashyakaSpacing.sm),
            Expanded(
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: current ? AbashyakaColors.iceAquaWhite : null,
                  borderRadius: BorderRadius.circular(AbashyakaRadius.sm),
                ),
                child: Padding(
                  padding: const EdgeInsets.all(AbashyakaSpacing.xs),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        title,
                        style: TextStyle(
                          fontSize: 14,
                          fontWeight: current
                              ? FontWeight.w800
                              : FontWeight.w600,
                          color: AbashyakaColors.premiumObsidian,
                        ),
                      ),
                      if (current || detail != null)
                        Text(
                          [
                            if (current) _t('current_status'),
                            ?detail,
                          ].join(' · '),
                          style: const TextStyle(
                            fontSize: 12,
                            color: AbashyakaColors.graphiteCharcoal,
                          ),
                        ),
                    ],
                  ),
                ),
              ),
            ),
          ],
        ),
      ],
    );
  }

  Widget _buildQuotationSection() {
    final quotation = _latestQuotation;
    final quoteStatus = quotation?['status'] as String?;
    final totalMinor = quotation?['total_minor'] as int? ?? 0;
    final lines =
        (quotation?['lines'] as List?)?.cast<Map<String, dynamic>>() ??
        const <Map<String, dynamic>>[];
    final paymentDisclosure = quotation?['payment_disclosure'] as String? ?? '';
    final rejectionReason = quotation?['rejection_reason'] as String?;

    return PremiumCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _heading(_t('quote_heading')),
          const SizedBox(height: AbashyakaSpacing.sm),
          if (quotation == null)
            Text(
              _t('quote_preparing'),
              style: TextStyle(color: AbashyakaColors.graphiteCharcoal),
            )
          else ...[
            Row(
              children: [
                Expanded(
                  child: Text(
                    '${_t('quote_version')} ${quotation['version'] ?? 1}',
                    style: const TextStyle(
                      fontSize: 13,
                      color: AbashyakaColors.graphiteCharcoal,
                    ),
                  ),
                ),
                Text(
                  _quotationStatusLabel(quoteStatus),
                  style: TextStyle(
                    fontSize: 13,
                    fontWeight: FontWeight.w700,
                    color: quoteStatus == 'approved'
                        ? AbashyakaColors.signatureTeal
                        : quoteStatus == 'rejected'
                        ? AbashyakaColors.error
                        : AbashyakaColors.ratingText,
                  ),
                ),
              ],
            ),
            const SizedBox(height: AbashyakaSpacing.sm),
            if (quoteStatus == 'draft')
              Text(
                _t('quote_draft'),
                style: TextStyle(color: AbashyakaColors.graphiteCharcoal),
              )
            else ...[
              for (final line in lines)
                Padding(
                  padding: const EdgeInsets.only(bottom: AbashyakaSpacing.xxs),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        child: Text(
                          [
                            line['description'] as String? ?? '',
                            if ((line['quantity'] as num? ?? 1) != 1)
                              '×${line['quantity']}',
                          ].join(' '),
                          style: const TextStyle(
                            fontSize: 13,
                            color: AbashyakaColors.premiumObsidian,
                          ),
                        ),
                      ),
                      Text(
                        _minorToRupees(
                          (line['amount_minor'] as num? ?? 0).toInt(),
                        ),
                        style: const TextStyle(
                          fontSize: 13,
                          fontWeight: FontWeight.w600,
                          color: AbashyakaColors.premiumObsidian,
                        ),
                      ),
                    ],
                  ),
                ),
              const SizedBox(height: AbashyakaSpacing.xs),
              Row(
                children: [
                  Expanded(
                    child: Text(
                      _t('quote_total'),
                      style: const TextStyle(
                        fontSize: 14,
                        fontWeight: FontWeight.w800,
                        color: AbashyakaColors.premiumObsidian,
                      ),
                    ),
                  ),
                  Text(
                    _minorToRupees(totalMinor),
                    style: const TextStyle(
                      fontSize: 15,
                      fontWeight: FontWeight.w800,
                      color: AbashyakaColors.signatureTeal,
                    ),
                  ),
                ],
              ),
              if (paymentDisclosure.isNotEmpty) ...[
                const SizedBox(height: AbashyakaSpacing.xs),
                Text(
                  paymentDisclosure,
                  style: const TextStyle(
                    fontSize: 12,
                    color: AbashyakaColors.graphiteCharcoal,
                  ),
                ),
              ],
              if (quoteStatus == 'rejected' &&
                  rejectionReason != null &&
                  rejectionReason.isNotEmpty) ...[
                const SizedBox(height: AbashyakaSpacing.xs),
                Text(
                  '${_t('quote_reason')}: $rejectionReason',
                  style: const TextStyle(
                    fontSize: 12,
                    color: AbashyakaColors.graphiteCharcoal,
                  ),
                ),
              ],
            ],
          ],
          if (quoteStatus == 'submitted') ...[
            const SizedBox(height: AbashyakaSpacing.sm),
            Row(
              children: [
                Expanded(
                  child: MetallicButton(
                    buttonKey: const Key('quotation_approve'),
                    text: _t('quote_approve'),
                    isLoading: _isActing,
                    onPressed: () =>
                        _approveQuotation(quotation!['id'] as String),
                  ),
                ),
                const SizedBox(width: AbashyakaSpacing.sm),
                Expanded(
                  child: OutlinedButton(
                    key: const Key('quotation_reject'),
                    style: _outlineStyle(foreground: AbashyakaColors.error),
                    onPressed: _isActing
                        ? null
                        : () => _showRejectQuotationSheet(
                            quotation!['id'] as String,
                          ),
                    child: Text(_t('quote_decline')),
                  ),
                ),
              ],
            ),
          ],
        ],
      ),
    );
  }

  String _quotationStatusLabel(String? status) => switch (status) {
    'draft' => _t('qs_draft'),
    'submitted' => _t('qs_submitted'),
    'approved' => _t('qs_approved'),
    'rejected' => _t('qs_rejected'),
    'expired' => _t('qs_expired'),
    'superseded' => _t('qs_superseded'),
    _ => _t('qs_default'),
  };

  void _showRejectQuotationSheet(String quotationId) {
    final reasonController = TextEditingController();
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: AbashyakaColors.pureWhite,
      showDragHandle: true,
      useSafeArea: true,
      builder: (ctx) => _SheetControllerScope(
        controller: reasonController,
        child: SafeArea(
          top: false,
          child: SingleChildScrollView(
            padding: EdgeInsets.fromLTRB(
              AbashyakaSpacing.lg,
              0,
              AbashyakaSpacing.lg,
              MediaQuery.viewInsetsOf(ctx).bottom + AbashyakaSpacing.lg,
            ),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  _t('quote_declined_title'),
                  style: const TextStyle(
                    fontSize: 18,
                    fontWeight: FontWeight.w800,
                    color: AppTheme.mainText,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  _t('quote_declined_sub'),
                  style: TextStyle(fontSize: 13, color: AppTheme.secondaryText),
                ),
                const SizedBox(height: 16),
                TextField(
                  key: const Key('quotation_reject_reason'),
                  controller: reasonController,
                  maxLines: 3,
                  maxLength: 1000,
                  decoration: InputDecoration(
                    labelText: _t('quote_reason_label'),
                    border: const OutlineInputBorder(),
                    alignLabelWithHint: true,
                  ),
                ),
                const SizedBox(height: 16),
                SizedBox(
                  width: double.infinity,
                  child: MetallicButton(
                    buttonKey: const Key('quotation_reject_confirm'),
                    text: _t('quote_decline_cta'),
                    isLoading: _isActing,
                    onPressed: () async {
                      Navigator.of(ctx).pop();
                      await _rejectQuotation(
                        quotationId,
                        reasonController.text,
                      );
                    },
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildCompletionCard() {
    return PremiumCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _heading(_t('completion_heading')),
          const SizedBox(height: AbashyakaSpacing.xs),
          Text(
            _t('completion_sub'),
            style: TextStyle(
              fontSize: 13,
              color: AbashyakaColors.graphiteCharcoal,
            ),
          ),
          const SizedBox(height: AbashyakaSpacing.sm),
          Row(
            children: [
              Expanded(
                child: MetallicButton(
                  buttonKey: const Key('open_review'),
                  text: _t('rate_service'),
                  isLoading: _isActing,
                  onPressed: _showReviewSheet,
                ),
              ),
              const SizedBox(width: AbashyakaSpacing.sm),
              Expanded(
                child: OutlinedButton(
                  key: const Key('open_support'),
                  style: _outlineStyle(foreground: AbashyakaColors.error),
                  onPressed: _showReportSheet,
                  child: Text(_t('report_issue')),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _buildProfessionalCard() {
    final pro = widget.business;
    final rating = pro?.rating;
    final phone = pro?.phoneE164;
    final whatsapp = pro?.whatsappE164 ?? phone;

    return PremiumCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _heading(_t('pro_heading')),
          const SizedBox(height: AbashyakaSpacing.sm),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              _iconTile(
                Icons.person_outline_rounded,
                AbashyakaColors.signatureTeal,
              ),
              const SizedBox(width: AbashyakaSpacing.sm),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      _providerName,
                      style: const TextStyle(
                        fontSize: 15,
                        fontWeight: FontWeight.w700,
                        color: AbashyakaColors.premiumObsidian,
                      ),
                    ),
                    if (pro?.isVerified ?? false) Text(_t('verified_business')),
                    if (rating != null)
                      Text(
                        '${_t('rating_prefix')} ${rating.toStringAsFixed(1)}',
                      ),
                  ],
                ),
              ),
            ],
          ),
          const SizedBox(height: AbashyakaSpacing.sm),
          Wrap(
            spacing: AbashyakaSpacing.xs,
            runSpacing: AbashyakaSpacing.xxs,
            children: [
              OutlinedButton.icon(
                style: _outlineStyle(),
                onPressed: phone == null ? null : () => _makePhoneCall(phone),
                icon: const Icon(Icons.call_outlined),
                label: Text(_t('call_pro')),
              ),
              OutlinedButton.icon(
                style: _outlineStyle(),
                onPressed: whatsapp == null
                    ? null
                    : () => _openWhatsApp(whatsapp),
                icon: const Icon(Icons.chat_bubble_outline_rounded),
                label: Text(_t('whatsapp')),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _buildReceipt() {
    final appointment = _scheduledTime;
    final instructions = widget.request?.description;

    return PremiumCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _heading(_t('receipt_heading')),
          const SizedBox(height: AbashyakaSpacing.sm),
          _receiptField(_t('receipt_service'), _serviceTitle),
          _receiptField(
            _currentStatus == 'rescheduled'
                ? _t('receipt_proposed')
                : _t('receipt_slot'),
            appointment == null
                ? _t('time_not_specified')
                : DateFormat('EEE, MMM d, yyyy · h:mm a').format(appointment),
          ),
          _receiptField(_t('receipt_estimate'), _estimateText),
          if (instructions != null &&
              instructions.isNotEmpty &&
              instructions != _serviceTitle)
            _receiptField(_t('receipt_instructions'), instructions),
        ],
      ),
    );
  }

  String get _estimateText {
    final approved = _quotations
        .where((q) => q['status'] == 'approved')
        .fold<int?>(null, (_, q) => q['total_minor'] as int?);
    if (approved != null && approved > 0) {
      return '${_minorToRupees(approved)} · ${_t('approved_quotation')}';
    }
    final submitted = _quotations
        .where((q) => q['status'] == 'submitted')
        .fold<int?>(null, (_, q) => q['total_minor'] as int?);
    if (submitted != null && submitted > 0) {
      return '${_minorToRupees(submitted)} · ${_t('awaiting_approval')}';
    }
    if (const {
      'inspection_completed',
      'quotation_submitted',
      'quotation_rejected',
    }.contains(_currentStatus)) {
      return _t('quotation_pending');
    }
    return _t('not_provided');
  }

  Widget _receiptField(String label, String value) {
    return Padding(
      padding: const EdgeInsets.only(bottom: AbashyakaSpacing.xs),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            label,
            style: const TextStyle(
              fontSize: 12,
              color: AbashyakaColors.graphiteCharcoal,
            ),
          ),
          Text(
            value,
            style: const TextStyle(
              fontWeight: FontWeight.w600,
              color: AbashyakaColors.premiumObsidian,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildBottomActions(BuildContext context, double scale) {
    final rescheduled = _currentStatus == 'rescheduled';
    final customerProposedReschedule =
        rescheduled && _rescheduleInitiatedBy == 'customer';
    final canCancel = _cancelableStatuses.contains(_currentStatus);
    final canReschedule = _reschedulableStatuses.contains(_currentStatus);
    final completed = _currentStatus == 'completed';

    final actions = [
      if (rescheduled && !customerProposedReschedule)
        MetallicButton(
          buttonKey: const Key('customer_confirm_reschedule'),
          text: _t('confirm_new_time'),
          height: scale + 36,
          isLoading: _isConfirmingReschedule,
          onPressed: _confirmProposedTime,
        ),
      if (canReschedule)
        OutlinedButton(
          key: const Key('customer_reschedule'),
          style: _outlineStyle(),
          onPressed: _isActing ? null : _showRescheduleSheet,
          child: Text(_t('reschedule')),
        ),
      if (canCancel)
        OutlinedButton(
          style: _outlineStyle(foreground: AbashyakaColors.error),
          onPressed: _showCancelConfirmationModal,
          child: Text(_t('cancel')),
        ),
      OutlinedButton.icon(
        style: _outlineStyle(),
        onPressed: () =>
            Navigator.of(context).popUntil((route) => route.isFirst),
        icon: const Icon(Icons.home_outlined),
        label: Text(completed ? _t('back_home') : _t('back_explore')),
      ),
    ];
    final stacked =
        rescheduled || scale > 24 || actions.length > 3 || completed;

    return ColoredBox(
      color: AbashyakaColors.pureWhite,
      child: SafeArea(
        top: false,
        child: Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: AbashyakaSpacing.md,
            vertical: AbashyakaSpacing.xs,
          ),
          child: stacked
              ? Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  mainAxisSize: MainAxisSize.min,
                  spacing: AbashyakaSpacing.xxs,
                  children: actions,
                )
              : Row(
                  spacing: AbashyakaSpacing.xs,
                  children: [
                    for (final action in actions) Expanded(child: action),
                  ],
                ),
        ),
      ),
    );
  }

  ButtonStyle _outlineStyle({
    Color foreground = AbashyakaColors.signatureTeal,
  }) {
    return OutlinedButton.styleFrom(
      foregroundColor: foreground,
      padding: const EdgeInsets.symmetric(
        horizontal: AbashyakaSpacing.sm,
        vertical: AbashyakaSpacing.xs,
      ),
      minimumSize: const Size(0, AbashyakaSpacing.touchTargetMin),
      side: const BorderSide(color: AbashyakaColors.silverGlass),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AbashyakaRadius.button),
      ),
    );
  }

  Widget _heading(String text) {
    return Semantics(
      header: true,
      child: Text(
        text,
        style: const TextStyle(
          fontSize: 17,
          fontWeight: FontWeight.w800,
          color: AbashyakaColors.premiumObsidian,
        ),
      ),
    );
  }

  Widget _iconTile(IconData icon, Color color) {
    return DecoratedBox(
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.09),
        borderRadius: BorderRadius.circular(AbashyakaRadius.sm),
      ),
      child: SizedBox.square(
        dimension: 48,
        child: Icon(icon, size: 24, color: color),
      ),
    );
  }
}

/// Owns a bottom-sheet [TextEditingController] and disposes it only when the
/// sheet route unmounts (after its exit animation), never at pop time — the
/// `popped` future completes while the sheet is still rebuilding.
class _SheetControllerScope extends StatefulWidget {
  const _SheetControllerScope({required this.controller, required this.child});

  final TextEditingController controller;
  final Widget child;

  @override
  State<_SheetControllerScope> createState() => _SheetControllerScopeState();
}

class _SheetControllerScopeState extends State<_SheetControllerScope> {
  @override
  void dispose() {
    widget.controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.child;
}
