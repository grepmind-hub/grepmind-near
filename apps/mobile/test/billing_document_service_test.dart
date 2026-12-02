import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/services/billing_document_service.dart';

class _FakeAdapter implements HttpClientAdapter {
  _FakeAdapter(this._handler);
  final ResponseBody Function(RequestOptions options) _handler;

  @override
  void close({bool force = false}) {}

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    return _handler(options);
  }
}

void main() {
  test('BillingDocument.fromJson parses tax invoice and credit note', () {
    final inv = BillingDocument.fromJson({
      'id': 'doc-1',
      'order_id': 'ord-1',
      'document_number': 'MRC-INV/2026-27/000001',
      'document_type': 'tax_invoice',
      'issuer_type': 'merchant',
      'supplier_legal_name': 'Abashyaka QA Grocery',
      'grand_total_minor': 18000,
      'total_tax_minor': 857,
      'financial_year': '2026-27',
      'status': 'issued',
      'pdf_status': 'generated',
      'is_synthetic_qa': true,
      'issued_at': '2026-12-02T12:00:00Z',
    });
    expect(inv.displayType, 'Tax Invoice');
    expect(inv.isSyntheticQa, isTrue);
    expect(inv.grandTotalMinor, 18000);

    final cn = BillingDocument.fromJson({'document_type': 'credit_note'});
    expect(cn.displayType, 'Credit Note');
  });

  test('sanitizeFilename strips slashes and unsafe characters', () {
    expect(
      BillingDocumentService.sanitizeFilename('MRC-INV/2026-27/000001'),
      'MRC-INV_2026-27_000001.pdf',
    );
  });

  test('isValidPdfBytes validates %PDF- header and rejects invalid bytes', () {
    expect(
      BillingDocumentService.isValidPdfBytes(
        Uint8List.fromList([0x25, 0x50, 0x44, 0x46, 0x2D, 0x31, 0x2E, 0x34]),
      ),
      isTrue,
    );
    expect(
      BillingDocumentService.isValidPdfBytes(Uint8List.fromList([1, 2, 3, 4])),
      isFalse,
    );
  });

  test('fetchPdfBytes succeeds on valid PDF and rejects invalid MIME', () async {
    final dio = Dio();
    dio.httpClientAdapter = _FakeAdapter(
      (_) => ResponseBody.fromBytes(
        [0x25, 0x50, 0x44, 0x46, 0x2D, 0x31, 0x2E, 0x34],
        200,
        headers: {
          Headers.contentTypeHeader: ['application/pdf'],
        },
      ),
    );
    final svc = BillingDocumentService(dio);
    final bytes = await svc.fetchPdfBytes('/billing/documents/doc-1/pdf');
    expect(bytes.length, 8);

    dio.httpClientAdapter = _FakeAdapter(
      (_) => ResponseBody.fromString(
        '<html>bad</html>',
        200,
        headers: {
          Headers.contentTypeHeader: ['text/html'],
        },
      ),
    );
    expect(
      () => svc.fetchPdfBytes('/billing/documents/doc-1/pdf'),
      throwsFormatException,
    );
  });
}
