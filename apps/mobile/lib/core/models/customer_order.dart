enum OrderType {
  foodDelivery,
  platformOrder,
  tableReservation,
  hotelBooking,
  serviceBooking,
}

enum OrderStatus {
  placed,
  accepted,
  preparing,
  readyForPickup,
  rejected,
  outForDelivery,
  delivered,
  confirmed,
  completed,
  cancelled,
}

class OrderStatusEvent {
  final OrderStatus status;
  final String eventKind;
  final String? reason;
  final DateTime createdAt;

  const OrderStatusEvent({
    required this.status,
    required this.eventKind,
    this.reason,
    required this.createdAt,
  });

  factory OrderStatusEvent.fromJson(Map<String, dynamic> json) =>
      OrderStatusEvent(
        status: CustomerOrder.parseStatus(json['status'] as String?),
        eventKind: json['event_kind'] as String? ?? 'status_change',
        reason: json['reason'] as String?,
        createdAt:
            DateTime.tryParse(json['created_at'] as String? ?? '') ??
            DateTime.fromMillisecondsSinceEpoch(0, isUtc: true),
      );
}

class CustomerOrderItem {
  final String id;
  final String name;
  final double price;
  final int quantity;
  final bool isVeg;
  final String? course;

  const CustomerOrderItem({
    required this.id,
    required this.name,
    required this.price,
    required this.quantity,
    this.isVeg = true,
    this.course,
  });

  double get subtotal => price * quantity;

  Map<String, dynamic> toJson() => {
    'id': id,
    'name': name,
    'price': price,
    'quantity': quantity,
    'is_veg': isVeg,
    'course': course,
  };

  factory CustomerOrderItem.fromJson(Map<String, dynamic> json) =>
      CustomerOrderItem(
        id: json['id'] as String,
        name: json['name'] as String,
        price: (json['price'] as num).toDouble(),
        quantity: json['quantity'] as int? ?? 1,
        isVeg: json['dietary_type'] != 'non_veg',
        course: json['course'] as String?,
      );
}

class CustomerPaymentSummary {
  const CustomerPaymentSummary({
    required this.method,
    required this.customerStatus,
    required this.amountDueMinor,
    this.amountCollectedMinor,
    this.outstandingMinor,
    required this.currency,
  });
  final String method;
  final String customerStatus;
  final int amountDueMinor;
  final int? amountCollectedMinor;
  final int? outstandingMinor;
  final String currency;

  factory CustomerPaymentSummary.fromJson(Map<String, dynamic> json) =>
      CustomerPaymentSummary(
        method: json['method'] as String? ?? '',
        customerStatus:
            json['customer_status'] as String? ?? 'confirmation_pending',
        amountDueMinor: (json['amount_due_minor'] as num?)?.toInt() ?? 0,
        amountCollectedMinor: (json['amount_collected_minor'] as num?)?.toInt(),
        outstandingMinor: (json['outstanding_minor'] as num?)?.toInt(),
        currency: json['currency'] as String? ?? '',
      );

  String label(String locale) {
    final odia = locale == 'or';
    return switch (customerStatus) {
      'due_on_delivery' =>
        odia ? 'ଡେଲିଭରି ସମୟରେ ଦେୟ' : 'Payment due on delivery',
      'cash_collected' => odia ? 'ନଗଦ ସଂଗ୍ରହ ହୋଇଛି' : 'Cash collected',
      'under_review' => odia ? 'ପେମେଣ୍ଟ ଯାଞ୍ଚ ଚାଲିଛି' : 'Payment under review',
      'no_payment_collected' =>
        odia ? 'କୌଣସି ପେମେଣ୍ଟ ସଂଗ୍ରହ ହୋଇନାହିଁ' : 'No payment collected',
      'paid' => odia ? 'ପେମେଣ୍ଟ ନିଶ୍ଚିତ ହୋଇଛି' : 'Payment confirmed',
      _ =>
        odia ? 'ପେମେଣ୍ଟ ନିଶ୍ଚିତକରଣ ବାକି ଅଛି' : 'Payment confirmation pending',
    };
  }
}

class CustomerOrder {
  final String id;
  final String businessId;
  final String businessName;
  final String? businessLocality;
  final String? businessPhone;
  final String? businessCoverUrl;
  final OrderType orderType;
  final String? platformVertical;
  final String? orderSource;
  final OrderStatus status;
  final String paymentStatus;
  final String? paymentMethod;
  final CustomerPaymentSummary? paymentSummary;
  final List<OrderStatusEvent> statusEvents;
  final DateTime createdAt;
  final bool isDelivery;
  final String? deliveryAddress;
  final String? specialInstructions;
  final List<CustomerOrderItem> items;
  final double itemTotal;
  final double deliveryFee;
  final double tax;
  final double grandTotal;
  final int etaMinutes;
  final String? riderName;
  final String? riderPhone;
  final String? riderVehicle;
  final double? riderRating;

  // Hospitality Table & Hotel specific fields
  final int? tableGuests;
  final String? tableDate;
  final String? tableSlot;
  final String? seatingArea;
  final String? hotelRoomName;
  final int? hotelNights;
  final int? hotelGuests;
  final String? voucherCode;

  const CustomerOrder({
    required this.id,
    required this.businessId,
    required this.businessName,
    this.businessLocality,
    this.businessPhone,
    this.businessCoverUrl,
    required this.orderType,
    this.platformVertical,
    this.orderSource,
    required this.status,
    this.paymentStatus = 'not_collected',
    this.paymentMethod,
    this.paymentSummary,
    this.statusEvents = const [],
    required this.createdAt,
    this.isDelivery = true,
    this.deliveryAddress,
    this.specialInstructions,
    this.items = const [],
    this.itemTotal = 0.0,
    this.deliveryFee = 0.0,
    this.tax = 0.0,
    required this.grandTotal,
    this.etaMinutes = 30,
    this.riderName,
    this.riderPhone,
    this.riderVehicle,
    this.riderRating,
    this.tableGuests,
    this.tableDate,
    this.tableSlot,
    this.seatingArea,
    this.hotelRoomName,
    this.hotelNights,
    this.hotelGuests,
    this.voucherCode,
  });

  factory CustomerOrder.fromJson(Map<String, dynamic> json) {
    final type = switch (json['order_type']) {
      'platform_order' => OrderType.platformOrder,
      'table_reservation' => OrderType.tableReservation,
      'hotel_booking' => OrderType.hotelBooking,
      'service_booking' => OrderType.serviceBooking,
      _ => OrderType.foodDelivery,
    };
    final status = parseStatus(json['status'] as String?);
    final statusEvents = (json['status_events'] as List<dynamic>? ?? const [])
        .map(
          (event) => OrderStatusEvent.fromJson(event as Map<String, dynamic>),
        )
        .toList();
    final items = (json['items'] as List<dynamic>? ?? const [])
        .map(
          (entry) => CustomerOrderItem.fromJson(entry as Map<String, dynamic>),
        )
        .toList();
    final reservationAt = DateTime.tryParse(
      json['reservation_at'] as String? ?? '',
    );
    return CustomerOrder(
      id: json['id'] as String,
      businessId: json['business_id'] as String,
      businessName: json['business_name'] as String? ?? '',
      businessLocality: json['business_locality'] as String?,
      businessPhone: json['business_phone'] as String?,
      businessCoverUrl: json['business_cover_url'] as String?,
      orderType: type,
      platformVertical: json['platform_vertical'] as String?,
      orderSource: json['order_source'] as String?,
      status: status,
      paymentStatus: json['payment_status'] as String? ?? 'not_collected',
      paymentMethod: json['payment_method'] as String?,
      paymentSummary: json['payment_summary'] is Map<String, dynamic>
          ? CustomerPaymentSummary.fromJson(
              json['payment_summary'] as Map<String, dynamic>,
            )
          : null,
      statusEvents: statusEvents,
      createdAt: DateTime.parse(json['created_at'] as String),
      isDelivery: json['fulfillment_type'] == 'delivery',
      deliveryAddress: json['delivery_address'] as String?,
      specialInstructions: json['special_instructions'] as String?,
      items: items,
      itemTotal: (json['item_total'] as num?)?.toDouble() ?? 0,
      deliveryFee: (json['delivery_fee'] as num?)?.toDouble() ?? 0,
      tax: (json['tax'] as num?)?.toDouble() ?? 0,
      grandTotal: (json['grand_total'] as num?)?.toDouble() ?? 0,
      etaMinutes: json['eta_minutes'] as int? ?? 0,
      tableGuests: type == OrderType.tableReservation
          ? json['guest_count'] as int?
          : null,
      tableDate: type == OrderType.tableReservation && reservationAt != null
          ? reservationAt.toIso8601String()
          : null,
      tableSlot: type == OrderType.tableReservation && reservationAt != null
          ? '${reservationAt.hour.toString().padLeft(2, '0')}:${reservationAt.minute.toString().padLeft(2, '0')}'
          : null,
      seatingArea: json['seating_area'] as String?,
      hotelRoomName: type == OrderType.hotelBooking && items.isNotEmpty
          ? items.first.name
          : null,
      hotelNights: type == OrderType.hotelBooking && items.isNotEmpty
          ? items.first.quantity
          : null,
      hotelGuests: type == OrderType.hotelBooking
          ? json['guest_count'] as int?
          : null,
      voucherCode: json['voucher_code'] as String?,
    );
  }

  static OrderStatus parseStatus(String? raw) {
    return switch (raw) {
      'accepted' => OrderStatus.accepted,
      'confirmed' => OrderStatus.confirmed,
      'preparing' => OrderStatus.preparing,
      'ready_for_pickup' => OrderStatus.readyForPickup,
      'rejected' => OrderStatus.rejected,
      'out_for_delivery' => OrderStatus.outForDelivery,
      'delivered' => OrderStatus.delivered,
      'completed' => OrderStatus.completed,
      'cancelled' => OrderStatus.cancelled,
      _ => OrderStatus.placed,
    };
  }

  bool get isActive {
    switch (status) {
      case OrderStatus.placed:
      case OrderStatus.accepted:
      case OrderStatus.preparing:
      case OrderStatus.readyForPickup:
      case OrderStatus.outForDelivery:
      case OrderStatus.confirmed:
        return true;
      case OrderStatus.delivered:
      case OrderStatus.completed:
      case OrderStatus.cancelled:
      case OrderStatus.rejected:
        return false;
    }
  }

  String get statusDisplay {
    switch (status) {
      case OrderStatus.placed:
        return 'Order Placed';
      case OrderStatus.accepted:
        return 'Accepted by partner';
      case OrderStatus.preparing:
        return 'Preparing in Kitchen';
      case OrderStatus.readyForPickup:
        return 'Ready for pickup';
      case OrderStatus.rejected:
        return 'Partner unable to accept';
      case OrderStatus.outForDelivery:
        return 'Out for Delivery';
      case OrderStatus.delivered:
        return 'Delivered';
      case OrderStatus.confirmed:
        return 'Confirmed';
      case OrderStatus.completed:
        return 'Completed';
      case OrderStatus.cancelled:
        return 'Cancelled';
    }
  }

  CustomerOrder copyWith({
    String? id,
    String? businessId,
    String? businessName,
    String? businessLocality,
    String? businessPhone,
    String? businessCoverUrl,
    OrderType? orderType,
    OrderStatus? status,
    String? paymentStatus,
    String? paymentMethod,
    CustomerPaymentSummary? paymentSummary,
    List<OrderStatusEvent>? statusEvents,
    DateTime? createdAt,
    bool? isDelivery,
    String? deliveryAddress,
    String? specialInstructions,
    List<CustomerOrderItem>? items,
    double? itemTotal,
    double? deliveryFee,
    double? tax,
    double? grandTotal,
    int? etaMinutes,
    String? riderName,
    String? riderPhone,
    String? riderVehicle,
    double? riderRating,
    int? tableGuests,
    String? tableDate,
    String? tableSlot,
    String? seatingArea,
    String? hotelRoomName,
    int? hotelNights,
    int? hotelGuests,
    String? voucherCode,
  }) {
    return CustomerOrder(
      id: id ?? this.id,
      businessId: businessId ?? this.businessId,
      businessName: businessName ?? this.businessName,
      businessLocality: businessLocality ?? this.businessLocality,
      businessPhone: businessPhone ?? this.businessPhone,
      businessCoverUrl: businessCoverUrl ?? this.businessCoverUrl,
      orderType: orderType ?? this.orderType,
      status: status ?? this.status,
      paymentStatus: paymentStatus ?? this.paymentStatus,
      paymentMethod: paymentMethod ?? this.paymentMethod,
      paymentSummary: paymentSummary ?? this.paymentSummary,
      statusEvents: statusEvents ?? this.statusEvents,
      createdAt: createdAt ?? this.createdAt,
      isDelivery: isDelivery ?? this.isDelivery,
      deliveryAddress: deliveryAddress ?? this.deliveryAddress,
      specialInstructions: specialInstructions ?? this.specialInstructions,
      items: items ?? this.items,
      itemTotal: itemTotal ?? this.itemTotal,
      deliveryFee: deliveryFee ?? this.deliveryFee,
      tax: tax ?? this.tax,
      grandTotal: grandTotal ?? this.grandTotal,
      etaMinutes: etaMinutes ?? this.etaMinutes,
      riderName: riderName ?? this.riderName,
      riderPhone: riderPhone ?? this.riderPhone,
      riderVehicle: riderVehicle ?? this.riderVehicle,
      riderRating: riderRating ?? this.riderRating,
      tableGuests: tableGuests ?? this.tableGuests,
      tableDate: tableDate ?? this.tableDate,
      tableSlot: tableSlot ?? this.tableSlot,
      seatingArea: seatingArea ?? this.seatingArea,
      hotelRoomName: hotelRoomName ?? this.hotelRoomName,
      hotelNights: hotelNights ?? this.hotelNights,
      hotelGuests: hotelGuests ?? this.hotelGuests,
      voucherCode: voucherCode ?? this.voucherCode,
    );
  }
}
