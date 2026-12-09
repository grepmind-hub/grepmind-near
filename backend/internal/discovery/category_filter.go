package discovery

import "context"

// RetailProductSlugsSQL is a server-owned SQL list used to identify retail order labels.
const RetailProductSlugsSQL = "'shops','retail','general','tailor','tailoring','stationery','gifting','electronics','fashion','home_furniture'"

// RetailPickupAvailable keeps direct cart and quote calls in approved areas.
func RetailPickupAvailable(ctx context.Context, db interface {
	GetContext(context.Context, interface{}, string, ...interface{}) error
}, businessID string) bool {
	var active bool
	return db.GetContext(ctx, &active, `SELECT EXISTS(
		SELECT FROM businesses b
		JOIN platform_districts d ON lower(d.name)=lower(btrim(b.city))
		JOIN platform_delivery_localities l ON l.district_id=d.id AND lower(l.name)=lower(btrim(b.locality))
		WHERE b.id=$1 AND b.status='approved' AND d.is_active AND l.is_active AND l.merchant_discovery_enabled
	)`, businessID) == nil && active
}

// RetailProductCategory identifies the local retail categories that support pickup checkout.
func RetailProductCategory(slug string) string {
	switch slug {
	case "shops", "retail", "general", "tailor", "tailoring", "stationery", "gifting":
		return "shops"
	case "electronics", "fashion", "home_furniture":
		return slug
	default:
		return ""
	}
}

// MerchantProductOrderingEnabled applies to the existing Food/Grocery workflow
// and separately to published retail products offered for pickup.
func MerchantProductOrderingEnabled(category string, deliveryEnabled bool) bool {
	if RetailProductCategory(category) != "" {
		return true
	}
	switch category {
	case "restaurant", "cafe", "bakery", "grocery", "supermarket":
		return deliveryEnabled
	default:
		return false
	}
}

// Expand top-level category filters across the public slug and the legacy
// slugs used by existing merchants and older category shortcuts.
func businessCategorySlugs(slug string) []string {
	switch slug {
	case "":
		return []string{}
	case "food", "restaurant":
		return []string{"food", "restaurant", "cafe", "bakery"}
	case "grocery":
		return []string{"grocery", "kirana", "supermarket"}
	case "medicines", "medical":
		return []string{"medicines", "medical", "pharmacy"}
	case "doctors":
		return []string{"doctors", "doctor", "clinic", "hospital"}
	case "cab_auto", "transport":
		return []string{"cab_auto", "cab", "auto", "transport", "passenger_transport"}
	case "services", "service":
		return []string{"services", "service", "electrician", "plumber", "carpenter", "home_painting_decor", "painting", "ac_mechanic", "ac_repair", "refrigerator_repair", "washing_machine_repair", "tv_electronics_repair", "ro_water_purifier", "computer_laptop_repair", "mobile_repair", "cleaning", "home_cleaning", "pest_control", "mason_construction", "welder_fabrication", "tailoring", "laundry", "cctv_installation", "inverter_battery", "solar_installation", "vehicle_repair", "gardening", "packers_movers", "grocery", "shops"}
	case "shops", "retail":
		return []string{"shops", "retail", "general", "tailor", "tailoring", "stationery", "gifting"}
	case "hotels_stays", "hotel":
		return []string{"hotels_stays", "hotel", "stays"}
	case "fitness_wellness":
		return []string{"fitness_wellness", "fitness", "sports_fitness"}
	case "beauty_salon":
		return []string{"beauty_salon", "salon", "beauty"}
	case "automobile":
		return []string{"automobile", "automotive", "auto_repair"}
	case "construction":
		return []string{"construction", "hardware"}
	default:
		return []string{slug}
	}
}
