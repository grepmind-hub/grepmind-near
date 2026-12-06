package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/discovery"
	"grepmind-near/backend/pkg/config"
)

func TestMerchantProductCodes(t *testing.T) {
	db, merchant, _, _, _, shop, otherShop, legacyProduct, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		ALTER TABLE businesses ADD COLUMN IF NOT EXISTS is_synthetic boolean DEFAULT false;
		ALTER TABLE products ADD COLUMN food_category text, ADD COLUMN preparation_time_min int;
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE businesses SET category_slug='grocery',city='Cuttack',locality='Kuanpal' WHERE id=$1`, shop); err != nil {
		t.Fatal(err)
	}
	prefix := func(shop string) string {
		t.Helper()
		var value string
		if err := db.Get(&value, `SELECT merchant_code FROM businesses WHERE id=$1`, shop); err != nil {
			t.Fatal(err)
		}
		return value
	}
	readCode := func(id string) string {
		t.Helper()
		var value string
		if err := db.Get(&value, `SELECT product_code FROM products WHERE id=$1`, id); err != nil {
			t.Fatal(err)
		}
		return value
	}
	if got, want := readCode(legacyProduct), prefix(otherShop)+"-1"; got != want {
		t.Fatalf("legacy product backfill = %q, want %q", got, want)
	}
	shopPrefix := prefix(shop)
	merchantCreate := func(name string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/?business_id="+shop, strings.NewReader(
			fmt.Sprintf(`{"name":%q,"price":100,"is_published":true}`, name)))
		w := httptest.NewRecorder()
		merchantCreateProduct(nil, db, w, r, merchant)
		return w
	}
	readCreated := func(w *httptest.ResponseRecorder, status int) (id, code string) {
		t.Helper()
		var result struct {
			Data struct {
				ID          string `json:"id"`
				ProductCode string `json:"product_code"`
			}
		}
		if w.Code != status || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("catalog create returned %d: %s", w.Code, w.Body)
		}
		return result.Data.ID, result.Data.ProductCode
	}
	firstID, firstCode := readCreated(merchantCreate("First product"), http.StatusCreated)
	if want := shopPrefix + "-1"; firstCode != want {
		t.Fatalf("merchant create code = %q, want %q", firstCode, want)
	}
	key := uuid.NewString()
	adminCreate := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Second product","price":200,"is_published":true}`))
		r.SetPathValue("id", shop)
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		adminCreateMerchantProduct(nil, db, w, r, merchant)
		return w
	}
	secondID, secondCode := readCreated(adminCreate(), http.StatusCreated)
	retryID, retryCode := readCreated(adminCreate(), http.StatusOK)
	if secondCode != shopPrefix+"-2" || secondID != retryID || secondCode != retryCode {
		t.Fatalf("admin product code or retry changed: %q / %q", secondCode, retryCode)
	}
	patch := httptest.NewRequest(http.MethodPatch, "/?business_id="+shop, strings.NewReader(`{"name":"Renamed product"}`))
	patch.SetPathValue("id", firstID)
	response := httptest.NewRecorder()
	merchantUpdateProduct(nil, db, response, patch, merchant)
	if response.Code != http.StatusOK || readCode(firstID) != firstCode {
		t.Fatalf("product code changed on edit: %d %s", response.Code, response.Body)
	}
	privateCatalog := func(admin bool) string {
		r := httptest.NewRequest(http.MethodGet, "/?business_id="+shop, nil)
		r.SetPathValue("id", shop)
		w := httptest.NewRecorder()
		if admin {
			adminListMerchantProducts(nil, db, w, r, merchant)
		} else {
			merchantListProducts(nil, db, w, r, merchant)
		}
		if w.Code != http.StatusOK {
			t.Fatalf("private catalog returned %d: %s", w.Code, w.Body)
		}
		return w.Body.String()
	}
	for _, admin := range []bool{true, false} {
		if body := privateCatalog(admin); !strings.Contains(body, firstCode) || !strings.Contains(body, secondCode) {
			t.Fatal("private catalog omitted product codes")
		}
	}
	public := discovery.NewService(db, &config.Config{Env: "test"})
	for _, path := range []string{"/products", "/grocery?city=Cuttack&locality=Kuanpal"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.SetPathValue("id", shop)
		w := httptest.NewRecorder()
		if path == "/products" {
			public.ListProducts(w, r)
		} else {
			public.LocalGroceryProducts(w, r)
		}
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), firstID) || strings.Contains(w.Body.String(), "product_code") {
			t.Fatalf("customer catalog failed or exposed an internal code: %d %s", w.Code, w.Body)
		}
	}
	remove := httptest.NewRequest(http.MethodDelete, "/?business_id="+shop, nil)
	remove.SetPathValue("id", firstID)
	response = httptest.NewRecorder()
	merchantDeleteProduct(nil, db, response, remove, merchant)
	if response.Code != http.StatusOK || readCode(firstID) != firstCode {
		t.Fatalf("retired code lost: %d %s", response.Code, response.Body)
	}
	for _, admin := range []bool{true, false} {
		if strings.Contains(privateCatalog(admin), firstCode) {
			t.Fatal("retired code appeared in active catalog")
		}
	}
	afterDelete := httptest.NewRecorder()
	public.LocalGroceryProducts(afterDelete, httptest.NewRequest(
		http.MethodGet, "/grocery?city=Cuttack&locality=Kuanpal", nil))
	if afterDelete.Code != http.StatusOK || strings.Contains(afterDelete.Body.String(), firstID) {
		t.Fatal("retired product appeared in the public Grocery catalog")
	}
	_, thirdCode := readCreated(merchantCreate("Replacement product"), http.StatusCreated)
	if thirdCode != shopPrefix+"-3" {
		t.Fatalf("replacement code = %q, want next unused number", thirdCode)
	}
	const concurrentCount = 6
	var requests sync.WaitGroup
	results := make(chan *httptest.ResponseRecorder, concurrentCount)
	for i := range concurrentCount {
		requests.Add(1)
		go func() {
			defer requests.Done()
			results <- merchantCreate(fmt.Sprintf("Concurrent product %d", i))
		}()
	}
	requests.Wait()
	close(results)
	allocated := make(map[string]bool, concurrentCount)
	for w := range results {
		_, code := readCreated(w, http.StatusCreated)
		allocated[code] = true
	}
	for i := 4; i < 4+concurrentCount; i++ {
		if !allocated[fmt.Sprintf("%s-%d", shopPrefix, i)] {
			t.Fatalf("concurrent code missing at number %d", i)
		}
	}
}
