import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/models/customer_address.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/screens/customer_address_form_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';

void main() {
  setUpAll(() {
    apiClient.init(baseUrl: 'https://addresses.test/api/v1');
    apiClient.dio.interceptors
      ..clear()
      ..add(
        InterceptorsWrapper(
          onRequest: (request, handler) => handler.resolve(
            Response(requestOptions: request, data: {'data': []}),
          ),
        ),
      );
  });
  for (final mode in [ThemeMode.light, ThemeMode.dark]) {
    testWidgets('Address form follows the ${mode.name} theme', (tester) async {
      await tester.pumpWidget(
        Builder(
          builder: (context) => MaterialApp(
            theme: AppTheme.lightTheme(context),
            darkTheme: AppTheme.darkTheme(context),
            themeMode: mode,
            home: const CustomerAddressFormScreen(),
          ),
        ),
      );
      await tester.pumpAndSettle();
      final scaffold = find.byType(Scaffold);
      final palette = tester.element(scaffold).abashyaka;
      expect(tester.widget<Scaffold>(scaffold).backgroundColor, palette.canvas);
      final pin = find.text('Add map pin (optional)');
      await tester.scrollUntilVisible(
        pin,
        300,
        scrollable: find.byWidgetPredicate(
          (widget) =>
              widget is Scrollable &&
              widget.axisDirection == AxisDirection.down,
        ),
      );
      final card = find.ancestor(of: pin, matching: find.byType(Card));
      expect(tester.widget<Card>(card).color, palette.card);
    });
  }

  test('customer address parses map-pin coordinates and formats location', () {
    final address = CustomerAddress.fromJson({
      'id': 'address-1',
      'label': 'Home',
      'recipient_name': 'Riya Das',
      'address_line1': '12 Market Road',
      'locality': 'Badambadi',
      'landmark': 'Near clock tower',
      'city': 'Cuttack',
      'state': 'Odisha',
      'postal_code': '753001',
      'contact_phone': '+919876543210',
      'latitude': 20.501,
      'longitude': 85.901,
      'is_default': true,
    });

    expect(address.isDefault, isTrue);
    expect(address.latitude, 20.501);
    expect(address.longitude, 85.901);
    expect(address.formatted, contains('Badambadi'));
    expect(address.formatted, contains('753001'));
    expect(
      CustomerAddress.fromJson(address.toJson()).formatted,
      address.formatted,
    );
  });

  test('customer address tolerates missing optional pin and landmark', () {
    final address = CustomerAddress.fromJson({
      'id': 'address-2',
      'label': 'Work',
      'recipient_name': 'A',
      'address_line1': '3 Main Street',
      'locality': 'Town',
      'city': 'Jajpur',
      'state': 'Odisha',
      'postal_code': '755001',
      'contact_phone': '+919876543210',
    });

    expect(address.latitude, isNull);
    expect(address.longitude, isNull);
    expect(address.landmark, isEmpty);
    expect(address.formatted, isNot(contains('null')));
  });
}
