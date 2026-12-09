import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/screens/service_request_status_screen.dart';

void main() {
  const requestId = '00000000-0000-4000-8000-000000000071';
  const quotationId = 'q-fix-1';

  final requests = <RequestOptions>[];
  var reportedStatus = 'quotation_submitted';
  var quotations = <Map<String, dynamic>>[];

  Map<String, dynamic> submittedQuotation() => {
    'id': quotationId,
    'version': 1,
    'status': 'submitted',
    'total_minor': 125000,
    'lines': [
      {
        'description': 'Diagnosis and parts',
        'quantity': 1,
        'amount_minor': 125000,
      },
    ],
    'payment_disclosure': 'Pay after the job is completed.',
  };

  setUpAll(() => apiClient.init(baseUrl: 'https://actions.test/api/v1'));

  setUp(() {
    requests.clear();
    reportedStatus = 'quotation_submitted';
    quotations = [submittedQuotation()];
    final dio = apiClient.dio;
    final savedInterceptors = List<Interceptor>.of(dio.interceptors);
    dio.interceptors
      ..clear()
      ..add(
        InterceptorsWrapper(
          onRequest: (options, handler) {
            requests.add(options);
            final path = options.path;
            Object data;
            if (options.method == 'GET' && path == '/requests/$requestId') {
              data = {
                'data': {'status': reportedStatus},
              };
            } else if (options.method == 'GET' &&
                path == '/requests/$requestId/quotations') {
              data = {'data': quotations};
            } else if (options.method == 'POST') {
              if (path.endsWith('/approve')) {
                reportedStatus = 'quotation_approved';
              } else if (path.endsWith('/reject')) {
                reportedStatus = 'quotation_rejected';
              } else if (path.endsWith('/reschedule')) {
                reportedStatus = 'rescheduled';
              } else if (path.endsWith('/support')) {
                reportedStatus = 'disputed';
              }
              data = {'data': <String, dynamic>{}};
            } else {
              data = {'data': <dynamic>[]};
            }
            handler.resolve(Response(requestOptions: options, data: data));
          },
        ),
      );
    addTearDown(() {
      dio.interceptors
        ..clear()
        ..addAll(savedInterceptors);
    });
  });

  Future<void> pumpStatus(WidgetTester tester, {required String status}) async {
    reportedStatus = status;
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(
      const ProviderScope(
        child: MaterialApp(
          home: ServiceRequestStatusScreen(requestId: requestId),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  Future<void> revealAndTap(WidgetTester tester, Finder finder) async {
    await tester.scrollUntilVisible(finder, 240);
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  testWidgets('customer approves a submitted quotation', (tester) async {
    await pumpStatus(tester, status: 'quotation_submitted');

    final approve = find.byKey(const Key('quotation_approve'));
    await tester.scrollUntilVisible(approve, 240);
    await tester.ensureVisible(approve);
    await tester.pumpAndSettle();

    expect(find.text('Quotation'), findsOneWidget);
    expect(find.text('Awaiting approval'), findsOneWidget);
    expect(find.text('₹1250'), findsAtLeastNWidgets(1));
    expect(find.text('Pay after the job is completed.'), findsOneWidget);

    await tester.tap(approve);
    await tester.pumpAndSettle();

    expect(find.text('Quotation approved.'), findsOneWidget);
    final posts = requests
        .where((request) => request.method == 'POST')
        .toList();
    expect(posts.map((request) => request.path), [
      '/quotations/$quotationId/approve',
    ]);
  });

  testWidgets('customer declines a quotation with a reason', (tester) async {
    await pumpStatus(tester, status: 'quotation_submitted');

    await revealAndTap(tester, find.byKey(const Key('quotation_reject')));
    expect(find.text('Decline quotation?'), findsOneWidget);

    await tester.enterText(
      find.byKey(const Key('quotation_reject_reason')),
      'Parts cost too high',
    );
    await tester.tap(find.byKey(const Key('quotation_reject_confirm')));
    await tester.pumpAndSettle();

    expect(find.text('Quotation declined.'), findsOneWidget);
    final post = requests.singleWhere((request) => request.method == 'POST');
    expect(post.path, '/quotations/$quotationId/reject');
    expect(post.data, {'reason': 'Parts cost too high'});
  });

  testWidgets('completed request submits a customer review', (tester) async {
    await pumpStatus(tester, status: 'completed');

    final heading = find.text('Confirm Completion');
    await tester.scrollUntilVisible(heading, 240);
    await tester.ensureVisible(heading);
    await tester.pumpAndSettle();
    expect(heading, findsOneWidget);

    await tester.tap(find.byKey(const Key('open_review')));
    await tester.pumpAndSettle();
    expect(find.textContaining('How was'), findsOneWidget);
    expect(find.byKey(const Key('review_star_4')), findsOneWidget);

    await tester.tap(find.byKey(const Key('review_star_4')));
    await tester.pump();
    await tester.enterText(
      find.byKey(const Key('review_comment')),
      'Quick and tidy work.',
    );
    await tester.tap(find.byKey(const Key('review_submit')));
    await tester.pumpAndSettle();

    expect(find.text('Thank you for your review.'), findsOneWidget);
    final post = requests.singleWhere((request) => request.method == 'POST');
    expect(post.path, '/requests/$requestId/review');
    final body = post.data as Map<String, dynamic>;
    expect(body['rating'], 4);
    expect(body['comment'], 'Quick and tidy work.');
  });

  testWidgets('completed request files a dispute', (tester) async {
    await pumpStatus(tester, status: 'completed');

    await revealAndTap(tester, find.byKey(const Key('open_support')));
    expect(find.text('Report a problem'), findsOneWidget);

    await tester.enterText(
      find.byKey(const Key('support_reason')),
      'Work was left unfinished.',
    );
    await tester.tap(find.byKey(const Key('support_dispute_toggle')));
    await tester.pump();
    expect(find.text('Submit dispute'), findsOneWidget);

    await tester.tap(find.byKey(const Key('support_submit')));
    await tester.pumpAndSettle();

    expect(find.text('Your dispute has been recorded.'), findsOneWidget);
    final post = requests.singleWhere((request) => request.method == 'POST');
    expect(post.path, '/requests/$requestId/support');
    final body = post.data as Map<String, dynamic>;
    expect(body['dispute'], isTrue);
    expect(body['reason'], 'Work was left unfinished.');
    expect(find.text('Dispute Open'), findsOneWidget);
  });

  testWidgets('customer proposes a new time without a slot', (tester) async {
    await pumpStatus(tester, status: 'requested');

    final reschedule = find.byKey(const Key('customer_reschedule'));
    expect(reschedule, findsOneWidget);
    await tester.tap(reschedule);
    await tester.pumpAndSettle();
    expect(find.text('Propose a new time'), findsOneWidget);

    await tester.tap(find.byKey(const Key('reschedule_pick_time')));
    await tester.pumpAndSettle();
    expect(find.byType(DatePickerDialog), findsOneWidget);
    await tester.tap(find.text('OK'));
    await tester.pumpAndSettle();
    expect(find.byType(TimePickerDialog), findsOneWidget);
    await tester.tap(find.text('OK'));
    await tester.pumpAndSettle();

    expect(
      find.text('New time proposed. Waiting for provider confirmation.'),
      findsOneWidget,
    );
    final post = requests.singleWhere((request) => request.method == 'POST');
    expect(post.path, '/requests/$requestId/reschedule');
    final body = post.data as Map<String, dynamic>;
    expect(body['requested_for'], isA<String>());
    expect(find.text('New Time Proposed'), findsAtLeastNWidgets(1));
    expect(
      find.byKey(const Key('customer_confirm_reschedule')),
      findsNothing,
      reason: 'customer-initiated proposals must not ask for confirmation',
    );
  });
}
