package financecompliance

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"grepmind-near/backend/internal/financialledger"
)

// --- HSN / SAC Master ---

func (s *Service) ListHSNSAC(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.authorizeRead(r.Context(), actorID); err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	rows := []map[string]any{}
	qRows, err := s.db.QueryxContext(r.Context(), `SELECT id::text, code, code_type, description, default_gst_bps, cess_bps,
		is_exempt, is_nil_rated, COALESCE(ca_reference,'') AS ca_reference, status, effective_from, effective_to,
		created_by::text, COALESCE(approved_by::text,'') AS approved_by, approved_at, created_at
		FROM tax_hsn_sac_master ORDER BY code ASC, created_at DESC LIMIT 200`)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load HSN/SAC master.")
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

func (s *Service) CreateHSNSAC(w http.ResponseWriter, r *http.Request, actorID string) {
	var in struct {
		Code           string `json:"code"`
		CodeType       string `json:"code_type"`
		Description    string `json:"description"`
		DefaultGSTBps  int    `json:"default_gst_bps"`
		CessBps        int    `json:"cess_bps"`
		IsExempt       bool   `json:"is_exempt"`
		IsNilRated     bool   `json:"is_nil_rated"`
		CAReference    string `json:"ca_reference"`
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
		if err := tx.QueryRowxContext(r.Context(), `INSERT INTO tax_hsn_sac_master(
			code, code_type, description, default_gst_bps, cess_bps, is_exempt, is_nil_rated, ca_reference, status, created_by
		) VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),'pending_approval',$9)
		RETURNING id::text`,
			strings.TrimSpace(in.Code), strings.ToUpper(strings.TrimSpace(in.CodeType)),
			strings.TrimSpace(in.Description), in.DefaultGSTBps, in.CessBps, in.IsExempt, in.IsNilRated,
			strings.TrimSpace(in.CAReference), actorID).Scan(&id); err != nil {
			return err
		}
		return recordAuditTx(r.Context(), tx, "tax_hsn_sac", id, "created", actorID, in.CAReference, map[string]any{"code": in.Code, "type": in.CodeType})
	})
	if err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"id": id, "status": "pending_approval"})
}

func (s *Service) DecideHSNSAC(w http.ResponseWriter, r *http.Request, actorID, itemID string) {
	if _, err := uuid.Parse(itemID); err != nil {
		writeError(w, 400, "INVALID_ID", "HSN/SAC ID must be a UUID.")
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
		var code, codeType, createdBy string
		if err := tx.QueryRowxContext(r.Context(), `SELECT code, code_type, created_by::text FROM tax_hsn_sac_master WHERE id=$1 FOR UPDATE`, itemID).Scan(&code, &codeType, &createdBy); err != nil {
			return err
		}
		if createdBy == actorID && in.Decision == "approved" {
			return errors.New("SELF_APPROVAL_FORBIDDEN: creator cannot approve their own HSN/SAC entry")
		}
		if in.Decision == "approved" {
			if _, err := tx.ExecContext(r.Context(), `UPDATE tax_hsn_sac_master SET effective_to=now(), status='expired', updated_at=now() WHERE code=$1 AND code_type=$2 AND status='approved' AND effective_to IS NULL AND id<>$3::uuid`, code, codeType, itemID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE tax_hsn_sac_master SET status=$2, approved_by=$3::uuid, approved_at=now(), updated_at=now() WHERE id=$1::uuid`, itemID, in.Decision, actorID); err != nil {
			return err
		}
		return recordAuditTx(r.Context(), tx, "tax_hsn_sac", itemID, in.Decision, actorID, in.Reason, map[string]any{"code": code})
	})
	if err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"id": itemID, "status": in.Decision})
}

// --- GST Tax Rules ---

func (s *Service) ListTaxRules(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.authorizeRead(r.Context(), actorID); err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	rows := []map[string]any{}
	qRows, err := s.db.QueryxContext(r.Context(), `SELECT id::text, rule_name, scope_type, COALESCE(category_slug,'') AS category_slug,
		COALESCE(product_id::text,'') AS product_id, COALESCE(service_id::text,'') AS service_id,
		COALESCE(hsn_sac_code,'') AS hsn_sac_code, gst_rate_bps, cess_bps, is_tax_inclusive, is_exempt, is_nil_rated,
		is_section_9_5, tcs_applicable, tds_applicable, liability_owner, COALESCE(state_code,'') AS state_code,
		effective_from, effective_to, status, COALESCE(rejection_reason,'') AS rejection_reason,
		COALESCE(ca_reference,'') AS ca_reference, created_by::text, COALESCE(approved_by::text,'') AS approved_by,
		approved_at, created_at
		FROM tax_rules ORDER BY created_at DESC LIMIT 200`)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load tax rules.")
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

func (s *Service) CreateTaxRule(w http.ResponseWriter, r *http.Request, actorID string) {
	var in struct {
		RuleName       string `json:"rule_name"`
		ScopeType      string `json:"scope_type"`
		CategorySlug   string `json:"category_slug"`
		ProductID      string `json:"product_id"`
		ServiceID      string `json:"service_id"`
		HSNSACCode     string `json:"hsn_sac_code"`
		GSTRateBps     int    `json:"gst_rate_bps"`
		CessBps        int    `json:"cess_bps"`
		IsTaxInclusive bool   `json:"is_tax_inclusive"`
		IsExempt       bool   `json:"is_exempt"`
		IsNilRated     bool   `json:"is_nil_rated"`
		IsSection95    bool   `json:"is_section_9_5"`
		TCSApplicable  bool   `json:"tcs_applicable"`
		TDSApplicable  bool   `json:"tds_applicable"`
		LiabilityOwner string `json:"liability_owner"`
		StateCode      string `json:"state_code"`
		CAReference    string `json:"ca_reference"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, 400, "INVALID_REQUEST", "Invalid JSON payload.")
		return
	}
	if in.IsSection95 {
		in.LiabilityOwner = "platform_eco"
		in.TCSApplicable = false
	} else if in.LiabilityOwner == "" {
		in.LiabilityOwner = "merchant"
	}
	var id string
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.configure"); err != nil {
			return err
		}
		if err := tx.QueryRowxContext(r.Context(), `INSERT INTO tax_rules(
			rule_name, scope_type, category_slug, product_id, service_id, hsn_sac_code,
			gst_rate_bps, cess_bps, is_tax_inclusive, is_exempt, is_nil_rated, is_section_9_5,
			tcs_applicable, tds_applicable, liability_owner, state_code, ca_reference, status, created_by
		) VALUES($1,$2,NULLIF($3,''),NULLIF($4,'')::uuid,NULLIF($5,'')::uuid,NULLIF($6,''),
			$7,$8,$9,$10,$11,$12,$13,$14,$15,NULLIF($16,''),NULLIF($17,''),'pending_approval',$18)
		RETURNING id::text`,
			strings.TrimSpace(in.RuleName), strings.TrimSpace(in.ScopeType), strings.TrimSpace(in.CategorySlug),
			strings.TrimSpace(in.ProductID), strings.TrimSpace(in.ServiceID), strings.TrimSpace(in.HSNSACCode),
			in.GSTRateBps, in.CessBps, in.IsTaxInclusive, in.IsExempt, in.IsNilRated, in.IsSection95,
			in.TCSApplicable, in.TDSApplicable, in.LiabilityOwner, strings.TrimSpace(in.StateCode),
			strings.TrimSpace(in.CAReference), actorID).Scan(&id); err != nil {
			return err
		}
		return recordAuditTx(r.Context(), tx, "tax_rule", id, "created", actorID, in.CAReference, map[string]any{"rule_name": in.RuleName, "gst_rate_bps": in.GSTRateBps})
	})
	if err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"id": id, "status": "pending_approval"})
}

func (s *Service) DecideTaxRule(w http.ResponseWriter, r *http.Request, actorID, ruleID string) {
	if _, err := uuid.Parse(ruleID); err != nil {
		writeError(w, 400, "INVALID_ID", "Rule ID must be a UUID.")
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
		var scopeType, catSlug, prodID, srvID, stateCode, createdBy, status string
		if err := tx.QueryRowxContext(r.Context(), `SELECT scope_type, COALESCE(category_slug,''), COALESCE(product_id::text,''), COALESCE(service_id::text,''), COALESCE(state_code,''), created_by::text, status FROM tax_rules WHERE id=$1 FOR UPDATE`, ruleID).
			Scan(&scopeType, &catSlug, &prodID, &srvID, &stateCode, &createdBy, &status); err != nil {
			return err
		}
		if createdBy == actorID && in.Decision == "approved" {
			return errors.New("SELF_APPROVAL_FORBIDDEN: creator cannot approve their own tax rule")
		}
		if status != "draft" && status != "pending_approval" {
			return errors.New("INVALID_STATE: rule is not pending approval")
		}
		if in.Decision == "approved" {
			var overlap bool
			if err := tx.GetContext(r.Context(), &overlap, `SELECT EXISTS(
				SELECT 1 FROM tax_rules
				WHERE id <> $1::uuid AND status = 'approved' AND effective_to IS NULL
				  AND scope_type = $2
				  AND COALESCE(category_slug,'') = $3
				  AND COALESCE(product_id::text,'') = $4
				  AND COALESCE(service_id::text,'') = $5
				  AND COALESCE(state_code,'') = $6
			)`, ruleID, scopeType, catSlug, prodID, srvID, stateCode); err != nil {
				return err
			}
			if overlap {
				return errors.New("OVERLAP: an active approved tax rule already exists for this exact scope and state")
			}
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE tax_rules SET status=$2, rejection_reason=NULLIF($3,''), approved_by=$4::uuid, approved_at=now(), updated_at=now() WHERE id=$1::uuid`, ruleID, in.Decision, strings.TrimSpace(in.Reason), actorID); err != nil {
			return err
		}
		return recordAuditTx(r.Context(), tx, "tax_rule", ruleID, in.Decision, actorID, in.Reason, nil)
	})
	if err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"id": ruleID, "status": in.Decision})
}

// --- Dry-Run Tax Calculation Simulator (Integer Paise) ---

type TaxPreviewInput struct {
	AmountMinor        int64  `json:"amount_minor"`
	GSTRateBps         int64  `json:"gst_rate_bps"`
	CessBps            int64  `json:"cess_bps"`
	IsTaxInclusive     bool   `json:"is_tax_inclusive"`
	IsExempt           bool   `json:"is_exempt"`
	IsNilRated         bool   `json:"is_nil_rated"`
	IsSection95        bool   `json:"is_section_9_5"`
	MerchantClass      string `json:"merchant_classification"` // regular_gst | composition | unregistered_eligible | exempt | other_service
	IsRestaurant       bool   `json:"is_restaurant"`
	SupplierStateCode  string `json:"supplier_state_code"`
	RecipientStateCode string `json:"recipient_state_code"`
}

type TaxPreviewResult struct {
	TaxableValueMinor int64    `json:"taxable_value_minor"`
	CGSTMinor         int64    `json:"cgst_minor"`
	SGSTMinor         int64    `json:"sgst_minor"`
	IGSTMinor         int64    `json:"igst_minor"`
	CessMinor         int64    `json:"cess_minor"`
	TotalTaxMinor     int64    `json:"total_tax_minor"`
	GrandTotalMinor   int64    `json:"grand_total_minor"`
	LiabilityOwner    string   `json:"liability_owner"`
	TCSApplicable     bool     `json:"tcs_applicable"`
	DocumentTypeHint  string   `json:"document_type_hint"`
	Warnings          []string `json:"warnings,omitempty"`
}

func roundHalfUp(numerator, denominator int64) int64 {
	if denominator <= 0 {
		return 0
	}
	return (numerator + denominator/2) / denominator
}

// CalculateTaxPreview performs a deterministic integer-paise dry-run GST simulation.
func CalculateTaxPreview(in TaxPreviewInput) TaxPreviewResult {
	res := TaxPreviewResult{
		TaxableValueMinor: in.AmountMinor,
		GrandTotalMinor:   in.AmountMinor,
		LiabilityOwner:    "merchant",
		TCSApplicable:     true,
		DocumentTypeHint:  "merchant_tax_invoice",
	}

	interstate := in.SupplierStateCode != "" && in.RecipientStateCode != "" && in.SupplierStateCode != in.RecipientStateCode

	// Section 9(5) restaurant ECO rule applies regardless of merchant GST registration.
	if in.IsSection95 || in.IsRestaurant {
		res.LiabilityOwner = "platform_eco"
		res.TCSApplicable = false
		res.DocumentTypeHint = "eco_section_9_5_invoice"
	} else {
		switch in.MerchantClass {
		case "composition":
			res.DocumentTypeHint = "composition_bill_of_supply"
			if interstate {
				res.Warnings = append(res.Warnings, "Interstate supply is restricted for composition merchants.")
			}
			return res
		case "unregistered_eligible":
			res.TCSApplicable = false
			res.DocumentTypeHint = "commercial_bill_of_supply"
			if interstate {
				res.Warnings = append(res.Warnings, "Interstate supply is restricted for unregistered goods suppliers.")
			}
			return res
		case "exempt":
			res.TCSApplicable = false
			res.DocumentTypeHint = "exempt_bill_of_supply"
			return res
		}
	}

	if in.IsExempt || in.IsNilRated || (in.GSTRateBps == 0 && in.CessBps == 0) {
		res.TCSApplicable = false
		if res.DocumentTypeHint == "merchant_tax_invoice" {
			res.DocumentTypeHint = "exempt_bill_of_supply"
		}
		return res
	}

	totalRateBps := in.GSTRateBps + in.CessBps
	var gstTotal, cessTotal int64
	if in.IsTaxInclusive {
		taxable := roundHalfUp(in.AmountMinor*10000, 10000+totalRateBps)
		totalTax := in.AmountMinor - taxable
		res.TaxableValueMinor = taxable
		cessTotal = roundHalfUp(totalTax*in.CessBps, totalRateBps)
		gstTotal = totalTax - cessTotal
		res.GrandTotalMinor = in.AmountMinor
	} else {
		res.TaxableValueMinor = in.AmountMinor
		gstTotal = roundHalfUp(in.AmountMinor*in.GSTRateBps, 10000)
		cessTotal = roundHalfUp(in.AmountMinor*in.CessBps, 10000)
		res.GrandTotalMinor = in.AmountMinor + gstTotal + cessTotal
	}

	res.CessMinor = cessTotal
	if interstate {
		res.IGSTMinor = gstTotal
	} else {
		res.CGSTMinor = gstTotal / 2
		res.SGSTMinor = gstTotal - res.CGSTMinor
	}
	res.TotalTaxMinor = res.CGSTMinor + res.SGSTMinor + res.IGSTMinor + res.CessMinor
	return res
}

func (s *Service) SimulateTax(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.authorizeRead(r.Context(), actorID); err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	var in TaxPreviewInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.AmountMinor < 0 || in.GSTRateBps < 0 || in.CessBps < 0 {
		writeError(w, 400, "INVALID_REQUEST", "Valid non-negative simulation amounts and rates are required.")
		return
	}
	writeJSON(w, 200, CalculateTaxPreview(in))
}
