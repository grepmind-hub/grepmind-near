import 'dart:io';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:path_provider/path_provider.dart';
import 'package:share_plus/share_plus.dart';

class MerchantStatementsScreen extends StatefulWidget {
  const MerchantStatementsScreen({
    super.key,
    required this.businessId,
    required this.businessName,
  });

  final String businessId;
  final String businessName;

  @override
  State<MerchantStatementsScreen> createState() =>
      _MerchantStatementsScreenState();
}

class _MerchantStatementsScreenState extends State<MerchantStatementsScreen> {
  String _reportType = 'merchant_payables';
  bool _loading = true;
  bool _downloading = false;
  String? _error;
  List<String> _columns = const [];
  List<List<dynamic>> _rows = const [];

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(covariant MerchantStatementsScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.businessId != widget.businessId) {
      _columns = const [];
      _rows = const [];
      _error = null;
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
        '/merchant/businesses/${widget.businessId}/finance/reports/rows',
        queryParameters: {'type': _reportType},
      );
      final data = res.data?['data'] as Map<String, dynamic>? ?? const {};
      final cols = (data['columns'] as List<dynamic>? ?? const [])
          .map((e) => e.toString())
          .toList(growable: false);
      final rows = (data['rows'] as List<dynamic>? ?? const [])
          .whereType<List<dynamic>>()
          .toList(growable: false);
      if (!mounted) return;
      setState(() {
        _columns = cols;
        _rows = rows;
        _loading = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _error = 'Could not load read-only statement.';
        _loading = false;
      });
    }
  }

  Future<void> _downloadAndShare(String format) async {
    if (_downloading) return;
    setState(() => _downloading = true);
    try {
      final res = await apiClient.dio.get<List<int>>(
        '/merchant/businesses/${widget.businessId}/finance/reports/$format',
        queryParameters: {'type': _reportType},
        options: Options(responseType: ResponseType.bytes),
      );
      final bytes = res.data;
      if (bytes == null || bytes.isEmpty) {
        throw StateError('Empty statement file');
      }
      final dir = await getTemporaryDirectory();
      final filename = '${_reportType}_${widget.businessId}.$format';
      final file = File('${dir.path}/$filename');
      await file.writeAsBytes(bytes, flush: true);
      final mimeType = format == 'xlsx'
          ? 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'
          : 'text/csv';
      await Share.shareXFiles(
        [XFile(file.path, mimeType: mimeType, name: filename)],
        subject: '${widget.businessName} — $_reportType ($format)',
      );
    } catch (_) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Could not download $format statement.')),
      );
    } finally {
      if (mounted) {
        setState(() => _downloading = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    return Scaffold(
      backgroundColor: palette.canvas,
      appBar: AppBar(
        backgroundColor: const Color(0xFF00545B),
        foregroundColor: Colors.white,
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text(
              'Read-Only Statements',
              style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
            ),
            Text(
              widget.businessName,
              style: const TextStyle(fontSize: 11, color: Colors.white70),
            ),
          ],
        ),
        actions: [
          IconButton(
            tooltip: 'Download & share CSV',
            icon: _downloading
                ? const SizedBox.square(
                    dimension: 18,
                    child: CircularProgressIndicator(
                      strokeWidth: 2,
                      color: Colors.white,
                    ),
                  )
                : const Icon(Icons.download_outlined),
            onPressed: _downloading ? null : () => _downloadAndShare('csv'),
          ),
          IconButton(
            tooltip: 'Download & share XLSX',
            icon: const Icon(Icons.table_view_outlined),
            onPressed: _downloading ? null : () => _downloadAndShare('xlsx'),
          ),
          IconButton(
            tooltip: 'Refresh',
            icon: const Icon(Icons.refresh),
            onPressed: _load,
          ),
        ],
      ),
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
            child: Row(
              children: [
                Expanded(
                  child: ChoiceChip(
                    label: const Text('Payables'),
                    selected: _reportType == 'merchant_payables',
                    onSelected: (selected) {
                      if (selected && _reportType != 'merchant_payables') {
                        setState(() => _reportType = 'merchant_payables');
                        _load();
                      }
                    },
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: ChoiceChip(
                    label: const Text('Settlements'),
                    selected: _reportType == 'merchant_settlements',
                    onSelected: (selected) {
                      if (selected && _reportType != 'merchant_settlements') {
                        setState(() => _reportType = 'merchant_settlements');
                        _load();
                      }
                    },
                  ),
                ),
              ],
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
                              Text(_error!, textAlign: TextAlign.center),
                              const SizedBox(height: 12),
                              FilledButton(
                                onPressed: _load,
                                child: const Text('Retry'),
                              ),
                            ],
                          ),
                        ),
                      )
                    : _rows.isEmpty
                        ? RefreshIndicator(
                            onRefresh: _load,
                            child: ListView(
                              children: const [
                                SizedBox(height: 120),
                                Center(
                                  child: Text('No statement entries found.'),
                                ),
                              ],
                            ),
                          )
                        : RefreshIndicator(
                            onRefresh: _load,
                            child: ListView.separated(
                              padding: const EdgeInsets.all(16),
                              itemCount: _rows.length,
                              separatorBuilder: (_, __) =>
                                  const SizedBox(height: 10),
                              itemBuilder: (context, index) {
                                final row = _rows[index];
                                return Card(
                                  elevation: 0,
                                  shape: RoundedRectangleBorder(
                                    borderRadius: BorderRadius.circular(14),
                                    side: BorderSide(
                                      color: Colors.grey.shade200,
                                    ),
                                  ),
                                  child: Padding(
                                    padding: const EdgeInsets.all(14),
                                    child: Column(
                                      crossAxisAlignment:
                                          CrossAxisAlignment.start,
                                      children: [
                                        for (var i = 0;
                                            i < _columns.length &&
                                                i < row.length;
                                            i++)
                                          Padding(
                                            padding: const EdgeInsets.only(
                                              bottom: 4,
                                            ),
                                            child: Row(
                                              crossAxisAlignment:
                                                  CrossAxisAlignment.start,
                                              children: [
                                                SizedBox(
                                                  width: 130,
                                                  child: Text(
                                                    _columns[i],
                                                    style: TextStyle(
                                                      fontSize: 12,
                                                      fontWeight:
                                                          FontWeight.w600,
                                                      color:
                                                          Colors.grey.shade700,
                                                    ),
                                                  ),
                                                ),
                                                Expanded(
                                                  child: Text(
                                                    '${row[i] ?? '—'}',
                                                    style: const TextStyle(
                                                      fontSize: 12,
                                                      fontWeight:
                                                          FontWeight.w500,
                                                    ),
                                                  ),
                                                ),
                                              ],
                                            ),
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
