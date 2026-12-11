import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/cod_cash_provider.dart';
import 'package:grepmind_mobile/core/providers/payment_workflow_provider.dart';
import 'package:grepmind_mobile/core/screens/billing_pdf_viewer_screen.dart';
import 'package:grepmind_mobile/core/services/billing_document_service.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/models/customer_order.dart';
import 'package:grepmind_mobile/core/l10n/experience_strings.dart';

class OrderPaymentCard extends ConsumerWidget {
  const OrderPaymentCard({
    super.key,
    required this.orderId,
    required this.paymentStatus,
    this.paymentMethod,
    this.paymentSummary,
  });
  final String orderId;
  final String paymentStatus;
  final String? paymentMethod;
  final CustomerPaymentSummary? paymentSummary;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (paymentMethod == 'cash_on_delivery') {
      return _CODStatusCard(
        orderId: orderId,
        paymentStatus: paymentStatus,
        paymentSummary: paymentSummary,
      );
    }
    final userId = ref.watch(currentUserProvider)?.id;
    if (userId == null) return _legacyCard(paymentStatus);
    final key = (orderId: orderId, userId: userId);
    final state = ref.watch(paymentWorkflowProvider(key));
    final notifier = ref.read(paymentWorkflowProvider(key).notifier);
    final data = state.data;
    final status = data['payment_status']?.toString() ?? paymentStatus;
    final amount = data['amount_minor'] is num
        ? (data['amount_minor'] as num).toInt()
        : 0;
    final refundable = data['refundable_amount_minor'] is num
        ? (data['refundable_amount_minor'] as num).toInt()
        : 0;
    final attempt = data['latest_attempt_status']?.toString() ?? '';
    final awaitingConfirmation =
        attempt == 'pending' || attempt == 'session_created';
    final canConfirm =
        kDebugMode &&
        data['sandbox_confirmation_available'] == true &&
        (awaitingConfirmation || attempt == 'reconciliation_required') &&
        status != 'paid';
    final refunds = data['refunds'] is List
        ? (data['refunds'] as List).whereType<Map<String, dynamic>>().toList()
        : const <Map<String, dynamic>>[];

    return Card(
      color: context.abashyaka.card,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
        side: BorderSide(color: context.abashyaka.border),
      ),
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(Icons.payments_outlined, color: context.abashyaka.success),
                const SizedBox(width: 8),
                const Expanded(
                  child: Text(
                    'Payment',
                    style: TextStyle(fontWeight: FontWeight.w800, fontSize: 16),
                  ),
                ),
                IconButton(
                  onPressed: state.isLoading ? null : notifier.load,
                  tooltip: 'Refresh payment status',
                  icon: const Icon(Icons.refresh_rounded),
                ),
              ],
            ),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: context.abashyaka.successSurface,
                borderRadius: BorderRadius.circular(12),
              ),
              child: Text(
                'SANDBOX PAYMENT — No real money will be charged.',
                style: TextStyle(
                  color: context.abashyaka.success,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ),
            const SizedBox(height: 12),
            if (state.isLoading && data.isEmpty)
              const LinearProgressIndicator()
            else ...[
              _line(context, 'Order reference', orderId),
              _line(context, 'Amount payable', _money(amount)),
              _line(
                context,
                'Payment method',
                paymentMethod == 'upi' ? 'Sandbox UPI' : 'Abashyaka sandbox',
              ),
              _line(
                context,
                'Payment status',
                paymentSummary?.label(resolveExperienceLocale(ref)) ??
                    _paymentLabel(status, attempt),
              ),
              if (data.isNotEmpty &&
                  data['eligible'] != true &&
                  !awaitingConfirmation &&
                  attempt != 'reconciliation_required' &&
                  status != 'paid')
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(
                    'Payment is unavailable for this order or sandbox configuration.',
                    style: TextStyle(color: context.abashyaka.textSecondary),
                  ),
                ),
              if (data.isEmpty && status == 'not_collected')
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(
                    'Payment is unavailable. No payment was collected or confirmed for this order.',
                    style: TextStyle(color: context.abashyaka.textSecondary),
                  ),
                ),
              if (attempt == 'reconciliation_required')
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(
                    'Payment verification needs reconciliation. Refresh later; do not submit another payment.',
                    style: TextStyle(color: context.abashyaka.warning),
                  ),
                ),
              if (awaitingConfirmation && !canConfirm && status != 'paid')
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(
                    'Waiting for sandbox payment verification.',
                    style: TextStyle(color: context.abashyaka.textSecondary),
                  ),
                ),
              if (data['eligible'] == true && status != 'paid') ...[
                const SizedBox(height: 12),
                SizedBox(
                  width: double.infinity,
                  child: FilledButton.icon(
                    style: FilledButton.styleFrom(
                      backgroundColor: AppTheme.emerald,
                      foregroundColor: Colors.white,
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(14),
                      ),
                    ),
                    onPressed:
                        state.isBusy ||
                            attempt == 'pending' ||
                            attempt == 'session_created'
                        ? null
                        : notifier.startPayment,
                    icon: state.isBusy
                        ? const SizedBox.square(
                            dimension: 18,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.lock_outline_rounded),
                    label: Text(
                      state.isBusy
                          ? 'Preparing sandbox session…'
                          : attempt == 'failed' || attempt == 'expired'
                          ? 'Retry sandbox payment'
                          : 'Start sandbox payment',
                    ),
                  ),
                ),
              ],
              if (canConfirm) ...[
                const SizedBox(height: 12),
                SizedBox(
                  width: double.infinity,
                  child: FilledButton.icon(
                    onPressed: state.isBusy
                        ? null
                        : () => notifier.simulatePayment('succeeded'),
                    icon: const Icon(Icons.check_circle_outline),
                    label: const Text('Confirm sandbox payment'),
                  ),
                ),
                Text(
                  'Other sandbox outcomes',
                  style: TextStyle(
                    fontWeight: FontWeight.w700,
                    color: context.abashyaka.textSecondary,
                  ),
                ),
                Wrap(
                  spacing: 6,
                  children: [
                    for (final outcome in const [
                      ('pending', 'Pending'),
                      ('failed', 'Failure'),
                      ('expired', 'Expiry'),
                    ])
                      TextButton(
                        onPressed: state.isBusy
                            ? null
                            : () => notifier.simulatePayment(outcome.$1),
                        child: Text(outcome.$2),
                      ),
                  ],
                ),
              ],
              if (state.error != null)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(
                    state.error!,
                    style: TextStyle(
                      color: Theme.of(context).colorScheme.onErrorContainer,
                    ),
                  ),
                ),
              if (status == 'paid' && refundable <= 0)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(
                    'No refundable balance is currently available. Pending or unresolved refunds remain reserved until reconciled.',
                    style: TextStyle(color: context.abashyaka.textSecondary),
                  ),
                ),
              if (status == 'paid' && refundable > 0) ...[
                const Divider(height: 24),
                Text(
                  'Request finance review — ${_money(refundable)} remaining',
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
                const SizedBox(height: 4),
                Text(
                  'Requests require finance review. This is not a promise of a bank credit.',
                  style: TextStyle(color: context.abashyaka.textSecondary),
                ),
                const SizedBox(height: 8),
                OutlinedButton.icon(
                  onPressed: state.isBusy
                      ? null
                      : () => _requestRefund(context, notifier),
                  icon: const Icon(Icons.replay_circle_filled_outlined),
                  label: const Text('Request sandbox refund'),
                ),
              ],
              if (refunds.isNotEmpty) ...[
                const Divider(height: 24),
                const Text(
                  'Refund history',
                  style: TextStyle(fontWeight: FontWeight.w800),
                ),
                for (final refund in refunds) ...[
                  const SizedBox(height: 8),
                  _line(
                    context,
                    'Refund ${refund['id']?.toString().substring(0, 8) ?? ''}',
                    '${_money((refund['amount_minor'] as num?)?.toInt() ?? 0)} · ${_refundLabel(refund['status']?.toString() ?? '')}',
                  ),
                  if (kDebugMode &&
                      refund['status'] == 'processing' &&
                      refund['id'] is String)
                    Wrap(
                      spacing: 4,
                      children: [
                        TextButton(
                          onPressed: state.isBusy
                              ? null
                              : () => notifier.simulateRefund(
                                  refund['id'] as String,
                                  'succeeded',
                                ),
                          child: const Text('QA success'),
                        ),
                        TextButton(
                          onPressed: state.isBusy
                              ? null
                              : () => notifier.simulateRefund(
                                  refund['id'] as String,
                                  'failed',
                                ),
                          child: const Text('QA failure'),
                        ),
                      ],
                    ),
                ],
              ],
            ],
          ],
        ),
      ),
    );
  }

  Future<void> _requestRefund(
    BuildContext context,
    PaymentWorkflowNotifier notifier,
  ) async {
    final reason = await showDialog<String>(
      context: context,
      builder: (context) => const SimpleDialog(
        title: Text('Choose a refund reason'),
        children: [
          _ReasonOption('order_cancelled', 'Order cancelled'),
          _ReasonOption('items_missing', 'Items missing'),
          _ReasonOption('items_damaged', 'Items damaged'),
          _ReasonOption('duplicate_payment', 'Duplicate payment'),
          _ReasonOption('other', 'Other'),
        ],
      ),
    );
    if (reason == null || !context.mounted) return;
    final payment = notifier.paymentData;
    final amount = payment['refundable_amount_minor'] is num
        ? (payment['refundable_amount_minor'] as num).toInt()
        : 0;
    if (amount <= 0) return;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Submit refund review request?'),
        content: Text(
          'Request finance review for ${_money(amount)}. This sandbox request does not guarantee a bank credit.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Submit request'),
          ),
        ],
      ),
    );
    if (confirmed == true && context.mounted) {
      await notifier.requestRefund(reason);
    }
  }

  static Widget _legacyCard(String status) => Card(
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Text(
        status == 'not_collected'
            ? 'Payment is unavailable. No payment was collected or confirmed for this order.'
            : 'Payment status: $status',
      ),
    ),
  );
  static Widget _line(BuildContext context, String label, String value) =>
      Padding(
        padding: const EdgeInsets.symmetric(vertical: 3),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(
              child: Text(
                label,
                style: TextStyle(color: context.abashyaka.textSecondary),
              ),
            ),
            const SizedBox(width: 12),
            Flexible(
              child: Text(
                value,
                textAlign: TextAlign.end,
                style: const TextStyle(fontWeight: FontWeight.w700),
              ),
            ),
          ],
        ),
      );
  static String _money(int minor) =>
      '₹${(minor ~/ 100)}.${(minor % 100).toString().padLeft(2, '0')}';
  static String _paymentLabel(String payment, String attempt) {
    if (payment == 'paid') return 'Verified paid';
    if (attempt == 'reconciliation_required') return 'Reconciliation required';
    if (attempt == 'failed' || payment == 'failed') return 'Verified failure';
    if (attempt == 'expired') return 'Payment session expired';
    if (attempt == 'pending' ||
        attempt == 'session_created' ||
        payment == 'pending') {
      return 'Payment pending';
    }
    if (payment == 'not_collected') return 'Not collected';
    return payment;
  }

  static String _refundLabel(String status) => switch (status) {
    'requested' => 'Awaiting finance review',
    'approved' => 'Approved',
    'processing' => 'Processing',
    'succeeded' => 'Verified sandbox refund',
    'failed' => 'Failed',
    'rejected' => 'Rejected',
    'reconciliation_required' => 'Needs reconciliation',
    _ => status,
  };
}

class _CODStatusCard extends ConsumerStatefulWidget {
  const _CODStatusCard({
    required this.orderId,
    required this.paymentStatus,
    this.paymentSummary,
  });
  final String orderId;
  final String paymentStatus;
  final CustomerPaymentSummary? paymentSummary;

  @override
  ConsumerState<_CODStatusCard> createState() => _CODStatusCardState();
}

class _CODStatusCardState extends ConsumerState<_CODStatusCard> {
  Map<String, dynamic>? _data;
  bool _loading = true;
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
      final data = await ref
          .read(codStatusRepositoryProvider)
          .getCustomerStatus(widget.orderId);
      if (!mounted) return;
      setState(() {
        _data = data;
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _error = 'Cash-on-delivery status is unavailable. Refresh to retry.';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final cod = _data?['cod'] is Map
        ? Map<String, dynamic>.from(_data!['cod'] as Map)
        : null;
    final minor = (cod?['amount_minor'] as num?)?.toInt();
    final collected = cod?['collected'] == true;
    return Card(
      color: context.abashyaka.card,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
        side: BorderSide(color: context.abashyaka.border),
      ),
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(Icons.payments_outlined, color: context.abashyaka.success),
                const SizedBox(width: 8),
                const Expanded(
                  child: Text(
                    'Cash on Delivery',
                    style: TextStyle(fontWeight: FontWeight.w800, fontSize: 16),
                  ),
                ),
                IconButton(
                  onPressed: _loading ? null : _load,
                  tooltip: 'Refresh COD status',
                  icon: const Icon(Icons.refresh_rounded),
                ),
              ],
            ),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: context.abashyaka.warningSurface,
                borderRadius: BorderRadius.circular(12),
              ),
              child: Text(
                'SYNTHETIC QA ONLY · No physical cash is handled.',
                style: TextStyle(
                  color: context.abashyaka.warning,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ),
            const SizedBox(height: 10),
            if (_loading && _data == null) const LinearProgressIndicator(),
            if (_error != null) ...[
              Text(
                _error!,
                style: TextStyle(
                  color: Theme.of(context).colorScheme.onErrorContainer,
                ),
              ),
              Align(
                alignment: Alignment.centerRight,
                child: TextButton(
                  onPressed: _loading ? null : _load,
                  child: const Text('Retry'),
                ),
              ),
            ],
            if (widget.paymentSummary != null) ...[
              OrderPaymentCard._line(
                context,
                'Payment',
                widget.paymentSummary!.label(resolveExperienceLocale(ref)),
              ),
              OrderPaymentCard._line(
                context,
                'Amount due',
                OrderPaymentCard._money(widget.paymentSummary!.amountDueMinor),
              ),
              if (widget.paymentSummary!.amountCollectedMinor != null)
                OrderPaymentCard._line(
                  context,
                  'Amount collected',
                  OrderPaymentCard._money(
                    widget.paymentSummary!.amountCollectedMinor!,
                  ),
                ),
              if (widget.paymentSummary!.outstandingMinor != null)
                OrderPaymentCard._line(
                  context,
                  'Outstanding',
                  OrderPaymentCard._money(
                    widget.paymentSummary!.outstandingMinor!,
                  ),
                ),
            ] else if (cod != null) ...[
              OrderPaymentCard._line(
                context,
                'COD amount',
                minor == null ? 'Unavailable' : OrderPaymentCard._money(minor),
              ),
              OrderPaymentCard._line(
                context,
                'Collection',
                collected ? 'Confirmed at verified handover' : 'Not collected',
              ),
              OrderPaymentCard._line(
                context,
                'Electronic payment status',
                widget.paymentStatus,
              ),
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                  'The assigned rider records the synthetic collection only after the customer delivery code is verified. This does not mark an electronic payment as paid.',
                  style: TextStyle(color: context.abashyaka.textSecondary),
                ),
              ),
            ] else if (!_loading && _error == null)
              Text(
                'COD details are not available for this order.',
                style: TextStyle(color: context.abashyaka.textSecondary),
              ),
          ],
        ),
      ),
    );
  }
}

class _ReasonOption extends StatelessWidget {
  const _ReasonOption(this.code, this.label);
  final String code, label;
  @override
  Widget build(BuildContext context) => SimpleDialogOption(
    onPressed: () => Navigator.pop(context, code),
    child: Text(label),
  );
}

class OrderBillingDocumentsCard extends ConsumerStatefulWidget {
  const OrderBillingDocumentsCard({super.key, required this.orderId});
  final String orderId;

  @override
  ConsumerState<OrderBillingDocumentsCard> createState() =>
      _OrderBillingDocumentsCardState();
}

class _OrderBillingDocumentsCardState
    extends ConsumerState<OrderBillingDocumentsCard> {
  bool _loading = false;
  List<Map<String, dynamic>> _docs = const [];
  String? _error;

  @override
  void initState() {
    super.initState();
    Future.microtask(_load);
  }

  Future<void> _load() async {
    if (!mounted) return;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final res = await apiClient.get(
        '/orders/${Uri.encodeComponent(widget.orderId)}/documents',
      );
      final raw = res.data is Map ? (res.data['data'] as List?) : null;
      if (!mounted) return;
      setState(() {
        _docs = raw?.whereType<Map<String, dynamic>>().toList() ?? const [];
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _error = 'Billing documents unavailable';
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_docs.isEmpty && !_loading && _error == null) {
      return const SizedBox.shrink();
    }
    return Card(
      color: context.abashyaka.card,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
        side: BorderSide(color: context.abashyaka.border),
      ),
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  Icons.receipt_long_outlined,
                  color: Theme.of(context).colorScheme.primary,
                ),
                const SizedBox(width: 8),
                const Expanded(
                  child: Text(
                    'Billing Documents',
                    style: TextStyle(fontWeight: FontWeight.w800, fontSize: 16),
                  ),
                ),
                IconButton(
                  onPressed: _loading ? null : _load,
                  icon: const Icon(Icons.refresh),
                ),
              ],
            ),
            if (_loading) const LinearProgressIndicator(minHeight: 2),
            if (_error != null)
              Text(
                _error!,
                style: TextStyle(
                  color: context.abashyaka.textSecondary,
                  fontSize: 12,
                ),
              ),
            for (final doc in _docs) ...[
              const SizedBox(height: 8),
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          '${doc['document_number'] ?? ''} (${doc['document_type'] ?? ''})',
                          style: const TextStyle(
                            fontWeight: FontWeight.w600,
                            fontSize: 13,
                          ),
                        ),
                        Text(
                          'Issuer: ${doc['supplier_legal_name'] ?? ''} · PDF: ${doc['pdf_status'] ?? 'pending'}',
                          style: TextStyle(
                            color: context.abashyaka.textSecondary,
                            fontSize: 12,
                          ),
                        ),
                        if (doc['is_synthetic_qa'] == true)
                          const Text(
                            'TEST / NOT A TAX INVOICE',
                            style: TextStyle(
                              color: Color(0xFFB45309),
                              fontSize: 10,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                      ],
                    ),
                  ),
                  Column(
                    crossAxisAlignment: CrossAxisAlignment.end,
                    children: [
                      Text(
                        OrderPaymentCard._money(
                          (doc['grand_total_minor'] as num?)?.toInt() ?? 0,
                        ),
                        style: const TextStyle(fontWeight: FontWeight.w700),
                      ),
                      const SizedBox(height: 4),
                      TextButton.icon(
                        style: TextButton.styleFrom(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 8,
                            vertical: 4,
                          ),
                          minimumSize: Size.zero,
                          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                        ),
                        onPressed: () {
                          final id = (doc['id'] ?? '').toString();
                          if (id.isEmpty) return;
                          final docNum = (doc['document_number'] ?? 'Invoice')
                              .toString();
                          final dio = apiClient.dio;
                          Navigator.of(context).push(
                            MaterialPageRoute<void>(
                              builder: (_) => BillingPdfViewerScreen(
                                title: docNum,
                                documentNumber: docNum,
                                pdfPath: '/billing/documents/$id/pdf',
                                service: BillingDocumentService(dio),
                                isSyntheticQa: doc['is_synthetic_qa'] == true,
                              ),
                            ),
                          );
                        },
                        icon: const Icon(
                          Icons.picture_as_pdf_outlined,
                          size: 16,
                        ),
                        label: const Text(
                          'View PDF',
                          style: TextStyle(fontSize: 12),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }
}
