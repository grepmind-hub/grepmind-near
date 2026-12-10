import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/screens/business_detail_screen.dart';
import 'package:grepmind_mobile/core/screens/universal_search_screen.dart';

void main() {
  final requests = <RequestOptions>[];

  setUpAll(() => apiClient.init(baseUrl: 'https://search.test/api/v1'));

  setUp(() {
    requests.clear();
    final dio = apiClient.dio;
    final saved = List<Interceptor>.of(dio.interceptors);
    dio.interceptors
      ..clear()
      ..add(
        InterceptorsWrapper(
          onRequest: (options, handler) {
            requests.add(options);
            final path = options.path;
            Object data;
            if (path == '/search/suggestions') {
              data = {
                'data': [
                  {'text': 'Air Conditioner', 'kind': 'product'},
                  {'text': 'AC General Service', 'kind': 'service'},
                  {'text': 'conditioner', 'kind': 'recent'},
                ],
              };
            } else if (path == '/search') {
              data = {
                'data': {
                  'businesses': [
                    {
                      'id': 'biz-1',
                      'name': 'CoolCare Electronics',
                      'category_slug': 'electronics',
                      'city': 'Jajpur',
                      'locality': 'Chhatia',
                      'image_url': '',
                      'verified': true,
                      'is_open_now': true,
                    },
                  ],
                  'products': [
                    {
                      'id': 'prod-1',
                      'name': 'Air Conditioner 1.5 Ton',
                      'price': '45990',
                      'currency': 'INR',
                      'image_url': '',
                      'business_id': 'biz-1',
                      'business_name': 'CoolCare Electronics',
                    },
                  ],
                  'services': [
                    {
                      'id': 'svc-1',
                      'name': 'AC General Service',
                      'service_category_slug': 'ac_repair',
                      'pricing_model': 'fixed',
                      'image_url': '',
                      'business_id': 'biz-1',
                      'business_name': 'CoolCare Electronics',
                    },
                  ],
                  'doctors': <dynamic>[],
                },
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
        ..addAll(saved);
    });
  });

  Future<void> pumpSearch(WidgetTester tester, {String? initialQuery}) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.0;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          appLocationProvider.overrideWith((ref) => _FakeLocationNotifier()),
        ],
        child: MaterialApp(
          home: UniversalSearchScreen(initialQuery: initialQuery),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('shows recents and suggestions before typing', (tester) async {
    await pumpSearch(tester);
    expect(find.text('Recent searches'), findsOneWidget);
    expect(find.text('conditioner'), findsOneWidget);
    expect(find.text('Suggested'), findsOneWidget);
    expect(find.text('Air Conditioner'), findsOneWidget);
  });

  testWidgets('submit shows grouped results and filter chips', (tester) async {
    await pumpSearch(tester, initialQuery: 'conditioner');
    await tester.pumpAndSettle();

    expect(find.text('Products'), findsWidgets);
    expect(find.text('Air Conditioner 1.5 Ton'), findsOneWidget);
    expect(find.text('AC General Service'), findsOneWidget);
    expect(find.text('CoolCare Electronics'), findsWidgets);
    expect(find.byKey(const Key('universal_filter_products')), findsOneWidget);
    await tester.drag(
      find.byType(ListView).first,
      const Offset(-300, 0),
    );
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('universal_filter_doctors')), findsOneWidget);

    final posted = requests.where((r) => r.path == '/search');
    expect(posted.length, 1);
  });

  testWidgets('tapping a business result opens business detail', (
    tester,
  ) async {
    await pumpSearch(tester, initialQuery: 'conditioner');
    await tester.tap(
      find.byKey(const Key('universal_result_businesses_biz-1')),
    );
    await tester.pumpAndSettle();
    expect(find.byType(BusinessDetailScreen), findsOneWidget);
  });

  testWidgets('typing debounces into suggestions without searching', (
    tester,
  ) async {
    await pumpSearch(tester);
    requests.clear();
    await tester.enterText(
      find.byKey(const Key('universal_search_field')),
      'cond',
    );
    // Before debounce fires: no suggestion request yet.
    await tester.pump(const Duration(milliseconds: 100));
    expect(requests.where((r) => r.path == '/search/suggestions').length, 0);
    await tester.pump(const Duration(milliseconds: 400));
    await tester.pumpAndSettle();
    expect(
      requests.where((r) => r.path == '/search/suggestions').length,
      greaterThanOrEqualTo(1),
    );
    expect(find.text('Suggested'), findsOneWidget);
  });
}

class _FakeLocationNotifier extends LocationNotifier {
  _FakeLocationNotifier() {
    state = const AppLocation(
      cityName: 'Jajpur',
      localityName: 'Chhatia',
      latitude: 20.6277,
      longitude: 86.0464,
    );
  }
}
