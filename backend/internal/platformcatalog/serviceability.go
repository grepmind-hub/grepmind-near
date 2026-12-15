package platformcatalog

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// MerchantRegistrationCovered requires the address and GPS pin to match the
// same Admin-configured discovery area. Delivery availability is independent.
func MerchantRegistrationCovered(ctx context.Context, tx *sqlx.Tx, district, locality, pin string, latitude, longitude float64) (bool, error) {
	var covered bool
	err := tx.GetContext(ctx, &covered, `
		SELECT EXISTS (
			SELECT 1
			FROM platform_delivery_localities l
			JOIN platform_districts d ON d.id = l.district_id
			WHERE lower(d.name) = lower($1) AND lower(l.name) = lower($2)
			  AND d.is_active AND l.is_active AND l.merchant_discovery_enabled
			  AND $3 = ANY(l.pin_codes)
			  AND l.latitude IS NOT NULL AND l.longitude IS NOT NULL
			  AND ST_DWithin(
				ST_SetSRID(ST_MakePoint($4, $5), 4326)::geography,
				ST_SetSRID(ST_MakePoint(l.longitude, l.latitude), 4326)::geography,
				l.service_radius_km * 1000
			  )
		)
	`, district, locality, pin, longitude, latitude)
	return covered, err
}

type ServiceLocationItem struct {
	ID                          string   `json:"id"`
	DistrictID                  string   `json:"district_id"`
	DistrictName                string   `json:"district_name"`
	StateName                   string   `json:"state_name"`
	Name                        string   `json:"name"`
	Slug                        string   `json:"slug"`
	PinCodes                    []string `json:"pin_codes"`
	Latitude                    *float64 `json:"latitude"`
	Longitude                   *float64 `json:"longitude"`
	ServiceRadiusKm             float64  `json:"service_radius_km"`
	DeliveryEnabled             bool     `json:"delivery_enabled"`
	IsActive                    bool     `json:"is_active"`
	LaunchStatus                string   `json:"launch_status"`
	CustomerRegistrationEnabled bool     `json:"customer_registration_enabled"`
	InterestedUsersCount        int      `json:"interested_users_count"`
	FoodDeliveryEnabled         bool     `json:"food_delivery_enabled"`
	GroceryDeliveryEnabled      bool     `json:"grocery_delivery_enabled"`
	MedicinesDeliveryEnabled    bool     `json:"medicines_delivery_enabled"`
	LocalServicesEnabled        bool     `json:"local_services_enabled"`
	TransportEnabled            bool     `json:"transport_enabled"`
	MerchantDiscoveryEnabled    bool     `json:"merchant_discovery_enabled"`
	CreatedAt                   string   `json:"created_at"`
}

type ServiceLocationInput struct {
	District                    string   `json:"district"`
	StateName                   string   `json:"state_name"`
	Name                        string   `json:"name"`
	PinCodes                    []string `json:"pin_codes"`
	Latitude                    *float64 `json:"latitude"`
	Longitude                   *float64 `json:"longitude"`
	ServiceRadiusKm             float64  `json:"service_radius_km"`
	DeliveryEnabled             bool     `json:"delivery_enabled"`
	IsActive                    bool     `json:"is_active"`
	LaunchStatus                string   `json:"launch_status"`
	CustomerRegistrationEnabled *bool    `json:"customer_registration_enabled"`
	FoodDeliveryEnabled         bool     `json:"food_delivery_enabled"`
	GroceryDeliveryEnabled      bool     `json:"grocery_delivery_enabled"`
	MedicinesDeliveryEnabled    bool     `json:"medicines_delivery_enabled"`
	LocalServicesEnabled        bool     `json:"local_services_enabled"`
	TransportEnabled            bool     `json:"transport_enabled"`
	MerchantDiscoveryEnabled    bool     `json:"merchant_discovery_enabled"`
}

type ServiceabilityCheckRequest struct {
	PinCode    string   `json:"pin_code"`
	LocalityID string   `json:"locality_id"`
	Latitude   *float64 `json:"latitude"`
	Longitude  *float64 `json:"longitude"`
}

type MatchingLocalityOption struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	DistrictName string `json:"district_name"`
	StateName    string `json:"state_name"`
	LaunchStatus string `json:"launch_status"`
}

type ServiceabilityCapabilities struct {
	FoodDelivery      bool `json:"food_delivery"`
	GroceryDelivery   bool `json:"grocery_delivery"`
	MedicinesDelivery bool `json:"medicines_delivery"`
	LocalServices     bool `json:"local_services"`
	Transport         bool `json:"transport"`
	MerchantDiscovery bool `json:"merchant_discovery"`
}

type ServiceabilityCheckResponse struct {
	Serviceable        bool                        `json:"serviceable"`
	Status             string                      `json:"status"` // "active", "coming_soon", "partial", "outside_service_area"
	LocalityID         string                      `json:"locality_id,omitempty"`
	LocalityName       string                      `json:"locality_name,omitempty"`
	DistrictName       string                      `json:"district_name,omitempty"`
	StateName          string                      `json:"state_name,omitempty"`
	PinCode            string                      `json:"pin_code,omitempty"`
	DistanceKm         *float64                    `json:"distance_km,omitempty"`
	Message            string                      `json:"message"`
	Capabilities       *ServiceabilityCapabilities `json:"capabilities,omitempty"`
	MatchingLocalities []MatchingLocalityOption    `json:"matching_localities,omitempty"`
}

type NotifyInterestRequest struct {
	PinCode           string   `json:"pin_code"`
	LocalityName      string   `json:"locality_name"`
	DistrictName      string   `json:"district_name"`
	City              string   `json:"city"`
	NotificationPhone string   `json:"notification_phone"`
	FCMToken          string   `json:"fcm_token"`
	ConsentGiven      bool     `json:"consent_given"`
	Latitude          *float64 `json:"latitude"`
	Longitude         *float64 `json:"longitude"`
}

// AdminListServiceLocations lists all configured service areas with their PIN codes,
// geographic coordinates, and capability flags.
func (s *Service) AdminListServiceLocations(w http.ResponseWriter, r *http.Request, _ string) {
	query := `
		SELECT 
			l.id::text,
			d.id::text AS district_id,
			d.name AS district_name,
			COALESCE(l.state_name, 'Odisha') AS state_name,
			l.name,
			l.slug,
			COALESCE(to_json(l.pin_codes), '[]'::json) AS pin_codes_json,
			l.latitude,
			l.longitude,
			COALESCE(l.service_radius_km, 10.0) AS service_radius_km,
			l.delivery_enabled,
			l.is_active,
			COALESCE(l.launch_status, CASE WHEN l.is_active THEN 'active' ELSE 'inactive' END) AS launch_status,
			COALESCE(l.customer_registration_enabled, true) AS customer_registration_enabled,
			(SELECT COUNT(*) FROM location_interest_leads il WHERE il.pin_code = ANY(l.pin_codes) OR lower(il.locality_name) = lower(l.name))::int AS interested_users_count,
			COALESCE(l.food_delivery_enabled, true) AS food_delivery_enabled,
			COALESCE(l.grocery_delivery_enabled, true) AS grocery_delivery_enabled,
			COALESCE(l.medicines_delivery_enabled, true) AS medicines_delivery_enabled,
			COALESCE(l.local_services_enabled, true) AS local_services_enabled,
			COALESCE(l.transport_enabled, true) AS transport_enabled,
			COALESCE(l.merchant_discovery_enabled, true) AS merchant_discovery_enabled,
			l.created_at::text
		FROM platform_delivery_localities l
		JOIN platform_districts d ON d.id = l.district_id
		ORDER BY d.name, l.name
	`

	rows, err := s.db.QueryContext(r.Context(), query)
	if err != nil {
		responseFailure(w, err)
		return
	}
	defer rows.Close()

	items := make([]ServiceLocationItem, 0)
	for rows.Next() {
		var item ServiceLocationItem
		var pinCodesJSON []byte
		var lat, lng sql.NullFloat64

		if err := rows.Scan(
			&item.ID,
			&item.DistrictID,
			&item.DistrictName,
			&item.StateName,
			&item.Name,
			&item.Slug,
			&pinCodesJSON,
			&lat,
			&lng,
			&item.ServiceRadiusKm,
			&item.DeliveryEnabled,
			&item.IsActive,
			&item.LaunchStatus,
			&item.CustomerRegistrationEnabled,
			&item.InterestedUsersCount,
			&item.FoodDeliveryEnabled,
			&item.GroceryDeliveryEnabled,
			&item.MedicinesDeliveryEnabled,
			&item.LocalServicesEnabled,
			&item.TransportEnabled,
			&item.MerchantDiscoveryEnabled,
			&item.CreatedAt,
		); err != nil {
			responseFailure(w, err)
			return
		}

		if lat.Valid {
			item.Latitude = &lat.Float64
		}
		if lng.Valid {
			item.Longitude = &lng.Float64
		}

		item.PinCodes = make([]string, 0)
		if len(pinCodesJSON) > 0 {
			_ = json.Unmarshal(pinCodesJSON, &item.PinCodes)
		}

		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		responseFailure(w, err)
		return
	}

	writeJSON(w, http.StatusOK, apiEnvelope{
		Data: items,
		Meta: map[string]any{
			"count": len(items),
		},
	})
}

// AdminCreateServiceLocation allows administrators to add a new serviceability area.
func (s *Service) AdminCreateServiceLocation(w http.ResponseWriter, r *http.Request, adminID string) {
	var input ServiceLocationInput
	if !decodeJSON(w, r, &input) {
		return
	}

	districtName := strings.TrimSpace(input.District)
	localityName := strings.TrimSpace(input.Name)
	if districtName == "" || localityName == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "District and Locality name are required.")
		return
	}

	if input.ServiceRadiusKm <= 0 {
		input.ServiceRadiusKm = 10.0
	}

	cleanedPins := make([]string, 0, len(input.PinCodes))
	for _, p := range input.PinCodes {
		p = strings.TrimSpace(p)
		if p != "" {
			cleanedPins = append(cleanedPins, p)
		}
	}

	slug := strings.ToLower(strings.ReplaceAll(localityName, " ", "-"))

	launchStatus := strings.TrimSpace(input.LaunchStatus)
	if launchStatus != "active" && launchStatus != "coming_soon" && launchStatus != "inactive" {
		if input.IsActive {
			launchStatus = "active"
		} else {
			launchStatus = "inactive"
		}
	}
	custRegEnabled := true
	if input.CustomerRegistrationEnabled != nil {
		custRegEnabled = *input.CustomerRegistrationEnabled
	}
	stateName := strings.TrimSpace(input.StateName)
	if stateName == "" {
		stateName = "Odisha"
	}

	var createdID string
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		var districtID string
		err := tx.GetContext(r.Context(), &districtID, `SELECT id::text FROM platform_districts WHERE lower(name) = lower($1) LIMIT 1`, districtName)
		if err == sql.ErrNoRows {
			districtID = uuid.NewString()
			districtSlug := strings.ToLower(strings.ReplaceAll(districtName, " ", "-"))
			if _, insertErr := tx.ExecContext(r.Context(), `
				INSERT INTO platform_districts (id, state_code, name, slug, is_active)
				VALUES ($1, 'OD', $2, $3, true)
			`, districtID, districtName, districtSlug); insertErr != nil {
				return insertErr
			}
		} else if err != nil {
			return err
		}

		createdID = uuid.NewString()
		_, insertLocErr := tx.ExecContext(r.Context(), `
			INSERT INTO platform_delivery_localities (
				id, district_id, name, slug, state_name, pin_codes, latitude, longitude,
				service_radius_km, delivery_enabled, is_active, launch_status, customer_registration_enabled,
				food_delivery_enabled, grocery_delivery_enabled, medicines_delivery_enabled,
				local_services_enabled, transport_enabled, merchant_discovery_enabled
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19
			)
		`,
			createdID, districtID, localityName, slug, stateName, pq.Array(cleanedPins),
			input.Latitude, input.Longitude, input.ServiceRadiusKm,
			input.DeliveryEnabled, launchStatus == "active", launchStatus, custRegEnabled,
			input.FoodDeliveryEnabled, input.GroceryDeliveryEnabled, input.MedicinesDeliveryEnabled,
			input.LocalServicesEnabled, input.TransportEnabled, input.MerchantDiscoveryEnabled,
		)
		if insertLocErr != nil {
			return insertLocErr
		}

		return s.logAudit(r.Context(), tx, adminID, "platform_catalog.service_location.create", "platform_delivery_locality", createdID)
	})

	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "LOCATION_EXISTS", "A locality with this name or slug already exists in this district.")
			return
		}
		responseFailure(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, apiEnvelope{
		Data: map[string]string{
			"id":      createdID,
			"message": "Service location created successfully.",
		},
	})
}

// AdminUpdateServiceLocation allows administrators to update serviceability rules,
// coordinates, PIN codes, or toggle delivery / active states.
func (s *Service) AdminUpdateServiceLocation(w http.ResponseWriter, r *http.Request, adminID string) {
	id := r.PathValue("id")
	if !validateUUID(id) {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "Service location ID is invalid.")
		return
	}

	var input ServiceLocationInput
	if !decodeJSON(w, r, &input) {
		return
	}

	cleanedPins := make([]string, 0, len(input.PinCodes))
	for _, p := range input.PinCodes {
		p = strings.TrimSpace(p)
		if p != "" {
			cleanedPins = append(cleanedPins, p)
		}
	}

	launchStatus := strings.TrimSpace(input.LaunchStatus)
	if launchStatus != "active" && launchStatus != "coming_soon" && launchStatus != "inactive" {
		if input.IsActive {
			launchStatus = "active"
		} else {
			launchStatus = "inactive"
		}
	}
	custRegEnabled := true
	if input.CustomerRegistrationEnabled != nil {
		custRegEnabled = *input.CustomerRegistrationEnabled
	}

	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		query := `
			UPDATE platform_delivery_localities SET
				delivery_enabled = $2,
				is_active = $3,
				launch_status = $4,
				customer_registration_enabled = $5,
				state_name = COALESCE(NULLIF($6,''), state_name),
				pin_codes = $7,
				latitude = COALESCE($8, latitude),
				longitude = COALESCE($9, longitude),
				service_radius_km = $10,
				food_delivery_enabled = $11,
				grocery_delivery_enabled = $12,
				medicines_delivery_enabled = $13,
				local_services_enabled = $14,
				transport_enabled = $15,
				merchant_discovery_enabled = $16
			WHERE id = $1
		`
		res, execErr := tx.ExecContext(r.Context(), query,
			id, input.DeliveryEnabled, launchStatus == "active", launchStatus, custRegEnabled, strings.TrimSpace(input.StateName),
			pq.Array(cleanedPins), input.Latitude, input.Longitude, input.ServiceRadiusKm,
			input.FoodDeliveryEnabled, input.GroceryDeliveryEnabled, input.MedicinesDeliveryEnabled,
			input.LocalServicesEnabled, input.TransportEnabled, input.MerchantDiscoveryEnabled,
		)
		if execErr != nil {
			return execErr
		}
		rowsAff, _ := res.RowsAffected()
		if rowsAff == 0 {
			return sql.ErrNoRows
		}

		return s.logAudit(r.Context(), tx, adminID, "platform_catalog.service_location.update", "platform_delivery_locality", id)
	})

	if err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Service location not found.")
			return
		}
		responseFailure(w, err)
		return
	}

	writeJSON(w, http.StatusOK, apiEnvelope{
		Data: map[string]string{
			"id":      id,
			"message": "Service location updated successfully.",
		},
	})
}

// PublicCheckServiceability checks if a given locality ID, PIN code, or GPS coordinates are serviceable,
// returning active capabilities, partial-PIN locality choices, or launch status.
func (s *Service) PublicCheckServiceability(w http.ResponseWriter, r *http.Request) {
	var req ServiceabilityCheckRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	req.PinCode = strings.TrimSpace(req.PinCode)
	req.LocalityID = strings.TrimSpace(req.LocalityID)

	type localityMatch struct {
		ID                          string          `db:"id"`
		Name                        string          `db:"name"`
		DistrictName                string          `db:"district_name"`
		StateName                   string          `db:"state_name"`
		PinCodesJSON                json.RawMessage `db:"pin_codes_json"`
		Latitude                    sql.NullFloat64 `db:"latitude"`
		Longitude                   sql.NullFloat64 `db:"longitude"`
		ServiceRadiusKm             float64         `db:"service_radius_km"`
		DeliveryEnabled             bool            `db:"delivery_enabled"`
		IsActive                    bool            `db:"is_active"`
		LaunchStatus                string          `db:"launch_status"`
		CustomerRegistrationEnabled bool            `db:"customer_registration_enabled"`
		FoodDeliveryEnabled         bool            `db:"food_delivery_enabled"`
		GroceryDeliveryEnabled      bool            `db:"grocery_delivery_enabled"`
		MedicinesDeliveryEnabled    bool            `db:"medicines_delivery_enabled"`
		LocalServicesEnabled        bool            `db:"local_services_enabled"`
		TransportEnabled            bool            `db:"transport_enabled"`
		MerchantDiscoveryEnabled    bool            `db:"merchant_discovery_enabled"`
	}

	const selectCols = `
		SELECT
			l.id::text, l.name, d.name AS district_name,
			COALESCE(l.state_name, 'Odisha') AS state_name,
			COALESCE(to_json(l.pin_codes), '[]'::json) AS pin_codes_json,
			l.latitude, l.longitude,
			COALESCE(l.service_radius_km, 10.0) AS service_radius_km,
			l.delivery_enabled, l.is_active,
			COALESCE(l.launch_status, CASE WHEN l.is_active THEN 'active' ELSE 'inactive' END) AS launch_status,
			COALESCE(l.customer_registration_enabled, true) AS customer_registration_enabled,
			COALESCE(l.food_delivery_enabled, true) AS food_delivery_enabled,
			COALESCE(l.grocery_delivery_enabled, true) AS grocery_delivery_enabled,
			COALESCE(l.medicines_delivery_enabled, true) AS medicines_delivery_enabled,
			COALESCE(l.local_services_enabled, true) AS local_services_enabled,
			COALESCE(l.transport_enabled, true) AS transport_enabled,
			COALESCE(l.merchant_discovery_enabled, true) AS merchant_discovery_enabled
		FROM platform_delivery_localities l
		JOIN platform_districts d ON d.id = l.district_id`

	var match localityMatch
	var found bool

	// 1. Direct locality ID check (from manual locality selection or partial PIN disambiguation)
	if req.LocalityID != "" && validateUUID(req.LocalityID) {
		err := s.db.GetContext(r.Context(), &match, selectCols+` WHERE l.id = $1::uuid AND d.is_active LIMIT 1`, req.LocalityID)
		if err == nil {
			found = true
		} else if !errors.Is(err, sql.ErrNoRows) {
			responseFailure(w, err)
			return
		}
	}

	// 2. PIN code lookup (supports partial PIN coverage by returning matching_localities when >1 match)
	if !found && req.PinCode != "" {
		var pinMatches []localityMatch
		err := s.db.SelectContext(r.Context(), &pinMatches, selectCols+`
			WHERE $1 = ANY(l.pin_codes) AND d.is_active
			  AND COALESCE(l.launch_status, CASE WHEN l.is_active THEN 'active' ELSE 'inactive' END) IN ('active', 'coming_soon')
			ORDER BY (COALESCE(l.launch_status, 'active') = 'active') DESC, l.name ASC`, req.PinCode)
		if err != nil {
			responseFailure(w, err)
			return
		}
		if len(pinMatches) == 1 {
			match = pinMatches[0]
			found = true
		} else if len(pinMatches) > 1 {
			options := make([]MatchingLocalityOption, 0, len(pinMatches))
			for _, pm := range pinMatches {
				options = append(options, MatchingLocalityOption{
					ID:           pm.ID,
					Name:         pm.Name,
					DistrictName: pm.DistrictName,
					StateName:    pm.StateName,
					LaunchStatus: pm.LaunchStatus,
				})
			}
			writeJSON(w, http.StatusOK, apiEnvelope{
				Data: ServiceabilityCheckResponse{
					Serviceable:        false,
					Status:             "partial",
					PinCode:            req.PinCode,
					Message:            "This PIN code covers multiple localities. Please select your exact locality or village.",
					MatchingLocalities: options,
				},
			})
			return
		}
	}

	// 3. PostGIS radius lookup for GPS coordinates
	if !found && req.Latitude != nil && req.Longitude != nil {
		err := s.db.GetContext(r.Context(), &match, selectCols+`
			WHERE d.is_active
			  AND COALESCE(l.launch_status, CASE WHEN l.is_active THEN 'active' ELSE 'inactive' END) IN ('active', 'coming_soon')
			  AND l.latitude IS NOT NULL AND l.longitude IS NOT NULL
			  AND ST_DWithin(
				ST_SetSRID(ST_MakePoint(l.longitude, l.latitude), 4326)::geography,
				ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography,
				COALESCE(l.service_radius_km, 10.0) * 1000.0
			  )
			ORDER BY (COALESCE(l.launch_status, 'active') = 'active') DESC,
			         ST_Distance(
						ST_SetSRID(ST_MakePoint(l.longitude, l.latitude), 4326)::geography,
						ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography
					 ) ASC
			LIMIT 1`, *req.Longitude, *req.Latitude)
		if err == nil {
			found = true
		} else if !errors.Is(err, sql.ErrNoRows) {
			responseFailure(w, err)
			return
		}
	}

	if !found || match.LaunchStatus == "inactive" {
		writeJSON(w, http.StatusOK, apiEnvelope{
			Data: ServiceabilityCheckResponse{
				Serviceable: false,
				Status:      "outside_service_area",
				PinCode:     req.PinCode,
				Message:     "We're on our way! Abashyaka hasn't reached your neighbourhood yet.",
			},
		})
		return
	}

	var pinOut = req.PinCode
	if pinOut == "" && len(match.PinCodesJSON) > 0 {
		var pins []string
		if json.Unmarshal(match.PinCodesJSON, &pins) == nil && len(pins) > 0 {
			pinOut = pins[0]
		}
	}

	var distKm *float64
	if req.Latitude != nil && req.Longitude != nil && match.Latitude.Valid && match.Longitude.Valid {
		d := haversineDistance(*req.Latitude, *req.Longitude, match.Latitude.Float64, match.Longitude.Float64)
		distKm = &d
	}

	if match.LaunchStatus == "coming_soon" || !match.CustomerRegistrationEnabled || !match.IsActive {
		writeJSON(w, http.StatusOK, apiEnvelope{
			Data: ServiceabilityCheckResponse{
				Serviceable:  false,
				Status:       "coming_soon",
				LocalityID:   match.ID,
				LocalityName: match.Name,
				DistrictName: match.DistrictName,
				StateName:    match.StateName,
				PinCode:      pinOut,
				DistanceKm:   distKm,
				Message:      "We're on our way! Abashyaka is launching soon in your area.",
			},
		})
		return
	}

	writeJSON(w, http.StatusOK, apiEnvelope{
		Data: ServiceabilityCheckResponse{
			Serviceable:  true,
			Status:       "active",
			LocalityID:   match.ID,
			LocalityName: match.Name,
			DistrictName: match.DistrictName,
			StateName:    match.StateName,
			PinCode:      pinOut,
			DistanceKm:   distKm,
			Message:      "Great! We are in your area.",
			Capabilities: &ServiceabilityCapabilities{
				FoodDelivery:      match.FoodDeliveryEnabled,
				GroceryDelivery:   match.GroceryDeliveryEnabled,
				MedicinesDelivery: match.MedicinesDeliveryEnabled,
				LocalServices:     match.LocalServicesEnabled,
				Transport:         match.TransportEnabled,
				MerchantDiscovery: match.MerchantDiscoveryEnabled,
			},
		},
	})
}

// PublicNotifyInterest records explicit-consent launch notification requests with deduplication.
func (s *Service) PublicNotifyInterest(w http.ResponseWriter, r *http.Request) {
	var req NotifyInterestRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if !req.ConsentGiven {
		writeError(w, http.StatusBadRequest, "CONSENT_REQUIRED", "Explicit consent is required to register for launch notifications.")
		return
	}
	phone := strings.TrimSpace(req.NotificationPhone)
	fcmToken := strings.TrimSpace(req.FCMToken)
	if phone == "" && fcmToken == "" {
		writeError(w, http.StatusBadRequest, "CONTACT_REQUIRED", "Provide a mobile number or device notification token.")
		return
	}

	pin := strings.TrimSpace(req.PinCode)
	loc := strings.TrimSpace(req.LocalityName)
	dist := strings.TrimSpace(req.DistrictName)
	if dist == "" {
		dist = strings.TrimSpace(req.City)
	}
	ident := phone
	if ident == "" {
		ident = fcmToken
	}
	sum := sha256.Sum256([]byte(strings.ToLower(pin + "|" + loc + "|" + ident)))
	dedupKey := hex.EncodeToString(sum[:])

	var id string
	err := s.db.QueryRowxContext(r.Context(), `
		INSERT INTO location_interest_leads (
			pin_code, locality_name, district_name, phone, fcm_token,
			consent_given, consent_timestamp, dedup_key, latitude, longitude
		) VALUES ($1, $2, $3, $4, $5, true, now(), $6, $7, $8)
		ON CONFLICT (dedup_key) WHERE dedup_key IS NOT NULL DO UPDATE SET
			fcm_token = COALESCE(NULLIF(EXCLUDED.fcm_token, ''), location_interest_leads.fcm_token),
			phone = COALESCE(NULLIF(EXCLUDED.phone, ''), location_interest_leads.phone),
			consent_given = true,
			consent_timestamp = now()
		RETURNING id::text
	`, pin, loc, dist, phone, fcmToken, dedupKey, req.Latitude, req.Longitude).Scan(&id)
	if err != nil {
		responseFailure(w, err)
		return
	}

	city := dist
	if city == "" {
		city = "Odisha"
	}
	_, _ = s.db.ExecContext(r.Context(), `
		INSERT INTO unserved_location_demand (query, locality, city, latitude, longitude, notification_phone)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, pin, loc, city, req.Latitude, req.Longitude, phone)

	writeJSON(w, http.StatusCreated, apiEnvelope{
		Data: map[string]string{
			"id":      id,
			"status":  "recorded",
			"message": "You're on the list! We will notify you as soon as Abashyaka launches in your area.",
		},
	})
}

func haversineDistance(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKm = 6371.0
	dLat := (lat2 - lat1) * (math.Pi / 180.0)
	dLon := (lon2 - lon1) * (math.Pi / 180.0)

	rLat1 := lat1 * (math.Pi / 180.0)
	rLat2 := lat2 * (math.Pi / 180.0)

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Sin(dLon/2)*math.Sin(dLon/2)*math.Cos(rLat1)*math.Cos(rLat2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return earthRadiusKm * c
}
