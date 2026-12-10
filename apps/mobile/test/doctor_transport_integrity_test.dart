import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/home_feed_provider.dart';
import 'package:grepmind_mobile/core/screens/doctor_directory_screen.dart';
import 'package:grepmind_mobile/core/screens/home_screen.dart';
import 'package:grepmind_mobile/core/screens/local_transport_screen.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_palette.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';

class _QuietCategoriesNotifier extends CategoriesNotifier {
  @override
  Future<void> load() async {}
}

void main() {
  setUpAll(() => apiClient.init());
  setUp(() => apiClient.dio.interceptors.clear());

  group('Doctor & Medical Facility Integrity Tests (Phase 01F.1)', () {
    testWidgets(
      'DoctorDirectoryScreen renders truthful empty state when no facilities exist',
      (tester) async {
        apiClient.dio.interceptors.add(
          InterceptorsWrapper(
            onRequest: (request, handler) {
              if (request.path == '/healthcare/specializations') {
                handler.resolve(
                  Response(
                    requestOptions: request,
                    statusCode: 200,
                    data: {'data': <dynamic>[]},
                  ),
                );
                return;
              }
              if (request.path == '/healthcare/doctors') {
                handler.resolve(
                  Response(
                    requestOptions: request,
                    statusCode: 200,
                    data: {'data': <dynamic>[]},
                  ),
                );
                return;
              }
              handler.next(request);
            },
          ),
        );

        await tester.pumpWidget(
          const ProviderScope(
            child: MaterialApp(home: DoctorDirectoryScreen()),
          ),
        );
        await tester.pumpAndSettle();

        // Verified Phase 8A heading & truthful empty state
        expect(find.text('Doctors Near You'), findsOneWidget);
        expect(
          find.text('No verified doctors found for this filter.'),
          findsOneWidget,
        );

        // Verifies zero fictional doctor profiles
        expect(find.text('Dr. Visiting Consultant'), findsNothing);
        expect(find.textContaining('Qualification · Specialty'), findsNothing);
        expect(find.text('Concept'), findsNothing);
      },
    );

    testWidgets(
      'DoctorDirectoryScreen displays genuine verified doctor data and separates unverified claims',
      (tester) async {
        apiClient.dio.interceptors.add(
          InterceptorsWrapper(
            onRequest: (request, handler) {
              if (request.path == '/healthcare/specializations') {
                handler.resolve(
                  Response(
                    requestOptions: request,
                    statusCode: 200,
                    data: {'data': <dynamic>[]},
                  ),
                );
                return;
              }
              if (request.path == '/healthcare/doctors') {
                handler.resolve(
                  Response(
                    requestOptions: request,
                    statusCode: 200,
                    data: {
                      'data': [
                        {
                          'id': '11111111-1111-1111-1111-111111111111',
                          'full_name': 'Dr. A. Mohanty',
                          'qualifications': 'MBBS, MD',
                          'specialization_name_en': 'General Physician',
                          'specialization_name_or': 'ସାଧାରଣ ଚିକିତ୍ସକ',
                          'location_count': 2,
                          'next_slot_local_label': 'Mon 7 Dec, 5:00 PM',
                        },
                      ],
                    },
                  ),
                );
                return;
              }
              handler.next(request);
            },
          ),
        );

        await tester.pumpWidget(
          const ProviderScope(
            child: MaterialApp(home: DoctorDirectoryScreen()),
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('Dr. A. Mohanty'), findsOneWidget);
        expect(
          find.text('General Physician · MBBS, MD'),
          findsOneWidget,
        );
        expect(find.text('Next: Mon 7 Dec, 5:00 PM'), findsOneWidget);
        expect(find.text('Dr. Visiting Consultant'), findsNothing);
      },
    );

    testWidgets('DoctorDirectoryScreen honors dark mode surfaces', (
      tester,
    ) async {
      apiClient.dio.interceptors.add(
        InterceptorsWrapper(
          onRequest: (request, handler) {
            if (request.path == '/healthcare/specializations') {
              handler.resolve(
                Response(
                  requestOptions: request,
                  statusCode: 200,
                  data: {
                    'data': [
                      {
                        'id': 'spec-1',
                        'slug': 'general_physician',
                        'name_en': 'General Physician',
                        'name_or': 'ସାଧାରଣ ଚିକିତ୍ସକ',
                        'icon_key': 'general',
                      },
                    ],
                  },
                ),
              );
              return;
            }
            if (request.path == '/healthcare/doctors') {
              handler.resolve(
                Response(
                  requestOptions: request,
                  statusCode: 200,
                  data: {
                    'data': [
                      {
                        'id': '11111111-1111-1111-1111-111111111111',
                        'full_name': 'Dr. A. Mohanty',
                        'qualifications': 'MBBS, MD',
                        'specialization_name_en': 'General Physician',
                        'specialization_name_or': 'ସାଧାରଣ ଚିକିତ୍ସକ',
                        'location_count': 1,
                        'next_slot_local_label': 'Mon 7 Dec, 5:00 PM',
                      },
                    ],
                  },
                ),
              );
              return;
            }
            handler.next(request);
          },
        ),
      );

      await tester.pumpWidget(
        ProviderScope(
          child: Builder(
            builder: (context) => MaterialApp(
              theme: AppTheme.lightTheme(context),
              darkTheme: AppTheme.darkTheme(context),
              themeMode: ThemeMode.dark,
              home: const DoctorDirectoryScreen(),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      final scaffold = tester.widget<Scaffold>(find.byType(Scaffold));
      expect(scaffold.backgroundColor, AbashyakaPalette.dark.canvas);
      expect(find.text('Dr. A. Mohanty'), findsOneWidget);
      // Doctor name renders in the dark palette's primary text color.
      final nameWidget = tester.widget<Text>(find.text('Dr. A. Mohanty'));
      expect(
        nameWidget.style?.color,
        AbashyakaPalette.dark.textPrimary,
      );
      expect(tester.takeException(), isNull);
    });
  });

  group('Local Transport Integrity Tests (Phase 01F.1)', () {
    testWidgets(
      'LocalTransportScreen excludes repair garages and renders honest empty state',
      (tester) async {
        apiClient.dio.interceptors.add(
          InterceptorsWrapper(
            onRequest: (request, handler) {
              if (request.path == '/businesses' &&
                  request.queryParameters['category_slug'] == 'cab_auto') {
                handler.resolve(
                  Response(
                    requestOptions: request,
                    statusCode: 200,
                    data: {
                      'data': [
                        {
                          'id': '33333333-3333-3333-3333-333333333333',
                          'name': 'Maa Tarini Two-Wheeler Garage',
                          'category_slug': 'automotive',
                          'address_text': 'Station Road, Cuttack',
                          'status': 'approved',
                          'verification_status': 'verified',
                          'phone_e164': '+916719999999',
                          'is_synthetic': false,
                        },
                      ],
                    },
                  ),
                );
                return;
              }
              handler.next(request);
            },
          ),
        );

        await tester.pumpWidget(
          const ProviderScope(child: MaterialApp(home: LocalTransportScreen())),
        );
        await tester.pumpAndSettle();

        // Safeguard 2: Zero automotive garage promoted as passenger transport
        expect(find.text('Maa Tarini Two-Wheeler Garage'), findsNothing);

        // Honest empty state
        expect(
          find.text('No local transport operators listed yet'),
          findsOneWidget,
        );
        expect(
          find.textContaining(
            'Passenger transport operators and direct driver booking are not yet active',
          ),
          findsOneWidget,
        );

        // Zero Concept badge, zero fake filter chips, zero booking CTA, zero fabricated fare claims
        expect(find.text('Concept'), findsNothing);
        expect(find.text('Auto'), findsNothing);
        expect(find.text('Cab'), findsNothing);
        expect(find.text('Taxi'), findsNothing);
        expect(find.text('Local Trips'), findsNothing);
        expect(find.text('Book'), findsNothing);
        expect(find.textContaining('Verified local rate'), findsNothing);
      },
    );
  });

  group('Home Screen Truthful Subtitles & Category Labels (Phase 01F.1)', () {
    testWidgets(
      'HomeScreen displays truthful category label and truthful subtitles',
      (tester) async {
        tester.view.physicalSize = const Size(1080, 2400);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);

        await tester.pumpWidget(
          ProviderScope(
            overrides: [
              homeFeedProvider('')
                  .overrideWith((ref) async => const HomeFeed()),
              homeFeedProvider('Cuttack')
                  .overrideWith((ref) async => const HomeFeed()),
              homeFeedProvider('Jajpur')
                  .overrideWith((ref) async => const HomeFeed()),
              categoriesProvider.overrideWith(
                (ref) => _QuietCategoriesNotifier(),
              ),
            ],
            child: const MaterialApp(home: HomeScreen()),
          ),
        );
        await tester.pumpAndSettle();

        // Category grid has 'Doctors' label
        expect(find.text('Doctors'), findsWidgets);

        // Subtitles are truthful
        expect(
          find.text('Find registered clinics and healthcare centres'),
          findsOneWidget,
        );
        final cab = find.byKey(const ValueKey('home_category_cab_auto'));
        await tester.ensureVisible(cab);
        await tester.tap(cab);
        await tester.pumpAndSettle();
        expect(find.byType(LocalTransportScreen), findsOneWidget);

        // Misleading claims are absent
        expect(
          find.text('See doctors, consultation locations and schedules'),
          findsNothing,
        );
        expect(
          find.text('Vehicles, local fares, contact and booking'),
          findsNothing,
        );
      },
    );
  });
}
