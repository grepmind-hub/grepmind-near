package payouts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"grepmind-near/backend/internal/financialledger"
)

var ErrTreasuryFundingRequired = errors.New("verified synthetic treasury funding is required")
var ErrInsufficientTreasuryFunding = errors.New("INSUFFICIENT_TREASURY_FUNDING: verified synthetic treasury funds are insufficient")

func (s *Service) requireRiderTreasury(ctx context.Context, tx *sqlx.Tx, batch string, amount int64) error {
	var installed bool
	if err := tx.GetContext(ctx, &installed, "SELECT to_regclass('public.qa_rider_treasury_reservation_status') IS NOT NULL"); err != nil || !installed {
		return err
	}
	if s.env != "qa" && s.env != "test" {
		return ErrRealMoneyPayoutDisabled
	}
	if _, ok := s.provider.(*IsolatedQAPayoutProvider); !ok {
		return ErrRealMoneyPayoutDisabled
	}
	var funded bool
	if err := tx.GetContext(ctx, &funded, `SELECT public.qa_rider_treasury_enabled() AND $2=(
		SELECT COALESCE(sum(amount_minor),0) FROM public.qa_rider_treasury_reservation_status
		WHERE batch_id=$1 AND funding_status='reserved' AND settlement_status='approved'
			AND release_requested_by IS NULL
	)`, batch, amount); err != nil {
		return err
	}
	if !funded {
		return ErrTreasuryFundingRequired
	}
	return nil
}

func (s *Service) TreasuryAction(w http.ResponseWriter, r *http.Request, actor, action string) {
	if s.env != "qa" && s.env != "test" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Synthetic treasury is available only in isolated QA.")
		return
	}
	var input struct {
		Target      *uuid.UUID `json:"target_id"`
		Reference   string     `json:"reference"`
		AmountMinor int64      `json:"amount_minor"`
		Reason      string     `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_TREASURY_REQUEST", "Invalid treasury request.")
		return
	}
	var outcome string
	if err := s.db.GetContext(r.Context(), &outcome, `SELECT public.qa_rider_treasury_action($1,$2,$3,$4,$5,$6)`,
		action, actor, input.Target, input.Reference, input.AmountMinor, input.Reason); err != nil {
		writeError(w, http.StatusInternalServerError, "TREASURY_ERROR", "The treasury operation failed.")
		return
	}
	if _, err := uuid.Parse(outcome); err == nil {
		writeJSON(w, http.StatusOK, map[string]string{"id": outcome})
		return
	}
	switch outcome {
	case "forbidden":
		writeError(w, http.StatusForbidden, "TREASURY_FORBIDDEN", "Independent finance authorization is required.")
	case "disabled":
		writeError(w, http.StatusServiceUnavailable, "TREASURY_DISABLED", "Synthetic treasury is disabled.")
	case "conflict":
		writeError(w, http.StatusConflict, "TREASURY_CONFLICT", "The treasury reference or settlement state conflicts with this action.")
	case "not_found":
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Treasury record was not found.")
	default:
		writeError(w, http.StatusBadRequest, "INVALID_TREASURY_REQUEST", "Invalid treasury data or action.")
	}
}

func (s *Service) ListTreasury(w http.ResponseWriter, r *http.Request, actor string) {
	if s.env != "qa" && s.env != "test" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Synthetic treasury is available only in isolated QA.")
		return
	}
	data := map[string]any{}
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeReadTx(r.Context(), tx, actor); err != nil {
			return err
		}
		// One statement gives a consistent view of balances and reservations.
		var sources, funds, reservations, batches json.RawMessage
		var canConfigure, canPost bool
		if err := tx.QueryRowxContext(r.Context(), `SELECT
			(SELECT COALESCE(jsonb_agg(to_jsonb(x)),'[]') FROM
				(SELECT id,label,bank_reference FROM public.qa_rider_treasury_sources ORDER BY created_at DESC,id LIMIT 200) x),
			(SELECT COALESCE(jsonb_agg(to_jsonb(x)),'[]') FROM
				(SELECT * FROM public.qa_rider_treasury_balances ORDER BY id DESC LIMIT 200) x),
			(SELECT COALESCE(jsonb_agg(to_jsonb(x)),'[]') FROM
				(SELECT * FROM public.qa_rider_treasury_reservation_status ORDER BY created_at DESC,batch_id,fund_id LIMIT 200) x),
			(SELECT COALESCE(jsonb_agg(to_jsonb(x)),'[]') FROM
				(SELECT id,net_payout_minor,status FROM public.qa_rider_treasury_pending_batches
				 ORDER BY created_at DESC,id LIMIT 200) x),
			public.financial_actor_has_permission($1,'finance.configure'),
			public.financial_actor_has_permission($1,'finance.post')
		`, actor).Scan(&sources, &funds, &reservations, &batches, &canConfigure, &canPost); err != nil {
			return err
		}
		data["sources"], data["funds"], data["reservations"] = sources, funds, reservations
		data["pending_batches"] = batches
		data["can_configure"], data["can_post"] = canConfigure, canPost
		return nil
	})
	if errors.Is(err, financialledger.ErrUnauthorized) {
		writeError(w, http.StatusForbidden, "TREASURY_FORBIDDEN", "Finance authorization is required.")
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "TREASURY_ERROR", "Treasury records are unavailable.")
	} else {
		writeJSON(w, http.StatusOK, data)
	}
}
