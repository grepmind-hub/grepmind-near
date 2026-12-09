import 'package:flutter_test/flutter_test.dart';
import 'package:grepmind_mobile/core/l10n/healthcare_strings.dart';
import 'package:grepmind_mobile/core/l10n/service_strings.dart';

void main() {
  test('ServiceStrings supports English and Odia localization', () {
    expect(ServiceStrings.t('en', 'local_services'), 'Local Services');
    expect(ServiceStrings.t('or', 'local_services'), 'ସ୍ଥାନୀୟ ସେବା');
    expect(ServiceStrings.t('or', 'book'), 'ବୁକ୍ କରନ୍ତୁ');
    expect(ServiceStrings.t('en', 'm_create_quotation'), 'Create quotation');
    expect(
      ServiceStrings.t('or', 'm_create_quotation'),
      'ଉଦ୍ଧୃତି ତିଆରି କରନ୍ତୁ',
    );
    expect(
      ServiceStrings.t('or', 'st_quote_submitted'),
      'ଉଦ୍ଧୃତି ଅନୁମୋଦନ ଅପେକ୍ଷାରେ',
    );
  });

  test('ServiceStrings falls back to English for unknown locales/keys', () {
    expect(ServiceStrings.t('fr', 'book'), 'Book');
    expect(ServiceStrings.t('en', 'missing_key_xyz'), 'missing_key_xyz');
    expect(ServiceStrings.t('or', 'missing_key_xyz'), 'missing_key_xyz');
  });

  test('cancel-reason payload stays canonical English in both locales', () {
    for (final key in ServiceStrings.cancelReasonKeys) {
      final en = ServiceStrings.t('en', key);
      expect(ServiceStrings.cancelReasonPayload('en', key), en);
      expect(ServiceStrings.cancelReasonPayload('or', key), en);
      expect(ServiceStrings.t('or', key), isNot(en));
    }
  });

  test('healthcare strings regression: EN/OR still resolve', () {
    expect(HealthcareStrings.t('en', 'doctors_near_you'), 'Doctors Near You');
    expect(HealthcareStrings.t('or', 'doctors_near_you'), 'ନିକଟସ୍ଥ ଡାକ୍ତର');
  });

  test('every service key exists in both locales', () {
    // Access the maps indirectly: every English key must have a distinct Odia
    // value (or the key itself when untranslated — which would fail here).
    const probeKeys = [
      'local_services',
      'find_professional',
      'doorstep_tagline',
      'popular_services',
      'professionals_near_you',
      'see_all',
      'retry',
      'service_details',
      'book',
      'get_quotation',
      'request_service',
      'tell_us',
      'describe_problem',
      'service_address',
      'submit_request',
      'tracker_title',
      'st_requested',
      'st_completed',
      'quote_heading',
      'quote_approve',
      'completion_heading',
      'rate_service',
      'call_pro',
      'receipt_heading',
      'cancel_title',
      'support_heading',
      'report_title',
      'resched_title',
      'm_needs_quote',
      'm_create_quotation',
      'm_mark_complete',
      'm_assign_technician',
      'm_save_draft',
      'm_submit_customer',
      'm_line_items',
      'm_total',
      'm_completion_title',
      'm_tech_title',
    ];
    for (final key in probeKeys) {
      final en = ServiceStrings.t('en', key);
      final or = ServiceStrings.t('or', key);
      expect(en, isNot(key), reason: 'EN missing for $key');
      expect(or, isNot(key), reason: 'OR missing for $key');
      expect(or, isNot(en), reason: 'OR not translated for $key');
    }
  });
}
