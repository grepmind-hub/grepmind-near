import 'dart:io';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:path_provider/path_provider.dart';
import 'package:share_plus/share_plus.dart';

class BillingDocument {
  const BillingDocument({
    required this.id,
    required this.orderId,
    required this.documentNumber,
    required this.documentType,
    required this.issuerType,
    required this.supplierLegalName,
    required this.grandTotalMinor,
    required this.totalTaxMinor,
    required this.financialYear,
    required this.status,
    required this.pdfStatus,
    required this.isSyntheticQa,
    required this.issuedAt,
  });

  final String id;
  final String orderId;
  final String documentNumber;
  final String documentType;
  final String issuerType;
  final String supplierLegalName;
  final int grandTotalMinor;
  final int totalTaxMinor;
  final String financialYear;
  final String status;
  final String pdfStatus;
  final bool isSyntheticQa;
  final String issuedAt;

  factory BillingDocument.fromJson(Map<String, dynamic> json) {
    return BillingDocument(
      id: (json['id'] ?? '').toString(),
      orderId: (json['order_id'] ?? '').toString(),
      documentNumber: (json['document_number'] ?? '').toString(),
      documentType: (json['document_type'] ?? '').toString(),
      issuerType: (json['issuer_type'] ?? '').toString(),
      supplierLegalName: (json['supplier_legal_name'] ?? '').toString(),
      grandTotalMinor: (json['grand_total_minor'] as num?)?.toInt() ?? 0,
      totalTaxMinor: (json['total_tax_minor'] as num?)?.toInt() ?? 0,
      financialYear: (json['financial_year'] ?? '').toString(),
      status: (json['status'] ?? '').toString(),
      pdfStatus: (json['pdf_status'] ?? 'pending').toString(),
      isSyntheticQa: json['is_synthetic_qa'] == true,
      issuedAt: (json['issued_at'] ?? '').toString(),
    );
  }

  String get displayType {
    switch (documentType) {
      case 'tax_invoice':
        return 'Tax Invoice';
      case 'bill_of_supply':
        return 'Bill of Supply';
      case 'commercial_bill':
        return 'Commercial Bill';
      case 'credit_note':
        return 'Credit Note';
      default:
        return documentType;
    }
  }
}

class BillingDocumentService {
  BillingDocumentService(this._dio);

  final Dio _dio;
  static const int maxPdfBytes = 15 * 1024 * 1024;

  static String sanitizeFilename(String raw) {
    final clean = raw.replaceAll(RegExp(r'[^A-Za-z0-9._-]'), '_');
    return clean.isEmpty ? 'billing_document.pdf' : '$clean.pdf';
  }

  static bool isValidPdfBytes(Uint8List bytes) {
    if (bytes.length < 5 || bytes.length > maxPdfBytes) return false;
    return bytes[0] == 0x25 &&
        bytes[1] == 0x50 &&
        bytes[2] == 0x44 &&
        bytes[3] == 0x46 &&
        bytes[4] == 0x2D;
  }

  Future<Uint8List> fetchPdfBytes(String path) async {
    final res = await _dio.get<List<int>>(
      path,
      options: Options(responseType: ResponseType.bytes),
    );
    if (res.statusCode != 200 || res.data == null) {
      throw DioException(
        requestOptions: res.requestOptions,
        response: res,
        message: 'Failed to load PDF (HTTP ${res.statusCode ?? 'unknown'})',
      );
    }
    final contentType = (res.headers.value('content-type') ?? '').toLowerCase();
    if (contentType.isNotEmpty && !contentType.contains('application/pdf')) {
      throw const FormatException('Invalid content type: expected application/pdf');
    }
    final bytes = Uint8List.fromList(res.data!);
    if (!isValidPdfBytes(bytes)) {
      throw const FormatException('Invalid PDF signature or file size');
    }
    return bytes;
  }

  Future<File> writeTempPdf(String documentNumber, Uint8List bytes) async {
    final dir = await getTemporaryDirectory();
    final cacheDir = Directory('${dir.path}/billing_pdfs');
    if (!await cacheDir.exists()) {
      await cacheDir.create(recursive: true);
    }
    final file = File('${cacheDir.path}/${sanitizeFilename(documentNumber)}');
    await file.writeAsBytes(bytes, flush: true);
    return file;
  }

  Future<void> sharePdf(String documentNumber, Uint8List bytes) async {
    final file = await writeTempPdf(documentNumber, bytes);
    await Share.shareXFiles(
      [XFile(file.path, mimeType: 'application/pdf')],
      subject: documentNumber,
    );
  }

  static Future<void> clearTempCache() async {
    try {
      final dir = await getTemporaryDirectory();
      final cacheDir = Directory('${dir.path}/billing_pdfs');
      if (await cacheDir.exists()) {
        await cacheDir.delete(recursive: true);
      }
    } catch (_) {}
  }
}
