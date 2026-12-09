package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/pkg/database"
)

var serviceCategorySlugPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,60}$`)

type serviceCategoryRow struct {
	ID                   string    `json:"id"`
	ParentSlug           string    `json:"parent_slug"`
	Slug                 string    `json:"slug"`
	Name                 string    `json:"name"`
	NameOr               string    `json:"name_or,omitempty"`
	IconName             string    `json:"icon_name,omitempty"`
	Description          string    `json:"description,omitempty"`
	ServiceModes         []string  `json:"service_modes,omitempty"`
	PricingModels        []string  `json:"pricing_models,omitempty"`
	VerificationRequired bool      `json:"verification_required"`
	IsActive             bool      `json:"is_active"`
	SortOrder            int       `json:"sort_order"`
	CreatedAt            time.Time `json:"created_at,omitempty"`
	UpdatedAt            time.Time `json:"updated_at,omitempty"`
}

const serviceCategorySelect = `
	id::text, parent_slug, slug, name, name_or, icon_name, description,
	service_modes, pricing_models, verification_required, is_active, sort_order,
	created_at, updated_at
`

func scanServiceCategory(scanner interface{ Scan(dest ...any) error }) (serviceCategoryRow, error) {
	var c serviceCategoryRow
	var modesRaw, pricingRaw []byte
	err := scanner.Scan(
		&c.ID, &c.ParentSlug, &c.Slug, &c.Name, &c.NameOr, &c.IconName, &c.Description,
		&modesRaw, &pricingRaw, &c.VerificationRequired, &c.IsActive, &c.SortOrder,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return c, err
	}
	c.ServiceModes = parseServiceTextArray(string(modesRaw))
	c.PricingModels = parseServiceTextArray(string(pricingRaw))
	return c, nil
}

func parseServiceTextArray(raw string) []string {
	trimmed := strings.Trim(strings.TrimSpace(raw), "{}")
	if trimmed == "" {
		return []string{}
	}
	parts := strings.Split(trimmed, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		v := strings.Trim(strings.TrimSpace(p), `"`)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// listServiceCategories returns the public active service (trade) category master.
func listServiceCategories(db *database.DB, w http.ResponseWriter, r *http.Request) {
	includeInactive := r.URL.Query().Get("include_inactive") == "true"
	query := `SELECT ` + serviceCategorySelect + ` FROM service_categories`
	if !includeInactive {
		query += ` WHERE is_active = true`
	}
	query += ` ORDER BY sort_order ASC, name ASC`
	rows, err := db.QueryxContext(r.Context(), query)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load service categories.")
		return
	}
	defer rows.Close()
	items := make([]serviceCategoryRow, 0)
	for rows.Next() {
		item, err := scanServiceCategory(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read service categories.")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read service categories.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]interface{}{"request_id": "service-categories", "count": len(items)},
	})
}

func adminListServiceCategories(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	listServiceCategories(db, w, r)
}

type serviceCategoryInput struct {
	Slug                 string    `json:"slug"`
	Name                 string    `json:"name"`
	NameOr               *string   `json:"name_or"`
	IconName             *string   `json:"icon_name"`
	Description          *string   `json:"description"`
	ServiceModes         *[]string `json:"service_modes"`
	PricingModels        *[]string `json:"pricing_models"`
	VerificationRequired *bool     `json:"verification_required"`
	IsActive             *bool     `json:"is_active"`
	SortOrder            *int      `json:"sort_order"`
}

var allowedServiceModes = map[string]bool{
	"doorstep": true, "workshop": true, "business_location": true, "urgent": true,
}
var allowedPricingModels = map[string]bool{
	"fixed": true, "visit_charge": true, "hourly": true, "unit": true, "quotation": true, "appointment": true,
}

func validateServiceCategoryInput(input *serviceCategoryInput, requireSlug bool) string {
	input.Slug = strings.ToLower(strings.TrimSpace(input.Slug))
	input.Name = strings.TrimSpace(input.Name)
	if requireSlug && !serviceCategorySlugPattern.MatchString(input.Slug) {
		return "Slug must be lowercase letters, digits, or underscores (2-61 chars)."
	}
	if requireSlug && (len(input.Name) < 1 || len(input.Name) > 100) {
		return "Name is required and must be at most 100 characters."
	}
	if !requireSlug && input.Name != "" && len(input.Name) > 100 {
		return "Name must be at most 100 characters."
	}
	if !requireSlug && input.Slug != "" && !serviceCategorySlugPattern.MatchString(input.Slug) {
		return "Slug must be lowercase letters, digits, or underscores (2-61 chars)."
	}
	if input.SortOrder != nil && (*input.SortOrder < 0 || *input.SortOrder > 100000) {
		return "Sort order is out of range."
	}
	if input.ServiceModes != nil {
		if len(*input.ServiceModes) == 0 {
			return "At least one service mode is required."
		}
		for _, mode := range *input.ServiceModes {
			if !allowedServiceModes[mode] {
				return "Invalid service mode: " + mode
			}
		}
	}
	if input.PricingModels != nil {
		if len(*input.PricingModels) == 0 {
			return "At least one pricing model is required."
		}
		for _, model := range *input.PricingModels {
			if !allowedPricingModels[model] {
				return "Invalid pricing model: " + model
			}
		}
	}
	return ""
}

func adminCreateServiceCategory(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	var input serviceCategoryInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid payload.")
		return
	}
	if msg := validateServiceCategoryInput(&input, true); msg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
		return
	}
	nameOr := ""
	if input.NameOr != nil {
		nameOr = *input.NameOr
	}
	iconName := "handyman"
	if input.IconName != nil && strings.TrimSpace(*input.IconName) != "" {
		iconName = strings.TrimSpace(*input.IconName)
	}
	description := ""
	if input.Description != nil {
		description = *input.Description
	}
	modes := []string{"doorstep"}
	if input.ServiceModes != nil {
		modes = *input.ServiceModes
	}
	pricing := []string{"fixed"}
	if input.PricingModels != nil {
		pricing = *input.PricingModels
	}
	verification := false
	if input.VerificationRequired != nil {
		verification = *input.VerificationRequired
	}
	active := true
	if input.IsActive != nil {
		active = *input.IsActive
	}
	sortOrder := 100
	if input.SortOrder != nil {
		sortOrder = *input.SortOrder
	}

	var id string
	err := db.QueryRowxContext(r.Context(), `
		INSERT INTO service_categories
			(parent_slug, slug, name, name_or, icon_name, description,
			 service_modes, pricing_models, verification_required, is_active, sort_order)
		VALUES ('services', $1, $2, $3, $4, $5, $6::text[], $7::text[], $8, $9, $10)
		RETURNING id::text
	`, input.Slug, input.Name, nameOr, iconName, description, modes, pricing, verification, active, sortOrder).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique constraint") {
			writeError(w, http.StatusConflict, "ALREADY_EXISTS", "A service category with this slug already exists.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create service category.")
		return
	}
	writeJSON(w, http.StatusCreated, envelope{
		"data": map[string]interface{}{"id": id, "slug": input.Slug, "status": "created"},
		"meta": map[string]string{"request_id": "admin-create-service-category"},
	})
}

func adminUpdateServiceCategory(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Category ID required.")
		return
	}
	var input serviceCategoryInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid payload.")
		return
	}
	if msg := validateServiceCategoryInput(&input, false); msg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
		return
	}

	setParts := []string{"updated_at = now()"}
	args := []interface{}{}
	argIdx := 1
	if input.Name != "" {
		setParts = append(setParts, "name = $"+itoa(argIdx))
		args = append(args, input.Name)
		argIdx++
	}
	if input.NameOr != nil {
		setParts = append(setParts, "name_or = $"+itoa(argIdx))
		args = append(args, *input.NameOr)
		argIdx++
	}
	if input.IconName != nil {
		setParts = append(setParts, "icon_name = $"+itoa(argIdx))
		args = append(args, strings.TrimSpace(*input.IconName))
		argIdx++
	}
	if input.Description != nil {
		setParts = append(setParts, "description = $"+itoa(argIdx))
		args = append(args, *input.Description)
		argIdx++
	}
	if input.ServiceModes != nil {
		setParts = append(setParts, "service_modes = $"+itoa(argIdx)+"::text[]")
		args = append(args, *input.ServiceModes)
		argIdx++
	}
	if input.PricingModels != nil {
		setParts = append(setParts, "pricing_models = $"+itoa(argIdx)+"::text[]")
		args = append(args, *input.PricingModels)
		argIdx++
	}
	if input.VerificationRequired != nil {
		setParts = append(setParts, "verification_required = $"+itoa(argIdx))
		args = append(args, *input.VerificationRequired)
		argIdx++
	}
	if input.IsActive != nil {
		setParts = append(setParts, "is_active = $"+itoa(argIdx))
		args = append(args, *input.IsActive)
		argIdx++
	}
	if input.SortOrder != nil {
		setParts = append(setParts, "sort_order = $"+itoa(argIdx))
		args = append(args, *input.SortOrder)
		argIdx++
	}
	if len(setParts) == 1 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "No fields to update.")
		return
	}
	args = append(args, id)
	query := `UPDATE service_categories SET ` + strings.Join(setParts, ", ") + ` WHERE id = $` + itoa(argIdx)
	result, err := db.ExecContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update service category.")
		return
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Service category not found.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{"status": "updated"},
		"meta": map[string]string{"request_id": "admin-update-service-category"},
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
