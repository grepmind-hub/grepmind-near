package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/operations"
)

func TestMerchantPackCartPricing(t *testing.T) {
	db, admin, _, customer, _, shop, _, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`UPDATE businesses SET category_slug='grocery',delivery_enabled=true WHERE id=$1`, shop); err != nil {
		t.Fatal(err)
	}
	productID := uuid.NewString()
	payload := []byte(`{"name":"Basmati rice","is_published":true,"packs":[
		{"unit_label":"1 kg","price":120,"mrp":150,"stock_status":"in_stock"},
		{"unit_label":"2 kg","price":225,"mrp":300,"available_quantity":3}]}`)
	r := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(payload))
	r.SetPathValue("id", shop)
	r.Header.Set("Idempotency-Key", productID)
	w := httptest.NewRecorder()
	adminCreateMerchantProduct(nil, db, w, r, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create product with packs: HTTP %d %s", w.Code, w.Body.String())
	}
	var reply struct {
		Data struct{ Packs []merchantPackInput }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || len(reply.Data.Packs) != 2 {
		t.Fatalf("expected two saved pack IDs: %v %s", err, w.Body.String())
	}
	packID := reply.Data.Packs[1].ID
	check := func(id string, quantity, expectedSubtotal int, available bool) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(
			fmt.Sprintf(`{"items":[{"product_id":%q,"quantity":%d}]}`, id, quantity)))
		r.SetPathValue("id", shop)
		w := httptest.NewRecorder()
		operations.NewService(db).ValidateCart(w, r, customer)
		var result struct {
			Data struct {
				Subtotal int `json:"item_subtotal_minor"`
				Items    []struct {
					Available bool
					Name      string
				}
			}
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil ||
			len(result.Data.Items) != 1 || result.Data.Items[0].Available != available ||
			result.Data.Subtotal != expectedSubtotal || (available && result.Data.Items[0].Name != "Basmati rice · 2 kg") {
			t.Fatalf("cart validation: HTTP %d %s", w.Code, w.Body.String())
		}
	}
	check(packID, 2, 45000, true)
	check(packID, 4, 0, false)
	check(productID, 1, 0, false)
	if _, err := db.Exec(`UPDATE products SET is_published=false WHERE id=$1`, productID); err != nil {
		t.Fatal(err)
	}
	check(packID, 1, 0, false)
}
