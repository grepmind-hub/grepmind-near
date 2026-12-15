package transport

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
	"abashyaka/backend/pkg/database"
)

// PushNotifier sends best-effort FCM/in-app notifications on booking transitions.
type PushNotifier interface {
	NotifyUser(ctx context.Context, userID, title, body string, data map[string]string)
}

type Service struct {
	db       *database.DB
	notifier PushNotifier
}

func NewService(db *database.DB, notifier PushNotifier) *Service {
	return &Service{db: db, notifier: notifier}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

// MaskRegistration masks middle characters of a vehicle plate for public discovery.
func MaskRegistration(reg string) string {
	clean := strings.TrimSpace(strings.ToUpper(reg))
	if len(clean) <= 4 {
		return clean
	}
	parts := strings.Fields(clean)
	if len(parts) >= 3 {
		return fmt.Sprintf("%s %s •••• %s", parts[0], parts[1], parts[len(parts)-1])
	}
	prefix := clean[:4]
	if len(clean) > 8 {
		return prefix + " •••• " + clean[len(clean)-4:]
	}
	return prefix + " ••••"
}

func GeneratePickupOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%04d", n.Int64()), nil
}

func HashOTP(bookingID, otp string) string {
	sum := sha256.Sum256([]byte(bookingID + ":" + strings.TrimSpace(otp)))
	return hex.EncodeToString(sum[:])
}

func newRefCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	code := int64(100000)
	if err == nil {
		code += n.Int64()
	}
	return fmt.Sprintf("TRN-%s-%06d", time.Now().UTC().Format("20060102"), code)
}

type VehicleCategory struct {
	Slug              string `db:"slug" json:"slug"`
	Segment           string `db:"segment" json:"segment"`
	Name              string `db:"name" json:"name"`
	OdiaName          string `db:"odia_name" json:"odia_name"`
	Description       string `db:"description" json:"description"`
	DefaultSeats      int    `db:"default_seats" json:"default_seats"`
	DefaultCapacityKg int    `db:"default_capacity_kg" json:"default_capacity_kg"`
	SortOrder         int    `db:"sort_order" json:"sort_order"`
	IsActive          bool   `db:"is_active" json:"is_active"`
}

type NearbyVehicle struct {
	VehicleID         string   `db:"vehicle_id" json:"vehicle_id"`
	DriverUserID      string   `db:"driver_user_id" json:"driver_user_id"`
	DriverName        string   `db:"driver_name" json:"driver_name"`
	DriverPhone       string   `db:"driver_phone" json:"driver_phone"`
	DriverPhotoURL    string   `db:"driver_photo_url" json:"driver_photo_url"`
	DriverRating      float64  `db:"driver_rating" json:"driver_rating"`
	DriverTotalTrips  int      `db:"driver_total_trips" json:"driver_total_trips"`
	CategorySlug      string   `db:"category_slug" json:"category_slug"`
	CategoryName      string   `db:"category_name" json:"category_name"`
	Segment           string   `db:"segment" json:"segment"`
	MakeModel         string   `db:"make_model" json:"make_model"`
	FrontPhotoURL     string   `db:"front_photo_key" json:"front_photo_url"`
	RegistrationRaw   string   `db:"registration_number" json:"-"`
	MaskedPlate       string   `db:"-" json:"masked_plate"`
	SeatCapacity      int      `db:"seat_capacity" json:"seat_capacity"`
	LoadCapacityKg    int      `db:"load_capacity_kg" json:"load_capacity_kg"`
	TripTypes         []string `db:"-" json:"trip_types"`
	ServiceLocalities []string `db:"-" json:"service_localities"`
	Availability      string   `db:"availability_status" json:"availability_status"`
	DistanceKm        float64  `db:"distance_km" json:"distance_km"`
}

func (s *Service) ListCategories(w http.ResponseWriter, r *http.Request) {
	segment := strings.TrimSpace(r.URL.Query().Get("segment"))
	query := `SELECT slug,segment,name,odia_name,description,default_seats,default_capacity_kg,sort_order,is_active
		FROM transport_vehicle_categories WHERE is_active = true`
	args := []any{}
	if segment == "passenger" || segment == "goods" {
		query += ` AND segment = $1`
		args = append(args, segment)
	}
	query += ` ORDER BY sort_order ASC, name ASC`
	var rows []VehicleCategory
	if err := s.db.SelectContext(r.Context(), &rows, query, args...); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load vehicle categories")
		return
	}
	if rows == nil {
		rows = []VehicleCategory{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rows})
}

func (s *Service) NearbyVehicles(w http.ResponseWriter, r *http.Request) {
	segment := strings.TrimSpace(r.URL.Query().Get("segment"))
	if segment != "passenger" && segment != "goods" {
		segment = "passenger"
	}
	categorySlug := strings.TrimSpace(r.URL.Query().Get("category_slug"))
	lat, errLat := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	lng, errLng := strconv.ParseFloat(r.URL.Query().Get("lng"), 64)
	if errLat != nil || errLng != nil || lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		writeError(w, http.StatusBadRequest, "valid lat and lng are required")
		return
	}
	radiusKm := 5.0
	if raw := r.URL.Query().Get("radius_km"); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed > 0 {
			radiusKm = parsed
		}
	}

	var staleMinutes int
	var maxRadius float64
	if err := s.db.QueryRowxContext(r.Context(), `SELECT location_stale_minutes, max_radius_km::float8 FROM transport_policies WHERE id='default'`).
		Scan(&staleMinutes, &maxRadius); err != nil {
		staleMinutes = 15
		maxRadius = 15
	}
	if radiusKm > maxRadius {
		radiusKm = maxRadius
	}

	type nearbyRow struct {
		NearbyVehicle
		TripTypesArr         pq.StringArray `db:"trip_types"`
		ServiceLocalitiesArr pq.StringArray `db:"service_localities"`
	}
	query := `
		SELECT
			v.id::text AS vehicle_id,
			d.user_id::text AS driver_user_id,
			d.full_name AS driver_name,
			d.phone_e164 AS driver_phone,
			d.photo_url AS driver_photo_url,
			d.rating_avg::float8 AS driver_rating,
			d.total_trips AS driver_total_trips,
			v.category_slug,
			c.name AS category_name,
			v.segment,
			v.make_model,
			v.front_photo_key,
			v.registration_number,
			v.seat_capacity,
			v.load_capacity_kg,
			v.trip_types,
			v.service_localities,
			v.availability_status,
			ROUND((ST_Distance(v.last_location, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography) / 1000.0)::numeric, 2)::float8 AS distance_km
		FROM transport_vehicles v
		JOIN transport_drivers d ON d.user_id = v.driver_user_id
		JOIN transport_vehicle_categories c ON c.slug = v.category_slug
		WHERE v.segment = $3
		  AND v.is_active = true
		  AND c.is_active = true
		  AND d.verification_status = 'approved'
		  AND v.verification_status = 'approved'
		  AND (d.dl_expiry IS NULL OR d.dl_expiry >= CURRENT_DATE)
		  AND (v.insurance_expiry IS NULL OR v.insurance_expiry >= CURRENT_DATE)
		  AND v.availability_status = 'available'
		  AND v.last_location IS NOT NULL
		  AND v.last_location_at >= now() - make_interval(mins => $4)
		  AND ST_DWithin(v.last_location, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography, $5 * 1000.0)`
	args := []any{lng, lat, segment, staleMinutes, radiusKm}
	if categorySlug != "" && categorySlug != "all" {
		query += ` AND v.category_slug = $6`
		args = append(args, categorySlug)
	}
	query += ` ORDER BY distance_km ASC, d.rating_avg DESC LIMIT 50`

	var rawRows []nearbyRow
	if err := s.db.SelectContext(r.Context(), &rawRows, query, args...); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to search nearby vehicles")
		return
	}
	out := make([]NearbyVehicle, 0, len(rawRows))
	for _, row := range rawRows {
		item := row.NearbyVehicle
		item.MaskedPlate = MaskRegistration(item.RegistrationRaw)
		item.TripTypes = []string(row.TripTypesArr)
		item.ServiceLocalities = []string(row.ServiceLocalitiesArr)
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data":      out,
		"radius_km": radiusKm,
		"segment":   segment,
	})
}

type createBookingReq struct {
	VehicleID           string   `json:"vehicle_id"`
	PickupAddress       string   `json:"pickup_address"`
	PickupLocality      string   `json:"pickup_locality"`
	PickupLat           *float64 `json:"pickup_lat"`
	PickupLng           *float64 `json:"pickup_lng"`
	DestinationAddress  string   `json:"destination_address"`
	DestinationLat      *float64 `json:"destination_lat"`
	DestinationLng      *float64 `json:"destination_lng"`
	RequestedTime       string   `json:"requested_time"`
	PassengerCount      int      `json:"passenger_count"`
	GoodsType           string   `json:"goods_type"`
	ApproxWeightKg      float64  `json:"approx_weight_kg"`
	LoadDimensions      string   `json:"load_dimensions"`
	GoodsPhotoKeys      []string `json:"goods_photo_keys"`
	LoadingAssistance   bool     `json:"loading_assistance"`
	UnloadingAssistance bool     `json:"unloading_assistance"`
	Notes               string   `json:"notes"`
}

func (s *Service) CreateBooking(w http.ResponseWriter, r *http.Request, customerUID string) {
	var req createBookingReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.VehicleID = strings.TrimSpace(req.VehicleID)
	req.PickupAddress = strings.TrimSpace(req.PickupAddress)
	req.DestinationAddress = strings.TrimSpace(req.DestinationAddress)
	if req.VehicleID == "" || req.PickupAddress == "" || req.DestinationAddress == "" {
		writeError(w, http.StatusBadRequest, "vehicle_id, pickup_address, and destination_address are required")
		return
	}

	var policyEnabled bool
	if err := s.db.QueryRowxContext(r.Context(), `SELECT booking_enabled FROM transport_policies WHERE id='default'`).Scan(&policyEnabled); err == nil && !policyEnabled {
		writeError(w, http.StatusForbidden, "transport bookings are currently paused by admin")
		return
	}

	var driverUID, segment, categorySlug, availStatus, driverStatus, vehicleStatus string
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT v.driver_user_id::text, v.segment, v.category_slug, v.availability_status, d.verification_status, v.verification_status
		FROM transport_vehicles v
		JOIN transport_drivers d ON d.user_id = v.driver_user_id
		WHERE v.id = $1::uuid AND v.is_active = true`, req.VehicleID).
		Scan(&driverUID, &segment, &categorySlug, &availStatus, &driverStatus, &vehicleStatus)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "vehicle not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to look up vehicle")
		return
	}
	if driverStatus != "approved" || vehicleStatus != "approved" {
		writeError(w, http.StatusConflict, "vehicle is not verified for bookings")
		return
	}
	if availStatus != "available" {
		writeError(w, http.StatusConflict, "vehicle is currently unavailable")
		return
	}
	if segment == "passenger" && req.PassengerCount <= 0 {
		req.PassengerCount = 1
	}
	if segment == "goods" && strings.TrimSpace(req.GoodsType) == "" {
		writeError(w, http.StatusBadRequest, "goods_type is required for goods transport")
		return
	}

	reqTime := time.Now().UTC()
	if strings.TrimSpace(req.RequestedTime) != "" {
		if parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(req.RequestedTime)); err == nil {
			reqTime = parsed
		}
	}

	ref := newRefCode()
	var bookingID string
	err = s.db.QueryRowxContext(r.Context(), `
		INSERT INTO transport_bookings (
			reference_code, customer_user_id, driver_user_id, vehicle_id, segment, category_slug,
			pickup_address, pickup_locality, pickup_location,
			destination_address, destination_location, requested_time,
			passenger_count, goods_type, approx_weight_kg, load_dimensions,
			goods_photo_keys, loading_assistance, unloading_assistance, notes, status
		) VALUES (
			$1, $2::uuid, $3::uuid, $4::uuid, $5, $6,
			$7, $8, CASE WHEN $9::float8 IS NOT NULL AND $10::float8 IS NOT NULL THEN ST_SetSRID(ST_MakePoint($10, $9), 4326)::geography ELSE NULL END,
			$11, CASE WHEN $12::float8 IS NOT NULL AND $13::float8 IS NOT NULL THEN ST_SetSRID(ST_MakePoint($13, $12), 4326)::geography ELSE NULL END,
			$14, $15, $16, $17, $18, $19, $20, $21, $22, 'requested'
		) RETURNING id::text`,
		ref, customerUID, driverUID, req.VehicleID, segment, categorySlug,
		req.PickupAddress, strings.TrimSpace(req.PickupLocality), req.PickupLat, req.PickupLng,
		req.DestinationAddress, req.DestinationLat, req.DestinationLng, reqTime,
		req.PassengerCount, strings.TrimSpace(req.GoodsType), req.ApproxWeightKg, strings.TrimSpace(req.LoadDimensions),
		pq.Array(req.GoodsPhotoKeys), req.LoadingAssistance, req.UnloadingAssistance, strings.TrimSpace(req.Notes),
	).Scan(&bookingID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create transport booking")
		return
	}

	if s.notifier != nil {
		s.notifier.NotifyUser(r.Context(), driverUID,
			"New transport request",
			fmt.Sprintf("Pickup: %s -> %s", req.PickupAddress, req.DestinationAddress),
			map[string]string{"type": "transport_booking_request", "booking_id": bookingID, "segment": segment},
		)
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"data": map[string]any{
			"id":             bookingID,
			"reference_code": ref,
			"status":         "requested",
			"segment":        segment,
		},
	})
}

type BookingView struct {
	ID                  string     `db:"id" json:"id"`
	ReferenceCode       string     `db:"reference_code" json:"reference_code"`
	Segment             string     `db:"segment" json:"segment"`
	CategorySlug        string     `db:"category_slug" json:"category_slug"`
	CategoryName        string     `db:"category_name" json:"category_name"`
	VehicleID           string     `db:"vehicle_id" json:"vehicle_id"`
	MakeModel           string     `db:"make_model" json:"make_model"`
	RegistrationRaw     string     `db:"registration_number" json:"-"`
	VehiclePlate        string     `db:"-" json:"vehicle_plate"`
	DriverUserID        string     `db:"driver_user_id" json:"driver_user_id"`
	DriverName          string     `db:"driver_name" json:"driver_name"`
	DriverPhone         string     `db:"driver_phone" json:"driver_phone"`
	CustomerUserID      string     `db:"customer_user_id" json:"customer_user_id"`
	PickupAddress       string     `db:"pickup_address" json:"pickup_address"`
	PickupLocality      string     `db:"pickup_locality" json:"pickup_locality"`
	DestinationAddress  string     `db:"destination_address" json:"destination_address"`
	RequestedTime       time.Time  `db:"requested_time" json:"requested_time"`
	PassengerCount      int        `db:"passenger_count" json:"passenger_count"`
	GoodsType           string     `db:"goods_type" json:"goods_type"`
	ApproxWeightKg      float64    `db:"approx_weight_kg" json:"approx_weight_kg"`
	LoadDimensions      string     `db:"load_dimensions" json:"load_dimensions"`
	LoadingAssistance   bool       `db:"loading_assistance" json:"loading_assistance"`
	UnloadingAssistance bool       `db:"unloading_assistance" json:"unloading_assistance"`
	Notes               string     `db:"notes" json:"notes"`
	Status              string     `db:"status" json:"status"`
	QuotedFareMinor     int64      `db:"quoted_fare_minor" json:"quoted_fare_minor"`
	QuotationNotes      string     `db:"quotation_notes" json:"quotation_notes"`
	CustomerRating      *int       `db:"customer_rating" json:"customer_rating,omitempty"`
	CustomerReview      string     `db:"customer_review" json:"customer_review,omitempty"`
	CreatedAt           time.Time  `db:"created_at" json:"created_at"`
}

func (s *Service) ListCustomerBookings(w http.ResponseWriter, r *http.Request, customerUID string) {
	var rows []BookingView
	err := s.db.SelectContext(r.Context(), &rows, `
		SELECT
			b.id::text, b.reference_code, b.segment, b.category_slug, c.name AS category_name,
			b.vehicle_id::text, v.make_model, v.registration_number,
			b.driver_user_id::text, d.full_name AS driver_name, d.phone_e164 AS driver_phone,
			b.customer_user_id::text, b.pickup_address, b.pickup_locality, b.destination_address,
			b.requested_time, b.passenger_count, b.goods_type, b.approx_weight_kg::float8,
			b.load_dimensions, b.loading_assistance, b.unloading_assistance, b.notes,
			b.status, b.quoted_fare_minor, b.quotation_notes, b.customer_rating, b.customer_review, b.created_at
		FROM transport_bookings b
		JOIN transport_vehicles v ON v.id = b.vehicle_id
		JOIN transport_drivers d ON d.user_id = b.driver_user_id
		JOIN transport_vehicle_categories c ON c.slug = b.category_slug
		WHERE b.customer_user_id = $1::uuid
		ORDER BY b.created_at DESC
		LIMIT 50`, customerUID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load bookings")
		return
	}
	for i := range rows {
		if rows[i].Status == "confirmed" || rows[i].Status == "arrived" || rows[i].Status == "in_progress" || rows[i].Status == "completed" {
			rows[i].VehiclePlate = rows[i].RegistrationRaw
		} else {
			rows[i].VehiclePlate = MaskRegistration(rows[i].RegistrationRaw)
		}
	}
	if rows == nil {
		rows = []BookingView{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rows})
}

func (s *Service) ConfirmBooking(w http.ResponseWriter, r *http.Request, customerUID string) {
	bookingID := r.PathValue("id")
	tx, err := s.db.BeginTxx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer func() { _ = tx.Rollback() }()

	var vehicleID, driverUID, status string
	err = tx.QueryRowxContext(r.Context(), `
		SELECT vehicle_id::text, driver_user_id::text, status
		FROM transport_bookings
		WHERE id = $1::uuid AND customer_user_id = $2::uuid
		FOR UPDATE`, bookingID, customerUID).Scan(&vehicleID, &driverUID, &status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "booking not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load booking")
		return
	}
	if status != "quoted" {
		writeError(w, http.StatusConflict, "booking must have an active driver fare quote before confirmation")
		return
	}

	var lockedAvail string
	if err := tx.QueryRowxContext(r.Context(), `SELECT availability_status FROM transport_vehicles WHERE id = $1::uuid FOR UPDATE`, vehicleID).
		Scan(&lockedAvail); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to lock vehicle")
		return
	}

	var overlapCount int
	if err := tx.QueryRowxContext(r.Context(), `
		SELECT count(*) FROM transport_bookings
		WHERE vehicle_id = $1::uuid AND id <> $2::uuid AND status IN ('confirmed', 'arrived', 'in_progress')`,
		vehicleID, bookingID).Scan(&overlapCount); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check overlapping bookings")
		return
	}
	if overlapCount > 0 {
		writeError(w, http.StatusConflict, "vehicle is already reserved for another active trip")
		return
	}

	otp, err := GeneratePickupOTP()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate pickup code")
		return
	}
	otpHash := HashOTP(bookingID, otp)

	if _, err := tx.ExecContext(r.Context(), `
		UPDATE transport_bookings
		SET status = 'confirmed', confirmed_at = now(), pickup_otp_hash = $2, updated_at = now()
		WHERE id = $1::uuid`, bookingID, otpHash); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to confirm booking")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE transport_vehicles
		SET availability_status = 'ride_reserved', updated_at = now()
		WHERE id = $1::uuid`, vehicleID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reserve vehicle")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit confirmation")
		return
	}

	if s.notifier != nil {
		s.notifier.NotifyUser(r.Context(), driverUID,
			"Ride confirmed by customer",
			"Proceed to pickup and verify the customer's 4-digit start code.",
			map[string]string{"type": "transport_booking_confirmed", "booking_id": bookingID},
		)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"id":          bookingID,
			"status":      "confirmed",
			"pickup_code": otp,
		},
	})
}

func (s *Service) CancelBooking(w http.ResponseWriter, r *http.Request, uid string) {
	bookingID := r.PathValue("id")
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	tx, err := s.db.BeginTxx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer func() { _ = tx.Rollback() }()

	var vehicleID, status, custID, drvID string
	err = tx.QueryRowxContext(r.Context(), `
		SELECT vehicle_id::text, status, customer_user_id::text, driver_user_id::text
		FROM transport_bookings WHERE id = $1::uuid FOR UPDATE`, bookingID).
		Scan(&vehicleID, &status, &custID, &drvID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "booking not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load booking")
		return
	}
	if custID != uid && drvID != uid {
		writeError(w, http.StatusForbidden, "not authorized for this booking")
		return
	}
	if status == "completed" || status == "cancelled" || status == "declined" || status == "in_progress" {
		writeError(w, http.StatusConflict, "booking cannot be cancelled in current state")
		return
	}

	if _, err := tx.ExecContext(r.Context(), `
		UPDATE transport_bookings
		SET status = 'cancelled', cancelled_by = $2::uuid, cancellation_reason = $3, updated_at = now()
		WHERE id = $1::uuid`, bookingID, uid, strings.TrimSpace(body.Reason)); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to cancel booking")
		return
	}
	if status == "confirmed" || status == "arrived" {
		_, _ = tx.ExecContext(r.Context(), `
			UPDATE transport_vehicles SET availability_status = 'available', updated_at = now()
			WHERE id = $1::uuid AND availability_status = 'ride_reserved'`, vehicleID)
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit cancellation")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": bookingID, "status": "cancelled"}})
}

func (s *Service) RateBooking(w http.ResponseWriter, r *http.Request, customerUID string) {
	bookingID := r.PathValue("id")
	var body struct {
		Rating int    `json:"rating"`
		Review string `json:"review"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Rating < 1 || body.Rating > 5 {
		writeError(w, http.StatusBadRequest, "rating between 1 and 5 is required")
		return
	}

	tx, err := s.db.BeginTxx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer func() { _ = tx.Rollback() }()

	var driverUID, status string
	err = tx.QueryRowxContext(r.Context(), `
		SELECT driver_user_id::text, status FROM transport_bookings
		WHERE id = $1::uuid AND customer_user_id = $2::uuid FOR UPDATE`, bookingID, customerUID).
		Scan(&driverUID, &status)
	if err != nil {
		writeError(w, http.StatusNotFound, "booking not found")
		return
	}
	if status != "completed" {
		writeError(w, http.StatusConflict, "only completed trips can be rated")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE transport_bookings SET customer_rating = $2, customer_review = $3, updated_at = now()
		WHERE id = $1::uuid`, bookingID, body.Rating, strings.TrimSpace(body.Review)); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save rating")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE transport_drivers d
		SET rating_avg = COALESCE((SELECT ROUND(AVG(customer_rating)::numeric, 2) FROM transport_bookings WHERE driver_user_id = d.user_id AND customer_rating IS NOT NULL), 5.00),
		    updated_at = now()
		WHERE d.user_id = $1::uuid`, driverUID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update driver rating")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit rating")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": bookingID, "rating": body.Rating}})
}

func (s *Service) ReportIncident(w http.ResponseWriter, r *http.Request, uid string) {
	bookingID := r.PathValue("id")
	var body struct {
		Category    string `json:"category"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Description) == "" {
		writeError(w, http.StatusBadRequest, "category and description are required")
		return
	}
	var driverUID sql.NullString
	_ = s.db.QueryRowxContext(r.Context(), `SELECT driver_user_id::text FROM transport_bookings WHERE id = $1::uuid AND (customer_user_id = $2::uuid OR driver_user_id = $2::uuid)`, bookingID, uid).Scan(&driverUID)
	var id string
	err := s.db.QueryRowxContext(r.Context(), `
		INSERT INTO transport_safety_incidents (booking_id, reporter_user_id, driver_user_id, category, description)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5) RETURNING id::text`,
		bookingID, uid, driverUID, strings.TrimSpace(body.Category), strings.TrimSpace(body.Description)).Scan(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to submit safety report")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"id": id, "status": "open"}})
}

// --- Driver Workspace ---

type DriverProfile struct {
	UserID             string  `db:"user_id" json:"user_id"`
	FullName           string  `db:"full_name" json:"full_name"`
	PhoneE164          string  `db:"phone_e164" json:"phone_e164"`
	PhotoURL           string  `db:"photo_url" json:"photo_url"`
	DLNumber           string  `db:"dl_number" json:"dl_number"`
	DLCategory         string  `db:"dl_category" json:"dl_category"`
	DLExpiry           *string `db:"dl_expiry" json:"dl_expiry,omitempty"`
	VerificationStatus string  `db:"verification_status" json:"verification_status"`
	RejectionReason    string  `db:"rejection_reason" json:"rejection_reason"`
	RatingAvg          float64 `db:"rating_avg" json:"rating_avg"`
	TotalTrips         int     `db:"total_trips" json:"total_trips"`
}

type DriverVehicle struct {
	ID                 string   `db:"id" json:"id"`
	CategorySlug       string   `db:"category_slug" json:"category_slug"`
	CategoryName       string   `db:"category_name" json:"category_name"`
	Segment            string   `db:"segment" json:"segment"`
	RegistrationNumber string   `db:"registration_number" json:"registration_number"`
	MakeModel          string   `db:"make_model" json:"make_model"`
	SeatCapacity       int      `db:"seat_capacity" json:"seat_capacity"`
	LoadCapacityKg     int      `db:"load_capacity_kg" json:"load_capacity_kg"`
	RCNumber           string   `db:"rc_number" json:"rc_number"`
	InsurancePolicy    string   `db:"insurance_policy" json:"insurance_policy"`
	InsuranceExpiry    *string  `db:"insurance_expiry" json:"insurance_expiry,omitempty"`
	PermitNumber       string   `db:"permit_number" json:"permit_number"`
	PermitExpiry       *string  `db:"permit_expiry" json:"permit_expiry,omitempty"`
	FitnessExpiry      *string  `db:"fitness_expiry" json:"fitness_expiry,omitempty"`
	PUCExpiry          *string  `db:"puc_expiry" json:"puc_expiry,omitempty"`
	FrontPhotoKey      string   `db:"front_photo_key" json:"front_photo_key"`
	SidePhotoKey       string   `db:"side_photo_key" json:"side_photo_key"`
	InteriorPhotoKey   string   `db:"interior_photo_key" json:"interior_photo_key"`
	VerificationStatus string   `db:"verification_status" json:"verification_status"`
	AvailabilityStatus string   `db:"availability_status" json:"availability_status"`
	TripTypes          []string `db:"-" json:"trip_types"`
	ServiceLocalities  []string `db:"-" json:"service_localities"`
	CoverageRadiusKm   float64  `db:"coverage_radius_km" json:"coverage_radius_km"`
	IsActive           bool     `db:"is_active" json:"is_active"`
}

func (s *Service) DriverProfile(w http.ResponseWriter, r *http.Request, uid string) {
	var drv DriverProfile
	err := s.db.GetContext(r.Context(), &drv, `
		SELECT user_id::text, full_name, phone_e164, photo_url, dl_number, dl_category,
		       dl_expiry::text, verification_status, rejection_reason,
		       rating_avg::float8, total_trips
		FROM transport_drivers WHERE user_id = $1::uuid`, uid)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"registered": false}})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load driver profile")
		return
	}

	type vehicleRow struct {
		DriverVehicle
		TripTypesArr         pq.StringArray `db:"trip_types"`
		ServiceLocalitiesArr pq.StringArray `db:"service_localities"`
	}
	var vRows []vehicleRow
	_ = s.db.SelectContext(r.Context(), &vRows, `
		SELECT v.id::text, v.category_slug, c.name AS category_name, v.segment,
		       v.registration_number, v.make_model, v.seat_capacity, v.load_capacity_kg,
		       v.rc_number, v.insurance_policy, v.insurance_expiry::text,
		       v.permit_number, v.permit_expiry::text, v.fitness_expiry::text, v.puc_expiry::text,
		       v.front_photo_key, v.side_photo_key, v.interior_photo_key,
		       v.verification_status, v.availability_status, v.trip_types, v.service_localities,
		       v.coverage_radius_km::float8, v.is_active
		FROM transport_vehicles v
		JOIN transport_vehicle_categories c ON c.slug = v.category_slug
		WHERE v.driver_user_id = $1::uuid
		ORDER BY v.created_at ASC`, uid)

	vehicles := make([]DriverVehicle, 0, len(vRows))
	for _, vr := range vRows {
		v := vr.DriverVehicle
		v.TripTypes = []string(vr.TripTypesArr)
		v.ServiceLocalities = []string(vr.ServiceLocalitiesArr)
		vehicles = append(vehicles, v)
	}

	var todaysRides, pendingRequests int
	_ = s.db.QueryRowxContext(r.Context(), `
		SELECT
			count(*) FILTER (WHERE status = 'completed' AND completed_at >= CURRENT_DATE),
			count(*) FILTER (WHERE status IN ('requested', 'quoted'))
		FROM transport_bookings WHERE driver_user_id = $1::uuid`, uid).Scan(&todaysRides, &pendingRequests)

	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"registered":       true,
			"driver":           drv,
			"vehicles":         vehicles,
			"todays_rides":     todaysRides,
			"pending_requests": pendingRequests,
		},
	})
}

type onboardReq struct {
	FullName           string   `json:"full_name"`
	PhoneE164          string   `json:"phone_e164"`
	PhotoURL           string   `json:"photo_url"`
	DLNumber           string   `json:"dl_number"`
	DLCategory         string   `json:"dl_category"`
	DLExpiry           string   `json:"dl_expiry"`
	CategorySlug       string   `json:"category_slug"`
	RegistrationNumber string   `json:"registration_number"`
	MakeModel          string   `json:"make_model"`
	SeatCapacity       int      `json:"seat_capacity"`
	LoadCapacityKg     int      `json:"load_capacity_kg"`
	RCNumber           string   `json:"rc_number"`
	InsurancePolicy    string   `json:"insurance_policy"`
	InsuranceExpiry    string   `json:"insurance_expiry"`
	PermitNumber       string   `json:"permit_number"`
	PermitExpiry       string   `json:"permit_expiry"`
	FitnessExpiry      string   `json:"fitness_expiry"`
	PUCExpiry          string   `json:"puc_expiry"`
	FrontPhotoKey      string   `json:"front_photo_key"`
	SidePhotoKey       string   `json:"side_photo_key"`
	InteriorPhotoKey   string   `json:"interior_photo_key"`
	TripTypes          []string `json:"trip_types"`
	ServiceLocalities  []string `json:"service_localities"`
	CoverageRadiusKm   float64  `json:"coverage_radius_km"`
}

func (s *Service) OnboardDriver(w http.ResponseWriter, r *http.Request, uid string) {
	var req onboardReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.FullName) == "" || strings.TrimSpace(req.PhoneE164) == "" || strings.TrimSpace(req.DLNumber) == "" || strings.TrimSpace(req.CategorySlug) == "" || strings.TrimSpace(req.RegistrationNumber) == "" {
		writeError(w, http.StatusBadRequest, "full_name, phone_e164, dl_number, category_slug, and registration_number are required")
		return
	}

	var segment string
	var defSeats, defCap int
	if err := s.db.QueryRowxContext(r.Context(), `SELECT segment, default_seats, default_capacity_kg FROM transport_vehicle_categories WHERE slug = $1 AND is_active = true`, req.CategorySlug).
		Scan(&segment, &defSeats, &defCap); err != nil {
		writeError(w, http.StatusBadRequest, "invalid or inactive vehicle category")
		return
	}
	if req.SeatCapacity <= 0 {
		req.SeatCapacity = defSeats
	}
	if req.LoadCapacityKg <= 0 {
		req.LoadCapacityKg = defCap
	}
	if len(req.TripTypes) == 0 {
		req.TripTypes = []string{"local"}
	}
	if req.CoverageRadiusKm <= 0 {
		req.CoverageRadiusKm = 10
	}

	tx, err := s.db.BeginTxx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(r.Context(), `
		INSERT INTO transport_drivers (user_id, full_name, phone_e164, photo_url, dl_number, dl_category, dl_expiry, verification_status)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, NULLIF($7,'')::date, 'pending')
		ON CONFLICT (user_id) DO UPDATE SET
			full_name = EXCLUDED.full_name,
			phone_e164 = EXCLUDED.phone_e164,
			photo_url = CASE WHEN EXCLUDED.photo_url <> '' THEN EXCLUDED.photo_url ELSE transport_drivers.photo_url END,
			dl_number = EXCLUDED.dl_number,
			dl_category = EXCLUDED.dl_category,
			dl_expiry = EXCLUDED.dl_expiry,
			verification_status = 'pending',
			updated_at = now()`,
		uid, strings.TrimSpace(req.FullName), strings.TrimSpace(req.PhoneE164), strings.TrimSpace(req.PhotoURL),
		strings.TrimSpace(req.DLNumber), strings.TrimSpace(req.DLCategory), strings.TrimSpace(req.DLExpiry))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to register driver")
		return
	}

	var vehicleID string
	err = tx.QueryRowxContext(r.Context(), `
		INSERT INTO transport_vehicles (
			driver_user_id, category_slug, segment, registration_number, make_model,
			seat_capacity, load_capacity_kg, rc_number, insurance_policy, insurance_expiry,
			permit_number, permit_expiry, fitness_expiry, puc_expiry,
			front_photo_key, side_photo_key, interior_photo_key,
			trip_types, service_localities, coverage_radius_km, verification_status
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10,'')::date,
			$11, NULLIF($12,'')::date, NULLIF($13,'')::date, NULLIF($14,'')::date,
			$15, $16, $17, $18, $19, $20, 'pending'
		) RETURNING id::text`,
		uid, req.CategorySlug, segment, strings.ToUpper(strings.TrimSpace(req.RegistrationNumber)),
		strings.TrimSpace(req.MakeModel), req.SeatCapacity, req.LoadCapacityKg,
		strings.TrimSpace(req.RCNumber), strings.TrimSpace(req.InsurancePolicy), strings.TrimSpace(req.InsuranceExpiry),
		strings.TrimSpace(req.PermitNumber), strings.TrimSpace(req.PermitExpiry), strings.TrimSpace(req.FitnessExpiry), strings.TrimSpace(req.PUCExpiry),
		strings.TrimSpace(req.FrontPhotoKey), strings.TrimSpace(req.SidePhotoKey), strings.TrimSpace(req.InteriorPhotoKey),
		pq.Array(req.TripTypes), pq.Array(req.ServiceLocalities), req.CoverageRadiusKm).
		Scan(&vehicleID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to register vehicle")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit onboarding")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"data": map[string]any{
			"driver_user_id": uid,
			"vehicle_id":     vehicleID,
			"status":         "pending",
		},
	})
}

func (s *Service) DriverUpdateVehicle(w http.ResponseWriter, r *http.Request, uid string) {
	vehicleID := r.PathValue("id")
	var req onboardReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.FullName) == "" || strings.TrimSpace(req.PhoneE164) == "" || strings.TrimSpace(req.DLNumber) == "" || strings.TrimSpace(req.CategorySlug) == "" || strings.TrimSpace(req.RegistrationNumber) == "" {
		writeError(w, http.StatusBadRequest, "full_name, phone_e164, dl_number, category_slug, and registration_number are required")
		return
	}

	var segment string
	var defSeats, defCap int
	if err := s.db.QueryRowxContext(r.Context(), `SELECT segment, default_seats, default_capacity_kg FROM transport_vehicle_categories WHERE slug = $1 AND is_active = true`, req.CategorySlug).
		Scan(&segment, &defSeats, &defCap); err != nil {
		writeError(w, http.StatusBadRequest, "invalid or inactive vehicle category")
		return
	}
	if req.SeatCapacity <= 0 {
		req.SeatCapacity = defSeats
	}
	if req.LoadCapacityKg <= 0 {
		req.LoadCapacityKg = defCap
	}
	if len(req.TripTypes) == 0 {
		req.TripTypes = []string{"local"}
	}
	if req.CoverageRadiusKm <= 0 {
		req.CoverageRadiusKm = 10
	}

	tx, err := s.db.BeginTxx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(r.Context(), `
		UPDATE transport_drivers
		SET full_name = $2,
		    phone_e164 = $3,
		    photo_url = CASE WHEN $4 <> '' THEN $4 ELSE photo_url END,
		    dl_number = $5,
		    dl_category = $6,
		    dl_expiry = NULLIF($7,'')::date,
		    verification_status = CASE WHEN verification_status = 'rejected' THEN 'pending' ELSE verification_status END,
		    updated_at = now()
		WHERE user_id = $1::uuid`,
		uid, strings.TrimSpace(req.FullName), strings.TrimSpace(req.PhoneE164), strings.TrimSpace(req.PhotoURL),
		strings.TrimSpace(req.DLNumber), strings.TrimSpace(req.DLCategory), strings.TrimSpace(req.DLExpiry))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update driver profile")
		return
	}

	res, err := tx.ExecContext(r.Context(), `
		UPDATE transport_vehicles
		SET category_slug = $3,
		    segment = $4,
		    registration_number = $5,
		    make_model = $6,
		    seat_capacity = $7,
		    load_capacity_kg = $8,
		    rc_number = $9,
		    insurance_policy = $10,
		    insurance_expiry = NULLIF($11,'')::date,
		    permit_number = $12,
		    permit_expiry = NULLIF($13,'')::date,
		    fitness_expiry = NULLIF($14,'')::date,
		    puc_expiry = NULLIF($15,'')::date,
		    front_photo_key = CASE WHEN $16 <> '' THEN $16 ELSE front_photo_key END,
		    side_photo_key = CASE WHEN $17 <> '' THEN $17 ELSE side_photo_key END,
		    interior_photo_key = CASE WHEN $18 <> '' THEN $18 ELSE interior_photo_key END,
		    trip_types = $19,
		    service_localities = $20,
		    coverage_radius_km = $21,
		    verification_status = 'pending',
		    updated_at = now()
		WHERE id = $1::uuid AND driver_user_id = $2::uuid`,
		vehicleID, uid, req.CategorySlug, segment, strings.ToUpper(strings.TrimSpace(req.RegistrationNumber)),
		strings.TrimSpace(req.MakeModel), req.SeatCapacity, req.LoadCapacityKg,
		strings.TrimSpace(req.RCNumber), strings.TrimSpace(req.InsurancePolicy), strings.TrimSpace(req.InsuranceExpiry),
		strings.TrimSpace(req.PermitNumber), strings.TrimSpace(req.PermitExpiry), strings.TrimSpace(req.FitnessExpiry), strings.TrimSpace(req.PUCExpiry),
		strings.TrimSpace(req.FrontPhotoKey), strings.TrimSpace(req.SidePhotoKey), strings.TrimSpace(req.InteriorPhotoKey),
		pq.Array(req.TripTypes), pq.Array(req.ServiceLocalities), req.CoverageRadiusKm)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update vehicle")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "vehicle not found")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit vehicle update")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"vehicle_id": vehicleID, "status": "pending"}})
}

func (s *Service) UpdateAvailability(w http.ResponseWriter, r *http.Request, uid string) {
	var body struct {
		VehicleID string   `json:"vehicle_id"`
		Status    string   `json:"status"`
		Lat       *float64 `json:"lat"`
		Lng       *float64 `json:"lng"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Status != "available" && body.Status != "busy" && body.Status != "offline" {
		writeError(w, http.StatusBadRequest, "status must be available, busy, or offline")
		return
	}
	if body.VehicleID == "" {
		writeError(w, http.StatusBadRequest, "vehicle_id is required")
		return
	}

	var driverStatus, vehicleStatus, currentAvail string
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT d.verification_status, v.verification_status, v.availability_status
		FROM transport_vehicles v
		JOIN transport_drivers d ON d.user_id = v.driver_user_id
		WHERE v.id = $1::uuid AND v.driver_user_id = $2::uuid AND v.is_active = true`, body.VehicleID, uid).
		Scan(&driverStatus, &vehicleStatus, &currentAvail)
	if err != nil {
		writeError(w, http.StatusNotFound, "vehicle not found")
		return
	}
	if body.Status == "available" && (driverStatus != "approved" || vehicleStatus != "approved") {
		writeError(w, http.StatusForbidden, "driver and vehicle must be approved by Admin before going available")
		return
	}
	if currentAvail == "ride_reserved" && body.Status == "available" {
		writeError(w, http.StatusConflict, "complete or cancel active confirmed trip before marking available")
		return
	}
	if body.Status == "available" && (body.Lat == nil || body.Lng == nil) {
		// Allow GPS update if previously stored, otherwise require lat/lng
		var hasLoc bool
		_ = s.db.QueryRowxContext(r.Context(), `SELECT last_location IS NOT NULL FROM transport_vehicles WHERE id = $1::uuid`, body.VehicleID).Scan(&hasLoc)
		if !hasLoc {
			writeError(w, http.StatusBadRequest, "GPS location (lat, lng) is required to go available")
			return
		}
	}

	_, err = s.db.ExecContext(r.Context(), `
		UPDATE transport_vehicles
		SET availability_status = $2,
		    last_location = CASE WHEN $3::float8 IS NOT NULL AND $4::float8 IS NOT NULL THEN ST_SetSRID(ST_MakePoint($4, $3), 4326)::geography ELSE last_location END,
		    last_location_at = CASE WHEN $3::float8 IS NOT NULL AND $4::float8 IS NOT NULL THEN now() WHEN $2 = 'available' THEN now() ELSE last_location_at END,
		    updated_at = now()
		WHERE id = $1::uuid AND driver_user_id = $5::uuid`,
		body.VehicleID, body.Status, body.Lat, body.Lng, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update availability")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"vehicle_id": body.VehicleID, "availability_status": body.Status}})
}

func (s *Service) ListDriverBookings(w http.ResponseWriter, r *http.Request, uid string) {
	var rows []BookingView
	err := s.db.SelectContext(r.Context(), &rows, `
		SELECT
			b.id::text, b.reference_code, b.segment, b.category_slug, c.name AS category_name,
			b.vehicle_id::text, v.make_model, v.registration_number,
			b.driver_user_id::text, COALESCE(u.display_name, u.phone_e164, 'Customer') AS driver_name, COALESCE(u.phone_e164, '') AS driver_phone,
			b.customer_user_id::text, b.pickup_address, b.pickup_locality, b.destination_address,
			b.requested_time, b.passenger_count, b.goods_type, b.approx_weight_kg::float8,
			b.load_dimensions, b.loading_assistance, b.unloading_assistance, b.notes,
			b.status, b.quoted_fare_minor, b.quotation_notes, b.customer_rating, b.customer_review, b.created_at
		FROM transport_bookings b
		JOIN transport_vehicles v ON v.id = b.vehicle_id
		JOIN transport_vehicle_categories c ON c.slug = b.category_slug
		JOIN users u ON u.id = b.customer_user_id
		WHERE b.driver_user_id = $1::uuid
		ORDER BY b.created_at DESC
		LIMIT 50`, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load driver bookings")
		return
	}
	for i := range rows {
		rows[i].VehiclePlate = rows[i].RegistrationRaw
	}
	if rows == nil {
		rows = []BookingView{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rows})
}

func (s *Service) QuoteBooking(w http.ResponseWriter, r *http.Request, uid string) {
	bookingID := r.PathValue("id")
	var body struct {
		QuotedFareMinor int64  `json:"quoted_fare_minor"`
		QuotationNotes  string `json:"quotation_notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.QuotedFareMinor <= 0 {
		writeError(w, http.StatusBadRequest, "quoted_fare_minor > 0 is required")
		return
	}

	var customerUID string
	err := s.db.QueryRowxContext(r.Context(), `
		UPDATE transport_bookings
		SET status = 'quoted', quoted_fare_minor = $3, quotation_notes = $4, quoted_at = now(), updated_at = now()
		WHERE id = $1::uuid AND driver_user_id = $2::uuid AND status IN ('requested', 'quoted')
		RETURNING customer_user_id::text`, bookingID, uid, body.QuotedFareMinor, strings.TrimSpace(body.QuotationNotes)).
		Scan(&customerUID)
	if err != nil {
		writeError(w, http.StatusConflict, "booking not found or not eligible for fare quotation")
		return
	}
	if s.notifier != nil {
		s.notifier.NotifyUser(r.Context(), customerUID,
			"Fare quotation received",
			fmt.Sprintf("Driver quoted ₹%.2f. Open Transport Bookings to confirm.", float64(body.QuotedFareMinor)/100.0),
			map[string]string{"type": "transport_booking_quoted", "booking_id": bookingID},
		)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": bookingID, "status": "quoted", "quoted_fare_minor": body.QuotedFareMinor}})
}

func (s *Service) DeclineBooking(w http.ResponseWriter, r *http.Request, uid string) {
	bookingID := r.PathValue("id")
	res, err := s.db.ExecContext(r.Context(), `
		UPDATE transport_bookings SET status = 'declined', updated_at = now()
		WHERE id = $1::uuid AND driver_user_id = $2::uuid AND status IN ('requested', 'quoted')`, bookingID, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to decline booking")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "booking cannot be declined")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": bookingID, "status": "declined"}})
}

func (s *Service) ArriveBooking(w http.ResponseWriter, r *http.Request, uid string) {
	bookingID := r.PathValue("id")
	res, err := s.db.ExecContext(r.Context(), `
		UPDATE transport_bookings SET status = 'arrived', updated_at = now()
		WHERE id = $1::uuid AND driver_user_id = $2::uuid AND status = 'confirmed'`, bookingID, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to mark arrived")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "booking must be confirmed first")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": bookingID, "status": "arrived"}})
}

func (s *Service) StartBooking(w http.ResponseWriter, r *http.Request, uid string) {
	bookingID := r.PathValue("id")
	var body struct {
		PickupCode string `json:"pickup_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.PickupCode) == "" {
		writeError(w, http.StatusBadRequest, "pickup_code is required")
		return
	}
	var expectedHash string
	err := s.db.QueryRowxContext(r.Context(), `
		SELECT pickup_otp_hash FROM transport_bookings
		WHERE id = $1::uuid AND driver_user_id = $2::uuid AND status IN ('confirmed', 'arrived')`, bookingID, uid).
		Scan(&expectedHash)
	if err != nil {
		writeError(w, http.StatusConflict, "booking not ready to start")
		return
	}
	if HashOTP(bookingID, body.PickupCode) != expectedHash {
		writeError(w, http.StatusBadRequest, "invalid customer pickup code")
		return
	}
	if _, err := s.db.ExecContext(r.Context(), `
		UPDATE transport_bookings SET status = 'in_progress', started_at = now(), updated_at = now()
		WHERE id = $1::uuid`, bookingID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start trip")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": bookingID, "status": "in_progress"}})
}

func (s *Service) CompleteBooking(w http.ResponseWriter, r *http.Request, uid string) {
	bookingID := r.PathValue("id")
	var body struct {
		NextAvailability string `json:"next_availability"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	nextAvail := "available"
	if body.NextAvailability == "busy" || body.NextAvailability == "offline" {
		nextAvail = body.NextAvailability
	}

	tx, err := s.db.BeginTxx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer func() { _ = tx.Rollback() }()

	var vehicleID, custUID string
	err = tx.QueryRowxContext(r.Context(), `
		UPDATE transport_bookings
		SET status = 'completed', completed_at = now(), updated_at = now()
		WHERE id = $1::uuid AND driver_user_id = $2::uuid AND status = 'in_progress'
		RETURNING vehicle_id::text, customer_user_id::text`, bookingID, uid).Scan(&vehicleID, &custUID)
	if err != nil {
		writeError(w, http.StatusConflict, "trip must be in_progress to complete")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE transport_vehicles SET availability_status = $2, updated_at = now() WHERE id = $1::uuid`, vehicleID, nextAvail); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update vehicle availability")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE transport_drivers SET total_trips = total_trips + 1, updated_at = now() WHERE user_id = $1::uuid`, uid); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update driver trip count")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit completion")
		return
	}

	if s.notifier != nil {
		s.notifier.NotifyUser(r.Context(), custUID,
			"Trip completed",
			"Thank you for riding with Abashyaka! Please rate your driver.",
			map[string]string{"type": "transport_booking_completed", "booking_id": bookingID},
		)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": bookingID, "status": "completed", "vehicle_availability": nextAvail}})
}

// --- Admin Portal ---

func (s *Service) AdminListCategories(w http.ResponseWriter, r *http.Request) {
	var rows []VehicleCategory
	if err := s.db.SelectContext(r.Context(), &rows, `SELECT slug,segment,name,odia_name,description,default_seats,default_capacity_kg,sort_order,is_active FROM transport_vehicle_categories ORDER BY sort_order ASC, name ASC`); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load categories")
		return
	}
	if rows == nil {
		rows = []VehicleCategory{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rows})
}

func (s *Service) AdminUpsertCategory(w http.ResponseWriter, r *http.Request) {
	var c VehicleCategory
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil || strings.TrimSpace(c.Slug) == "" || strings.TrimSpace(c.Name) == "" {
		writeError(w, http.StatusBadRequest, "slug, segment, and name are required")
		return
	}
	if c.Segment != "passenger" && c.Segment != "goods" {
		writeError(w, http.StatusBadRequest, "segment must be passenger or goods")
		return
	}
	_, err := s.db.ExecContext(r.Context(), `
		INSERT INTO transport_vehicle_categories (slug, segment, name, odia_name, description, default_seats, default_capacity_kg, sort_order, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (slug) DO UPDATE SET
			segment = EXCLUDED.segment, name = EXCLUDED.name, odia_name = EXCLUDED.odia_name,
			description = EXCLUDED.description, default_seats = EXCLUDED.default_seats,
			default_capacity_kg = EXCLUDED.default_capacity_kg, sort_order = EXCLUDED.sort_order,
			is_active = EXCLUDED.is_active, updated_at = now()`,
		strings.TrimSpace(c.Slug), c.Segment, strings.TrimSpace(c.Name), strings.TrimSpace(c.OdiaName),
		strings.TrimSpace(c.Description), c.DefaultSeats, c.DefaultCapacityKg, c.SortOrder, c.IsActive)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save vehicle category")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": c})
}

func (s *Service) AdminListDrivers(w http.ResponseWriter, r *http.Request) {
	var rows []DriverProfile
	if err := s.db.SelectContext(r.Context(), &rows, `
		SELECT user_id::text, full_name, phone_e164, photo_url, dl_number, dl_category,
		       dl_expiry::text, verification_status, rejection_reason,
		       rating_avg::float8, total_trips
		FROM transport_drivers ORDER BY created_at DESC LIMIT 200`); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list drivers")
		return
	}
	if rows == nil {
		rows = []DriverProfile{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rows})
}

func (s *Service) AdminUpdateDriver(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userId")
	var body struct {
		FullName   string `json:"full_name"`
		PhoneE164  string `json:"phone_e164"`
		PhotoURL   string `json:"photo_url"`
		DLNumber   string `json:"dl_number"`
		DLCategory string `json:"dl_category"`
		DLExpiry   string `json:"dl_expiry"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	_, err := s.db.ExecContext(r.Context(), `
		UPDATE transport_drivers
		SET full_name = COALESCE(NULLIF($2,''), full_name),
		    phone_e164 = COALESCE(NULLIF($3,''), phone_e164),
		    photo_url = CASE WHEN $4 <> '' THEN $4 ELSE photo_url END,
		    dl_number = COALESCE(NULLIF($5,''), dl_number),
		    dl_category = COALESCE(NULLIF($6,''), dl_category),
		    dl_expiry = COALESCE(NULLIF($7,'')::date, dl_expiry),
		    updated_at = now()
		WHERE user_id = $1::uuid`,
		userID, strings.TrimSpace(body.FullName), strings.TrimSpace(body.PhoneE164),
		strings.TrimSpace(body.PhotoURL), strings.TrimSpace(body.DLNumber),
		strings.TrimSpace(body.DLCategory), strings.TrimSpace(body.DLExpiry))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update driver")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"user_id": userID}})
}

func (s *Service) AdminVerifyDriver(w http.ResponseWriter, r *http.Request, adminUID string) {
	userID := r.PathValue("userId")
	var body struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || (body.Status != "approved" && body.Status != "rejected" && body.Status != "suspended") {
		writeError(w, http.StatusBadRequest, "status must be approved, rejected, or suspended")
		return
	}
	_, err := s.db.ExecContext(r.Context(), `
		UPDATE transport_drivers
		SET verification_status = $2,
		    rejection_reason = $3,
		    approved_by = CASE WHEN $2 = 'approved' THEN $4::uuid ELSE approved_by END,
		    approved_at = CASE WHEN $2 = 'approved' THEN now() ELSE approved_at END,
		    updated_at = now()
		WHERE user_id = $1::uuid`, userID, body.Status, strings.TrimSpace(body.Reason), adminUID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update driver status")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"user_id": userID, "verification_status": body.Status}})
}

func (s *Service) AdminListVehicles(w http.ResponseWriter, r *http.Request) {
	type adminVehicle struct {
		ID                 string   `db:"id" json:"id"`
		DriverUserID       string   `db:"driver_user_id" json:"driver_user_id"`
		DriverName         string   `db:"driver_name" json:"driver_name"`
		DriverPhone        string   `db:"driver_phone" json:"driver_phone"`
		DriverPhotoURL     string   `db:"driver_photo_url" json:"driver_photo_url"`
		CategorySlug       string   `db:"category_slug" json:"category_slug"`
		CategoryName       string   `db:"category_name" json:"category_name"`
		Segment            string   `db:"segment" json:"segment"`
		RegistrationNumber string   `db:"registration_number" json:"registration_number"`
		MakeModel          string   `db:"make_model" json:"make_model"`
		SeatCapacity       int      `db:"seat_capacity" json:"seat_capacity"`
		LoadCapacityKg     int      `db:"load_capacity_kg" json:"load_capacity_kg"`
		RCNumber           string   `db:"rc_number" json:"rc_number"`
		InsurancePolicy    string   `db:"insurance_policy" json:"insurance_policy"`
		InsuranceExpiry    *string  `db:"insurance_expiry" json:"insurance_expiry,omitempty"`
		PermitNumber       string   `db:"permit_number" json:"permit_number"`
		PermitExpiry       *string  `db:"permit_expiry" json:"permit_expiry,omitempty"`
		FitnessExpiry      *string  `db:"fitness_expiry" json:"fitness_expiry,omitempty"`
		PUCExpiry          *string  `db:"puc_expiry" json:"puc_expiry,omitempty"`
		FrontPhotoKey      string   `db:"front_photo_key" json:"front_photo_key"`
		SidePhotoKey       string   `db:"side_photo_key" json:"side_photo_key"`
		InteriorPhotoKey   string   `db:"interior_photo_key" json:"interior_photo_key"`
		ServiceLocalities  []string `db:"-" json:"service_localities"`
		CoverageRadiusKm   float64  `db:"coverage_radius_km" json:"coverage_radius_km"`
		VerificationStatus string   `db:"verification_status" json:"verification_status"`
		AvailabilityStatus string   `db:"availability_status" json:"availability_status"`
		IsActive           bool     `db:"is_active" json:"is_active"`
	}
	type adminVehicleRow struct {
		adminVehicle
		ServiceLocalitiesArr pq.StringArray `db:"service_localities"`
	}
	var rawRows []adminVehicleRow
	if err := s.db.SelectContext(r.Context(), &rawRows, `
		SELECT v.id::text, v.driver_user_id::text, d.full_name AS driver_name, d.phone_e164 AS driver_phone,
		       d.photo_url AS driver_photo_url,
		       v.category_slug, c.name AS category_name, v.segment, v.registration_number, v.make_model,
		       v.seat_capacity, v.load_capacity_kg, v.rc_number, v.insurance_policy, v.insurance_expiry::text,
		       v.permit_number, v.permit_expiry::text, v.fitness_expiry::text, v.puc_expiry::text,
		       v.front_photo_key, v.side_photo_key, v.interior_photo_key, v.service_localities,
		       v.coverage_radius_km::float8, v.verification_status, v.availability_status, v.is_active
		FROM transport_vehicles v
		JOIN transport_drivers d ON d.user_id = v.driver_user_id
		JOIN transport_vehicle_categories c ON c.slug = v.category_slug
		ORDER BY v.created_at DESC LIMIT 200`); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list vehicles")
		return
	}
	rows := make([]adminVehicle, 0, len(rawRows))
	for _, rr := range rawRows {
		v := rr.adminVehicle
		v.ServiceLocalities = []string(rr.ServiceLocalitiesArr)
		rows = append(rows, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rows})
}

func (s *Service) AdminUpdateVehicle(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req onboardReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	_, err := s.db.ExecContext(r.Context(), `
		UPDATE transport_vehicles
		SET registration_number = COALESCE(NULLIF($2,''), registration_number),
		    make_model = COALESCE(NULLIF($3,''), make_model),
		    seat_capacity = CASE WHEN $4 > 0 THEN $4 ELSE seat_capacity END,
		    load_capacity_kg = CASE WHEN $5 > 0 THEN $5 ELSE load_capacity_kg END,
		    rc_number = COALESCE(NULLIF($6,''), rc_number),
		    insurance_policy = COALESCE(NULLIF($7,''), insurance_policy),
		    insurance_expiry = COALESCE(NULLIF($8,'')::date, insurance_expiry),
		    permit_number = COALESCE(NULLIF($9,''), permit_number),
		    permit_expiry = COALESCE(NULLIF($10,'')::date, permit_expiry),
		    fitness_expiry = COALESCE(NULLIF($11,'')::date, fitness_expiry),
		    puc_expiry = COALESCE(NULLIF($12,'')::date, puc_expiry),
		    front_photo_key = CASE WHEN $13 <> '' THEN $13 ELSE front_photo_key END,
		    side_photo_key = CASE WHEN $14 <> '' THEN $14 ELSE side_photo_key END,
		    interior_photo_key = CASE WHEN $15 <> '' THEN $15 ELSE interior_photo_key END,
		    service_localities = CASE WHEN array_length($16::text[], 1) > 0 THEN $16::text[] ELSE service_localities END,
		    coverage_radius_km = CASE WHEN $17 > 0 THEN $17 ELSE coverage_radius_km END,
		    updated_at = now()
		WHERE id = $1::uuid`,
		id, strings.ToUpper(strings.TrimSpace(req.RegistrationNumber)), strings.TrimSpace(req.MakeModel),
		req.SeatCapacity, req.LoadCapacityKg, strings.TrimSpace(req.RCNumber),
		strings.TrimSpace(req.InsurancePolicy), strings.TrimSpace(req.InsuranceExpiry),
		strings.TrimSpace(req.PermitNumber), strings.TrimSpace(req.PermitExpiry),
		strings.TrimSpace(req.FitnessExpiry), strings.TrimSpace(req.PUCExpiry),
		strings.TrimSpace(req.FrontPhotoKey), strings.TrimSpace(req.SidePhotoKey), strings.TrimSpace(req.InteriorPhotoKey),
		pq.Array(req.ServiceLocalities), req.CoverageRadiusKm)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update vehicle")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": id}})
}

func (s *Service) AdminVerifyVehicle(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || (body.Status != "approved" && body.Status != "rejected" && body.Status != "suspended") {
		writeError(w, http.StatusBadRequest, "status must be approved, rejected, or suspended")
		return
	}
	_, err := s.db.ExecContext(r.Context(), `
		UPDATE transport_vehicles SET verification_status = $2, updated_at = now() WHERE id = $1::uuid`, id, body.Status)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to verify vehicle")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": id, "verification_status": body.Status}})
}

func (s *Service) AdminListBookings(w http.ResponseWriter, r *http.Request) {
	var rows []BookingView
	if err := s.db.SelectContext(r.Context(), &rows, `
		SELECT
			b.id::text, b.reference_code, b.segment, b.category_slug, c.name AS category_name,
			b.vehicle_id::text, v.make_model, v.registration_number,
			b.driver_user_id::text, d.full_name AS driver_name, d.phone_e164 AS driver_phone,
			b.customer_user_id::text, b.pickup_address, b.pickup_locality, b.destination_address,
			b.requested_time, b.passenger_count, b.goods_type, b.approx_weight_kg::float8,
			b.load_dimensions, b.loading_assistance, b.unloading_assistance, b.notes,
			b.status, b.quoted_fare_minor, b.quotation_notes, b.customer_rating, b.customer_review, b.created_at
		FROM transport_bookings b
		JOIN transport_vehicles v ON v.id = b.vehicle_id
		JOIN transport_drivers d ON d.user_id = b.driver_user_id
		JOIN transport_vehicle_categories c ON c.slug = b.category_slug
		ORDER BY b.created_at DESC LIMIT 200`); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list bookings")
		return
	}
	for i := range rows {
		rows[i].VehiclePlate = rows[i].RegistrationRaw
	}
	if rows == nil {
		rows = []BookingView{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rows})
}

type TransportPolicy struct {
	LocationStaleMinutes int     `db:"location_stale_minutes" json:"location_stale_minutes"`
	DefaultRadiusKm      float64 `db:"default_radius_km" json:"default_radius_km"`
	ExpandedRadiusKm     float64 `db:"expanded_radius_km" json:"expanded_radius_km"`
	MaxRadiusKm          float64 `db:"max_radius_km" json:"max_radius_km"`
	QuoteExpiryMinutes   int     `db:"quote_expiry_minutes" json:"quote_expiry_minutes"`
	BookingEnabled       bool    `db:"booking_enabled" json:"booking_enabled"`
}

func (s *Service) AdminGetPolicies(w http.ResponseWriter, r *http.Request) {
	var p TransportPolicy
	if err := s.db.GetContext(r.Context(), &p, `
		SELECT location_stale_minutes, default_radius_km::float8, expanded_radius_km::float8,
		       max_radius_km::float8, quote_expiry_minutes, booking_enabled
		FROM transport_policies WHERE id='default'`); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load transport policies")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": p})
}

func (s *Service) AdminUpdatePolicies(w http.ResponseWriter, r *http.Request, adminUID string) {
	var p TransportPolicy
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid policy payload")
		return
	}
	if p.LocationStaleMinutes < 1 || p.MaxRadiusKm < 1 {
		writeError(w, http.StatusBadRequest, "invalid policy thresholds")
		return
	}
	_, err := s.db.ExecContext(r.Context(), `
		UPDATE transport_policies
		SET location_stale_minutes = $1, default_radius_km = $2, expanded_radius_km = $3,
		    max_radius_km = $4, quote_expiry_minutes = $5, booking_enabled = $6,
		    updated_by = $7::uuid, updated_at = now()
		WHERE id = 'default'`,
		p.LocationStaleMinutes, p.DefaultRadiusKm, p.ExpandedRadiusKm, p.MaxRadiusKm,
		p.QuoteExpiryMinutes, p.BookingEnabled, adminUID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update transport policies")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": p})
}

func (s *Service) AdminListIncidents(w http.ResponseWriter, r *http.Request) {
	type incidentRow struct {
		ID          string    `db:"id" json:"id"`
		BookingID   *string   `db:"booking_id" json:"booking_id,omitempty"`
		Category    string    `db:"category" json:"category"`
		Description string    `db:"description" json:"description"`
		Status      string    `db:"status" json:"status"`
		AdminNotes  string    `db:"admin_notes" json:"admin_notes"`
		CreatedAt   time.Time `db:"created_at" json:"created_at"`
	}
	var rows []incidentRow
	if err := s.db.SelectContext(r.Context(), &rows, `
		SELECT id::text, booking_id::text, category, description, status, admin_notes, created_at
		FROM transport_safety_incidents ORDER BY created_at DESC LIMIT 100`); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load incidents")
		return
	}
	if rows == nil {
		rows = []incidentRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rows})
}

func (s *Service) AdminResolveIncident(w http.ResponseWriter, r *http.Request, adminUID string) {
	id := r.PathValue("id")
	var body struct {
		Status     string `json:"status"`
		AdminNotes string `json:"admin_notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || (body.Status != "open" && body.Status != "investigating" && body.Status != "resolved") {
		writeError(w, http.StatusBadRequest, "status must be open, investigating, or resolved")
		return
	}
	_, err := s.db.ExecContext(r.Context(), `
		UPDATE transport_safety_incidents
		SET status = $2,
		    admin_notes = $3,
		    resolved_by = CASE WHEN $2 = 'resolved' THEN $4::uuid ELSE resolved_by END,
		    resolved_at = CASE WHEN $2 = 'resolved' THEN now() ELSE resolved_at END
		WHERE id = $1::uuid`, id, body.Status, strings.TrimSpace(body.AdminNotes), adminUID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update incident")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": id, "status": body.Status}})
}
