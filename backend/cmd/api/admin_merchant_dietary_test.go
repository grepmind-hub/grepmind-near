package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestAdminMerchantDietaryType(t *testing.T) {
	db, admin, _, _, _, restaurant, shop, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`UPDATE businesses SET category_slug='restaurant' WHERE id=$1`, restaurant); err != nil {
		t.Fatal(err)
	}
	create := func(business, dietary string, want int) adminMerchantProduct {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(fmt.Sprintf(`{"name":"Menu item","price":100,"dietary_type":%q}`, dietary)))
		r.SetPathValue("id", business)
		r.Header.Set("Idempotency-Key", uuid.NewString())
		w := httptest.NewRecorder()
		adminCreateMerchantProduct(nil, db, w, r, admin)
		var reply struct{ Data adminMerchantProduct }
		if w.Code != want || json.Unmarshal(w.Body.Bytes(), &reply) != nil {
			t.Fatalf("create returned %d: %s", w.Code, w.Body)
		}
		return reply.Data
	}
	item := create(restaurant, "veg", http.StatusCreated)
	if item.DietaryType != "veg" {
		t.Fatalf("created dietary type = %q", item.DietaryType)
	}
	create(restaurant, "invalid", http.StatusBadRequest)
	create(shop, "veg", http.StatusBadRequest)
	for _, dietary := range []string{"non_veg", "egg", "vegan", ""} {
		r := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(fmt.Sprintf(`{"updated_at":%q,"dietary_type":%q}`, item.UpdatedAt.Format("2006-01-02T15:04:05.999999999Z07:00"), dietary)))
		r.SetPathValue("id", restaurant)
		r.SetPathValue("productId", item.ID)
		w := httptest.NewRecorder()
		adminUpdateMerchantProduct(nil, db, w, r, admin)
		var reply struct{ Data adminMerchantProduct }
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Data.DietaryType != dietary {
			t.Fatalf("edit returned %d: %s", w.Code, w.Body)
		}
		item = reply.Data
	}
}
