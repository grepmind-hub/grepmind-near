package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/jmoiron/sqlx"

	"abashyaka/backend/internal/auth"
	"abashyaka/backend/internal/billing"
	"abashyaka/backend/internal/businessclaims"
	"abashyaka/backend/internal/codcash"
	"abashyaka/backend/internal/deliverydispatch"
	"abashyaka/backend/internal/devices"
	"abashyaka/backend/internal/discovery"
	"abashyaka/backend/internal/fcm"
	"abashyaka/backend/internal/financecompliance"
	"abashyaka/backend/internal/financialaccess"
	"abashyaka/backend/internal/financialledger"
	"abashyaka/backend/internal/healthcare"
	"abashyaka/backend/internal/media"
	"abashyaka/backend/internal/merchantanalytics"
	"abashyaka/backend/internal/merchantfinance"
	"abashyaka/backend/internal/moderation"
	"abashyaka/backend/internal/notifications"
	"abashyaka/backend/internal/operations"
	"abashyaka/backend/internal/payments"
	"abashyaka/backend/internal/payouts"
	"abashyaka/backend/internal/platformcatalog"
	"abashyaka/backend/internal/platformcommerce"
	"abashyaka/backend/internal/platformfulfillment"
	"abashyaka/backend/internal/riderearnings"
	"abashyaka/backend/internal/riders"
	"abashyaka/backend/internal/stage3ops"
	"abashyaka/backend/internal/transport"
	"abashyaka/backend/pkg/config"
	"abashyaka/backend/pkg/database"
	"abashyaka/backend/pkg/logger"
)

func main() {
	cfg := config.Load()
	logger.Init(cfg.LogLevel)
	log := logger.Log
	if err := cfg.ValidateAuth(); err != nil {
		log.Fatal().Err(err).Msg("unsafe authentication configuration")
	}
	if err := cfg.ValidateProductionGuards(); err != nil {
		log.Fatal().Err(err).Msg("unsafe production configuration")
	}

	db, err := database.Open(cfg.DBDSN(), cfg.DBMaxOpenConns, cfg.DBMaxIdleConns, 5*time.Minute)
	if err != nil {
		log.Fatal().Err(err).Msg("database connect failed")
	}
	defer db.Close()
	// Phase 9B.2: DB pool metrics source for /metrics (scrape-time snapshot).
	appMetrics.dbStats = func() dbPoolStats {
		s := db.DB.Stats()
		return dbPoolStats{open: s.OpenConnections, inUse: s.InUse, idle: s.Idle, waitCount: s.WaitCount, waitDuration: s.WaitDuration}
	}

	authSvc := auth.NewService(db, cfg)
	discSvc := discovery.NewService(db, cfg)
	modSvc := moderation.NewService(db, cfg)
	mediaSvc, err := media.NewService(db, cfg)
	if err != nil {
		log.Warn().Err(err).Msg("media service initialization warning")
	}

	// Firebase Cloud Messaging service (Phase F1).
	var fcmSvc *fcm.Service
	if strings.TrimSpace(cfg.FCMServiceAccountPath) != "" {
		fcmSvc, err = fcm.NewService(fcm.Config{
			ServiceAccountPath: cfg.FCMServiceAccountPath,
			ProjectID:          cfg.FCMProjectID,
			HTTPTimeout:        cfg.FCMHTTPTimeout,
			MaxRetries:         cfg.FCMMaxRetries,
		})
		if err != nil {
			log.Warn().Err(err).Msg("FCM service initialization warning; push notifications disabled")
		}
	}

	notifHub := notifications.NewHub(db.DB)
	appMetrics.sseStats = notifHub.Stats // Phase 9B.2 SSE/notification counters
	opsSvc := operations.NewService(db)

	// Device registration service (Phase F3).
	deviceSvc := devices.NewService(db.DB, fcmSvc)
	deviceSvc.SetEnvironment(cfg.Env)

	// Wire FCM and device services into the notification hub for push delivery (Phase F7).
	notifHub.SetPushServices(fcmSvc, deviceSvc)

	// Phase 8C.10 engagement notifications: offer fanout + reminder ticker.
	engagementNotifHub = notifHub
	modSvc.SetOfferPublishedPublisher(func(ctx context.Context, businessID, offerID, title string) {
		fanoutOfferPublished(ctx, db, notifHub, businessID, offerID, title)
	})
	startEngagementReminders(context.Background(), db, notifHub)

	// FCM test OTP provider (Phase F4) - QA only, fail-closed in production.
	// Phase 9A.2 Option A: qa_http inbox delivery serves browser QA logins.
	// 9B.6 follow-up: when BOTH are enabled, a routing provider sends
	// installation-scoped app requests via FCM (any number, code pushed only
	// to that registered device) and no-installation browser requests via
	// the scoped QA inbox (allowlisted numbers only). No silent fallback.
	var fcmOTPProvider auth.OTPDeliveryProvider
	qaHTTPActive := cfg.QAOTPDeliveryEnabled && strings.EqualFold(cfg.Env, "qa") && strings.EqualFold(cfg.OTPProvider, "qa_http")
	if cfg.FCMTestOTPEnabled || strings.EqualFold(os.Getenv("FCM_TEST_OTP_ENABLED"), "true") {
		fcmOTPProvider, err = auth.NewFCMOTPDeliveryProvider(auth.FCMOTPConfig{
			DeviceService:  deviceSvc,
			FCMService:     fcmSvc,
			Environment:    cfg.Env,
			Enabled:        true,
			AndroidChannel: cfg.FCMTestOTPChannel,
		})
		if err != nil {
			log.Fatal().Err(err).Msg("FCM test OTP provider configuration error")
		}
	}
	if qaHTTPActive && fcmOTPProvider != nil {
		routingProvider, rerr := auth.NewRoutingOTPProvider(cfg, fcmOTPProvider)
		if rerr != nil {
			log.Fatal().Err(rerr).Msg("routing OTP provider configuration error")
		}
		authSvc.SetOTPProvider(routingProvider)
	} else if fcmOTPProvider != nil {
		authSvc.SetOTPProvider(fcmOTPProvider)
	}

	earningsSvc := riderearnings.NewService(db, cfg)
	codSvc := codcash.NewService(db, cfg.SandboxCODEnabled)
	dispatchSvc := deliverydispatch.NewService(db, notifHub, cfg, earningsSvc.RecordCompletionTx)
	dispatchSvc.SetCODCollectionRecorder(codSvc.RecordCollectionTx)
	dispatchSvc.SetCycleObserver(func(success bool) { appMetrics.WorkerCycle("dispatch", success) })
	mux := setupRouter(authSvc, discSvc, modSvc, mediaSvc, notifHub, opsSvc, platformcommerce.NewService(db, cfg.SandboxCODEnabled), dispatchSvc, earningsSvc, codSvc)

	// Device registration (Phase F3) - authenticated routes.
	mux.HandleFunc("POST /api/v1/devices/register", requireAuth(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		deviceSvc.HandleRegister(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/devices/revoke", requireAuth(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		deviceSvc.HandleRevoke(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/devices", requireAuth(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		deviceSvc.HandleList(w, r, userID)
	}))

	// Pre-login device registration (Phase F3) - unauthenticated.
	// Allows test installations to register before authentication.
	mux.HandleFunc("POST /api/v1/devices/register-prelogin", func(w http.ResponseWriter, r *http.Request) {
		deviceSvc.HandlePreLoginRegister(w, r)
	})

	// Google Sign-In (Phase F6) - server-side ID token verification.
	mux.HandleFunc("POST /api/v1/auth/google/verify", func(w http.ResponseWriter, r *http.Request) {
		handleGoogleSignIn(w, r, authSvc, deviceSvc, cfg.GoogleOAuthClientID)
	})

	// Private Prometheus exposition (Phase 9B.2). The public nginx edge does
	// not proxy /metrics; the handler additionally rejects non-private callers.
	mux.Handle("GET /metrics", appMetrics.Handler())

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           corsMiddleware(cfg.CORSOrigins, csrfMiddleware(observabilityMiddleware(appMetrics, mux))),
		ReadTimeout:       15 * time.Second,
		ReadHeaderTimeout: 10 * time.Second, // 9B.6 (§3.1): slow-header protection; SSE uses WriteTimeout=0 + Flush heartbeats
		WriteTimeout:      0,                // Disabled for long-lived Server-Sent Events (SSE) streams
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Info().Str("addr", srv.Addr).Msg("api server starting")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("api server failed")
		}
	}()
	dispatchCtx, stopDispatch := context.WithCancel(context.Background())
	dispatchSvc.Start(dispatchCtx)
	go merchantfinance.RunAccountingWorker(dispatchCtx, db, cfg.Env)
	go merchantfinance.RunScheduledSettlementWorker(dispatchCtx, db, cfg.Env)
	merchantfinance.CycleObserver = func(success bool) { appMetrics.WorkerCycle("accounting", success) }

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info().Msg("shutting down")
	stopDispatch()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Error().Err(err).Msg("shutdown error")
	}
	fmt.Println("api stopped")
}

func setupRouter(authSvc *auth.Service, discSvc *discovery.Service, modSvc *moderation.Service, mediaSvc *media.Service, notifHub *notifications.Hub, opsSvc *operations.Service, platformCommerceSvc *platformcommerce.Service, services ...any) *http.ServeMux {
	mux := http.NewServeMux()
	fulfillmentSvc := platformfulfillment.NewService(authSvc.DB())
	paymentSvc := payments.NewServiceWithProvider(authSvc.DB(), payments.ProductionProviderForConfig(config.Load()))
	if opsSvc != nil {
		opsSvc.SetSandboxUPIAvailability(paymentSvc.MerchantSandboxAvailable)
	}
	if opsSvc != nil && notifHub != nil {
		opsSvc.SetOrderStatusPublisher(func(ctx context.Context, customerID, businessID, orderID, status string) {
			allowedCustomerFCM := status == "placed" || status == "payment_confirmed" || status == "accepted" ||
				status == "delivered" || status == "cancelled" || status == "rejected" ||
				status == "payment_failed" || status == "refund_completed"
			title := "Order status updated"
			switch status {
			case "placed":
				title = "Order Placed"
			case "payment_confirmed":
				title = "Payment Confirmed"
			case "accepted":
				title = "Partner Accepted"
			case "delivered":
				title = "Order Delivered"
			case "cancelled":
				title = "Order Cancelled"
			case "rejected":
				title = "Order Rejected"
			}
			notifHub.Publish(ctx, notifications.Event{
				Type: "order.status", UserID: customerID, BusinessID: businessID,
				Title:      title,
				Body:       "Your Abashyaka order is now " + strings.ReplaceAll(status, "_", " ") + ".",
				Payload:    map[string]interface{}{"order_id": orderID, "status": status},
				SendFCM:    allowedCustomerFCM,
				FCMChannel: "orders",
			})
			if status == "placed" && businessID != "" {
				var meta struct {
					OwnerID       string `db:"owner_id"`
					RefCode       string `db:"ref_code"`
					PaymentMethod string `db:"payment_method"`
					PaymentStatus string `db:"payment_status"`
					TotalMinor    int64  `db:"total_minor"`
					ItemCount     int    `db:"item_count"`
				}
				_ = authSvc.DB().GetContext(ctx, &meta, `
					SELECT COALESCE(b.owner_user_id::text,'') AS owner_id,
					       COALESCE(o.reference_code,'') AS ref_code,
					       COALESCE(o.payment_method,'') AS payment_method,
					       COALESCE(o.payment_status,'') AS payment_status,
					       ROUND(COALESCE(o.grand_total,0) * 100)::bigint AS total_minor,
					       COALESCE((SELECT COUNT(*) FROM customer_order_items i WHERE i.order_id=o.id),0) AS item_count
					FROM customer_orders o
					LEFT JOIN businesses b ON b.id=o.business_id
					WHERE o.id=$1`, orderID)
				if meta.OwnerID != "" {
					mBody := fmt.Sprintf("Order #%s · %d items · ₹%.2f (%s)", meta.RefCode, meta.ItemCount, float64(meta.TotalMinor)/100.0, meta.PaymentMethod)
					notifHub.Publish(ctx, notifications.Event{
						Type: "platform.order.assigned", UserID: meta.OwnerID, BusinessID: businessID,
						Title: "New Abashyaka Order", Body: mBody,
						Payload: map[string]interface{}{
							"order_id":       orderID,
							"order_number":   meta.RefCode,
							"status":         "placed",
							"payment_method": meta.PaymentMethod,
							"payment_status": meta.PaymentStatus,
							"total_minor":    meta.TotalMinor,
							"item_count":     meta.ItemCount,
						},
						SendFCM:    true,
						FCMChannel: "merchant_operations",
					})
				}
			}
			if status == "cancelled" && businessID != "" {
				var cancelMeta struct {
					RefCode string `db:"ref_code"`
					RiderID string `db:"rider_id"`
				}
				_ = authSvc.DB().GetContext(ctx, &cancelMeta, `
					SELECT COALESCE(o.reference_code,'') AS ref_code,
					       COALESCE((SELECT da.rider_user_id::text FROM delivery_assignments da JOIN delivery_jobs dj ON dj.id=da.job_id WHERE dj.order_id=o.id ORDER BY da.assigned_at DESC LIMIT 1),'') AS rider_id
					FROM customer_orders o WHERE o.id=$1`, orderID)
				orderTag := "Order"
				if cancelMeta.RefCode != "" {
					orderTag = "Order #" + cancelMeta.RefCode
				}
				notifHub.Publish(ctx, notifications.Event{
					Type: "order.cancelled", BusinessID: businessID,
					Title: "Order Cancelled by Customer",
					Body:  orderTag + " was cancelled by the customer. Please stop preparation immediately.",
					Payload: map[string]interface{}{
						"order_id": orderID, "order_number": cancelMeta.RefCode, "status": "cancelled",
					},
					SendFCM:    true,
					FCMChannel: "merchant_operations",
				})
				if cancelMeta.RiderID != "" {
					notifHub.Publish(ctx, notifications.Event{
						Type: "delivery.cancelled", UserID: cancelMeta.RiderID,
						Title: "Delivery Cancelled",
						Body:  orderTag + " was cancelled by the customer. Do not travel to the store or customer.",
						Payload: map[string]interface{}{
							"order_id": orderID, "order_number": cancelMeta.RefCode, "status": "cancelled",
						},
						SendFCM:    true,
						FCMChannel: "orders",
					})
				}
			}
		})
	}
	if notifHub != nil {
		fulfillmentSvc.SetPublisher(func(ctx context.Context, customerID, businessID, orderID, status, reason string) {
			labels := map[string]string{
				"accepted":         "accepted",
				"preparing":        "preparing",
				"ready_for_pickup": "ready for pickup",
				"rejected":         "could not accept",
			}
			payload := map[string]interface{}{"order_id": orderID, "status": status}
			var refCode string
			if err := authSvc.DB().GetContext(ctx, &refCode, `SELECT COALESCE(reference_code,'') FROM customer_orders WHERE id=$1`, orderID); err == nil && refCode != "" {
				payload["order_number"] = refCode
			}
			title := "Partner Accepted"
			customerBody := "Your Abashyaka order is " + labels[status] + "."
			if refCode != "" && status == "accepted" {
				customerBody = "Your order #" + refCode + " has been accepted by your local partner."
			}
			if status == "rejected" {
				title = "Order Rejected"
				customerBody = "Your fulfillment partner could not accept the order: " + reason
				payload["reason"] = reason
			} else if status != "accepted" {
				title = "Order status updated"
			}
			sendCustomerFCM := status == "accepted" || status == "rejected"
			notifHub.Publish(ctx, notifications.Event{
				Type: "order.status", UserID: customerID,
				Title: title, Body: customerBody, Payload: payload,
				SendFCM:    sendCustomerFCM,
				FCMChannel: "orders",
			})
			notifHub.Publish(ctx, notifications.Event{
				Type: "platform.order.status", BusinessID: businessID,
				Title: "Platform order updated", Body: "Order " + orderID + " is " + labels[status] + ".", Payload: payload,
				SendFCM:    false,
				FCMChannel: "merchant_operations",
			})
			if status == "ready_for_pickup" {
				var readyMeta struct {
					RiderID      string `db:"rider_id"`
					BusinessName string `db:"business_name"`
				}
				_ = authSvc.DB().GetContext(ctx, &readyMeta, `
					SELECT COALESCE((SELECT da.rider_user_id::text FROM delivery_assignments da JOIN delivery_jobs dj ON dj.id=da.job_id WHERE dj.order_id=$1 AND da.state='active' ORDER BY da.assigned_at DESC LIMIT 1),'') AS rider_id,
					       COALESCE((SELECT name FROM businesses WHERE id=$2),'the store') AS business_name`, orderID, businessID)
				if readyMeta.RiderID != "" {
					orderTag := "Order"
					if refCode != "" {
						orderTag = "Order #" + refCode
					}
					notifHub.Publish(ctx, notifications.Event{
						Type: "delivery.ready_for_pickup", UserID: readyMeta.RiderID,
						Title:      "Order Ready for Pickup",
						Body:       fmt.Sprintf("%s is packed and ready for pickup at %s.", orderTag, readyMeta.BusinessName),
						Payload:    payload,
						SendFCM:    true,
						FCMChannel: "orders",
					})
				}
			}
		})
		if platformCommerceSvc != nil {
			platformCommerceSvc.SetOrderAssignmentPublisher(func(ctx context.Context, customerID, businessID, orderID string) {
				var meta struct {
					OwnerID       string `db:"owner_id"`
					RefCode       string `db:"ref_code"`
					PaymentMethod string `db:"payment_method"`
					PaymentStatus string `db:"payment_status"`
					TotalMinor    int64  `db:"total_minor"`
					ItemCount     int    `db:"item_count"`
				}
				_ = authSvc.DB().GetContext(ctx, &meta, `
					SELECT COALESCE(b.owner_user_id::text,'') AS owner_id,
					       COALESCE(o.reference_code,'') AS ref_code,
					       COALESCE(o.payment_method,'') AS payment_method,
					       COALESCE(o.payment_status,'') AS payment_status,
					       ROUND(COALESCE(o.grand_total,0) * 100)::bigint AS total_minor,
					       COALESCE((SELECT COUNT(*) FROM platform_customer_order_items i WHERE i.order_id=o.id),0) AS item_count
					FROM customer_orders o
					LEFT JOIN businesses b ON b.id=o.business_id
					WHERE o.id=$1`, orderID)
				merchantBody := fmt.Sprintf("Order #%s · %d items · ₹%.2f (%s)", meta.RefCode, meta.ItemCount, float64(meta.TotalMinor)/100.0, meta.PaymentMethod)
				if meta.RefCode == "" {
					merchantBody = "A new Abashyaka order is awaiting your response."
				}
				notifHub.Publish(ctx, notifications.Event{
					Type: "platform.order.assigned", UserID: meta.OwnerID, BusinessID: businessID,
					Title: "New Abashyaka Order", Body: merchantBody,
					Payload: map[string]interface{}{
						"order_id":       orderID,
						"order_number":   meta.RefCode,
						"status":         "placed",
						"payment_method": meta.PaymentMethod,
						"payment_status": meta.PaymentStatus,
						"total_minor":    meta.TotalMinor,
						"item_count":     meta.ItemCount,
					},
					SendFCM:    meta.OwnerID != "",
					FCMChannel: "merchant_operations",
				})
				custBody := "Your Abashyaka order is awaiting partner acceptance."
				if meta.RefCode != "" {
					custBody = "Your Abashyaka order #" + meta.RefCode + " has been placed."
				}
				notifHub.Publish(ctx, notifications.Event{
					Type: "order.status", UserID: customerID,
					Title: "Order Placed", Body: custBody,
					Payload:    map[string]interface{}{"order_id": orderID, "order_number": meta.RefCode, "status": "placed"},
					SendFCM:    true,
					FCMChannel: "orders",
				})
			})
		}
	}
	claimsSvc := businessclaims.NewService(authSvc.DB())
	analyticsSvc := merchantanalytics.NewService(authSvc.DB(), authSvc.ConfigSecret())
	catalogSvc := platformcatalog.NewService(authSvc.DB())
	merchantFinanceSvc := merchantfinance.NewService(authSvc.DB(), config.Load().Env)
	financeAccessSvc := financialaccess.NewService(authSvc.DB(), config.Load().Env)
	complianceSvc := financecompliance.NewService(authSvc.DB())
	mux.HandleFunc("GET /api/v1/platform/business-profile", complianceSvc.GetPublicBusinessProfile)
	mux.HandleFunc("GET /api/v1/platform/gst-rate-options", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, envelope{"data": []int{0, 500, 1200, 1800, 4000}})
	})
	billingSvc := billing.NewService(authSvc.DB())
	stage3Svc := stage3ops.NewService(authSvc.DB())
	cfg := config.Load()
	payoutProvider := payouts.ProductionProviderForConfig(cfg)
	payoutSvc := payouts.NewService(authSvc.DB(), payoutProvider, cfg.Env)
	riderSvc, riderSvcErr := riders.NewService(authSvc.DB(), config.Load())
	var dispatchSvc *deliverydispatch.Service
	var earningsSvc *riderearnings.Service
	var codSvc *codcash.Service
	for _, service := range services {
		switch value := service.(type) {
		case *deliverydispatch.Service:
			dispatchSvc = value
		case *riderearnings.Service:
			earningsSvc = value
		case *codcash.Service:
			codSvc = value
		}
	}
	if earningsSvc == nil {
		earningsSvc = riderearnings.NewService(authSvc.DB(), config.Load())
	}
	if dispatchSvc == nil {
		dispatchSvc = deliverydispatch.NewService(authSvc.DB(), notifHub, config.Load(), earningsSvc.RecordCompletionTx)
	}
	if codSvc == nil {
		codSvc = codcash.NewService(authSvc.DB(), config.Load().SandboxCODEnabled)
	}
	if notifHub != nil {
		codSvc.SetRemittanceReviewedPublisher(func(ctx context.Context, riderUserID, remittanceID, decision string, amountMinor int64) {
			amountINR := float64(amountMinor) / 100.0
			title := "COD Remittance Verified"
			body := fmt.Sprintf("Your COD remittance of ₹%.2f has been verified and credited to your cash ledger.", amountINR)
			if decision == "dispute" {
				title = "COD Remittance Disputed"
				body = fmt.Sprintf("Your COD remittance of ₹%.2f was marked disputed by Admin. Please review details.", amountINR)
			} else if decision == "reject" {
				title = "COD Remittance Rejected"
				body = fmt.Sprintf("Your COD remittance of ₹%.2f was rejected by Admin. Please resubmit or contact support.", amountINR)
			}
			notifHub.Publish(ctx, notifications.Event{
				Type:       "cod.remittance." + decision,
				UserID:     riderUserID,
				Title:      title,
				Body:       body,
				Payload:    map[string]interface{}{"remittance_id": remittanceID, "decision": decision, "amount_minor": amountMinor},
				SendFCM:    true,
				FCMChannel: "orders",
			})
		})
		if modSvc != nil {
			modSvc.SetBusinessNotificationPublisher(func(ctx context.Context, businessID, eventType, title, body string) {
				notifHub.Publish(ctx, notifications.Event{
					Type:       eventType,
					BusinessID: businessID,
					Title:      title,
					Body:       body,
					SendFCM:    true,
					FCMChannel: "merchant_operations",
				})
			})
		}
	}
	dispatchSvc.SetCODCollectionRecorder(codSvc.RecordCollectionTx)
	if riderSvcErr != nil {
		logger.Log.Error().Err(riderSvcErr).Msg("rider document storage unavailable; uploads disabled")
	}
	if riderSvc != nil {
		mux.HandleFunc("GET /api/v1/rider/localities", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.Localities(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/rider/document-requirements", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.Requirements(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/rider/application", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.OwnApplication(w, r, uid)
		}))
		mux.HandleFunc("PUT /api/v1/rider/application", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.SaveDraft(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/rider/application/submit", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.Submit(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/rider/application/documents", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.UploadDocument(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/rider/profile", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.RiderProfile(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/field-executives/directory", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.FieldExecutiveDirectory(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/field-executives", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.AdminListFieldExecutives(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/field-executives", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.AdminGrantFieldExecutive(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/field-executives/{id}/revoke", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.AdminRevokeFieldExecutive(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/rider-applications", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.AdminList(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/rider-applications/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.AdminDetail(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/rider-applications/{id}/review", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.AdminReview(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/rider-documents/{id}/review", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.AdminReviewDocument(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/rider-document-requirements", requirePrimarySuperadmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.AdminRequirement(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/rider-document-requirements", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.AdminRequirements(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/riders/{id}/suspend", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.AdminSuspend(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/riders/{id}/reactivate", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.AdminReactivate(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/rider-documents/{id}/content", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			riderSvc.DocumentContent(w, r, uid)
		}))
	}
	if dispatchSvc != nil && riderSvc != nil {
		mux.HandleFunc("PUT /api/v1/rider/availability", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.SetAvailability(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/rider/availability/heartbeat", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.Heartbeat(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/rider/availability", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.Availability(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/rider/offers", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.Offers(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/rider/offers/{offerId}", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.GetOffer(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/rider/offers/{offerId}/accept", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.RespondOffer(w, r, uid, "accept")
		}))
		mux.HandleFunc("POST /api/v1/rider/offers/{offerId}/decline", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.RespondOffer(w, r, uid, "decline")
		}))
		mux.HandleFunc("GET /api/v1/rider/assignments/active", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.ActiveAssignment(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/rider/deliveries/history", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.DeliveryHistory(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/rider/cash-accountability", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			codSvc.RiderSummary(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/rider/cash-remittances", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			codSvc.RiderRemittances(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/rider/cash-remittances", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			codSvc.SubmitRemittance(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/rider/delivery-jobs/{jobId}/state", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.RiderTransition(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/rider/delivery-jobs/{jobId}/pickup/verify", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.VerifyPickup(w, r, uid)
		}))

	// Transport & Vehicles (Passenger Cab/Auto & Goods Transport)
	transportSvc := transport.NewService(authSvc.DB(), transportHubNotifier{hub: notifHub})
	mux.HandleFunc("GET /api/v1/transport/categories", func(w http.ResponseWriter, r *http.Request) {
		transportSvc.ListCategories(w, r)
	})
	mux.HandleFunc("GET /api/v1/transport/vehicles/nearby", func(w http.ResponseWriter, r *http.Request) {
		transportSvc.NearbyVehicles(w, r)
	})
	mux.HandleFunc("POST /api/v1/transport/bookings", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.CreateBooking(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/transport/bookings", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.ListCustomerBookings(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/transport/bookings/{id}/confirm", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.ConfirmBooking(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/transport/bookings/{id}/cancel", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.CancelBooking(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/transport/bookings/{id}/rate", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.RateBooking(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/transport/bookings/{id}/incident", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.ReportIncident(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/transport/driver/profile", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.DriverProfile(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/transport/driver/onboard", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.OnboardDriver(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/transport/driver/vehicles/{id}", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.DriverUpdateVehicle(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/transport/driver/availability", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.UpdateAvailability(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/transport/driver/bookings", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.ListDriverBookings(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/transport/driver/bookings/{id}/quote", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.QuoteBooking(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/transport/driver/bookings/{id}/decline", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.DeclineBooking(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/transport/driver/bookings/{id}/arrive", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.ArriveBooking(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/transport/driver/bookings/{id}/start", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.StartBooking(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/transport/driver/bookings/{id}/complete", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.CompleteBooking(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/transport/categories", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		transportSvc.AdminListCategories(w, r)
	}))
	mux.HandleFunc("POST /api/v1/admin/transport/categories", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		transportSvc.AdminUpsertCategory(w, r)
	}))
	mux.HandleFunc("GET /api/v1/admin/transport/drivers", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		transportSvc.AdminListDrivers(w, r)
	}))
	mux.HandleFunc("PATCH /api/v1/admin/transport/drivers/{userId}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		transportSvc.AdminUpdateDriver(w, r)
	}))
	mux.HandleFunc("POST /api/v1/admin/transport/drivers/{userId}/verify", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.AdminVerifyDriver(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/transport/vehicles", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		transportSvc.AdminListVehicles(w, r)
	}))
	mux.HandleFunc("PATCH /api/v1/admin/transport/vehicles/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		transportSvc.AdminUpdateVehicle(w, r)
	}))
	mux.HandleFunc("POST /api/v1/admin/transport/vehicles/{id}/verify", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		transportSvc.AdminVerifyVehicle(w, r)
	}))
	mux.HandleFunc("GET /api/v1/admin/transport/bookings", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		transportSvc.AdminListBookings(w, r)
	}))
	mux.HandleFunc("GET /api/v1/admin/transport/policies", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		transportSvc.AdminGetPolicies(w, r)
	}))
	mux.HandleFunc("PATCH /api/v1/admin/transport/policies", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.AdminUpdatePolicies(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/transport/incidents", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		transportSvc.AdminListIncidents(w, r)
	}))
	mux.HandleFunc("PATCH /api/v1/admin/transport/incidents/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transportSvc.AdminResolveIncident(w, r, uid)
	}))
		mux.HandleFunc("POST /api/v1/rider/delivery-jobs/{jobId}/delivery/confirm", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.ConfirmDelivery(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/rider/delivery-jobs/{jobId}/exceptions", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.ReportException(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/rider/delivery-jobs/{jobId}/unable-to-continue", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.ReportUnableToContinue(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/delivery-jobs", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.AdminBoard(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/cod/remittances", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			codSvc.ListAdminRemittances(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/cod/collections", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			codSvc.ListAdminCollections(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/cod/audit", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			codSvc.Audit(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/cod/reconcile", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			codSvc.Reconcile(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/cod/remittances/{remittanceId}/review", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			codSvc.ReviewRemittance(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/delivery-operations/alerts", requireDeliveryOperator(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.AdminOperationsAlerts(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/delivery-jobs/{jobId}/events", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.AdminEvents(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/delivery-jobs/{jobId}/execution-events", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.AdminExecutionHistory(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/delivery-jobs/{jobId}/eligible-riders", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.EligibleRiders(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/delivery-jobs/{jobId}/retry", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.Retry(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/delivery-jobs/{jobId}/assign", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.ManualAssign(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/delivery-offers/{offerId}/cancel", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.CancelOffer(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/delivery-exceptions", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.AdminExceptions(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/delivery-jobs/{jobId}/exceptions/{exceptionId}/resolve", requireDeliveryOperator(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.ResolveException(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/delivery-recovery-cases", requireDeliveryOperator(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.AdminRecoveryCases(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/delivery-recovery-cases/{caseId}/events", requireDeliveryOperator(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.AdminRecoveryCaseEvents(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/delivery-jobs/{jobId}/recovery", requireDeliveryOperator(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.AdminRecover(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/delivery-jobs/{jobId}/return/finalize", requireDeliveryOperator(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.AdminFinalizeReturn(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/merchant/businesses/{businessId}/delivery-dispatch", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.MerchantSummary(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/merchant/businesses/{businessId}/delivery-jobs/{jobId}/pickup-code", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.IssuePickupCode(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/merchant/businesses/{businessId}/delivery-jobs/{jobId}/return/confirm", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.ConfirmReturn(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/merchant/businesses/{businessId}/delivery-jobs/{jobId}/return/disposition", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.RecordReturnDisposition(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/merchant/businesses/{businessId}/delivery-jobs/{jobId}/recovery/no-handover", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.ConfirmNoHandover(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/orders/{id}/delivery-status", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.CustomerSummary(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/orders/{id}/delivery-history", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.CustomerTimeline(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/orders/{id}/delivery-code", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			dispatchSvc.IssueDeliveryCode(w, r, uid)
		}))
	}
	if earningsSvc != nil && riderSvc != nil {
		mux.HandleFunc("GET /api/v1/rider/earnings/summary", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			earningsSvc.RiderSummary(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/rider/earnings", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			earningsSvc.RiderHistory(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/rider/earnings/{entryId}", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			earningsSvc.RiderDetail(w, r, uid)
		}))
	}
	if payoutSvc != nil && riderSvc != nil {
		mux.HandleFunc("GET /api/v1/rider/settlements", requireRider(authSvc, riderSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			payoutSvc.RiderSettlementHistory(w, r, uid)
		}))
	}
	if earningsSvc != nil {
		// Rider financial data and mutations are restricted to the protected
		// primary superadmin until granular financial reviewer roles are approved.
		mux.HandleFunc("GET /api/v1/admin/rider-earnings/overview", requirePrimarySuperadmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			earningsSvc.AdminOverview(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/rider-earnings/localities", requirePrimarySuperadmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			earningsSvc.AdminLocalities(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/rider-earnings/entries", requirePrimarySuperadmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			earningsSvc.AdminEntries(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/rider-earnings/audit", requirePrimarySuperadmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			earningsSvc.AdminAudit(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/rider-earnings/policies", requirePrimarySuperadmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			earningsSvc.AdminPolicies(w, r, uid)
		}))
		mux.HandleFunc("GET /api/v1/admin/rider-earnings/reconciliation", requirePrimarySuperadmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			earningsSvc.AdminReconciliation(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/rider-earnings/adjustments", requirePrimarySuperadmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			earningsSvc.AdminAdjustment(w, r, uid)
		}))
		mux.HandleFunc("POST /api/v1/admin/rider-earnings/entries/{entryId}/reverse", requirePrimarySuperadmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			earningsSvc.AdminReverse(w, r, uid)
		}))
	}

	// Abashyaka-owned catalog. These routes are separate from merchant-owned
	// products and the existing customer_orders workflows.
	mux.HandleFunc("GET /api/v1/catalog/locations", catalogSvc.ListDeliveryLocations)
	mux.HandleFunc("GET /api/v1/serviceability/locations", catalogSvc.ListDeliveryLocations)
	mux.HandleFunc("POST /api/v1/serviceability/check", catalogSvc.PublicCheckServiceability)
	mux.HandleFunc("POST /api/v1/serviceability/notify-interest", catalogSvc.PublicNotifyInterest)

	// Admin service locations management
	mux.HandleFunc("GET /api/v1/admin/service-locations", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminListServiceLocations(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/service-locations", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminCreateServiceLocation(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/admin/service-locations/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminUpdateServiceLocation(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/catalog/categories", catalogSvc.ListPublicCategories)
	mux.HandleFunc("GET /api/v1/catalog/products", catalogSvc.ListPublicProducts)
	mux.HandleFunc("GET /api/v1/catalog/products/{id}", catalogSvc.GetPublicProduct)
	mux.HandleFunc("GET /api/v1/admin/catalog/categories", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminListCategories(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/catalog/categories", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminCreateCategory(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/admin/catalog/categories/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminUpdateCategory(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/catalog/products", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminListProducts(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/catalog/products", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminCreateProduct(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/catalog/products/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminGetProduct(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/admin/catalog/products/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminUpdateProduct(w, r, uid)
	}))
	mux.HandleFunc("DELETE /api/v1/admin/catalog/products/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminDeleteProduct(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/catalog/products/{id}/variants", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminCreateVariant(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/admin/catalog/variants/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminUpdateVariant(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/catalog/partner-mappings", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminListMappings(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/catalog/partner-mappings", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminCreateMapping(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/admin/catalog/partner-mappings/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminUpdateMapping(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/catalog/partners/{businessId}/coverage", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminListCoverage(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/catalog/partners/{businessId}/coverage", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminAddCoverage(w, r, uid)
	}))
	mux.HandleFunc("DELETE /api/v1/admin/catalog/partners/{businessId}/coverage/{coverageId}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.AdminDeleteCoverage(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{id}/catalog-capabilities", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		catalogSvc.MerchantCapabilities(w, r, uid)
	}))

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, envelope{"status": "ok"})
	})

	// Real-Time Events (Server-Sent Events) & In-App Notifications (Option 5)
	if notifHub != nil {
		mux.HandleFunc("GET /api/v1/events", requireAuth(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			if !authorizeEventSubscription(r.Context(), db, r, userID) {
				writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this event stream.")
				return
			}
			accessToken := auth.AccessTokenFromRequest(r)
			notifHub.ServeSSE(w, r, userID, func(ctx context.Context) bool {
				_, err := authSvc.ValidateMerchantRequest(r.WithContext(ctx), accessToken)
				return err == nil && (!isMerchantWebRequest(r) || authorizeEventSubscription(ctx, db, r, userID))
			})
		}))
		mux.HandleFunc("GET /api/v1/notifications", requireAuth(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			bizID := r.URL.Query().Get("business_id")
			requestedUserID := r.URL.Query().Get("user_id")
			if !authorizeNotificationScope(r.Context(), db, userID, bizID, requestedUserID) {
				writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to these notifications.")
				return
			}
			if bizID == "" && requestedUserID == "" {
				requestedUserID = userID
			}
			items, err := notifHub.ListNotifications(r.Context(), bizID, requestedUserID, 30)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list notifications: "+err.Error())
				return
			}
			writeJSON(w, http.StatusOK, envelope{
				"data": items,
				"meta": map[string]interface{}{"count": len(items)},
			})
		}))
		mux.HandleFunc("POST /api/v1/notifications/{id}/read", requireAuth(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			id := r.PathValue("id")
			if id == "" {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Notification ID required")
				return
			}
			result, err := db.ExecContext(r.Context(), `
				UPDATE notifications n SET is_read = true
				WHERE n.id = $1 AND ((NOT $3 AND n.user_id = $2) OR EXISTS (
					SELECT 1 FROM business_members bm WHERE bm.business_id = n.business_id AND bm.user_id = $2 AND bm.status = 'active'
					UNION SELECT 1 FROM businesses b WHERE b.id = n.business_id AND b.owner_user_id = $2 AND b.status != 'deleted'
				))
			`, id, userID, isMerchantWebRequest(r))
			if err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to mark as read")
				return
			}
			if count, _ := result.RowsAffected(); count == 0 {
				writeError(w, http.StatusNotFound, "NOT_FOUND", "Notification not found")
				return
			}
			writeJSON(w, http.StatusOK, envelope{"data": map[string]string{"id": id, "status": "read"}})
		}))
		mux.HandleFunc("POST /api/v1/notifications/broadcast-test", requireAdmin(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			var body struct {
				BusinessID string                 `json:"business_id"`
				RequestID  string                 `json:"request_id"`
				Title      string                 `json:"title"`
				Body       string                 `json:"body"`
				Type       string                 `json:"type"`
				Payload    map[string]interface{} `json:"payload"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Type == "" {
				body.Type = "service_request.created"
			}
			if body.Title == "" {
				body.Title = "Test Service Booking"
			}
			if body.Body == "" {
				body.Body = "Test notification broadcast"
			}
			notifHub.Publish(r.Context(), notifications.Event{
				Type:       body.Type,
				BusinessID: body.BusinessID,
				RequestID:  body.RequestID,
				Title:      body.Title,
				Body:       body.Body,
				Payload:    body.Payload,
			})
			writeJSON(w, http.StatusOK, envelope{"data": map[string]string{"status": "published"}})
		}))
	}

	// Media Object Storage (Option 4: MinIO Direct Upload)
	if mediaSvc != nil {
		mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/product-image", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			if _, ok := authorizeMerchantBusiness(w, r, db, userID, r.PathValue("id"), "manage"); ok {
				mediaSvc.UploadMerchantProductImage(w, r, userID)
			}
		}))
		mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/storefront", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			if _, ok := authorizeMerchantBusiness(w, r, db, userID, r.PathValue("id"), "owner"); ok {
				mediaSvc.UploadBusinessStorefront(w, r, userID)
			}
		}))
		mux.HandleFunc("GET /api/v1/business-storefront-images/{id}/{filename}", mediaSvc.PublicBusinessStorefront)
		mux.HandleFunc("POST /api/v1/admin/app-ui/home/banner-images", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			mediaSvc.UploadHomeBanner(w, r, userID)
		}))
		mux.HandleFunc("GET /api/v1/home-banner-images/{filename}", mediaSvc.HomeBanner)
		mux.HandleFunc("POST /api/v1/admin/businesses/{id}/product-image", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			mediaSvc.UploadMerchantProductImage(w, r, userID)
		}))
		mux.HandleFunc("GET /api/v1/merchant-product-images/{id}/{filename}", mediaSvc.MerchantProductImage)
		mux.HandleFunc("POST /api/v1/media/upload", requireAuth(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			mediaSvc.Upload(w, r, userID)
		}))
		mux.HandleFunc("GET /api/v1/media", requireAuth(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			mediaSvc.ListMedia(w, r, userID)
		}))
		mux.HandleFunc("GET /api/v1/healthcare/doctor-photos/{id}/{filename}", mediaSvc.PublicDoctorPhoto)
		mux.HandleFunc("POST /api/v1/admin/healthcare/doctors/{id}/photo", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			mediaSvc.UploadAdminDoctorPhoto(w, r, userID)
		}))
		mux.HandleFunc("DELETE /api/v1/admin/healthcare/doctors/{id}/photo", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			mediaSvc.DeleteAdminDoctorPhoto(w, r, userID)
		}))
		mux.HandleFunc("POST /api/v1/doctor/me/photo", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			mediaSvc.UploadMyDoctorPhoto(w, r, userID)
		}))
		mux.HandleFunc("DELETE /api/v1/doctor/me/photo", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			mediaSvc.DeleteMyDoctorPhoto(w, r, userID)
		}))
		mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/doctors/{doctorId}/photo", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			if _, ok := authorizeMerchantBusiness(w, r, db, userID, r.PathValue("id"), "manage"); ok {
				mediaSvc.UploadMerchantDoctorPhoto(w, r, userID)
			}
		}))
		mux.HandleFunc("DELETE /api/v1/merchant/businesses/{id}/doctors/{doctorId}/photo", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			if _, ok := authorizeMerchantBusiness(w, r, db, userID, r.PathValue("id"), "manage"); ok {
				mediaSvc.DeleteMerchantDoctorPhoto(w, r, userID)
			}
		}))
	}

	mux.HandleFunc("POST /api/v1/auth/otp/request", authSvc.RequestOTP)
	mux.HandleFunc("POST /api/v1/auth/otp/verify", authSvc.VerifyOTP)
	mux.HandleFunc("POST /api/v1/auth/admin-password-login", authSvc.AdminPasswordLogin)
	mux.HandleFunc("GET /api/v1/auth/admin-mpin", authSvc.AdminMPINStatus)
	mux.HandleFunc("POST /api/v1/auth/admin-mpin/enroll", authSvc.EnrollAdminMPIN)
	mux.HandleFunc("POST /api/v1/auth/admin-mpin/remove", authSvc.RemoveAdminMPIN)
	mux.HandleFunc("POST /api/v1/auth/admin-mpin/verify", authSvc.VerifyAdminMPIN)
	mux.HandleFunc("POST /api/v1/auth/refresh", authSvc.Refresh)
	mux.HandleFunc("POST /api/v1/auth/merchant-web/login", authSvc.MerchantWebLogin)
	merchantWebAdmin := requireAdmin(authSvc, func(a *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, actor string) {
		a.AdminMerchantWebCredentials(w, r, actor)
	})
	mux.HandleFunc("GET /api/v1/admin/businesses/{id}/web-access", merchantWebAdmin)
	mux.HandleFunc("POST /api/v1/admin/businesses/{id}/web-access/{userId}", merchantWebAdmin)
	mux.HandleFunc("DELETE /api/v1/admin/businesses/{id}/web-access/{userId}", merchantWebAdmin)
	mux.HandleFunc("POST /api/v1/auth/logout", authSvc.Logout)

	mux.HandleFunc("GET /api/v1/me", requireAuth(authSvc, authMe))
	mux.HandleFunc("PATCH /api/v1/me", requireAuth(authSvc, authUpdateMe))
	mux.HandleFunc("GET /api/v1/customer/preferences", requireAuth(authSvc, getCustomerPreferences))
	mux.HandleFunc("PATCH /api/v1/customer/preferences", requireAuth(authSvc, patchCustomerPreferences))
	mux.HandleFunc("POST /api/v1/experience/events", requireAuth(authSvc, postEngagementEvent))
	// Phase 8C.7 typed saved items, follows, recently-viewed management.
	mux.HandleFunc("GET /api/v1/customer/saved", requireAuth(authSvc, handleListSavedItems))
	mux.HandleFunc("POST /api/v1/customer/saved", requireAuth(authSvc, handleSaveItem))
	mux.HandleFunc("DELETE /api/v1/customer/saved/{entityType}/{entityId}", requireAuth(authSvc, handleDeleteSavedItem))
	mux.HandleFunc("GET /api/v1/customer/follows", requireAuth(authSvc, handleListFollows))
	mux.HandleFunc("POST /api/v1/customer/follows/{businessId}", requireAuth(authSvc, handleToggleFollow))
	mux.HandleFunc("GET /api/v1/experience/recently-viewed", requireAuth(authSvc, handleListRecentlyViewed))
	mux.HandleFunc("DELETE /api/v1/experience/recently-viewed", requireAuth(authSvc, handleClearRecentlyViewed))
	mux.HandleFunc("DELETE /api/v1/experience/recently-viewed/{entityType}/{entityId}", requireAuth(authSvc, handleDeleteRecentlyViewed))
	// Phase 8C.8 customer convenience: buy/book again + unified activity.
	mux.HandleFunc("GET /api/v1/customer/buy-again", requireAuth(authSvc, handleBuyAgain))
	mux.HandleFunc("GET /api/v1/customer/book-again", requireAuth(authSvc, handleBookAgain))
	mux.HandleFunc("GET /api/v1/customer/activity", requireAuth(authSvc, handleCustomerActivity))
	// Phase 8C.10 price alerts.
	mux.HandleFunc("GET /api/v1/customer/price-alerts", requireAuth(authSvc, handleListPriceAlerts))
	mux.HandleFunc("POST /api/v1/customer/price-alerts", requireAuth(authSvc, handleCreatePriceAlert))
	mux.HandleFunc("DELETE /api/v1/customer/price-alerts/{productId}", requireAuth(authSvc, handleDeletePriceAlert))
	mux.HandleFunc("GET /api/v1/experience/home", func(w http.ResponseWriter, r *http.Request) {
		handleExperienceHome(authSvc, authSvc.DB(), w, r)
	})
	mux.HandleFunc("GET /api/v1/experience/recommendations", func(w http.ResponseWriter, r *http.Request) {
		handleRecommendations(authSvc, authSvc.DB(), w, r)
	})
	mux.HandleFunc("GET /api/v1/experience/explore", func(w http.ResponseWriter, r *http.Request) {
		handleExperienceExplore(authSvc.DB(), w, r)
	})
	mux.HandleFunc("GET /api/v1/admin/experience/recommendation-settings", requireAdmin(authSvc, adminGetRecommendationSettings))
	mux.HandleFunc("PATCH /api/v1/admin/experience/recommendation-settings", requireAdmin(authSvc, adminPatchRecommendationSettings))
	mux.HandleFunc("GET /api/v1/admin/experience/sponsored", requireAdmin(authSvc, adminListSponsored))
	mux.HandleFunc("POST /api/v1/admin/experience/sponsored", requireAdmin(authSvc, adminCreateSponsored))
	mux.HandleFunc("PATCH /api/v1/admin/experience/sponsored/{id}", requireAdmin(authSvc, adminPatchSponsored))
	// Phase 8C.9 experience overview/analytics + featured collections.
	mux.HandleFunc("GET /api/v1/admin/experience/overview", requireAdmin(authSvc, adminExperienceOverview))
	mux.HandleFunc("GET /api/v1/admin/experience/analytics", requireAdmin(authSvc, adminExperienceAnalytics))
	mux.HandleFunc("GET /api/v1/admin/experience/collections", requireAdmin(authSvc, adminListCollections))
	mux.HandleFunc("POST /api/v1/admin/experience/collections", requireAdmin(authSvc, adminCreateCollection))
	mux.HandleFunc("PATCH /api/v1/admin/experience/collections/{id}", requireAdmin(authSvc, adminPatchCollection))
	mux.HandleFunc("DELETE /api/v1/admin/experience/collections/{id}", requireAdmin(authSvc, adminDeleteCollection))
	mux.HandleFunc("GET /api/v1/search", func(w http.ResponseWriter, r *http.Request) {
		handleUniversalSearch(authSvc, authSvc.DB(), w, r)
	})
	mux.HandleFunc("GET /api/v1/search/suggestions", func(w http.ResponseWriter, r *http.Request) {
		handleSearchSuggestions(authSvc, authSvc.DB(), w, r)
	})
	mux.HandleFunc("GET /api/v1/admin/search/aliases", requireAdmin(authSvc, adminListSearchAliases))
	mux.HandleFunc("POST /api/v1/admin/search/aliases", requireAdmin(authSvc, adminCreateSearchAlias))
	mux.HandleFunc("PATCH /api/v1/admin/search/aliases/{id}", requireAdmin(authSvc, adminUpdateSearchAlias))

	mux.HandleFunc("GET /api/v1/categories", discSvc.ListCategories)
	mux.HandleFunc("GET /api/v1/services/categories", func(w http.ResponseWriter, r *http.Request) {
		listServiceCategories(authSvc.DB(), w, r)
	})
	mux.HandleFunc("GET /api/v1/admin/services/categories", requireAdmin(authSvc, adminListServiceCategories))
	mux.HandleFunc("POST /api/v1/admin/services/categories", requireAdmin(authSvc, adminCreateServiceCategory))
	mux.HandleFunc("PATCH /api/v1/admin/services/categories/{id}", requireAdmin(authSvc, adminUpdateServiceCategory))
	mux.HandleFunc("GET /api/v1/admin/local-services/overview", requireAdmin(authSvc, adminLocalServicesOverview))
	mux.HandleFunc("GET /api/v1/admin/local-services/requests", requireAdmin(authSvc, adminLocalServicesRequests))
	mux.HandleFunc("GET /api/v1/admin/local-services/quotations", requireAdmin(authSvc, adminLocalServicesQuotations))
	mux.HandleFunc("GET /api/v1/admin/local-services/reviews", requireAdmin(authSvc, adminLocalServicesReviews))
	mux.HandleFunc("GET /api/v1/admin/local-services/professionals", requireAdmin(authSvc, adminLocalServicesProfessionals))
	mux.HandleFunc("GET /api/v1/locations", discSvc.Locations)
	mux.HandleFunc("GET /api/v1/businesses", discSvc.SearchBusinesses)
	mux.HandleFunc("GET /api/v1/discovery/search", discSvc.SearchLocalListings)
	mux.HandleFunc("GET /api/v1/admin/businesses/{id}/listing-visibility", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		discSvc.AdminLocalListingVisibility(w, r)
	}))
	mux.HandleFunc("GET /api/v1/grocery/products", discSvc.LocalGroceryProducts)
	mux.HandleFunc("GET /api/v1/food/products", discSvc.LocalFoodProducts)
	mux.HandleFunc("GET /api/v1/retail/products", discSvc.LocalRetailProducts)
	mux.HandleFunc("GET /api/v1/businesses/{id}", discSvc.GetBusiness)
	mux.HandleFunc("GET /api/v1/businesses/{id}/products", discSvc.ListProducts)
	mux.HandleFunc("POST /api/v1/businesses/{id}/cart/validate", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.ValidateCart(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/businesses/{id}/orders/quote", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.CreateCheckoutQuote(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/platform/orders/quote", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		platformCommerceSvc.Quote(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/platform/orders", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		platformCommerceSvc.Submit(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/orders/{id}/payment-intents", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		paymentSvc.CreateIntent(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/orders/{id}/cod-status", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		codSvc.CustomerStatus(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/orders/{id}/payment-intent", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		paymentSvc.GetIntent(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/orders/{id}/payment-sessions", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		paymentSvc.CreateSandboxSession(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/orders/{id}/payment", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		paymentSvc.GetPaymentState(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/orders/{id}/refunds", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		paymentSvc.ListRefunds(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/orders/{id}/refunds", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		paymentSvc.RequestRefund(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/payments/webhooks/{provider}", paymentSvc.ReceiveSandboxWebhook)
	mux.HandleFunc("GET /api/v1/admin/payments/reconciliation-queue", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		paymentSvc.AdminReconciliationQueue(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/admin/payments/orders/{reference}", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		paymentSvc.AdminTrackOrder(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/admin/payments/attempts/{id}/reconcile", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		paymentSvc.ReconcileSandboxPayment(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/admin/payments/refunds/{id}/review", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		paymentSvc.ReviewRefund(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/admin/payments/refunds", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		paymentSvc.ListAdminRefunds(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/admin/payments/refunds/{id}/reconcile", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		paymentSvc.ReconcileSandboxRefund(w, r, userID)
	}))
	if env := config.Load().Env; env == "qa" || env == "test" {
		mux.HandleFunc("POST /api/v1/orders/{id}/sandbox-payment-outcomes", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			paymentSvc.SimulatePaymentOutcome(w, r, userID)
		}))
		mux.HandleFunc("POST /api/v1/orders/{id}/refunds/{refundId}/sandbox-outcomes", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
			paymentSvc.SimulateRefundOutcome(w, r, userID)
		}))
	}
	// Merchant payables and settlement simulation are fail-closed in the service and
	// require explicit finance permissions in addition to authentication.
	mux.HandleFunc("GET /api/v1/admin/finance/access-grants", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		financeAccessSvc.List(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/capabilities", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		financeAccessSvc.Capabilities(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/access-grant-requests", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		financeAccessSvc.Create(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/access-grant-requests/{requestId}/decision", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		financeAccessSvc.Decide(w, r, uid, r.PathValue("requestId"))
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/commission-policies", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.ListPolicies(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/commission-policies", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.CreatePolicy(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/commission-policies/{policyId}/decision", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.DecidePolicy(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/orders/{orderId}/accrue-payable", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.Accrue(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/payables", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.ListPayables(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/eligible-orders", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.ListEligibleOrders(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/qa-funding-pools", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.CreateQAFundingPool(w, r, uid, config.Load().Env)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/settlements", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.ListSettlements(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/settlements", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.CreateSettlement(w, r, uid)
	}))
	for _, action := range []string{"review", "approve", "simulate", "reconcile", "cancel", "request-funding-release", "approve-funding-release"} {
		transition := action
		mux.HandleFunc("POST /api/v1/admin/finance/settlements/{batchId}/"+transition, requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			merchantFinanceSvc.TransitionSettlement(w, r, uid, transition)
		}))
	}
	mux.HandleFunc("POST /api/v1/admin/finance/reconcile", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.Reconcile(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/reconciliation-exceptions", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.ListReconciliationExceptions(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/payable-adjustments", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.RequestAdjustment(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/payable-adjustments", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.ListAdjustments(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/payable-adjustments/{adjustmentId}/review", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.ReviewAdjustment(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{businessId}/finance/overview", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.MerchantOverview(w, r, uid, r.PathValue("businessId"))
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{businessId}/finance/payables", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.MerchantPayables(w, r, uid, r.PathValue("businessId"))
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{businessId}/finance/settlements", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		merchantFinanceSvc.MerchantSettlements(w, r, uid, r.PathValue("businessId"))
	}))

	// Stage 1: Business Compliance Center & GST Tax Master
	mux.HandleFunc("GET /api/v1/admin/compliance/platform-legal-profiles", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.ListPlatformLegalProfiles(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/compliance/platform-legal-profiles", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.CreatePlatformLegalProfile(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/compliance/platform-legal-profiles/{id}/decision", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.DecidePlatformLegalProfile(w, r, uid, r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/v1/admin/compliance/platform-registrations", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.ListPlatformRegistrations(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/compliance/platform-registrations", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.CreatePlatformRegistration(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/compliance/platform-registrations/{id}/decision", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.DecidePlatformRegistration(w, r, uid, r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/v1/admin/compliance/merchant-tax-profiles", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.ListMerchantTaxProfiles(w, r, uid, r.URL.Query().Get("business_id"))
	}))
	mux.HandleFunc("POST /api/v1/admin/compliance/merchant-tax-profiles", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.CreateMerchantTaxProfile(w, r, uid, "", true)
	}))
	mux.HandleFunc("POST /api/v1/admin/compliance/merchant-tax-profiles/{id}/decision", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.DecideMerchantTaxProfile(w, r, uid, r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/v1/admin/compliance/licences", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.ListLicences(w, r, uid, r.URL.Query().Get("business_id"))
	}))
	mux.HandleFunc("POST /api/v1/admin/compliance/licences", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.CreateLicence(w, r, uid, "", true)
	}))
	mux.HandleFunc("POST /api/v1/admin/compliance/licences/{id}/decision", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.DecideLicence(w, r, uid, r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/v1/admin/compliance/audit-events", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.ListComplianceAuditEvents(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/tax-master/hsn-sac", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.ListHSNSAC(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/tax-master/hsn-sac", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.CreateHSNSAC(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/tax-master/hsn-sac/{id}/decision", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.DecideHSNSAC(w, r, uid, r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/tax-master/rules", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.ListTaxRules(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/tax-master/rules", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.CreateTaxRule(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/tax-master/rules/{id}/decision", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.DecideTaxRule(w, r, uid, r.PathValue("id"))
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/tax-master/simulate", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		complianceSvc.SimulateTax(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{businessId}/compliance/tax-profiles", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		if businessID, ok := authorizeMerchantBusiness(w, r, db, uid, r.PathValue("businessId"), "manage"); ok {
			complianceSvc.ListMerchantTaxProfiles(w, r, uid, businessID)
		}
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{businessId}/compliance/tax-profiles", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		if businessID, ok := authorizeMerchantBusiness(w, r, db, uid, r.PathValue("businessId"), "owner"); ok {
			complianceSvc.CreateMerchantTaxProfile(w, r, uid, businessID, false)
		}
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{businessId}/compliance/licences", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		if businessID, ok := authorizeMerchantBusiness(w, r, db, uid, r.PathValue("businessId"), "manage"); ok {
			complianceSvc.ListLicences(w, r, uid, businessID)
		}
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{businessId}/compliance/licences", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		if businessID, ok := authorizeMerchantBusiness(w, r, db, uid, r.PathValue("businessId"), "owner"); ok {
			complianceSvc.CreateLicence(w, r, uid, businessID, false)
		}
	}))

	// Stage 2: Billing & Invoice Engine
	mux.HandleFunc("GET /api/v1/admin/finance/billing/documents", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		billingSvc.AdminListDocuments(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/billing/series", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		billingSvc.AdminListSeries(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/billing/orders/{orderId}/issue", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		billingSvc.AdminIssueOrderDocuments(w, r, uid, r.PathValue("orderId"))
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/billing/documents/{id}/pdf", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		billingSvc.DownloadDocumentPDF(w, r, uid, r.PathValue("id"), "admin", "")
	}))
	mux.HandleFunc("GET /api/v1/admin/orders", requireAdmin(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		orderQ := strings.TrimSpace(r.URL.Query().Get("order_id"))
		custQ := strings.TrimSpace(r.URL.Query().Get("customer_name"))
		dateQ := strings.TrimSpace(r.URL.Query().Get("date"))
		type adminOrderRow struct {
			ID            string  `db:"id" json:"id"`
			ReferenceCode string  `db:"reference_code" json:"reference_code"`
			CreatedAt     string  `db:"created_at" json:"created_at"`
			Status        string  `db:"status" json:"status"`
			PaymentMethod string  `db:"payment_method" json:"payment_method"`
			PaymentStatus string  `db:"payment_status" json:"payment_status"`
			ItemTotal     float64 `db:"item_total" json:"item_total"`
			DeliveryFee   float64 `db:"delivery_fee" json:"delivery_fee"`
			TaxAmount     float64 `db:"tax_amount" json:"tax_amount"`
			GrandTotal    float64 `db:"grand_total" json:"grand_total"`
			Currency      string  `db:"currency" json:"currency"`
			CustomerName  string  `db:"customer_name" json:"customer_name"`
			CustomerPhone string  `db:"customer_phone" json:"customer_phone"`
			DeliveryAddr  string  `db:"delivery_address" json:"delivery_address"`
			MerchantName  string  `db:"merchant_name" json:"merchant_name"`
			RiderName     string  `db:"rider_name" json:"rider_name"`
			DeliveryState string  `db:"delivery_state" json:"delivery_state"`
			ItemsSummary  string  `db:"items_summary" json:"items_summary"`
			InvoiceID     string  `db:"invoice_id" json:"invoice_id"`
			InvoiceNumber string  `db:"invoice_number" json:"invoice_number"`
		}
		var rows []adminOrderRow
		err := db.SelectContext(r.Context(), &rows, `
			SELECT o.id::text, COALESCE(o.reference_code,'') AS reference_code, o.created_at::text AS created_at, o.status,
				COALESCE(o.payment_method,'') AS payment_method, COALESCE(o.payment_status,'') AS payment_status,
				o.item_total, o.delivery_fee, o.tax_amount, o.grand_total, COALESCE(o.currency,'INR') AS currency,
				COALESCE(NULLIF(o.delivery_address_snapshot->>'recipient_name',''), NULLIF(u.display_name,''), '') AS customer_name,
				COALESCE(NULLIF(o.delivery_address_snapshot->>'contact_phone',''), NULLIF(u.phone_e164,''), '') AS customer_phone,
				COALESCE(NULLIF(concat_ws(', ',o.delivery_address_snapshot->>'address_line1',o.delivery_address_snapshot->>'locality',o.delivery_address_snapshot->>'city',o.delivery_address_snapshot->>'state',o.delivery_address_snapshot->>'postal_code'),''), COALESCE(o.delivery_address,''), '') AS delivery_address,
				b.name AS merchant_name,
				COALESCE((SELECT COALESCE(NULLIF(ru.display_name,''), rp.rider_code, '') FROM delivery_jobs dj JOIN delivery_assignments da ON da.job_id=dj.id JOIN rider_profiles rp ON rp.user_id=da.rider_user_id JOIN users ru ON ru.id=da.rider_user_id WHERE dj.order_id=o.id ORDER BY da.assigned_at DESC LIMIT 1), '') AS rider_name,
				COALESCE((SELECT dj.execution_state FROM delivery_jobs dj WHERE dj.order_id=o.id LIMIT 1), '') AS delivery_state,
				COALESCE((SELECT string_agg(p.lbl, ', ') FROM (
					SELECT product_name || ' x ' || quantity AS lbl FROM customer_order_items WHERE order_id=o.id
					UNION ALL
					SELECT product_name || ' x ' || quantity AS lbl FROM platform_customer_order_items WHERE order_id=o.id
				) p), '') AS items_summary,
				COALESCE((SELECT bd.id::text FROM billing_documents bd WHERE bd.order_id=o.id ORDER BY bd.issued_at DESC LIMIT 1), '') AS invoice_id,
				COALESCE((SELECT bd.document_number FROM billing_documents bd WHERE bd.order_id=o.id ORDER BY bd.issued_at DESC LIMIT 1), '') AS invoice_number
			FROM customer_orders o
			JOIN businesses b ON b.id=o.business_id
			LEFT JOIN users u ON u.id=o.customer_user_id
			WHERE ($1 = '' OR o.reference_code ILIKE '%'||$1||'%' OR o.id::text ILIKE '%'||$1||'%')
			  AND ($2 = '' OR COALESCE(o.delivery_address_snapshot->>'recipient_name', u.display_name, '') ILIKE '%'||$2||'%')
			  AND ($3 = '' OR (o.created_at AT TIME ZONE 'Asia/Kolkata')::date::text = $3)
			ORDER BY o.created_at DESC LIMIT 100`, orderQ, custQ, dateQ)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load admin orders.")
			return
		}
		if rows == nil {
			rows = []adminOrderRow{}
		}
		writeJSON(w, http.StatusOK, envelope{"data": rows})
	}))
	// List merchant products with their latest approved product-level GST/HSN rule for Admin Tax Master.
	mux.HandleFunc("GET /api/v1/admin/products", requireAdmin(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		type adminProductRow struct {
			ID             string  `db:"id" json:"id"`
			BusinessID     string  `db:"business_id" json:"business_id"`
			MerchantName   string  `db:"merchant_name" json:"merchant_name"`
			CategorySlug   string  `db:"category_slug" json:"category_slug"`
			Name           string  `db:"name" json:"name"`
			Price          float64 `db:"price" json:"price"`
			GSTRateBps     int     `db:"gst_rate_bps" json:"gst_rate_bps"`
			HSNSACCode     string  `db:"hsn_sac_code" json:"hsn_sac_code"`
			IsTaxInclusive bool    `db:"is_tax_inclusive" json:"is_tax_inclusive"`
		}
		var rows []adminProductRow
		err := db.SelectContext(r.Context(), &rows, `
			SELECT p.id::text, p.business_id::text, b.name AS merchant_name, b.category_slug, p.name,
				COALESCE(p.price, 0) AS price,
				COALESCE(tr.gst_rate_bps, p.gst_rate_bps, 0) AS gst_rate_bps,
				COALESCE(tr.hsn_sac_code, '') AS hsn_sac_code,
				COALESCE(tr.is_tax_inclusive, true) AS is_tax_inclusive
			FROM products p
			JOIN businesses b ON b.id = p.business_id
			LEFT JOIN LATERAL (
				SELECT gst_rate_bps, hsn_sac_code, is_tax_inclusive
				FROM tax_rules
				WHERE scope_type='product' AND product_id=p.id AND status='approved'
				ORDER BY effective_from DESC LIMIT 1
			) tr ON true
			WHERE ($1 = '' OR p.name ILIKE '%'||$1||'%' OR b.name ILIKE '%'||$1||'%' OR COALESCE(tr.hsn_sac_code,'') ILIKE '%'||$1||'%')
			ORDER BY b.name, p.name LIMIT 100`, q)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load products.")
			return
		}
		if rows == nil {
			rows = []adminProductRow{}
		}
		writeJSON(w, http.StatusOK, envelope{"data": rows})
	}))
	mux.HandleFunc("POST /api/v1/admin/products/{productId}/tax", requireAdmin(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		pid := r.PathValue("productId")
		var in struct {
			HSNSACCode     string `json:"hsn_sac_code"`
			GSTRateBps     int    `json:"gst_rate_bps"`
			IsTaxInclusive bool   `json:"is_tax_inclusive"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.HSNSACCode) == "" || in.GSTRateBps < 0 || in.GSTRateBps > 4000 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Valid hsn_sac_code and gst_rate_bps (0-4000) are required.")
			return
		}
		if _, err := db.ExecContext(r.Context(), `UPDATE products SET gst_rate_bps=$2 WHERE id=$1::uuid`, pid, in.GSTRateBps); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update product GST rate.")
			return
		}
		// Sync existing approved product tax_rules so Tax Master and Admin Catalog reflect updated HSN/GST immediately.
		hsn := strings.TrimSpace(in.HSNSACCode)
		_, _ = db.ExecContext(r.Context(), `
			UPDATE tax_rules SET hsn_sac_code=$2, gst_rate_bps=$3, is_tax_inclusive=$4, updated_at=now()
			WHERE scope_type='product' AND product_id=$1::uuid AND status='approved'`, pid, hsn, in.GSTRateBps, in.IsTaxInclusive)
		writeJSON(w, http.StatusOK, envelope{"data": map[string]any{"product_id": pid, "hsn_sac_code": hsn, "gst_rate_bps": in.GSTRateBps, "is_tax_inclusive": in.IsTaxInclusive}})
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{businessId}/billing/documents", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		if businessID, ok := authorizeMerchantBusiness(w, r, db, uid, r.PathValue("businessId"), "manage"); ok {
			billingSvc.MerchantListDocuments(w, r, businessID)
		}
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{businessId}/billing/documents/{id}/pdf", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		if businessID, ok := authorizeMerchantBusiness(w, r, db, uid, r.PathValue("businessId"), "manage"); ok {
			billingSvc.DownloadDocumentPDF(w, r, uid, r.PathValue("id"), "merchant", businessID)
		}
	}))
	mux.HandleFunc("GET /api/v1/orders/{id}/documents", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		billingSvc.CustomerListOrderDocuments(w, r, uid, r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/v1/billing/documents/{id}/pdf", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		billingSvc.DownloadDocumentPDF(w, r, uid, r.PathValue("id"), "customer", uid)
	}))

	// Stage 3: Commercial Policies, Subscriptions, GST TCS, Income-tax TDS & CA Reports
	mux.HandleFunc("GET /api/v1/admin/finance/system-health", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.GetSystemHealth(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/commercial-policies", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.ListCommercialPolicies(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/commercial-policies", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.CreateCommercialPolicy(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/commercial-policies/{id}/decision", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.DecideCommercialPolicy(w, r, uid, r.PathValue("id"))
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/subscriptions/assess", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.AssessMerchantSubscription(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/gst-tcs", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.ListTCSRulesAndEntries(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/gst-tcs/rules", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.CreateTCSRule(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/gst-tcs/rules/{id}/decision", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.DecideTCSRule(w, r, uid, r.PathValue("id"))
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/withholdings/challan-match", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.ReconcileChallan(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/income-tax-tds", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.ListTDSRulesAndEntries(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/income-tax-tds/rules", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.CreateTDSRule(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/income-tax-tds/rules/{id}/decision", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.DecideTDSRule(w, r, uid, r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/ca-reports/summary", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.GetCAReportSummary(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/ca-reports/export.csv", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.ExportCAReportCSV(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/ca-reports/rows", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.GetCAReportRows(w, r, uid)
	}))
	for _, format := range []string{"rows", "csv", "xlsx"} {
		mux.HandleFunc("GET /api/v1/merchant/businesses/{businessId}/finance/reports/"+format, requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
			stage3Svc.MerchantCAReport(w, r, uid, r.PathValue("businessId"), format)
		}))
	}
	mux.HandleFunc("GET /api/v1/admin/finance/ca-reports/export.xlsx", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		stage3Svc.ExportCAReportXLSX(w, r, uid)
	}))

	// Bank Beneficiaries
	mux.HandleFunc("POST /api/v1/merchant/businesses/{businessId}/bank-beneficiary", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		if isMerchantWebRequest(r) {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Bank account updates are unavailable in Merchant Web.")
			return
		}
		if businessID, ok := authorizeMerchantBusiness(w, r, db, uid, r.PathValue("businessId"), "owner"); ok {
			payoutSvc.RegisterMerchantBeneficiary(w, r, uid, businessID)
		}
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{businessId}/bank-beneficiary", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		if businessID, ok := authorizeMerchantBusiness(w, r, db, uid, r.PathValue("businessId"), "manage"); ok {
			w.Header().Set("Cache-Control", "no-store")
			payoutSvc.GetMerchantBeneficiary(w, r, businessID)
		}
	}))
	mux.HandleFunc("POST /api/v1/rider/bank-beneficiary", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		payoutSvc.RegisterRiderBeneficiary(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/rider/bank-beneficiary", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		payoutSvc.GetRiderBeneficiary(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/beneficiaries", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		w.Header().Set("Cache-Control", "no-store")
		payoutSvc.ListBeneficiaries(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/beneficiaries/{id}/verify", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		payoutSvc.VerifyBeneficiary(w, r, uid, r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/beneficiaries/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		w.Header().Set("Cache-Control", "no-store")
		payoutSvc.GetBeneficiary(w, r, uid, r.PathValue("id"))
	}))

	// Payout Transfers & Settlement Execution
	mux.HandleFunc("POST /api/v1/admin/finance/settlements/{batchId}/payout-transfer", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transferID, err := payoutSvc.CreatePayoutTransfer(r.Context(), "merchant_settlement", r.PathValue("batchId"), uid)
		if err != nil {
			if errors.Is(err, financialledger.ErrUnauthorized) {
				writeError(w, 403, "FORBIDDEN", err.Error())
				return
			}
			writeError(w, 400, "TRANSFER_CREATION_FAILED", err.Error())
			return
		}
		writeJSON(w, 201, map[string]string{"transfer_id": transferID, "status": "ready"})
	}))
	mux.HandleFunc("GET /api/v1/admin/finance/rider-treasury", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		payoutSvc.ListTreasury(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/rider-treasury/{action}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		payoutSvc.TreasuryAction(w, r, uid, r.PathValue("action"))
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/riders/{riderId}/reprice-unpriced", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		earningsSvc.RepriceUnpriced(w, r, uid, r.PathValue("riderId"))
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/riders/{riderId}/settlement-batches", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		var req payouts.CreateRiderSettlementRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		batch, err := payoutSvc.CreateRiderSettlementBatch(r.Context(), r.PathValue("riderId"), req.PeriodStart, req.PeriodEnd, uid)
		if err != nil {
			if errors.Is(err, financialledger.ErrUnauthorized) {
				writeError(w, 403, "FORBIDDEN", err.Error())
				return
			}
			writeError(w, 400, "BATCH_CREATION_FAILED", err.Error())
			return
		}
		writeJSON(w, 201, batch)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/rider-settlements/{batchId}/approve", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		var in struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if err := payoutSvc.ApproveRiderSettlementBatch(r.Context(), r.PathValue("batchId"), uid, in.Reason); err != nil {
			if errors.Is(err, payouts.ErrInsufficientTreasuryFunding) {
				writeError(w, http.StatusConflict, "INSUFFICIENT_TREASURY_FUNDING", "Verified synthetic treasury funds are insufficient.")
				return
			}
			if errors.Is(err, financialledger.ErrUnauthorized) {
				writeError(w, 403, "FORBIDDEN", err.Error())
				return
			}
			writeError(w, 400, "APPROVAL_FAILED", err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"status": "approved"})
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/rider-settlements/{batchId}/payout-transfer", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		transferID, err := payoutSvc.CreatePayoutTransfer(r.Context(), "rider_earnings", r.PathValue("batchId"), uid)
		if err != nil {
			if errors.Is(err, financialledger.ErrUnauthorized) {
				writeError(w, 403, "FORBIDDEN", err.Error())
				return
			}
			writeError(w, 400, "TRANSFER_CREATION_FAILED", err.Error())
			return
		}
		writeJSON(w, 201, map[string]string{"transfer_id": transferID, "status": "ready"})
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/payout-transfers/{transferId}/approve", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		var in struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if err := payoutSvc.ApprovePayoutTransfer(r.Context(), r.PathValue("transferId"), uid, in.Reason); err != nil {
			if errors.Is(err, financialledger.ErrUnauthorized) {
				writeError(w, 403, "FORBIDDEN", err.Error())
				return
			}
			writeError(w, 400, "APPROVAL_FAILED", err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"status": "approved"})
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/payout-transfers/{transferId}/execute", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		res, err := payoutSvc.ExecutePayoutTransfer(r.Context(), r.PathValue("transferId"), uid)
		if err != nil {
			if errors.Is(err, financialledger.ErrUnauthorized) {
				writeError(w, 403, "FORBIDDEN", err.Error())
				return
			}
			if errors.Is(err, payouts.ErrProviderTimeout) {
				writeError(w, 504, "PROVIDER_TIMEOUT", err.Error())
				return
			}
			writeError(w, 400, "EXECUTION_FAILED", err.Error())
			return
		}
		writeJSON(w, 200, res)
	}))
	mux.HandleFunc("POST /api/v1/admin/finance/payout-transfers/{transferId}/reconcile", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		res, err := payoutSvc.ReconcileTransfer(r.Context(), r.PathValue("transferId"), uid)
		if err != nil {
			if errors.Is(err, financialledger.ErrUnauthorized) {
				writeError(w, 403, "FORBIDDEN", err.Error())
				return
			}
			writeError(w, 400, "RECONCILIATION_FAILED", err.Error())
			return
		}
		writeJSON(w, 200, res)
	}))
	mux.HandleFunc("POST /api/v1/payouts/webhooks/{provider}", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 64*1024))
		if err := payoutSvc.ProcessWebhook(r.Context(), r.Header, body); err != nil {
			writeError(w, 400, "WEBHOOK_FAILED", err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"status": "processed"})
	})
	mux.HandleFunc("GET /api/v1/customer/addresses", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.ListCustomerAddresses(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/customer/addresses", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.CreateCustomerAddress(w, r, userID)
	}))
	mux.HandleFunc("PUT /api/v1/customer/addresses/{id}", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.UpdateCustomerAddress(w, r, userID)
	}))
	mux.HandleFunc("DELETE /api/v1/customer/addresses/{id}", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.DeleteCustomerAddress(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/businesses/{id}/services", discSvc.ListServices)
	mux.HandleFunc("GET /api/v1/businesses/{id}/offers", discSvc.ListOffers)
	mux.HandleFunc("GET /api/v1/offers", discSvc.ListCityOffers)
	mux.HandleFunc("GET /api/v1/catalog/new-arrivals", discSvc.ListNewCatalogItems)
	mux.HandleFunc("GET /api/v1/businesses/{id}/availability", opsSvc.Availability)
	mux.HandleFunc("GET /api/v1/merchant/businesses/{id}/availability", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.MerchantAvailability(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/availability-slots", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.CreateAvailabilitySlot(w, r, userID)
	}))
	mux.HandleFunc("PATCH /api/v1/merchant/businesses/{id}/availability-slots/{slotId}", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.UpdateAvailabilitySlot(w, r, userID)
	}))
	mux.HandleFunc("PUT /api/v1/merchant/businesses/{id}/availability-exceptions", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.UpsertAvailabilityException(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/nearby", discSvc.Nearby)
	mux.HandleFunc("GET /api/v1/nearby/doctors", discSvc.NearbyDoctors)
	mux.HandleFunc("POST /api/v1/businesses/{id}/orders", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.CreateOrder(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/customer/orders", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.ListOrders(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/orders/{id}", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.GetOrder(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/orders/{id}/support", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.CreateOrderSupportReport(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/orders/{id}/cancel", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.CancelOrder(w, r, userID)
	}))
	mux.HandleFunc("PATCH /api/v1/merchant/orders/{id}/status", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.UpdateOrderStatus(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{businessId}/platform-orders", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		fulfillmentSvc.List(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{businessId}/platform-orders/{orderId}", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		fulfillmentSvc.Get(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{businessId}/platform-orders/{orderId}/accept", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		fulfillmentSvc.Accept(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{businessId}/platform-orders/{orderId}/reject", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		fulfillmentSvc.Reject(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{businessId}/platform-orders/{orderId}/prepare", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		fulfillmentSvc.Prepare(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{businessId}/platform-orders/{orderId}/ready", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		fulfillmentSvc.Ready(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{businessId}/platform-orders/{orderId}/retry-dispatch", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		dispatchSvc.MerchantRetry(w, r, userID)
	}))

	// Favorites (require auth)
	mux.HandleFunc("GET /api/v1/favorites", requireAuth(authSvc, discSvc.ListFavorites))
	mux.HandleFunc("POST /api/v1/businesses/{id}/favorite", requireAuth(authSvc, discSvc.ToggleFavorite))

	// Customer service requests & appointment bookings
	mux.HandleFunc("POST /api/v1/businesses/{id}/requests", requireAuth(authSvc, handleCreateServiceRequest(notifHub)))
	mux.HandleFunc("GET /api/v1/requests/{id}", requireAuth(authSvc, handleGetServiceRequest))
	mux.HandleFunc("POST /api/v1/requests/{id}/cancel", requireAuth(authSvc, handleCancelServiceRequest))
	mux.HandleFunc("POST /api/v1/requests/{id}/reschedule", requireAuth(authSvc, handleCustomerRescheduleRequest(notifHub)))
	mux.HandleFunc("POST /api/v1/requests/{id}/review", requireAuth(authSvc, handleCreateServiceRequestReview(notifHub)))
	mux.HandleFunc("POST /api/v1/requests/{id}/support", requireAuth(authSvc, handleServiceRequestSupport(notifHub)))
	mux.HandleFunc("GET /api/v1/businesses/{id}/reviews", requireAuth(authSvc, handleListBusinessReviews(notifHub)))
	mux.HandleFunc("POST /api/v1/requests/{id}/quotations", requireAuth(authSvc, handleCreateServiceQuotation(notifHub)))
	mux.HandleFunc("GET /api/v1/requests/{id}/quotations", requireAuth(authSvc, handleListRequestQuotations(notifHub)))
	mux.HandleFunc("PATCH /api/v1/quotations/{id}", requireAuth(authSvc, handleUpdateServiceQuotation(notifHub)))
	mux.HandleFunc("POST /api/v1/quotations/{id}/submit", requireAuth(authSvc, handleSubmitServiceQuotation(notifHub)))
	mux.HandleFunc("POST /api/v1/quotations/{id}/approve", requireAuth(authSvc, handleApproveServiceQuotation(notifHub)))
	mux.HandleFunc("POST /api/v1/quotations/{id}/reject", requireAuth(authSvc, handleRejectServiceQuotation(notifHub)))
	mux.HandleFunc("GET /api/v1/merchant/quotations", requireAuth(authSvc, handleMerchantListQuotations(notifHub)))
	mux.HandleFunc("POST /api/v1/merchant/requests/{id}/completion-evidence", requireAuth(authSvc, handleUploadCompletionEvidence(notifHub)))
	mux.HandleFunc("POST /api/v1/merchant/requests/{id}/assign", requireAuth(authSvc, handleAssignServiceTechnician(notifHub)))
	mux.HandleFunc("DELETE /api/v1/merchant/requests/{id}/assign", requireAuth(authSvc, handleUnassignServiceTechnician(notifHub)))
	mux.HandleFunc("GET /api/v1/customer/requests", requireAuth(authSvc, handleListCustomerRequests))

	// Analytics & unserved location demand tracking (Market expansion)
	mux.HandleFunc("POST /api/v1/analytics/businesses/{id}/views", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		var req struct {
			ViewType string `json:"view_type"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid view event.")
			return
		}
		err := analyticsSvc.RecordCustomerView(r.Context(), userID, r.PathValue("id"), req.ViewType)
		switch {
		case errors.Is(err, merchantanalytics.ErrInvalid):
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid view event.")
		case errors.Is(err, merchantanalytics.ErrForbidden):
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Only customers may record public business views.")
		case errors.Is(err, merchantanalytics.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Public business or catalog not found.")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to record business view.")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	mux.HandleFunc("GET /api/v1/merchant/analytics/summary", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "view")
		if !ok {
			return
		}
		views, err := analyticsSvc.Summary(r.Context(), bizID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load merchant analytics.")
			return
		}
		var profileComplete, listingApproved bool
		var activeOffers, incomingRequests int64
		err = db.QueryRowxContext(r.Context(), `
			SELECT (b.name <> '' AND b.address_text <> '' AND COALESCE(b.city, '') <> ''
			        AND COALESCE(b.phone_e164, '') <> ''),
			       (b.status = 'approved'),
			       (SELECT count(*) FROM offers o WHERE o.business_id = b.id AND o.status = 'published'
			          AND o.starts_at <= now() AND o.ends_at > now()),
			       (SELECT count(*) FROM service_requests sr WHERE sr.business_id = b.id AND sr.status = 'requested')
			FROM businesses b WHERE b.id = $1
		`, bizID).Scan(&profileComplete, &listingApproved, &activeOffers, &incomingRequests)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load merchant analytics.")
			return
		}
		writeJSON(w, http.StatusOK, envelope{"data": map[string]interface{}{
			"profile_complete": profileComplete, "listing_approved": listingApproved,
			"active_offers": activeOffers, "incoming_requests": incomingRequests,
			"total_views": views.TotalViews30D, "profile_views_30d": views.ProfileViews30D,
			"product_catalog_views_30d": views.CatalogViews30D, "views_period_days": views.PeriodDays,
		}, "meta": map[string]string{"request_id": "merchant-analytics-summary"}})
	}))
	mux.HandleFunc("POST /api/v1/analytics/unserved-location", handleRecordUnservedLocation(authSvc, authSvc.DB()))
	mux.HandleFunc("GET /api/v1/admin/unserved-locations", requireAdmin(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		handleListUnservedLocations(db)(w, r)
	}))

	// Merchant workspace. Creating the first listing establishes merchant role
	// transactionally; existing merchant operations enforce ownership below.
	mux.HandleFunc("POST /api/v1/merchant/businesses", requireAuth(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		createMerchantBusiness(db, w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/merchant/catalog-categories", requireAuth(authSvc, merchantCatalogCategories))
	mux.HandleFunc("POST /api/v1/merchant/catalog-categories", requireAuth(authSvc, merchantCatalogCategories))
	mux.HandleFunc("PATCH /api/v1/merchant/catalog-categories/{id}", requireAuth(authSvc, merchantCatalogCategories))
	mux.HandleFunc("DELETE /api/v1/merchant/catalog-categories/{id}", requireAuth(authSvc, merchantCatalogCategories))
	mux.HandleFunc("GET /api/v1/merchant/profile", requireAuth(authSvc, merchantProfile))
	mux.HandleFunc("GET /api/v1/merchant/businesses", requireAuth(authSvc, merchantListBusinesses))
	mux.HandleFunc("PATCH /api/v1/merchant/businesses/{id}/accepting-orders", requireAuth(authSvc, merchantSetAcceptingOrders))
	mux.HandleFunc("PATCH /api/v1/merchant/profile", requireAuth(authSvc, merchantUpdateProfile))
	mux.HandleFunc("GET /api/v1/merchant/requests", requireAuth(authSvc, merchantRequests))
	mux.HandleFunc("PATCH /api/v1/merchant/requests/{id}/status", requireAuth(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		merchantRequestStatus(authSvc, db, w, r, userID, notifHub)
	}))
	mux.HandleFunc("POST /api/v1/merchant/requests/{id}/accept", requireAuth(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		merchantRequestStatusWithFixedStatus(authSvc, db, w, r, userID, notifHub, "accepted")
	}))
	mux.HandleFunc("POST /api/v1/merchant/requests/{id}/decline", requireAuth(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		merchantRequestStatusWithFixedStatus(authSvc, db, w, r, userID, notifHub, "declined")
	}))
	mux.HandleFunc("PATCH /api/v1/merchant/businesses/{bizId}/requests/{id}/status", requireAuth(authSvc, func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		merchantRequestStatus(authSvc, db, w, r, userID, notifHub)
	}))
	mux.HandleFunc("PATCH /api/v1/merchant/businesses/{bizId}/requests/{id}/reschedule", requireAuth(authSvc, merchantRescheduleRequest(notifHub)))
	mux.HandleFunc("POST /api/v1/requests/{id}/confirm-reschedule", requireAuth(authSvc, confirmServiceRequestReschedule(notifHub)))
	mux.HandleFunc("GET /api/v1/merchant/products", requireAuth(authSvc, merchantListProducts))
	mux.HandleFunc("POST /api/v1/merchant/products", requireAuth(authSvc, merchantCreateProduct))
	mux.HandleFunc("PATCH /api/v1/merchant/products/{id}", requireAuth(authSvc, merchantUpdateProduct))
	mux.HandleFunc("DELETE /api/v1/merchant/products/{id}", requireAuth(authSvc, merchantDeleteProduct))
	mux.HandleFunc("GET /api/v1/merchant/services", requireAuth(authSvc, merchantListServices))
	mux.HandleFunc("POST /api/v1/merchant/services", requireAuth(authSvc, merchantCreateService))
	mux.HandleFunc("PATCH /api/v1/merchant/services/{id}", requireAuth(authSvc, merchantUpdateService))
	mux.HandleFunc("DELETE /api/v1/merchant/services/{id}", requireAuth(authSvc, merchantDeleteService))
	mux.HandleFunc("GET /api/v1/merchant/operating-hours", requireAuth(authSvc, merchantGetOperatingHours))
	mux.HandleFunc("PUT /api/v1/merchant/operating-hours", requireAuth(authSvc, merchantUpdateOperatingHours))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{id}/offers", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.ListMerchantOffers(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/offers", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.CreateMerchantOffer(w, r, userID)
	}))
	mux.HandleFunc("PATCH /api/v1/merchant/offers/{id}", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.UpdateMerchantOffer(w, r, userID)
	}))
	mux.HandleFunc("DELETE /api/v1/merchant/offers/{id}", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		opsSvc.DeleteMerchantOffer(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/merchant/coverage", requireAuth(authSvc, merchantGetCoverage))
	mux.HandleFunc("PUT /api/v1/merchant/coverage", requireAuth(authSvc, merchantUpdateCoverage))

	// Merchant team & staff access management
	mux.HandleFunc("GET /api/v1/merchant/businesses/{id}/members", requireAuth(authSvc, merchantListMembers))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/members", requireAuth(authSvc, merchantAddMember))
	mux.HandleFunc("DELETE /api/v1/merchant/businesses/{id}/members/{userId}", requireAuth(authSvc, merchantRevokeMember))
	mux.HandleFunc("GET /api/v1/merchant/members", requireAuth(authSvc, merchantListCurrentMembers))
	mux.HandleFunc("POST /api/v1/merchant/members", requireAuth(authSvc, merchantAddCurrentMember))
	mux.HandleFunc("DELETE /api/v1/merchant/members/{userId}", requireAuth(authSvc, merchantRevokeCurrentMember))
	mux.HandleFunc("GET /api/v1/merchant/claimable-businesses", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		claimsSvc.Search(w, r, userID)
	}))
	mux.HandleFunc("GET /api/v1/merchant/business-claims", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		claimsSvc.ListMine(w, r, userID)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/claim", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		claimsSvc.Submit(w, r, userID)
	}))

	// Admin operations & moderation (Phase 4)
	mux.HandleFunc("GET /api/v1/admin/business-claims", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, adminID string) {
		claimsSvc.ListPending(w, r, adminID)
	}))
	mux.HandleFunc("POST /api/v1/admin/business-claims/{id}/decision", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, adminID string) {
		claimsSvc.Decide(w, r, adminID)
	}))
	mux.HandleFunc("GET /api/v1/admin/stats", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.GetStats(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/trends", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.GetTrends(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/listing-activity", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.ListListingActivity(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/search", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		modSvc.AdminSearch(w, r)
	}))
	mux.HandleFunc("GET /api/v1/admin/customer-hub", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		modSvc.AdminCustomerHub(w, r)
	}))
	mux.HandleFunc("GET /api/v1/admin/customer-hub/{id}/{section}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		modSvc.AdminCustomerHubRecords(w, r)
	}))
	mux.HandleFunc("GET /api/v1/admin/customer-hub/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		modSvc.AdminCustomerHubProfile(w, r)
	}))
	mux.HandleFunc("GET /api/v1/admin/customer-hub/{id}/orders/{orderId}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		modSvc.AdminCustomerHubOrder(w, r)
	}))
	mux.HandleFunc("GET /api/v1/admin/customer-hub/{id}/orders/{orderId}/delivery", requireDeliveryOperator(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		modSvc.AdminCustomerHubDelivery(w, r)
	}))
	mux.HandleFunc("GET /api/v1/admin/field-executives/performance", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		modSvc.AdminExecutivePerformance(w, r)
	}))
	mux.HandleFunc("GET /api/v1/admin/businesses/pending", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.ListPendingBusinesses(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/businesses", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.ListAllBusinesses(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/businesses/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		modSvc.BusinessApplication(w, r)
	}))
	registerAdminMerchantCatalog(mux, authSvc)
	env := config.Load().Env
	registerAppHome(mux, authSvc, env == "qa" || env == "test")
	mux.HandleFunc("GET /api/v1/admin/businesses/{id}/storefront", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		if mediaSvc == nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Storefront photo service is unavailable.")
			return
		}
		mediaSvc.BusinessStorefront(w, r)
	}))
	mux.HandleFunc("POST /api/v1/admin/businesses/{id}/storefront", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, actor string) {
		if mediaSvc == nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Storefront photo service is unavailable.")
			return
		}
		mediaSvc.UploadBusinessStorefront(w, r, actor)
	}))
	mux.HandleFunc("POST /api/v1/admin/businesses/{id}/approve", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.ApproveBusiness(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/businesses/{id}/reject", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.RejectBusiness(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/businesses/{id}/verify", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.VerifyBusiness(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/admin/businesses/{id}/accepting-orders", requireAdmin(authSvc, func(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
		adminSetAcceptingOrders(db, w, r)
	}))
	mux.HandleFunc("GET /api/v1/admin/reports", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.ListReports(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/reports/{id}/resolve", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.ResolveReport(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/offers", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.ListOffers(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/offers/{id}/approve", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.ApproveOffer(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/offers/{id}/reject", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.RejectOffer(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/audit-logs", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.ListAuditLogs(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/admins", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.ListAdmins(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/user-access", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.ListUserAccess(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/user-access", requirePrimarySuperadmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.SetUserAccess(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/admins", requirePrimarySuperadmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.AddAdmin(w, r, uid)
	}))
	mux.HandleFunc("DELETE /api/v1/admin/admins/{userId}", requirePrimarySuperadmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		modSvc.RevokeAdmin(w, r, uid)
	}))

	// Phase 8A: Doctors & Healthcare (additive, zero-payment)
	healthcareSvc := healthcare.NewService(authSvc.DB(), notifHub, config.Load())
	mux.HandleFunc("GET /api/v1/healthcare/specializations", healthcareSvc.ListSpecializations)
	mux.HandleFunc("GET /api/v1/healthcare/doctors", healthcareSvc.SearchDoctors)
	mux.HandleFunc("GET /api/v1/healthcare/doctors/{doctorId}", healthcareSvc.GetDoctorProfile)
	mux.HandleFunc("GET /api/v1/healthcare/doctors/{doctorId}/locations/{locationId}/slots", healthcareSvc.GetDoctorLocationSlots)
	mux.HandleFunc("GET /api/v1/businesses/{id}/visiting-doctors", healthcareSvc.ListBusinessVisitingDoctors)
	mux.HandleFunc("GET /api/v1/healthcare/camps", healthcareSvc.ListHealthCamps)

	mux.HandleFunc("POST /api/v1/healthcare/appointments", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.CreateAppointment(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/customer/appointments", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.ListCustomerAppointments(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/customer/appointments/{id}/cancel", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.CancelCustomerAppointment(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/customer/appointments/{id}/confirm-reschedule", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.ConfirmAppointmentReschedule(w, r, uid)
	}))

	mux.HandleFunc("GET /api/v1/merchant/businesses/{id}/visiting-doctors", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.ListMerchantVisitingDoctors(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{id}/doctors/search", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.SearchVerifiableDoctorsForMerchant(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/doctors", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.MerchantCreateDoctor(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/merchant/businesses/{id}/doctors/{doctorId}", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.MerchantUpdateDoctor(w, r, uid)
	}))
	mux.HandleFunc("DELETE /api/v1/merchant/businesses/{id}/doctors/{doctorId}", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.MerchantDeleteDoctor(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/doctor-associations", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.RequestDoctorAssociation(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/doctor-associations/{locId}/respond", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.RespondDoctorAssociation(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{id}/doctor-schedules", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.ListDoctorSchedules(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/doctor-schedules", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.CreateDoctorScheduleRule(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/merchant/businesses/{id}/doctor-schedules/{ruleId}", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.UpdateDoctorScheduleRule(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/doctor-exceptions", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.CreateDoctorScheduleException(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/merchant/businesses/{id}/appointments", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.ListMerchantAppointments(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/merchant/businesses/{id}/appointments/walk-in", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.CreateWalkInAppointment(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/merchant/businesses/{id}/appointments/{reqId}/status", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.UpdateAppointmentStatus(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/merchant/businesses/{id}/appointments/{reqId}/reschedule", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.RescheduleAppointment(w, r, uid)
	}))

	mux.HandleFunc("GET /api/v1/doctor/me/profile", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.GetMyDoctorProfile(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/doctor/me/profile", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.UpdateMyDoctorProfile(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/doctor/me/locations", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.ListMyDoctorLocations(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/doctor/me/associations/{locId}/respond", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.RespondMyDoctorAssociation(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/doctor/me/schedules", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.ListMyDoctorSchedules(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/doctor/me/schedules", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.CreateMyDoctorScheduleRule(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/doctor/me/schedule-exceptions", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.CreateMyDoctorScheduleException(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/doctor/me/appointments", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.ListMyDoctorAppointments(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/doctor/me/appointments/{reqId}/status", requireAuth(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.UpdateMyDoctorAppointmentStatus(w, r, uid)
	}))

	mux.HandleFunc("GET /api/v1/admin/healthcare/overview", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminOverview(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/healthcare/specializations", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminListSpecializations(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/healthcare/specializations", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminCreateSpecialization(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/admin/healthcare/specializations/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminUpdateSpecialization(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/healthcare/doctors", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminListDoctors(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/healthcare/doctors", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminCreateDoctor(w, r, uid)
	}))
	mux.HandleFunc("PATCH /api/v1/admin/healthcare/doctors/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminUpdateDoctor(w, r, uid)
	}))
	mux.HandleFunc("DELETE /api/v1/admin/healthcare/doctors/{id}", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminDeleteDoctor(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/healthcare/doctors/{id}/verify", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminVerifyDoctor(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/healthcare/associations", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminListAssociations(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/healthcare/associations/{locId}/decision", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminDecideAssociation(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/healthcare/appointments", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminListAppointments(w, r, uid)
	}))
	mux.HandleFunc("GET /api/v1/admin/healthcare/camps", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminListHealthCamps(w, r, uid)
	}))
	mux.HandleFunc("POST /api/v1/admin/healthcare/camps", requireAdmin(authSvc, func(_ *auth.Service, _ *database.DB, w http.ResponseWriter, r *http.Request, uid string) {
		healthcareSvc.AdminCreateHealthCamp(w, r, uid)
	}))

	return mux
}

func authMe(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	type userRow struct {
		ID                      string         `db:"id"`
		PhoneE164               string         `db:"phone_e164"`
		DisplayName             sql.NullString `db:"display_name"`
		AvatarURL               sql.NullString `db:"avatar_url"`
		Status                  string         `db:"status"`
		PreferredLanguage       string         `db:"preferred_language"`
		NotificationPreferences []byte         `db:"notification_preferences"`
	}
	var u userRow
	err := db.QueryRowxContext(r.Context(), `
		SELECT id, phone_e164, display_name, avatar_url, status, preferred_language, notification_preferences
		FROM users WHERE id = $1
	`, userID).Scan(&u.ID, &u.PhoneE164, &u.DisplayName, &u.AvatarURL, &u.Status, &u.PreferredLanguage, &u.NotificationPreferences)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "User not found.")
		return
	}
	var roles []string
	rows, err := db.QueryxContext(r.Context(), `SELECT role FROM user_roles WHERE user_id = $1`, userID)
	if err == nil {
		for rows.Next() {
			var role string
			_ = rows.Scan(&role)
			roles = append(roles, role)
		}
		rows.Close()
	}
	var riderStatus interface{}
	var hasRiderSchema bool
	if err := db.GetContext(r.Context(), &hasRiderSchema, `SELECT to_regclass('rider_profiles') IS NOT NULL`); err == nil && hasRiderSchema {
		var status sql.NullString
		if err := db.GetContext(r.Context(), &status, `SELECT status FROM rider_profiles WHERE user_id=$1`, userID); err == nil && status.Valid {
			riderStatus = status.String
		}
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"id":                       u.ID,
			"phone_e164":               u.PhoneE164,
			"display_name":             u.DisplayName.String,
			"avatar_url":               u.AvatarURL.String,
			"status":                   u.Status,
			"preferred_language":       u.PreferredLanguage,
			"notification_preferences": json.RawMessage(u.NotificationPreferences),
			"roles":                    roles,
			"rider_status":             riderStatus,
		},
		"meta": map[string]string{"request_id": "me"},
	})
}

func authUpdateMe(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	var input struct {
		DisplayName             *string         `json:"display_name"`
		PreferredLanguage       *string         `json:"preferred_language"`
		AvatarURL               *string         `json:"avatar_url"`
		NotificationPreferences map[string]bool `json:"notification_preferences"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid profile settings.")
		return
	}
	if input.DisplayName != nil {
		name := strings.TrimSpace(*input.DisplayName)
		if len([]rune(name)) > 80 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Display name must be 80 characters or fewer.")
			return
		}
		input.DisplayName = &name
	}
	if input.PreferredLanguage != nil && *input.PreferredLanguage != "en" && *input.PreferredLanguage != "or" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Choose a supported language.")
		return
	}
	if input.AvatarURL != nil {
		avatar := strings.TrimSpace(*input.AvatarURL)
		if avatar != "" && (!strings.HasPrefix(avatar, "/media/avatar/") || strings.Contains(avatar, "..")) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Choose a profile photo uploaded to your account.")
			return
		}
		if avatar != "" {
			objectKey := strings.TrimPrefix(avatar, "/media/")
			var owned bool
			if err := db.GetContext(r.Context(), &owned, `
				SELECT EXISTS(SELECT 1 FROM media_uploads WHERE user_id = $1 AND purpose = 'avatar' AND object_key = $2)
			`, userID, objectKey); err != nil || !owned {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Choose a profile photo uploaded to your account.")
				return
			}
		}
		input.AvatarURL = &avatar
	}
	if input.NotificationPreferences != nil {
		allowed := map[string]bool{"booking_updates": true, "offers": true, "service_updates": true}
		if len(input.NotificationPreferences) != len(allowed) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid notification preferences.")
			return
		}
		for key := range input.NotificationPreferences {
			if !allowed[key] {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid notification preferences.")
				return
			}
		}
	}

	preferences, err := json.Marshal(input.NotificationPreferences)
	if err != nil && input.NotificationPreferences != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid notification preferences.")
		return
	}
	_, err = db.ExecContext(r.Context(), `
		UPDATE users SET
			display_name = COALESCE($1, display_name),
			preferred_language = COALESCE($2, preferred_language),
			avatar_url = COALESCE($3, avatar_url),
			notification_preferences = COALESCE($4::jsonb, notification_preferences),
			updated_at = now()
		WHERE id = $5 AND status = 'active'
	`, input.DisplayName, input.PreferredLanguage, input.AvatarURL, nullableJSON(preferences, input.NotificationPreferences != nil), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update profile settings.")
		return
	}
	authMe(authSvc, db, w, r, userID)
}

func nullableJSON(value []byte, valid bool) interface{} {
	if !valid {
		return nil
	}
	return string(value)
}

// ---------------------------------------------------------------
// Merchant Workspace Handlers
// ---------------------------------------------------------------

func merchantProfile(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	// Get user roles to verify merchant
	var roles []string
	rows, err := db.QueryxContext(r.Context(), `SELECT role FROM user_roles WHERE user_id = $1`, userID)
	if err == nil {
		for rows.Next() {
			var role string
			_ = rows.Scan(&role)
			roles = append(roles, role)
		}
		rows.Close()
	}
	isMerchant := false
	for _, r := range roles {
		if r == "merchant" || r == "professional" {
			isMerchant = true
			break
		}
	}
	if !isMerchant {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Merchant role required.")
		return
	}

	// Resolve an owned or explicitly requested member business. The resolver
	// enforces active business_members membership before any profile data loads.
	bizID, businessRole, err := resolveMerchantBusiness(r.Context(), db, userID, r.URL.Query().Get("business_id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Business profile not found.")
		return
	}
	var bizName, bizSlug string
	var bizDesc, bizAddr, bizCity, bizPhone, bizLocality, bizCategorySlug, bizCategoryName sql.NullString
	var bizCover sql.NullString
	var bizStatus, bizVerify sql.NullString
	var lat, lng sql.NullFloat64
	var isAcceptingOrders, isOpenNow bool
	err = db.QueryRowxContext(r.Context(), `
		SELECT b.id, b.name, b.slug, b.description, b.address_text, b.city, b.phone_e164, b.cover_photo_url,
		       b.status, b.verification_status, ST_Y(b.location::geometry), ST_X(b.location::geometry),
		       b.locality, b.category_slug, c.name, b.is_accepting_orders,
		       (b.is_accepting_orders = true AND EXISTS (
		           SELECT 1 FROM business_hours bh
		           CROSS JOIN LATERAL (SELECT now() AT TIME ZONE 'Asia/Kolkata' AS local_now) clock
		           WHERE bh.business_id = b.id AND bh.is_closed = false
		             AND bh.opens_at IS NOT NULL AND bh.closes_at IS NOT NULL
		             AND (
		                 (bh.weekday = EXTRACT(DOW FROM clock.local_now)::int AND (
		                     (bh.opens_at < bh.closes_at AND bh.opens_at <= clock.local_now::time AND bh.closes_at > clock.local_now::time)
		                     OR (bh.opens_at > bh.closes_at AND bh.opens_at <= clock.local_now::time)
		                 ))
		                 OR (bh.weekday = ((EXTRACT(DOW FROM clock.local_now)::int + 6) % 7)
		                     AND bh.opens_at > bh.closes_at AND bh.closes_at > clock.local_now::time)
		             )
		       )) AS is_open_now
		FROM businesses b
		LEFT JOIN categories c ON c.slug=b.category_slug
		WHERE b.id = $1 AND b.status != 'deleted'
	`, bizID).Scan(&bizID, &bizName, &bizSlug, &bizDesc, &bizAddr, &bizCity, &bizPhone, &bizCover,
		&bizStatus, &bizVerify, &lat, &lng, &bizLocality, &bizCategorySlug, &bizCategoryName, &isAcceptingOrders, &isOpenNow)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Business profile not found.")
		return
	}

	// Get business hours
	type bizHour struct {
		Weekday  int     `json:"weekday"`
		OpensAt  *string `json:"opens_at"`
		ClosesAt *string `json:"closes_at"`
		IsClosed bool    `json:"is_closed"`
	}
	var hours []bizHour
	hRows, err := db.QueryxContext(r.Context(), `
		SELECT weekday, opens_at, closes_at, is_closed FROM business_hours WHERE business_id = $1 ORDER BY weekday
	`, bizID)
	if err == nil {
		for hRows.Next() {
			var h bizHour
			_ = hRows.Scan(&h.Weekday, &h.OpensAt, &h.ClosesAt, &h.IsClosed)
			hours = append(hours, h)
		}
		hRows.Close()
	}

	statusStr := ""
	if bizStatus.Valid {
		statusStr = bizStatus.String
	}
	verifyStr := ""
	if bizVerify.Valid {
		verifyStr = bizVerify.String
	}
	var latVal, lngVal interface{}
	if lat.Valid {
		latVal = lat.Float64
	}
	if lng.Valid {
		lngVal = lng.Float64
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"id":                  bizID,
			"name":                bizName,
			"slug":                bizSlug,
			"description":         nullableStringValue(bizDesc),
			"address_text":        nullableStringValue(bizAddr),
			"city":                nullableStringValue(bizCity),
			"locality":            nullableStringValue(bizLocality),
			"category_slug":       nullableStringValue(bizCategorySlug),
			"category_name":       nullableStringValue(bizCategoryName),
			"phone_e164":          nullableStringValue(bizPhone),
			"cover_photo_url":     nullableStringValue(bizCover),
			"status":              statusStr,
			"verification_status": verifyStr,
			"is_accepting_orders": isAcceptingOrders,
			"is_open_now":         isOpenNow,
			"can_edit_profile":    businessRole == "owner",
			"latitude":            latVal,
			"longitude":           lngVal,
			"business_hours":      hours,
		},
		"meta": map[string]string{"request_id": "merchant-profile"},
	})
}

func merchantListBusinesses(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	rows, err := db.QueryxContext(r.Context(), `
		SELECT b.id::text, b.name, b.category_slug, COALESCE(c.name,''), COALESCE(b.locality,''),
		       COALESCE(b.city,''), COALESCE(b.phone_e164,''), COALESCE(b.address_text,''),
		       COALESCE(b.cover_photo_url,''), b.status, b.verification_status, b.is_accepting_orders,
	       COALESCE(pp.accepts_requests,false), COALESCE(pp.service_radius_m,5000)
		FROM businesses b
		LEFT JOIN categories c ON c.slug=b.category_slug
		LEFT JOIN professional_profiles pp ON pp.business_id=b.id
		WHERE b.status!='deleted' AND (b.owner_user_id=$1 OR EXISTS (
			SELECT 1 FROM business_members bm WHERE bm.business_id=b.id AND bm.user_id=$1 AND bm.status='active'
		))
		ORDER BY CASE WHEN b.owner_user_id=$1 THEN 0 ELSE 1 END, b.created_at DESC
	`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load accessible businesses.")
		return
	}
	defer rows.Close()
	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		var id, name, categorySlug, categoryName, locality, city, phone, address, cover, status, verification string
		var acceptingOrders, accepts bool
		var radius int
		if err := rows.Scan(&id, &name, &categorySlug, &categoryName, &locality, &city, &phone, &address, &cover, &status, &verification, &acceptingOrders, &accepts, &radius); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read accessible businesses.")
			return
		}
		items = append(items, map[string]interface{}{
			"id": id, "name": name, "category_slug": categorySlug, "category_name": categoryName,
			"locality": locality, "city": city, "phone_e164": phone, "address_text": address,
			"cover_photo_url": cover, "status": status, "verification_status": verification,
			"is_accepting_orders": acceptingOrders,
			"accepts_requests": accepts, "service_radius_m": radius,
		})
	}
	writeJSON(w, http.StatusOK, envelope{"data": items, "meta": map[string]string{"request_id": "merchant-businesses"}})
}

func merchantSetAcceptingOrders(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	reqBizID := strings.TrimSpace(r.PathValue("id"))
	bizID, _, err := resolveMerchantBusiness(r.Context(), db, userID, reqBizID)
	if err != nil || bizID == "" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Not authorized to manage this business.")
		return
	}
	var req struct {
		IsAcceptingOrders bool `json:"is_accepting_orders"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.")
		return
	}
	if _, err := db.ExecContext(r.Context(), `
		UPDATE businesses
		SET is_accepting_orders = $2, accepting_orders_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status != 'deleted'
	`, bizID, req.IsAcceptingOrders); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update store order status.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"id":                  bizID,
			"is_accepting_orders": req.IsAcceptingOrders,
		},
		"meta": map[string]string{"request_id": "merchant-accepting-orders"},
	})
}

func adminSetAcceptingOrders(db *database.DB, w http.ResponseWriter, r *http.Request) {
	bizID := strings.TrimSpace(r.PathValue("id"))
	if bizID == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Business ID is required.")
		return
	}
	var req struct {
		IsAcceptingOrders bool `json:"is_accepting_orders"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.")
		return
	}
	res, err := db.ExecContext(r.Context(), `
		UPDATE businesses
		SET is_accepting_orders = $2, accepting_orders_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status != 'deleted'
	`, bizID, req.IsAcceptingOrders)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update store order status.")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Business not found.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"id":                  bizID,
			"is_accepting_orders": req.IsAcceptingOrders,
		},
		"meta": map[string]string{"request_id": "admin-accepting-orders"},
	})
}

func merchantUpdateProfile(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	var req struct {
		Name          *string `json:"name"`
		Description   *string `json:"description"`
		AddressText   *string `json:"address_text"`
		City          *string `json:"city"`
		PhoneE164     *string `json:"phone_e164"`
		CoverPhotoURL *string `json:"cover_photo_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid request body.")
		return
	}

	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "owner")
	if !ok {
		return
	}

	// Build dynamic update
	setParts := []string{}
	args := []interface{}{bizID}
	argIdx := 2
	if req.Name != nil {
		setParts = append(setParts, fmt.Sprintf("name = $%d", argIdx))
		args = append(args, *req.Name)
		argIdx++
	}
	if req.Description != nil {
		setParts = append(setParts, fmt.Sprintf("description = $%d", argIdx))
		args = append(args, *req.Description)
		argIdx++
	}
	if req.AddressText != nil {
		setParts = append(setParts, fmt.Sprintf("address_text = $%d", argIdx))
		args = append(args, *req.AddressText)
		argIdx++
	}
	if req.City != nil {
		city := strings.ToLower(strings.TrimSpace(*req.City))
		if city != "cuttack" && city != "jajpur" {
			writeError(w, 400, "VALIDATION_ERROR", "Only Cuttack and Jajpur are supported.")
			return
		}
		setParts = append(setParts, fmt.Sprintf("city = $%d", argIdx))
		args = append(args, *req.City)
		argIdx++
	}
	if req.PhoneE164 != nil {
		setParts = append(setParts, fmt.Sprintf("phone_e164 = $%d", argIdx))
		args = append(args, *req.PhoneE164)
		argIdx++
	}
	if req.CoverPhotoURL != nil {
		setParts = append(setParts, fmt.Sprintf("cover_photo_url = $%d", argIdx))
		args = append(args, strings.TrimSpace(*req.CoverPhotoURL))
		argIdx++
	}

	if len(setParts) == 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "No fields to update.")
		return
	}

	query := fmt.Sprintf("UPDATE businesses SET %s WHERE id = $1", strings.Join(setParts, ", "))
	_, err := db.ExecContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update business profile.")
		return
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{"status": "updated"},
		"meta": map[string]string{"request_id": "merchant-update-profile"},
	})
}

func merchantRequests(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "view")
	if !ok {
		return
	}

	// Get service requests for this business
	type reqItem struct {
		ID                     string   `json:"id"`
		CustomerName           string   `json:"customer_name"`
		CustomerPhone          string   `json:"customer_phone"`
		ServiceName            *string  `json:"service_name"`
		Description            string   `json:"description"`
		RequestedFor           *string  `json:"requested_for"`
		RequestedLocalDate     *string  `json:"requested_local_date"`
		SlotID                 *string  `json:"slot_id"`
		Status                 string   `json:"status"`
		CreatedAt              string   `json:"created_at"`
		UpdatedAt              string   `json:"updated_at"`
		ReferenceCode          *string  `json:"reference_code"`
		QuotationTotalMinor    int64    `json:"quotation_total_minor"`
		QuotationStatus        *string  `json:"quotation_status"`
		AssignedMemberID       *string  `json:"assigned_member_id"`
		AssignedMemberName     *string  `json:"assigned_member_name"`
		CompletionEvidenceURLs []string `json:"completion_evidence_urls"`
	}
	var requests []reqItem
	rRows, err := db.QueryxContext(r.Context(), `
		SELECT sr.id, u.phone_e164 as customer_phone, COALESCE(u.display_name, '') as customer_name,
		       COALESCE(s.name, 'Service request'), COALESCE(sr.description, ''), sr.requested_for,
		       to_char(sr.requested_for AT TIME ZONE b.time_zone, 'YYYY-MM-DD'), sr.slot_id, sr.status,
		       sr.created_at, sr.updated_at,
		       sr.reference_code,
		       q.total_minor, q.qstatus,
		       sr.assigned_member_id, tu.display_name,
		       sr.completion_evidence_urls
		FROM service_requests sr
		JOIN businesses b ON b.id = sr.business_id
		JOIN users u ON u.id = sr.customer_user_id
		LEFT JOIN services s ON s.id = sr.service_id AND s.business_id=sr.business_id
		LEFT JOIN LATERAL (
			SELECT qq.total_minor, qq.status AS qstatus
			FROM service_quotations qq
			WHERE qq.request_id = sr.id
			ORDER BY qq.version DESC
			LIMIT 1
		) q ON true
		LEFT JOIN users tu ON tu.id = sr.assigned_member_id
		WHERE sr.business_id = $1
		ORDER BY sr.created_at DESC
		LIMIT 50
	`, bizID)
	if err == nil {
		for rRows.Next() {
			var item reqItem
			var totalMinor sql.NullInt64
			var quotationStatus, assignedID, assignedName sql.NullString
			var evidenceRaw []byte
			if err := rRows.Scan(&item.ID, &item.CustomerPhone, &item.CustomerName,
				&item.ServiceName, &item.Description, &item.RequestedFor,
				&item.RequestedLocalDate, &item.SlotID, &item.Status, &item.CreatedAt, &item.UpdatedAt,
				&item.ReferenceCode,
				&totalMinor, &quotationStatus,
				&assignedID, &assignedName,
				&evidenceRaw); err != nil {
				continue
			}
			if totalMinor.Valid {
				item.QuotationTotalMinor = totalMinor.Int64
			}
			if quotationStatus.Valid {
				item.QuotationStatus = &quotationStatus.String
			}
			if assignedID.Valid {
				item.AssignedMemberID = &assignedID.String
			}
			if assignedName.Valid && assignedName.String != "" {
				item.AssignedMemberName = &assignedName.String
			}
			if len(evidenceRaw) > 0 {
				_ = json.Unmarshal(evidenceRaw, &item.CompletionEvidenceURLs)
			}
			if item.CompletionEvidenceURLs == nil {
				item.CompletionEvidenceURLs = []string{}
			}
			requests = append(requests, item)
		}
		rRows.Close()
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"requests": requests,
		},
		"meta": map[string]string{"request_id": "merchant-requests"},
	})
}

func merchantRequestStatus(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string, notifHub *notifications.Hub) {
	// Support multi-branch switcher via query param ?business_id=... or path {bizId}
	var bizID string
	requestedBiz := r.PathValue("bizId")
	if requestedBiz == "" {
		requestedBiz = r.URL.Query().Get("business_id")
	}
	if requestedBiz != "" {
		var ok bool
		_ = db.QueryRowxContext(r.Context(), `
			SELECT EXISTS(
				SELECT 1 FROM businesses WHERE id = $1 AND owner_user_id = $2 AND status != 'deleted'
				UNION
				SELECT 1 FROM business_members WHERE business_id = $1 AND user_id = $2 AND status = 'active'
			)
		`, requestedBiz, userID).Scan(&ok)
		if ok {
			bizID = requestedBiz
		}
	}
	if bizID == "" {
		err := db.QueryRowxContext(r.Context(), `SELECT id FROM businesses WHERE owner_user_id = $1 AND status != 'deleted' LIMIT 1`, userID).Scan(&bizID)
		if err != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Business profile not found.")
			return
		}
	}

	reqID := r.PathValue("id")
	if reqID == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Request ID required.")
		return
	}

	var reqBody struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid request body.")
		return
	}

	merchantAllowedStatus := map[string]bool{
		"accepted": true, "declined": true, "rejected": true,
		"in_progress": true, "completed": true, "cancelled": true,
		"scheduled": true, "professional_travelling": true, "arrived": true,
		"inspection_completed": true, "quotation_submitted": true,
		"quotation_approved": true, "quotation_rejected": true,
		"no_show": true, "disputed": true,
	}
	if !merchantAllowedStatus[reqBody.Status] {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid status for this endpoint.")
		return
	}

	var previousStatus, customerID string
	err := db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := tx.QueryRowxContext(r.Context(), `SELECT status, customer_user_id FROM service_requests WHERE id=$1 AND business_id=$2 FOR UPDATE`, reqID, bizID).Scan(&previousStatus, &customerID); err != nil {
			return sql.ErrNoRows
		}
		if !validServiceRequestTransition(previousStatus, reqBody.Status) {
			return errors.New("invalid request transition")
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE service_requests SET status=$1,updated_at=now() WHERE id=$2 AND business_id=$3`, reqBody.Status, reqID, bizID); err != nil {
			return err
		}
		// Immutable status audit trail (was previously skipped on this path).
		if _, err := tx.ExecContext(r.Context(),
			`INSERT INTO service_request_events(request_id,status,actor_user_id,created_at) VALUES($1,$2,$3,now())`,
			reqID, reqBody.Status, userID); err != nil {
			return err
		}
		if reqBody.Status == "declined" || reqBody.Status == "rejected" || reqBody.Status == "cancelled" {
			if _, err := tx.ExecContext(r.Context(), `UPDATE availability_slots SET booked_count=GREATEST(booked_count-1,0),updated_at=now() WHERE id=(SELECT slot_id FROM service_requests WHERE id=$1 AND business_id=$2) AND booked_count>0`, reqID, bizID); err != nil {
				return err
			}
		}
		if reqBody.Status == "disputed" {
			if _, err := tx.ExecContext(r.Context(),
				`UPDATE service_requests SET disputed_at=COALESCE(disputed_at, now()) WHERE id=$1 AND business_id=$2`,
				reqID, bizID); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Request not found.")
		return
	}
	if err != nil {
		if err.Error() == "invalid request transition" {
			writeError(w, http.StatusConflict, "INVALID_STATE", "This request cannot transition from its current state.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update request status.")
		return
	}

	// Publish real-time status update event to SSE subscribers
	if notifHub != nil {
		publishServiceRequestStatus(notifHub, r.Context(), bizID, reqID, customerID, reqBody.Status)
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"id":     reqID,
			"status": reqBody.Status,
		},
		"meta": map[string]string{"request_id": "merchant-request-status"},
	})
}

// merchantRequestStatusWithFixedStatus adapts POST /accept and /decline into
// the shared status transition handler by injecting the fixed status body.
func merchantRequestStatusWithFixedStatus(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string, notifHub *notifications.Hub, status string) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<10))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid request body.")
		return
	}
	// Preserve optional reason fields from the original body while forcing status.
	var extra map[string]interface{}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &extra); err != nil {
			extra = nil
		}
	}
	if extra == nil {
		extra = map[string]interface{}{}
	}
	extra["status"] = status
	forced, err := json.Marshal(extra)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to process request.")
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(forced))
	r.ContentLength = int64(len(forced))
	r.Header.Set("Content-Type", "application/json")
	merchantRequestStatus(authSvc, db, w, r, userID, notifHub)
}

func validServiceRequestTransition(from, to string) bool {
	// Phase 8B expanded lifecycle. Rescheduling stays on the dedicated
	// reschedule endpoint (accepted -> rescheduled and rescheduled -> accepted
	// remain false). Healthcare-only statuses keep their own handlers.
	allowed := map[string]map[string]bool{
		"requested": {
			"accepted": true, "declined": true, "rejected": true,
			"cancelled": true, "scheduled": true,
		},
		"accepted": {
			"in_progress": true, "cancelled": true, "scheduled": true,
			"rejected": true, "declined": true, "no_show": true,
		},
		"scheduled": {
			"professional_travelling": true, "arrived": true,
			"in_progress": true, "cancelled": true, "rescheduled": true,
			"no_show": true, "rejected": true, "declined": true,
		},
		"professional_travelling": {
			"arrived": true, "cancelled": true, "no_show": true,
		},
		"arrived": {
			"inspection_completed": true, "in_progress": true,
			"cancelled": true, "no_show": true,
		},
		"inspection_completed": {
			"quotation_submitted": true, "in_progress": true, "cancelled": true,
		},
		"quotation_submitted": {
			"quotation_approved": true, "quotation_rejected": true, "cancelled": true,
		},
		"quotation_rejected": {
			"quotation_submitted": true, "cancelled": true, "in_progress": true,
		},
		"quotation_approved": {
			"in_progress": true, "cancelled": true,
		},
		"rescheduled": {
			"cancelled": true, "scheduled": true,
		},
		"in_progress": {
			"completed": true, "cancelled": true, "disputed": true,
		},
		"completed": {
			"disputed": true,
		},
		"declined":  {"requested": true},
		"rejected":  {"requested": true},
		"no_show":   {"requested": true},
		"cancelled": {},
		"disputed":  {"completed": true, "cancelled": true},
	}
	return allowed[from][to]
}

type merchantCatalogProduct struct {
	discovery.Product
	ProductCode string `json:"product_code"`
}

func merchantListProducts(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "view")
	if !ok {
		return
	}
	rows, err := db.QueryxContext(r.Context(), `
		SELECT id, product_code, business_id, name, description, price, currency, stock_status, inventory_mode, available_quantity, is_published, image_url, updated_at,
		       COALESCE(unit_label, ''), mrp, COALESCE(barcode, ''), COALESCE(grocery_category, ''), gst_rate_bps, COALESCE(dietary_type,''), `+merchantPacksJSON+`
		FROM products p
		WHERE business_id = $1 AND pack_parent_id IS NULL AND NOT pack_archived
		ORDER BY updated_at DESC
	`, bizID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load products.")
		return
	}
	defer rows.Close()

	products := make([]merchantCatalogProduct, 0)
	for rows.Next() {
		var p merchantCatalogProduct
		var price, mrp sql.NullFloat64
		var desc, image sql.NullString
		var updated sql.NullTime
		var available sql.NullInt64
		var unitLabel, barcode, groceryCategory string
		if err := rows.Scan(&p.ID, &p.ProductCode, &p.BusinessID, &p.Name, &desc, &price, &p.Currency,
			&p.StockStatus, &p.InventoryMode, &available, &p.IsPublished, &image, &updated,
			&unitLabel, &mrp, &barcode, &groceryCategory, &p.GSTRateBPS, &p.DietaryType, &p.Packs); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read product details.")
			return
		}
		if desc.Valid {
			p.Description = desc.String
		}
		if price.Valid {
			p.Price = &price.Float64
		}
		if mrp.Valid {
			p.MRP = &mrp.Float64
		}
		p.UnitLabel = unitLabel
		p.Barcode = barcode
		p.GroceryCategory = groceryCategory
		if image.Valid {
			p.ImageURL = image.String
		}
		if available.Valid {
			value := int(available.Int64)
			p.AvailableQuantity = &value
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load products.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": products,
		"meta": map[string]interface{}{"request_id": "merchant-products", "supports_catalog_gst": true, "supports_catalog_packs": true},
	})
}

func merchantCreateProduct(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "manage")
	if !ok {
		return
	}
	var req struct {
		Name              string              `json:"name"`
		Description       *string             `json:"description"`
		Price             *float64            `json:"price"`
		StockStatus       string              `json:"stock_status"`
		InventoryMode     string              `json:"inventory_mode"`
		AvailableQuantity *int                `json:"available_quantity"`
		UnitLabel         *string             `json:"unit_label"`
		MRP               *float64            `json:"mrp"`
		GSTRateBPS        *int                `json:"gst_rate_bps"`
		Barcode           *string             `json:"barcode"`
		GroceryCategory   *string             `json:"grocery_category"`
		DietaryType       *string             `json:"dietary_type"`
		IsPublished       bool                `json:"is_published"`
		ImageURL          *string             `json:"image_url"`
		Packs             []merchantPackInput `json:"packs"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Product name is required.")
		return
	}
	if !validateMerchantDietary(w, r, db, bizID, req.DietaryType) {
		return
	}
	if req.StockStatus == "" {
		req.StockStatus = "unknown"
	}
	if req.InventoryMode == "" {
		req.InventoryMode = "untracked"
	}
	if !validProductInput(req.Name, req.Price, req.StockStatus) || req.Description != nil && len(*req.Description) > 2000 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Product name, price, or stock status is invalid.")
		return
	}
	if !validInventoryInput(req.InventoryMode, req.AvailableQuantity) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Finite inventory requires a non-negative available quantity.")
		return
	}
	if !validCatalogPricing(req.UnitLabel, req.MRP, req.GSTRateBPS) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Check the unit, MRP and GST rate.")
		return
	}
	if req.InventoryMode == "finite" {
		if *req.AvailableQuantity == 0 {
			req.StockStatus = "out_of_stock"
		} else if req.StockStatus == "unknown" || req.StockStatus == "out_of_stock" {
			req.StockStatus = "in_stock"
		}
	}
	if err := normalizeMerchantPacks(req.Packs); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	for _, pack := range req.Packs {
		if pack.ID != "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "New products require new pack sizes.")
			return
		}
	}
	req.Name = strings.TrimSpace(req.Name)
	ctx := r.Context()
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create product.")
		return
	}
	defer tx.Rollback()
	var newID, productCode string
	err = tx.QueryRowxContext(r.Context(), `
		INSERT INTO products (business_id, name, description, price, stock_status, inventory_mode, available_quantity, unit_label, mrp, barcode, grocery_category, is_published, image_url, gst_rate_bps, dietary_type, updated_at, published_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NULLIF($15,''), now(), CASE WHEN $12 THEN now() ELSE NULL END)
		RETURNING id, product_code
	`, bizID, req.Name, req.Description, req.Price, req.StockStatus, req.InventoryMode, req.AvailableQuantity, req.UnitLabel, req.MRP, req.Barcode, req.GroceryCategory, req.IsPublished, req.ImageURL, req.GSTRateBPS, req.DietaryType).Scan(&newID, &productCode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create product.")
		return
	}
	if len(req.Packs) > 0 {
		if _, _, err := replaceMerchantPacks(ctx, tx, newID, userID, req.Packs); err != nil {
			writePackFailure(w, err)
			return
		}
	}
	if tx.Commit() != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create product.")
		return
	}
	writeJSON(w, http.StatusCreated, envelope{
		"data": map[string]interface{}{"id": newID, "status": "created", "product_code": productCode},
		"meta": map[string]string{"request_id": "merchant-create-product"},
	})
}

func merchantUpdateProduct(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "manage")
	if !ok {
		return
	}
	prodID := r.PathValue("id")
	var req struct {
		Name              *string              `json:"name"`
		Description       *string              `json:"description"`
		Price             *float64             `json:"price"`
		StockStatus       *string              `json:"stock_status"`
		InventoryMode     *string              `json:"inventory_mode"`
		AvailableQuantity *int                 `json:"available_quantity"`
		UnitLabel         *string              `json:"unit_label"`
		MRP               json.RawMessage      `json:"mrp"`
		GSTRateBPS        json.RawMessage      `json:"gst_rate_bps"`
		Barcode           *string              `json:"barcode"`
		GroceryCategory   *string              `json:"grocery_category"`
		DietaryType       *string              `json:"dietary_type"`
		IsPublished       *bool                `json:"is_published"`
		ImageURL          *string              `json:"image_url"`
		Packs             *[]merchantPackInput `json:"packs"`
		UpdatedAt         time.Time            `json:"updated_at"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid payload.")
		return
	}
	if !validateMerchantDietary(w, r, db, bizID, req.DietaryType) {
		return
	}
	var mrp *float64
	var gstRate *int
	if (req.MRP != nil && json.Unmarshal(req.MRP, &mrp) != nil) ||
		(req.GSTRateBPS != nil && json.Unmarshal(req.GSTRateBPS, &gstRate) != nil) ||
		!validCatalogPricing(req.UnitLabel, mrp, gstRate) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Check the unit, MRP and GST rate.")
		return
	}
	if req.Name != nil && (len(strings.TrimSpace(*req.Name)) < 2 || len(strings.TrimSpace(*req.Name)) > 100) || req.Description != nil && len(*req.Description) > 2000 || req.Price != nil && (*req.Price < 0 || *req.Price > 9999999999.99) || req.StockStatus != nil && !validStockStatus(*req.StockStatus) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Product name, price, or stock status is invalid.")
		return
	}
	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		req.Name = &trimmed
	}
	if req.Packs != nil {
		if err := normalizeMerchantPacks(*req.Packs); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		if req.UpdatedAt.IsZero() {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Reload the current product before editing its pack sizes.")
			return
		}
	}
	if req.Packs == nil && req.Name == nil && req.Description == nil && req.Price == nil && req.StockStatus == nil && req.InventoryMode == nil && req.AvailableQuantity == nil && req.IsPublished == nil && req.ImageURL == nil && req.UnitLabel == nil && req.MRP == nil && req.Barcode == nil && req.GroceryCategory == nil && req.GSTRateBPS == nil && req.DietaryType == nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "No product fields to update.")
		return
	}
	setParts := []string{"updated_at = now()"}
	args := []interface{}{prodID, bizID}
	argIdx := 3
	if req.InventoryMode != nil || req.AvailableQuantity != nil {
		var currentMode string
		var currentQuantity sql.NullInt64
		if err := db.QueryRowxContext(r.Context(), `SELECT inventory_mode,available_quantity FROM products WHERE id=$1 AND business_id=$2 AND pack_parent_id IS NULL`, prodID, bizID).Scan(&currentMode, &currentQuantity); err != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Product not found.")
			return
		}
		mode := currentMode
		if req.InventoryMode != nil {
			mode = *req.InventoryMode
		}
		var quantity *int
		if mode == "finite" {
			if req.AvailableQuantity != nil {
				quantity = req.AvailableQuantity
			} else if currentQuantity.Valid {
				v := int(currentQuantity.Int64)
				quantity = &v
			}
		}
		if !validInventoryInput(mode, quantity) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Finite inventory requires a non-negative available quantity.")
			return
		}
		setParts = append(setParts, fmt.Sprintf("inventory_mode = $%d", argIdx))
		args = append(args, mode)
		argIdx++
		setParts = append(setParts, fmt.Sprintf("available_quantity = $%d", argIdx))
		args = append(args, quantity)
		argIdx++
		if mode == "finite" {
			status := "in_stock"
			if *quantity == 0 {
				status = "out_of_stock"
			} else if req.StockStatus != nil && *req.StockStatus == "limited" {
				status = "limited"
			}
			req.StockStatus = &status
		}
	}
	if req.Name != nil {
		setParts = append(setParts, fmt.Sprintf("name = $%d", argIdx))
		args = append(args, *req.Name)
		argIdx++
	}
	if req.Description != nil {
		setParts = append(setParts, fmt.Sprintf("description = $%d", argIdx))
		args = append(args, *req.Description)
		argIdx++
	}
	if req.Price != nil {
		setParts = append(setParts, fmt.Sprintf("price = $%d", argIdx))
		args = append(args, *req.Price)
		argIdx++
	}
	if req.StockStatus != nil {
		setParts = append(setParts, fmt.Sprintf("stock_status = $%d", argIdx))
		args = append(args, *req.StockStatus)
		argIdx++
	}
	if req.IsPublished != nil {
		setParts = append(setParts, fmt.Sprintf("is_published = $%d", argIdx))
		args = append(args, *req.IsPublished)
		publishedArg := argIdx
		argIdx++
		setParts = append(setParts, fmt.Sprintf("published_at = CASE WHEN $%d THEN COALESCE(published_at, now()) ELSE NULL END", publishedArg))
	}
	if req.ImageURL != nil {
		setParts = append(setParts, fmt.Sprintf("image_url = $%d", argIdx))
		args = append(args, *req.ImageURL)
		argIdx++
	}
	if req.UnitLabel != nil {
		setParts = append(setParts, fmt.Sprintf("unit_label = $%d", argIdx))
		args = append(args, *req.UnitLabel)
		argIdx++
	}
	if req.MRP != nil {
		setParts = append(setParts, fmt.Sprintf("mrp = $%d", argIdx))
		args = append(args, mrp)
		argIdx++
	}
	if req.GSTRateBPS != nil {
		setParts = append(setParts, fmt.Sprintf("gst_rate_bps = $%d", argIdx))
		args = append(args, gstRate)
		argIdx++
	}
	if req.Barcode != nil {
		setParts = append(setParts, fmt.Sprintf("barcode = $%d", argIdx))
		args = append(args, *req.Barcode)
		argIdx++
	}
	if req.DietaryType != nil {
		setParts = append(setParts, fmt.Sprintf("dietary_type = NULLIF($%d,'')", argIdx))
		args = append(args, *req.DietaryType)
		argIdx++
	}
	if req.GroceryCategory != nil {
		setParts = append(setParts, fmt.Sprintf("grocery_category = $%d", argIdx))
		args = append(args, *req.GroceryCategory)
		argIdx++
	}
	ctx := r.Context()
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update product.")
		return
	}
	defer tx.Rollback()
	if req.Packs != nil {
		var updated time.Time
		if err := tx.GetContext(ctx, &updated, `SELECT updated_at FROM products WHERE id=$1 AND business_id=$2 AND pack_parent_id IS NULL FOR UPDATE`, prodID, bizID); err != nil || !updated.Equal(req.UpdatedAt) {
			writePackFailure(w, errPackConflict)
			return
		}
	}
	query := fmt.Sprintf("UPDATE products SET %s WHERE id = $1 AND business_id = $2 AND pack_parent_id IS NULL AND NOT pack_archived", strings.Join(setParts, ", "))
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update product.")
		return
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Product not found.")
		return
	}
	if req.Packs != nil {
		if _, _, err := replaceMerchantPacks(ctx, tx, prodID, userID, *req.Packs); err != nil {
			writePackFailure(w, err)
			return
		}
	}
	if tx.Commit() != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update product.")
		return
	}
	// Phase 8C.10: price-drop alerts for user-requested watches.
	if req.Price != nil && engagementNotifHub != nil {
		checkPriceDropAlerts(r.Context(), db, engagementNotifHub, prodID, *req.Price)
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{"status": "updated"},
		"meta": map[string]string{"request_id": "merchant-update-product"},
	})
}

func validCatalogPricing(unit *string, mrp *float64, gstRate *int) bool {
	if unit != nil {
		*unit = strings.TrimSpace(*unit)
		if len([]rune(*unit)) < 1 || len([]rune(*unit)) > 40 {
			return false
		}
	}
	return (mrp == nil || (*mrp >= 0 && *mrp <= 9999999999.99)) &&
		(gstRate == nil || (*gstRate >= 0 && *gstRate <= 10000))
}

func merchantDeleteProduct(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "manage")
	if !ok {
		return
	}
	prodID := r.PathValue("id")
	result, err := db.ExecContext(r.Context(), `
		UPDATE products SET is_published=false,published_at=NULL,updated_at=now(),pack_archived=true
		WHERE id=$1 AND business_id=$2 AND pack_parent_id IS NULL AND NOT pack_archived
	`, prodID, bizID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to delete product.")
		return
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Product not found.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{"status": "deleted"},
		"meta": map[string]string{"request_id": "merchant-delete-product"},
	})
}

func merchantListServices(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "view")
	if !ok {
		return
	}
	rows, err := db.QueryxContext(r.Context(), `
		SELECT id, business_id, name, description, indicative_price_min, indicative_price_max, currency, is_active,
		       pricing_model, price_minor, price_type, service_mode, duration_mins, exclusions, is_urgent_available, service_category_slug
		FROM services
		WHERE business_id = $1
		ORDER BY name ASC
	`, bizID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load services.")
		return
	}
	defer rows.Close()

	var services []discovery.ServiceOffering
	for rows.Next() {
		var srv discovery.ServiceOffering
		var desc sql.NullString
		var pmin, pmax sql.NullFloat64
		var priceMinor sql.NullInt64
		var pricingModel, priceType, serviceMode, exclusions sql.NullString
		var durationMins sql.NullInt64
		var urgent bool
		var categorySlug sql.NullString
		if err := rows.Scan(
			&srv.ID, &srv.BusinessID, &srv.Name, &desc, &pmin, &pmax, &srv.Currency, &srv.IsActive,
			&pricingModel, &priceMinor, &priceType, &serviceMode,
			&durationMins, &exclusions, &urgent, &categorySlug,
		); err != nil {
			continue
		}
		if desc.Valid {
			srv.Description = desc.String
		}
		if pmin.Valid {
			srv.PriceMin = &pmin.Float64
		}
		if pmax.Valid {
			srv.PriceMax = &pmax.Float64
		}
		if pricingModel.Valid {
			srv.PricingModel = pricingModel.String
		}
		if priceMinor.Valid {
			srv.PriceMinor = &priceMinor.Int64
		}
		if priceType.Valid {
			srv.PriceType = priceType.String
		}
		if serviceMode.Valid {
			srv.ServiceMode = serviceMode.String
		}
		if durationMins.Valid {
			d := int(durationMins.Int64)
			srv.DurationMins = &d
		}
		if exclusions.Valid {
			srv.Exclusions = exclusions.String
		}
		srv.UrgentAvailable = urgent
		if categorySlug.Valid {
			srv.CategorySlug = categorySlug.String
		}
		services = append(services, srv)
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": services,
		"meta": map[string]string{"request_id": "merchant-services"},
	})
}

func merchantCreateService(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "manage")
	if !ok {
		return
	}
	var req struct {
		Name            string   `json:"name"`
		Description     *string  `json:"description"`
		PriceMin        *float64 `json:"indicative_price_min"`
		PriceMax        *float64 `json:"indicative_price_max"`
		PriceMinor      *int64   `json:"price_minor"`
		PricingModel    *string  `json:"pricing_model"`
		PriceType       *string  `json:"price_type"`
		ServiceMode     *string  `json:"service_mode"`
		DurationMins    *int     `json:"duration_mins"`
		Exclusions      *string  `json:"exclusions"`
		UrgentAvailable *bool    `json:"urgent_available"`
		ServiceCategory *string  `json:"service_category_slug"`
		IsActive        bool     `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Service name is required.")
		return
	}
	pricingModel := "fixed"
	if req.PricingModel != nil && *req.PricingModel != "" {
		if !isValidPricingModel(*req.PricingModel) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid pricing model.")
			return
		}
		pricingModel = *req.PricingModel
	}
	priceType := "exact"
	if req.PriceType != nil && *req.PriceType != "" {
		if !isValidPriceType(*req.PriceType) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid price type.")
			return
		}
		priceType = *req.PriceType
	}
	serviceMode := "doorstep"
	if req.ServiceMode != nil && *req.ServiceMode != "" {
		if !isValidServiceMode(*req.ServiceMode) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid service mode.")
			return
		}
		serviceMode = *req.ServiceMode
	}
	urgent := false
	if req.UrgentAvailable != nil {
		urgent = *req.UrgentAvailable
	}
	exclusions := ""
	if req.Exclusions != nil {
		exclusions = *req.Exclusions
	}
	var newID string
	err := db.QueryRowxContext(r.Context(), `
		INSERT INTO services (
			business_id, name, description, indicative_price_min, indicative_price_max, is_active, activated_at,
			pricing_model, price_minor, price_type, service_mode, duration_mins, exclusions, is_urgent_available, service_category_slug
		)
		VALUES ($1, $2, $3, $4, $5, $6, CASE WHEN $6 THEN now() ELSE NULL END,
		        $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING id
	`, bizID, req.Name, req.Description, req.PriceMin, req.PriceMax, req.IsActive,
		pricingModel, req.PriceMinor, priceType, serviceMode, req.DurationMins, exclusions, urgent, req.ServiceCategory).Scan(&newID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create service: "+err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, envelope{
		"data": map[string]interface{}{"id": newID, "status": "created"},
		"meta": map[string]string{"request_id": "merchant-create-service"},
	})
}

func isValidPricingModel(v string) bool {
	switch v {
	case "fixed", "visit_charge", "hourly", "unit", "quotation", "appointment":
		return true
	}
	return false
}

func isValidPriceType(v string) bool {
	switch v {
	case "exact", "starting_from", "estimate", "after_inspection":
		return true
	}
	return false
}

func isValidServiceMode(v string) bool {
	switch v {
	case "doorstep", "workshop", "business_location", "urgent":
		return true
	}
	return false
}

func merchantUpdateService(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "manage")
	if !ok {
		return
	}
	srvID := r.PathValue("id")
	var req struct {
		Name            *string  `json:"name"`
		Description     *string  `json:"description"`
		PriceMin        *float64 `json:"indicative_price_min"`
		PriceMax        *float64 `json:"indicative_price_max"`
		PriceMinor      *int64   `json:"price_minor"`
		PricingModel    *string  `json:"pricing_model"`
		PriceType       *string  `json:"price_type"`
		ServiceMode     *string  `json:"service_mode"`
		DurationMins    *int     `json:"duration_mins"`
		Exclusions      *string  `json:"exclusions"`
		UrgentAvailable *bool    `json:"urgent_available"`
		ServiceCategory *string  `json:"service_category_slug"`
		IsActive        *bool    `json:"is_active"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid payload.")
		return
	}
	setParts := []string{}
	args := []interface{}{srvID, bizID}
	argIdx := 3
	if req.Name != nil {
		setParts = append(setParts, fmt.Sprintf("name = $%d", argIdx))
		args = append(args, *req.Name)
		argIdx++
	}
	if req.Description != nil {
		setParts = append(setParts, fmt.Sprintf("description = $%d", argIdx))
		args = append(args, *req.Description)
		argIdx++
	}
	if req.PriceMin != nil {
		setParts = append(setParts, fmt.Sprintf("indicative_price_min = $%d", argIdx))
		args = append(args, *req.PriceMin)
		argIdx++
	}
	if req.PriceMax != nil {
		setParts = append(setParts, fmt.Sprintf("indicative_price_max = $%d", argIdx))
		args = append(args, *req.PriceMax)
		argIdx++
	}
	if req.PriceMinor != nil {
		setParts = append(setParts, fmt.Sprintf("price_minor = $%d", argIdx))
		args = append(args, *req.PriceMinor)
		argIdx++
	}
	if req.PricingModel != nil {
		if !isValidPricingModel(*req.PricingModel) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid pricing model.")
			return
		}
		setParts = append(setParts, fmt.Sprintf("pricing_model = $%d", argIdx))
		args = append(args, *req.PricingModel)
		argIdx++
	}
	if req.PriceType != nil {
		if !isValidPriceType(*req.PriceType) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid price type.")
			return
		}
		setParts = append(setParts, fmt.Sprintf("price_type = $%d", argIdx))
		args = append(args, *req.PriceType)
		argIdx++
	}
	if req.ServiceMode != nil {
		if !isValidServiceMode(*req.ServiceMode) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid service mode.")
			return
		}
		setParts = append(setParts, fmt.Sprintf("service_mode = $%d", argIdx))
		args = append(args, *req.ServiceMode)
		argIdx++
	}
	if req.DurationMins != nil {
		setParts = append(setParts, fmt.Sprintf("duration_mins = $%d", argIdx))
		args = append(args, *req.DurationMins)
		argIdx++
	}
	if req.Exclusions != nil {
		setParts = append(setParts, fmt.Sprintf("exclusions = $%d", argIdx))
		args = append(args, *req.Exclusions)
		argIdx++
	}
	if req.UrgentAvailable != nil {
		setParts = append(setParts, fmt.Sprintf("is_urgent_available = $%d", argIdx))
		args = append(args, *req.UrgentAvailable)
		argIdx++
	}
	if req.ServiceCategory != nil {
		setParts = append(setParts, fmt.Sprintf("service_category_slug = $%d", argIdx))
		args = append(args, *req.ServiceCategory)
		argIdx++
	}
	if req.IsActive != nil {
		setParts = append(setParts, fmt.Sprintf("is_active = $%d", argIdx))
		args = append(args, *req.IsActive)
		activeArg := argIdx
		argIdx++
		setParts = append(setParts, fmt.Sprintf("activated_at = CASE WHEN $%d THEN COALESCE(activated_at, now()) ELSE NULL END", activeArg))
	}
	if len(setParts) == 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "No fields to update.")
		return
	}
	query := fmt.Sprintf("UPDATE services SET %s WHERE id = $1 AND business_id = $2", strings.Join(setParts, ", "))
	_, err := db.ExecContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update service.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{"status": "updated"},
		"meta": map[string]string{"request_id": "merchant-update-service"},
	})
}

func merchantDeleteService(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "manage")
	if !ok {
		return
	}
	srvID := r.PathValue("id")
	_, err := db.ExecContext(r.Context(), `DELETE FROM services WHERE id = $1 AND business_id = $2`, srvID, bizID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to delete service.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{"status": "deleted"},
		"meta": map[string]string{"request_id": "merchant-delete-service"},
	})
}

func merchantGetOperatingHours(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "view")
	if !ok {
		return
	}
	rows, err := db.QueryxContext(r.Context(), `
		SELECT weekday, opens_at, closes_at, is_closed
		FROM business_hours
		WHERE business_id = $1
		ORDER BY weekday ASC
	`, bizID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load business hours.")
		return
	}
	defer rows.Close()

	type hourItem struct {
		Weekday  int     `json:"weekday"`
		OpensAt  *string `json:"opens_at"`
		ClosesAt *string `json:"closes_at"`
		IsClosed bool    `json:"is_closed"`
	}
	var result []hourItem
	for rows.Next() {
		var h hourItem
		var op, cl sql.NullString
		if err := rows.Scan(&h.Weekday, &op, &cl, &h.IsClosed); err == nil {
			if op.Valid {
				h.OpensAt = &op.String
			}
			if cl.Valid {
				h.ClosesAt = &cl.String
			}
			result = append(result, h)
		}
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": result,
		"meta": map[string]string{"request_id": "merchant-hours"},
	})
}

func merchantUpdateOperatingHours(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "manage")
	if !ok {
		return
	}
	var req struct {
		Hours []struct {
			Weekday  int     `json:"weekday"`
			OpensAt  *string `json:"opens_at"`
			ClosesAt *string `json:"closes_at"`
			IsClosed bool    `json:"is_closed"`
		} `json:"hours"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid hours payload.")
		return
	}
	if len(req.Hours) == 0 || len(req.Hours) > 7 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Provide one to seven operating-hour entries.")
		return
	}
	seenWeekdays := make(map[int]bool, len(req.Hours))
	for _, h := range req.Hours {
		if h.Weekday < 0 || h.Weekday > 6 || seenWeekdays[h.Weekday] {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Weekdays must be unique values from 0 through 6.")
			return
		}
		seenWeekdays[h.Weekday] = true
		if h.IsClosed {
			continue
		}
		if h.OpensAt == nil || h.ClosesAt == nil || !validBusinessTime(*h.OpensAt) || !validBusinessTime(*h.ClosesAt) || *h.OpensAt == *h.ClosesAt {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Open days require valid, different opening and closing times.")
			return
		}
	}

	tx, err := db.BeginTxx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Database transaction error.")
		return
	}
	defer tx.Rollback()

	for _, h := range req.Hours {
		// If closed, opens_at and closes_at can be null or default
		var op, cl interface{}
		if h.OpensAt != nil && *h.OpensAt != "" {
			op = *h.OpensAt
		}
		if h.ClosesAt != nil && *h.ClosesAt != "" {
			cl = *h.ClosesAt
		}
		_, err := tx.ExecContext(r.Context(), `
			INSERT INTO business_hours (business_id, weekday, opens_at, closes_at, is_closed)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (business_id, weekday)
			DO UPDATE SET opens_at = EXCLUDED.opens_at, closes_at = EXCLUDED.closes_at, is_closed = EXCLUDED.is_closed
		`, bizID, h.Weekday, op, cl, h.IsClosed)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to save hours.")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Transaction commit error.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{"status": "updated"},
		"meta": map[string]string{"request_id": "merchant-update-hours"},
	})
}

func merchantGetCoverage(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	var bizID, name, address, locality, city string
	var lat, lon sql.NullFloat64
	requestedBizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "view")
	if !ok {
		return
	}
	err := db.QueryRowxContext(r.Context(), `
		SELECT id, name, address_text, COALESCE(locality, ''), COALESCE(city, ''),
		       ST_Y(location::geometry) as latitude, ST_X(location::geometry) as longitude
		FROM businesses
		WHERE id = $1 AND status != 'deleted'
	`, requestedBizID).Scan(&bizID, &name, &address, &locality, &city, &lat, &lon)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Business profile not found: "+err.Error())
		return
	}

	var serviceRadiusM int = 5000
	var acceptsRequests bool = true
	var expYears sql.NullInt32
	var desc sql.NullString
	_ = db.QueryRowxContext(r.Context(), `
		SELECT service_radius_m, accepts_requests, experience_years, service_description
		FROM professional_profiles
		WHERE business_id = $1
	`, bizID).Scan(&serviceRadiusM, &acceptsRequests, &expYears, &desc)

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"business_id":         bizID,
			"business_name":       name,
			"address_line1":       address,
			"locality":            locality,
			"city":                city,
			"latitude":            lat.Float64,
			"longitude":           lon.Float64,
			"service_radius_m":    serviceRadiusM,
			"accepts_requests":    acceptsRequests,
			"experience_years":    expYears.Int32,
			"service_description": desc.String,
		},
		"meta": map[string]string{"request_id": "merchant-coverage"},
	})
}

func merchantUpdateCoverage(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID, ok := merchantWorkspaceBusiness(w, r, db, userID, "manage")
	if !ok {
		return
	}
	var req struct {
		ServiceRadiusM     int     `json:"service_radius_m"`
		AcceptsRequests    bool    `json:"accepts_requests"`
		ExperienceYears    *int    `json:"experience_years"`
		ServiceDescription *string `json:"service_description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid coverage payload.")
		return
	}
	if req.ServiceRadiusM < 100 {
		req.ServiceRadiusM = 100
	}
	if req.ServiceRadiusM > 100000 {
		req.ServiceRadiusM = 100000
	}

	_, err := db.ExecContext(r.Context(), `
		INSERT INTO professional_profiles (business_id, service_radius_m, accepts_requests, experience_years, service_description, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (business_id)
		DO UPDATE SET
			service_radius_m = EXCLUDED.service_radius_m,
			accepts_requests = EXCLUDED.accepts_requests,
			experience_years = COALESCE(EXCLUDED.experience_years, professional_profiles.experience_years),
			service_description = COALESCE(EXCLUDED.service_description, professional_profiles.service_description),
			updated_at = now()
	`, bizID, req.ServiceRadiusM, req.AcceptsRequests, req.ExperienceYears, req.ServiceDescription)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update coverage: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{"status": "updated"},
		"meta": map[string]string{"request_id": "merchant-update-coverage"},
	})
}

// ---------------------------------------------------------------
// Merchant Team & Staff Multi-User Access Handlers
// ---------------------------------------------------------------

type memberItem struct {
	ID          string    `json:"id" db:"id"`
	BusinessID  string    `json:"business_id" db:"business_id"`
	UserID      string    `json:"user_id" db:"user_id"`
	DisplayName string    `json:"display_name" db:"display_name"`
	PhoneE164   string    `json:"phone_e164" db:"phone_e164"`
	Role        string    `json:"role" db:"role"`
	Status      string    `json:"status" db:"status"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
}

func resolveMerchantBusiness(ctx context.Context, db *database.DB, userID string, explicitBizID string) (string, string, error) {
	if explicitBizID != "" {
		var role string
		err := db.QueryRowxContext(ctx, `
			SELECT role FROM business_members 
			WHERE business_id = $1 AND user_id = $2 AND status = 'active'
		`, explicitBizID, userID).Scan(&role)
		if err == nil {
			return explicitBizID, role, nil
		}
		var ownerID string
		err = db.QueryRowxContext(ctx, `
			SELECT owner_user_id FROM businesses WHERE id = $1 AND status != 'deleted'
		`, explicitBizID).Scan(&ownerID)
		if err == nil && ownerID == userID {
			return explicitBizID, "owner", nil
		}
		return "", "", errors.New("forbidden: not a member of this business")
	}

	var bizID, role string
	err := db.QueryRowxContext(ctx, `
		SELECT bm.business_id, bm.role
		FROM business_members bm
		JOIN businesses b ON bm.business_id = b.id
		WHERE bm.user_id = $1 AND bm.status = 'active' AND b.status != 'deleted'
		ORDER BY CASE bm.role WHEN 'owner' THEN 1 WHEN 'manager' THEN 2 ELSE 3 END, bm.created_at ASC
		LIMIT 1
	`, userID).Scan(&bizID, &role)
	if err == nil {
		return bizID, role, nil
	}

	err = db.QueryRowxContext(ctx, `
		SELECT id, 'owner' FROM businesses WHERE owner_user_id = $1 AND status != 'deleted' LIMIT 1
	`, userID).Scan(&bizID, &role)
	return bizID, role, err
}

// merchantWorkspaceBusiness applies a capability check after resolving the
// requested business from the authenticated owner/member relationship.
func merchantWorkspaceBusiness(w http.ResponseWriter, r *http.Request, db *database.DB, userID, capability string) (string, bool) {
	return authorizeMerchantBusiness(w, r, db, userID, r.URL.Query().Get("business_id"), capability)
}

func authorizeMerchantBusiness(w http.ResponseWriter, r *http.Request, db *database.DB, userID, businessID, capability string) (string, bool) {
	bizID, role, err := resolveMerchantBusiness(r.Context(), db, userID, businessID)
	if err != nil {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this business.")
		return "", false
	}
	allowed := true
	switch capability {
	case "manage":
		allowed = role == "owner" || role == "manager"
	case "owner":
		allowed = role == "owner"
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Your business role cannot perform this action.")
		return "", false
	}
	return bizID, true
}

func merchantListMembers(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID := r.PathValue("id")
	bizID, _, err := resolveMerchantBusiness(r.Context(), db, userID, bizID)
	if err != nil {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to manage this business.")
		return
	}

	rows, err := db.QueryxContext(r.Context(), `
		SELECT bm.id, bm.business_id, bm.user_id, COALESCE(u.display_name, '') AS display_name,
		       u.phone_e164, bm.role, bm.status, bm.created_at
		FROM business_members bm
		JOIN users u ON bm.user_id = u.id
		WHERE bm.business_id = $1 AND bm.status != 'revoked'
		ORDER BY CASE bm.role WHEN 'owner' THEN 1 WHEN 'manager' THEN 2 ELSE 3 END, bm.created_at ASC
	`, bizID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to query team members: "+err.Error())
		return
	}
	defer rows.Close()

	var members []memberItem
	for rows.Next() {
		var m memberItem
		if err := rows.StructScan(&m); err == nil {
			members = append(members, m)
		}
	}
	if members == nil {
		members = []memberItem{}
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"business_id": bizID,
			"members":     members,
		},
		"meta": map[string]string{"request_id": "merchant-members-list"},
	})
}

func merchantAddMember(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID := r.PathValue("id")
	bizID, callerRole, err := resolveMerchantBusiness(r.Context(), db, userID, bizID)
	if err != nil || callerRole != "owner" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only store owners can invite or add team members.")
		return
	}

	var req struct {
		PhoneE164   string `json:"phone_e164"`
		Role        string `json:"role"`
		DisplayName string `json:"display_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid member payload.")
		return
	}

	req.PhoneE164 = strings.TrimSpace(req.PhoneE164)
	if req.PhoneE164 == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Phone number is required.")
		return
	}
	if !strings.HasPrefix(req.PhoneE164, "+") {
		req.PhoneE164 = "+91" + req.PhoneE164
	}

	req.Role = strings.ToLower(strings.TrimSpace(req.Role))
	if req.Role != "manager" && req.Role != "staff" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Role must be 'manager' or 'staff'.")
		return
	}

	var targetUserID string
	err = db.QueryRowxContext(r.Context(), `SELECT id FROM users WHERE phone_e164 = $1`, req.PhoneE164).Scan(&targetUserID)
	if err != nil {
		name := req.DisplayName
		if name == "" {
			name = "Team Member (" + req.PhoneE164 + ")"
		}
		err = db.QueryRowxContext(r.Context(), `
			INSERT INTO users (phone_e164, display_name, status, preferred_language)
			VALUES ($1, $2, 'active', 'en')
			RETURNING id
		`, req.PhoneE164, name).Scan(&targetUserID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create user account: "+err.Error())
			return
		}
	} else if req.DisplayName != "" {
		_, _ = db.ExecContext(r.Context(), `
			UPDATE users SET display_name = $1 WHERE id = $2 AND (display_name IS NULL OR display_name = '')
		`, req.DisplayName, targetUserID)
	}

	_, _ = db.ExecContext(r.Context(), `
		INSERT INTO user_roles (user_id, role) VALUES ($1, 'merchant') ON CONFLICT DO NOTHING
	`, targetUserID)

	var memberID string
	err = db.QueryRowxContext(r.Context(), `
		INSERT INTO business_members (business_id, user_id, role, status, invited_by, updated_at)
		VALUES ($1, $2, $3, 'active', $4, now())
		ON CONFLICT (business_id, user_id)
		DO UPDATE SET role = EXCLUDED.role, status = 'active', updated_at = now()
		RETURNING id
	`, bizID, targetUserID, req.Role, userID).Scan(&memberID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to assign membership: "+err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, envelope{
		"data": map[string]interface{}{
			"id":           memberID,
			"business_id":  bizID,
			"user_id":      targetUserID,
			"phone_e164":   req.PhoneE164,
			"display_name": req.DisplayName,
			"role":         req.Role,
			"status":       "active",
		},
		"meta": map[string]string{"request_id": "merchant-add-member"},
	})
}

func merchantRevokeMember(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	bizID := r.PathValue("id")
	targetUserID := r.PathValue("userId")
	if targetUserID == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "User ID required.")
		return
	}

	bizID, callerRole, err := resolveMerchantBusiness(r.Context(), db, userID, bizID)
	if err != nil || callerRole != "owner" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only store owners can revoke team members.")
		return
	}

	var ownerID string
	err = db.QueryRowxContext(r.Context(), `SELECT owner_user_id FROM businesses WHERE id = $1`, bizID).Scan(&ownerID)
	if err == nil && ownerID == targetUserID {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Cannot revoke the store owner.")
		return
	}

	res, err := db.ExecContext(r.Context(), `
		UPDATE business_members SET status = 'revoked', updated_at = now()
		WHERE business_id = $1 AND user_id = $2
	`, bizID, targetUserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to revoke member: "+err.Error())
		return
	}
	rowsAffected, _ := res.RowsAffected()
	if rowsAffected == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Member not found.")
		return
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{
			"status":  "revoked",
			"user_id": targetUserID,
		},
		"meta": map[string]string{"request_id": "merchant-revoke-member"},
	})
}

func merchantListCurrentMembers(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	merchantListMembers(authSvc, db, w, r, userID)
}

func merchantAddCurrentMember(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	merchantAddMember(authSvc, db, w, r, userID)
}

func merchantRevokeCurrentMember(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	merchantRevokeMember(authSvc, db, w, r, userID)
}

// ---------------------------------------------------------------
// Customer Service Requests & Unserved Demand Handlers
// ---------------------------------------------------------------

func handleCreateServiceRequest(notifHub *notifications.Hub) authedHandler {
	return func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, customerUserID string) {
		bizID := r.PathValue("id")
		if bizID == "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Business ID required.")
			return
		}

		// Verify business exists
		var bizName string
		var acceptsReq bool
		err := db.QueryRowxContext(r.Context(), `
			SELECT b.name, COALESCE(pp.accepts_requests, false)
			FROM businesses b
			LEFT JOIN professional_profiles pp ON pp.business_id = b.id
			WHERE b.id = $1 AND b.status = 'approved'
		`, bizID).Scan(&bizName, &acceptsReq)
		if err != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Business not found or not active.")
			return
		}
		if !acceptsReq {
			writeError(w, http.StatusConflict, "UNAVAILABLE", "This professional is not accepting requests.")
			return
		}

		var req struct {
			ServiceID      *string                `json:"service_id"`
			SlotID         *string                `json:"slot_id"`
			Description    string                 `json:"description"`
			RequestedFor   *string                `json:"requested_for"`
			CustomerName   string                 `json:"customer_name"`
			CustomerPhone  string                 `json:"customer_phone"`
			ProblemMedia   []string               `json:"problem_media_urls"`
			ServiceAddress map[string]interface{} `json:"service_address"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid payload.")
			return
		}
		if strings.TrimSpace(req.Description) == "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Description is required.")
			return
		}
		if len(req.Description) > 2000 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Description must be 2000 characters or fewer.")
			return
		}
		if len(req.ProblemMedia) > 6 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "At most 6 problem photos are allowed.")
			return
		}
		for _, u := range req.ProblemMedia {
			if len(u) > 500 {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Photo URL is too long.")
				return
			}
		}
		// Free-form preferred time (no slot): the customer date picker sends
		// requested_for without a persisted slot. Accept it when it is a
		// valid future timestamp; slot-backed bookings still reserve capacity.
		var freeFormRequestedFor *time.Time
		if req.RequestedFor != nil && strings.TrimSpace(*req.RequestedFor) != "" {
			parsed, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(*req.RequestedFor))
			if parseErr != nil {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "requested_for must be an RFC3339 timestamp.")
				return
			}
			if parsed.Before(time.Now().UTC()) {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "requested_for must be in the future.")
				return
			}
			freeFormRequestedFor = &parsed
		}
		if req.ServiceID != nil {
			var serviceExists bool
			_ = db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM services WHERE id=$1 AND business_id=$2 AND is_active=true)`, *req.ServiceID, bizID).Scan(&serviceExists)
			if !serviceExists {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Selected service does not belong to this business.")
				return
			}
		}

		// Customer identity comes exclusively from the verified bearer token.
		// Do not accept a caller-supplied phone number or create accounts from a booking request.

		problemMediaJSON, err := json.Marshal(req.ProblemMedia)
		if err != nil {
			problemMediaJSON = []byte("[]")
		}
		var serviceAddressJSON interface{}
		if req.ServiceAddress != nil {
			if b, err := json.Marshal(req.ServiceAddress); err == nil {
				serviceAddressJSON = string(b)
			}
		}

		// Reserve an optional persisted slot and insert the request atomically.
		var reqID string
		var referenceCode string
		var createdAt time.Time
		var requestedFor interface{}
		err = db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
			if req.SlotID != nil {
				var startsAt, endsAt time.Time
				var capacity, booked int
				if err := tx.QueryRowx(`SELECT starts_at,ends_at,capacity,booked_count FROM availability_slots WHERE id=$1 AND business_id=$2 AND status='open' FOR UPDATE`, *req.SlotID, bizID).Scan(&startsAt, &endsAt, &capacity, &booked); err != nil {
					return errors.New("selected slot is unavailable")
				}
				if booked >= capacity || startsAt.Before(time.Now().UTC()) || !endsAt.After(startsAt) {
					return errors.New("selected slot is full or expired")
				}
				var closedDate bool
				if err := tx.Get(&closedDate, `SELECT EXISTS(SELECT 1 FROM availability_slots s JOIN businesses b ON b.id=s.business_id JOIN business_availability_exceptions e ON e.business_id=s.business_id AND e.local_date=(s.starts_at AT TIME ZONE b.time_zone)::date WHERE s.id=$1 AND e.is_closed=true)`, *req.SlotID); err != nil {
					return err
				}
				if closedDate {
					return errors.New("selected appointment date is closed")
				}
				result, err := tx.Exec(`UPDATE availability_slots SET booked_count=booked_count+1,updated_at=now() WHERE id=$1 AND business_id=$2 AND status='open' AND booked_count<capacity`, *req.SlotID, bizID)
				if err != nil {
					return err
				}
				if affected, _ := result.RowsAffected(); affected != 1 {
					return errors.New("selected slot is full or unavailable")
				}
				requestedFor = startsAt
			} else if freeFormRequestedFor != nil {
				requestedFor = *freeFormRequestedFor
			}
			// Readable reference preserving UUID primary key (Phase 8B Task 5).
			if err := tx.QueryRowx(`
				INSERT INTO service_requests (
					customer_user_id, business_id, service_id, slot_id, description, requested_for,
					status, created_at, updated_at, problem_media_urls, service_address, reference_code
				) VALUES ($1,$2,$3,$4,$5,$6,'requested',now(),now(),$7::jsonb,$8::jsonb,
					'AB-SVC-' || upper(substr(replace(gen_random_uuid()::text,'-',''),1,8))
				)
				RETURNING id, created_at, reference_code
			`, customerUserID, bizID, req.ServiceID, req.SlotID, req.Description, requestedFor,
				string(problemMediaJSON), serviceAddressJSON).Scan(&reqID, &createdAt, &referenceCode); err != nil {
				return err
			}
			_, err := tx.Exec(`INSERT INTO service_request_events(request_id,status,actor_user_id,created_at) VALUES($1,'requested',$2,$3)`, reqID, customerUserID, createdAt)
			return err
		})
		if err != nil {
			writeError(w, http.StatusConflict, "SLOT_UNAVAILABLE", "The requested appointment time is no longer available. Refresh availability and choose another time.")
			return
		}

		// Look up service name if present
		var svcName *string
		if req.ServiceID != nil {
			var sn string
			if err := db.QueryRowxContext(r.Context(), `SELECT name FROM services WHERE id = $1 AND business_id=$2`, *req.ServiceID, bizID).Scan(&sn); err == nil {
				svcName = &sn
			}
		}

		// Publish real-time booking event to SSE subscribers (Merchant workspace & audio alert)
		if notifHub != nil {
			notifHub.Publish(r.Context(), notifications.Event{
				Type:       "service_request.created",
				BusinessID: bizID,
				RequestID:  reqID,
				UserID:     customerUserID,
				Title:      "New Service Booking Request",
				Body:       fmt.Sprintf("New booking requested for %s: %s", bizName, req.Description),
				Payload: map[string]interface{}{
					"request_id":    reqID,
					"business_id":   bizID,
					"business_name": bizName,
					"service_id":    req.ServiceID,
					"service_name":  svcName,
					"description":   req.Description,
					"status":        "requested",
					"requested_for": requestedFor,
					"created_at":    createdAt.Format(time.RFC3339),
				},
			})
		}

		writeJSON(w, http.StatusCreated, envelope{
			"data": map[string]interface{}{
				"id":                 reqID,
				"reference_code":     referenceCode,
				"business_id":        bizID,
				"business_name":      bizName,
				"service_id":         req.ServiceID,
				"service_name":       svcName,
				"description":        req.Description,
				"requested_for":      requestedFor,
				"status":             "requested",
				"created_at":         createdAt.Format(time.RFC3339),
				"problem_media_urls": req.ProblemMedia,
			},
			"meta": map[string]string{"request_id": "create-service-request"},
		})
	}
}

func handleGetServiceRequest(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	reqID := r.PathValue("id")
	if reqID == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Request ID required.")
		return
	}

	var id, bizID, bizName, desc, status string
	var referenceCode string
	var svcID, svcName, requestedFor, slotID, phone, customerName *string
	var problemMedia, serviceAddress []byte
	var createdAt, updatedAt time.Time

	var customerUserID string
	err := db.QueryRowxContext(r.Context(), `
			SELECT sr.id, sr.business_id, b.name as business_name,
			       sr.service_id, s.name as service_name,
			       sr.description, sr.requested_for, sr.slot_id, sr.status,
			       u.display_name, u.phone_e164, sr.customer_user_id,
			       sr.created_at, sr.updated_at,
			       COALESCE(sr.reference_code, ''),
			       COALESCE(sr.problem_media_urls, '[]'::jsonb),
			       sr.service_address
			FROM service_requests sr
			JOIN businesses b ON b.id = sr.business_id
			JOIN users u ON u.id = sr.customer_user_id
			LEFT JOIN services s ON s.id = sr.service_id
			WHERE sr.id = $1
		`, reqID).Scan(&id, &bizID, &bizName, &svcID, &svcName, &desc, &requestedFor, &slotID,
		&status, &customerName, &phone, &customerUserID, &createdAt, &updatedAt,
		&referenceCode, &problemMedia, &serviceAddress)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Service request not found.")
		return
	}
	if customerUserID != userID && !hasBusinessMembership(r.Context(), db, userID, bizID) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this service request.")
		return
	}

	var problemMediaParsed interface{}
	if len(problemMedia) > 0 {
		_ = json.Unmarshal(problemMedia, &problemMediaParsed)
	}
	var serviceAddressParsed interface{}
	if len(serviceAddress) > 0 {
		_ = json.Unmarshal(serviceAddress, &serviceAddressParsed)
	}

	// Who proposed the latest reschedule (customer-initiated proposals do not
	// wait for the customer's own confirmation).
	var rescheduleInitiatedBy *string
	var lastRescheduleActor string
	if err := db.QueryRowxContext(r.Context(), `
		SELECT COALESCE(e.actor_user_id::text, '')
		FROM service_request_events e
		WHERE e.request_id = $1 AND e.status = 'rescheduled'
		ORDER BY e.created_at DESC
		LIMIT 1
	`, id).Scan(&lastRescheduleActor); err == nil && lastRescheduleActor != "" {
		if lastRescheduleActor == customerUserID {
			who := "customer"
			rescheduleInitiatedBy = &who
		} else {
			who := "merchant"
			rescheduleInitiatedBy = &who
		}
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"id":                      id,
			"reference_code":          referenceCode,
			"business_id":             bizID,
			"business_name":           bizName,
			"service_id":              svcID,
			"service_name":            svcName,
			"description":             desc,
			"requested_for":           requestedFor,
			"slot_id":                 slotID,
			"status":                  status,
			"customer_name":           customerName,
			"customer_phone":          phone,
			"problem_media_urls":      problemMediaParsed,
			"service_address":         serviceAddressParsed,
			"reschedule_initiated_by": rescheduleInitiatedBy,
			"created_at":              createdAt.Format(time.RFC3339),
			"updated_at":              updatedAt.Format(time.RFC3339),
		},
		"meta": map[string]string{"request_id": "get-service-request"},
	})
}

func handleCancelServiceRequest(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
	var cancelBody struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&cancelBody)
	reason := strings.TrimSpace(cancelBody.Reason)
	if len(reason) > 240 {
		reason = reason[:240]
	}
	tx, err := db.BeginTxx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not cancel request.")
		return
	}
	defer tx.Rollback()
	var slotID *string
	var status, ownerID string
	err = tx.QueryRowxContext(r.Context(), `SELECT customer_user_id, status, slot_id FROM service_requests WHERE id=$1 FOR UPDATE`, r.PathValue("id")).Scan(&ownerID, &status, &slotID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Service request not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not load request.")
		return
	}
	if ownerID != userID {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have access to this service request.")
		return
	}
	// Customer may cancel before on-site work begins (and after merchant reschedule).
	cancelable := map[string]bool{
		"requested": true, "accepted": true, "rescheduled": true, "scheduled": true,
		"professional_travelling": true, "arrived": true,
		"inspection_completed": true, "quotation_submitted": true,
		"quotation_approved": true, "quotation_rejected": true,
	}
	if !cancelable[status] {
		writeError(w, http.StatusConflict, "INVALID_STATE", "This request can no longer be cancelled by the customer.")
		return
	}
	status = "cancelled"
	if _, err = tx.ExecContext(r.Context(), `UPDATE service_requests SET status='cancelled', cancel_reason=$2, updated_at=NOW() WHERE id=$1`, r.PathValue("id"), reason); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not cancel request.")
		return
	}
	if slotID != nil {
		if _, err = tx.ExecContext(r.Context(), `UPDATE availability_slots SET booked_count = GREATEST(booked_count - 1, 0), updated_at = NOW() WHERE id = $1`, *slotID); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not release booking slot.")
			return
		}
	}
	if _, err = tx.ExecContext(r.Context(), `INSERT INTO service_request_events (request_id, status, actor_user_id) VALUES ($1, 'cancelled', $2)`, r.PathValue("id"), userID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not record cancellation.")
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not cancel request.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{"data": map[string]interface{}{"id": r.PathValue("id"), "status": status, "cancel_reason": reason}})
}

func handleListCustomerRequests(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, customerUserID string) {
	type reqItem struct {
		ID                  string  `json:"id"`
		BusinessID          string  `json:"business_id"`
		BusinessName        string  `json:"business_name"`
		ServiceName         *string `json:"service_name"`
		Description         string  `json:"description"`
		RequestedFor        *string `json:"requested_for"`
		SlotID              *string `json:"slot_id"`
		Status              string  `json:"status"`
		ReferenceCode       string  `json:"reference_code"`
		QuotationTotalMinor int64   `json:"quotation_total_minor"`
		CreatedAt           string  `json:"created_at"`
	}

	var requests []reqItem
	var rows *sqlx.Rows
	var err error

	rows, err = db.QueryxContext(r.Context(), `
				SELECT sr.id, sr.business_id, b.name as business_name, s.name as service_name,
				       sr.description, sr.requested_for, sr.slot_id, sr.status, sr.created_at,
				       COALESCE(sr.reference_code, ''),
				       COALESCE((
				         SELECT q.total_minor FROM service_quotations q
				         WHERE q.request_id = sr.id AND q.status = 'approved'
				         ORDER BY q.version DESC LIMIT 1
				       ), (
				         SELECT q.total_minor FROM service_quotations q
				         WHERE q.request_id = sr.id AND q.status = 'submitted'
				         ORDER BY q.version DESC LIMIT 1
				       ), 0)
				FROM service_requests sr
				JOIN businesses b ON b.id = sr.business_id
				LEFT JOIN services s ON s.id = sr.service_id
				WHERE sr.customer_user_id = $1
				ORDER BY sr.created_at DESC
				LIMIT 50
			`, customerUserID)

	if err == nil && rows != nil {
		for rows.Next() {
			var item reqItem
			var createdAt time.Time
			_ = rows.Scan(&item.ID, &item.BusinessID, &item.BusinessName, &item.ServiceName,
				&item.Description, &item.RequestedFor, &item.SlotID, &item.Status, &createdAt,
				&item.ReferenceCode, &item.QuotationTotalMinor)
			item.CreatedAt = createdAt.Format(time.RFC3339)
			requests = append(requests, item)
		}
		rows.Close()
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]interface{}{
			"requests": requests,
		},
		"meta": map[string]string{"request_id": "customer-requests"},
	})
}

func handleRecordUnservedLocation(authSvc *auth.Service, db *database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query             string   `json:"query"`
			Locality          string   `json:"locality"`
			City              string   `json:"city"`
			Latitude          *float64 `json:"latitude"`
			Longitude         *float64 `json:"longitude"`
			NotificationPhone string   `json:"notification_phone"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid payload.")
			return
		}
		if strings.TrimSpace(req.City) == "" {
			req.City = "Odisha"
		}

		var uid *string
		token := auth.AccessTokenFromRequest(r)
		if token != "" {
			if claims, err := jwtParse(token, authSvc); err == nil {
				uid = &claims.Subject
			}
		}

		var id string
		err := db.QueryRowxContext(r.Context(), `
			INSERT INTO unserved_location_demand (user_id, query, locality, city, latitude, longitude, notification_phone, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, now())
			RETURNING id
		`, uid, req.Query, req.Locality, req.City, req.Latitude, req.Longitude, req.NotificationPhone).Scan(&id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to record location demand: "+err.Error())
			return
		}

		writeJSON(w, http.StatusCreated, envelope{
			"data": map[string]interface{}{
				"id":      id,
				"status":  "recorded",
				"message": "We have recorded your location interest. Abashyaka is expanding here soon!",
			},
			"meta": map[string]string{"request_id": "unserved-location-recorded"},
		})
	}
}

func handleListUnservedLocations(db *database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		type CityStat struct {
			City         string `json:"city"`
			SearchCount  int    `json:"search_count"`
			LastSearched string `json:"last_searched"`
		}
		var stats []CityStat
		rows, err := db.QueryxContext(r.Context(), `
			SELECT city, COUNT(*) as cnt, MAX(created_at) as last_seen
			FROM unserved_location_demand
			GROUP BY city
			ORDER BY cnt DESC
			LIMIT 20
		`)
		if err == nil {
			for rows.Next() {
				var cs CityStat
				var lastSeen time.Time
				_ = rows.Scan(&cs.City, &cs.SearchCount, &lastSeen)
				cs.LastSearched = lastSeen.Format(time.RFC3339)
				stats = append(stats, cs)
			}
			rows.Close()
		}

		writeJSON(w, http.StatusOK, envelope{
			"data": map[string]interface{}{
				"demand_by_city": stats,
			},
			"meta": map[string]string{"request_id": "admin-unserved-locations"},
		})
	}
}

type authedHandler func(authSvc *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string)

func hasBusinessMembership(ctx context.Context, db *database.DB, userID, businessID string) bool {
	var allowed bool
	_ = db.QueryRowxContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM business_members
			WHERE business_id = $1 AND user_id = $2 AND status = 'active'
			UNION
			SELECT 1 FROM businesses WHERE id = $1 AND owner_user_id = $2 AND status != 'deleted'
		)
	`, businessID, userID).Scan(&allowed)
	return allowed
}

func authorizeNotificationScope(ctx context.Context, db *database.DB, userID, businessID, requestedUserID string) bool {
	if businessID == "" && requestedUserID == "" {
		return true
	}
	if requestedUserID != "" && requestedUserID != userID {
		return false
	}
	return businessID == "" || hasBusinessMembership(ctx, db, userID, businessID)
}

func authorizeEventSubscription(ctx context.Context, db *database.DB, r *http.Request, userID string) bool {
	businessID := r.URL.Query().Get("business_id")
	requestID := r.URL.Query().Get("request_id")
	orderID := r.URL.Query().Get("order_id")
	requestedUserID := r.URL.Query().Get("user_id")
	if orderID != "" {
		// An order-scoped stream must not be broadened by combining it with a
		// business, booking, or whole-user filter.
		if businessID != "" || requestID != "" || requestedUserID != "" {
			return false
		}
		var allowed bool
		err := db.GetContext(ctx, &allowed, `SELECT EXISTS(SELECT 1 FROM customer_orders WHERE id=$1 AND customer_user_id=$2)`, orderID, userID)
		return err == nil && allowed
	}
	if requestedUserID != "" && requestedUserID != userID {
		return false
	}
	if businessID != "" && !hasBusinessMembership(ctx, db, userID, businessID) {
		return false
	}
	if requestID != "" {
		var customerID, requestBusinessID string
		err := db.QueryRowxContext(ctx, `SELECT customer_user_id, business_id FROM service_requests WHERE id = $1`, requestID).Scan(&customerID, &requestBusinessID)
		if err != nil || (customerID != userID && !hasBusinessMembership(ctx, db, userID, requestBusinessID)) {
			return false
		}
	}
	return businessID != "" || requestID != "" || requestedUserID != ""
}

type merchantWebSessionKey struct{}

func isMerchantWebRequest(r *http.Request) bool {
	scoped, _ := r.Context().Value(merchantWebSessionKey{}).(bool)
	return scoped
}

func requireAuth(authSvc *auth.Service, next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := auth.AccessTokenFromRequest(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing bearer token.")
			return
		}
		claims, err := authSvc.ValidateMerchantRequest(r, token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "INVALID_TOKEN", "Invalid or expired token: "+err.Error())
			return
		}
		if auth.IsMerchantWebSession(claims) {
			r = r.WithContext(context.WithValue(r.Context(), merchantWebSessionKey{}, true))
		}
		next(authSvc, authSvc.DB(), w, r, claims.Subject)
	}
}

// requireRider checks current database entitlement and approval on every
// request, so an unexpired JWT cannot preserve access after suspension.
func requireRider(authSvc *auth.Service, riderSvc *riders.Service, next authedHandler) http.HandlerFunc {
	return requireAuth(authSvc, func(a *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		if riderSvc == nil || !riderSvc.CanUseRider(r.Context(), userID) {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Approved active rider access is required.")
			return
		}
		next(a, db, w, r, userID)
	})
}

func requireAdmin(authSvc *auth.Service, next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := auth.AccessTokenFromRequest(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing bearer token.")
			return
		}
		claims, err := jwtParse(token, authSvc)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "INVALID_TOKEN", "Invalid or expired token: "+err.Error())
			return
		}
		var isAdmin bool
		err = authSvc.DB().QueryRowContext(r.Context(), `
			SELECT EXISTS(SELECT 1 FROM user_roles WHERE user_id = $1 AND role = 'admin')
		`, claims.Subject).Scan(&isAdmin)
		if err != nil || !isAdmin {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Administrative privilege required.")
			return
		}
		next(authSvc, authSvc.DB(), w, r, claims.Subject)
	}
}

// requireDeliveryOperator confines recovery and final-return authority to the
// primary superadmin or admins explicitly granted delivery_operator by the
// existing root-protected user-access workflow.
func requireDeliveryOperator(authSvc *auth.Service, next authedHandler) http.HandlerFunc {
	return requireAdmin(authSvc, func(a *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		var allowed bool
		err := db.QueryRowContext(r.Context(), `SELECT EXISTS(
			SELECT 1 FROM users u WHERE u.id=$1 AND u.status='active' AND u.phone_e164='+910000000000'
			UNION ALL
			SELECT 1 FROM users u
			JOIN user_roles admin_role ON admin_role.user_id=u.id AND admin_role.role='admin'
			JOIN user_roles recovery_role ON recovery_role.user_id=u.id AND recovery_role.role='delivery_operator'
			WHERE u.id=$1 AND u.status='active'
		)`, userID).Scan(&allowed)
		if err != nil || !allowed {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Delivery operator permission is required.")
			return
		}
		next(a, db, w, r, userID)
	})
}

// requirePrimarySuperadmin protects high-impact platform role changes from
// other administrator accounts while retaining the normal OTP/JWT session.
func requirePrimarySuperadmin(authSvc *auth.Service, next authedHandler) http.HandlerFunc {
	return requireAdmin(authSvc, func(a *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, userID string) {
		var phone string
		if err := db.QueryRowContext(r.Context(), `SELECT phone_e164 FROM users WHERE id=$1 AND status='active'`, userID).Scan(&phone); err != nil || phone != "+910000000000" {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Primary superadmin access is required to change platform roles.")
			return
		}
		next(a, db, w, r, userID)
	})
}

func jwtParse(token string, authSvc *auth.Service) (*jwt.RegisteredClaims, error) {
	return authSvc.ValidateAccessToken(context.Background(), token)
}

type envelope map[string]interface{}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func nullableStringValue(value sql.NullString) interface{} {
	if !value.Valid {
		return nil
	}
	return value.String
}

func validStockStatus(value string) bool {
	switch value {
	case "unknown", "in_stock", "out_of_stock", "limited":
		return true
	default:
		return false
	}
}

func validProductInput(name string, price *float64, stockStatus string) bool {
	name = strings.TrimSpace(name)
	return len(name) >= 2 && len(name) <= 100 && (price == nil || (*price >= 0 && *price <= 9999999999.99)) && validStockStatus(stockStatus)
}

func validInventoryInput(mode string, quantity *int) bool {
	if mode == "untracked" {
		return quantity == nil
	}
	return mode == "finite" && quantity != nil && *quantity >= 0 && *quantity <= 1000000
}

func validBusinessTime(value string) bool {
	for _, layout := range []string{"15:04", "15:04:05"} {
		if parsed, err := time.Parse(layout, value); err == nil && parsed.Format(layout) == value {
			return true
		}
	}
	return false
}

func writeError(w http.ResponseWriter, code int, errCode, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"error": map[string]interface{}{
			"code":       errCode,
			"message":    message,
			"request_id": "err",
		},
	})
}

var _ = os.Getenv

type transportHubNotifier struct {
	hub *notifications.Hub
}

func (n transportHubNotifier) NotifyUser(ctx context.Context, userID, title, body string, data map[string]string) {
	if n.hub == nil || userID == "" {
		return
	}
	payload := make(map[string]interface{}, len(data))
	for k, v := range data {
		payload[k] = v
	}
	n.hub.Publish(ctx, notifications.Event{
		Type:      data["type"],
		UserID:    userID,
		Title:     title,
		Body:      body,
		Payload:   payload,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		SendFCM:   true,
	})
}
