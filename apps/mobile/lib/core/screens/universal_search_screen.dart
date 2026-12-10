import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/l10n/customer_preferences.dart';
import 'package:grepmind_mobile/core/l10n/service_strings.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/screens/business_detail_screen.dart';
import 'package:grepmind_mobile/core/screens/doctor_profile_screen.dart';
import 'package:grepmind_mobile/core/theme/abashyaka_palette.dart';
import 'package:grepmind_mobile/core/widgets/premium_network_image.dart';
import 'package:grepmind_mobile/core/widgets/skeleton_loader.dart';

/// Phase 8C.2 universal search: one grouped experience across businesses,
/// products, services, and verified doctors.
///
/// Typing drives debounced autocomplete (`GET /search/suggestions`);
/// submitting loads grouped results (`GET /search`). Stale requests are
/// cancelled via [CancelToken]. All surfaces use palette tokens so light
/// and dark modes render correctly.
class UniversalSearchScreen extends ConsumerStatefulWidget {
  const UniversalSearchScreen({super.key, this.initialQuery});

  final String? initialQuery;

  @override
  ConsumerState<UniversalSearchScreen> createState() =>
      _UniversalSearchScreenState();
}

class _UniversalSearchScreenState extends ConsumerState<UniversalSearchScreen> {
  final _controller = TextEditingController();
  Timer? _debounce;
  CancelToken? _token;
  int _requestSeq = 0;

  List<Map<String, dynamic>> _suggestions = const [];
  Map<String, List<Map<String, dynamic>>> _groups = const {};
  bool _suggesting = false;
  bool _searching = false;
  bool _searched = false;
  String? _error;
  String _filter = 'all';

  static const _filters = [
    'all',
    'products',
    'businesses',
    'services',
    'doctors',
  ];

  @override
  void initState() {
    super.initState();
    final initial = widget.initialQuery?.trim() ?? '';
    if (initial.isNotEmpty) {
      _controller.text = initial;
      WidgetsBinding.instance.addPostFrameCallback((_) => _submit(initial));
    } else {
      _fetchSuggestions('');
    }
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _token?.cancel('disposed');
    _controller.dispose();
    super.dispose();
  }

  String _t(String key) => ServiceStrings.t(resolveServiceLocale(ref), key);

  void _onChanged(String value) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 300), () {
      _fetchSuggestions(value.trim());
    });
    if (value.trim().isEmpty) {
      setState(() {
        _searched = false;
        _groups = const {};
        _error = null;
      });
      _fetchSuggestions('');
    }
  }

  Future<void> _fetchSuggestions(String query) async {
    final seq = ++_requestSeq;
    _token?.cancel('superseded');
    final token = CancelToken();
    _token = token;
    if (mounted) setState(() => _suggesting = true);
    try {
      final res = await apiClient.get(
        '/search/suggestions',
        queryParameters: {'q': query},
        cancelToken: token,
      );
      if (!mounted || seq != _requestSeq) return;
      final data = (res.data as Map<String, dynamic>)['data'];
      setState(() {
        _suggestions = data is List
            ? data.whereType<Map<String, dynamic>>().toList(growable: false)
            : const [];
        _suggesting = false;
      });
    } catch (_) {
      if (!mounted || seq != _requestSeq) return;
      setState(() => _suggesting = false);
    }
  }

  Future<void> _submit(String rawQuery) async {
    final query = rawQuery.trim();
    if (query.isEmpty) return;
    final seq = ++_requestSeq;
    _token?.cancel('superseded');
    final token = CancelToken();
    _token = token;
    setState(() {
      _searching = true;
      _searched = true;
      _error = null;
    });
    unawaited(
      EngagementRecorder.record(
        'search_submitted',
        entityType: 'category',
        entityId: query,
      ),
    );
    final location = ref.read(appLocationProvider);
    try {
      final res = await apiClient.get(
        '/search',
        queryParameters: {
          'q': query,
          if (location.cityName.isNotEmpty) 'city': location.cityName,
          if (location.localityName.isNotEmpty)
            'locality': location.localityName,
          'limit': 20,
        },
        cancelToken: token,
      );
      if (!mounted || seq != _requestSeq) return;
      final data = (res.data as Map<String, dynamic>)['data'];
      final parsed = <String, List<Map<String, dynamic>>>{};
      if (data is Map<String, dynamic>) {
        for (final entry in data.entries) {
          final rows = entry.value;
          parsed[entry.key] = rows is List
              ? rows.whereType<Map<String, dynamic>>().toList(growable: false)
              : const [];
        }
      }
      setState(() {
        _groups = parsed;
        _searching = false;
      });
    } catch (e) {
      if (!mounted || seq != _requestSeq) return;
      if (e is DioException && CancelToken.isCancel(e)) return;
      setState(() {
        _searching = false;
        _error = _t('search_failed');
      });
    }
  }

  void _openBusiness(String businessId, {String? productId}) {
    Navigator.push(
      context,
      MaterialPageRoute(
        builder: (_) => BusinessDetailScreen(
          businessId: businessId,
          catalogProductId: productId,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    final showResults = _searched && !_suggesting;
    return Scaffold(
      backgroundColor: palette.canvas,
      appBar: AppBar(
        backgroundColor: palette.canvas,
        elevation: 0,
        title: Text(
          _t('universal_search'),
          style: TextStyle(color: palette.textPrimary),
        ),
        iconTheme: IconThemeData(color: palette.textPrimary),
      ),
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
            child: TextField(
              key: const Key('universal_search_field'),
              controller: _controller,
              textInputAction: TextInputAction.search,
              onChanged: _onChanged,
              onSubmitted: _submit,
              decoration: InputDecoration(
                hintText: _t('search_hint'),
                hintStyle: TextStyle(color: palette.textMuted),
                prefixIcon: const Icon(Icons.search_rounded),
                filled: true,
                fillColor: palette.card,
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(16),
                  borderSide: BorderSide(color: palette.border),
                ),
                enabledBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(16),
                  borderSide: BorderSide(color: palette.border),
                ),
              ),
            ),
          ),
          if (_searched)
            SizedBox(
              height: 40,
              child: ListView(
                scrollDirection: Axis.horizontal,
                padding: const EdgeInsets.symmetric(horizontal: 16),
                children: _filters
                    .map(
                      (f) => Padding(
                        padding: const EdgeInsets.only(right: 8),
                        child: FilterChip(
                          key: Key('universal_filter_$f'),
                          label: Text(_filterLabel(f)),
                          selected: _filter == f,
                          onSelected: (_) => setState(() => _filter = f),
                        ),
                      ),
                    )
                    .toList(),
              ),
            ),
          Expanded(
            child: _searching
                ? _buildLoading()
                : showResults
                ? _buildResults()
                : _buildSuggestions(),
          ),
        ],
      ),
    );
  }

  String _filterLabel(String key) => switch (key) {
    'all' => _t('filter_all'),
    'products' => _t('filter_products'),
    'businesses' => _t('filter_shops'),
    'services' => _t('filter_services'),
    'doctors' => _t('filter_doctors'),
    _ => key,
  };

  String _groupTitle(String key) {
    return switch (key) {
      'products' => _t('group_products'),
      'businesses' => _t('group_shops'),
      'services' => _t('group_services'),
      'doctors' => _t('group_doctors'),
      _ => key,
    };
  }

  Widget _buildLoading() {
    return ListView.separated(
      padding: const EdgeInsets.all(16),
      itemCount: 4,
      separatorBuilder: (_, _) => const SizedBox(height: 12),
      itemBuilder: (_, _) =>
          const SkeletonLoader(width: double.infinity, height: 76, radius: 16),
    );
  }

  Widget _buildSuggestions() {
    final palette = context.abashyaka;
    final recents = _suggestions
        .where((s) => s['kind'] == 'recent')
        .toList(growable: false);
    final matches = _suggestions
        .where((s) => s['kind'] != 'recent')
        .toList(growable: false);
    if (_suggestions.isEmpty && !_suggesting) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(32),
          child: Text(
            _t('search_start_hint'),
            textAlign: TextAlign.center,
            style: TextStyle(color: palette.textSecondary),
          ),
        ),
      );
    }
    return ListView(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      children: [
        if (recents.isNotEmpty) ...[
          _sectionLabel(_t('recent_searches')),
          ...recents.map(
            (s) => ListTile(
              key: Key('universal_recent_${s['text']}'),
              leading: Icon(
                Icons.history_rounded,
                color: palette.textSecondary,
              ),
              title: Text(
                s['text']?.toString() ?? '',
                style: TextStyle(color: palette.textPrimary),
              ),
              onTap: () {
                _controller.text = s['text']?.toString() ?? '';
                _submit(s['text']?.toString() ?? '');
              },
            ),
          ),
          const SizedBox(height: 12),
        ],
        if (matches.isNotEmpty) ...[
          _sectionLabel(_t('suggested_searches')),
          ...matches.map(
            (s) => ListTile(
              key: Key('universal_suggestion_${s['text']}'),
              leading: Icon(Icons.search_rounded, color: palette.textSecondary),
              title: Text(
                s['text']?.toString() ?? '',
                style: TextStyle(color: palette.textPrimary),
              ),
              subtitle: Text(
                _kindLabel(s['kind']?.toString() ?? ''),
                style: TextStyle(color: palette.textSecondary),
              ),
              onTap: () {
                _controller.text = s['text']?.toString() ?? '';
                _submit(s['text']?.toString() ?? '');
              },
            ),
          ),
        ],
      ],
    );
  }

  String _kindLabel(String kind) => switch (kind) {
    'business' => _t('filter_shops'),
    'product' => _t('filter_products'),
    'service' => _t('filter_services'),
    _ => kind,
  };

  Widget _sectionLabel(String text) {
    final palette = context.abashyaka;
    return Padding(
      padding: const EdgeInsets.only(bottom: 4),
      child: Text(
        text,
        style: TextStyle(
          fontSize: 13,
          fontWeight: FontWeight.w700,
          color: palette.textSecondary,
        ),
      ),
    );
  }

  Widget _buildResults() {
    final palette = context.abashyaka;
    if (_error != null) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(32),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                _error!,
                textAlign: TextAlign.center,
                style: TextStyle(color: palette.textSecondary),
              ),
              const SizedBox(height: 12),
              FilledButton(
                onPressed: () => _submit(_controller.text),
                child: Text(_t('retry')),
              ),
            ],
          ),
        ),
      );
    }
    final visibleGroups = _filter == 'all'
        ? _groups.entries.toList()
        : _groups.entries.where((e) => e.key == _filter).toList();
    final total = visibleGroups.fold<int>(0, (sum, e) => sum + e.value.length);
    if (total == 0) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(32),
          child: Text(
            _t('no_results'),
            textAlign: TextAlign.center,
            style: TextStyle(color: palette.textSecondary),
          ),
        ),
      );
    }
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
      children: [
        for (final group in visibleGroups)
          if (group.value.isNotEmpty) ...[
            _sectionLabel(_groupTitle(group.key)),
            ...group.value.map((item) => _resultTile(group.key, item)),
            const SizedBox(height: 16),
          ],
      ],
    );
  }

  Widget _resultTile(String group, Map<String, dynamic> item) {
    final palette = context.abashyaka;
    final name = (item['name'] ?? item['full_name'] ?? '').toString();
    final subtitle = switch (group) {
      'products' => '${item['business_name'] ?? ''} · ₹${item['price'] ?? ''}',
      'services' =>
        '${item['business_name'] ?? ''} · ${item['pricing_model'] ?? ''}',
      'doctors' =>
        '${item['specialization'] ?? ''} · ${item['qualifications'] ?? ''}',
      _ =>
        '${item['category_slug'] ?? ''} · ${item['locality'] ?? item['city'] ?? ''}',
    };
    final imageUrl = (item['image_url'] ?? item['profile_photo_url'] ?? '')
        .toString();
    return Card(
      key: Key('universal_result_${group}_${item['id']}'),
      color: palette.card,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
        side: BorderSide(color: palette.border),
      ),
      margin: const EdgeInsets.only(bottom: 10),
      child: ListTile(
        onTap: () => _openResult(group, item),
        leading: imageUrl.isNotEmpty
            ? ClipRRect(
                borderRadius: BorderRadius.circular(10),
                child: SizedBox(
                  width: 52,
                  height: 52,
                  child: PremiumNetworkImage(imageUrl: imageUrl),
                ),
              )
            : CircleAvatar(
                backgroundColor: palette.accentSurface,
                child: Icon(_groupIcon(group), color: palette.accent, size: 20),
              ),
        title: Text(
          name,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            fontWeight: FontWeight.w700,
            color: palette.textPrimary,
          ),
        ),
        subtitle: Text(
          subtitle,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(color: palette.textSecondary),
        ),
        trailing: Icon(
          Icons.chevron_right_rounded,
          color: palette.textSecondary,
        ),
      ),
    );
  }

  IconData _groupIcon(String group) => switch (group) {
    'products' => Icons.shopping_bag_outlined,
    'services' => Icons.handyman_outlined,
    'doctors' => Icons.medical_services_outlined,
    _ => Icons.storefront_outlined,
  };

  void _openResult(String group, Map<String, dynamic> item) {
    final businessId = (item['business_id'] ?? item['id'] ?? '').toString();
    if (group == 'doctors') {
      Navigator.push(
        context,
        MaterialPageRoute(
          builder: (_) => DoctorProfileScreen(doctorId: item['id'].toString()),
        ),
      );
      return;
    }
    if (businessId.isEmpty) return;
    _openBusiness(
      businessId,
      productId: group == 'products' ? item['id'].toString() : null,
    );
  }
}
