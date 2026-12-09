import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/screens/local_services_hub_screen.dart';
import 'package:grepmind_mobile/core/screens/service_detail_screen.dart';
import 'package:grepmind_mobile/core/screens/service_request_screen.dart';

void main() {
  setUpAll(() {
    apiClient.init();
    apiClient.dio.interceptors.clear();
    apiClient.dio.interceptors.add(
      InterceptorsWrapper(
        onRequest: (request, handler) {
          final path = request.uri.path;
          if (path.endsWith('/services/categories')) {
            handler.resolve(
              Response(
                requestOptions: request,
                statusCode: 200,
                data: {
                  'data': [
                    {
                      'id': '1',
                      'slug': 'electrician',
                      'name': 'Electrician',
                      'service_modes': ['doorstep'],
                      'pricing_models': ['fixed'],
                      'is_active': true,
                    },
                    {
                      'id': '2',
                      'slug': 'plumber',
                      'name': 'Plumber',
                      'service_modes': ['doorstep'],
                      'pricing_models': ['visit_charge'],
                      'is_active': true,
                    },
                  ],
                },
              ),
            );
            return;
          }
          if (path.endsWith('/services')) {
            handler.resolve(
              Response(
                requestOptions: request,
                statusCode: 200,
                data: {
                  'data': [
                    {
                      'id': 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
                      'business_id': '77777777-7777-7777-7777-777777777777',
                      'name': 'Fan installation',
                      'description': 'Ceiling fan install and testing',
                      'indicative_price_min': 249,
                      'indicative_price_max': 249,
                      'pricing_model': 'fixed',
                      'service_mode': 'doorstep',
                      'duration_mins': 45,
                      'currency': 'INR',
                      'is_active': true,
                    },
                    {
                      'id': 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
                      'business_id': '77777777-7777-7777-7777-777777777777',
                      'name': 'House wiring',
                      'description': 'Full house wiring check',
                      'pricing_model': 'quotation',
                      'currency': 'INR',
                      'is_active': true,
                    },
                  ],
                },
              ),
            );
            return;
          }
          if (path.endsWith(
            '/businesses/77777777-7777-7777-7777-777777777777',
          )) {
            handler.resolve(
              Response(
                requestOptions: request,
                statusCode: 200,
                data: {
                  'data': {
                    'id': '77777777-7777-7777-7777-777777777777',
                    'name': 'QA Electrical Services',
                    'category_slug': 'services',
                    'category_name': 'Electrician',
                    'status': 'approved',
                    'verification_status': 'verified',
                    'address_text': 'Chhatia',
                    'locality': 'Chhatia',
                    'city': 'Jajpur',
                  },
                },
              ),
            );
            return;
          }
          if (path.endsWith('/businesses') || path.contains('/businesses/')) {
            handler.resolve(
              Response(
                requestOptions: request,
                statusCode: 200,
                data: {
                  'data': [
                    {
                      'id': '77777777-7777-7777-7777-777777777777',
                      'name': 'QA Electrical Services',
                      'category_slug': 'services',
                      'category_name': 'Electrician',
                      'status': 'approved',
                      'verification_status': 'verified',
                      'address_text': 'Chhatia',
                      'locality': 'Chhatia',
                      'city': 'Jajpur',
                    },
                  ],
                },
              ),
            );
            return;
          }
          handler.resolve(
            Response(
              requestOptions: request,
              statusCode: 200,
              data: {'data': <dynamic>[], 'meta': {}},
            ),
          );
        },
      ),
    );
  });

  const dummyBiz = Business(
    id: '77777777-7777-7777-7777-777777777777',
    name: 'QA Electrical Services',
    categorySlug: 'services',
    status: 'approved',
    verificationStatus: 'verified',
    addressText: 'Chhatia Main Road',
    locality: 'Chhatia',
    city: 'Jajpur',
  );

  const dummyService = Service(
    id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
    businessId: '77777777-7777-7777-7777-777777777777',
    name: 'Fan installation',
    description: 'Ceiling fan install and testing',
    indicativePriceMin: 249,
    indicativePriceMax: 249,
    pricingModel: 'fixed',
    serviceMode: 'doorstep',
    durationMins: 45,
  );

  testWidgets('LocalServicesHubScreen renders categories and professionals', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.625;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      const ProviderScope(child: MaterialApp(home: LocalServicesHubScreen())),
    );
    await tester.pumpAndSettle();

    expect(find.text('Local Services'), findsOneWidget);
    expect(find.text('Popular services'), findsOneWidget);
    expect(find.text('Professionals near you'), findsOneWidget);
    expect(find.text('Electrician'), findsWidgets);
    expect(find.text('Plumber'), findsWidgets);
    expect(find.text('QA Electrical Services'), findsOneWidget);
    expect(find.byKey(const Key('trade_electrician')), findsOneWidget);
  });

  testWidgets('ServiceDetailScreen shows pricing model and CTAs', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.625;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      const ProviderScope(
        child: MaterialApp(
          home: ServiceDetailScreen(business: dummyBiz, service: dummyService),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Fan installation'), findsOneWidget);
    expect(find.text('QA Electrical Services'), findsWidgets);
    expect(find.text('₹249'), findsOneWidget);
    expect(find.text('Fixed price'), findsOneWidget);
    expect(find.text('Doorstep'), findsOneWidget);
    expect(find.text('Request service'), findsOneWidget);
    expect(find.text('Book'), findsOneWidget);
    expect(find.text('Ceiling fan install and testing'), findsOneWidget);
  });

  testWidgets('ServiceDetailScreen quotation service shows Get quotation CTA', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.625;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    const quoteService = Service(
      id: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
      businessId: '77777777-7777-7777-7777-777777777777',
      name: 'House wiring',
      pricingModel: 'quotation',
    );

    await tester.pumpWidget(
      const ProviderScope(
        child: MaterialApp(
          home: ServiceDetailScreen(business: dummyBiz, service: quoteService),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Get quotation'), findsOneWidget);
    expect(find.text('Custom quotation'), findsOneWidget);
    expect(find.textContaining('itemised quotation'), findsOneWidget);
  });

  testWidgets('ServiceRequestScreen review flow shows summary before submit', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.625;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      const ProviderScope(
        child: MaterialApp(
          home: ServiceRequestScreen(
            businessId: '77777777-7777-7777-7777-777777777777',
            businessName: 'QA Electrical Services',
            initialServiceId: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
            initialServiceName: 'Fan installation',
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Describe your problem'), findsOneWidget);
    expect(find.text('Service address'), findsOneWidget);
    expect(find.text('Problem photographs'), findsOneWidget);
    expect(
      find.textContaining('Pay directly to the professional'),
      findsOneWidget,
    );

    // Empty description → snackbar, stay on form
    await tester.ensureVisible(find.byKey(const Key('service_request_cta')));
    await tester.tap(find.byKey(const Key('service_request_cta')));
    await tester.pumpAndSettle();
    expect(find.text('Please describe your request'), findsOneWidget);
    expect(find.text('Review your request'), findsNothing);

    // Fill description → continue to review
    await tester.enterText(
      find.byKey(const Key('service_request_description')),
      'Fan wobbles and makes noise',
    );
    await tester.ensureVisible(find.byKey(const Key('service_request_cta')));
    await tester.tap(find.byKey(const Key('service_request_cta')));
    await tester.pumpAndSettle();

    expect(find.text('Review your request'), findsOneWidget);
    expect(find.text('Fan wobbles and makes noise'), findsOneWidget);
    expect(find.text('QA Electrical Services'), findsWidgets);
    expect(find.text('Submit request'), findsOneWidget);

    // Back returns to form
    await tester.tap(find.byIcon(Icons.arrow_back_rounded));
    await tester.pumpAndSettle();
    expect(find.text('Review your request'), findsNothing);
    expect(find.byKey(const Key('service_request_cta')), findsOneWidget);
  });

  test('Service model parses Phase 8B pricing fields', () {
    const svc = Service(
      id: 'x',
      businessId: 'b',
      name: 'AC service',
      priceMinor: 49900,
      pricingModel: 'fixed',
      priceType: 'starting_from',
      serviceMode: 'doorstep',
      durationMins: 60,
      exclusions: 'Gas refill extra',
      urgentAvailable: true,
      serviceCategorySlug: 'ac_repair',
    );
    expect(svc.priceText, '₹499');
    expect(svc.pricingModelLabel, 'Fixed price');
    expect(svc.isQuotationBased, isFalse);
    expect(svc.durationMins, 60);
    expect(svc.urgentAvailable, isTrue);
    expect(svc.serviceCategorySlug, 'ac_repair');

    const jsonSvc = Service(
      id: 'q',
      businessId: 'b',
      name: 'Painting',
      pricingModel: 'quotation',
    );
    expect(jsonSvc.isQuotationBased, isTrue);
    expect(jsonSvc.pricingModelLabel, 'Custom quotation');
    expect(jsonSvc.priceText, 'Price on request');

    final fromJson = Service.fromJson(const {
      'id': 'y',
      'business_id': 'b',
      'name': 'Painting job',
      'price_minor': 15000,
      'pricing_model': 'visit_charge',
      'is_active': true,
    });
    expect(fromJson.priceText, '₹150');
    expect(fromJson.pricingModelLabel, 'Visit charge');
  });
}
