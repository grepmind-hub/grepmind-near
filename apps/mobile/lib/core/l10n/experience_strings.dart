import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/healthcare_strings.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';

/// Shared EN/OR strings for the Phase 8C customer-experience surfaces
/// (Explore rails 8C.6, Saved/Follows 8C.7, My Activity 8C.8, engagement
/// toggles 8C.10). Follows the healthcare/service pattern: manual locale
/// map with English fallback; locale resolves from an explicit override,
/// then the signed-in user's preferred language, then the healthcare
/// toggle provider.
final experienceLocaleProvider = StateProvider<String>((ref) => 'en');

String resolveExperienceLocale(WidgetRef ref) {
  final override = ref.watch(experienceLocaleProvider);
  if (override != 'en') return override;
  final userLang = ref.watch(currentUserProvider)?.preferredLanguage;
  if (userLang != null && userLang.isNotEmpty && userLang != 'en') {
    return userLang;
  }
  return ref.watch(healthcareLocaleProvider);
}

class ExperienceStrings {
  const ExperienceStrings._();

  static String t(String locale, String key) {
    final map = locale == 'or' ? _or : _en;
    return map[key] ?? _en[key] ?? key;
  }

  static const Map<String, String> _en = {
    'explore_collections': 'Collections',
    'explore_trending': 'Trending near you',
    'explore_new': 'New businesses',
    'explore_offers': 'Live offers',
    'place_word': 'place',
    'places_word': 'places',
    'recently_viewed': 'Recently viewed',
    'clear': 'Clear',
    'saved_products': 'Saved products',
    'saved_services': 'Saved services',
    'saved_doctors': 'Saved doctors',
    'following': 'Following',
    'following_unfollow': 'Following · Unfollow',
    'view_doctor': 'View doctor',
    'remove_from_saved': 'Remove from saved',
    'remove_from_history': 'Remove from history',
    'clear_history_title': 'Clear viewing history?',
    'clear_history_body':
        'Recently viewed items will be removed from this account history.',
    'cancel': 'Cancel',
    'history_cleared': 'Viewing history cleared.',
    'history_clear_failed': 'Could not clear history.',
    'save_item': 'Save',
    'sign_in_to_save': 'Sign in to save items.',
    'could_not_update_saved': 'Could not update saved items. Please try again.',
    'my_activity': 'My Activity',
    'buy_again': 'Buy again',
    'buy_again_sub': 'At current prices — confirm before adding',
    'book_again': 'Book again',
    'book_again_sub': 'Repeat a service you completed before',
    'recent_activity': 'Recent activity',
    'view_invoice': 'View invoice',
    'no_activity_title': 'No activity yet',
    'no_activity_sub':
        'Your orders, service bookings and appointments will appear here.',
    'activity_load_failed': 'Could not load your activity.',
    'retry': 'Retry',
    'add_to_cart': 'Add to cart',
    'added_to_cart': 'Added to cart',
    'view_cart': 'View cart',
    'no_longer_available': 'No longer available',
    'only_few_left': 'Only few left',
    'item_unavailable_msg':
        'This item is unavailable or the stock limit has been reached.',
    'buy_sheet_unavailable':
        'This item is no longer available at its current price or stock.',
    'price_confirmed_fresh': 'price confirmed fresh',
    'sign_in_to_add_cart': 'Sign in to add to cart',
    'book_service': 'Book service',
    'price_on_request': 'Price on request',
    'book_again_note':
        'Final price is confirmed by the professional in a fresh quotation.',
    'notify_price_drop': 'Notify on price drop',
    'price_alert_on': 'Price alert on',
    'sign_in_price_alert': 'Sign in to set price alerts.',
    'price_alert_failed': 'Could not update the price alert.',
    'invoice_not_ready': 'Invoice is not ready yet.',
    'invoice_load_failed': 'Could not load the invoice.',
  };

  static const Map<String, String> _or = {
    'explore_collections': 'ସଂଗ୍ରହ',
    'explore_trending': 'ଆପଣଙ୍କ ନିକଟରେ ଟ୍ରେଣ୍ଡିଂ',
    'explore_new': 'ନୂଆ ଦୋକାନ',
    'explore_offers': 'ଲାଇଭ୍ ଅଫର୍',
    'place_word': 'ସ୍ଥାନ',
    'places_word': 'ସ୍ଥାନ',
    'recently_viewed': 'ସମ୍ପ୍ରତି ଦେଖିଛନ୍ତି',
    'clear': 'ସଫା କରନ୍ତୁ',
    'saved_products': 'ସଞ୍ଚିତ ଉତ୍ପାଦ',
    'saved_services': 'ସଞ୍ଚିତ ସେବା',
    'saved_doctors': 'ସଞ୍ଚିତ ଡାକ୍ତର',
    'following': 'ଅନୁସରଣ',
    'following_unfollow': 'ଅନୁସରଣ · ବନ୍ଦ କରନ୍ତୁ',
    'view_doctor': 'ଡାକ୍ତରଙ୍କୁ ଦେଖନ୍ତୁ',
    'remove_from_saved': 'ସଞ୍ଚିତରୁ ହଟାନ୍ତୁ',
    'remove_from_history': 'ଇତିହାସରୁ ହଟାନ୍ତୁ',
    'clear_history_title': 'ଦେଖିବା ଇତିହାସ ସଫା କରିବେ?',
    'clear_history_body': 'ସମ୍ପ୍ରତି ଦେଖିଥିବା ଜିନିଷ ଇତିହାସରୁ ହଟାଯିବ।',
    'cancel': 'ବାତିଲ୍',
    'history_cleared': 'ଇତିହାସ ସଫା ହେଲା।',
    'history_clear_failed': 'ଇତିହାସ ସଫା ହେଲା ନାହିଁ।',
    'save_item': 'ସଞ୍ଚୟ କରନ୍ତୁ',
    'sign_in_to_save': 'ଜିନିଷ ସଞ୍ଚୟ କରିବାକୁ ସାଇନ୍ ଇନ୍ କରନ୍ତୁ',
    'could_not_update_saved':
        'ସଞ୍ଚିତ ଜିନିଷ ଅପଡେଟ୍ ହେଲା ନାହିଁ। ପୁଣି ଚେଷ୍ଟା କରନ୍ତୁ।',
    'my_activity': 'ମୋ କାର୍ଯ୍ୟକଳାପ',
    'buy_again': 'ପୁଣି କିଣନ୍ତୁ',
    'buy_again_sub': 'ବର୍ତ୍ତମାନ ଦାମରେ — ଯୋଡ଼ିବା ପୂର୍ବରୁ ନିଶ୍ଚିତ କରନ୍ତୁ',
    'book_again': 'ପୁଣି ବୁକ୍ କରନ୍ତୁ',
    'book_again_sub': 'ପୂର୍ବରୁ ସମ୍ପୂର୍ଣ୍ଣ କରିଥିବା ସେବା ପୁଣି କରନ୍ତୁ',
    'recent_activity': 'ସାମ୍ପ୍ରତିକ କାର୍ଯ୍ୟକଳାପ',
    'view_invoice': 'ଇନଭଏସ୍ ଦେଖନ୍ତୁ',
    'no_activity_title': 'ଏପର୍ଯ୍ୟନ୍ତ କୌଣସି କାର୍ଯ୍ୟକଳାପ ନାହିଁ',
    'no_activity_sub':
        'ଆପଣଙ୍କ ଅର୍ଡର, ସେବା ବୁକିଂ ଏବଂ ଆପଏଣ୍ଟମେଣ୍ଟ ଏଠାରେ ଦେଖାଯିବ।',
    'activity_load_failed': 'ଆପଣଙ୍କ କାର୍ଯ୍ୟକଳାପ ଲୋଡ୍ ହେଲା ନାହିଁ।',
    'retry': 'ପୁଣି ଚେଷ୍ଟା କରନ୍ତୁ',
    'add_to_cart': 'କାର୍ଟରେ ଯୋଡ଼ନ୍ତୁ',
    'added_to_cart': 'କାର୍ଟରେ ଯୋଡ଼ାଗଲା',
    'view_cart': 'କାର୍ଟ ଦେଖନ୍ତୁ',
    'no_longer_available': 'ଆଉ ଉପଲବ୍ଧ ନାହିଁ',
    'only_few_left': 'ଅଳ୍ପ ବାକି ଅଛି',
    'item_unavailable_msg': 'ଏହି ଜିନିଷ ଉପଲବ୍ଧ ନାହିଁ କିମ୍ବା ଷ୍ଟକ୍ ସୀମା ଶେଷ।',
    'buy_sheet_unavailable':
        'ଏହି ଜିନିଷ ବର୍ତ୍ତମାନ ଦାମ କିମ୍ବା ଷ୍ଟକ୍‌ରେ ଉପଲବ୍ଧ ନାହିଁ।',
    'price_confirmed_fresh': 'ଦାମ ନିଶ୍ଚିତ ହେଲା',
    'sign_in_to_add_cart': 'କାର୍ଟରେ ଯୋଡ଼ିବାକୁ ସାଇନ୍ ଇନ୍ କରନ୍ତୁ',
    'book_service': 'ସେବା ବୁକ୍ କରନ୍ତୁ',
    'price_on_request': 'ଦାମ ପଚାରନ୍ତୁ',
    'book_again_note': 'ଅନ୍ତିମ ଦାମ ନୂଆ କୋଟେସନ୍‌ରେ ପେଶାଦାର ନିଶ୍ଚିତ କରିବେ।',
    'notify_price_drop': 'ଦାମ କମିଲେ ଜଣାନ୍ତୁ',
    'price_alert_on': 'ଦାମ ଆଲର୍ଟ ଚାଲୁ ଅଛି',
    'sign_in_price_alert': 'ଦାମ ଆଲର୍ଟ ଲାଗୁ କରିବାକୁ ସାଇନ୍ ଇନ୍ କରନ୍ତୁ',
    'price_alert_failed': 'ଦାମ ଆଲର୍ଟ ଅପଡେଟ୍ ହେଲା ନାହିଁ।',
    'invoice_not_ready': 'ଇନଭଏସ୍ ଏପର୍ଯ୍ୟନ୍ତ ପ୍ରସ୍ତୁତ ନାହିଁ।',
    'invoice_load_failed': 'ଇନଭଏସ୍ ଲୋଡ୍ ହେଲା ନାହିଁ।',
  };
}
