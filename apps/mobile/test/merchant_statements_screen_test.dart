import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/screens/merchant_statements_screen.dart';

void main() {
  setUpAll(() => apiClient.init());

  testWidgets(
    'MerchantStatementsScreen loads payables, switches to settlements, and handles retry',
    (tester) async {
      final requestedTypes = <String?>[];
      var shouldFail = true;

      apiClient.dio.interceptors.clear();
      apiClient.dio.interceptors.add(
        InterceptorsWrapper(
          onRequest: (options, handler) {
            if (options.path ==
                '/merchant/businesses/biz-1/finance/reports/rows') {
              final type = options.queryParameters['type']?.toString();
              requestedTypes.add(type);
              if (shouldFail) {
                shouldFail = false;
                handler.reject(
                  DioException(
                    requestOptions: options,
                    type: DioExceptionType.badResponse,
                  ),
                );
                return;
              }
              handler.resolve(
                Response(
                  requestOptions: options,
                  statusCode: 200,
                  data: {
                    'data': {
                      'columns': ['Order', 'Net Payable'],
                      'rows': [
                        [
                          type == 'merchant_settlements'
                              ? 'BATCH-001'
                              : 'GN-62DD2476',
                          '₹168.52',
                        ],
                      ],
                    },
                  },
                ),
              );
              return;
            }
            handler.next(options);
          },
        ),
      );

      await tester.pumpWidget(
        const MaterialApp(
          home: MerchantStatementsScreen(
            businessId: 'biz-1',
            businessName: 'Test Store',
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Could not load read-only statement.'), findsOneWidget);
      await tester.tap(find.text('Retry'));
      await tester.pumpAndSettle();

      expect(find.text('GN-62DD2476'), findsOneWidget);
      expect(find.text('₹168.52'), findsOneWidget);

      await tester.tap(find.text('Settlements'));
      await tester.pumpAndSettle();

      expect(find.text('BATCH-001'), findsOneWidget);
      expect(requestedTypes, [
        'merchant_payables',
        'merchant_payables',
        'merchant_settlements',
      ]);
    },
  );
}
