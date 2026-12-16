import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/screens/billing_pdf_viewer_screen.dart';
import 'package:abashyaka_mobile/core/services/billing_document_service.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';

class MerchantBillingDocumentsScreen extends ConsumerStatefulWidget {
  const MerchantBillingDocumentsScreen({
    super.key,
    required this.businessId,
    required this.businessName,
  });

  final String businessId;
  final String businessName;

  @override
  ConsumerState<MerchantBillingDocumentsScreen> createState() =>
      _MerchantBillingDocumentsScreenState();
}

class _MerchantBillingDocumentsScreenState
    extends ConsumerState<MerchantBillingDocumentsScreen> {
  List<BillingDocument> _docs = const [];
  bool _loading = true;
  String? _error;
  String _search = '';
  String _typeFilter = 'all';

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(covariant MerchantBillingDocumentsScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.businessId != widget.businessId) {
      BillingDocumentService.clearTempCache();
      _load();
    }
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final res = await apiClient.dio.get<Map<String, dynamic>>(
            '/merchant/businesses/${widget.businessId}/billing/documents',
          );
      final raw = res.data?['data'] as List<dynamic>? ?? const [];
      if (!mounted) return;
      setState(() {
        _docs = raw
            .whereType<Map<String, dynamic>>()
            .map(BillingDocument.fromJson)
            .toList(growable: false);
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _error = 'Could not load merchant billing documents.';
        _loading = false;
      });
    }
  }

  List<BillingDocument> get _filtered {
    final q = _search.trim().toLowerCase();
    return _docs.where((d) {
      if (_typeFilter != 'all' && d.documentType != _typeFilter) return false;
      if (q.isNotEmpty &&
          !d.documentNumber.toLowerCase().contains(q) &&
          !d.orderId.toLowerCase().contains(q)) {
        return false;
      }
      return true;
    }).toList(growable: false);
  }

  @override
  Widget build(BuildContext context) {
    final items = _filtered;
    final palette = context.abashyaka;
    return Scaffold(
      backgroundColor: palette.canvas,
      appBar: AppBar(
        backgroundColor: const Color(0xFF00545B),
        foregroundColor: Colors.white,
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('Invoices & Billing',
                style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700)),
            Text(widget.businessName,
                style: const TextStyle(fontSize: 11, color: Colors.white70)),
          ],
        ),
        actions: [
          IconButton(
            icon: const Icon(Icons.refresh),
            onPressed: _loading ? null : _load,
          ),
        ],
      ),
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
            child: TextField(
              decoration: InputDecoration(
                hintText: 'Search invoice # or order ID',
                prefixIcon: const Icon(Icons.search),
                filled: true,
                fillColor: palette.card,
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(12),
                  borderSide: BorderSide(color: context.abashyaka.border),
                ),
                contentPadding: const EdgeInsets.symmetric(vertical: 10),
              ),
              onChanged: (v) => setState(() => _search = v),
            ),
          ),
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
            child: Row(
              children: [
                for (final entry in const {
                  'all': 'All',
                  'tax_invoice': 'Tax Invoice',
                  'bill_of_supply': 'Bill of Supply',
                  'commercial_bill': 'Commercial Bill',
                  'credit_note': 'Credit Note',
                }.entries)
                  Padding(
                    padding: const EdgeInsets.only(right: 8),
                    child: ChoiceChip(
                      label: Text(entry.value),
                      selected: _typeFilter == entry.key,
                      onSelected: (_) => setState(() => _typeFilter = entry.key),
                    ),
                  ),
              ],
            ),
          ),
          Expanded(
            child: RefreshIndicator(
              onRefresh: _load,
              child: _loading
                  ? const Center(child: CircularProgressIndicator())
                  : _error != null
                      ? ListView(
                          children: [
                            Padding(
                              padding: const EdgeInsets.all(24),
                              child: Column(
                                children: [
                                  Text(_error!),
                                  const SizedBox(height: 12),
                                  FilledButton(
                                      onPressed: _load, child: const Text('Retry')),
                                ],
                              ),
                            ),
                          ],
                        )
                      : items.isEmpty
                          ? ListView(
                              children: const [
                                Padding(
                                  padding: EdgeInsets.all(32),
                                  child: Center(
                                      child: Text('No billing documents found.')),
                                ),
                              ],
                            )
                          : ListView.builder(
                              padding: const EdgeInsets.all(16),
                              itemCount: items.length,
                              itemBuilder: (context, index) {
                                final doc = items[index];
                                return Card(
                                  color: palette.card,
                                  elevation: 0,
                                  margin: const EdgeInsets.only(bottom: 12),
                                  shape: RoundedRectangleBorder(
                                    borderRadius: BorderRadius.circular(16),
                                    side: BorderSide(color: palette.border),
                                  ),
                                  child: ListTile(
                                    contentPadding: const EdgeInsets.all(14),
                                    title: Text(
                                      doc.documentNumber,
                                      style: TextStyle(
                                          fontWeight: FontWeight.w700,
                                          fontSize: 14,
                                          color: palette.textPrimary),
                                    ),
                                    subtitle: Column(
                                      crossAxisAlignment: CrossAxisAlignment.start,
                                      children: [
                                        const SizedBox(height: 4),
                                        Text(
                                            '${doc.displayType} · FY ${doc.financialYear} · PDF: ${doc.pdfStatus}',
                                            style: TextStyle(
                                                color: palette.textSecondary)),
                                        if (doc.isSyntheticQa)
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
                                    trailing: Column(
                                      mainAxisAlignment: MainAxisAlignment.center,
                                      crossAxisAlignment: CrossAxisAlignment.end,
                                      children: [
                                        Text(
                                          '₹${(doc.grandTotalMinor / 100).toStringAsFixed(2)}',
                                          style: TextStyle(
                                              fontWeight: FontWeight.w800,
                                              color: palette.textPrimary),
                                        ),
                                        Text(
                                          'View PDF',
                                          style: TextStyle(
                                            color: palette.accent,
                                            fontSize: 11,
                                            fontWeight: FontWeight.w600,
                                          ),
                                        ),
                                      ],
                                    ),
                                    onTap: () {
                                      final dio = apiClient.dio;
                                      Navigator.of(context).push(
                                        MaterialPageRoute<void>(
                                          builder: (_) => BillingPdfViewerScreen(
                                            title: doc.documentNumber,
                                            documentNumber: doc.documentNumber,
                                            pdfPath:
                                                '/merchant/businesses/${widget.businessId}/billing/documents/${doc.id}/pdf',
                                            service: BillingDocumentService(dio),
                                            isSyntheticQa: doc.isSyntheticQa,
                                          ),
                                        ),
                                      );
                                    },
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
