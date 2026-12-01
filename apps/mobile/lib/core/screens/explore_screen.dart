import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:grepmind_mobile/core/providers/app_provider.dart';
import 'package:grepmind_mobile/core/screens/categories_screen.dart';
import 'package:grepmind_mobile/core/screens/nearby_map_screen.dart';
import 'package:grepmind_mobile/core/screens/search_results_screen.dart';
import 'package:grepmind_mobile/core/theme/app_theme.dart';
import 'package:grepmind_mobile/core/widgets/discovery_controls.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_background.dart';
import 'package:grepmind_mobile/core/widgets/fluid_wave_painter.dart';
import 'package:grepmind_mobile/features/location/location_selection_sheet.dart';

class ExploreScreen extends ConsumerStatefulWidget {
  const ExploreScreen({super.key});

  @override
  ConsumerState<ExploreScreen> createState() => _ExploreScreenState();
}

class _ExploreScreenState extends ConsumerState<ExploreScreen> {
  final _search = TextEditingController();
  String _query = '';
  bool _showMap = false;

  @override
  void dispose() {
    _search.dispose();
    super.dispose();
  }

  void _openSearch(String value) {
    FocusScope.of(context).unfocus();
    final query = value.trim();
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) =>
            SearchResultsScreen(initialQuery: query.isEmpty ? null : query),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final location = ref.watch(appLocationProvider);
    return Scaffold(
      backgroundColor: context.abashyaka.canvas,
      body: SafeArea(
        child: Column(
          children: [
            FluidWaveBackground(
              variant: FluidWaveVariant.compact,
              child: Padding(
                padding: const EdgeInsets.fromLTRB(16, 10, 16, 12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text(
                      'Explore',
                      style: Theme.of(context).textTheme.titleLarge?.copyWith(
                        color: AbashyakaColors.pureWhite,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: DiscoveryLocationButton(
                        label: location.displayName.isEmpty
                            ? 'Choose locality'
                            : location.displayName,
                        foregroundColor: AbashyakaColors.pureWhite,
                        onPressed: () => LocationSelectionSheet.show(context),
                      ),
                    ),
                    if (!_showMap)
                      DiscoverySearchField(
                        controller: _search,
                        hint: 'Find a category or search nearby',
                        onChanged: (value) => setState(() => _query = value),
                        onSubmitted: _openSearch,
                      ),
                  ],
                ),
              ),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 4),
              child: SegmentedButton<bool>(
                style: ButtonStyle(
                  foregroundColor: WidgetStateProperty.resolveWith(
                    (states) => states.contains(WidgetState.selected)
                        ? context.abashyaka.navActiveText
                        : context.abashyaka.textPrimary,
                  ),
                  backgroundColor: WidgetStateProperty.resolveWith(
                    (states) => states.contains(WidgetState.selected)
                        ? context.abashyaka.navActivePill
                        : context.abashyaka.card,
                  ),
                ),
                segments: const [
                  ButtonSegment(
                    value: false,
                    label: Text('Categories'),
                    icon: Icon(Icons.grid_view_rounded),
                  ),
                  ButtonSegment(
                    value: true,
                    label: Text('Map'),
                    icon: Icon(Icons.map_outlined),
                  ),
                ],
                selected: {_showMap},
                onSelectionChanged: (selected) {
                  FocusScope.of(context).unfocus();
                  setState(() => _showMap = selected.single);
                },
              ),
            ),
            Expanded(
              child: _showMap
                  ? const NearbyMapScreen(embedded: true)
                  : CategoryDirectory(query: _query, grid: true),
            ),
          ],
        ),
      ),
    );
  }
}
