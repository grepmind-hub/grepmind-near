package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"testing"

	"grepmind-near/backend/internal/discovery"
	"grepmind-near/backend/pkg/config"
)

func TestMerchantCategoryTaxonomyInLaunchAreas(t *testing.T) {
	db, _, _, owner, _, _, _, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		ALTER TABLE categories ADD COLUMN icon_name text, ADD COLUMN description text, ADD COLUMN sort_order int NOT NULL DEFAULT 0;
		ALTER TABLE businesses ADD COLUMN IF NOT EXISTS onboarding_source text, ADD COLUMN IF NOT EXISTS field_executive_id uuid, ADD COLUMN IF NOT EXISTS is_synthetic boolean NOT NULL DEFAULT false;
		ALTER TABLE products ADD COLUMN food_category text, ADD COLUMN preparation_time_min int;
		ALTER TABLE services ALTER COLUMN id SET DEFAULT gen_random_uuid();
		INSERT INTO categories(slug,name) VALUES ('restaurant','Restaurant & Food'),('medical','Medical & Pharmacy'),('hotel','Hotels & Stays');
	`); err != nil {
		t.Fatal(err)
	}

	hours := make([]createBusinessHour, 7)
	for i := range hours {
		hours[i] = createBusinessHour{Weekday: i, IsClosed: true}
	}
	locations := []createMerchantBusinessRequest{
		{City: "Jajpur", Locality: "Chhatia", PostalCode: "754023", Latitude: 20.6105, Longitude: 86.0270},
		{City: "Cuttack", Locality: "Kuanpal", PostalCode: "754204", Latitude: 20.5348, Longitude: 86.0827},
	}
	// Each application gets distinct premises so the migration 089 duplicate
	// registration guard does not reject legitimate per-category fixtures.
	sequence := 0
	apply := func(place createMerchantBusinessRequest, category string, status int) string {
		t.Helper()
		sequence++
		place.Name, place.CategorySlug = "Synthetic "+category, category
		place.AddressText = fmt.Sprintf("15 Catalog Test Lane %d", sequence)
		place.PhoneE164, place.Hours = "+919990000110", hours
		body, err := json.Marshal(place)
		if err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		createMerchantBusiness(db, response, httptest.NewRequest(http.MethodPost, "/api/v1/merchant/businesses", bytes.NewReader(body)), owner)
		if response.Code != status {
			t.Fatalf("%s/%s returned %d, want %d: %s", place.Locality, category, response.Code, status, response.Body)
		}
		var result struct{ Data struct{ ID string } }
		if status == http.StatusCreated && json.Unmarshal(response.Body.Bytes(), &result) != nil {
			t.Fatal("registration response is invalid")
		}
		return result.Data.ID
	}

	// This reproduces the staging state before the taxonomy seed.
	apply(locations[0], "food", http.StatusCreated)
	migration, err := os.ReadFile("../../migrations/054_business_category_taxonomy.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(migration)); err != nil {
		t.Fatal(err)
	}
	publicSlugs := []string{"food", "grocery", "medicines", "doctors", "cab_auto", "services", "electronics", "shops", "fashion", "hotels_stays", "fitness_wellness", "beauty_salon", "automobile", "education", "home_furniture", "events_catering", "agriculture", "construction"}
	catalog := discovery.NewService(db, &config.Config{Env: "test"})
	readCatalog := func(businessID, kind string) int {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/catalog", nil)
		r.SetPathValue("id", businessID)
		result := httptest.NewRecorder()
		if kind == "products" {
			catalog.ListProducts(result, r)
		} else {
			catalog.ListServices(result, r)
		}
		var reply struct{ Data []json.RawMessage }
		if result.Code != http.StatusOK || json.Unmarshal(result.Body.Bytes(), &reply) != nil {
			t.Fatalf("read %s: %d %s", kind, result.Code, result.Body)
		}
		return len(reply.Data)
	}
	for _, area := range locations {
		for _, category := range publicSlugs {
			businessID := apply(area, category, http.StatusCreated)
			var state, stored string
			if err := db.QueryRow(`SELECT status,category_slug FROM businesses WHERE id=$1`, businessID).Scan(&state, &stored); err != nil {
				t.Fatal(err)
			}
			if state != "pending" || stored != merchantRegistrationStorageSlug(category) {
				t.Fatalf("invalid mapped business status or slug: %s / %s", state, stored)
			}
			product := httptest.NewRecorder()
			merchantCreateProduct(nil, db, product, httptest.NewRequest(http.MethodPost, "/?business_id="+businessID,
				bytes.NewBufferString(`{"name":"Catalog Product","price":100,"is_published":true}`)), owner)
			service := httptest.NewRecorder()
			merchantCreateService(nil, db, service, httptest.NewRequest(http.MethodPost, "/?business_id="+businessID,
				bytes.NewBufferString(`{"name":"Catalog Service","indicative_price_min":100,"is_active":true}`)), owner)
			if product.Code != 201 || service.Code != 201 {
				t.Fatalf("%s/%s catalog writes: %d %s / %d %s", area.Locality, category, product.Code, product.Body, service.Code, service.Body)
			}
			if got := readCatalog(businessID, "products"); got != 0 {
				t.Fatalf("pending business exposed %d product(s)", got)
			}
			if _, err := db.Exec(`UPDATE businesses SET status='approved' WHERE id=$1`, businessID); err != nil {
				t.Fatal(err)
			}
			if got := []int{readCatalog(businessID, "products"), readCatalog(businessID, "services")}; !reflect.DeepEqual(got, []int{1, 1}) {
				t.Fatalf("%s/%s approved catalog returned %v, want one product and one service", area.Locality, category, got)
			}
			for _, filter := range []string{category, stored} {
				result := httptest.NewRecorder()
				params := url.Values{"city": {area.City}, "category_slug": {filter}}
				catalog.SearchBusinesses(result, httptest.NewRequest(http.MethodGet, "/businesses?"+params.Encode(), nil))
				var reply struct{ Data []discovery.Business }
				if result.Code != http.StatusOK || json.Unmarshal(result.Body.Bytes(), &reply) != nil {
					t.Fatalf("%s/%s discovery returned %d: %s", area.Locality, filter, result.Code, result.Body)
				}
				found := false
				for _, business := range reply.Data {
					found = found || business.ID == businessID
				}
				if !found {
					t.Fatalf("%s/%s missing approved merchant through filter %s", area.Locality, category, filter)
				}
			}
		}
		apply(area, "unknown-category", http.StatusBadRequest)
	}
	if _, err := db.Exec(`UPDATE categories SET is_active=false WHERE slug='food'`); err != nil {
		t.Fatal(err)
	}
	apply(locations[0], "food", http.StatusBadRequest)
}
