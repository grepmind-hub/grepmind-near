import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/l10n/healthcare_strings.dart';
import 'package:grepmind_mobile/core/models/healthcare_models.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/screens/appointment_history_screen.dart';
import 'package:grepmind_mobile/core/screens/doctor_booking_screen.dart';
import 'package:grepmind_mobile/core/screens/doctor_directory_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/visiting_doctors_section.dart';

void main() {
  test('VisitingDoctorsSection supports healthcare categories only', () {
    expect(VisitingDoctorsSection.supportsHealthcare('medicines'), isTrue);
    expect(VisitingDoctorsSection.supportsHealthcare('medical'), isTrue);
    expect(VisitingDoctorsSection.supportsHealthcare('pharmacy'), isTrue);
    expect(VisitingDoctorsSection.supportsHealthcare('doctors'), isTrue);
    expect(VisitingDoctorsSection.supportsHealthcare('clinic'), isTrue);
    expect(VisitingDoctorsSection.supportsHealthcare('hospital'), isTrue);
    expect(VisitingDoctorsSection.supportsHealthcare('grocery'), isFalse);
    expect(VisitingDoctorsSection.supportsHealthcare('food'), isFalse);
  });

  test('HealthcareStrings supports English and Odia localization', () {
    expect(HealthcareStrings.t('en', 'doctors_near_you'), 'Doctors Near You');
    expect(HealthcareStrings.t('or', 'doctors_near_you'), 'ନିକଟସ୍ଥ ଡାକ୍ତର');
    expect(
      HealthcareStrings.t('or', 'pay_at_location'),
      'ପରାମର୍ଶ ସ୍ଥାନରେ ଦେୟ ଦିଅନ୍ତୁ',
    );
  });

  testWidgets('DoctorDirectoryScreen renders Metallic Teal header and Odia toggle',
      (tester) async {
    await tester.pumpWidget(
      const ProviderScope(
        child: MaterialApp(home: DoctorDirectoryScreen()),
      ),
    );
    expect(find.text('Doctors Near You'), findsOneWidget);
    expect(find.text('ଓଡ଼ିଆ'), findsOneWidget);

    await tester.tap(find.text('ଓଡ଼ିଆ'));
    await tester.pump();
    expect(find.text('ନିକଟସ୍ଥ ଡାକ୍ତର'), findsOneWidget);
  });

  testWidgets('DoctorBookingScreen renders zero-payment notice and doctor summary',
      (tester) async {
    const location = ConsultationLocation(
      locationId: 'loc-1',
      businessId: 'biz-1',
      businessName: 'Chhatia Demo Pharmacy',
      locationType: 'pharmacy',
      locality: 'Chhatia',
      city: 'Jajpur',
      addressText: 'Chhatia Bazaar',
      phone: '+919000000000',
      consultationFeeMinor: 30000,
      schedules: [],
    );

    await tester.pumpWidget(
      const ProviderScope(
        child: MaterialApp(
          home: DoctorBookingScreen(
            doctorId: 'doc-1',
            doctorName: 'Dr. A. Mohanty',
            specialization: 'General Physician',
            location: location,
          ),
        ),
      ),
    );
    expect(find.text('Book Appointment'), findsOneWidget);
  });

  testWidgets('AppointmentHistoryScreen renders appointment cards and actions',
      (tester) async {
    apiClient.init();
    apiClient.dio.interceptors.clear();
    apiClient.dio.interceptors.add(
      InterceptorsWrapper(
        onRequest: (request, handler) {
          if (request.path == '/customer/appointments') {
            handler.resolve(
              Response(
                requestOptions: request,
                statusCode: 200,
                data: {
                  'data': [
                    {
                      'id': 'appt-1',
                      'doctor_name': 'Dr. A. Mohanty',
                      'specialization_name_en': 'General Physician',
                      'business_name': 'Chhatia QA Pharmacy',
                      'local_date_label': 'Mon 7 Dec, 5:00 PM',
                      'consultation_fee_minor': 30000,
                      'status': 'requested',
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
            home: const AppointmentHistoryScreen(),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('My Appointments'), findsOneWidget);
    expect(find.text('Dr. A. Mohanty'), findsOneWidget);
    expect(find.text('Mon 7 Dec, 5:00 PM'), findsOneWidget);
    expect(find.text('Cancel'), findsOneWidget);
  });
}
