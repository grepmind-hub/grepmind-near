import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:abashyaka_mobile/core/data/category_listings_data.dart';
import 'package:abashyaka_mobile/core/models/business.dart';
import 'package:abashyaka_mobile/core/network/api_client.dart';
import 'package:abashyaka_mobile/core/providers/app_provider.dart';
import 'package:abashyaka_mobile/core/providers/local_listings_provider.dart';
import 'package:abashyaka_mobile/core/screens/business_detail_screen.dart';
import 'package:abashyaka_mobile/core/screens/categories_screen.dart';
import 'package:abashyaka_mobile/core/screens/doctor_directory_screen.dart';
import 'package:abashyaka_mobile/core/screens/local_transport_screen.dart';
import 'package:abashyaka_mobile/core/screens/pharmacy_marketplace_screen.dart';
import 'package:abashyaka_mobile/core/screens/search_results_screen.dart';
import 'package:abashyaka_mobile/core/screens/service_pro_screen.dart';
import 'package:abashyaka_mobile/core/theme/app_theme.dart';
import 'package:abashyaka_mobile/core/widgets/premium_network_image.dart';
import 'package:abashyaka_mobile/features/location/location_selection_sheet.dart';

typedef HomeCategoryQuery = ({String category, String city, String locality});
typedef HomeCategoryData = ({
  List<Business> businesses,
  List<({Business business, Product product})> products,
});

const _productCategories = {
  'food',
  'shops',
  'electronics',
  'fashion',
  'home_furniture',
};

final homeCategoryResultsProvider = FutureProvider.autoDispose
    .family<HomeCategoryData, HomeCategoryQuery>((ref, query) async {
      final area = (city: query.city, locality: query.locality);
      final localBusinesses = await ref.watch(
        localListingsProvider(area).future,
      );
      final businesses = localBusinesses
          .where(
            (business) => CategoryListingsData.matchesCategory(
              business.categorySlug,
              query.category,
            ),
          )
          .toList(growable: false);
      if (!_productCategories.contains(query.category)) {
        return (
          businesses: businesses,
          products: <({Business business, Product product})>[],
        );
      }
      final productGroups = await Future.wait(
        businesses.take(4).map((business) async {
          final response = await apiClient.get(
            '/businesses/${business.id}/products',
          );
          final rows =
              (response.data as Map<String, dynamic>)['data'] as List? ?? [];
          return rows
              .cast<Map<String, dynamic>>()
              .map(Product.fromJson)
              .take(4)
              .map((product) => (business: business, product: product));
        }),
      );
      return (
        businesses: businesses,
        products: productGroups.expand((items) => items).take(12).toList(),
      );
    });

HomeCategoryQuery _query(String category, AppLocation location) => (
  category: category,
  city: location.cityName,
  locality: location.localityName,
);

Future<void> refreshHomeCategory(
  WidgetRef ref,
  String category,
  AppLocation location,
) async {
  final provider = homeCategoryResultsProvider(_query(category, location));
  ref.invalidate(
    localListingsProvider((
      city: location.cityName,
      locality: location.localityName,
    )),
  );
  ref.invalidate(provider);
  await ref.read(provider.future);
}

class HomeCategoryResults extends ConsumerWidget {
  const HomeCategoryResults({
    super.key,
    required this.category,
    required this.location,
    this.label,
  });

  final String category;
  final AppLocation location;
  final String? label;

  static const _labels = {
    'food': 'Food & Dining',
    'grocery': 'Grocery & Kirana',
    'shops': 'Shops & Retail',
    'services': 'Services',
    'doctors': 'Doctors & Clinics',
    'medicines': 'Medicines & Pharmacy',
    'cab_auto': 'Transport & Vehicles',
    'beauty_salon': 'Beauty & Salon',
    'electronics': 'Electronics & Mobile',
    'fashion': 'Fashion & Apparel',
    'hotels_stays': 'Hotels & Stays',
    'fitness_wellness': 'Fitness & Wellness',
    'automobile': 'Automobile & Garage',
    'education': 'Education & Coaching',
    'home_furniture': 'Home & Furniture',
    'events_catering': 'Events & Catering',
    'agriculture': 'Agriculture & Farm',
    'construction': 'Construction & Hardware',
  };

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final provider = homeCategoryResultsProvider(_query(category, location));
    final results = ref.watch(provider);
    final label = this.label ?? _labels[category] ?? category;
    final place = location.localityName.isEmpty
        ? location.cityName
        : location.localityName;
    final palette = context.abashyaka;
    return Padding(
      key: ValueKey('home_results_$category'),
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            place.isEmpty ? label : '$label in $place',
            style: Theme.of(context).textTheme.titleLarge
                ?.copyWith(fontWeight: FontWeight.w800),
          ),
          const SizedBox(height: 12),
          results.when(
            loading: () => const Padding(
              padding: EdgeInsets.all(32),
              child: Center(child: CircularProgressIndicator()),
            ),
            error: (_, _) => Column(
              children: [
                const Text('These listings could not be loaded.'),
                TextButton(
                  onPressed: () => ref.invalidate(provider),
                  child: const Text('Retry'),
                ),
              ],
            ),
            data: (data) => Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (data.products.isNotEmpty)
                  LayoutBuilder(
                    builder: (context, constraints) {
                      final twoColumns =
                          constraints.maxWidth >= 300 &&
                          MediaQuery.textScalerOf(context).scale(14) <= 21;
                      return Wrap(
                        spacing: 12,
                        runSpacing: 12,
                        children: [
                          for (final item in data.products)
                            SizedBox(
                              width: twoColumns
                                  ? (constraints.maxWidth - 12) / 2
                                  : constraints.maxWidth,
                              child: _LocalProductCard(
                                product: item.product,
                                business: item.business,
                              ),
                            ),
                        ],
                      );
                    },
                  ),
                if (data.businesses.isNotEmpty && data.products.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: 16, bottom: 4),
                    child: Text(
                      'Local businesses',
                      style: Theme.of(context).textTheme.titleMedium,
                    ),
                  ),
                for (final business in data.businesses.take(6))
                  Card(
                    child: ListTile(
                      leading: Icon(
                        CategoriesScreen.getCategoryIcon(category),
                        color: palette.accent,
                      ),
                      title: Text(business.name),
                      subtitle: Text(business.locality ?? business.city ?? ''),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: () => Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => business.shouldOpenServiceProfile
                              ? ServiceProScreen(business: business)
                              : BusinessDetailScreen(businessId: business.id),
                        ),
                      ),
                    ),
                  ),
                if (data.businesses.isEmpty) ...[
                  Text(
                    place.isEmpty
                        ? 'Select a locality to see local listings.'
                        : 'No listings for this category in $place yet.',
                  ),
                  Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: TextButton(
                      onPressed: () => LocationSelectionSheet.show(context),
                      child: const Text('Change area'),
                    ),
                  ),
                ],
              ],
            ),
          ),
          const SizedBox(height: 12),
          OutlinedButton(
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => switch (category) {
                  'doctors' => const DoctorDirectoryScreen(),
                  'medicines' => const PharmacyMarketplaceScreen(),
                  'cab_auto' => const LocalTransportScreen(),
                  _ => SearchResultsScreen(
                    initialCategory: switch (category) {
                      'food' => 'restaurant',
                      'shops' => 'retail',
                      'services' => 'service',
                      'hotels_stays' => 'hotel',
                      _ => category,
                    },
                    categoryName: label,
                  ),
                },
              ),
            ),
            child: Text('Browse $label'),
          ),
        ],
      ),
    );
  }
}

class _LocalProductCard extends StatelessWidget {
  const _LocalProductCard({required this.product, required this.business});

  final Product product;
  final Business business;

  @override
  Widget build(BuildContext context) {
    final palette = context.abashyaka;
    final image = product.imageUrl;
    final price = product.price;
    final currency = product.currency == 'INR' ? '₹' : '${product.currency} ';
    return Card(
      margin: EdgeInsets.zero,
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: () => Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => BusinessDetailScreen(
              businessId: business.id,
              catalogProductId: product.id,
            ),
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (image != null && image.isNotEmpty)
              PremiumNetworkImage(
                imageUrl: apiClient.resolveMediaUrl(image),
                height: 100,
              )
            else
              ColoredBox(
                color: palette.navActivePill,
                child: SizedBox(
                  height: 100,
                  child: Icon(
                    Icons.shopping_bag_outlined,
                    color: palette.accent,
                  ),
                ),
              ),
            Padding(
              padding: const EdgeInsets.all(12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    product.name,
                    style: Theme.of(context).textTheme.titleSmall,
                  ),
                  Text(
                    business.name,
                    style: Theme.of(context).textTheme.bodySmall
                        ?.copyWith(color: palette.textMuted),
                  ),
                  if (price != null)
                    Wrap(
                      spacing: 6,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: [
                        Text(
                          '$currency${price.toStringAsFixed(price == price.roundToDouble() ? 0 : 2)}',
                          style: Theme.of(context).textTheme.titleSmall
                              ?.copyWith(color: palette.accent),
                        ),
                        if (product.mrp != null && product.mrp! > price)
                          Text(
                            '$currency${product.mrp!.toStringAsFixed(product.mrp! == product.mrp!.roundToDouble() ? 0 : 2)}',
                            style: Theme.of(context).textTheme.bodySmall
                                ?.copyWith(
                                  color: palette.textMuted,
                                  decoration: TextDecoration.lineThrough,
                                ),
                          ),
                        if (product.discountPercent != null &&
                            product.discountPercent! > 0)
                          Container(
                            padding: const EdgeInsets.symmetric(
                              horizontal: 6,
                              vertical: 2,
                            ),
                            decoration: BoxDecoration(
                              color: palette.accentSurface,
                              borderRadius: BorderRadius.circular(6),
                            ),
                            child: Text(
                              '${product.discountPercent}% OFF',
                              style: Theme.of(context).textTheme.labelSmall
                                  ?.copyWith(
                                    color: palette.accent,
                                    fontWeight: FontWeight.w700,
                                  ),
                            ),
                          ),
                      ],
                    ),
                  if (product.stockStatus == 'out_of_stock')
                    const Text('Out of stock'),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}
