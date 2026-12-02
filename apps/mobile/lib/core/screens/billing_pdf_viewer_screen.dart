import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:printing/printing.dart';

import '../services/billing_document_service.dart';

class BillingPdfViewerScreen extends StatefulWidget {
  const BillingPdfViewerScreen({
    super.key,
    required this.title,
    required this.documentNumber,
    required this.pdfPath,
    required this.service,
    this.isSyntheticQa = false,
  });

  final String title;
  final String documentNumber;
  final String pdfPath;
  final BillingDocumentService service;
  final bool isSyntheticQa;

  @override
  State<BillingPdfViewerScreen> createState() => _BillingPdfViewerScreenState();
}

class _BillingPdfViewerScreenState extends State<BillingPdfViewerScreen> {
  Uint8List? _bytes;
  String? _error;
  bool _loading = true;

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
      final bytes = await widget.service.fetchPdfBytes(widget.pdfPath);
      if (!mounted) return;
      setState(() {
        _bytes = bytes;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = 'Could not load PDF. Tap Retry to try again.';
        _loading = false;
      });
    }
  }

  Future<void> _share() async {
    final bytes = _bytes;
    if (bytes == null) return;
    try {
      await widget.service.sharePdf(widget.documentNumber, bytes);
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Could not open share sheet.')),
      );
    }
  }

  Future<void> _download() async {
    final bytes = _bytes;
    if (bytes == null) return;
    try {
      await Printing.sharePdf(
        bytes: bytes,
        filename: BillingDocumentService.sanitizeFilename(widget.documentNumber),
      );
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Could not save PDF.')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: const Color(0xFFF3F7F8),
      appBar: AppBar(
        backgroundColor: const Color(0xFF00545B),
        foregroundColor: Colors.white,
        title: Text(
          widget.title,
          style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
        ),
        actions: [
          if (_bytes != null) ...[
            IconButton(
              tooltip: 'Download PDF',
              icon: const Icon(Icons.download_outlined),
              onPressed: _download,
            ),
            IconButton(
              tooltip: 'Share PDF',
              icon: const Icon(Icons.share_outlined),
              onPressed: _share,
            ),
          ],
          IconButton(
            tooltip: 'Refresh',
            icon: const Icon(Icons.refresh),
            onPressed: _loading ? null : _load,
          ),
        ],
      ),
      body: Column(
        children: [
          if (widget.isSyntheticQa)
            Container(
              width: double.infinity,
              color: const Color(0xFFFEF3C7),
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
              child: const Text(
                'TEST / NOT A TAX INVOICE (SYNTHETIC QA DOCUMENT)',
                style: TextStyle(
                  color: Color(0xFF92400E),
                  fontWeight: FontWeight.w700,
                  fontSize: 12,
                ),
                textAlign: TextAlign.center,
              ),
            ),
          Expanded(
            child: _loading
                ? const Center(child: CircularProgressIndicator())
                : _error != null
                    ? Center(
                        child: Padding(
                          padding: const EdgeInsets.all(24),
                          child: Column(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              const Icon(Icons.error_outline,
                                  size: 48, color: Color(0xFFEF4444)),
                              const SizedBox(height: 12),
                              Text(_error!, textAlign: TextAlign.center),
                              const SizedBox(height: 16),
                              FilledButton.icon(
                                onPressed: _load,
                                icon: const Icon(Icons.refresh),
                                label: const Text('Retry'),
                              ),
                            ],
                          ),
                        ),
                      )
                    : PdfPreview(
                        build: (_) async => _bytes!,
                        canChangeOrientation: false,
                        canChangePageFormat: false,
                        canDebug: false,
                      ),
          ),
        ],
      ),
    );
  }
}
