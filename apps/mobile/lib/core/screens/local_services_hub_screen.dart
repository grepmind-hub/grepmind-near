import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/customer_preferences.dart';
import 'package:grepmind_mobile/core/l10n/service_strings.dart';
import 'package:grepmind_mobile/core/models/business.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/screens/search_results_screen.dart';
import 'package:grepmind_mobile/core/screens/universal_search_screen.dart';
import 'package:grepmind_mobile/core/screens/service_detail_screen.dart';
import 'package:grepmind_mobile/core/screens/service_pro_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_background.dart';

/// Phase 8B Local Services hub (Screen 1 reference).
///
/// Dynamic trade categories from `GET /services/categories` plus nearby
/// professionals from the existing businesses search provider.
class LocalServicesHubScreen extends ConsumerStatefulWidget {
  const LocalServicesHubScreen({super.key});

  @override
  ConsumerState<LocalServicesHubScreen> createState() =>
      _LocalServicesHubScreenState();
}

class _LocalServicesHubScreenState
    extends ConsumerState<LocalServicesHubScreen> {
  final _searchController = TextEditingController();
  List<Map<String, dynamic>> _tradeCategories = const [];
  bool _loadingCategories = true;
  String? _categoryError;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _loadCategories();
      _loadProfessionals();
    });
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  Future<void> _loadCategories() async {
    setState(() {
      _loadingCategories = true;
      _categoryError = null;
    });
    try {
      final res = await apiClient.get('/services/categories');
      final rows = res.data['data'] as List<dynamic>? ?? const [];
      if (!mounted) return;
      setState(() {
        _tradeCategories = rows
            .map((e) => Map<String, dynamic>.from(e as Map))
            .toList();
        _loadingCategories = false;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _loadingCategories = false;
        _categoryError = 'load_failed';
      });
    }
  }

  Future<void> _loadProfessionals() async {
    await ref
        .read(businessesProvider.notifier)
        .search(query: '', categorySlug: 'services');
  }

  void _openSearch({String? query, String? categorySlug}) {
    if (query != null && query.trim().isNotEmpty) {
      unawaited(
        EngagementRecorder.record(
          'search_submitted',
          entityType: 'category',
          entityId: query.trim(),
        ),
      );
    }
    // Trade taps stay category-scoped; free-text search is unified.
    final destination = categorySlug != null
        ? SearchResultsScreen(
            initialQuery: query,
            initialCategory: categorySlug,
            categoryName: 'Services',
            selectedLocalityOnly: true,
          )
        : UniversalSearchScreen(initialQuery: query);
    Navigator.push(context, MaterialPageRoute(builder: (_) => destination));
  }

  void _openTrade(Map<String, dynamic> category) {
    final slug = category['slug'] as String? ?? 'services';
    final name = category['name'] as String? ?? 'Services';
    _openSearch(query: name, categorySlug: slug);
  }

  void _openProfessional(Business business) {
    Navigator.push(
      context,
      MaterialPageRoute(
        builder: (_) => business.shouldOpenServiceProfile
            ? ServiceProScreen(business: business)
            : ServiceDetailScreen(business: business),
      ),
    );
  }

  IconData _tradeIcon(String slug) {
    return switch (slug) {
      'electrician' => Icons.bolt_outlined,
      'plumber' => Icons.plumbing_outlined,
      'carpenter' => Icons.handyman_outlined,
      'ac_repair' => Icons.ac_unit_outlined,
      'refrigerator_repair' => Icons.kitchen_outlined,
      'washing_machine_repair' => Icons.local_laundry_service_outlined,
      'tv_electronics_repair' => Icons.tv_outlined,
      'ro_water_purifier' => Icons.water_outlined,
      'computer_laptop_repair' => Icons.computer_outlined,
      'mobile_repair' => Icons.smartphone_outlined,
      'home_cleaning' => Icons.cleaning_services_outlined,
      'pest_control' => Icons.bug_report_outlined,
      'painting' => Icons.format_paint_outlined,
      'mason_construction' => Icons.construction_outlined,
      'welder_fabrication' => Icons.build_outlined,
      'beauty_salon' => Icons.content_cut_outlined,
      'tailoring' => Icons.checkroom_outlined,
      'laundry' => Icons.local_laundry_service_outlined,
      'cctv_installation' => Icons.videocam_outlined,
      'inverter_battery' => Icons.battery_charging_full_outlined,
      'solar_installation' => Icons.solar_power_outlined,
      'vehicle_repair' => Icons.directions_car_outlined,
      'gardening' => Icons.yard_outlined,
      'packers_movers' => Icons.local_shipping_outlined,
      _ => Icons.home_repair_service_outlined,
    };
  }

  String _t(String key) => ServiceStrings.t(resolveServiceLocale(ref), key);

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    final professionals = ref.watch(businessesProvider).items;

    return Scaffold(
      backgroundColor: palette.canvas,
      body: Stack(
        children: [
          const Positioned(
            top: 0,
            left: 0,
            right: 0,
            child: SizedBox(height: 200, child: FluidWaveBackground()),
          ),
          SafeArea(
            child: RefreshIndicator(
              onRefresh: () async {
                await Future.wait([_loadCategories(), _loadProfessionals()]);
              },
              child: CustomScrollView(
                slivers: [
                  SliverToBoxAdapter(
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              IconButton(
                                onPressed: () => Navigator.maybePop(context),
                                icon: const Icon(
                                  Icons.arrow_back_rounded,
                                  color: Colors.white,
                                ),
                              ),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(
                                      _t('local_services'),
                                      style: TextStyle(
                                        color: Colors.white,
                                        fontSize: 20,
                                        fontWeight: FontWeight.w800,
                                      ),
                                    ),
                                    Text(
                                      'Chhatia, Jajpur',
                                      style: TextStyle(
                                        color: Colors.white70,
                                        fontSize: 12,
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                            ],
                          ),
                          const SizedBox(height: 12),
                          Material(
                            color: Colors.transparent,
                            child: TextField(
                              controller: _searchController,
                              textInputAction: TextInputAction.search,
                              onSubmitted: (value) =>
                                  _openSearch(query: value.trim()),
                              decoration: InputDecoration(
                                hintText: _t('find_professional'),
                                hintStyle: TextStyle(color: palette.textMuted),
                                prefixIcon: const Icon(Icons.search_rounded),
                                filled: true,
                                fillColor: palette.card,
                                contentPadding: const EdgeInsets.symmetric(
                                  horizontal: 16,
                                  vertical: 14,
                                ),
                                border: OutlineInputBorder(
                                  borderRadius: BorderRadius.circular(16),
                                  borderSide: BorderSide.none,
                                ),
                              ),
                            ),
                          ),
                          const SizedBox(height: 16),
                          Container(
                            width: double.infinity,
                            padding: const EdgeInsets.all(14),
                            decoration: BoxDecoration(
                              color: palette.card,
                              borderRadius: BorderRadius.circular(16),
                              border: Border.all(color: palette.border),
                            ),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  _t('doorstep_tagline'),
                                  style: TextStyle(
                                    fontWeight: FontWeight.w800,
                                    fontSize: 15,
                                    color: palette.textPrimary,
                                  ),
                                ),
                                const SizedBox(height: 4),
                                Text(
                                  _t('doorstep_sub'),
                                  style: TextStyle(
                                    fontSize: 12,
                                    color: palette.textSecondary,
                                  ),
                                ),
                              ],
                            ),
                          ),
                          const SizedBox(height: 20),
                          Text(
                            _t('popular_services'),
                            style: TextStyle(
                              fontSize: 17,
                              fontWeight: FontWeight.w800,
                              color: palette.textPrimary,
                            ),
                          ),
                          const SizedBox(height: 10),
                        ],
                      ),
                    ),
                  ),
                  SliverToBoxAdapter(child: _buildCategoryGrid()),
                  SliverToBoxAdapter(
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(16, 20, 16, 8),
                      child: Row(
                        children: [
                          Expanded(
                            child: Text(
                              _t('professionals_near_you'),
                              style: TextStyle(
                                fontSize: 17,
                                fontWeight: FontWeight.w800,
                                color: palette.textPrimary,
                              ),
                            ),
                          ),
                          TextButton(
                            onPressed: () => _openSearch(),
                            child: Text(_t('see_all')),
                          ),
                        ],
                      ),
                    ),
                  ),
                  if (professionals.isEmpty &&
                      !ref.watch(businessesProvider).isLoading)
                    SliverToBoxAdapter(
                      child: Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 16),
                        child: Text(
                          _t('no_professionals_nearby'),
                          style: TextStyle(
                            color: context.abashyaka.textSecondary,
                          ),
                        ),
                      ),
                    )
                  else
                    SliverList(
                      delegate: SliverChildBuilderDelegate((context, index) {
                        final biz = professionals[index];
                        return _ProfessionalTile(
                          business: biz,
                          onTap: () => _openProfessional(biz),
                        );
                      }, childCount: professionals.length),
                    ),
                  const SliverToBoxAdapter(child: SizedBox(height: 32)),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildCategoryGrid() {
    if (_loadingCategories) {
      return const Padding(
        padding: EdgeInsets.symmetric(vertical: 24),
        child: Center(
          child: CircularProgressIndicator(color: AppTheme.emerald),
        ),
      );
    }
    if (_categoryError != null) {
      return Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
        child: Column(
          children: [
            Text(
              _categoryError == 'load_failed'
                  ? _t('categories_load_failed')
                  : _categoryError!,
              style: TextStyle(color: context.abashyaka.textSecondary),
            ),
            TextButton(onPressed: _loadCategories, child: Text(_t('retry'))),
          ],
        ),
      );
    }
    final items = _tradeCategories;
    if (items.isEmpty) {
      return Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
        child: Text(
          _t('no_categories_yet'),
          style: TextStyle(color: context.abashyaka.textSecondary),
        ),
      );
    }
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16),
      child: GridView.builder(
        shrinkWrap: true,
        physics: const NeverScrollableScrollPhysics(),
        itemCount: items.length,
        gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
          crossAxisCount: 3,
          mainAxisSpacing: 10,
          crossAxisSpacing: 10,
          childAspectRatio: 1.05,
        ),
        itemBuilder: (context, index) {
          final category = items[index];
          final slug = category['slug'] as String? ?? '';
          final name = category['name'] as String? ?? '';
          return Material(
            color: context.abashyaka.card,
            borderRadius: BorderRadius.circular(14),
            child: InkWell(
              key: ValueKey('trade_$slug'),
              borderRadius: BorderRadius.circular(14),
              onTap: () => _openTrade(category),
              child: Padding(
                padding: const EdgeInsets.all(8),
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    Icon(
                      _tradeIcon(slug),
                      color: context.abashyaka.accent,
                      size: 28,
                    ),
                    const SizedBox(height: 8),
                    Text(
                      name,
                      textAlign: TextAlign.center,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: 11.5,
                        fontWeight: FontWeight.w600,
                        color: context.abashyaka.textPrimary,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
  }
}

class _ProfessionalTile extends StatelessWidget {
  const _ProfessionalTile({required this.business, required this.onTap});

  final Business business;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    return Container(
      margin: const EdgeInsets.fromLTRB(16, 0, 16, 10),
      decoration: BoxDecoration(
        color: palette.card,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: palette.border),
      ),
      child: Material(
        color: Colors.transparent,
        child: ListTile(
          onTap: onTap,
          leading: CircleAvatar(
            backgroundColor: palette.canvas,
            child: Icon(
              business.shouldOpenServiceProfile
                  ? Icons.handyman_outlined
                  : Icons.storefront_outlined,
              color: palette.accent,
            ),
          ),
          title: Text(
            business.name,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              fontWeight: FontWeight.w700,
              color: palette.textPrimary,
            ),
          ),
          subtitle: Text(
            [
              if (business.categoryName != null &&
                  business.categoryName!.isNotEmpty)
                business.categoryName!,
              if (business.locality != null && business.locality!.isNotEmpty)
                business.locality!,
            ].join(' · '),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(fontSize: 12, color: palette.textSecondary),
          ),
          trailing: const Icon(Icons.chevron_right_rounded),
        ),
      ),
    );
  }
}
