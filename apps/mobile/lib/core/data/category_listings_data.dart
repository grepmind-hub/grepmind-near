/// Maps saved business slugs to the shared customer taxonomy.
abstract final class CategoryListingsData {
  static String canonicalSlug(String slug) {
    final key = slug.trim().toLowerCase();
    return switch (key) {
      'restaurant' || 'cafe' || 'bakery' => 'food',
      'kirana' || 'supermarket' => 'grocery',
      'medical' || 'pharmacy' => 'medicines',
      'doctor' || 'clinic' || 'hospital' => 'doctors',
      'transport' || 'cab' || 'auto' || 'passenger_transport' => 'cab_auto',
      'service' ||
      'electrician' ||
      'plumber' ||
      'carpenter' ||
      'home_painting_decor' ||
      'painting' ||
      'ac_mechanic' ||
      'cleaning' ||
      'pest_control' => 'services',
      'retail' ||
      'general' ||
      'tailor' ||
      'tailoring' ||
      'stationery' ||
      'gifting' => 'shops',
      'hotel' || 'stays' => 'hotels_stays',
      'fitness' || 'sports_fitness' => 'fitness_wellness',
      'salon' || 'beauty' => 'beauty_salon',
      'automotive' || 'auto_repair' => 'automobile',
      'hardware' => 'construction',
      _ => key,
    };
  }

  static bool matchesCategory(String? itemSlug, String? targetSlug) {
    final target = targetSlug?.trim().toLowerCase();
    if (target == null || target.isEmpty || target == 'all') return true;
    if (itemSlug == null || itemSlug.trim().isEmpty) return false;
    // A specific trade filter still selects only that trade.
    if (const {
      'electrician',
      'plumber',
      'carpenter',
      'ac_mechanic',
      'home_painting_decor',
      'cleaning',
      'pest_control',
      'tailor',
      'stationery',
      'gifting',
      'hardware',
    }.contains(target)) {
      return itemSlug.trim().toLowerCase() == target;
    }
    return canonicalSlug(itemSlug) == canonicalSlug(target);
  }
}
