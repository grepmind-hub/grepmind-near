package healthcare

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/pkg/config"
	"grepmind-near/backend/pkg/database"
)

const defaultHealthcareTimeZone = "Asia/Kolkata"

// Service implements Phase 8A Doctors & Healthcare endpoints on top of
// Abashyaka's existing booking, business membership, and notification engines.
type Service struct {
	db  *database.DB
	hub *notifications.Hub
	cfg *config.Config
}

func NewService(db *database.DB, hub *notifications.Hub, cfg *config.Config) *Service {
	return &Service{db: db, hub: hub, cfg: cfg}
}

func (s *Service) allowSynthetic(r *http.Request) bool {
	if s.cfg == nil {
		return false
	}
	if s.cfg.Env == "test" {
		return true
	}
	if s.cfg.Env != "qa" || r == nil {
		return false
	}
	uid, ok := auth.VerifyBearerUserID(r.Header.Get("Authorization"), s.cfg.JWTSecret)
	if !ok || s.db == nil {
		return false
	}
	var allowed bool
	if err := s.db.GetContext(r.Context(), &allowed, `SELECT EXISTS(
		SELECT 1 FROM users u
		WHERE u.id=$1::uuid AND u.status='active'
		  AND (u.phone_e164 LIKE '+91999000%' OR u.display_name LIKE 'QA %'
		       OR EXISTS(SELECT 1 FROM user_roles ur WHERE ur.user_id=u.id AND ur.role='admin'))
	)`, uid); err != nil {
		return false
	}
	return allowed
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func loadLocation(zone string) *time.Location {
	if strings.TrimSpace(zone) == "" {
		zone = defaultHealthcareTimeZone
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc, _ = time.LoadLocation(defaultHealthcareTimeZone)
	}
	if loc == nil {
		return time.FixedZone("IST", 5*3600+30*60)
	}
	return loc
}

// AuthorizeBusiness verifies that userID is an active owner/manager/staff of businessID.
func (s *Service) AuthorizeBusiness(ctx context.Context, userID, businessID, capability string) (string, bool) {
	var role string
	err := s.db.QueryRowxContext(ctx, `
		SELECT bm.role
		FROM business_members bm
		JOIN businesses b ON b.id = bm.business_id
		WHERE bm.business_id = $1 AND bm.user_id = $2 AND bm.status = 'active' AND b.status != 'deleted'
		LIMIT 1
	`, businessID, userID).Scan(&role)
	if err != nil {
		if err == sql.ErrNoRows {
			err = s.db.QueryRowxContext(ctx, `
				SELECT 'owner'
				FROM businesses
				WHERE id = $1 AND owner_user_id = $2 AND status != 'deleted'
				LIMIT 1
			`, businessID, userID).Scan(&role)
		}
		if err != nil {
			return "", false
		}
	}
	switch capability {
	case "manage":
		return role, role == "owner" || role == "manager"
	case "owner":
		return role, role == "owner"
	default:
		return role, true
	}
}

// ValidAppointmentTransition enforces the Phase 8A appointment lifecycle.
func ValidAppointmentTransition(current, next string) bool {
	switch current {
	case "requested":
		return next == "accepted" || next == "declined" || next == "cancelled" || next == "doctor_unavailable"
	case "accepted":
		return next == "checked_in" || next == "in_progress" || next == "completed" || next == "no_show" || next == "doctor_unavailable" || next == "cancelled" || next == "rescheduled"
	case "rescheduled":
		return next == "accepted" || next == "cancelled" || next == "rescheduled" || next == "doctor_unavailable"
	case "checked_in":
		return next == "in_progress" || next == "completed" || next == "no_show" || next == "doctor_unavailable" || next == "cancelled"
	case "in_progress":
		return next == "completed" || next == "cancelled"
	default:
		return false
	}
}

func freesAppointmentSlot(status string) bool {
	return status == "declined" || status == "cancelled" || status == "doctor_unavailable"
}

// FormatPrivacySafeAppointmentNotification builds lock-screen-safe FCM/SSE text
// without exposing patient diagnoses, clinical notes, or sensitive PII.
func FormatPrivacySafeAppointmentNotification(eventType, doctorName, locationName, whenLabel string) (string, string) {
	doc := strings.TrimSpace(doctorName)
	if doc == "" {
		doc = "your doctor"
	}
	loc := strings.TrimSpace(locationName)
	switch eventType {
	case "appointment.requested":
		return "Appointment Request Received", fmt.Sprintf("Request for %s at %s (%s) has been submitted.", doc, loc, whenLabel)
	case "appointment.accepted":
		return "Appointment Confirmed", fmt.Sprintf("Your appointment with %s at %s (%s) is confirmed. Pay at location.", doc, loc, whenLabel)
	case "appointment.declined":
		return "Appointment Not Available", fmt.Sprintf("Your appointment request with %s at %s could not be confirmed.", doc, loc)
	case "appointment.rescheduled":
		return "Appointment Rescheduled", fmt.Sprintf("%s at %s proposed a new time (%s). Please confirm.", doc, loc, whenLabel)
	case "appointment.cancelled":
		return "Appointment Cancelled", fmt.Sprintf("Your appointment with %s at %s (%s) has been cancelled.", doc, loc, whenLabel)
	case "appointment.doctor_unavailable":
		return "Doctor Unavailable", fmt.Sprintf("%s is unavailable for %s at %s. Please select another slot.", doc, whenLabel, loc)
	case "appointment.checked_in":
		return "Checked In", fmt.Sprintf("You are checked in for %s at %s.", doc, loc)
	case "appointment.completed":
		return "Consultation Completed", fmt.Sprintf("Your consultation with %s at %s is marked complete.", doc, loc)
	default:
		return "Appointment Update", fmt.Sprintf("Update for your appointment with %s at %s.", doc, loc)
	}
}

func (s *Service) publishAppointmentEvent(ctx context.Context, eventType, requestID, customerUserID, businessID, doctorName, locationName, whenLabel, status string) {
	if s.hub == nil {
		return
	}
	title, body := FormatPrivacySafeAppointmentNotification(eventType, doctorName, locationName, whenLabel)
	if customerUserID != "" {
		s.hub.Publish(ctx, notifications.Event{
			ID:         fmt.Sprintf("%s:%s:cust:%s", eventType, requestID, status),
			Type:       eventType,
			UserID:     customerUserID,
			RequestID:  requestID,
			Title:      title,
			Body:       body,
			FCMChannel: "orders",
			SendFCM:    true,
			Payload: map[string]any{
				"request_id": requestID,
				"status":     status,
				"kind":       "healthcare_appointment",
			},
		})
	}
	if businessID != "" {
		s.hub.Publish(ctx, notifications.Event{
			ID:         fmt.Sprintf("%s:%s:biz:%s", eventType, requestID, status),
			Type:       eventType,
			BusinessID: businessID,
			RequestID:  requestID,
			Title:      "Appointment Update",
			Body:       fmt.Sprintf("Appointment %s updated to %s.", requestID[:8], status),
			FCMChannel: "merchant_operations",
			SendFCM:    eventType == "appointment.requested" || eventType == "appointment.cancelled",
			Payload: map[string]any{
				"request_id": requestID,
				"status":     status,
				"kind":       "healthcare_appointment",
			},
		})
	}
}
