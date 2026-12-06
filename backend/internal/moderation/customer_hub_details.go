package moderation

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
)

func (s *Service) writeCustomerHubDetail(w http.ResponseWriter, r *http.Request, query string, args ...any) {
	var row json.RawMessage
	err := s.db.GetContext(r.Context(), &row, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Customer or order not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load Customer Hub details.")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, envelope{"data": row})
}

func (s *Service) AdminCustomerHubProfile(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid customer ID.")
		return
	}
	s.writeCustomerHubDetail(w, r, `
		SELECT jsonb_build_object('id',u.id,'name',u.display_name,'phone',u.phone_e164,'email',u.email,
			'status',u.status,'language',u.preferred_language,'created_at',u.created_at,'updated_at',u.updated_at,
			'active_orders',(SELECT count(*) FROM customer_orders o WHERE o.customer_user_id=u.id AND `+customerHubActiveOrder+`),
			'open_service_requests',(SELECT count(*) FROM service_requests r WHERE r.customer_user_id=u.id AND `+customerHubOpenService+`),
			'open_reports',(SELECT count(*) FROM reports p WHERE p.reporter_user_id=u.id AND `+customerHubOpenReport+`),
			'latest_activity',(SELECT jsonb_build_object('section',a.section,'at',a.at) FROM (
				SELECT 'orders' AS section,max(o.updated_at) AS at FROM customer_orders o WHERE o.customer_user_id=u.id
				UNION ALL SELECT 'service-requests',max(r.updated_at) FROM service_requests r WHERE r.customer_user_id=u.id
				UNION ALL SELECT 'reports',max(COALESCE(p.resolved_at,p.created_at)) FROM reports p WHERE p.reporter_user_id=u.id
				UNION ALL SELECT 'saved-businesses',max(f.created_at) FROM favorites f WHERE f.user_id=u.id
				UNION ALL SELECT 'searches',max(d.created_at) FROM unserved_location_demand d WHERE d.user_id=u.id
				UNION ALL SELECT 'addresses',max(a.updated_at) FROM customer_addresses a WHERE a.customer_user_id=u.id
			) a WHERE a.at IS NOT NULL ORDER BY a.at DESC,a.section LIMIT 1))
		FROM users u JOIN user_roles ur ON ur.user_id=u.id AND ur.role='customer'
		WHERE u.id=$1`, id)
}

const customerHubOrderScope = `
	WHERE o.customer_user_id=$1 AND o.id=$2
	  AND EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id=o.customer_user_id AND ur.role='customer')`

func (s *Service) AdminCustomerHubOrder(w http.ResponseWriter, r *http.Request) {
	customer, order, valid := customerHubOrderIDs(w, r)
	if !valid {
		return
	}
	s.writeCustomerHubDetail(w, r, `
		SELECT jsonb_build_object('id',o.id,'reference',o.reference_code,'business',b.name,
			'status',o.status,'type',o.order_type,'created_at',o.created_at,
			'events',COALESCE((SELECT jsonb_agg(to_jsonb(e) ORDER BY e.created_at DESC,e.id DESC) FROM (
				SELECT id,status,event_kind,created_at FROM customer_order_status_events WHERE order_id=o.id
				ORDER BY created_at DESC,id DESC LIMIT 100
			) e),'[]'::jsonb))
		FROM customer_orders o JOIN businesses b ON b.id=o.business_id`+customerHubOrderScope, customer, order)
}

// AdminCustomerHubDelivery is mounted behind the delivery operator permission.
// Only operational event labels and timestamps are exposed.
func (s *Service) AdminCustomerHubDelivery(w http.ResponseWriter, r *http.Request) {
	customer, order, valid := customerHubOrderIDs(w, r)
	if !valid {
		return
	}
	s.writeCustomerHubDetail(w, r, `
		SELECT CASE WHEN j.id IS NULL THEN 'null'::jsonb ELSE jsonb_build_object(
			'state',j.state,'execution_state',j.execution_state,
			'events',COALESCE((SELECT jsonb_agg(to_jsonb(e) ORDER BY e.created_at DESC,e.id DESC) FROM (
				SELECT id,event_type,to_state,created_at FROM delivery_execution_events WHERE job_id=j.id
				ORDER BY created_at DESC,id DESC LIMIT 100
			) e),'[]'::jsonb),
			'exceptions',COALESCE((SELECT jsonb_agg(to_jsonb(x) ORDER BY x.created_at DESC,x.id DESC) FROM (
				SELECT id,exception_type,state,created_at,resolved_at FROM delivery_exceptions WHERE job_id=j.id
				ORDER BY created_at DESC,id DESC LIMIT 100
			) x),'[]'::jsonb),
			'return_receipt',(SELECT jsonb_build_object('received_at',rr.received_at,
				'inventory_disposition',rr.inventory_disposition,'finalized_at',rr.finalized_at)
				FROM delivery_return_receipts rr WHERE rr.job_id=j.id)) END
		FROM customer_orders o LEFT JOIN delivery_jobs j ON j.order_id=o.id`+customerHubOrderScope, customer, order)
}

func customerHubOrderIDs(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	customer, customerErr := uuid.Parse(r.PathValue("id"))
	order, orderErr := uuid.Parse(r.PathValue("orderId"))
	if customerErr != nil || orderErr != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid customer or order ID.")
		return customer, order, false
	}
	return customer, order, true
}
