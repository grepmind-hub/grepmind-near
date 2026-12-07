class HealthcareSpecialization {
  final String id;
  final String slug;
  final String nameEn;
  final String nameOr;
  final String iconKey;

  const HealthcareSpecialization({
    required this.id,
    required this.slug,
    required this.nameEn,
    required this.nameOr,
    required this.iconKey,
  });

  factory HealthcareSpecialization.fromJson(Map<String, dynamic> json) {
    return HealthcareSpecialization(
      id: (json['id'] ?? '').toString(),
      slug: (json['slug'] ?? '').toString(),
      nameEn: (json['name_en'] ?? '').toString(),
      nameOr: (json['name_or'] ?? '').toString(),
      iconKey: (json['icon_key'] ?? 'medical_services').toString(),
    );
  }

  String localizedName(String locale) =>
      locale == 'or' && nameOr.trim().isNotEmpty ? nameOr : nameEn;
}

class ScheduleSummary {
  final String id;
  final String recurrenceType;
  final List<int> weekdays;
  final String startTimeLabel;
  final String endTimeLabel;
  final String bookingMode;

  const ScheduleSummary({
    required this.id,
    required this.recurrenceType,
    required this.weekdays,
    required this.startTimeLabel,
    required this.endTimeLabel,
    required this.bookingMode,
  });

  factory ScheduleSummary.fromJson(Map<String, dynamic> json) {
    return ScheduleSummary(
      id: (json['id'] ?? '').toString(),
      recurrenceType: (json['recurrence_type'] ?? 'weekly').toString(),
      weekdays: (json['weekdays'] as List<dynamic>? ?? const [])
          .map((e) => (e as num).toInt())
          .toList(),
      startTimeLabel: (json['start_time_label'] ?? '').toString(),
      endTimeLabel: (json['end_time_label'] ?? '').toString(),
      bookingMode: (json['booking_mode'] ?? 'combined').toString(),
    );
  }

  String get displayDays {
    const names = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
    if (weekdays.isEmpty) return recurrenceType;
    return weekdays
        .where((d) => d >= 0 && d < names.length)
        .map((d) => names[d])
        .join(' / ');
  }

  String get displayTimeRange => '$startTimeLabel – $endTimeLabel';
}

class ConsultationLocation {
  final String locationId;
  final String businessId;
  final String businessName;
  final String locationType;
  final String locality;
  final String city;
  final String addressText;
  final String phone;
  final int consultationFeeMinor;
  final List<ScheduleSummary> schedules;

  const ConsultationLocation({
    required this.locationId,
    required this.businessId,
    required this.businessName,
    required this.locationType,
    required this.locality,
    required this.city,
    required this.addressText,
    required this.phone,
    required this.consultationFeeMinor,
    required this.schedules,
  });

  factory ConsultationLocation.fromJson(Map<String, dynamic> json) {
    return ConsultationLocation(
      locationId: (json['location_id'] ?? '').toString(),
      businessId: (json['business_id'] ?? '').toString(),
      businessName: (json['business_name'] ?? '').toString(),
      locationType: (json['location_type'] ?? 'pharmacy').toString(),
      locality: (json['locality'] ?? '').toString(),
      city: (json['city'] ?? '').toString(),
      addressText: (json['address_text'] ?? '').toString(),
      phone: (json['phone'] ?? '').toString(),
      consultationFeeMinor:
          (json['consultation_fee_minor'] as num?)?.toInt() ?? 0,
      schedules: (json['schedules'] as List<dynamic>? ?? const [])
          .map((e) => ScheduleSummary.fromJson(e as Map<String, dynamic>))
          .toList(),
    );
  }

  int get feeInr => (consultationFeeMinor / 100).round();
}

class DoctorSummary {
  final String id;
  final String fullName;
  final String profilePhotoUrl;
  final String qualifications;
  final String specializationNameEn;
  final String specializationNameOr;
  final int? experienceYears;
  final int locationCount;
  final List<String> locationNames;
  final int? minFeeMinor;
  final String? nextSlotLabel;
  final String? nextSlotLocationName;

  const DoctorSummary({
    required this.id,
    required this.fullName,
    required this.profilePhotoUrl,
    required this.qualifications,
    required this.specializationNameEn,
    required this.specializationNameOr,
    this.experienceYears,
    required this.locationCount,
    this.locationNames = const [],
    this.minFeeMinor,
    this.nextSlotLabel,
    this.nextSlotLocationName,
  });

  factory DoctorSummary.fromJson(Map<String, dynamic> json) {
    final rawLocations = (json['location_names'] as List<dynamic>? ?? const [])
        .map((e) => e.toString().trim())
        .where((e) => e.isNotEmpty)
        .toList(growable: false);
    final rawNextLocation = json['next_slot_location_name']?.toString().trim();
    return DoctorSummary(
      id: (json['id'] ?? '').toString(),
      fullName: (json['full_name'] ?? '').toString(),
      profilePhotoUrl: (json['profile_photo_url'] ?? '').toString(),
      qualifications: (json['qualifications'] ?? '').toString(),
      specializationNameEn: (json['specialization_name_en'] ?? '').toString(),
      specializationNameOr: (json['specialization_name_or'] ?? '').toString(),
      experienceYears: (json['experience_years'] as num?)?.toInt(),
      locationCount: (json['location_count'] as num?)?.toInt() ?? 0,
      locationNames: rawLocations,
      minFeeMinor: (json['min_consultation_fee_minor'] as num?)?.toInt(),
      nextSlotLabel: json['next_slot_local_label']?.toString(),
      nextSlotLocationName:
          (rawNextLocation == null || rawNextLocation.isEmpty)
              ? null
              : rawNextLocation,
    );
  }
}

class DoctorProfileDetail {
  final String id;
  final String fullName;
  final String profilePhotoUrl;
  final String qualifications;
  final String specializationNameEn;
  final String specializationNameOr;
  final String registrationAuthority;
  final List<String> languagesSpoken;
  final int? experienceYears;
  final List<ConsultationLocation> locations;

  const DoctorProfileDetail({
    required this.id,
    required this.fullName,
    required this.profilePhotoUrl,
    required this.qualifications,
    required this.specializationNameEn,
    required this.specializationNameOr,
    required this.registrationAuthority,
    required this.languagesSpoken,
    this.experienceYears,
    required this.locations,
  });

  factory DoctorProfileDetail.fromJson(Map<String, dynamic> json) {
    return DoctorProfileDetail(
      id: (json['id'] ?? '').toString(),
      fullName: (json['full_name'] ?? '').toString(),
      profilePhotoUrl: (json['profile_photo_url'] ?? '').toString(),
      qualifications: (json['qualifications'] ?? '').toString(),
      specializationNameEn: (json['specialization_name_en'] ?? '').toString(),
      specializationNameOr: (json['specialization_name_or'] ?? '').toString(),
      registrationAuthority: (json['registration_authority'] ?? '').toString(),
      languagesSpoken: (json['languages_spoken'] as List<dynamic>? ?? const [])
          .map((e) => e.toString())
          .toList(),
      experienceYears: (json['experience_years'] as num?)?.toInt(),
      locations: (json['consultation_locations'] as List<dynamic>? ?? const [])
          .map((e) => ConsultationLocation.fromJson(e as Map<String, dynamic>))
          .toList(),
    );
  }
}

class DoctorSlot {
  final String id;
  final String localDate;
  final String localDateLabel;
  final String localStartLabel;
  final bool isAvailable;

  const DoctorSlot({
    required this.id,
    required this.localDate,
    required this.localDateLabel,
    required this.localStartLabel,
    required this.isAvailable,
  });

  factory DoctorSlot.fromJson(Map<String, dynamic> json) {
    return DoctorSlot(
      id: (json['id'] ?? '').toString(),
      localDate: (json['local_date'] ?? '').toString(),
      localDateLabel: (json['local_date_label'] ?? '').toString(),
      localStartLabel: (json['local_start_label'] ?? '').toString(),
      isAvailable: json['is_available'] == true,
    );
  }
}

class VisitingDoctorItem {
  final String locationId;
  final String doctorId;
  final String fullName;
  final String qualifications;
  final String specializationNameEn;
  final int consultationFeeMinor;
  final List<ScheduleSummary> schedules;

  const VisitingDoctorItem({
    required this.locationId,
    required this.doctorId,
    required this.fullName,
    required this.qualifications,
    required this.specializationNameEn,
    required this.consultationFeeMinor,
    required this.schedules,
  });

  factory VisitingDoctorItem.fromJson(Map<String, dynamic> json) {
    return VisitingDoctorItem(
      locationId: (json['location_id'] ?? '').toString(),
      doctorId: (json['doctor_id'] ?? '').toString(),
      fullName: (json['full_name'] ?? '').toString(),
      qualifications: (json['qualifications'] ?? '').toString(),
      specializationNameEn: (json['specialization_name_en'] ?? '').toString(),
      consultationFeeMinor:
          (json['consultation_fee_minor'] as num?)?.toInt() ?? 0,
      schedules: (json['schedules'] as List<dynamic>? ?? const [])
          .map((e) => ScheduleSummary.fromJson(e as Map<String, dynamic>))
          .toList(),
    );
  }
}
