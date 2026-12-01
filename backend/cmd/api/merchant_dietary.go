package main

import (
	"net/http"

	"grepmind-near/backend/pkg/database"
)

func validateMerchantDietary(w http.ResponseWriter, r *http.Request, db *database.DB, businessID string, dietary *string) bool {
	if dietary == nil || *dietary == "" {
		return true
	}
	switch *dietary {
	case "veg", "non_veg", "egg", "vegan":
	default:
		writeError(w, 400, "VALIDATION_ERROR", "Choose a valid dietary type.")
		return false
	}
	var category string
	if err := db.GetContext(r.Context(), &category, `SELECT category_slug FROM businesses WHERE id=$1`, businessID); err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Unable to check the merchant category.")
		return false
	}
	if !foodCatalogCategory(category) {
		writeError(w, 400, "VALIDATION_ERROR", "Dietary labels are available for food products.")
		return false
	}
	return true
}
