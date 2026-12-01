package moderation

import (
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var adminRecordCode = regexp.MustCompile(`^[A-Z][A-Z0-9-]{2,49}$`)
var adminSearchPhone = regexp.MustCompile(`^\+?[0-9]{8,15}$`)

type adminSearchResult struct {
	Kind      string    `db:"kind" json:"kind"`
	ID        string    `db:"id" json:"id"`
	Reference string    `db:"reference" json:"reference"`
	Label     string    `db:"label" json:"label"`
	Status    string    `db:"status" json:"status"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

func adminSearchTerms(input string) (code, phone string) {
	input = strings.TrimSpace(input)
	if len(input) > 50 {
		return "", ""
	}
	code = strings.ToUpper(input)
	if adminRecordCode.MatchString(code) {
		return code, ""
	}
	phone = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(input)
	if !adminSearchPhone.MatchString(phone) {
		return "", ""
	}
	if !strings.HasPrefix(phone, "+") {
		if len(phone) == 10 {
			phone = "91" + phone
		}
		phone = "+" + phone
	}
	return "", phone
}

// AdminSearch looks up exact identifiers without putting phone numbers in URL logs.
func (s *Service) AdminSearch(w http.ResponseWriter, r *http.Request) {
	term := strings.TrimSpace(r.Header.Get("X-Admin-Search"))
	code, phone := adminSearchTerms(term)
	var email, customerID string
	if id, err := uuid.Parse(term); err == nil {
		code = ""
		customerID = id.String()
	} else if len(term) <= 254 && strings.Contains(term, "@") {
		if address, err := mail.ParseAddress(term); err == nil && address.Address == term {
			email = strings.ToLower(term)
		}
	}
	if code == "" && phone == "" && email == "" && customerID == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Enter a record ID, complete phone number, email, or order reference.")
		return
	}
	results := []adminSearchResult{}
	err := s.db.SelectContext(r.Context(), &results, `
		WITH person AS (SELECT id FROM users WHERE phone_e164 = NULLIF($2, '')
			OR lower(email) = NULLIF($3, '') OR id = NULLIF($4, '')::uuid), matches AS (
		SELECT 'customer' AS kind, u.id::text, '' AS reference,
			COALESCE(NULLIF(u.display_name,''), 'Customer account') AS label, u.status, u.created_at
		FROM users u JOIN person p ON p.id=u.id
		WHERE EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id=u.id AND r.role='customer')
		UNION ALL
		SELECT 'rider' AS kind, p.id::text, p.rider_code AS reference, p.display_name AS label, p.status, p.created_at
		FROM rider_profiles p WHERE p.rider_code = NULLIF($1, '') OR p.user_id IN (SELECT id FROM person)
		UNION ALL
		SELECT 'merchant', b.id::text, b.merchant_code, b.name, b.status, b.created_at
		FROM businesses b WHERE b.merchant_code = NULLIF($1, '') OR b.owner_user_id IN (SELECT id FROM person)
			OR b.phone_e164 = NULLIF($2, '')
		UNION ALL
		SELECT 'executive', f.id::text, f.executive_code, f.display_name,
			CASE WHEN f.is_active THEN 'active' ELSE 'revoked' END, f.granted_at
		FROM field_executives f WHERE f.executive_code = NULLIF($1, '') OR f.user_id IN (SELECT id FROM person)
		UNION ALL
		SELECT 'order', o.id::text, COALESCE(o.reference_code, ''), b.name, o.status, o.created_at
		FROM customer_orders o JOIN businesses b ON b.id = o.business_id
		WHERE o.reference_code = NULLIF($1, '') OR o.customer_user_id IN (SELECT id FROM person)
		)
		SELECT * FROM matches
		ORDER BY CASE kind WHEN 'customer' THEN 0 WHEN 'order' THEN 2 ELSE 1 END, created_at DESC, kind, id
		LIMIT 30`, code, phone, email, customerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to search admin records.")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, envelope{"data": results})
}

type executivePerformanceRow struct {
	ID                string `db:"id" json:"id"`
	Code              string `db:"executive_code" json:"executive_code"`
	Name              string `db:"display_name" json:"display_name"`
	Active            bool   `db:"is_active" json:"is_active"`
	MerchantsPending  int64  `db:"merchants_pending" json:"merchants_pending"`
	MerchantsApproved int64  `db:"merchants_approved" json:"merchants_approved"`
	RidersPending     int64  `db:"riders_pending" json:"riders_pending"`
	RidersApproved    int64  `db:"riders_approved" json:"riders_approved"`
}

// adminDateRangeIST converts inclusive local dates to a half-open timestamp range.
func adminDateRangeIST(start, end string) (from, until *time.Time, valid bool) {
	ist := time.FixedZone("IST", 5*60*60+30*60)
	if start != "" {
		date, err := time.ParseInLocation(time.DateOnly, start, ist)
		if err != nil || date.Format(time.DateOnly) != start {
			return nil, nil, false
		}
		from = &date
	}
	if end != "" {
		date, err := time.ParseInLocation(time.DateOnly, end, ist)
		if err != nil || date.Format(time.DateOnly) != end {
			return nil, nil, false
		}
		nextDay := date.AddDate(0, 0, 1)
		until = &nextDay
	}
	return from, until, from == nil || until == nil || from.Before(*until)
}

// AdminExecutivePerformance reads current statuses for applications created in the selected period.
func (s *Service) AdminExecutivePerformance(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	from, until, valid := adminDateRangeIST(query.Get("from"), query.Get("to"))
	if !valid {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Enter a valid date range in YYYY-MM-DD format.")
		return
	}
	results := []executivePerformanceRow{}
	err := s.db.SelectContext(r.Context(), &results, `
		WITH merchants AS (
			SELECT field_executive_id,
				count(*) FILTER (WHERE status IN ('draft', 'pending', 'pending_review') OR
					(status = 'approved' AND verification_status = 'pending')) AS pending,
				count(*) FILTER (WHERE status = 'approved' AND verification_status IS DISTINCT FROM 'pending') AS approved
			FROM businesses
			WHERE field_executive_id IS NOT NULL
				AND ($1::timestamptz IS NULL OR created_at >= $1)
				AND ($2::timestamptz IS NULL OR created_at < $2)
			GROUP BY field_executive_id
		), riders AS (
			SELECT field_executive_id,
				count(*) FILTER (WHERE status IN ('submitted', 'under_review', 'changes_requested')) AS pending,
				count(*) FILTER (WHERE status = 'approved') AS approved
			FROM rider_profiles
			WHERE field_executive_id IS NOT NULL
				AND ($1::timestamptz IS NULL OR created_at >= $1)
				AND ($2::timestamptz IS NULL OR created_at < $2)
			GROUP BY field_executive_id
		)
		SELECT f.id::text, f.executive_code, f.display_name, f.is_active,
			COALESCE(m.pending, 0) AS merchants_pending, COALESCE(m.approved, 0) AS merchants_approved,
			COALESCE(r.pending, 0) AS riders_pending, COALESCE(r.approved, 0) AS riders_approved
		FROM field_executives f LEFT JOIN merchants m ON m.field_executive_id = f.id
			LEFT JOIN riders r ON r.field_executive_id = f.id
		ORDER BY f.is_active DESC, f.executive_code`, from, until)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load Field Executive performance.")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, envelope{"data": results})
}
