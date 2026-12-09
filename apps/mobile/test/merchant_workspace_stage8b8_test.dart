import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/screens/merchant_workspace_screen.dart';

const _reqId = 'req-8b8-1';
const _bizId = 'biz-8b8-1';

final requests = <RequestOptions>[];
var itemStatus = 'arrived';
var itemRef = '';
var itemQuoteMinor = 0;
var quoteMinor = 0;
var quotations = <Map<String, dynamic>>[];

Map<String, dynamic> quotationFixture(String status) => {
  'id': 'q-$status',
  'version': 1,
  'status': status,
  'total_minor': quoteMinor,
  'lines': [
    {
      'description': 'Diagnosis and parts',
      'quantity': 1,
      'unit_amount_minor': quoteMinor,
    },
  ],
  'payment_disclosure': 'Pay directly to the professional.',
};

Widget workspace({
  required WidgetTester tester,
  required _Fake8B8Notifier notifier,
}) {
  tester.view.physicalSize = const Size(1080, 2400);
  tester.view.devicePixelRatio = 2.0;
  addTearDown(tester.view.reset);
  return ProviderScope(
    overrides: [
      merchantProvider.overrideWith((ref) => notifier),
      merchantProfileProvider('')
          .overrideWith((ref) => _Fake8B8ProfileNotifier()),
      merchantAnalyticsProvider.overrideWith(
        (ref) => _Fake8B8AnalyticsNotifier(),
      ),
    ],
    child: const MaterialApp(home: MerchantWorkspaceScreen()),
  );
}

Future<void> openRequests(WidgetTester tester) async {
  await tester.scrollUntilVisible(
    find.byKey(const Key('merchant_view_requests')),
    300,
    scrollable: find.byType(Scrollable).first,
  );
  await tester.ensureVisible(find.byKey(const Key('merchant_view_requests')));
  await tester.tap(find.byKey(const Key('merchant_view_requests')));
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(() => apiClient.init(baseUrl: 'https://8b8.test/api/v1'));

  setUp(() {
    requests.clear();
    itemStatus = 'arrived';
    itemRef = '';
    itemQuoteMinor = 0;
    quoteMinor = 125000;
    quotations = [quotationFixture('submitted')];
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
            if (options.method == 'GET' &&
                path == '/requests/$_reqId/quotations') {
              data = {'data': quotations};
            } else if (options.method == 'GET' &&
                path == '/merchant/businesses/$_bizId/members') {
              data = {
                'data': {
                  'members': [
                    {
                      'id': 'member-1',
                      'user_id': 'user-tech-1',
                      'display_name': 'Ramesh Tech',
                      'phone_e164': '+919876543210',
                      'role': 'staff',
                    },
                  ],
                },
              };
            } else if (options.method == 'GET' && path == '/merchant/profile') {
              data = {
                'data': {'id': _bizId},
              };
            } else {
              data = {'data': <String, dynamic>{}};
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

  testWidgets(
    'request card shows ref/quote and stage actions record transitions',
    (tester) async {
      itemRef = 'GN-8B8-REF1';
      itemQuoteMinor = 125000;
      final notifier = _Fake8B8Notifier();
      await tester.pumpWidget(workspace(tester: tester, notifier: notifier));
      await tester.pumpAndSettle();
      await openRequests(tester);

      expect(find.text('Ref GN-8B8-REF1'), findsOneWidget);
      expect(find.textContaining('Total ₹1250'), findsOneWidget);
      expect(find.text('Inspection done'), findsOneWidget);

      await tester.ensureVisible(
        find.byKey(Key('merchant_inspect_request_$_reqId')),
      );
      await tester.tap(find.byKey(Key('merchant_inspect_request_$_reqId')));
      await tester.pumpAndSettle();
      expect(notifier.updates.length, 1);
      expect(notifier.updates.single.$1, _reqId);
      expect(notifier.updates.single.$2, 'inspection_completed');
    },
  );

  testWidgets('rescheduled request offers Accept new time to scheduled', (
    tester,
  ) async {
    itemStatus = 'rescheduled';
    final notifier = _Fake8B8Notifier();
    await tester.pumpWidget(workspace(tester: tester, notifier: notifier));
    await tester.pumpAndSettle();
    await openRequests(tester);

    expect(find.text('Accept new time'), findsOneWidget);
    await tester.ensureVisible(
      find.byKey(Key('merchant_accept_reschedule_request_$_reqId')),
    );
    await tester.tap(
      find.byKey(Key('merchant_accept_reschedule_request_$_reqId')),
    );
    await tester.pumpAndSettle();
    expect(notifier.updates.length, 1);
    expect(notifier.updates.single.$1, _reqId);
    expect(notifier.updates.single.$2, 'scheduled');
  });

  testWidgets('quotation sheet submits a quotation', (tester) async {
    itemStatus = 'inspection_completed';
    quotations = <Map<String, dynamic>>[];
    final notifier = _Fake8B8Notifier();
    await tester.pumpWidget(workspace(tester: tester, notifier: notifier));
    await tester.pumpAndSettle();
    await openRequests(tester);
    await tester.tap(find.byKey(Key('merchant_quotation_request_$_reqId')));
    await tester.pumpAndSettle();

    expect(find.textContaining('Service quotation'), findsOneWidget);
    await tester.enterText(
      find.widgetWithText(TextFormField, 'Description'),
      'Fan service',
    );
    final quantity = find.widgetWithText(TextFormField, 'Qty');
    final amount = find.widgetWithText(TextFormField, '₹/unit');
    await tester.enterText(quantity, '1');
    await tester.enterText(amount, '125000');
    await tester.pump();
    await tester.ensureVisible(find.byKey(const Key('quotation_submit')));
    await tester.tap(find.byKey(const Key('quotation_submit')));
    await tester.pumpAndSettle();

    final created = requests.where(
      (r) => r.method == 'POST' && r.path == '/requests/$_reqId/quotations',
    );
    expect(created.length, 1);
    expect(created.single.data['submit'], isTrue);
    final lines = created.single.data['lines'] as List;
    expect(lines.single['description'], 'Fan service');
    expect(lines.single['unit_amount_minor'], 125000);
    expect(find.textContaining('Service quotation'), findsNothing);
  });

  testWidgets('completion sheet opens for an in-progress request', (
    tester,
  ) async {
    itemStatus = 'in_progress';
    final notifier = _Fake8B8Notifier();
    await tester.pumpWidget(workspace(tester: tester, notifier: notifier));
    await tester.pumpAndSettle();
    await openRequests(tester);
    await tester.ensureVisible(
      find.byKey(Key('merchant_complete_request_$_reqId')),
    );
    await tester.tap(find.byKey(Key('merchant_complete_request_$_reqId')));
    await tester.pumpAndSettle();

    expect(find.textContaining('Completion evidence'), findsOneWidget);
    expect(find.text('Add photos from gallery'), findsOneWidget);
    expect(find.byKey(const Key('merchant_add_evidence')), findsOneWidget);
    expect(find.byKey(const Key('merchant_confirm_complete')), findsOneWidget);

    final confirm = tester.widget<FilledButton>(
      find.byKey(const Key('merchant_confirm_complete')),
    );
    expect(confirm.onPressed, isNull);

    await tester.drag(find.byType(BottomSheet), const Offset(0, 300));
    await tester.pumpAndSettle();
  });

  testWidgets('technician sheet assigns a team member', (tester) async {
    itemStatus = 'accepted';
    quotations = <Map<String, dynamic>>[];
    final notifier = _Fake8B8Notifier();
    await tester.pumpWidget(workspace(tester: tester, notifier: notifier));
    await tester.pumpAndSettle();
    await openRequests(tester);
    await tester.ensureVisible(
      find.byKey(Key('merchant_assign_technician_$_reqId')),
    );
    await tester.tap(find.byKey(Key('merchant_assign_technician_$_reqId')));
    await tester.pumpAndSettle();

    expect(find.text('Ramesh Tech'), findsOneWidget);
    await tester.ensureVisible(
      find.byKey(const Key('technician_assign_user-tech-1')),
    );
    await tester.tap(find.byKey(const Key('technician_assign_user-tech-1')));
    await tester.pumpAndSettle();

    final assigned = requests.where(
      (r) =>
          r.method == 'POST' && r.path == '/merchant/requests/$_reqId/assign',
    );
    expect(assigned.length, 1);
    expect(assigned.single.data['member_id'], 'user-tech-1');
  });
}

class _Fake8B8Notifier extends MerchantNotifier {
  final List<(String, String)> updates = [];

  @override
  Future<void> loadRequests() async {
    state = state.copyWith(
      items: [
        MerchantServiceRequest(
          id: _reqId,
          customerName: 'QA customer',
          customerPhone: '+919876543210',
          serviceName: 'Fan repair',
          description: 'Service details',
          status: itemStatus,
          createdAt: '2026-11-04T08:00:00Z',
          updatedAt: '2026-11-04T08:00:00Z',
          referenceCode: itemRef.isEmpty ? null : itemRef,
          quotationTotalMinor: itemQuoteMinor,
        ),
      ],
      isLoading: false,
    );
  }

  @override
  Future<bool> updateRequestStatus(String requestId, String status) async {
    updates.add((requestId, status));
    itemStatus = status;
    state = state.copyWith(
      items: [
        ...state.items.map(
          (r) => r.id == requestId ? r.copyWith(status: status) : r,
        ),
      ],
      isLoading: false,
    );
    return true;
  }
}

class _Fake8B8ProfileNotifier extends MerchantProfileNotifier {
  _Fake8B8ProfileNotifier() : super('') {
    state = state.copyWith(
      profile: {
        'id': _bizId,
        'name': 'QA Services',
        'description': 'Sample profile for workspace UI tests.',
        'address_text': 'Market Road',
        'city': 'Cuttack',
        'category_slug': 'plumbing',
        'phone_e164': '+919876543210',
        'cover_photo_url': '',
        'status': 'approved',
        'verification_status': 'unverified',
        'can_edit_profile': true,
      },
    );
  }

  @override
  Future<void> load() async {
    state = state.copyWith(isLoading: false);
  }

  @override
  Future<bool> update(Map<String, dynamic> updates) async => true;
}

class _Fake8B8AnalyticsNotifier extends MerchantAnalyticsNotifier {
  @override
  Future<void> load() async {
    state = const MerchantAnalyticsState(
      profileViews30d: 7,
      productCatalogViews30d: 3,
    );
  }
}
