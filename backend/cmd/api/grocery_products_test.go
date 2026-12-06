package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/discovery"
	"grepmind-near/backend/internal/operations"
	"grepmind-near/backend/internal/platformfulfillment"
	"grepmind-near/backend/pkg/config"
)

func TestLocalRetailPickup(t *testing.T) {
	db, owner, _, customer, _, shop, outside, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		ALTER TABLE businesses ADD COLUMN IF NOT EXISTS is_synthetic boolean NOT NULL DEFAULT false;
		ALTER TABLE customer_orders ADD COLUMN IF NOT EXISTS payment_method text;
		CREATE TABLE cod_collections(order_id uuid NOT NULL);
		CREATE TABLE cod_obligations(order_id uuid NOT NULL);
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE businesses SET category_slug='electronics', city='Jajpur',
		locality=CASE WHEN id=$1 THEN 'Chhatia' ELSE 'Chandikhol' END, delivery_enabled=false WHERE id IN ($1,$2)`, shop, outside); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO products(id,business_id,name,price,stock_status,inventory_mode,available_quantity,is_published)
		VALUES($1,$2,'USB cable',100,'in_stock','finite',3,true)`, id, shop); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO products(business_id,name,price,is_published)
		VALUES($1,'Unpublished cable',100,false),($2,'Outside cable',100,true)`, shop, outside); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO business_hours(business_id,weekday,opens_at,closes_at,is_closed)
		SELECT $1,g,'00:00','23:59:59',false FROM generate_series(0,6) g
		ON CONFLICT (business_id,weekday) DO UPDATE SET opens_at=excluded.opens_at,closes_at=excluded.closes_at,is_closed=false`, shop); err != nil {
		t.Fatal(err)
	}
	discoverySvc := discovery.NewService(db, &config.Config{Env: "production"})
	ops := operations.NewService(db)
	post := func(body string, handler func(http.ResponseWriter, *http.Request, string)) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		r.SetPathValue("id", shop)
		r.Header.Set("Idempotency-Key", uuid.NewString())
		handler(w, r, customer)
		return w
	}
	items := fmt.Sprintf(`"items":[{"product_id":%q,"quantity":1}]`, id)
	for _, category := range []string{"electronics", "shops", "fashion", "home_furniture"} {
		if _, err := db.Exec(`UPDATE businesses SET category_slug=$1 WHERE id=$2`, category, shop); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		discoverySvc.LocalRetailProducts(w, httptest.NewRequest(http.MethodGet,
			"/api/v1/retail/products?city=Jajpur&locality=Chhatia&vertical="+category, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), "USB cable") ||
			!strings.Contains(w.Body.String(), `"ordering_enabled":true`) ||
			!strings.Contains(w.Body.String(), `"delivery_enabled":false`) ||
			strings.Contains(w.Body.String(), "Unpublished cable") || strings.Contains(w.Body.String(), "Outside cable") {
			t.Fatalf("invalid %s catalog: status=%d body=%s", category, w.Code, w.Body.String())
		}
		if w = post("{"+items+"}", ops.ValidateCart); w.Code != 200 || !strings.Contains(w.Body.String(), `"pickup_only":true`) {
			t.Fatalf("invalid %s cart: status=%d body=%s", category, w.Code, w.Body.String())
		}
	}
	w := post(`{"fulfillment_type":"delivery","address_id":"`+uuid.NewString()+`",`+items+"}", ops.CreateCheckoutQuote)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "ORDERING_UNAVAILABLE") {
		t.Fatalf("unsupported retail delivery: status=%d body=%s", w.Code, w.Body.String())
	}
	w = post(`{"fulfillment_type":"takeaway",`+items+"}", ops.CreateCheckoutQuote)
	var quote struct {
		Data struct {
			ID string `json:"quote_id"`
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &quote); err != nil || w.Code != 201 || quote.Data.ID == "" {
		t.Fatalf("retail quote failed: status=%d body=%s error=%v", w.Code, w.Body.String(), err)
	}
	w = post(fmt.Sprintf(`{"order_type":"food_delivery","fulfillment_type":"takeaway","payment_method":"upi","checkout_quote_id":%q}`, quote.Data.ID), ops.CreateOrder)
	if w.Code != 201 || !strings.Contains(w.Body.String(), `"platform_vertical":"retail"`) {
		t.Fatalf("retail order failed: status=%d body=%s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetPathValue("businessId", shop)
	platformfulfillment.NewService(db).List(w, req, owner)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"vertical":"retail"`) ||
		!strings.Contains(w.Body.String(), `"fulfillment_type":"takeaway"`) {
		t.Fatalf("merchant could not read the shop pickup order: status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestLocalFoodProducts(t *testing.T) {
	db, _, _, _, _, restaurant, outside, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`
		ALTER TABLE businesses ADD COLUMN IF NOT EXISTS is_synthetic BOOLEAN NOT NULL DEFAULT false;
		ALTER TABLE products ADD COLUMN food_category TEXT;
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		UPDATE businesses SET category_slug='restaurant', city='Jajpur',
			locality=CASE WHEN id=$1 THEN 'Chhatia' ELSE 'Chandikhol' END, delivery_enabled=true
		WHERE id IN ($1,$2)`, restaurant, outside); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		UPDATE businesses SET name='Hotel Chandan' WHERE id=$1`, restaurant); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO products(business_id,name,price,food_category,dietary_type,is_published)
		SELECT $1,'Dish ' || lpad(i::text,2,'0'),120,'Lunch','veg',true FROM generate_series(1,9) i`, restaurant); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO products(business_id,name,price,food_category,is_published)
		VALUES($1,'Hidden dish',90,'Lunch',false),($2,'Outside dish',90,'Lunch',true)`, restaurant, outside); err != nil {
		t.Fatal(err)
	}

	svc := discovery.NewService(db, &config.Config{Env: "production"})
	get := func(filters string, count, next int, more bool) {
		t.Helper()
		w := httptest.NewRecorder()
		svc.LocalFoodProducts(w, httptest.NewRequest(http.MethodGet,
			"/api/v1/food/products?city=Jajpur&locality=Chhatia"+filters, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("Food catalog HTTP %d: %s", w.Code, w.Body.String())
		}
		var body struct {
			Data []struct {
				Product   discovery.Product `json:"product"`
				Business  string            `json:"business_name"`
				Orderable bool              `json:"ordering_enabled"`
			}
			Meta struct {
				HasMore    bool     `json:"has_more"`
				NextOffset int      `json:"next_offset"`
				Categories []string `json:"categories"`
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Data) != count || body.Meta.HasMore != more || body.Meta.NextOffset != next {
			t.Fatalf("Food catalog page: items=%d meta=%+v", len(body.Data), body.Meta)
		}
		if !strings.Contains(filters, "offset") &&
			(len(body.Meta.Categories) != 1 || body.Meta.Categories[0] != "lunch") {
			t.Fatalf("Food groups: %+v", body.Meta.Categories)
		}
		for _, item := range body.Data {
			if !item.Orderable || item.Business != "Hotel Chandan" || item.Product.BusinessID != restaurant {
				t.Fatalf("Invalid local dish: %+v", item)
			}
		}
	}
	get("", 9, 9, false)
	get("&q=Dish+04&category=lunch", 1, 1, false)
	if _, err := db.Exec(`
		INSERT INTO products(business_id,name,price,food_category,is_published)
		SELECT $1,'Dish ' || i::text,120,'Lunch',true FROM generate_series(10,27) i`, restaurant); err != nil {
		t.Fatal(err)
	}
	get("", 24, 24, true)
	get("&offset=24", 3, 27, false)
}

func TestLocalGroceryProducts(t *testing.T) {
	db, _, _, _, _, shop, outside, _, _, _, _ := newAPISecurityFixture(t)
	if _, err := db.Exec(`ALTER TABLE businesses ADD COLUMN IF NOT EXISTS is_synthetic BOOLEAN NOT NULL DEFAULT false`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE businesses
		SET category_slug='grocery',city='Cuttack',
			locality=CASE WHEN id=$1 THEN 'Kuanpal' ELSE 'Jagatpur' END, delivery_enabled=true
		WHERE id IN ($1,$2)`, shop, outside); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO products(business_id,name,price,unit_label,grocery_category,is_published)
		SELECT $1,'Rice pack ' || lpad(i::text,2,'0'),120,'1 kg','Rice & Dal',true FROM generate_series(1,27) i`, shop); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO products(business_id,name,price,grocery_category,is_published)
		VALUES($1,'Rice hidden',90,'Rice & Dal',false),($2,'Rice outside',90,'Rice & Dal',true)`, shop, outside); err != nil {
		t.Fatal(err)
	}
	svc := discovery.NewService(db, &config.Config{Env: "production"})
	type reply struct {
		Data []struct {
			Product    discovery.Product `json:"product"`
			Business   string            `json:"business_name"`
			Orderable  bool              `json:"ordering_enabled"`
			CanDeliver bool              `json:"delivery_enabled"`
		}
		Meta struct {
			HasMore    bool     `json:"has_more"`
			NextOffset int      `json:"next_offset"`
			Categories []string `json:"categories"`
		}
	}
	get := func(values url.Values, status int) reply {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/grocery/products?"+values.Encode(), nil)
		w := httptest.NewRecorder()
		svc.LocalGroceryProducts(w, r)
		if w.Code != status {
			t.Fatalf("GET groceries: HTTP %d, expected %d: %s", w.Code, status, w.Body.String())
		}
		var body reply
		if status == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
		}
		return body
	}
	location := url.Values{"city": {"Cuttack"}, "locality": {"Kuanpal"}}
	first := get(location, http.StatusOK)
	if len(first.Data) != 24 || !first.Meta.HasMore || first.Meta.NextOffset != 24 ||
		len(first.Meta.Categories) != 1 || first.Meta.Categories[0] != "rice & dal" {
		t.Fatalf("unexpected first page: items=%d %+v", len(first.Data), first.Meta)
	}
	if item := first.Data[0]; item.Product.Name != "Rice pack 01" || item.Product.BusinessID != shop ||
		item.Product.UnitLabel != "1 kg" || !item.Orderable || !item.CanDeliver {
		t.Fatalf("invalid grocery listing: %+v", item)
	}
	location.Set("offset", "24")
	second := get(location, http.StatusOK)
	if len(second.Data) != 3 || second.Meta.HasMore || second.Data[2].Product.Name != "Rice pack 27" {
		t.Fatalf("unexpected last page: items=%d %+v", len(second.Data), second.Meta)
	}
	location.Del("offset")
	location.Set("category", "Rice & Dal")
	location.Set("q", "PACK 21")
	if filtered := get(location, http.StatusOK); len(filtered.Data) != 1 || filtered.Data[0].Product.Name != "Rice pack 21" {
		t.Fatalf("unexpected search result: %+v", filtered.Data)
	}
	location.Set("business_id", outside)
	if filtered := get(location, http.StatusOK); len(filtered.Data) != 0 {
		t.Fatal("a seller from outside the selected locality was visible")
	}
	location.Set("offset", "-1")
	get(location, http.StatusBadRequest)
}
