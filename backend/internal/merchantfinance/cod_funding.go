package merchantfinance

import (
	"context"

	"github.com/jmoiron/sqlx"
)

func hasAttributedCODFunding(ctx context.Context, tx *sqlx.Tx, rider string) (bool, error) {
	var enabled bool
	if err := tx.GetContext(ctx, &enabled, "SELECT to_regprocedure('public.guard_qa_cod_settlement_funding()') IS NOT NULL"); err != nil || !enabled {
		return false, err
	}
	err := tx.GetContext(ctx, &enabled, `SELECT EXISTS (
		SELECT 1 FROM qa_cod_remittance_policies WHERE rider_user_id=$1 AND method='fifo'
	)`, rider)
	return enabled, err
}

type codFundingPart struct {
	Remittance string `db:"remittance"`
	Collection string `db:"collection"`
	Amount     int64  `db:"amount"`
}

func eligibleCODFunding(ctx context.Context, tx *sqlx.Tx, order string, needed int64) ([]codFundingPart, error) {
	var parts []codFundingPart
	if err := tx.SelectContext(ctx, &parts, `SELECT r.id::text AS remittance,c.id::text AS collection,
		(a.amount_minor-COALESCE((SELECT sum(f.amount_minor) FROM merchant_settlement_reserved_funding f
			WHERE f.funding_type='verified_cod_remittance' AND f.funding_source_id=r.id
				AND (f.cod_collection_id IS NULL OR f.cod_collection_id=c.id)),0))::bigint AS amount
		FROM cod_collections c JOIN qa_cod_remittance_attributions a ON a.collection_id=c.id
		JOIN cod_remittances r ON r.id=a.remittance_id AND r.rider_user_id=c.rider_user_id AND r.state='verified'
		WHERE c.order_id=$1 AND c.amount_minor=(SELECT sum(x.amount_minor)
			FROM qa_cod_remittance_attributions x WHERE x.collection_id=c.id)
		ORDER BY r.reviewed_at,r.id`, order); err != nil {
		return nil, err
	}
	reservations := make([]codFundingPart, 0, len(parts))
	for _, part := range parts {
		if part.Amount <= 0 {
			continue
		}
		part.Amount = min(part.Amount, needed)
		reservations = append(reservations, part)
		needed -= part.Amount
		if needed == 0 {
			return reservations, nil
		}
	}
	return nil, nil
}
