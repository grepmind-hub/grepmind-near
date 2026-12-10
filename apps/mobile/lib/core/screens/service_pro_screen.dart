import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/customer_preferences.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/providers/saved_items_provider.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/screen_illustration_card.dart';
import 'package:grepmind_mobile/core/screens/service_request_screen.dart';
import 'package:grepmind_mobile/core/screens/booking_scheduler_screen.dart';
import 'package:grepmind_mobile/core/utils/contact_actions.dart';

/// Screen 13: Service Professional Profile
/// Matching Grepmind Near UI/UX Showcase Screen 13 & Service request.png.
class ServiceProScreen extends ConsumerStatefulWidget {
  final Business business;

  const ServiceProScreen({super.key, required this.business});

  @override
  ConsumerState<ServiceProScreen> createState() => _ServiceProScreenState();
}

class _ServiceProScreenState extends ConsumerState<ServiceProScreen> {
  List<Service> _services = [];
  bool _loadingServices = true;
  String? _selectedServiceId;
  BusinessDetail? _detail;
  List<Map<String, dynamic>> _reviews = const [];
  bool _reviewsLoaded = false;

  @override
  void initState() {
    super.initState();
    _fetchServices();
    _fetchReviews();
    // Phase 8C.7: recently-viewed emission + saved-state loads.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      ref.read(favoritesProvider.notifier).load();
      ref.read(savedExperienceProvider.notifier).load();
      if (ref.read(authProvider).user != null) {
        EngagementRecorder.record(
          'listing_viewed',
          entityType: 'business',
          entityId: widget.business.id,
        );
      }
    });
  }

  Future<void> _fetchReviews() async {
    try {
      final res = await apiClient.get(
        '/businesses/${widget.business.id}/reviews',
      );
      final raw = (res.data as Map<String, dynamic>)['data'];
      if (!mounted) return;
      setState(() {
        if (raw is List) {
          _reviews = raw.cast<Map<String, dynamic>>();
        }
        _reviewsLoaded = true;
      });
    } catch (_) {
      if (mounted) {
        setState(() => _reviewsLoaded = true);
      }
    }
  }

  Future<void> _fetchServices() async {
    try {
      final responses = await Future.wait([
        apiClient.get('/businesses/${widget.business.id}'),
        apiClient.get('/businesses/${widget.business.id}/services'),
      ]);
      final detailData = responses[0].data as Map<String, dynamic>;
      final data = responses[1].data as Map<String, dynamic>;
      final list =
          (data['data'] as List<dynamic>?)
              ?.map((e) => Service.fromJson(e as Map<String, dynamic>))
              .toList() ??
          [];
      if (mounted) {
        setState(() {
          _services = list;
          _detail = BusinessDetail.fromJson(
            detailData['data'] as Map<String, dynamic>,
          );
          _loadingServices = false;
        });
      }
    } catch (_) {
      if (mounted) {
        setState(() => _loadingServices = false);
      }
    }
  }

  void _callPhone(String? phone) async {
    if (!await ref.read(contactActionsProvider).call(phone)) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Unable to open the phone app.')),
        );
      }
    }
  }

  void _openWhatsApp(String? phone) async {
    if (!await ref.read(contactActionsProvider).whatsapp(phone)) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text('Unable to open WhatsApp for this business.'),
          ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final biz = _detail ?? widget.business;
    final detail = _detail;
    final isVerified = biz.verificationStatus == 'verified';
    // Phase 8C.7: business bookmark reflects the shared favorites store.
    final proFavorited = ref
        .watch(favoritesProvider)
        .items
        .any((business) => business.id == biz.id);

    return Scaffold(
      backgroundColor: const Color(0xFFF8FAFC),
      body: Stack(
        children: [
          // Scrollable profile content
          CustomScrollView(
            slivers: [
              // Header Sliver
              SliverToBoxAdapter(
                child: Stack(
                  children: [
                    // Gradient Backdrop
                    Container(
                      height: 220,
                      decoration: const BoxDecoration(
                        gradient: LinearGradient(
                          colors: [AppTheme.emeraldDark, AppTheme.emerald],
                          begin: Alignment.topLeft,
                          end: Alignment.bottomRight,
                        ),
                      ),
                    ),

                    // Navigation Bar Actions
                    SafeArea(
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 16,
                          vertical: 8,
                        ),
                        child: Row(
                          mainAxisAlignment: MainAxisAlignment.spaceBetween,
                          children: [
                            CircleAvatar(
                              backgroundColor: Colors.white.withValues(
                                alpha: 0.9,
                              ),
                              radius: 20,
                              child: IconButton(
                                icon: const Icon(
                                  Icons.arrow_back_rounded,
                                  color: AppTheme.mainText,
                                  size: 20,
                                ),
                                onPressed: () => Navigator.pop(context),
                              ),
                            ),
                            Row(
                              children: [
                                CircleAvatar(
                                  backgroundColor: Colors.white.withValues(
                                    alpha: 0.9,
                                  ),
                                  radius: 20,
                                  child: IconButton(
                                    icon: const Icon(
                                      Icons.share_outlined,
                                      color: AppTheme.mainText,
                                      size: 20,
                                    ),
                                    onPressed: () {
                                      ScaffoldMessenger.of(
                                        context,
                                      ).showSnackBar(
                                        const SnackBar(
                                          content: Text(
                                            'Professional profile link copied',
                                          ),
                                        ),
                                      );
                                    },
                                  ),
                                ),
                                const SizedBox(width: 10),
                                CircleAvatar(
                                  backgroundColor: Colors.white.withValues(
                                    alpha: 0.9,
                                  ),
                                  radius: 20,
                                  child: IconButton(
                                    icon: Icon(
                                      proFavorited
                                          ? Icons.bookmark_rounded
                                          : Icons.bookmark_outline_rounded,
                                      color: proFavorited
                                          ? AppTheme.primary
                                          : AppTheme.mainText,
                                      size: 20,
                                    ),
                                    onPressed: () async {
                                      final result = await ref
                                          .read(favoritesProvider.notifier)
                                          .toggle(biz.id);
                                      if (!context.mounted) return;
                                      ScaffoldMessenger.of(
                                        context,
                                      ).showSnackBar(
                                        SnackBar(
                                          content: Text(
                                            result == null
                                                ? 'Could not update bookmarks. Please try again.'
                                                : result
                                                ? 'Saved to bookmarks'
                                                : 'Removed from bookmarks',
                                          ),
                                          duration: const Duration(seconds: 1),
                                        ),
                                      );
                                    },
                                  ),
                                ),
                              ],
                            ),
                          ],
                        ),
                      ),
                    ),

                    // Profile Main Floating Card
                    Container(
                      margin: const EdgeInsets.only(
                        top: 130,
                        left: 16,
                        right: 16,
                      ),
                      padding: const EdgeInsets.fromLTRB(16, 16, 16, 16),
                      decoration: BoxDecoration(
                        color: Colors.white,
                        borderRadius: BorderRadius.circular(20),
                        boxShadow: [
                          BoxShadow(
                            color: Colors.black.withValues(alpha: 0.08),
                            blurRadius: 16,
                            offset: const Offset(0, 4),
                          ),
                        ],
                      ),
                      child: Column(
                        children: [
                          Row(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              // Avatar
                              Stack(
                                children: [
                                  Container(
                                    width: 76,
                                    height: 76,
                                    decoration: BoxDecoration(
                                      color: const Color(0xFFE4F7E3),
                                      borderRadius: BorderRadius.circular(18),
                                      border: Border.all(
                                        color: const Color(0xFF087F0D)
                                            .withValues(alpha: 0.3),
                                        width: 2,
                                      ),
                                    ),
                                    child: Center(
                                      child: Icon(
                                        biz.categorySlug == 'plumber'
                                            ? Icons.plumbing_rounded
                                            : Icons.engineering_rounded,
                                        size: 42,
                                        color: const Color(0xFF087F0D),
                                      ),
                                    ),
                                  ),
                                  Positioned(
                                    right: 0,
                                    bottom: 0,
                                    child: Container(
                                      padding: const EdgeInsets.all(3),
                                      decoration: const BoxDecoration(
                                        color: Color(0xFF087F0D),
                                        shape: BoxShape.circle,
                                      ),
                                      child: const Icon(
                                        Icons.check,
                                        color: Colors.white,
                                        size: 12,
                                      ),
                                    ),
                                  ),
                                ],
                              ),
                              const SizedBox(width: 14),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Row(
                                      children: [
                                        Expanded(
                                          child: Text(
                                            biz.name,
                                            style: const TextStyle(
                                              fontSize: 18,
                                              fontWeight: FontWeight.w800,
                                              color: AppTheme.mainText,
                                              letterSpacing: -0.3,
                                            ),
                                          ),
                                        ),
                                        if (isVerified) ...[
                                          const SizedBox(width: 4),
                                          const Icon(
                                            Icons.verified_rounded,
                                            color: Color(0xFF087F0D),
                                            size: 18,
                                          ),
                                        ],
                                      ],
                                    ),
                                    const SizedBox(height: 4),
                                    Text(
                                      detail?.experienceYears == null
                                          ? (biz.categoryName ?? 'Professional')
                                          : '${biz.categoryName ?? 'Professional'} • ${detail!.experienceYears} years experience',
                                      style: const TextStyle(
                                        fontSize: 13,
                                        fontWeight: FontWeight.w600,
                                        color: Color(0xFF087F0D),
                                      ),
                                    ),
                                    const SizedBox(height: 6),
                                    Row(
                                      children: [
                                        if (biz.rating != null) ...[
                                          const Icon(
                                            Icons.star_rounded,
                                            color: AppTheme.amber,
                                            size: 18,
                                          ),
                                          const SizedBox(width: 4),
                                          Text(
                                            biz.rating!.toStringAsFixed(1),
                                            style: const TextStyle(
                                              fontWeight: FontWeight.w800,
                                              fontSize: 13,
                                            ),
                                          ),
                                          const SizedBox(width: 4),
                                          Text(
                                            '(${biz.reviewCount ?? 0} reviews)',
                                            style: const TextStyle(
                                              color: AppTheme.secondaryText,
                                              fontSize: 12,
                                            ),
                                          ),
                                        ] else
                                          const Flexible(
                                            child: Text(
                                              'No customer ratings yet',
                                              maxLines: 1,
                                              overflow: TextOverflow.ellipsis,
                                              style: TextStyle(
                                                color: AppTheme.secondaryText,
                                                fontSize: 12,
                                              ),
                                            ),
                                          ),
                                        const Spacer(),
                                        Container(
                                          padding: const EdgeInsets.symmetric(
                                            horizontal: 8,
                                            vertical: 3,
                                          ),
                                          decoration: BoxDecoration(
                                            color: const Color(0xFFE4F7E3),
                                            borderRadius: BorderRadius.circular(
                                              6,
                                            ),
                                          ),
                                          child: Text(
                                            biz.acceptsRequests
                                                ? 'Accepting requests'
                                                : 'Unavailable',
                                            style: TextStyle(
                                              color: biz.acceptsRequests
                                                  ? const Color(0xFF087F0D)
                                                  : AppTheme.secondaryText,
                                              fontWeight: FontWeight.w700,
                                              fontSize: 11,
                                            ),
                                          ),
                                        ),
                                      ],
                                    ),
                                  ],
                                ),
                              ),
                            ],
                          ),
                          const SizedBox(height: 16),
                          const Divider(height: 1, color: Color(0xFFF1F5F9)),
                          const SizedBox(height: 12),
                          // Key Metrics Row (Screen 13 style)
                          Row(
                            mainAxisAlignment: MainAxisAlignment.spaceAround,
                            children: [
                              _buildMetricItem(
                                Icons.work_history_outlined,
                                detail?.experienceYears?.toString() ?? '—',
                                'Years experience',
                              ),
                              _buildMetricDivider(),
                              _buildMetricItem(
                                Icons.task_alt_rounded,
                                '${detail?.completedJobs ?? 0}',
                                'Jobs completed',
                              ),
                              _buildMetricDivider(),
                              _buildMetricItem(
                                Icons.verified_user_outlined,
                                isVerified ? 'Verified' : 'Pending',
                                'Identity status',
                              ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),

              // Pro Details Body Content
              SliverPadding(
                padding: const EdgeInsets.fromLTRB(16, 16, 16, 100),
                sliver: SliverList(
                  delegate: SliverChildListDelegate([
                    const ScreenIllustrationCard(
                      illustration: ScreenIllustration.booking,
                      title: 'Service details',
                      subtitle: 'Review the profile and request a visit',
                      icon: Icons.handyman_outlined,
                      compact: true,
                    ),
                    const SizedBox(height: 14),
                    // About Section Card
                    _buildSectionCard(
                      title: 'About Professional',
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            biz.description != null &&
                                    biz.description!.isNotEmpty
                                ? biz.description!
                                : (detail?.serviceDescription?.isNotEmpty ==
                                          true
                                      ? detail!.serviceDescription!
                                      : 'No professional description has been provided.'),
                            style: const TextStyle(
                              fontSize: 14,
                              color: AppTheme.secondaryText,
                              height: 1.45,
                            ),
                          ),
                          const SizedBox(height: 12),
                          Wrap(
                            spacing: 8,
                            runSpacing: 8,
                            children: [
                              if (isVerified)
                                _buildBadge(
                                  Icons.shield_outlined,
                                  'Platform verified',
                                ),
                            ],
                          ),
                        ],
                      ),
                    ),

                    const SizedBox(height: 14),

                    // Services & Rates Section Card
                    _buildSectionCard(
                      title: 'Services & Indicative Rates',
                      actionText: '${_services.length} available',
                      child: _loadingServices
                          ? const Center(
                              child: Padding(
                                padding: EdgeInsets.all(20),
                                child: CircularProgressIndicator(
                                  color: AppTheme.emerald,
                                ),
                              ),
                            )
                          : _services.isEmpty
                          ? const Padding(
                              padding: EdgeInsets.all(8.0),
                              child: Text(
                                'No active services or rates have been published.',
                                style: TextStyle(
                                  color: AppTheme.secondaryText,
                                  fontSize: 13,
                                ),
                              ),
                            )
                          : Column(
                              children: _services.map((svc) {
                                final isSelected = _selectedServiceId == svc.id;
                                return InkWell(
                                  onTap: () {
                                    setState(() {
                                      _selectedServiceId = isSelected
                                          ? null
                                          : svc.id;
                                    });
                                  },
                                  borderRadius: BorderRadius.circular(12),
                                  child: Container(
                                    margin: const EdgeInsets.only(bottom: 10),
                                    padding: const EdgeInsets.all(12),
                                    decoration: BoxDecoration(
                                      color: isSelected
                                          ? AppTheme.brandMint
                                          : const Color(0xFFF8FAFC),
                                      borderRadius: BorderRadius.circular(12),
                                      border: Border.all(
                                        color: isSelected
                                            ? AppTheme.emerald
                                            : const Color(0xFFE2E8F0),
                                        width: isSelected ? 1.5 : 1,
                                      ),
                                    ),
                                    child: Row(
                                      crossAxisAlignment:
                                          CrossAxisAlignment.start,
                                      children: [
                                        Icon(
                                          isSelected
                                              ? Icons.check_circle_rounded
                                              : Icons.radio_button_unchecked,
                                          color: isSelected
                                              ? AppTheme.emerald
                                              : const Color(0xFF94A3B8),
                                          size: 20,
                                        ),
                                        const SizedBox(width: 10),
                                        Expanded(
                                          child: Column(
                                            crossAxisAlignment:
                                                CrossAxisAlignment.start,
                                            children: [
                                              Text(
                                                svc.name,
                                                style: const TextStyle(
                                                  fontWeight: FontWeight.w700,
                                                  fontSize: 14,
                                                  color: AppTheme.mainText,
                                                ),
                                              ),
                                              if (svc.description != null &&
                                                  svc
                                                      .description!
                                                      .isNotEmpty) ...[
                                                const SizedBox(height: 3),
                                                Text(
                                                  svc.description!,
                                                  style: const TextStyle(
                                                    fontSize: 12,
                                                    color:
                                                        AppTheme.secondaryText,
                                                  ),
                                                ),
                                              ],
                                            ],
                                          ),
                                        ),
                                        const SizedBox(width: 8),
                                        Text(
                                          svc.priceText,
                                          style: const TextStyle(
                                            fontWeight: FontWeight.w800,
                                            fontSize: 13,
                                            color: AppTheme.emerald,
                                          ),
                                        ),
                                        // Phase 8C.7 typed service save.
                                        SavedToggleButton(
                                          entityType: 'service',
                                          entityId: svc.id,
                                          iconColor: AppTheme.mainText,
                                          savedColor: AppTheme.emerald,
                                        ),
                                      ],
                                    ),
                                  ),
                                );
                              }).toList(),
                            ),
                    ),

                    const SizedBox(height: 14),

                    // Service Area & Hours Card
                    _buildSectionCard(
                      title: 'Service Coverage & Availability',
                      child: Column(
                        children: [
                          _buildInfoRow(
                            Icons.location_on_outlined,
                            'Service Area',
                            detail?.serviceRadiusM == null
                                ? 'Coverage radius not published'
                                : 'Within ${(detail!.serviceRadiusM! / 1000).toStringAsFixed(1)} km of ${biz.locality ?? biz.city ?? ''}',
                          ),
                          const SizedBox(height: 10),
                          _buildInfoRow(
                            Icons.schedule_rounded,
                            'Working Hours',
                            detail?.businessHours.isEmpty != false
                                ? 'Operating hours not published'
                                : '${detail!.businessHours.where((h) => !h.isClosed).length} days configured',
                          ),
                          const SizedBox(height: 10),
                          _buildInfoRow(
                            Icons.payments_outlined,
                            'Payment Methods',
                            'Confirm accepted payment methods with the professional',
                          ),
                        ],
                      ),
                    ),

                    const SizedBox(height: 14),

                    // Customer Reviews Card
                    _buildSectionCard(
                      title: 'Customer Reviews',
                      actionText:
                          '${_reviewsLoaded ? _reviews.length : (biz.reviewCount ?? 0)} reviews',
                      child: _buildReviewsList(),
                    ),
                  ]),
                ),
              ),
              const SliverToBoxAdapter(child: SizedBox(height: 100)),
            ],
          ),

          // Sticky Bottom Actions Bar (Screen 13)
          Positioned(
            left: 0,
            right: 0,
            bottom: 0,
            child: Container(
              decoration: BoxDecoration(
                color: Colors.white,
                borderRadius: const BorderRadius.vertical(
                  top: Radius.circular(20),
                ),
                boxShadow: [
                  BoxShadow(
                    color: Colors.black.withValues(alpha: 0.08),
                    blurRadius: 16,
                    offset: const Offset(0, -4),
                  ),
                ],
              ),
              child: SafeArea(
                top: false,
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
                  child: Row(
                    children: [
                      // Call button
                      Container(
                        width: 48,
                        height: 48,
                        decoration: BoxDecoration(
                          color: AppTheme.brandMint,
                          borderRadius: BorderRadius.circular(14),
                          border: Border.all(
                            color: AppTheme.mint.withValues(alpha: 0.3),
                          ),
                        ),
                        child: IconButton(
                          icon: const Icon(
                            Icons.call_rounded,
                            color: AppTheme.emerald,
                            size: 22,
                          ),
                          onPressed: biz.phoneE164?.isNotEmpty == true
                              ? () => _callPhone(biz.phoneE164)
                              : null,
                        ),
                      ),
                      const SizedBox(width: 8),
                      // WhatsApp button
                      Container(
                        width: 48,
                        height: 48,
                        decoration: BoxDecoration(
                          color: const Color(0xFFE8F5E9),
                          borderRadius: BorderRadius.circular(14),
                          border: Border.all(
                            color: AppTheme.emerald.withValues(alpha: 0.3),
                          ),
                        ),
                        child: IconButton(
                          icon: const Icon(
                            Icons.chat_bubble_outline_rounded,
                            color: AppTheme.emeraldDark,
                            size: 22,
                          ),
                          onPressed:
                              biz.whatsappE164 == null && biz.phoneE164 == null
                              ? null
                              : () => _openWhatsApp(
                                  biz.whatsappE164 ?? biz.phoneE164!,
                                ),
                        ),
                      ),
                      const SizedBox(width: 10),
                      // Custom Request button
                      Container(
                        width: 48,
                        height: 48,
                        decoration: BoxDecoration(
                          color: const Color(0xFFF1F5F9),
                          borderRadius: BorderRadius.circular(14),
                          border: Border.all(color: const Color(0xFFE2E8F0)),
                        ),
                        child: IconButton(
                          icon: const Icon(
                            Icons.edit_note_rounded,
                            color: AppTheme.secondaryText,
                            size: 24,
                          ),
                          tooltip: 'Custom Request',
                          onPressed: () {
                            Navigator.push(
                              context,
                              MaterialPageRoute(
                                builder: (_) => ServiceRequestScreen(
                                  businessId: biz.id,
                                  businessName: biz.name,
                                ),
                              ),
                            );
                          },
                        ),
                      ),
                      const SizedBox(width: 10),
                      // Primary Action CTA: Book / Schedule Slot
                      Expanded(
                        child: SizedBox(
                          height: 48,
                          child: ElevatedButton(
                            style: ElevatedButton.styleFrom(
                              backgroundColor: const Color(0xFF087F0D),
                              elevation: 0,
                              shape: RoundedRectangleBorder(
                                borderRadius: BorderRadius.circular(14),
                              ),
                            ),
                            onPressed: () {
                              final selectedSvc = _services
                                  .where((s) => s.id == _selectedServiceId)
                                  .firstOrNull;
                              Navigator.push(
                                context,
                                MaterialPageRoute(
                                  builder: (_) => BookingSchedulerScreen(
                                    business: biz,
                                    selectedService: selectedSvc,
                                  ),
                                ),
                              );
                            },
                            child: const Row(
                              mainAxisAlignment: MainAxisAlignment.center,
                              children: [
                                Icon(
                                  Icons.calendar_month_rounded,
                                  color: Colors.white,
                                  size: 18,
                                ),
                                SizedBox(width: 8),
                                Flexible(
                                  child: Text(
                                    'Book Appointment',
                                    style: TextStyle(
                                      fontSize: 14,
                                      fontWeight: FontWeight.w700,
                                      color: Colors.white,
                                    ),
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildMetricItem(IconData icon, String value, String label) {
    return Column(
      children: [
        Icon(icon, color: AppTheme.emerald, size: 22),
        const SizedBox(height: 4),
        Text(
          value,
          style: const TextStyle(
            fontWeight: FontWeight.w800,
            fontSize: 14,
            color: AppTheme.mainText,
          ),
        ),
        Text(
          label,
          style: const TextStyle(fontSize: 11, color: AppTheme.secondaryText),
        ),
      ],
    );
  }

  Widget _buildMetricDivider() {
    return Container(width: 1, height: 36, color: const Color(0xFFE2E8F0));
  }

  Widget _buildBadge(IconData icon, String text) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
      decoration: BoxDecoration(
        color: const Color(0xFFF1F5F9),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 14, color: AppTheme.primary),
          const SizedBox(width: 6),
          Text(
            text,
            style: const TextStyle(
              fontSize: 12,
              fontWeight: FontWeight.w600,
              color: AppTheme.mainText,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildReviewsList() {
    if (!_reviewsLoaded) {
      return const Padding(
        padding: EdgeInsets.symmetric(vertical: 12),
        child: Center(
          child: SizedBox(
            width: 20,
            height: 20,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
        ),
      );
    }
    if (_reviews.isEmpty) {
      return const Text(
        'No customer reviews have been published.',
        style: TextStyle(color: AppTheme.secondaryText),
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (final review in _reviews)
          Padding(
            padding: const EdgeInsets.only(bottom: 12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    for (var star = 1; star <= 5; star++)
                      Icon(
                        star <= (review['rating'] as num? ?? 0).toInt()
                            ? Icons.star_rounded
                            : Icons.star_outline_rounded,
                        size: 15,
                        color: AppTheme.emerald,
                      ),
                    const SizedBox(width: 8),
                    Text(
                      (DateTime.tryParse(review['created_at'] as String? ?? '')
                              ?.toLocal()
                              .toString()
                              .substring(0, 10)) ??
                          '',
                      style: const TextStyle(
                        fontSize: 11,
                        color: AppTheme.secondaryText,
                      ),
                    ),
                  ],
                ),
                if ((review['comment'] as String? ?? '').isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Text(
                    review['comment'] as String,
                    style: const TextStyle(
                      fontSize: 13,
                      color: AppTheme.mainText,
                    ),
                  ),
                ],
              ],
            ),
          ),
      ],
    );
  }

  Widget _buildSectionCard({
    required String title,
    String? actionText,
    required Widget child,
  }) {
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: const Color(0xFFE4E7EC)),
        boxShadow: [
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.02),
            blurRadius: 6,
            offset: const Offset(0, 2),
          ),
        ],
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(
                title,
                style: const TextStyle(
                  fontSize: 15,
                  fontWeight: FontWeight.w800,
                  color: AppTheme.mainText,
                  letterSpacing: -0.2,
                ),
              ),
              if (actionText != null)
                Text(
                  actionText,
                  style: const TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w600,
                    color: AppTheme.emerald,
                  ),
                ),
            ],
          ),
          const SizedBox(height: 12),
          child,
        ],
      ),
    );
  }

  Widget _buildInfoRow(IconData icon, String label, String value) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(icon, color: AppTheme.emerald, size: 18),
        const SizedBox(width: 10),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                label,
                style: const TextStyle(
                  fontSize: 11,
                  fontWeight: FontWeight.w600,
                  color: AppTheme.secondaryText,
                ),
              ),
              const SizedBox(height: 1),
              Text(
                value,
                style: const TextStyle(
                  fontSize: 13,
                  fontWeight: FontWeight.w600,
                  color: AppTheme.mainText,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
