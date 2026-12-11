import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/models/customer_order.dart';

void main() {
  test('server summary preserves unknown amounts and localizes status', () {
    final summary = CustomerPaymentSummary.fromJson({
      'method': 'cash_on_delivery',
      'customer_status': 'under_review',
      'amount_due_minor': 20500,
      'amount_collected_minor': null,
      'outstanding_minor': null,
      'currency': 'INR',
    });
    expect(summary.amountCollectedMinor, isNull);
    expect(summary.outstandingMinor, isNull);
    expect(summary.label('en'), 'Payment under review');
    expect(summary.label('or'), 'ପେମେଣ୍ଟ ଯାଞ୍ଚ ଚାଲିଛି');
  });
  test('unknown server status fails closed', () {
    final summary = CustomerPaymentSummary.fromJson({
      'customer_status': 'future_value',
    });
    expect(summary.label('en'), 'Payment confirmation pending');
  });
}
