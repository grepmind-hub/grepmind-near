import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:url_launcher/url_launcher.dart';

import '../providers/business_profile_provider.dart';
import '../theme/abashyaka_tokens.dart';
import '../widgets/abashyaka_premium_header.dart';
import '../widgets/fluid_wave_painter.dart';
import '../widgets/premium_card.dart';

class AboutAbashyakaLink extends StatelessWidget {
  const AboutAbashyakaLink({super.key});

  @override
  Widget build(BuildContext context) => Material(
    type: MaterialType.transparency,
    child: ListTile(
      leading: const Icon(Icons.info_outline),
      title: const Text('About Abashyaka'),
      trailing: const Icon(Icons.chevron_right),
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute<void>(builder: (_) => const AboutAbashyakaScreen()),
      ),
    ),
  );
}

class AboutAbashyakaScreen extends ConsumerStatefulWidget {
  const AboutAbashyakaScreen({super.key});

  @override
  ConsumerState<AboutAbashyakaScreen> createState() =>
      _AboutAbashyakaScreenState();
}

class _AboutAbashyakaScreenState extends ConsumerState<AboutAbashyakaScreen>
    with WidgetsBindingObserver {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      ref.invalidate(businessProfileProvider);
    }
  }

  Future<void> _refresh() async {
    try {
      ref.invalidate(businessProfileProvider);
      await ref.read(businessProfileProvider.future);
    } catch (_) {
      // The provider exposes the failure to the retry view.
    }
  }

  Future<void> _open(Uri uri) async {
    try {
      if (await launchUrl(uri, mode: LaunchMode.externalApplication)) return;
    } catch (_) {
      // A device may have no handler for this action.
    }
    if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Could not open this contact or link.')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final profile = ref.watch(businessProfileProvider);
    return Scaffold(
      body: RefreshIndicator(
        onRefresh: _refresh,
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          children: [
            AbashyakaPremiumHeader(
              variant: FluidWaveVariant.profile,
              title: 'About Abashyaka',
              showBack: true,
              onBackTap: () => Navigator.of(context).maybePop(),
            ),
            Padding(
              padding: const EdgeInsets.all(AbashyakaSpacing.screenHorizontal),
              child: profile.when(
                loading: () => const Center(child: CircularProgressIndicator()),
                error: (_, _) =>
                    _notice('Could not load the business profile.'),
                data: (value) => value == null
                    ? _notice('An approved business profile is unavailable.')
                    : _profileDetails(value),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _notice(String message) => PremiumCard(
    child: Column(
      children: [
        Text(message),
        TextButton(onPressed: _refresh, child: const Text('Retry')),
      ],
    ),
  );

  Widget _profileDetails(PublicBusinessProfile profile) {
    final details = profile.details;
    return PremiumCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (profile.synthetic)
            const Text(
              'TEST DATA · Synthetic business profile and registrations',
            ),
          if (details['brand_name'] case final String brand)
            Text(brand, style: Theme.of(context).textTheme.headlineSmall),
          _value('Trading name', profile.tradeName),
          _value('Legal entity', profile.legalName),
          _value('Registered office', profile.registeredAddress),
          if (details['corporate_address'] case final String address)
            _value('Corporate office', address),
          for (final item in profile.registrations)
            _value(
              PublicBusinessProfile.registrationLabels[item.type]!,
              item.number,
            ),
          for (final entry in const {
            'website': 'Website',
            'support_phone': 'Customer support phone',
            'support_email': 'Customer support email',
            'grievance_phone': 'Grievance phone',
            'grievance_email': 'Grievance email',
            'terms_url': 'Terms and Conditions',
            'privacy_url': 'Privacy Policy',
            'refund_policy_url': 'Refund and Cancellation Policy',
          }.entries)
            if (details[entry.key] case final String text)
              _link(entry.key, entry.value, text, profile.synthetic),
          _value('Approved version', profile.version),
        ],
      ),
    );
  }

  Widget _value(String label, String value) => Material(
    type: MaterialType.transparency,
    child: ListTile(
      contentPadding: EdgeInsets.zero,
      title: Text(label),
      subtitle: SelectableText(value),
    ),
  );

  Widget _link(String key, String label, String value, bool synthetic) {
    final Uri? uri;
    if (key.endsWith('_phone')) {
      uri = RegExp(r'^\+[1-9][0-9]{7,14}$').hasMatch(value)
          ? Uri(scheme: 'tel', path: value)
          : null;
    } else if (key.endsWith('_email')) {
      uri = RegExp(r'^[^@\s?#]+@[^@\s?#]+$').hasMatch(value)
          ? Uri(scheme: 'mailto', path: value)
          : null;
    } else {
      final candidate = Uri.tryParse(value);
      uri =
          candidate != null &&
              candidate.scheme == 'https' &&
              candidate.host.isNotEmpty &&
              candidate.userInfo.isEmpty
          ? candidate
          : null;
    }
    final target = uri;
    if (target == null || synthetic) return _value(label, value);
    return Material(
      type: MaterialType.transparency,
      child: ListTile(
        contentPadding: EdgeInsets.zero,
        title: Text(label),
        subtitle: Text(value),
        trailing: const Icon(Icons.open_in_new),
        onTap: () => _open(target),
      ),
    );
  }
}
