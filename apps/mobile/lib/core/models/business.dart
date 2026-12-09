import 'package:equatable/equatable.dart';
import 'package:intl/intl.dart';

/// Business listing summary (search / nearby results).
class Business extends Equatable {
  final String id;
  final String name;
  final String? slug;
  final String categorySlug;
  final String? categoryName;
  final String? categoryIcon;
  final String addressText;
  final String? locality;
  final String? city;
  final String? postalCode;
  final double? distanceM;
  final String status;
  final String verificationStatus;
  final String? phoneE164;
  final String? whatsappE164;
  final bool isOpenNow;
  final bool acceptsRequests;
  final String? coverPhotoUrl;
  final double? rating;
  final int? reviewCount;
  final double? latitude;
  final double? longitude;
  final String? description;
  final bool deliveryEnabled;
  final int deliveryTimeMins;
  final double deliveryFee;
  final double minOrderAmount;
  final bool tableBookingEnabled;
  final bool roomBookingEnabled;
  final List<String> amenities;

  const Business({
    required this.id,
    required this.name,
    this.slug,
    required this.categorySlug,
    this.categoryName,
    this.categoryIcon,
    required this.addressText,
    this.locality,
    this.city,
    this.postalCode,
    this.distanceM,
    required this.status,
    required this.verificationStatus,
    this.phoneE164,
    this.whatsappE164,
    this.isOpenNow = false,
    this.acceptsRequests = false,
    this.coverPhotoUrl,
    this.rating,
    this.reviewCount,
    this.latitude,
    this.longitude,
    this.description,
    this.deliveryEnabled = false,
    this.deliveryTimeMins = 30,
    this.deliveryFee = 30.0,
    this.minOrderAmount = 0.0,
    this.tableBookingEnabled = false,
    this.roomBookingEnabled = false,
    this.amenities = const [],
  });

  factory Business.fromJson(Map<String, dynamic> json) {
    return Business(
      id: json['id'] as String,
      name: json['name'] as String,
      slug: json['slug'] as String?,
      categorySlug: json['category_slug'] as String? ?? '',
      categoryName: json['category_name'] as String?,
      categoryIcon: json['category_icon'] as String?,
      addressText: json['address_text'] as String? ?? '',
      locality: json['locality'] as String?,
      city: json['city'] as String?,
      postalCode: json['postal_code'] as String?,
      distanceM: (json['distance_m'] as num?)?.toDouble(),
      status: json['status'] as String? ?? 'pending',
      verificationStatus:
          json['verification_status'] as String? ?? 'unverified',
      phoneE164: json['phone_e164'] as String?,
      whatsappE164: json['whatsapp_e164'] as String?,
      isOpenNow: json['is_open_now'] as bool? ?? false,
      acceptsRequests: json['accepts_requests'] as bool? ?? false,
      coverPhotoUrl: json['cover_photo_url'] as String?,
      rating: (json['rating'] as num?)?.toDouble(),
      reviewCount: json['review_count'] as int?,
      latitude: (json['latitude'] as num?)?.toDouble(),
      longitude: (json['longitude'] as num?)?.toDouble(),
      description: json['description'] as String?,
      deliveryEnabled: json['delivery_enabled'] as bool? ?? false,
      deliveryTimeMins: json['delivery_time_mins'] as int? ?? 30,
      deliveryFee: (json['delivery_fee'] as num?)?.toDouble() ?? 30.0,
      minOrderAmount: (json['min_order_amount'] as num?)?.toDouble() ?? 0.0,
      tableBookingEnabled: json['table_booking_enabled'] as bool? ?? false,
      roomBookingEnabled: json['room_booking_enabled'] as bool? ?? false,
      amenities:
          (json['amenities'] as List<dynamic>?)
              ?.map((e) => e.toString())
              .toList() ??
          const [],
    );
  }

  Map<String, dynamic> toJson() {
    return {
      'id': id,
      'name': name,
      'slug': slug,
      'category_slug': categorySlug,
      'category_name': categoryName,
      'category_icon': categoryIcon,
      'address_text': addressText,
      'locality': locality,
      'city': city,
      'postal_code': postalCode,
      'distance_m': distanceM,
      'status': status,
      'verification_status': verificationStatus,
      'phone_e164': phoneE164,
      'whatsapp_e164': whatsappE164,
      'is_open_now': isOpenNow,
      'accepts_requests': acceptsRequests,
      'cover_photo_url': coverPhotoUrl,
      'rating': rating,
      'review_count': reviewCount,
      'latitude': latitude,
      'longitude': longitude,
      'description': description,
      'delivery_enabled': deliveryEnabled,
      'delivery_time_mins': deliveryTimeMins,
      'delivery_fee': deliveryFee,
      'min_order_amount': minOrderAmount,
      'table_booking_enabled': tableBookingEnabled,
      'room_booking_enabled': roomBookingEnabled,
      'amenities': amenities,
    };
  }

  String get displayAddress {
    final parts = <String>[];
    if (locality != null && locality!.isNotEmpty) parts.add(locality!);
    if (city != null && city!.isNotEmpty) parts.add(city!);
    return parts.join(', ');
  }

  String get distanceText {
    if (distanceM == null) return '';
    if (distanceM! < 1000) {
      return '${distanceM!.round()} m';
    }
    return '${(distanceM! / 1000).toStringAsFixed(1)} km';
  }

  /// Categories that represent service professionals / artisans rather than retail or food shops.
  static const serviceTradeCategories = {
    'electrician',
    'plumber',
    'carpenter',
    'tailor',
    'painter',
    'home-services',
    'services',
    'appliance-repair',
    'cleaning',
    'pest-control',
    'salon',
    'beauty',
    'beauty_salon',
    'beautician',
    'ac_mechanic',
    'home_painting_decor',
    'automobile',
    'construction',
    'events_catering',
  };

  /// Whether this business represents an on-demand artisan / service professional.
  bool get isServiceProvider =>
      serviceTradeCategories.contains(categorySlug.toLowerCase().trim());

  bool get supportsFoodOrdering =>
      deliveryEnabled &&
      (categorySlug == 'restaurant' ||
          categorySlug == 'cafe' ||
          categorySlug == 'food');

  /// Only route to ServiceProScreen if it is an actual service trade provider.
  bool get shouldOpenServiceProfile =>
      !supportsFoodOrdering && isServiceProvider;

  /// Whether the business is officially verified by admin.
  bool get isVerified => verificationStatus == 'verified';

  /// Business category nature label for badge chips (not everything is a shop!).
  String get categoryNatureLabel {
    final slug = categorySlug.toLowerCase().trim().replaceAll('-', '_');
    switch (slug) {
      case 'cab_auto':
      case 'transport':
      case 'cab':
      case 'auto':
        return 'Transport';
      case 'doctors':
      case 'doctor':
      case 'clinic':
      case 'hospital':
        return 'Healthcare';
      case 'education':
      case 'coaching':
      case 'school':
      case 'college':
        return 'Education';
      case 'food':
      case 'restaurant':
      case 'cafe':
      case 'bakery':
        return 'Dining';
      case 'grocery':
      case 'kirana':
        return 'Grocery';
      case 'medicines':
      case 'medical':
      case 'pharmacy':
        return 'Pharmacy';
      case 'services':
      case 'service':
      case 'electrician':
      case 'plumber':
      case 'carpenter':
      case 'ac_mechanic':
      case 'cleaning':
        return 'Service';
      case 'hotels_stays':
      case 'hotel':
      case 'stays':
        return 'Hospitality';
      case 'beauty_salon':
      case 'salon':
      case 'beauty':
        return 'Salon';
      case 'fitness_wellness':
      case 'fitness':
      case 'gym':
        return 'Fitness';
      case 'automobile':
      case 'automotive':
        return 'Auto Care';
      case 'events_catering':
      case 'events':
      case 'catering':
        return 'Events';
      case 'agriculture':
      case 'agri':
        return 'Agriculture';
      case 'construction':
        return 'Construction';
      case 'home_painting_decor':
      case 'painting':
        return 'Home Decor';
      case 'home_furniture':
      case 'furniture':
        return 'Furniture';
      case 'electronics':
        return 'Electronics';
      case 'fashion':
        return 'Fashion';
      case 'shops':
      case 'retail':
      case 'general':
      default:
        return isServiceProvider ? 'Service' : 'Shop';
    }
  }

  /// Context-aware call-to-action label across all 18 categories.
  String get primaryActionLabel {
    final slug = categorySlug.toLowerCase().trim().replaceAll('-', '_');
    switch (slug) {
      case 'cab_auto':
      case 'transport':
      case 'cab':
      case 'auto':
        return 'Book Ride';
      case 'doctors':
      case 'doctor':
      case 'clinic':
      case 'hospital':
        return 'Book Appointment';
      case 'education':
      case 'coaching':
      case 'school':
      case 'college':
        return 'Enquire Now';
      case 'services':
      case 'service':
      case 'electrician':
      case 'plumber':
      case 'carpenter':
      case 'ac_mechanic':
      case 'cleaning':
        return 'Book Service';
      case 'hotels_stays':
      case 'hotel':
      case 'stays':
        return 'Book Stay';
      case 'beauty_salon':
      case 'salon':
      case 'beauty':
        return 'Book Slot';
      case 'fitness_wellness':
      case 'fitness':
      case 'gym':
        return 'Join Now';
      case 'automobile':
      case 'automotive':
        return 'Book Service';
      case 'events_catering':
      case 'events':
      case 'catering':
        return 'Book Event';
      case 'construction':
        return 'Request Quote';
      case 'home_painting_decor':
      case 'painting':
        return 'Book Estimate';
      case 'food':
      case 'restaurant':
      case 'cafe':
      case 'bakery':
        return deliveryEnabled ? 'Order Food' : 'View Menu';
      case 'grocery':
      case 'kirana':
        return 'Shop Grocery';
      case 'medicines':
      case 'medical':
      case 'pharmacy':
        return 'Order Medicines';
      case 'shops':
      case 'retail':
      case 'fashion':
      case 'electronics':
      case 'home_furniture':
      case 'agriculture':
      default:
        if (isServiceProvider) {
          return 'Book Service';
        }
        return deliveryEnabled ? 'Shop Now' : 'View Store';
    }
  }

  /// Backward-compatible alias for primaryActionLabel.
  String get shopActionLabel => primaryActionLabel;

  /// Context-aware contact phone button label (e.g. Call Driver, Call Clinic, Call Store).
  String get contactActionLabel {
    final slug = categorySlug.toLowerCase().trim().replaceAll('-', '_');
    switch (slug) {
      case 'cab_auto':
      case 'transport':
      case 'cab':
      case 'auto':
        return 'Call Driver';
      case 'doctors':
      case 'doctor':
      case 'clinic':
      case 'hospital':
        return 'Call Clinic';
      case 'education':
      case 'coaching':
      case 'school':
      case 'college':
        return 'Call Institute';
      case 'services':
      case 'service':
      case 'electrician':
      case 'plumber':
      case 'carpenter':
      case 'ac_mechanic':
      case 'cleaning':
        return 'Call Pro';
      case 'hotels_stays':
      case 'hotel':
      case 'stays':
        return 'Call Front Desk';
      case 'beauty_salon':
      case 'salon':
      case 'beauty':
        return 'Call Salon';
      case 'fitness_wellness':
      case 'fitness':
      case 'gym':
        return 'Call Gym';
      case 'automobile':
      case 'automotive':
        return 'Call Garage';
      case 'events_catering':
      case 'events':
      case 'catering':
        return 'Call Caterer';
      case 'construction':
        return 'Call Contractor';
      case 'home_painting_decor':
      case 'painting':
        return 'Call Painter';
      case 'food':
      case 'restaurant':
      case 'cafe':
      case 'bakery':
        return 'Call Restaurant';
      case 'medicines':
      case 'medical':
      case 'pharmacy':
        return 'Call Chemist';
      default:
        if (isServiceProvider) {
          return 'Call Pro';
        }
        return 'Call Store';
    }
  }

  /// Context-aware catalog / tab title (e.g. Rides & Fares, Doctors & Care, Menu & Food, Products).
  String get catalogTabLabel {
    final slug = categorySlug.toLowerCase().trim().replaceAll('-', '_');
    switch (slug) {
      case 'cab_auto':
      case 'transport':
      case 'cab':
      case 'auto':
        return 'Rides & Fares';
      case 'doctors':
      case 'doctor':
      case 'clinic':
      case 'hospital':
        return 'Doctors & Care';
      case 'education':
      case 'coaching':
      case 'school':
      case 'college':
        return 'Courses & Classes';
      case 'services':
      case 'service':
      case 'electrician':
      case 'plumber':
      case 'carpenter':
      case 'ac_mechanic':
      case 'cleaning':
        return 'Services & Rates';
      case 'hotels_stays':
      case 'hotel':
      case 'stays':
        return 'Rooms & Stays';
      case 'beauty_salon':
      case 'salon':
      case 'beauty':
        return 'Treatments & Rates';
      case 'fitness_wellness':
      case 'fitness':
      case 'gym':
        return 'Plans & Memberships';
      case 'automobile':
      case 'automotive':
        return 'Repairs & Packages';
      case 'events_catering':
      case 'events':
      case 'catering':
        return 'Packages & Menus';
      case 'construction':
        return 'Services & Quotes';
      case 'home_painting_decor':
      case 'painting':
        return 'Services & Estimates';
      case 'food':
      case 'restaurant':
      case 'cafe':
      case 'bakery':
        return 'Menu & Food';
      case 'grocery':
      case 'kirana':
        return 'Grocery & Items';
      case 'medicines':
      case 'medical':
      case 'pharmacy':
        return 'Medicines & Health';
      default:
        if (isServiceProvider) {
          return 'Services & Rates';
        }
        return 'Products';
    }
  }

  Business copyWith({
    String? id,
    String? name,
    String? slug,
    String? categorySlug,
    String? categoryName,
    String? categoryIcon,
    String? addressText,
    String? locality,
    String? city,
    String? postalCode,
    num? distanceM,
    String? status,
    String? verificationStatus,
    String? phoneE164,
    String? whatsappE164,
    bool? isOpenNow,
    bool? acceptsRequests,
    String? coverPhotoUrl,
    double? rating,
    int? reviewCount,
    double? latitude,
    double? longitude,
    String? description,
    bool? deliveryEnabled,
    int? deliveryTimeMins,
    double? deliveryFee,
    double? minOrderAmount,
    bool? tableBookingEnabled,
    bool? roomBookingEnabled,
    List<String>? amenities,
  }) {
    return Business(
      id: id ?? this.id,
      name: name ?? this.name,
      slug: slug ?? this.slug,
      categorySlug: categorySlug ?? this.categorySlug,
      categoryName: categoryName ?? this.categoryName,
      categoryIcon: categoryIcon ?? this.categoryIcon,
      addressText: addressText ?? this.addressText,
      locality: locality ?? this.locality,
      city: city ?? this.city,
      postalCode: postalCode ?? this.postalCode,
      distanceM: distanceM?.toDouble() ?? this.distanceM,
      status: status ?? this.status,
      verificationStatus: verificationStatus ?? this.verificationStatus,
      phoneE164: phoneE164 ?? this.phoneE164,
      whatsappE164: whatsappE164 ?? this.whatsappE164,
      isOpenNow: isOpenNow ?? this.isOpenNow,
      acceptsRequests: acceptsRequests ?? this.acceptsRequests,
      coverPhotoUrl: coverPhotoUrl ?? this.coverPhotoUrl,
      rating: rating ?? this.rating,
      reviewCount: reviewCount ?? this.reviewCount,
      latitude: latitude ?? this.latitude,
      longitude: longitude ?? this.longitude,
      description: description ?? this.description,
      deliveryEnabled: deliveryEnabled ?? this.deliveryEnabled,
      deliveryTimeMins: deliveryTimeMins ?? this.deliveryTimeMins,
      deliveryFee: deliveryFee ?? this.deliveryFee,
      minOrderAmount: minOrderAmount ?? this.minOrderAmount,
      tableBookingEnabled: tableBookingEnabled ?? this.tableBookingEnabled,
      roomBookingEnabled: roomBookingEnabled ?? this.roomBookingEnabled,
      amenities: amenities ?? this.amenities,
    );
  }

  @override
  List<Object?> get props => [
    id,
    name,
    slug,
    categorySlug,
    categoryName,
    categoryIcon,
    addressText,
    locality,
    city,
    postalCode,
    distanceM,
    status,
    verificationStatus,
    phoneE164,
    whatsappE164,
    isOpenNow,
    acceptsRequests,
    coverPhotoUrl,
    rating,
    reviewCount,
    latitude,
    longitude,
    description,
  ];
}

/// Full business detail.
class BusinessDetail extends Business {
  final List<BusinessHour> businessHours;
  final List<Product> products;
  final List<Offer> offers;
  final List<Service> services;
  final List<BusinessMedia> media;
  final int? serviceRadiusM;
  final int? experienceYears;
  final String? serviceDescription;
  final int completedJobs;
  final DateTime? nextAvailableAppointment;

  const BusinessDetail({
    required super.id,
    required super.name,
    super.slug,
    required super.categorySlug,
    super.categoryName,
    super.categoryIcon,
    required super.addressText,
    super.locality,
    super.city,
    super.postalCode,
    super.distanceM,
    required super.status,
    required super.verificationStatus,
    super.phoneE164,
    super.whatsappE164,
    super.isOpenNow,
    super.acceptsRequests,
    super.coverPhotoUrl,
    super.rating,
    super.reviewCount,
    super.latitude,
    super.longitude,
    super.description,
    super.deliveryEnabled,
    super.deliveryTimeMins,
    super.deliveryFee,
    super.minOrderAmount,
    super.tableBookingEnabled,
    super.roomBookingEnabled,
    super.amenities,
    this.businessHours = const [],
    this.products = const [],
    this.offers = const [],
    this.services = const [],
    this.media = const [],
    this.serviceRadiusM,
    this.experienceYears,
    this.serviceDescription,
    this.completedJobs = 0,
    this.nextAvailableAppointment,
  }) : super();

  factory BusinessDetail.fromJson(Map<String, dynamic> json) {
    return BusinessDetail(
      id: json['id'] as String,
      name: json['name'] as String,
      slug: json['slug'] as String?,
      categorySlug: json['category_slug'] as String? ?? '',
      categoryName: json['category_name'] as String?,
      categoryIcon: json['category_icon'] as String?,
      addressText: json['address_text'] as String? ?? '',
      locality: json['locality'] as String?,
      city: json['city'] as String?,
      postalCode: json['postal_code'] as String?,
      distanceM: (json['distance_m'] as num?)?.toDouble(),
      status: json['status'] as String? ?? 'pending',
      verificationStatus:
          json['verification_status'] as String? ?? 'unverified',
      phoneE164: json['phone_e164'] as String?,
      whatsappE164: json['whatsapp_e164'] as String?,
      isOpenNow: json['is_open_now'] as bool? ?? false,
      acceptsRequests: json['accepts_requests'] as bool? ?? false,
      coverPhotoUrl: json['cover_photo_url'] as String?,
      rating: (json['rating'] as num?)?.toDouble(),
      reviewCount: json['review_count'] as int?,
      description: json['description'] as String?,
      latitude: (json['latitude'] as num?)?.toDouble(),
      longitude: (json['longitude'] as num?)?.toDouble(),
      deliveryEnabled: json['delivery_enabled'] as bool? ?? false,
      deliveryTimeMins: json['delivery_time_mins'] as int? ?? 30,
      deliveryFee: (json['delivery_fee'] as num?)?.toDouble() ?? 0,
      minOrderAmount: (json['min_order_amount'] as num?)?.toDouble() ?? 0,
      tableBookingEnabled: json['table_booking_enabled'] as bool? ?? false,
      roomBookingEnabled: json['room_booking_enabled'] as bool? ?? false,
      amenities:
          (json['amenities'] as List<dynamic>?)
              ?.map((value) => value.toString())
              .toList() ??
          const [],
      businessHours:
          (json['business_hours'] as List<dynamic>?)
              ?.map((e) => BusinessHour.fromJson(e as Map<String, dynamic>))
              .toList() ??
          const [],
      products:
          (json['products'] as List<dynamic>?)
              ?.map((e) => Product.fromJson(e as Map<String, dynamic>))
              .toList() ??
          const [],
      offers:
          (json['offers'] as List<dynamic>?)
              ?.map((e) => Offer.fromJson(e as Map<String, dynamic>))
              .toList() ??
          const [],
      services:
          (json['services'] as List<dynamic>?)
              ?.map((e) => Service.fromJson(e as Map<String, dynamic>))
              .toList() ??
          const [],
      media:
          (json['media'] as List<dynamic>?)
              ?.map((e) => BusinessMedia.fromJson(e as Map<String, dynamic>))
              .toList() ??
          const [],
      serviceRadiusM: json['service_radius_m'] as int?,
      experienceYears: json['experience_years'] as int?,
      serviceDescription: json['service_description'] as String?,
      completedJobs: json['completed_jobs'] as int? ?? 0,
      nextAvailableAppointment: json['next_available_appointment'] != null
          ? DateTime.tryParse(json['next_available_appointment'] as String)
          : null,
    );
  }

  @override
  List<Object?> get props => super.props
    ..addAll([
      businessHours,
      products,
      offers,
      services,
      media,
      serviceRadiusM,
      experienceYears,
      serviceDescription,
      nextAvailableAppointment,
      completedJobs,
    ]);
}

class BusinessHour extends Equatable {
  final int weekday;
  final String? opensAt;
  final String? closesAt;
  final bool isClosed;

  const BusinessHour({
    required this.weekday,
    this.opensAt,
    this.closesAt,
    this.isClosed = false,
  });

  factory BusinessHour.fromJson(Map<String, dynamic> json) {
    return BusinessHour(
      weekday: json['weekday'] as int? ?? 0,
      opensAt: json['opens_at'] as String?,
      closesAt: json['closes_at'] as String?,
      isClosed: json['is_closed'] as bool? ?? false,
    );
  }

  String get weekdayLabel {
    const labels = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
    return labels[weekday.clamp(0, 6)];
  }

  String get timeRange {
    if (isClosed) return 'Closed';
    final open = opensAt ?? '--:--';
    final close = closesAt ?? '--:--';
    return '$open - $close';
  }

  @override
  List<Object?> get props => [weekday, opensAt, closesAt, isClosed];
}

class Product extends Equatable {
  final String id;
  final String? productCode;
  final String businessId;
  final String name;
  final String? description;
  final double? price;
  final String currency;
  final String stockStatus;
  final String inventoryMode;
  final int? availableQuantity;
  final bool isPublished;
  final String? imageUrl;
  final DateTime? updatedAt;
  final String? dietaryType;
  final String? foodCategory;
  final int? preparationTimeMin;
  final String? unitLabel;
  final double? mrp;
  final int? gstRateBasisPoints;
  final String? barcode;
  final String? groceryCategory;
  final List<Product> packs;

  const Product({
    required this.id,
    this.productCode,
    required this.businessId,
    required this.name,
    this.description,
    this.price,
    this.currency = 'INR',
    this.stockStatus = 'unknown',
    this.inventoryMode = 'untracked',
    this.availableQuantity,
    this.isPublished = false,
    this.imageUrl,
    this.updatedAt,
    this.dietaryType,
    this.foodCategory,
    this.preparationTimeMin,
    this.unitLabel,
    this.mrp,
    this.gstRateBasisPoints,
    this.barcode,
    this.groceryCategory,
    this.packs = const [],
  });

  factory Product.fromJson(
    Map<String, dynamic> json, {
    bool merchantCatalog = false,
  }) {
    return Product(
      id: json['id'] as String,
      productCode: merchantCatalog ? json['product_code'] as String? : null,
      businessId: json['business_id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      description: json['description'] as String?,
      price: (json['price'] as num?)?.toDouble(),
      currency: json['currency'] as String? ?? 'INR',
      stockStatus: json['stock_status'] as String? ?? 'unknown',
      inventoryMode: json['inventory_mode'] as String? ?? 'untracked',
      availableQuantity: (json['available_quantity'] as num?)?.toInt(),
      isPublished: json['is_published'] as bool? ?? false,
      imageUrl: json['image_url'] as String?,
      updatedAt: json['updated_at'] != null
          ? DateTime.tryParse(json['updated_at'] as String)
          : null,
      dietaryType: json['dietary_type'] as String?,
      foodCategory: json['food_category'] as String?,
      preparationTimeMin: json['preparation_time_min'] as int?,
      unitLabel: json['unit_label'] as String?,
      mrp: (json['mrp'] as num?)?.toDouble(),
      gstRateBasisPoints: (json['gst_rate_bps'] as num?)?.toInt(),
      barcode: json['barcode'] as String?,
      groceryCategory: json['grocery_category'] as String?,
      packs: (json['packs'] as List? ?? const [])
          .cast<Map<String, dynamic>>()
          .map(Product.fromJson)
          .toList(growable: false),
    );
  }

  bool get isVeg => dietaryType == 'veg' || dietaryType == 'vegan';
  bool get isNonVeg => dietaryType == 'non_veg';
  bool get isEgg => dietaryType == 'egg';

  int? get discountPercent {
    if (mrp != null && price != null && mrp! > price! && mrp! > 0) {
      return (((mrp! - price!) / mrp!) * 100).round();
    }
    return null;
  }

  String get priceText {
    if (price == null) return 'Price on request';
    final f = NumberFormat.currency(symbol: '₹', decimalDigits: 0);
    return f.format(price!);
  }

  @override
  List<Object?> get props => [
    id,
    productCode,
    businessId,
    name,
    description,
    price,
    currency,
    stockStatus,
    inventoryMode,
    availableQuantity,
    isPublished,
    imageUrl,
    updatedAt,
    dietaryType,
    foodCategory,
    preparationTimeMin,
    unitLabel,
    mrp,
    gstRateBasisPoints,
    barcode,
    groceryCategory,
    packs,
  ];
}

class Offer extends Equatable {
  final String id;
  final String businessId;
  final String title;
  final String? description;
  final DateTime startsAt;
  final DateTime endsAt;
  final String status;
  final String? imageUrl;
  final String? terms;
  final int? discountPercent;
  final DateTime? createdAt;

  const Offer({
    required this.id,
    required this.businessId,
    required this.title,
    this.description,
    required this.startsAt,
    required this.endsAt,
    required this.status,
    this.imageUrl,
    this.terms,
    this.discountPercent,
    this.createdAt,
  });

  factory Offer.fromJson(Map<String, dynamic> json) {
    return Offer(
      id: json['id'] as String,
      businessId: json['business_id'] as String? ?? '',
      title: json['title'] as String? ?? '',
      description: json['description'] as String?,
      startsAt:
          DateTime.tryParse(json['starts_at'] as String) ?? DateTime.now(),
      endsAt: DateTime.tryParse(json['ends_at'] as String) ?? DateTime.now(),
      status: json['status'] as String? ?? 'draft',
      imageUrl: json['image_url'] as String?,
      terms: json['terms'] as String?,
      discountPercent: json['discount_percent'] as int?,
      createdAt: json['created_at'] != null
          ? DateTime.tryParse(json['created_at'] as String)
          : null,
    );
  }

  bool get isActive =>
      status == 'published' &&
      DateTime.now().isAfter(startsAt) &&
      DateTime.now().isBefore(endsAt);

  String get discountText {
    if (discountPercent == null) return '';
    return '$discountPercent% off';
  }

  @override
  List<Object?> get props => [
    id,
    businessId,
    title,
    description,
    startsAt,
    endsAt,
    status,
    imageUrl,
    terms,
    discountPercent,
    createdAt,
  ];
}

class Service extends Equatable {
  final String id;
  final String businessId;
  final String name;
  final String? description;
  final double? indicativePriceMin;
  final double? indicativePriceMax;
  final int? priceMinor;
  final String? pricingModel;
  final String? priceType;
  final String? serviceMode;
  final int? durationMins;
  final String? exclusions;
  final bool urgentAvailable;
  final String? serviceCategorySlug;
  final String? imageUrl;
  final String currency;
  final bool isActive;

  const Service({
    required this.id,
    required this.businessId,
    required this.name,
    this.description,
    this.indicativePriceMin,
    this.indicativePriceMax,
    this.priceMinor,
    this.pricingModel,
    this.priceType,
    this.serviceMode,
    this.durationMins,
    this.exclusions,
    this.urgentAvailable = false,
    this.serviceCategorySlug,
    this.imageUrl,
    this.currency = 'INR',
    this.isActive = true,
  });

  factory Service.fromJson(Map<String, dynamic> json) {
    return Service(
      id: json['id'] as String,
      businessId: json['business_id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      description: json['description'] as String?,
      indicativePriceMin: (json['indicative_price_min'] as num?)?.toDouble(),
      indicativePriceMax: (json['indicative_price_max'] as num?)?.toDouble(),
      priceMinor: (json['price_minor'] as num?)?.toInt(),
      pricingModel: json['pricing_model'] as String?,
      priceType: json['price_type'] as String?,
      serviceMode: json['service_mode'] as String?,
      durationMins: (json['duration_mins'] as num?)?.toInt(),
      exclusions: json['exclusions'] as String?,
      urgentAvailable: json['urgent_available'] as bool? ?? false,
      serviceCategorySlug: json['service_category_slug'] as String?,
      imageUrl: json['image_url'] as String?,
      currency: json['currency'] as String? ?? 'INR',
      isActive: json['is_active'] as bool? ?? true,
    );
  }

  String get priceText {
    if (priceMinor != null) {
      final rupees = priceMinor! ~/ 100;
      final paise = priceMinor! % 100;
      if (paise == 0) return '₹$rupees';
      return '₹$rupees.${paise.toString().padLeft(2, '0')}';
    }
    if (indicativePriceMin == null && indicativePriceMax == null) {
      return 'Price on request';
    }
    if (indicativePriceMin == indicativePriceMax) {
      return '₹${indicativePriceMin!.round()}';
    }
    final min = indicativePriceMin ?? 0;
    final max = indicativePriceMax ?? 0;
    return '₹${min.round()} - ₹${max.round()}';
  }

  /// Human-readable pricing label for catalog chips (fixed / visit / quotation…).
  String get pricingModelLabel {
    return switch (pricingModel) {
      'visit_charge' => 'Visit charge',
      'hourly' => 'Hourly',
      'unit' => 'Per unit',
      'quotation' => 'Custom quotation',
      'appointment' => 'Appointment',
      'fixed' => 'Fixed price',
      _ => 'Price on request',
    };
  }

  bool get isQuotationBased => pricingModel == 'quotation';

  @override
  List<Object?> get props => [
    id,
    businessId,
    name,
    description,
    indicativePriceMin,
    indicativePriceMax,
    priceMinor,
    pricingModel,
    priceType,
    serviceMode,
    durationMins,
    exclusions,
    urgentAvailable,
    serviceCategorySlug,
    imageUrl,
    currency,
    isActive,
  ];
}

class BusinessMedia extends Equatable {
  final String id;
  final String objectKey;
  final String mediaType;
  final int sortOrder;
  final String? url;

  const BusinessMedia({
    required this.id,
    required this.objectKey,
    required this.mediaType,
    required this.sortOrder,
    this.url,
  });

  factory BusinessMedia.fromJson(Map<String, dynamic> json) {
    return BusinessMedia(
      id: json['id'] as String,
      objectKey: json['object_key'] as String? ?? '',
      mediaType: json['media_type'] as String? ?? 'image',
      sortOrder: json['sort_order'] as int? ?? 0,
      url: json['url'] as String?,
    );
  }

  @override
  List<Object?> get props => [id, objectKey, mediaType, sortOrder, url];
}

/// Authenticated user.
class AppUser extends Equatable {
  final String id;
  final String phoneE164;
  final String? displayName;
  final String? avatarUrl;
  final String status;
  final String preferredLanguage;
  final List<String> roles;
  final Map<String, bool> notificationPreferences;
  final String? riderStatus;

  const AppUser({
    required this.id,
    required this.phoneE164,
    this.displayName,
    this.avatarUrl,
    required this.status,
    required this.preferredLanguage,
    required this.roles,
    this.notificationPreferences = const {
      'booking_updates': true,
      'offers': true,
      'service_updates': true,
    },
    this.riderStatus,
  });

  factory AppUser.fromJson(Map<String, dynamic> json) {
    return AppUser(
      id: json['id'] as String,
      phoneE164: json['phone_e164'] as String? ?? '',
      displayName: json['display_name'] as String?,
      avatarUrl: json['avatar_url'] as String?,
      status: json['status'] as String? ?? 'active',
      preferredLanguage: json['preferred_language'] as String? ?? 'en',
      roles:
          (json['roles'] as List<dynamic>?)?.map((e) => e as String).toList() ??
          const [],
      notificationPreferences:
          (json['notification_preferences'] as Map<String, dynamic>?)?.map(
            (key, value) => MapEntry(key, value as bool),
          ) ??
          const {
            'booking_updates': true,
            'offers': true,
            'service_updates': true,
          },
      riderStatus: json['rider_status'] as String?,
    );
  }

  bool get isAdmin => roles.contains('admin');
  bool get isMerchant => roles.contains('merchant');
  bool get isCustomer => roles.contains('customer');
  bool get isRider => roles.contains('rider');

  Map<String, dynamic> toJson() {
    return {
      'id': id,
      'phone_e164': phoneE164,
      'display_name': displayName,
      'avatar_url': avatarUrl,
      'status': status,
      'preferred_language': preferredLanguage,
      'roles': roles,
      'notification_preferences': notificationPreferences,
      'rider_status': riderStatus,
    };
  }

  @override
  List<Object?> get props => [
    id,
    phoneE164,
    displayName,
    avatarUrl,
    status,
    preferredLanguage,
    roles,
    notificationPreferences,
    riderStatus,
  ];
}

/// Category.
class Category extends Equatable {
  final String slug;
  final String name;
  final String? iconName;
  final String? description;

  const Category({
    required this.slug,
    required this.name,
    this.iconName,
    this.description,
  });

  factory Category.fromJson(Map<String, dynamic> json) {
    return Category(
      slug: json['slug'] as String,
      name: json['name'] as String? ?? '',
      iconName: json['icon_name'] as String?,
      description: json['description'] as String?,
    );
  }

  @override
  List<Object?> get props => [slug, name, iconName, description];
}

/// Service request.
class ServiceRequest extends Equatable {
  final String id;
  final String customerUserId;
  final String businessId;
  final String? serviceId;
  final String? slotId;
  final String description;
  final DateTime? requestedFor;
  final String status;
  final DateTime createdAt;
  final DateTime updatedAt;
  final String? referenceCode;
  final int quotationTotalMinor;

  const ServiceRequest({
    required this.id,
    required this.customerUserId,
    required this.businessId,
    this.serviceId,
    this.slotId,
    required this.description,
    this.requestedFor,
    required this.status,
    required this.createdAt,
    required this.updatedAt,
    this.referenceCode,
    this.quotationTotalMinor = 0,
  });

  factory ServiceRequest.fromJson(Map<String, dynamic> json) {
    return ServiceRequest(
      id: json['id'] as String,
      customerUserId: json['customer_user_id'] as String? ?? '',
      businessId: json['business_id'] as String? ?? '',
      serviceId: json['service_id'] as String?,
      slotId: json['slot_id'] as String?,
      description: json['description'] as String? ?? '',
      requestedFor: json['requested_for'] != null
          ? DateTime.tryParse(json['requested_for'] as String)
          : null,
      status: json['status'] as String? ?? 'requested',
      createdAt:
          DateTime.tryParse(json['created_at'] as String) ?? DateTime.now(),
      updatedAt:
          DateTime.tryParse(json['updated_at'] as String) ?? DateTime.now(),
      referenceCode: json['reference_code'] as String?,
      quotationTotalMinor:
          (json['quotation_total_minor'] as num?)?.toInt() ?? 0,
    );
  }

  @override
  List<Object?> get props => [
    id,
    customerUserId,
    businessId,
    serviceId,
    slotId,
    description,
    requestedFor,
    status,
    createdAt,
    updatedAt,
    referenceCode,
    quotationTotalMinor,
  ];
}

/// Availability slot for booking.
class AvailabilitySlot extends Equatable {
  final String id;
  final String businessId;
  final DateTime startsAt;
  final DateTime endsAt;
  final int capacity;
  final int bookedCount;
  final String status;

  const AvailabilitySlot({
    required this.id,
    required this.businessId,
    required this.startsAt,
    required this.endsAt,
    this.capacity = 1,
    this.bookedCount = 0,
    this.status = 'open',
  });

  factory AvailabilitySlot.fromJson(Map<String, dynamic> json) {
    return AvailabilitySlot(
      id: json['id'] as String,
      businessId: json['business_id'] as String? ?? '',
      startsAt:
          DateTime.tryParse(json['starts_at'] as String) ?? DateTime.now(),
      endsAt: DateTime.tryParse(json['ends_at'] as String) ?? DateTime.now(),
      capacity: json['capacity'] as int? ?? 1,
      bookedCount: json['booked_count'] as int? ?? 0,
      status: json['status'] as String? ?? 'open',
    );
  }

  bool get isAvailable => status == 'open' && bookedCount < capacity;

  String get period {
    final hour = startsAt.hour;
    if (hour < 12) return 'morning';
    if (hour < 16) return 'afternoon';
    return 'evening';
  }

  String get timeFormatted {
    final h = startsAt.hour;
    final m = startsAt.minute.toString().padLeft(2, '0');
    final ampm = h >= 12 ? 'PM' : 'AM';
    final hour12 = h == 0 ? 12 : (h > 12 ? h - 12 : h);
    return '${hour12.toString().padLeft(2, '0')}:$m $ampm';
  }

  @override
  List<Object?> get props => [
    id,
    businessId,
    startsAt,
    endsAt,
    capacity,
    bookedCount,
    status,
  ];
}
