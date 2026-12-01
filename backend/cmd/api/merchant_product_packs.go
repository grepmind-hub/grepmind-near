package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type merchantPackInput struct {
	ID                string    `json:"id,omitempty"`
	UnitLabel         string    `json:"unit_label"`
	Price             float64   `json:"price"`
	MRP               *float64  `json:"mrp"`
	StockStatus       string    `json:"stock_status"`
	AvailableQuantity *int      `json:"available_quantity"`
	UpdatedAt         time.Time `json:"updated_at"`
}

const merchantPacksJSON = `COALESCE((
	SELECT jsonb_agg(jsonb_build_object('id', v.id, 'unit_label', v.unit_label,
		'price', v.price, 'mrp', v.mrp, 'stock_status', v.stock_status,
		'available_quantity', v.available_quantity, 'updated_at', v.updated_at)
		ORDER BY v.pack_position, v.id)
	FROM products v WHERE v.pack_parent_id=p.id AND v.is_published
), '[]'::jsonb)`

var errPackConflict = errors.New("A pack changed while you were editing. Reload the catalog and try again.")

func normalizeMerchantPacks(packs []merchantPackInput) error {
	if len(packs) > 12 {
		return errors.New("Use up to 12 pack sizes.")
	}
	labels := map[string]bool{}
	ids := map[string]bool{}
	validPrice := func(value float64) bool {
		return !math.IsNaN(value) && value > 0 && value <= 9999999999.99 &&
			math.Abs(value-math.Round(value*100)/100) < 0.000001
	}
	for i := range packs {
		pack := &packs[i]
		pack.UnitLabel = strings.Join(strings.Fields(pack.UnitLabel), " ")
		label := strings.ToLower(pack.UnitLabel)
		if label == "" || utf8.RuneCountInString(label) > 40 || labels[label] {
			return errors.New("Enter a unique size label of up to 40 characters for each pack.")
		}
		labels[label] = true
		if !validPrice(pack.Price) || (pack.MRP != nil && (!validPrice(*pack.MRP) || *pack.MRP < pack.Price)) {
			return errors.New("Enter a positive sale price and a regular price at least as high as the sale price.")
		}
		if pack.AvailableQuantity != nil {
			if *pack.AvailableQuantity < 0 || *pack.AvailableQuantity > 1000000 {
				return errors.New("Use a stock quantity between 0 and 1,000,000.")
			}
			pack.StockStatus = "in_stock"
			if *pack.AvailableQuantity == 0 {
				pack.StockStatus = "out_of_stock"
			}
		} else if !validStockStatus(pack.StockStatus) {
			return errors.New("Choose an available stock status for each pack.")
		}
		if pack.ID != "" {
			id, err := uuid.Parse(pack.ID)
			if err != nil || ids[id.String()] || pack.UpdatedAt.IsZero() {
				return errors.New("Reload the current pack sizes before editing.")
			}
			pack.ID = id.String()
			ids[pack.ID] = true
		}
	}
	return nil
}

// replaceMerchantPacks runs in the product's creation/update transaction.
// Removed pack rows stay available to historical order and inventory records.
func replaceMerchantPacks(ctx context.Context, tx *sqlx.Tx, parentID, actor string, packs []merchantPackInput) (json.RawMessage, time.Time, error) {
	var category string
	if err := tx.GetContext(ctx, &category, `SELECT b.category_slug FROM products p JOIN businesses b ON b.id=p.business_id
		WHERE p.id=$1 AND p.pack_parent_id IS NULL FOR UPDATE OF p`, parentID); err != nil {
		return nil, time.Time{}, err
	}
	if len(packs) > 0 && category != "grocery" && category != "supermarket" && category != "kirana" {
		return nil, time.Time{}, errPacksRequireGrocery
	}
	kept := make([]string, 0, len(packs))
	for position, pack := range packs {
		mode := "untracked"
		if pack.AvailableQuantity != nil {
			mode = "finite"
		}
		if pack.ID == "" {
			err := tx.GetContext(ctx, &pack.ID, `INSERT INTO products
				(business_id, name, currency, price, mrp, unit_label, is_published, published_at, pack_parent_id, pack_position, inventory_mode, available_quantity, stock_status)
				SELECT business_id, name, currency, $2,$3,$4,true,now(),id,$5,$6,$7,$8 FROM products WHERE id=$1
				RETURNING id::text`, parentID, pack.Price, pack.MRP, pack.UnitLabel, position, mode, pack.AvailableQuantity, pack.StockStatus)
			if err != nil {
				return nil, time.Time{}, err
			}
		} else {
			result, err := tx.ExecContext(ctx, `UPDATE products SET price=$3,mrp=$4,unit_label=$5,pack_position=$6,
				inventory_mode=$7,available_quantity=$8,stock_status=$9,updated_at=clock_timestamp()
				WHERE id=$1 AND pack_parent_id=$2 AND updated_at=$10 AND is_published`,
				pack.ID, parentID, pack.Price, pack.MRP, pack.UnitLabel, position, mode, pack.AvailableQuantity, pack.StockStatus, pack.UpdatedAt)
			if err != nil {
				return nil, time.Time{}, err
			}
			if count, _ := result.RowsAffected(); count == 0 {
				return nil, time.Time{}, errPackConflict
			}
		}
		kept = append(kept, pack.ID)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE products SET is_published=false,updated_at=clock_timestamp()
		WHERE pack_parent_id=$1 AND is_published AND NOT (id=ANY($2::uuid[]))`, parentID, kept); err != nil {
		return nil, time.Time{}, err
	}
	var updated time.Time
	if err := tx.GetContext(ctx, &updated, `UPDATE products SET has_packs=$2,
		updated_at=GREATEST(clock_timestamp(), updated_at + interval '1 microsecond') WHERE id=$1 RETURNING updated_at`,
		parentID, len(packs) > 0); err != nil {
		return nil, time.Time{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,target_type,target_id)
		VALUES($1,'merchant_catalog.packs_updated','product',$2)`, actor, parentID); err != nil {
		return nil, time.Time{}, err
	}
	var result json.RawMessage
	err := tx.GetContext(ctx, &result, `SELECT `+merchantPacksJSON+` FROM products p WHERE p.id=$1`, parentID)
	return result, updated, err
}

var errPacksRequireGrocery = errors.New("Pack sizes are available for grocery catalogs.")

func packErrorStatus(err error) (int, string) {
	if errors.Is(err, errPackConflict) || errors.Is(err, sql.ErrNoRows) {
		return 409, "PACK_CHANGED"
	}
	if errors.Is(err, errPacksRequireGrocery) {
		return 400, "VALIDATION_ERROR"
	}
	return 500, "INTERNAL_ERROR"
}

func writePackFailure(w http.ResponseWriter, err error) {
	status, code := packErrorStatus(err)
	message := err.Error()
	if status == 500 {
		message = "Unable to save the pack sizes."
	} else if status == 409 {
		message = errPackConflict.Error()
	}
	writeError(w, status, code, message)
}
