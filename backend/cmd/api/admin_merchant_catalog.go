package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/media"
	"grepmind-near/backend/pkg/database"
)

const merchantCatalogPageSize = 50

type editableMerchantProduct struct {
	Name              string   `db:"name" json:"name"`
	Description       string   `db:"description" json:"description"`
	Price             *float64 `db:"price" json:"price"`
	StockStatus       string   `db:"stock_status" json:"stock_status"`
	AvailableQuantity *int     `db:"available_quantity" json:"available_quantity"`
	IsPublished       bool     `db:"is_published" json:"is_published"`
	ImageURL          string   `db:"image_url" json:"image_url,omitempty"`
	DietaryType       string   `db:"dietary_type" json:"dietary_type,omitempty"`
}

type adminMerchantProduct struct {
	editableMerchantProduct
	ID            string          `db:"id" json:"id"`
	ProductCode   string          `db:"product_code" json:"product_code"`
	Currency      string          `db:"currency" json:"currency"`
	InventoryMode string          `db:"inventory_mode" json:"inventory_mode"`
	UpdatedAt     time.Time       `db:"updated_at" json:"updated_at"`
	Packs         json.RawMessage `db:"packs" json:"packs,omitempty"`
}

type merchantProductChanges struct {
	Name              *string  `json:"name"`
	Description       *string  `json:"description"`
	Price             *float64 `json:"price"`
	StockStatus       *string  `json:"stock_status"`
	AvailableQuantity *int     `json:"available_quantity"`
	IsPublished       *bool    `json:"is_published"`
	DietaryType       *string  `json:"dietary_type"`
}

type adminMerchantProductPatch struct {
	Packs *[]merchantPackInput `json:"packs"`
	merchantProductChanges
	UpdatedAt time.Time `json:"updated_at"`
}

type adminMerchantProductCreate struct {
	Packs []merchantPackInput `json:"packs"`
	merchantProductChanges
	InventoryMode string `json:"inventory_mode"`
	ImageURL      string `json:"image_url"`
}

const adminMerchantProductColumns = `p.id::text AS id, p.product_code, p.name, COALESCE(p.description, '') AS description,
	p.price, trim(p.currency) AS currency, p.stock_status, p.inventory_mode,
	p.available_quantity, p.is_published, p.updated_at, COALESCE(p.image_url, '') AS image_url,
	COALESCE(p.dietary_type, '') AS dietary_type, ` + merchantPacksJSON + ` AS packs`

func foodCatalogCategory(slug string) bool {
	switch slug {
	case "food", "restaurant", "cafe", "bakery":
		return true
	default:
		return false
	}
}

func registerAdminMerchantCatalog(mux *http.ServeMux, authSvc *auth.Service) {
	mux.HandleFunc("GET /api/v1/admin/businesses/{id}/products", requireAdmin(authSvc, adminListMerchantProducts))
	mux.HandleFunc("POST /api/v1/admin/businesses/{id}/products", requireAdmin(authSvc, adminCreateMerchantProduct))
	mux.HandleFunc("PATCH /api/v1/admin/businesses/{id}/products/{productId}", requireAdmin(authSvc, adminUpdateMerchantProduct))
}

func adminListMerchantProducts(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	businessID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid merchant ID.")
		return
	}
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 || offset > 1000000 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid catalog page.")
			return
		}
	}
	var exists bool
	if err := db.GetContext(r.Context(), &exists, `SELECT EXISTS(SELECT 1 FROM businesses WHERE id=$1 AND status<>'deleted')`, businessID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load the merchant catalog.")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Merchant not found.")
		return
	}
	products := []adminMerchantProduct{}
	if err := db.SelectContext(r.Context(), &products, `SELECT `+adminMerchantProductColumns+`
		FROM products p JOIN businesses b ON b.id=p.business_id
		WHERE p.business_id=$1 AND p.pack_parent_id IS NULL AND NOT p.pack_archived AND b.status<>'deleted'
		ORDER BY p.updated_at DESC, p.id LIMIT $2 OFFSET $3`, businessID, merchantCatalogPageSize+1, offset); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load the merchant catalog.")
		return
	}
	hasMore := len(products) > merchantCatalogPageSize
	if hasMore {
		products = products[:merchantCatalogPageSize]
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, envelope{"data": products, "meta": map[string]any{
		"request_id": "admin-merchant-products", "offset": offset, "limit": merchantCatalogPageSize, "has_more": hasMore,
	}})
}

func (patch merchantProductChanges) apply(product adminMerchantProduct) (editableMerchantProduct, error) {
	next := product.editableMerchantProduct
	if patch.Name != nil {
		next.Name = strings.TrimSpace(*patch.Name)
		if length := utf8.RuneCountInString(next.Name); length < 2 || length > 100 {
			return next, errors.New("Product name must be between 2 and 100 characters.")
		}
	}
	if patch.Description != nil {
		if utf8.RuneCountInString(*patch.Description) > 2000 {
			return next, errors.New("Product description is too long.")
		}
		next.Description = *patch.Description
	}
	if patch.Price != nil {
		price := *patch.Price
		if price < 0 || price > 9999999999.99 || price != math.Round(price*100)/100 {
			return next, errors.New("Enter a valid price with up to two decimal places.")
		}
		next.Price = patch.Price
	}
	if patch.StockStatus != nil {
		if product.InventoryMode == "finite" || !validStockStatus(*patch.StockStatus) {
			return next, errors.New("Choose a valid stock status. Update the quantity for tracked inventory.")
		}
		next.StockStatus = *patch.StockStatus
	}
	if patch.AvailableQuantity != nil {
		if product.InventoryMode != "finite" || !validInventoryInput(product.InventoryMode, patch.AvailableQuantity) {
			return next, errors.New("Tracked quantity must be between 0 and 1,000,000.")
		}
		next.AvailableQuantity = patch.AvailableQuantity
		switch {
		case *patch.AvailableQuantity == 0:
			next.StockStatus = "out_of_stock"
		case product.StockStatus != "limited":
			next.StockStatus = "in_stock"
		}
	}
	if patch.IsPublished != nil {
		next.IsPublished = *patch.IsPublished
	}
	if patch.DietaryType != nil {
		switch choice := *patch.DietaryType; choice {
		case "", "veg", "non_veg", "egg", "vegan":
			next.DietaryType = choice
		default:
			return next, errors.New("Choose Vegetarian, Non-vegetarian, Contains egg, Vegan, or Not specified.")
		}
	}
	return next, nil
}

func decodeMerchantProductChange(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target) == nil && errors.Is(decoder.Decode(new(any)), io.EOF)
}

func adminCreateMerchantProduct(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, actorID string) {
	businessID, businessErr := uuid.Parse(r.PathValue("id"))
	productID, keyErr := uuid.Parse(r.Header.Get("Idempotency-Key"))
	if businessErr != nil || keyErr != nil || productID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Send a valid merchant ID and product creation key.")
		return
	}
	var input adminMerchantProductCreate
	if !decodeMerchantProductChange(w, r, &input) || input.Name == nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Product name is required.")
		return
	}
	if err := normalizeMerchantPacks(input.Packs); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	for _, pack := range input.Packs {
		if pack.ID != "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "New products require new pack sizes.")
			return
		}
	}
	if input.InventoryMode == "" {
		input.InventoryMode = "untracked"
	}
	if !validInventoryInput(input.InventoryMode, input.AvailableQuantity) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Tracked inventory requires a quantity between 0 and 1,000,000.")
		return
	}
	initial := adminMerchantProduct{
		InventoryMode:           input.InventoryMode,
		editableMerchantProduct: editableMerchantProduct{StockStatus: "unknown"},
	}
	values, err := input.apply(initial)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	values.ImageURL = input.ImageURL
	failure := func() {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create the product.")
	}
	audit, err := json.Marshal(struct {
		BusinessID uuid.UUID               `json:"business_id"`
		After      editableMerchantProduct `json:"after"`
		Packs      []merchantPackInput     `json:"packs,omitempty"`
	}{businessID, values, input.Packs})
	if err != nil {
		failure()
		return
	}
	ctx := r.Context()
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		failure()
		return
	}
	defer tx.Rollback()

	var category string
	err = tx.GetContext(ctx, &category, `SELECT category_slug FROM businesses WHERE id=$1 AND status<>'deleted' FOR SHARE`, businessID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Merchant not found.")
		return
	}
	if err != nil {
		failure()
		return
	}
	if values.DietaryType != "" && !foodCatalogCategory(category) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Dietary labels are available for Food & Dining catalogs.")
		return
	}
	if values.ImageURL != "" {
		key, valid := media.MerchantProductImageKey(businessID, values.ImageURL)
		var owned bool
		if valid {
			err = tx.GetContext(ctx, &owned, `SELECT EXISTS(SELECT 1 FROM media_uploads
				WHERE object_key=$1 AND user_id=$2 AND purpose='merchant-product')`, key, actorID)
			if err != nil {
				failure()
				return
			}
		}
		if !owned {
			writeError(w, http.StatusBadRequest, "INVALID_PRODUCT_IMAGE", "Upload a product image for this merchant before saving.")
			return
		}
	}
	var product adminMerchantProduct
	status := http.StatusCreated
	err = tx.GetContext(ctx, &product, `INSERT INTO products AS p
		(id, business_id, name, description, price, stock_status, inventory_mode, available_quantity, is_published, published_at, image_url, dietary_type)
		SELECT $1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9::boolean, CASE WHEN $9 THEN now() ELSE NULL END, NULLIF($10, ''), NULLIF($11, '')
		WHERE NOT EXISTS (SELECT 1 FROM audit_logs WHERE action='merchant_catalog.product_created' AND target_id=$1)
		ON CONFLICT (id) DO NOTHING RETURNING `+adminMerchantProductColumns,
		productID, businessID, values.Name, values.Description, values.Price, values.StockStatus, input.InventoryMode, values.AvailableQuantity, values.IsPublished, values.ImageURL, values.DietaryType)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.GetContext(ctx, &product, `SELECT `+adminMerchantProductColumns+`
			FROM products p WHERE p.id=$1 AND p.business_id=$2 AND NOT p.pack_archived AND EXISTS (
				SELECT 1 FROM audit_logs WHERE action='merchant_catalog.product_created'
				AND target_id=$1 AND actor_user_id=$3 AND reason=$4)`, productID, businessID, actorID, string(audit))
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusConflict, "PRODUCT_CREATION_KEY_USED", "This creation key was already used. Reload the catalog before adding the product again.")
			return
		}
		status = http.StatusOK
	} else if err == nil {
		if len(input.Packs) > 0 {
			product.Packs, product.UpdatedAt, err = replaceMerchantPacks(ctx, tx, product.ID, actorID, input.Packs)
			if err != nil {
				writePackFailure(w, err)
				return
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,target_type,target_id,reason)
			VALUES($1,'merchant_catalog.product_created','product',$2,$3)`, actorID, productID, string(audit))
	}
	if err != nil {
		failure()
		return
	}
	if err := tx.Commit(); err != nil {
		failure()
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, status, envelope{"data": product, "meta": map[string]string{"request_id": "admin-merchant-product-create"}})
}

func adminUpdateMerchantProduct(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, actorID string) {
	businessID, businessErr := uuid.Parse(r.PathValue("id"))
	productID, productErr := uuid.Parse(r.PathValue("productId"))
	if businessErr != nil || productErr != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid merchant or product ID.")
		return
	}
	var patch adminMerchantProductPatch
	if !decodeMerchantProductChange(w, r, &patch) || patch.UpdatedAt.IsZero() {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Send one product update with its current version.")
		return
	}

	if patch.Packs != nil {
		if err := normalizeMerchantPacks(*patch.Packs); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
	}
	ctx := r.Context()
	failure := func() {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save the product.")
	}
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		failure()
		return
	}
	defer tx.Rollback()

	var product adminMerchantProduct
	err = tx.GetContext(ctx, &product, `SELECT `+adminMerchantProductColumns+`
		FROM products p JOIN businesses b ON b.id=p.business_id
		WHERE p.id=$1 AND p.business_id=$2 AND p.pack_parent_id IS NULL AND NOT p.pack_archived AND b.status<>'deleted'
		FOR UPDATE OF p`, productID, businessID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Product not found for this merchant.")
		return
	}
	if err != nil {
		failure()
		return
	}
	if !patch.UpdatedAt.Equal(product.UpdatedAt) {
		writeError(w, http.StatusConflict, "PRODUCT_CHANGED", "This product changed. Reload the catalog before editing it again.")
		return
	}
	next, err := patch.apply(product)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if patch.DietaryType != nil && next.DietaryType != "" {
		var category string
		if err := tx.GetContext(ctx, &category, `SELECT category_slug FROM businesses WHERE id=$1`, businessID); err != nil {
			failure()
			return
		}
		if !foodCatalogCategory(category) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Dietary labels are available for Food & Dining catalogs.")
			return
		}
	}

	if !reflect.DeepEqual(product.editableMerchantProduct, next) {
		audit, err := json.Marshal(struct {
			BusinessID uuid.UUID               `json:"business_id"`
			Before     editableMerchantProduct `json:"before"`
			After      editableMerchantProduct `json:"after"`
		}{businessID, product.editableMerchantProduct, next})
		if err != nil {
			failure()
			return
		}
		err = tx.GetContext(ctx, &product.UpdatedAt, `UPDATE products
			SET name=$3, description=CASE WHEN $4 = COALESCE(description, '') THEN description ELSE $4 END,
				price=$5, stock_status=$6, available_quantity=$7, is_published=$8, dietary_type=NULLIF($9, ''),
				published_at=CASE WHEN $8=is_published THEN published_at WHEN $8 THEN now() ELSE NULL END,
				updated_at=GREATEST(clock_timestamp(), updated_at + interval '1 microsecond')
			WHERE id=$1 AND business_id=$2 RETURNING updated_at`,
			productID, businessID, next.Name, next.Description, next.Price, next.StockStatus, next.AvailableQuantity, next.IsPublished, next.DietaryType)
		if err != nil {
			failure()
			return
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,target_type,target_id,reason)
			VALUES($1,'merchant_catalog.product_updated','product',$2,$3)`, actorID, productID, string(audit)); err != nil {
			failure()
			return
		}
		product.editableMerchantProduct = next
	}
	if patch.Packs != nil {
		product.Packs, product.UpdatedAt, err = replaceMerchantPacks(ctx, tx, product.ID, actorID, *patch.Packs)
		if err != nil {
			writePackFailure(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		failure()
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, envelope{"data": product, "meta": map[string]string{"request_id": "admin-merchant-product-update"}})
}
