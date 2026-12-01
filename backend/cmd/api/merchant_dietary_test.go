package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMerchantDietaryEditing(t *testing.T) {
	db, merchant, _, _, _, shop, other, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`UPDATE businesses SET category_slug=CASE WHEN id=$1 THEN 'restaurant' ELSE 'grocery' END WHERE id IN($1,$2)`, shop, other); err != nil {
		t.Fatal(err)
	}
	create := httptest.NewRequest(http.MethodPost, "/?business_id="+shop, strings.NewReader(`{"name":"Vegetable Curry","price":100,"dietary_type":"veg","is_published":true}`))
	w := httptest.NewRecorder()
	merchantCreateProduct(nil, db, w, create, merchant)
	var created struct {
		Data struct{ ID string }
	}
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &created) != nil || created.Data.ID == "" {
		t.Fatalf("create with dietary label = %d %s", w.Code, w.Body)
	}
	change := func(label string, code int) {
		t.Helper()
		payload, _ := json.Marshal(map[string]string{"dietary_type": label})
		r := httptest.NewRequest(http.MethodPatch, "/?business_id="+shop, strings.NewReader(string(payload)))
		r.SetPathValue("id", created.Data.ID)
		w := httptest.NewRecorder()
		merchantUpdateProduct(nil, db, w, r, merchant)
		if w.Code != code {
			t.Fatalf("update with dietary label %q = %d %s", label, w.Code, w.Body)
		}
	}
	change("invalid", 400)
	change("vegan", 200)
	list := httptest.NewRecorder()
	merchantListProducts(nil, db, list, httptest.NewRequest(http.MethodGet, "/?business_id="+shop, nil), merchant)
	if list.Code != 200 || !strings.Contains(list.Body.String(), `"dietary_type":"vegan"`) {
		t.Fatalf("merchant catalog omitted dietary label: %d %s", list.Code, list.Body)
	}
	change("", 200)
	var removed bool
	if err := db.Get(&removed, `SELECT dietary_type IS NULL FROM products WHERE id=$1`, created.Data.ID); err != nil || !removed {
		t.Fatalf("dietary label was not cleared: %v", err)
	}
}
