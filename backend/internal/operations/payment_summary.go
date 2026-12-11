package operations

import (
	"context"
	"database/sql"
	"log"

	"github.com/lib/pq"
)

// paymentSummary is a customer presentation of verified payment evidence.
// A nil amount means that evidence is insufficient to assert a value.
type paymentSummary struct {
	Method               string `json:"method"`
	CustomerStatus       string `json:"customer_status"`
	AmountDueMinor       int64  `json:"amount_due_minor"`
	AmountCollectedMinor *int64 `json:"amount_collected_minor"`
	OutstandingMinor     *int64 `json:"outstanding_minor"`
	Currency             string `json:"currency"`
}

type paymentEvidence struct {
	ID                 string         `db:"id"`
	Method             string         `db:"method"`
	OrderStatus        string         `db:"order_status"`
	LegacyStatus       string         `db:"legacy_status"`
	Currency           string         `db:"currency"`
	Due                int64          `db:"due"`
	ObligationID       sql.NullString `db:"obligation_id"`
	ObligationState    sql.NullString `db:"obligation_state"`
	ObligationAmount   sql.NullInt64  `db:"obligation_amount"`
	ObligationCurrency sql.NullString `db:"obligation_currency"`
	CollectionID       sql.NullString `db:"collection_id"`
	ValidCollection    bool           `db:"valid_collection"`
	ValidCapture       bool           `db:"valid_capture"`
	NeedsReview        bool           `db:"needs_review"`
}

func summarizePayment(e paymentEvidence) *paymentSummary {
	if e.Method != "cash_on_delivery" && e.Method != "upi" {
		return nil
	}
	s := &paymentSummary{Method: e.Method, CustomerStatus: "confirmation_pending", AmountDueMinor: e.Due, Currency: e.Currency}
	zero := int64(0)
	if e.Due <= 0 || e.Currency == "" || e.NeedsReview {
		s.CustomerStatus = "under_review"
		return s
	}
	if e.Method == "cash_on_delivery" {
		if !e.ObligationID.Valid {
			return s
		}
		if !e.ObligationAmount.Valid || e.ObligationAmount.Int64 != e.Due || !e.ObligationCurrency.Valid || e.ObligationCurrency.String != e.Currency {
			s.CustomerStatus = "under_review"
			return s
		}
		if e.ObligationState.String == "collected" && e.CollectionID.Valid && e.ValidCollection && e.OrderStatus != "cancelled" {
			amount := e.Due
			s.CustomerStatus = "cash_collected"
			s.AmountCollectedMinor = &amount
			s.OutstandingMinor = &zero
			return s
		}
		if e.ObligationState.String != "due" || e.CollectionID.Valid {
			s.CustomerStatus = "under_review"
			return s
		}
		if e.OrderStatus == "cancelled" {
			s.CustomerStatus = "no_payment_collected"
			s.AmountCollectedMinor = &zero
			s.OutstandingMinor = &zero
			return s
		}
		if e.OrderStatus == "delivered" || e.OrderStatus == "completed" {
			return s
		}
		s.CustomerStatus = "due_on_delivery"
		s.AmountCollectedMinor = &zero
		amount := e.Due
		s.OutstandingMinor = &amount
		return s
	}
	if e.ValidCapture && e.LegacyStatus == "paid" && e.OrderStatus != "cancelled" {
		amount := e.Due
		s.CustomerStatus = "paid"
		s.AmountCollectedMinor = &amount
		s.OutstandingMinor = &zero
		return s
	}
	if e.ValidCapture || e.LegacyStatus == "paid" {
		s.CustomerStatus = "under_review"
		return s
	}
	return s
}

// One batch query for all returned orders; remittance and settlement never
// participate in the customer collection projection.
func (s *Service) populatePaymentSummaries(ctx context.Context, orders []orderResponse, userID string) error {
	codIDs := make([]string, 0, len(orders))
	ids := make([]string, 0, len(orders))
	for _, o := range orders {
		if o.PaymentMethod == "cash_on_delivery" {
			codIDs = append(codIDs, o.ID)
		}
		if o.PaymentMethod == "upi" {
			ids = append(ids, o.ID)
		}
	}
	if len(codIDs) > 0 {
		var rows []struct {
			ID                 string         `db:"id"`
			Status             string         `db:"status"`
			Currency           string         `db:"currency"`
			Due                int64          `db:"due"`
			ProjectionStatus   sql.NullString `db:"projection_status"`
			ProjectionDue      sql.NullInt64  `db:"projection_due"`
			ProjectionCurrency sql.NullString `db:"projection_currency"`
			Collected          sql.NullInt64  `db:"collected"`
			Outstanding        sql.NullInt64  `db:"outstanding"`
		}
		err := s.db.SelectContext(ctx, &rows, `SELECT o.id::text id,o.status,o.currency,round(o.grand_total*100)::bigint due,p.customer_status projection_status,p.amount_due_minor projection_due,p.currency projection_currency,p.verified_collected_minor collected,p.outstanding_minor outstanding FROM customer_orders o LEFT JOIN customer_cod_payment_projection p ON p.order_id=o.id WHERE o.customer_user_id=$1 AND o.id=ANY($2::uuid[]) AND o.payment_method='cash_on_delivery'`, userID, pq.Array(codIDs))
		byID := make(map[string]int, len(orders))
		for i := range orders {
			byID[orders[i].ID] = i
		}
		if err != nil {
			log.Print("customer COD projection unavailable")
			for _, id := range codIDs {
				i := byID[id]
				orders[i].PaymentSummary = &paymentSummary{Method: "cash_on_delivery", CustomerStatus: "confirmation_pending", AmountDueMinor: orders[i].PaymentAmountMinor, Currency: orders[i].Currency}
			}
		} else {
			for _, row := range rows {
				item := &paymentSummary{Method: "cash_on_delivery", CustomerStatus: "confirmation_pending", AmountDueMinor: row.Due, Currency: row.Currency}
				if row.ProjectionStatus.Valid && row.ProjectionDue.Valid && row.ProjectionDue.Int64 == row.Due && row.ProjectionCurrency.Valid && row.ProjectionCurrency.String == row.Currency {
					switch row.ProjectionStatus.String {
					case "cash_collected":
						if row.Status != "cancelled" && row.Collected.Valid && row.Collected.Int64 == row.Due && row.Outstanding.Valid && row.Outstanding.Int64 == 0 {
							item.CustomerStatus = "cash_collected"
							amount := row.Collected.Int64
							outstanding := row.Outstanding.Int64
							item.AmountCollectedMinor = &amount
							item.OutstandingMinor = &outstanding
						} else {
							item.CustomerStatus = "under_review"
						}
					case "due_on_delivery":
						if row.Status != "cancelled" && row.Status != "delivered" && row.Status != "completed" && row.Status != "returned" {
							item.CustomerStatus = "due_on_delivery"
						}
					case "under_review":
						item.CustomerStatus = "under_review"
					}
				} else if row.ProjectionStatus.Valid {
					item.CustomerStatus = "under_review"
				}
				orders[byID[row.ID]].PaymentSummary = item
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var evidence []paymentEvidence
	err := s.db.SelectContext(ctx, &evidence, `SELECT o.id::text id,COALESCE(o.payment_method,'') method,o.status order_status,COALESCE(o.payment_status,'not_collected') legacy_status,o.currency,round(o.grand_total*100)::bigint due,
	 NULL::text obligation_id,NULL::text obligation_state,NULL::bigint obligation_amount,NULL::text obligation_currency,NULL::text collection_id,false valid_collection,
	 EXISTS(SELECT 1 FROM payment_intents pi JOIN payment_attempts pa ON pa.payment_intent_id=pi.id JOIN payment_provider_events pe ON pe.payment_attempt_id=pa.id JOIN financial_journals fj ON fj.id=pe.financial_journal_id WHERE pi.order_id=o.id AND pi.customer_user_id=o.customer_user_id AND pi.amount_minor=round(o.grand_total*100)::bigint AND pi.currency=o.currency AND pi.status='paid' AND pa.status='succeeded' AND pa.amount_minor=pi.amount_minor AND pa.currency=pi.currency AND pe.processing_state='processed' AND pe.amount_minor=pa.amount_minor AND pe.currency=pa.currency AND fj.status='posted' AND fj.source_type='sandbox_payment_capture' AND fj.source_id=pa.id::text AND fj.source_event='verified_capture') valid_capture,
	 (EXISTS(SELECT 1 FROM payment_intents pi JOIN payment_attempts pa ON pa.payment_intent_id=pi.id WHERE pi.order_id=o.id AND (pi.status='reconciliation_required' OR pa.status='reconciliation_required' OR EXISTS(SELECT 1 FROM payment_provider_events pe WHERE pe.payment_attempt_id=pa.id AND pe.processing_state='reconciliation_required'))) OR EXISTS(SELECT 1 FROM payment_refunds pr WHERE pr.order_id=o.id AND pr.status NOT IN ('failed','rejected'))) needs_review
	 FROM customer_orders o
	 WHERE o.customer_user_id=$1 AND o.id=ANY($2::uuid[])`, userID, pq.Array(ids))
	if err != nil {
		// Legacy order reads must remain available when an installation lacks
		// permission to inspect all evidence; never infer a successful payment.
		log.Print("customer payment evidence unavailable")
		for i := range orders {
			if orders[i].PaymentMethod == "upi" {
				orders[i].PaymentSummary = &paymentSummary{Method: orders[i].PaymentMethod, CustomerStatus: "confirmation_pending", AmountDueMinor: orders[i].PaymentAmountMinor, Currency: orders[i].Currency}
			}
		}
		return nil
	}
	byID := make(map[string]paymentEvidence, len(evidence))
	for _, e := range evidence {
		byID[e.ID] = e
	}
	for i := range orders {
		if e, ok := byID[orders[i].ID]; ok {
			orders[i].PaymentSummary = summarizePayment(e)
		}
	}
	return nil
}
