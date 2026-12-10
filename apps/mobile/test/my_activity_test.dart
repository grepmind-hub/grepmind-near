import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/providers/customer_activity_provider.dart';
import 'package:grepmind_mobile/core/screens/my_activity_screen.dart';

class _PresetActivity extends CustomerActivityNotifier {
  _PresetActivity(this._state);
  final CustomerActivityState _state;

  @override
  Future<void> load() async {
    state = _state;
  }
}

ProviderScope _scope(CustomerActivityState state) {
  return ProviderScope(
    overrides: [
      customerActivityProvider.overrideWith((ref) => _PresetActivity(state)),
    ],
    child: const MaterialApp(home: MyActivityScreen()),
  );
}

void main() {
  testWidgets('My Activity renders buy/book again and timeline sections', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      _scope(
        CustomerActivityState(
          buyAgain: const [
            BuyAgainItem(
              productId: 'p1',
              name: 'Activity Rice',
              businessId: 'b1',
              businessName: 'Demo Store',
              price: 350,
            ),
          ],
          bookAgain: const [
            BookAgainItem(
              serviceId: 's1',
              name: 'AC Service',
              businessId: 'b1',
              businessName: 'Demo Pros',
              priceMin: 599,
              priceMax: 899,
            ),
          ],
          timeline: [
            ActivityItem(
              kind: 'order',
              id: 'o1',
              title: 'Demo Store',
              status: 'completed',
              occurredAt: DateTime(2026, 12, 9, 15, 30),
              amount: 450,
              hasInvoice: true,
            ),
            ActivityItem(
              kind: 'appointment',
              id: 'a1',
              title: 'Dr Test',
              subtitle: 'Cardiologist',
              status: 'confirmed',
              occurredAt: DateTime(2026, 12, 12, 10, 0),
            ),
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('My Activity'), findsOneWidget);
    expect(find.text('Buy again'), findsOneWidget);
    expect(find.byKey(const ValueKey('my_activity_buy_rail')), findsOneWidget);
    expect(find.text('Activity Rice'), findsOneWidget);
    expect(find.text('₹350'), findsOneWidget);
    expect(find.text('Book again'), findsOneWidget);
    expect(find.byKey(const ValueKey('my_activity_book_rail')), findsOneWidget);
    expect(find.text('AC Service'), findsOneWidget);
    expect(find.text('₹599–₹899'), findsOneWidget);
    expect(find.text('Recent activity'), findsOneWidget);
    expect(find.text('View invoice'), findsOneWidget);
    expect(find.textContaining('Completed'), findsOneWidget);
  });

  testWidgets('My Activity empty state when nothing exists', (tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(_scope(const CustomerActivityState()));
    await tester.pumpAndSettle();

    expect(find.text('No activity yet'), findsOneWidget);
    expect(find.byKey(const ValueKey('my_activity_buy_rail')), findsNothing);
    expect(find.byKey(const ValueKey('my_activity_book_rail')), findsNothing);
  });

  testWidgets('My Activity renders in dark at 2x text scale without overflow', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          customerActivityProvider.overrideWith(
            (ref) => _PresetActivity(
              CustomerActivityState(
                buyAgain: const [
                  BuyAgainItem(
                    productId: 'p1',
                    name: 'Activity Rice',
                    businessId: 'b1',
                    businessName: 'Demo Store',
                    price: 350,
                  ),
                ],
                bookAgain: const [
                  BookAgainItem(
                    serviceId: 's1',
                    name: 'AC Service',
                    businessId: 'b1',
                    businessName: 'Demo Pros',
                    priceMin: 599,
                    priceMax: 899,
                  ),
                ],
                timeline: [
                  ActivityItem(
                    kind: 'order',
                    id: 'o1',
                    title: 'Demo Store',
                    status: 'completed',
                    occurredAt: DateTime(2026, 12, 9, 15, 30),
                    amount: 450,
                    hasInvoice: true,
                  ),
                ],
              ),
            ),
          ),
        ],
        child: MaterialApp(
          theme: ThemeData.dark(),
          builder: (context, child) => MediaQuery(
            data: MediaQuery.of(
              context,
            ).copyWith(textScaler: const TextScaler.linear(2.0)),
            child: child!,
          ),
          home: const MyActivityScreen(),
        ),
      ),
    );
    await tester.pumpAndSettle();

    // No overflow exceptions are thrown during pump (test framework
    // fails on RenderFlex overflow by default).
    expect(find.text('Buy again'), findsOneWidget);
    expect(find.text('Activity Rice'), findsOneWidget);
    expect(find.text('View invoice'), findsOneWidget);
  });
}
