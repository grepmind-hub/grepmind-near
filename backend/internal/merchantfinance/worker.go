package merchantfinance

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"abashyaka/backend/pkg/database"
)

// CycleObserver, when set by the API binary, receives one call per accounting
// worker cycle (Phase 9B.2 observability). Nil by default (tests unaffected).
var CycleObserver func(success bool)

// RunAccountingWorker processes one locked event per database transaction. A
// cancelled call rolls back its claim and any postings together.
func RunAccountingWorker(ctx context.Context, db *database.DB, environment string) {
	if environment != "qa" && environment != "test" {
		return
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, err := ProcessAccountingEvent(ctx, db)
			if CycleObserver != nil {
				CycleObserver(err == nil)
			}
			if err != nil && ctx.Err() == nil {
				log.Printf("QA merchant accounting worker: %v", err)
			}
		}
	}
}

func ProcessAccountingEvent(ctx context.Context, db interface {
	GetContext(context.Context, any, string, ...any) error
}) (string, error) {
	var allocationAvailable bool
	if err := db.GetContext(ctx, &allocationAvailable, "SELECT to_regprocedure('public.process_qa_receipt_allocation()') IS NOT NULL"); err != nil {
		return "", err
	}
	if allocationAvailable {
		var outcome string
		if err := db.GetContext(ctx, &outcome, "SELECT public.process_qa_receipt_allocation()"); err != nil || outcome != "idle" {
			return outcome, err
		}
	}
	var available bool
	if err := db.GetContext(ctx, &available, `SELECT to_regprocedure('public.process_qa_merchant_accounting()') IS NOT NULL`); err != nil || !available {
		return "disabled", err
	}
	var outcome string
	err := db.GetContext(ctx, &outcome, `SELECT public.process_qa_merchant_accounting()`)
	return outcome, err
}

// RunScheduledSettlementWorker runs T+1/T+2 draft settlement batching when
// MERCHANT_SETTLEMENT_SCHEDULE_ENABLED=true. It never auto-approves or executes
// bank transfers; maker-checker Admin approval remains mandatory.
func RunScheduledSettlementWorker(ctx context.Context, db *database.DB, environment string) {
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("MERCHANT_SETTLEMENT_SCHEDULE_ENABLED")), "true") {
		return
	}
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		if _, err := RunScheduledBatchingCycle(ctx, db, environment); err != nil && ctx.Err() == nil {
			log.Printf("scheduled merchant settlement cycle: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RunScheduledBatchingCycle groups unallocated T+1 (>24h) payables per business into draft batches.
func RunScheduledBatchingCycle(ctx context.Context, db *database.DB, environment string) (int, error) {
	if db == nil {
		return 0, nil
	}
	svc := NewService(db, environment)
	created := 0
	err := db.Transaction(ctx, func(tx *sqlx.Tx) error {
		if !svc.featureEnabled(ctx, tx) {
			return nil
		}
		type pendingBiz struct {
			BusinessID string `db:"business_id"`
			TotalMinor int64  `db:"total_minor"`
			Count      int    `db:"cnt"`
		}
		var businesses []pendingBiz
		if err := tx.SelectContext(ctx, &businesses, `SELECT p.business_id::text, SUM(p.net_payable_minor)::bigint AS total_minor, COUNT(*)::int AS cnt
			FROM merchant_payable_snapshots p
			JOIN businesses b ON b.id=p.business_id
			WHERE p.created_at <= now() - interval '24 hours'
			  AND p.net_payable_minor > 0
			  AND b.is_synthetic = $1
			  AND NOT EXISTS (
				SELECT 1 FROM merchant_settlement_batch_items bi
				JOIN merchant_settlement_batches sb ON sb.id=bi.batch_id
				WHERE bi.payable_id=p.id AND sb.status <> 'cancelled'
			  )
			GROUP BY p.business_id
			HAVING SUM(p.net_payable_minor) > 0
			LIMIT 25`, svc.qaEnvironment); err != nil {
			return err
		}
		for _, biz := range businesses {
			var payableIDs []string
			if err := tx.SelectContext(ctx, &payableIDs, `SELECT p.id::text FROM merchant_payable_snapshots p
				WHERE p.business_id=$1::uuid AND p.created_at <= now() - interval '24 hours' AND p.net_payable_minor > 0
				  AND NOT EXISTS (
					SELECT 1 FROM merchant_settlement_batch_items bi
					JOIN merchant_settlement_batches sb ON sb.id=bi.batch_id
					WHERE bi.payable_id=p.id AND sb.status <> 'cancelled'
				  )
				ORDER BY p.created_at ASC LIMIT 100 FOR UPDATE OF p`, biz.BusinessID); err != nil || len(payableIDs) == 0 {
				continue
			}
			batchID := uuid.NewString()
			idem := uuid.NewString()
			fp := sha256.Sum256([]byte(fmt.Sprintf("t1:%s:%d:%s", biz.BusinessID, biz.TotalMinor, time.Now().UTC().Format("2006-01-02"))))
			if _, err := tx.ExecContext(ctx, `INSERT INTO merchant_settlement_batches(
				id, business_id, period_start, period_end, currency, payable_count,
				gross_payable_minor, adjustments_minor, simulated_net_minor, funding_mode,
				status, idempotency_key, request_fingerprint
			) VALUES($1::uuid, $2::uuid, (now()-interval '24 hours')::date, now()::date, 'INR', $3, $4, 0, $4, 'scheduled_t1', 'draft', $5::uuid, $6)`,
				batchID, biz.BusinessID, len(payableIDs), biz.TotalMinor, idem, fp[:]); err != nil {
				return err
			}
			for _, pid := range payableIDs {
				if _, err := tx.ExecContext(ctx, `INSERT INTO merchant_settlement_batch_items(batch_id, payable_id, amount_minor)
					SELECT $1::uuid, id, net_payable_minor FROM merchant_payable_snapshots WHERE id=$2::uuid`, batchID, pid); err != nil {
					return err
				}
			}
			created++
		}
		return nil
	})
	return created, err
}
