import 'package:flutter/material.dart';
import 'package:grepmind_mobile/core/screens/order_history_screen.dart';

/// Keeps tracking and booking details inside the Orders workspace.
class OrdersTabNavigator extends StatefulWidget {
  final GlobalKey<NavigatorState> navigatorKey;

  const OrdersTabNavigator({super.key, required this.navigatorKey});

  @override
  State<OrdersTabNavigator> createState() => _OrdersTabNavigatorState();
}

class _OrdersTabNavigatorState extends State<OrdersTabNavigator> {
  @override
  Widget build(BuildContext context) => Navigator(
    key: widget.navigatorKey,
    onGenerateRoute: (settings) => MaterialPageRoute<void>(
      settings: settings,
      builder: (_) => const OrderHistoryScreen(),
    ),
  );
}
