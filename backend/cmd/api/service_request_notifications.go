package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"grepmind-near/backend/internal/notifications"
)

// serviceRequestNotificationMatrix is the audited FCM/SSE policy for service
// requests (Phase 8B.10, audit image 11): milestone customer events push via
// FCM; intermediate operational steps stay SSE-only. Merchant-facing FCM is
// reserved for genuinely new work (new request, quotation decision, dispute).
type serviceRequestNotificationMatrix struct {
	CustomerFCM map[string]bool
	MerchantFCM map[string]bool
}

var auditedServiceRequestNotificationMatrix = serviceRequestNotificationMatrix{
	CustomerFCM: map[string]bool{
		"accepted": true, "declined": true, "rejected": true,
		"scheduled": true, "rescheduled": true,
		"quotation_submitted": true,
		"completed": true, "cancelled": true, "no_show": true, "disputed": true,
	},
	MerchantFCM: map[string]bool{
		"rescheduled": true, "disputed": true,
	},
}

// formatPrivacySafeServiceRequestNotification builds lock-screen-safe copy:
// no phone numbers, street addresses, descriptions or photo URLs — only the
// service stage. Payloads carry IDs/status only.
func formatPrivacySafeServiceRequestNotification(status string) (title, body string) {
	switch status {
	case "accepted":
		return "Service Request Accepted", "Your service request was accepted. Review the details in the app."
	case "declined", "rejected":
		return "Service Request Updated", "Your service provider could not accept this request. Browse nearby providers in the app."
	case "scheduled", "rescheduled":
		return "Appointment Update", "Your appointment time was updated. Review the new time in the app."
	case "quotation_submitted":
		return "Quotation Submitted", "Your professional submitted a quotation for your approval."
	case "completed":
		return "Service Completed", "Your service request is marked complete. Rate your experience in the app."
	case "cancelled":
		return "Service Request Cancelled", "Your service request was cancelled."
	case "no_show":
		return "Service Update", "Your appointment was marked as a no-show. Contact the provider in the app if this is a mistake."
	case "disputed":
		return "Dispute Opened", "A dispute was opened for your service request. Our team will review it."
	default:
		return "Service Request Update", "Your service request status changed."
	}
}

// publishServiceRequestStatus emits the customer+merchant status events per
// the audited matrix. Event IDs are stable per (type, request, status) so the
// hub's dedup suppresses duplicate delivery.
func publishServiceRequestStatus(hub *notifications.Hub, ctx context.Context, bizID, reqID, customerID, status string) {
	if hub == nil {
		return
	}
	payload := map[string]interface{}{
		"request_id": reqID,
		"business_id": bizID,
		"status":      status,
		"updated_at":  time.Now().UTC().Format(time.RFC3339),
	}
	title, body := formatPrivacySafeServiceRequestNotification(status)
	if customerID != "" {
		hub.Publish(ctx, notifications.Event{
			ID:         fmt.Sprintf("service_request.status_updated:%s:%s:cust:%s", reqID, status, strings.ReplaceAll(status, "_", "-")),
			Type:       "service_request.status_updated",
			BusinessID: bizID,
			RequestID:  reqID,
			UserID:     customerID,
			Title:      title,
			Body:       body,
			Payload:    payload,
			SendFCM:    auditedServiceRequestNotificationMatrix.CustomerFCM[status],
			FCMChannel: "orders",
		})
	}
	merchantBody := fmt.Sprintf("Service request status changed to %s.", status)
	hub.Publish(ctx, notifications.Event{
		ID:         fmt.Sprintf("service_request.status_updated:%s:%s:biz:%s", reqID, status, strings.ReplaceAll(status, "_", "-")),
		Type:       "service_request.status_updated",
		BusinessID: bizID,
		RequestID:  reqID,
		Title:      "Booking Status Updated",
		Body:       merchantBody,
		Payload:    payload,
		SendFCM:    auditedServiceRequestNotificationMatrix.MerchantFCM[status],
		FCMChannel: "merchant_operations",
	})
}
