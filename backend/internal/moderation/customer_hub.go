package moderation

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const customerHubPageSize = 25

func customerHubOffset(r *http.Request) (int, bool) {
	value := r.URL.Query().Get("offset")
	if value == "" {
		return 0, true
	}
	offset, err := strconv.Atoi(value)
	return offset, err == nil && offset >= 0 && offset <= 1_000_000
}

func (s *Service) writeCustomerHubPage(w http.ResponseWriter, r *http.Request, query, filter string, offset int, extra ...any) {
	rows := []json.RawMessage{}
	args := append([]any{filter, customerHubPageSize + 1, offset}, extra...)
	if err := s.db.SelectContext(r.Context(), &rows, query, args...); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load Customer Hub records.")
		return
	}
	hasMore := len(rows) > customerHubPageSize && offset+customerHubPageSize <= 1_000_000
	if len(rows) > customerHubPageSize {
		rows = rows[:customerHubPageSize]
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, envelope{"data": rows, "meta": map[string]any{"offset": offset, "limit": customerHubPageSize, "has_more": hasMore}})
}

// AdminCustomerHub lists registered customer accounts, including multi-role accounts.
func (s *Service) AdminCustomerHub(w http.ResponseWriter, r *http.Request) {
	rawSearch := r.Header.Get("X-Admin-Customer-Search")
	search, decodeErr := url.PathUnescape(rawSearch)
	search = strings.TrimSpace(search)
	offset, valid := customerHubOffset(r)
	if !valid || len(rawSearch) > 1440 || decodeErr != nil || !utf8.ValidString(search) || utf8.RuneCountInString(search) > 120 || strings.ContainsRune(search, 0) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid search or page offset.")
		return
	}
	s.writeCustomerHubPage(w, r, `
		SELECT jsonb_build_object('id',u.id,'name',u.display_name,'phone',u.phone_e164,'email',u.email,
			'status',u.status,'language',u.preferred_language,'created_at',u.created_at,'updated_at',u.updated_at)
		FROM users u JOIN user_roles ur ON ur.user_id=u.id AND ur.role='customer'
		WHERE $1='' OR strpos(lower(COALESCE(u.display_name,'')),lower($1))>0
			OR strpos(lower(COALESCE(u.email,'')),lower($1))>0
			OR strpos(u.phone_e164,$1)>0 OR u.id::text=lower($1)
		ORDER BY u.created_at DESC,u.id DESC LIMIT $2 OFFSET $3`, search, offset)
}

const customerHubActiveOrder = `o.status IN ('placed','accepted','confirmed','preparing','ready_for_pickup','out_for_delivery')`
const customerHubOpenService = `r.status IN ('requested','accepted','in_progress','rescheduled')`
const customerHubOpenReport = `p.status='open'`

var customerHubStatuses = map[string][]string{
	"orders":           {"placed", "accepted", "confirmed", "preparing", "ready_for_pickup", "out_for_delivery", "delivered", "completed", "rejected", "cancelled", "returned"},
	"service-requests": {"requested", "accepted", "in_progress", "rescheduled", "completed", "declined", "cancelled"},
	"reports":          {"open", "action_taken", "dismissed"},
}

var customerHubSections = map[string]string{
	"orders": `
		SELECT jsonb_build_object('id',o.id,'reference',o.reference_code,'business',b.name,'type',o.order_type,
			'status',o.status,'fulfillment',o.fulfillment_type,'payment_method',o.payment_method,
			'payment_status',o.payment_status,'total',o.grand_total,'currency',trim(o.currency),
			'reserved_for',o.reservation_at,'created_at',o.created_at,
			'items',COALESCE((SELECT jsonb_agg(jsonb_build_object('name',i.name,'variant',i.variant,
				'quantity',i.quantity,'unit_price',i.unit_price) ORDER BY i.name,i.variant,i.id)
			FROM (
				SELECT product_id AS id,product_name AS name,'' AS variant,quantity,unit_price
				FROM customer_order_items WHERE order_id=o.id
				UNION ALL
				SELECT variant_id,product_name,variant_name,quantity,unit_price_minor::numeric/100
				FROM platform_customer_order_items WHERE order_id=o.id
			) i),'[]'::jsonb))
		FROM customer_orders o JOIN businesses b ON b.id=o.business_id
		WHERE o.customer_user_id=$1 AND (NOT $4 OR ` + customerHubActiveOrder + `)
			AND ($5='' OR o.status=$5)
			AND ($6::timestamptz IS NULL OR o.created_at >= $6)
			AND ($7::timestamptz IS NULL OR o.created_at < $7)
		ORDER BY o.created_at DESC,o.id DESC LIMIT $2 OFFSET $3`,
	"service-requests": `
		SELECT jsonb_build_object('id',r.id,'business',b.name,'service',v.name,'description',r.description,
		  'status',r.status,'requested_for',r.requested_for,'created_at',r.created_at)
		FROM service_requests r JOIN businesses b ON b.id=r.business_id LEFT JOIN services v ON v.id=r.service_id
		WHERE r.customer_user_id=$1 AND (NOT $4 OR ` + customerHubOpenService + `)
			AND ($5='' OR r.status=$5)
			AND ($6::timestamptz IS NULL OR r.created_at >= $6)
			AND ($7::timestamptz IS NULL OR r.created_at < $7)
		ORDER BY r.created_at DESC,r.id DESC LIMIT $2 OFFSET $3`,
	"reports": `
		SELECT jsonb_build_object('id',p.id,'target_type',p.target_type,'reason',p.reason,'status',p.status,
			'created_at',p.created_at,'resolved_at',p.resolved_at,'resolution',p.resolution_reason)
		FROM reports p WHERE p.reporter_user_id=$1 AND (NOT $4 OR ` + customerHubOpenReport + `)
			AND ($5='' OR p.status=$5)
			AND ($6::timestamptz IS NULL OR p.created_at >= $6)
			AND ($7::timestamptz IS NULL OR p.created_at < $7)
		ORDER BY p.created_at DESC,p.id DESC LIMIT $2 OFFSET $3`,
	"saved-businesses": `
		SELECT jsonb_build_object('id',b.id,'business',b.name,'category',c.name,'locality',b.locality,'city',b.city,
		  'status',b.status,'created_at',f.created_at)
		FROM favorites f JOIN businesses b ON b.id=f.business_id LEFT JOIN categories c ON c.slug=b.category_slug
		WHERE f.user_id=$1 ORDER BY f.created_at DESC,f.business_id DESC LIMIT $2 OFFSET $3`,
	"searches": `
		SELECT jsonb_build_object('id',id,'query',query,'locality',locality,'city',city,'created_at',created_at)
		FROM unserved_location_demand WHERE user_id=$1 ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3`,
	"notifications": `
		SELECT jsonb_build_object('id',n.id,'title',n.title,'event_type',n.event_type,
			'is_read',n.is_read,'created_at',n.created_at,'order_reference',o.reference_code,'service_request_id',r.id::text)
		FROM (
			SELECT id,user_id,title,event_type,reference_id,payload,is_read,created_at
			FROM notifications WHERE user_id=$1 ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3
		) n
		LEFT JOIN customer_orders o ON o.customer_user_id=n.user_id AND o.id::text=(n.payload->>'order_id')
		LEFT JOIN service_requests r ON r.customer_user_id=n.user_id AND r.id::text=n.reference_id
		ORDER BY n.created_at DESC,n.id DESC`,
	"addresses": `
		SELECT jsonb_build_object('id',id,'label',label,'locality',locality,'city',city,'state',state,
			'postal_code',postal_code,'is_default',is_default,'updated_at',updated_at)
		FROM customer_addresses WHERE customer_user_id=$1 ORDER BY is_default DESC,updated_at DESC,id DESC LIMIT $2 OFFSET $3`,
}

// AdminCustomerHubRecords reads one section at a time for the selected customer.
func (s *Service) AdminCustomerHubRecords(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	offset, valid := customerHubOffset(r)
	section := r.PathValue("section")
	query, supported := customerHubSections[section]
	params := r.URL.Query()
	filter, status := params.Get("filter"), params.Get("status")
	startDate, endDate := params.Get("from"), params.Get("to")
	statuses, filterable := customerHubStatuses[section]
	from, until, validDates := adminDateRangeIST(startDate, endDate)
	if err != nil || !valid || !supported {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid customer, section, or page offset.")
		return
	}
	if !validDates || (filter != "" && filter != "open") ||
		(!filterable && (filter != "" || status != "" || startDate != "" || endDate != "")) ||
		(status != "" && !slices.Contains(statuses, status)) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid status or date filters for this Customer Hub section.")
		return
	}
	var exists bool
	err = s.db.GetContext(r.Context(), &exists, `SELECT EXISTS(SELECT 1 FROM user_roles WHERE user_id=$1 AND role='customer')`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load the customer.")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Customer not found.")
		return
	}
	if filterable {
		s.writeCustomerHubPage(w, r, query, id.String(), offset, filter == "open", status, from, until)
		return
	}
	s.writeCustomerHubPage(w, r, query, id.String(), offset)
}
