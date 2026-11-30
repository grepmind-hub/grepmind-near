package discovery

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const listingPageSize = 24

// Use the same eligibility rules for public search and the administrative explanation.
// The optional pack columns are absent in databases that predate product packs.
const localListingSQL = `
WITH merchants AS (
	SELECT b.*, CASE
		WHEN b.status <> 'approved' THEN 'merchant_' || b.status
		WHEN b.is_synthetic AND NOT $5 THEN 'qa_only'
		WHEN $1<>'' AND (lower(btrim(coalesce(b.city,'')))<>lower($1) OR lower(btrim(coalesce(b.locality,'')))<>lower($2)) THEN 'locality_mismatch'
		WHEN NOT EXISTS (
			SELECT FROM platform_delivery_localities l JOIN platform_districts d ON d.id=l.district_id
			WHERE lower(d.name)=lower(btrim(b.city)) AND lower(l.name)=lower(btrim(b.locality))
				AND d.is_active AND l.is_active AND l.merchant_discovery_enabled
		) THEN 'locality_unavailable'
		ELSE 'visible'
	END AS discoverability
	FROM businesses b
	WHERE ($4::uuid IS NULL OR b.id=$4)
		AND ($4::uuid IS NOT NULL OR (b.status='approved' AND lower(btrim(b.city))=lower($1) AND lower(btrim(b.locality))=lower($2)))
), listings AS (
	SELECT b.id, 'shop' AS kind, b.id AS business_id, b.name, b.description, b.discoverability AS visibility
	FROM merchants b WHERE $7 IN ('all','shop')
	UNION ALL
	SELECT p.id, 'product', b.id, p.name, p.description,
		CASE WHEN b.discoverability<>'visible' THEN b.discoverability WHEN NOT p.is_published THEN 'draft' ELSE 'visible' END
	FROM merchants b JOIN products p ON p.business_id=b.id
	WHERE $7 IN ('all','product') AND to_jsonb(p)->>'pack_parent_id' IS NULL
		AND COALESCE((to_jsonb(p)->>'pack_archived')::boolean,false)=false
	UNION ALL
	SELECT s.id, 'service', b.id, s.name, s.description,
		CASE WHEN b.discoverability<>'visible' THEN b.discoverability WHEN NOT s.is_active THEN 'inactive_service' ELSE 'visible' END
	FROM merchants b JOIN services s ON s.business_id=b.id WHERE $7 IN ('all','service')
), page AS (
	SELECT a.*, b.name AS business_name, COALESCE(b.city,'') AS city, COALESCE(b.locality,'') AS locality
	FROM listings a JOIN merchants b ON b.id=a.business_id
	WHERE ($4::uuid IS NOT NULL OR a.visibility='visible')
		AND ($3='' OR strpos(lower(concat_ws(' ',a.name,a.description,b.name)),lower($3))>0)
	ORDER BY CASE WHEN lower(a.name)=lower($3) THEN 0
		WHEN starts_with(lower(a.name),lower($3)) THEN 1 ELSE 2 END,
		lower(a.name), a.kind, a.id LIMIT 25 OFFSET $6
)
SELECT jsonb_build_object(
	'id', a.id, 'kind', a.kind, 'name', a.name, 'business_id', a.business_id, 'business_name', a.business_name,
	'city', a.city, 'locality', a.locality, 'visibility', a.visibility,
	'description', CASE WHEN $4::uuid IS NULL THEN a.description END,
	'ordering_enabled', CASE WHEN $4::uuid IS NULL AND p.id IS NOT NULL AND
		((b.delivery_enabled AND b.category_slug IN ('restaurant','cafe','bakery','grocery','supermarket'))
		 OR b.category_slug IN ('shops','retail','general','tailor','tailoring','stationery','gifting','electronics','fashion','home_furniture'))
		THEN true ELSE false END,
	'product', CASE WHEN $4::uuid IS NULL AND p.id IS NOT NULL THEN jsonb_build_object(
		'id', p.id, 'business_id', p.business_id, 'name', p.name, 'price', p.price, 'currency', p.currency,
		'is_published', p.is_published, 'stock_status', p.stock_status, 'inventory_mode', p.inventory_mode,
		'available_quantity', p.available_quantity, 'image_url', p.image_url, 'unit_label', to_jsonb(p)->>'unit_label',
		'has_packs', COALESCE((to_jsonb(p)->>'has_packs')::boolean,false),
		'packs', CASE WHEN COALESCE((to_jsonb(p)->>'has_packs')::boolean,false) THEN COALESCE((
			SELECT jsonb_agg(jsonb_build_object('id', v.id, 'business_id', v.business_id,
				'name', concat(p.name,' / ',to_jsonb(v)->>'unit_label'), 'unit_label', to_jsonb(v)->>'unit_label',
				'price', v.price, 'currency', v.currency, 'is_published', v.is_published,
				'stock_status', v.stock_status, 'inventory_mode', v.inventory_mode, 'available_quantity', v.available_quantity)
				ORDER BY (to_jsonb(v)->>'pack_position')::int, v.id)
			FROM products v WHERE v.business_id=p.business_id AND v.is_published
				AND to_jsonb(v)->>'pack_parent_id'=p.id::text
				AND NOT COALESCE((to_jsonb(v)->>'pack_archived')::boolean,false)
		),'[]'::jsonb) ELSE '[]'::jsonb END
	) END,
	'service', CASE WHEN $4::uuid IS NULL AND s.id IS NOT NULL THEN jsonb_build_object(
		'id',s.id,'business_id',s.business_id,'name',s.name,'description',s.description,
		'indicative_price_min',s.indicative_price_min,'indicative_price_max',s.indicative_price_max,
		'currency',s.currency,'is_active',s.is_active
	) END,
	'booking_available', CASE WHEN $4::uuid IS NULL AND s.id IS NOT NULL THEN EXISTS(
		SELECT FROM availability_slots v
		WHERE v.business_id=b.id AND v.status='open' AND v.starts_at>now() AND v.booked_count<v.capacity
	) ELSE false END
)
FROM page a JOIN merchants b ON b.id=a.business_id
LEFT JOIN products p ON a.kind='product' AND p.id=a.id
LEFT JOIN services s ON a.kind='service' AND s.id=a.id
ORDER BY CASE WHEN lower(a.name)=lower($3) THEN 0
	WHEN starts_with(lower(a.name),lower($3)) THEN 1 ELSE 2 END, lower(a.name), a.kind, a.id`

// SearchLocalListings returns public matches in the customer-selected locality.
func (s *Service) SearchLocalListings(w http.ResponseWriter, r *http.Request) {
	s.listLocalListings(w, r, nil)
}

// AdminLocalListingVisibility lists the merchant's items even when hidden from customers.
func (s *Service) AdminLocalListingVisibility(w http.ResponseWriter, r *http.Request) {
	businessID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, 400, "INVALID_BUSINESS", "Choose a valid merchant.")
		return
	}
	s.listLocalListings(w, r, &businessID)
}

func (s *Service) listLocalListings(w http.ResponseWriter, r *http.Request, business *uuid.UUID) {
	params := r.URL.Query()
	city, locality, query := strings.TrimSpace(params.Get("city")), strings.TrimSpace(params.Get("locality")), strings.TrimSpace(params.Get("q"))
	kind := params.Get("kind")
	if kind == "" {
		kind = "all"
	}
	offset := 0
	var err error
	if params.Get("offset") != "" {
		offset, err = strconv.Atoi(params.Get("offset"))
	}
	if err != nil || offset < 0 || offset > 10000 ||
		utf8.RuneCountInString(city) > 120 || utf8.RuneCountInString(locality) > 120 || utf8.RuneCountInString(query) > 100 ||
		(city == "") != (locality == "") || (business == nil && (city == "" || query == "")) ||
		(kind != "all" && kind != "shop" && kind != "product" && kind != "service") {
		writeError(w, 400, "INVALID_SEARCH", "Check the city, locality and search filters.")
		return
	}
	rows := []json.RawMessage{}
	if err := s.db.SelectContext(r.Context(), &rows, localListingSQL, city, locality, query, business, s.allowSynthetic(r), offset, kind); err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Could not load listings. Try again.")
		return
	}
	hasMore := len(rows) > listingPageSize
	if hasMore {
		rows = rows[:listingPageSize]
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, envelope{"data": rows, "meta": map[string]any{"has_more": hasMore, "next_offset": offset + len(rows)}})
}
