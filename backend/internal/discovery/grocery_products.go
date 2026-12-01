package discovery

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const localProductPageSize = 24

const publicProductPacks = `COALESCE((
	SELECT jsonb_agg(jsonb_build_object('id', v.id, 'business_id', p.business_id,
		'name', concat(p.name, ' · ', v.unit_label), 'unit_label', v.unit_label,
		'price', v.price, 'mrp', v.mrp, 'currency', v.currency, 'stock_status', v.stock_status,
		'inventory_mode', v.inventory_mode, 'available_quantity', v.available_quantity, 'is_published', true)
		ORDER BY v.pack_position, v.id)
	FROM products v WHERE v.pack_parent_id=p.id AND v.is_published
), '[]'::jsonb)`

// Match the approved locality, then read merchant-owned product rows.
const localProductScope = `
	WITH area AS (
		SELECT l.delivery_enabled AND %s AS delivers
		FROM platform_delivery_localities l JOIN platform_districts d ON d.id=l.district_id
		WHERE lower(d.name)=lower($1) AND lower(l.name)=lower($2)
			AND d.is_active AND l.is_active AND l.merchant_discovery_enabled
		LIMIT 1
	)
`

const localProductFilter = `
	FROM products p
	JOIN businesses b ON b.id=p.business_id
	CROSS JOIN area
	WHERE b.status='approved' AND p.is_published AND p.pack_parent_id IS NULL
		AND b.category_slug IN (%s)
		AND lower(btrim(b.city))=lower($1) AND lower(btrim(b.locality))=lower($2)
		AND ($3 OR NOT b.is_synthetic)
		AND ($4::uuid IS NULL OR b.id=$4)
`

// LocalGroceryProducts powers the customer Grocery screen.
func (s *Service) LocalGroceryProducts(w http.ResponseWriter, r *http.Request) {
	s.localShoppingProducts(w, r, "grocery")
}

// LocalFoodProducts lists dishes sold by approved merchants in the selected locality.
func (s *Service) LocalFoodProducts(w http.ResponseWriter, r *http.Request) {
	s.localShoppingProducts(w, r, "food")
}

func (s *Service) LocalRetailProducts(w http.ResponseWriter, r *http.Request) {
	vertical := RetailProductCategory(r.URL.Query().Get("vertical"))
	if vertical == "" {
		writeError(w, http.StatusBadRequest, "INVALID_RETAIL_CATEGORY", "Choose Shops, Electronics, Fashion or Home & Furniture.")
		return
	}
	s.localShoppingProducts(w, r, vertical)
}

func (s *Service) localShoppingProducts(w http.ResponseWriter, r *http.Request, vertical string) {
	areaFlag := "l.grocery_delivery_enabled"
	orderable := "b.delivery_enabled AND b.category_slug IN ('grocery', 'supermarket')"
	groupColumn := "p.grocery_category"
	foodFields := ""
	switch vertical {
	case "food":
		areaFlag = "l.food_delivery_enabled"
		orderable = "b.delivery_enabled AND b.category_slug IN ('restaurant', 'cafe', 'bakery')"
		groupColumn = "p.food_category"
		foodFields = "'food_category', p.food_category, 'dietary_type', p.dietary_type, "
	case "grocery":
	default:
		areaFlag = "false"
		orderable = "true"
	}
	invalidFilter := "INVALID_" + strings.ToUpper(vertical) + "_FILTER"
	params := r.URL.Query()
	city := strings.TrimSpace(params.Get("city"))
	locality := strings.TrimSpace(params.Get("locality"))
	query := strings.TrimSpace(params.Get("q"))
	group := strings.TrimSpace(params.Get("category"))
	offset := 0
	var err error
	if raw := params.Get("offset"); raw != "" {
		offset, err = strconv.Atoi(raw)
	}
	if err != nil || offset < 0 || offset > 1000000 ||
		utf8.RuneCountInString(city) > 100 || utf8.RuneCountInString(locality) > 100 ||
		utf8.RuneCountInString(query) > 100 || utf8.RuneCountInString(group) > 80 {
		writeError(w, http.StatusBadRequest, invalidFilter, "Check the "+vertical+" filters and try again.")
		return
	}
	var businessID *uuid.UUID
	if value := params.Get("business_id"); value != "" {
		id, err := uuid.Parse(value)
		if err != nil {
			writeError(w, http.StatusBadRequest, invalidFilter, "Select a valid shop.")
			return
		}
		businessID = &id
	}
	var productID *uuid.UUID
	if value := params.Get("product_id"); value != "" {
		id, err := uuid.Parse(value)
		if err != nil {
			writeError(w, http.StatusBadRequest, invalidFilter, "Select a valid product.")
			return
		}
		productID = &id
	}
	products := []json.RawMessage{}
	groups := []string{}
	if city != "" && locality != "" {
		ctx := r.Context()
		synthetic := s.allowSynthetic(r)
		// The SQL fragments above are server-owned; all request values are bound.
		scope := fmt.Sprintf(localProductScope, areaFlag)
		// These slugs come exclusively from the server's category mapping.
		filter := fmt.Sprintf(localProductFilter, "'"+strings.Join(businessCategorySlugs(vertical), "','")+"'")
		itemsSQL := scope + `
			SELECT jsonb_build_object(
				'product', jsonb_build_object('id', p.id, 'business_id', p.business_id,
					'name', p.name, 'description', p.description, 'price', p.price,
					'currency', p.currency, 'stock_status', p.stock_status, 'inventory_mode', p.inventory_mode,
					'available_quantity', p.available_quantity, 'is_published', p.is_published,
					'image_url', p.image_url, 'unit_label', p.unit_label, 'mrp', p.mrp, 'grocery_category', p.grocery_category,
					` + foodFields + `'packs', ` + publicProductPacks + `),
				'business_name', b.name,
				'ordering_enabled', ` + orderable + `,
				'delivery_enabled', b.delivery_enabled AND area.delivers)
		` + filter + fmt.Sprintf(`
			AND ($5='' OR strpos(lower(concat_ws(' ',p.name,%[1]s,b.name)),lower($5))>0)
			AND ($6='' OR lower(btrim(%[1]s))=lower($6)) AND ($9::uuid IS NULL OR p.id=$9)
			ORDER BY lower(p.name), p.id LIMIT $7 OFFSET $8`, groupColumn)
		if err := s.db.SelectContext(ctx, &products, itemsSQL, city, locality, synthetic, businessID, query, group, localProductPageSize+1, offset, productID); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load "+vertical+" products.")
			return
		}
		if offset == 0 {
			groupsSQL := scope + " SELECT DISTINCT lower(btrim(" + groupColumn + ")) " + filter +
				" AND btrim(" + groupColumn + ")<>'' ORDER BY 1 LIMIT 32"
			if err := s.db.SelectContext(ctx, &groups, groupsSQL, city, locality, synthetic, businessID); err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load "+vertical+" categories.")
				return
			}
		}
	}
	hasMore := len(products) > localProductPageSize
	if hasMore {
		products = products[:localProductPageSize]
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, envelope{"data": products, "meta": map[string]any{
		"request_id": "local-" + vertical + "-products", "has_more": hasMore, "next_offset": offset + len(products), "categories": groups,
	}})
}
