package stage3ops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"abashyaka/backend/internal/financialledger"
)

type TCSCalcInput struct {
	TaxableBaseMinor int64
	SupplierClass    string // regular_gst | composition | unregistered_eligible | exempt
	IsSection95      bool
	Interstate       bool
	RateBps          int64
}

type TCSCalcResult struct {
	Applicable bool  `json:"applicable"`
	CGSTMinor  int64 `json:"cgst_tcs_minor"`
	SGSTMinor  int64 `json:"sgst_tcs_minor"`
	IGSTMinor  int64 `json:"igst_tcs_minor"`
	TotalMinor int64 `json:"total_tcs_minor"`
}

// CalculateGSTTCS computes Section 52 TCS in integer paise, excluding Section 9(5) and unregistered/exempt supplies.
func CalculateGSTTCS(in TCSCalcInput) TCSCalcResult {
	if in.IsSection95 || in.SupplierClass == "unregistered_eligible" || in.SupplierClass == "exempt" || in.TaxableBaseMinor <= 0 || in.RateBps <= 0 {
		return TCSCalcResult{Applicable: false}
	}
	total := (in.TaxableBaseMinor*in.RateBps + 5000) / 10000
	if in.Interstate {
		return TCSCalcResult{Applicable: true, IGSTMinor: total, TotalMinor: total}
	}
	cg := total / 2
	return TCSCalcResult{Applicable: true, CGSTMinor: cg, SGSTMinor: total - cg, TotalMinor: total}
}

type TDSCalcInput struct {
	GrossBaseMinor       int64
	PriorYearGrossMinor  int64
	AnnualThresholdMinor int64
	HasValidPAN          bool
	RateBps              int64
	NoPANRateBps         int64
}

type TDSCalcResult struct {
	Applicable bool  `json:"applicable"`
	AppliedBps int64 `json:"applied_rate_bps"`
	TDSAmount  int64 `json:"tds_amount_minor"`
}

// CalculateIncomeTaxTDS computes income-tax withholding with PAN-level threshold accumulation.
func CalculateIncomeTaxTDS(in TDSCalcInput) TDSCalcResult {
	if in.GrossBaseMinor <= 0 {
		return TDSCalcResult{Applicable: false}
	}
	if in.AnnualThresholdMinor > 0 && (in.PriorYearGrossMinor+in.GrossBaseMinor) <= in.AnnualThresholdMinor {
		return TDSCalcResult{Applicable: false}
	}
	bps := in.RateBps
	if !in.HasValidPAN && in.NoPANRateBps > bps {
		bps = in.NoPANRateBps
	}
	if bps <= 0 {
		return TDSCalcResult{Applicable: false}
	}
	amt := (in.GrossBaseMinor*bps + 5000) / 10000
	return TDSCalcResult{Applicable: true, AppliedBps: bps, TDSAmount: amt}
}

func (s *Service) ListTCSRulesAndEntries(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		return financialledger.AuthorizeReadTx(r.Context(), tx, actorID)
	}); err != nil {
		handleErr(w, err)
		return
	}
	rules, _ := scanRows(r.Context(), s.db, `SELECT id::text, rule_name, supplier_classification, rate_bps, cgst_bps, sgst_bps, igst_bps, COALESCE(ca_reference,'') AS ca_reference, status, created_at FROM gst_tcs_rules ORDER BY created_at DESC LIMIT 50`)
	entries, _ := scanRows(r.Context(), s.db, `SELECT id::text, business_id::text, order_id::text, period_month, entry_type, taxable_base_minor, tcs_rate_bps, cgst_tcs_minor, sgst_tcs_minor, igst_tcs_minor, total_tcs_minor, COALESCE(remittance_reference,'') AS remittance_reference, created_at FROM gst_tcs_entries ORDER BY created_at DESC LIMIT 100`)
	writeJSON(w, 200, map[string]any{"rules": rules, "entries": entries})
}

// ReconcileChallan matches pending TCS or TDS entries for a period_month to a deposited challan (BSR + serial + date).
func (s *Service) ReconcileChallan(w http.ResponseWriter, r *http.Request, actorID string) {
	var in struct {
		RegisterType  string `json:"register_type"`
		PeriodMonth   string `json:"period_month"`
		BSRCode       string `json:"bsr_code"`
		ChallanSerial string `json:"challan_serial"`
		DepositDate   string `json:"deposit_date"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		writeError(w, 400, "VALIDATION_ERROR", "Invalid challan reconciliation payload.")
		return
	}
	reg := strings.ToLower(strings.TrimSpace(in.RegisterType))
	period := strings.TrimSpace(in.PeriodMonth)
	bsr := strings.TrimSpace(in.BSRCode)
	serial := strings.TrimSpace(in.ChallanSerial)
	depDate := strings.TrimSpace(in.DepositDate)
	if (reg != "tcs" && reg != "tds") || len(period) != 7 || bsr == "" || serial == "" || depDate == "" {
		writeError(w, 400, "VALIDATION_ERROR", "register_type (tcs|tds), period_month (YYYY-MM), bsr_code, challan_serial, and deposit_date are required.")
		return
	}
	if _, err := time.Parse(time.DateOnly, depDate); err != nil {
		writeError(w, 400, "VALIDATION_ERROR", "deposit_date must be YYYY-MM-DD.")
		return
	}
	ref := fmt.Sprintf("BSR:%s/CH:%s/%s", bsr, serial, depDate)
	var updated int64
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.post"); err != nil {
			return err
		}
		table := "gst_tcs_entries"
		if reg == "tds" {
			table = "income_tax_tds_entries"
		}
		res, err := tx.ExecContext(r.Context(), fmt.Sprintf(`UPDATE %s SET remittance_reference=$1 WHERE period_month=$2 AND (remittance_reference IS NULL OR remittance_reference='')`, table), ref, period)
		if err != nil {
			return err
		}
		updated, _ = res.RowsAffected()
		return nil
	})
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"register_type": reg, "period_month": period, "remittance_reference": ref, "updated_count": updated})
}

func (s *Service) CreateTCSRule(w http.ResponseWriter, r *http.Request, actorID string) {
	var in struct {
		RuleName      string `json:"rule_name"`
		SupplierClass string `json:"supplier_classification"`
		RateBps       int    `json:"rate_bps"`
		CGSTBps       int    `json:"cgst_bps"`
		SGSTBps       int    `json:"sgst_bps"`
		IGSTBps       int    `json:"igst_bps"`
		CAReference   string `json:"ca_reference"`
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
		return tx.QueryRowxContext(r.Context(), `INSERT INTO gst_tcs_rules(rule_name, supplier_classification, rate_bps, cgst_bps, sgst_bps, igst_bps, ca_reference, status, created_by)
			VALUES($1,$2,$3,$4,$5,$6,NULLIF($7,''),'pending_approval',$8::uuid) RETURNING id::text`,
			strings.TrimSpace(in.RuleName), strings.TrimSpace(in.SupplierClass), in.RateBps, in.CGSTBps, in.SGSTBps, in.IGSTBps, strings.TrimSpace(in.CAReference), actorID).Scan(&id)
	})
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"id": id, "status": "pending_approval"})
}

func (s *Service) DecideTCSRule(w http.ResponseWriter, r *http.Request, actorID, ruleID string) {
	decideRuleStatus(s, w, r, actorID, ruleID, "gst_tcs_rules")
}

func (s *Service) ListTDSRulesAndEntries(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		return financialledger.AuthorizeReadTx(r.Context(), tx, actorID)
	}); err != nil {
		handleErr(w, err)
		return
	}
	rules, _ := scanRows(r.Context(), s.db, `SELECT id::text, rule_name, statutory_section, applies_to, entity_type, rate_bps, no_pan_rate_bps, annual_threshold_minor, COALESCE(ca_reference,'') AS ca_reference, status, created_at FROM income_tax_tds_rules ORDER BY created_at DESC LIMIT 50`)
	entries, _ := scanRows(r.Context(), s.db, `SELECT id::text, COALESCE(business_id::text,'') AS business_id, COALESCE(rider_user_id::text,'') AS rider_user_id, COALESCE(pan,'') AS pan, financial_year, period_month, entry_type, gross_base_minor, tds_rate_bps, tds_amount_minor, COALESCE(remittance_reference,'') AS remittance_reference, created_at FROM income_tax_tds_entries ORDER BY created_at DESC LIMIT 100`)
	writeJSON(w, 200, map[string]any{"rules": rules, "entries": entries})
}

func (s *Service) CreateTDSRule(w http.ResponseWriter, r *http.Request, actorID string) {
	var in struct {
		RuleName             string `json:"rule_name"`
		StatutorySection     string `json:"statutory_section"`
		AppliesTo            string `json:"applies_to"`
		EntityType           string `json:"entity_type"`
		RateBps              int    `json:"rate_bps"`
		NoPANRateBps         int    `json:"no_pan_rate_bps"`
		AnnualThresholdMinor int64  `json:"annual_threshold_minor"`
		CAReference          string `json:"ca_reference"`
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
		return tx.QueryRowxContext(r.Context(), `INSERT INTO income_tax_tds_rules(rule_name, statutory_section, applies_to, entity_type, rate_bps, no_pan_rate_bps, annual_threshold_minor, ca_reference, status, created_by)
			VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),'pending_approval',$9::uuid) RETURNING id::text`,
			strings.TrimSpace(in.RuleName), strings.TrimSpace(in.StatutorySection), strings.TrimSpace(in.AppliesTo),
			strings.TrimSpace(in.EntityType), in.RateBps, in.NoPANRateBps, in.AnnualThresholdMinor, strings.TrimSpace(in.CAReference), actorID).Scan(&id)
	})
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"id": id, "status": "pending_approval"})
}

func (s *Service) DecideTDSRule(w http.ResponseWriter, r *http.Request, actorID, ruleID string) {
	decideRuleStatus(s, w, r, actorID, ruleID, "income_tax_tds_rules")
}

func decideRuleStatus(s *Service, w http.ResponseWriter, r *http.Request, actorID, ruleID, table string) {
	if _, err := uuid.Parse(ruleID); err != nil {
		writeError(w, 400, "INVALID_ID", "Rule ID must be a UUID.")
		return
	}
	var in struct {
		Decision string `json:"decision"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || (in.Decision != "approved" && in.Decision != "rejected") {
		writeError(w, 400, "INVALID_REQUEST", "Decision must be approved or rejected.")
		return
	}
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.configure"); err != nil {
			return err
		}
		var createdBy string
		if err := tx.QueryRowxContext(r.Context(), `SELECT created_by::text FROM `+table+` WHERE id=$1::uuid FOR UPDATE`, ruleID).Scan(&createdBy); err != nil {
			return err
		}
		if createdBy == actorID && in.Decision == "approved" {
			return errors.New("SELF_APPROVAL_FORBIDDEN: creator cannot approve their own rule")
		}
		_, err := tx.ExecContext(r.Context(), `UPDATE `+table+` SET status=$2, approved_by=$3::uuid, approved_at=now() WHERE id=$1::uuid`, ruleID, in.Decision, actorID)
		return err
	})
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"id": ruleID, "status": in.Decision})
}

func scanRows(ctx context.Context, db interface {
	QueryxContext(context.Context, string, ...any) (*sqlx.Rows, error)
}, query string, args ...any) ([]map[string]any, error) {
	rows := []map[string]any{}
	qRows, err := db.QueryxContext(ctx, query, args...)
	if err != nil {
		return rows, err
	}
	defer qRows.Close()
	for qRows.Next() {
		m := map[string]any{}
		if err := qRows.MapScan(m); err == nil {
			rows = append(rows, m)
		}
	}
	return rows, nil
}

// RecordOrderWithholdingsTx computes and persists GST TCS and Income-tax TDS entries for an order.
// Uses a transaction-scoped advisory lock on (PAN, FY) so concurrent orders under the same PAN
// serialize threshold accumulation safely.
func RecordOrderWithholdingsTx(ctx context.Context, tx *sqlx.Tx, orderID, businessID, captureAttemptID string, atTime time.Time, isSyntheticQA bool) error {
	return recordOrderWithholdingsTx(ctx, tx, orderID, businessID, "verified_payment_capture", captureAttemptID, atTime, isSyntheticQA)
}

// RecordCODWithholdingsTx is called by synthetic cash collection in the same transaction as its posted journal.
func RecordCODWithholdingsTx(ctx context.Context, tx *sqlx.Tx, orderID, businessID, collectionID string, atTime time.Time) error {
	return recordOrderWithholdingsTx(ctx, tx, orderID, businessID, "verified_cod_collection", collectionID, atTime, true)
}

func recordOrderWithholdingsTx(ctx context.Context, tx *sqlx.Tx, orderID, businessID, sourceType, sourceID string, atTime time.Time, isSyntheticQA bool) error {
	if atTime.IsZero() {
		atTime = time.Now().UTC()
	}
	// Serialize replays for the same order even if the merchant's profile changes.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "order-withholding:"+orderID); err != nil {
		return err
	}
	var snap struct {
		TaxableTotalMinor int64  `db:"taxable_total_minor"`
		PlaceOfSupply     string `db:"place_of_supply_state"`
	}
	if err := tx.QueryRowxContext(ctx, `SELECT taxable_total_minor, place_of_supply_state FROM order_tax_snapshots WHERE order_id=$1::uuid`, orderID).StructScan(&snap); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	var profile struct {
		GSTClass   string         `db:"gst_classification"`
		EntityType string         `db:"entity_type"`
		PAN        sql.NullString `db:"pan"`
		StateCode  string         `db:"state_code"`
	}
	profileQuery := `SELECT gst_classification, entity_type, pan, state_code FROM merchant_tax_profiles WHERE business_id=$1::uuid AND status='approved' ORDER BY effective_from DESC LIMIT 1`
	profileArgs := []any{businessID}
	if sourceType == "verified_cod_collection" {
		profileQuery = `SELECT p.gst_classification,p.entity_type,p.pan,p.state_code
			FROM merchant_tax_profiles p JOIN order_tax_snapshots s ON s.merchant_tax_profile_id=p.id
			WHERE p.business_id=$1::uuid AND s.order_id=$2::uuid AND s.seller_business_id=p.business_id AND s.is_synthetic_qa`
		profileArgs = append(profileArgs, orderID)
	}
	if err := tx.QueryRowxContext(ctx, profileQuery, profileArgs...).StructScan(&profile); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}

	var non95Base int64
	if err := tx.GetContext(ctx, &non95Base, `SELECT COALESCE(SUM(l.taxable_value_minor),0)
		FROM order_line_tax_components l
		JOIN order_tax_snapshots s ON s.id = l.order_snapshot_id
		WHERE s.order_id=$1::uuid AND NOT l.is_section_9_5`, orderID); err != nil {
		return err
	}

	periodMonth := atTime.UTC().Format("2006-01")
	yr := atTime.UTC().Year()
	if atTime.UTC().Month() < time.April {
		yr--
	}
	fy := fmt.Sprintf("%04d-%02d", yr, (yr+1)%100)

	// 1. GST TCS
	var tcsRule struct {
		ID      string `db:"id"`
		RateBps int64  `db:"rate_bps"`
	}
	if err := tx.QueryRowxContext(ctx, `SELECT id::text, rate_bps FROM gst_tcs_rules
		WHERE status='approved' AND effective_from <= $1 AND (effective_to IS NULL OR effective_to > $1)
		  AND (supplier_classification=$2 OR supplier_classification='all_eligible')
		ORDER BY (supplier_classification=$2) DESC, effective_from DESC LIMIT 1`, atTime, profile.GSTClass).StructScan(&tcsRule); err == nil {
		tcsRes := CalculateGSTTCS(TCSCalcInput{
			TaxableBaseMinor: non95Base,
			SupplierClass:    profile.GSTClass,
			IsSection95:      non95Base == 0,
			Interstate:       profile.StateCode != snap.PlaceOfSupply,
			RateBps:          tcsRule.RateBps,
		})
		if tcsRes.Applicable {
			var exists bool
			if err := tx.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM gst_tcs_entries WHERE order_id=$1::uuid AND entry_type='deduction')`, orderID); err != nil {
				return err
			}
			if !exists {
				if _, err := tx.ExecContext(ctx, `INSERT INTO gst_tcs_entries(
					rule_id, business_id, order_id, period_month, entry_type, taxable_base_minor,
					tcs_rate_bps, cgst_tcs_minor, sgst_tcs_minor, igst_tcs_minor, total_tcs_minor, is_synthetic_qa
				) VALUES($1::uuid,$2::uuid,$3::uuid,$4,'deduction',$5,$6,$7,$8,$9,$10,$11)`,
					tcsRule.ID, businessID, orderID, periodMonth, non95Base, tcsRule.RateBps,
					tcsRes.CGSTMinor, tcsRes.SGSTMinor, tcsRes.IGSTMinor, tcsRes.TotalMinor, isSyntheticQA); err != nil {
					return err
				}
			}
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	// 2. Income-tax TDS with PAN-level advisory lock
	var tdsRule struct {
		ID           string `db:"id"`
		RateBps      int64  `db:"rate_bps"`
		NoPANRateBps int64  `db:"no_pan_rate_bps"`
		Threshold    int64  `db:"annual_threshold_minor"`
	}
	if err := tx.QueryRowxContext(ctx, `SELECT id::text, rate_bps, no_pan_rate_bps, annual_threshold_minor
		FROM income_tax_tds_rules
		WHERE status='approved' AND applies_to='merchant' AND effective_from <= $1 AND (effective_to IS NULL OR effective_to > $1)
		ORDER BY effective_from DESC LIMIT 1`, atTime).StructScan(&tdsRule); err == nil {
		panKey := profile.PAN.String
		if panKey == "" {
			panKey = "BIZ:" + businessID
		}
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, panKey+"|"+fy); err != nil {
			return err
		}
		var priorGross int64
		if err := tx.GetContext(ctx, &priorGross, `SELECT COALESCE(SUM(CASE WHEN entry_type='deduction' THEN gross_base_minor ELSE -gross_base_minor END),0)
			FROM income_tax_tds_entries WHERE COALESCE(pan,'BIZ:'||business_id::text)=$1 AND financial_year=$2 AND is_synthetic_qa=$3`, panKey, fy, isSyntheticQA); err != nil {
			return err
		}
		tdsRes := CalculateIncomeTaxTDS(TDSCalcInput{
			GrossBaseMinor:       snap.TaxableTotalMinor,
			PriorYearGrossMinor:  priorGross,
			AnnualThresholdMinor: tdsRule.Threshold,
			HasValidPAN:          profile.PAN.Valid && profile.PAN.String != "",
			RateBps:              tdsRule.RateBps,
			NoPANRateBps:         tdsRule.NoPANRateBps,
		})
		if snap.TaxableTotalMinor > 0 {
			appliedBps := tdsRes.AppliedBps
			if !tdsRes.Applicable {
				appliedBps = 0
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO income_tax_tds_entries(
				rule_id, business_id, pan, financial_year, period_month, entry_type,
				gross_base_minor, tds_rate_bps, tds_amount_minor, is_synthetic_qa,
				order_id, source_event_type, source_event_id
			) VALUES($1::uuid,$2::uuid,NULLIF($3,''),$4,$5,'deduction',$6,$7,$8,$9,$10::uuid,$11,$12::uuid)
			ON CONFLICT (source_event_type, source_event_id) WHERE source_event_id IS NOT NULL DO NOTHING`,
				tdsRule.ID, businessID, profile.PAN.String, fy, periodMonth, snap.TaxableTotalMinor,
				appliedBps, tdsRes.TDSAmount, isSyntheticQA, orderID, sourceType, sourceID); err != nil {
				return err
			}
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return nil
}
