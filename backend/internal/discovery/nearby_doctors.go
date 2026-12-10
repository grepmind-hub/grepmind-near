package discovery

import (
	"database/sql"
	"math"
	"net/http"
	"strconv"
	"strings"
)

// Phase 8C.6 — Nearby consultation layer.
//
// Verified, publicly approved doctors at their approved consultation
// locations (clinic/hospital/pharmacy premises), ordered by real PostGIS
// distance from the search center. Coordinates and addresses come from the
// host business's public premises only — a doctor's private residence is
// never stored on these tables and never exposed here. Eligibility mirrors
// universal search (verified + public-approved + non-suspended doctor,
// approved + active location, approved business).

type NearbyDoctorLocation struct {
	DoctorID             string   `json:"doctor_id"`
	DoctorName           string   `json:"doctor_name"`
	Specialization       string   `json:"specialization"`
	Qualifications       string   `json:"qualifications"`
	ProfilePhotoURL      string   `json:"profile_photo_url,omitempty"`
	LocationType         string   `json:"location_type"`
	ConsultationFeeMinor *int     `json:"consultation_fee_minor,omitempty"`
	BusinessID           string   `json:"business_id"`
	BusinessName         string   `json:"business_name"`
	AddressText          string   `json:"address_text"`
	Locality             string   `json:"locality,omitempty"`
	City                 string   `json:"city,omitempty"`
	Latitude             *float64 `json:"latitude,omitempty"`
	Longitude            *float64 `json:"longitude,omitempty"`
	DistanceM            *float64 `json:"distance_m,omitempty"`
}

func (s *Service) NearbyDoctors(w http.ResponseWriter, r *http.Request) {
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	if len(city) > 120 {
		writeError(w, 400, "VALIDATION_ERROR", "Invalid city filter.")
		return
	}
	lat, err := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	lng, err2 := strconv.ParseFloat(r.URL.Query().Get("lng"), 64)
	if err != nil || err2 != nil || math.IsNaN(lat) || math.IsNaN(lng) || math.IsInf(lat, 0) || math.IsInf(lng, 0) || lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", errInvalidCoordinates.Error())
		return
	}
	radiusM := 5000
	if v := r.URL.Query().Get("radius_m"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 100 && n <= 50000 {
			radiusM = n
		} else {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", errRadiusOutOfRange.Error())
			return
		}
	}
	limit, _ := parsePagination(r)

	syntheticSQL := ""
	if !s.allowSynthetic(r) {
		syntheticSQL = " AND b.is_synthetic = false"
	}
	query := `
		SELECT dp.id::text, dp.full_name, COALESCE(sp.name_en,''),
		       COALESCE(dp.qualifications,''), COALESCE(dp.profile_photo_url,''),
		       dl.location_type, dl.consultation_fee_minor,
		       b.id::text, b.name, COALESCE(b.address_text,''),
		       COALESCE(b.locality,''), COALESCE(b.city,''),
		       ST_Y(b.location::geometry) AS latitude,
		       ST_X(b.location::geometry) AS longitude,
		       ST_Distance(b.location, ST_SetSRID(ST_MakePoint($1, $2)::geography, 4326)) AS distance_m
		FROM doctor_profiles dp
		JOIN specializations sp ON sp.id = dp.primary_specialization_id
		JOIN doctor_locations dl ON dl.doctor_id = dp.id
		JOIN businesses b ON b.id = dl.business_id
		WHERE dp.is_public_approved = true
		  AND dp.verification_status = 'verified'
		  AND dp.operational_status != 'suspended'
		  AND dl.association_status = 'approved'
		  AND dl.is_active = true
		  AND b.status = 'approved'` + syntheticSQL + `
		  AND b.location IS NOT NULL
		  AND lower(b.city) IN ('cuttack','jajpur')
		  AND ($5::text = '' OR lower(b.city) = lower($5))
		  AND ST_DWithin(b.location, ST_SetSRID(ST_MakePoint($1, $2)::geography, 4326), $3)
		ORDER BY distance_m ASC, dp.full_name ASC
		LIMIT $4
	`
	rows, err := s.db.QueryxContext(r.Context(), query, lng, lat, radiusM, limit, city)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load nearby doctors.")
		return
	}
	defer rows.Close()

	results := make([]NearbyDoctorLocation, 0)
	for rows.Next() {
		var item NearbyDoctorLocation
		var photo, address, locality, cityName string
		var fee int
		var latitude, longitude, dist sql.NullFloat64
		if err := rows.Scan(&item.DoctorID, &item.DoctorName, &item.Specialization,
			&item.Qualifications, &photo, &item.LocationType, &fee,
			&item.BusinessID, &item.BusinessName, &address,
			&locality, &cityName, &latitude, &longitude, &dist); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read results.")
			return
		}
		item.ProfilePhotoURL = photo
		item.AddressText = address
		item.Locality = locality
		item.City = cityName
		if fee > 0 {
			item.ConsultationFeeMinor = &fee
		}
		if latitude.Valid {
			item.Latitude = &latitude.Float64
		}
		if longitude.Valid {
			item.Longitude = &longitude.Float64
		}
		if dist.Valid {
			item.DistanceM = &dist.Float64
		}
		results = append(results, item)
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": results,
		"meta": map[string]interface{}{
			"request_id": "nearby-doctors",
			"limit":      limit,
			"count":      len(results),
		},
	})
}
