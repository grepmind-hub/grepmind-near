import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/network/api_client.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/premium_network_image.dart';

final homeUIProvider = FutureProvider.autoDispose.family<HomeUI?, String>((
  ref,
  locality,
) async {
  final response = await apiClient.get<Map<String, dynamic>>(
    '/app-ui/home',
    queryParameters: {'locality_id': locality},
  );
  final data = response.data?['data'];
  if (data is! Map<String, dynamic>) return null;
  final config = HomeUI.fromJson(data);
  final refresh = Timer(const Duration(minutes: 2), ref.invalidateSelf);
  ref.onDispose(refresh.cancel);
  return config;
});

typedef HomeSectionUI = ({String key, bool visible, bool hideEmpty, int limit});
typedef HomeCategoryUI = ({String key, String label});
typedef HomeSlideUI = ({
  String id,
  String imageUrl,
  String label,
  String targetKind,
  String targetId,
  String businessId,
  bool groceryProduct,
  DateTime endsAt,
  double ratio,
  BoxFit fit,
  bool sponsored,
  bool belowCategories,
});

class HomeUI {
  HomeUI.fromJson(Map<String, dynamic> json)
    : sections = (json['sections'] as List)
          .cast<Map<String, dynamic>>()
          .map(
            (row) => (
              key: row['key'] as String,
              visible: row['visible'] == true,
              hideEmpty: row['hide_empty'] == true,
              limit: (row['limit'] as int).clamp(1, 20),
            ),
          )
          .toList(),
      categories = (json['categories'] as List)
          .cast<Map<String, dynamic>>()
          .map(
            (row) => (key: row['key'] as String, label: row['label'] as String),
          )
          .toList(),
      slides = (json['slides'] as List)
          .cast<Map<String, dynamic>>()
          .map(
            (row) => (
              id: row['id'] as String,
              imageUrl: apiClient.resolveMediaUrl(row['image_url'] as String),
              label: row['alt'] as String,
              targetKind: row['target_kind'] as String,
              targetId: row['target_id'] as String,
              businessId: (row['business_id'] as String?) ?? '',
              groceryProduct: row['grocery_product'] == true,
              endsAt: DateTime.parse(row['ends_at'] as String),
              ratio: row['size'] == 'compact' ? 3.0 : 2.0,
              fit: row['fit'] == 'contain' ? BoxFit.contain : BoxFit.cover,
              sponsored: row['sponsored'] == true,
              belowCategories: row['placement'] == 'below_categories',
            ),
          )
          .toList(),
      autoplay = (json['autoplay_seconds'] as int?) ?? 0;

  final List<HomeSectionUI> sections;
  final List<HomeCategoryUI> categories;
  final List<HomeSlideUI> slides;
  final int autoplay;
}

class HomeCampaignCarousel extends StatefulWidget {
  const HomeCampaignCarousel({
    super.key,
    required this.slides,
    required this.autoplay,
    required this.onSelect,
  });

  final List<HomeSlideUI> slides;
  final int autoplay;
  final ValueChanged<HomeSlideUI> onSelect;

  @override
  State<HomeCampaignCarousel> createState() => _HomeCampaignCarouselState();
}

class _HomeCampaignCarouselState extends State<HomeCampaignCarousel> {
  final _controller = PageController();
  Timer? _timer;
  Timer? _expiry;
  int _index = 0;
  bool _dragging = false;

  List<HomeSlideUI> get _active => widget.slides
      .where((slide) => slide.endsAt.isAfter(DateTime.now()))
      .toList();

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _schedule();
  }

  @override
  void didUpdateWidget(HomeCampaignCarousel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.autoplay != widget.autoplay ||
        !_sameSlides(oldWidget.slides, widget.slides)) {
      _schedule();
    }
  }

  bool _sameSlides(List<HomeSlideUI> left, List<HomeSlideUI> right) =>
      left.length == right.length &&
      Iterable<int>.generate(left.length).every((i) => left[i] == right[i]);

  void _schedule() {
    _timer?.cancel();
    _expiry?.cancel();
    final active = _active;
    if (active.isEmpty) return;
    final expiration = active
        .map((slide) => slide.endsAt)
        .reduce((left, right) => left.isBefore(right) ? left : right);
    _expiry = Timer(expiration.difference(DateTime.now()), () {
      if (!mounted) return;
      setState(() => _index = 0);
      if (_controller.hasClients) _controller.jumpToPage(0);
      _schedule();
    });
    if (active.length < 2 ||
        widget.autoplay < 4 ||
        MediaQuery.disableAnimationsOf(context) ||
        MediaQuery.accessibleNavigationOf(context)) {
      return;
    }
    _timer = Timer.periodic(Duration(seconds: widget.autoplay), (_) {
      if (!_controller.hasClients ||
          _dragging ||
          ModalRoute.of(context)?.isCurrent != true) {
        return;
      }
      final count = _active.length;
      if (count > 1) {
        _controller.animateToPage(
          (_index + 1) % count,
          duration: const Duration(milliseconds: 300),
          curve: Curves.easeOut,
        );
      }
    });
  }

  @override
  void dispose() {
    _timer?.cancel();
    _expiry?.cancel();
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final slides = _active;
    if (slides.isEmpty) return const SizedBox.shrink();
    final index = _index.clamp(0, slides.length - 1);
    final colors = context.abashyaka;
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 2, 16, 12),
      child: Column(
        children: [
          AspectRatio(
            aspectRatio: slides[index].ratio,
            child: ClipRRect(
              borderRadius: BorderRadius.circular(18),
              child: NotificationListener<ScrollNotification>(
                onNotification: (notification) {
                  if (notification is ScrollStartNotification &&
                      notification.dragDetails != null) {
                    _dragging = true;
                  }
                  if (notification is ScrollEndNotification) _dragging = false;
                  return false;
                },
                child: PageView.builder(
                  controller: _controller,
                  itemCount: slides.length,
                  onPageChanged: (page) => setState(() => _index = page),
                  itemBuilder: (context, index) {
                    final slide = slides[index];
                    final actionable = slide.targetKind != 'none';
                    return Semantics(
                      label: slide.label,
                      button: actionable,
                      child: Material(
                        color: colors.card,
                        child: InkWell(
                          onTap: actionable
                              ? () => widget.onSelect(slide)
                              : null,
                          child: Stack(
                            fit: StackFit.expand,
                            children: [
                              PremiumNetworkImage(
                                imageUrl: slide.imageUrl,
                                fit: slide.fit,
                                errorWidget: Center(child: Text(slide.label)),
                              ),
                              if (slide.sponsored)
                                Align(
                                  alignment: AlignmentDirectional.bottomEnd,
                                  child: Container(
                                    margin: const EdgeInsets.all(8),
                                    padding: const EdgeInsets.symmetric(
                                      horizontal: 8,
                                      vertical: 4,
                                    ),
                                    decoration: BoxDecoration(
                                      color: colors.card,
                                      borderRadius: BorderRadius.circular(8),
                                    ),
                                    child: const Text('Sponsored'),
                                  ),
                                ),
                            ],
                          ),
                        ),
                      ),
                    );
                  },
                ),
              ),
            ),
          ),
          if (slides.length > 1)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Semantics(
                label: 'Slide ${index + 1} of ${slides.length}',
                child: Wrap(
                  spacing: 4,
                  children: [
                    for (var i = 0; i < slides.length; i++)
                      Container(
                        width: i == index ? 16 : 6,
                        height: 6,
                        decoration: BoxDecoration(
                          color: i == index ? colors.accent : colors.border,
                          borderRadius: BorderRadius.circular(3),
                        ),
                      ),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }
}
