import 'package:flutter_riverpod/flutter_riverpod.dart';

final healthcareLocaleProvider = StateProvider<String>((ref) => 'en');

class HealthcareStrings {
  static String t(String locale, String key) {
    final map = locale == 'or' ? _or : _en;
    return map[key] ?? _en[key] ?? key;
  }

  static const Map<String, String> _en = {
    'doctors_near_you': 'Doctors Near You',
    'search_doctors': 'Search doctor, specialization or pharmacy',
    'specializations': 'Doctor specializations',
    'all': 'All',
    'today': 'Today',
    'tomorrow': 'Tomorrow',
    'this_week': 'This Week',
    'health_camps': 'Health Camps',
    'verified_doctor': 'Verified doctor',
    'doctor_profile': 'Doctor Profile',
    'consultation_locations': 'Consultation locations',
    'view_slots': 'View slots',
    'book_appointment': 'Book Appointment',
    'select_date': 'Select date',
    'available_time_slots': 'Available time slots',
    'consultation_fee': 'Consultation fee',
    'pay_at_location': 'Pay at consultation location',
    'no_online_payment': 'No online payment required.',
    'request_appointment': 'Request Appointment',
    'doctors_available_here': 'Doctors available here',
    'my_appointments': 'My Appointments',
    'patient_name': 'Patient Name',
    'cancel': 'Cancel',
    'confirm_reschedule': 'Confirm New Time',
    'no_doctors_found': 'No verified doctors found for this filter.',
    'scheduled_hours_note': 'Scheduled consultation hours · Pay at location',
  };

  static const Map<String, String> _or = {
    'doctors_near_you': 'ନିକଟସ୍ଥ ଡାକ୍ତର',
    'search_doctors': 'ଡାକ୍ତର, ବିଶେଷଜ୍ଞ କିମ୍ବା ଔଷଧ ଦୋକାନ ଖୋଜନ୍ତୁ',
    'specializations': 'ଡାକ୍ତରୀ ବିଶେଷଜ୍ଞତା',
    'all': 'ସମସ୍ତ',
    'today': 'ଆଜି',
    'tomorrow': 'ଆସନ୍ତାକାଲି',
    'this_week': 'ଏହି ସପ୍ତାହ',
    'health_camps': 'ସ୍ୱାସ୍ଥ୍ୟ ଶିବିର',
    'verified_doctor': 'ଯାଞ୍ଚ ହୋଇଥିବା ଡାକ୍ତର',
    'doctor_profile': 'ଡାକ୍ତରଙ୍କ ପ୍ରୋଫାଇଲ୍',
    'consultation_locations': 'ପରାମର୍ଶ ସ୍ଥାନ',
    'view_slots': 'ସ୍ଲଟ୍ ଦେଖନ୍ତୁ',
    'book_appointment': 'ଆପଏଣ୍ଟମେଣ୍ଟ ବୁକ୍ କରନ୍ତୁ',
    'select_date': 'ତାରିଖ ବାଛନ୍ତୁ',
    'available_time_slots': 'ଉପଲବ୍ଧ ସମୟ ସ୍ଲଟ୍',
    'consultation_fee': 'ପରାମର୍ଶ ଶୁଳ୍କ',
    'pay_at_location': 'ପରାମର୍ଶ ସ୍ଥାନରେ ଦେୟ ଦିଅନ୍ତୁ',
    'no_online_payment': 'ଅନଲାଇନ୍ ପେମେଣ୍ଟ ଆବଶ୍ୟକ ନାହିଁ।',
    'request_appointment': 'ଆପଏଣ୍ଟମେଣ୍ଟ ଅନୁରୋଧ କରନ୍ତୁ',
    'doctors_available_here': 'ଏଠାରେ ଉପଲବ୍ଧ ଡାକ୍ତର',
    'my_appointments': 'ମୋର ଆପଏଣ୍ଟମେଣ୍ଟ',
    'patient_name': 'ରୋଗୀଙ୍କ ନାମ',
    'cancel': 'ବାତିଲ୍ କରନ୍ତୁ',
    'confirm_reschedule': 'ନୂଆ ସମୟ ନିଶ୍ଚିତ କରନ୍ତୁ',
    'no_doctors_found': 'ଏହି ଫିଲ୍ଟର ପାଇଁ କୌଣସି ଯାଞ୍ଚ ହୋଇଥିବା ଡାକ୍ତର ମିଳିଲେ ନାହିଁ।',
    'scheduled_hours_note': 'ନିର୍ଦ୍ଧାରିତ ପରାମର୍ଶ ସମୟ · ସ୍ଥାନରେ ଦେୟ',
  };
}
