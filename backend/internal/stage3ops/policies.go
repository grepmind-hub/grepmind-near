package stage3ops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"grepmind-near/backend/internal/financialledger"
	"grepmind-near/backend/pkg/database"
)

type Service struct {
	db *database.DB
}

func NewService(db *database.DB) *Service {
	return &Service{db: db}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": code, "message": message}})
}

func handleErr(w http.ResponseWriter, err error) {
	if errors.Is(err, financialledger.ErrUnauthorized) {
		writeError(w, 403, "FORBIDDEN", "Insufficient finance permissions.")
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "NOT_FOUND", "Record not found.")
		return
	}
	msg := err.Error()
	if strings.Contains(msg, "SELF_APPROVAL_FORBIDDEN") {
		writeError(w, 403, "SELF_APPROVAL_FORBIDDEN", msg)
		return
	}
	if strings.Contains(msg, "OVERLAP") || strings.Contains(msg, "INVALID_STATE") {
		writeError(w, 409, "CONFLICT", msg)
		return
	}
	writeError(w, 400, "VALIDATION_ERROR", msg)
}

func (s *Service) ListCommercialPolicies(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		return financialledger.AuthorizeReadTx(r.Context(), tx, actorID)
	}); err != nil {
		handleErr(w, err)
		return
	}
	rows := []map[string]any{}
	qRows, err := s.db.QueryxContext(r.Context(), `SELECT id::text, policy_name, policy_type, COALESCE(category_slug,'') AS category_slug,
		COALESCE(business_id::text,'') AS business_id, flat_amount_minor, rate_bps, gst_rate_bps,
		effective_from, effective_to, status, COALESCE(approval_reference,'') AS approval_reference,
		created_by::text, COALESCE(approved_by::text,'') AS approved_by, approved_at, created_at
		FROM commercial_policies ORDER BY created_at DESC LIMIT 200`)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load commercial policies.")
		return
	}
	defer qRows.Close()
	for qRows.Next() {
		m := map[string]any{}
		if err := qRows.MapScan(m); err == nil {
			rows = append(rows, m)
		}
	}
	writeJSON(w, 200, rows)
}

func (s *Service) CreateCommercialPolicy(w http.ResponseWriter, r *http.Request, actorID string) {
	var in struct {
		PolicyName        string `json:"policy_name"`
		PolicyType        string `json:"policy_type"`
		CategorySlug      string `json:"category_slug"`
		BusinessID        string `json:"business_id"`
		FlatAmountMinor   int64  `json:"flat_amount_minor"`
		RateBps           int    `json:"rate_bps"`
		GSTRateBps        int    `json:"gst_rate_bps"`
		ApprovalReference string `json:"approval_reference"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, 400, "INVALID_REQUEST", "Invalid JSON payload.")
		return
	}
	var id string
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.configure"); err != nil {
			return err
		}
		return tx.QueryRowxContext(r.Context(), `INSERT INTO commercial_policies(
			policy_name, policy_type, category_slug, business_id, flat_amount_minor, rate_bps, gst_rate_bps, approval_reference, status, created_by
		) VALUES($1,$2,NULLIF($3,''),NULLIF($4,'')::uuid,$5,$6,$7,NULLIF($8,''),'pending_approval',$9::uuid)
		RETURNING id::text`,
			strings.TrimSpace(in.PolicyName), strings.TrimSpace(in.PolicyType), strings.TrimSpace(in.CategorySlug),
			strings.TrimSpace(in.BusinessID), in.FlatAmountMinor, in.RateBps, in.GSTRateBps,
			strings.TrimSpace(in.ApprovalReference), actorID).Scan(&id)
	})
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"id": id, "status": "pending_approval"})
}

func (s *Service) DecideCommercialPolicy(w http.ResponseWriter, r *http.Request, actorID, policyID string) {
	if _, err := uuid.Parse(policyID); err != nil {
		writeError(w, 400, "INVALID_ID", "Policy ID must be a UUID.")
		return
	}
	var in struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || (in.Decision != "approved" && in.Decision != "rejected") {
		writeError(w, 400, "INVALID_REQUEST", "Decision must be approved or rejected.")
		return
	}
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.configure"); err != nil {
			return err
		}
		var pType, catSlug, bizID, createdBy, status string
		if err := tx.QueryRowxContext(r.Context(), `SELECT policy_type, COALESCE(category_slug,''), COALESCE(business_id::text,''), created_by::text, status FROM commercial_policies WHERE id=$1::uuid FOR UPDATE`, policyID).
			Scan(&pType, &catSlug, &bizID, &createdBy, &status); err != nil {
			return err
		}
		if createdBy == actorID && in.Decision == "approved" {
			return errors.New("SELF_APPROVAL_FORBIDDEN: creator cannot approve their own commercial policy")
		}
		if status != "draft" && status != "pending_approval" {
			return errors.New("INVALID_STATE: policy is not pending approval")
		}
		if in.Decision == "approved" {
			var overlap bool
			if err := tx.GetContext(r.Context(), &overlap, `SELECT EXISTS(
				SELECT 1 FROM commercial_policies
				WHERE id <> $1::uuid AND status='approved' AND effective_to IS NULL
				  AND policy_type=$2 AND COALESCE(category_slug,'')=$3 AND COALESCE(business_id::text,'')=$4
			)`, policyID, pType, catSlug, bizID); err != nil {
				return err
			}
			if overlap {
				return errors.New("OVERLAP: an active approved commercial policy already exists for this scope")
			}
		}
		_, err := tx.ExecContext(r.Context(), `UPDATE commercial_policies SET status=$2, rejection_reason=NULLIF($3,''), approved_by=$4::uuid, approved_at=now(), updated_at=now() WHERE id=$1::uuid`,
			policyID, in.Decision, strings.TrimSpace(in.Reason), actorID)
		return err
	})
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"id": policyID, "status": in.Decision})
}

func (s *Service) AssessMerchantSubscription(w http.ResponseWriter, r *http.Request, actorID string) {
	var in struct {
		BusinessID string `json:"business_id"`
		PolicyID   string `json:"policy_id"`
		PlanType   string `json:"plan_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, 400, "INVALID_REQUEST", "Invalid JSON payload.")
		return
	}
	var subID string
	var baseMinor, gstMinor, totalMinor int64
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.post"); err != nil {
			return err
		}
		var gstBps int64
		if err := tx.QueryRowxContext(r.Context(), `SELECT flat_amount_minor, gst_rate_bps FROM commercial_policies WHERE id=$1::uuid AND status='approved'`, in.PolicyID).Scan(&baseMinor, &gstBps); err != nil {
			return err
		}
		gstMinor = (baseMinor*gstBps + 5000) / 10000
		totalMinor = baseMinor + gstMinor
		return tx.QueryRowxContext(r.Context(), `INSERT INTO merchant_subscriptions(
			business_id, policy_id, plan_type, base_amount_minor, gst_amount_minor, total_amount_minor, status, created_by
		) VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,'pending_payment',$7::uuid) RETURNING id::text`,
			in.BusinessID, in.PolicyID, in.PlanType, baseMinor, gstMinor, totalMinor, actorID).Scan(&subID)
	})
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{
		"id": subID, "base_amount_minor": baseMinor, "gst_amount_minor": gstMinor, "total_amount_minor": totalMinor, "status": "pending_payment",
	})
}

type ResolvedCommercialPolicy struct {
	ID              string `db:"id"`
	PolicyType      string `db:"policy_type"`
	FlatAmountMinor int64  `db:"flat_amount_minor"`
	RateBps         int64  `db:"rate_bps"`
	GSTRateBps      int64  `db:"gst_rate_bps"`
}

// ResolveCommercialPolicyTx resolves the active approved commercial policy with precedence:
// merchant-specific override > category-specific > global.
func ResolveCommercialPolicyTx(ctx context.Context, tx *sqlx.Tx, policyType, categorySlug, businessID string, atTime time.Time) (*ResolvedCommercialPolicy, error) {
	if atTime.IsZero() {
		atTime = time.Now().UTC()
	}
	var p ResolvedCommercialPolicy
	err := tx.QueryRowxContext(ctx, `SELECT id::text, policy_type, flat_amount_minor, rate_bps, gst_rate_bps
		FROM commercial_policies
		WHERE status='approved'
		  AND policy_type=$1
		  AND effective_from <= $2 AND (effective_to IS NULL OR effective_to > $2)
		  AND (business_id IS NULL OR business_id = NULLIF($3,'')::uuid)
		  AND (category_slug IS NULL OR category_slug = $4)
		ORDER BY (business_id IS NOT NULL) DESC, (category_slug IS NOT NULL) DESC, effective_from DESC
		LIMIT 1`, policyType, atTime, businessID, categorySlug).StructScan(&p)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// PinCheckoutCommercialTermsTx records the actual fee policy references and
// resolves both commission policies from one database statement snapshot.
func PinCheckoutCommercialTermsTx(ctx context.Context, tx *sqlx.Tx, snapshotID, category string, at time.Time, delivery, platform, handling string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO checkout_commercial_terms(
		checkout_tax_snapshot_id,effective_at,commission_policy_id,commission_policy_version,commission_type,commission_rate,
		commercial_commission_policy_id,commercial_rate_bps,commercial_flat_minor,commission_gst_bps,
		delivery_policy_id,platform_fee_policy_id,handling_fee_policy_id)
		SELECT s.id,$3,base.id,base.version,base.commission_type,
			CASE base.commission_type WHEN 'percentage_bps' THEN base.percentage_bps ELSE base.fixed_minor END,
			cp.id,cp.rate_bps,cp.flat_amount_minor,cp.gst_rate_bps,
			NULLIF($4,'')::uuid,NULLIF($5,'')::uuid,NULLIF($6,'')::uuid
		FROM checkout_tax_snapshots s
		LEFT JOIN LATERAL (
			SELECT id,version,commission_type,percentage_bps,fixed_minor FROM merchant_commission_policies
			WHERE status='approved' AND vertical=$2 AND (business_id=s.seller_business_id OR business_id IS NULL)
			  AND effective_from<=$3 AND (effective_until IS NULL OR effective_until>$3)
			ORDER BY (business_id IS NOT NULL) DESC,effective_from DESC,id LIMIT 1
		) base ON true
		LEFT JOIN LATERAL (
			SELECT id,rate_bps,flat_amount_minor,gst_rate_bps FROM commercial_policies
			WHERE status='approved' AND policy_type IN ('commission_merchant_override','commission_category')
			  AND (business_id=s.seller_business_id OR business_id IS NULL) AND (category_slug=$2 OR category_slug IS NULL)
			  AND effective_from<=$3 AND (effective_to IS NULL OR effective_to>$3)
			ORDER BY (policy_type='commission_merchant_override') DESC,(business_id IS NOT NULL) DESC,
				(category_slug IS NOT NULL) DESC,effective_from DESC,id LIMIT 1
		) cp ON true
		WHERE s.id=$1 AND s.is_synthetic_qa`, snapshotID, category, at, delivery, platform, handling)
	return err
}

// ActivateSubscriptionTx idempotently activates a pending merchant subscription after verified payment.
func ActivateSubscriptionTx(ctx context.Context, tx *sqlx.Tx, subID string, atTime time.Time) error {
	if atTime.IsZero() {
		atTime = time.Now().UTC()
	}
	var planType, status string
	if err := tx.QueryRowxContext(ctx, `SELECT plan_type, status FROM merchant_subscriptions WHERE id=$1::uuid FOR UPDATE`, subID).Scan(&planType, &status); err != nil {
		return err
	}
	if status == "active" {
		return nil
	}
	if status != "pending_payment" && status != "grace" {
		return errors.New("INVALID_STATE: subscription cannot be activated from status " + status)
	}
	days := 30
	if planType == "subscription_annual" {
		days = 365
	}
	expires := atTime.AddDate(0, 0, days)
	grace := expires.AddDate(0, 0, 7)
	_, err := tx.ExecContext(ctx, `UPDATE merchant_subscriptions SET status='active', starts_at=$2, expires_at=$3, grace_until=$4, updated_at=now() WHERE id=$1::uuid`,
		subID, atTime, expires, grace)
	return err
}
