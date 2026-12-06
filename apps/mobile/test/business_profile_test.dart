import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/providers/business_profile_provider.dart';
import 'package:grepmind_mobile/core/screens/about_abashyaka_screen.dart';

PublicBusinessProfile profile(String version) =>
    PublicBusinessProfile.fromJson({
      'version': version,
      'legal_name': 'QA Entity $version',
      'trade_name': 'QA Trading',
      'registered_address': 'QA Office',
      'synthetic': true,
      'public_details': {'brand_name': 'QA Brand', 'pan': 'private-pan'},
      'registrations': [
        {'type': 'gst_regular', 'number': 'test-registration'},
        {'type': 'private_bank', 'number': 'private-bank'},
      ],
    });

void main() {
  test('public model accepts only approved public field names', () {
    final config = profile('one');
    expect(config.details.keys, ['brand_name']);
    expect(config.registrations.map((item) => item.type), ['gst_regular']);
  });

  testWidgets(
    'shared navigation retries and fetches the replacement on resume',
    (tester) async {
      var call = 0;
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            businessProfileLoaderProvider.overrideWithValue(() async {
              call++;
              if (call == 1) throw StateError('offline');
              return profile(call == 2 ? 'one' : 'two');
            }),
          ],
          child: const MaterialApp(home: Scaffold(body: AboutAbashyakaLink())),
        ),
      );
      await tester.tap(find.text('About Abashyaka'));
      await tester.pumpAndSettle();
      expect(find.text('Could not load the business profile.'), findsOneWidget);
      await tester.tap(find.text('Retry'));
      await tester.pumpAndSettle();
      expect(find.text('QA Entity one'), findsOneWidget);
      expect(find.textContaining('TEST DATA'), findsOneWidget);
      expect(find.text('private-pan'), findsNothing);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pumpAndSettle();
      expect(find.text('QA Entity two'), findsOneWidget);
      expect(find.text('QA Entity one'), findsNothing);
    },
  );
}
