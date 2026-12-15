package billing

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"abashyaka/backend/internal/financialledger"
	"abashyaka/backend/pkg/database"
)

type Service struct {
	db *database.DB
}

func NewService(db *database.DB) *Service {
	return &Service{db: db}
}

type BillingDocument struct {
	ID                 string `db:"id" json:"id"`
	OrderID            string `db:"order_id" json:"order_id"`
	OrderSource        string `db:"order_source" json:"order_source"`
	CustomerUserID     string `db:"customer_user_id" json:"customer_user_id"`
	SellerBusinessID   string `db:"seller_business_id" json:"seller_business_id"`
	IssuerType         string `db:"issuer_type" json:"issuer_type"`
	DocumentType       string `db:"document_type" json:"document_type"`
	OriginalDocumentID string `db:"original_document_id" json:"original_document_id,omitempty"`
	FinancialYear      string `db:"financial_year" json:"financial_year"`
	DocumentNumber     string `db:"document_number" json:"document_number"`
	SupplierLegalName  string `db:"supplier_legal_name" json:"supplier_legal_name"`
	SupplierAddress    string `db:"supplier_address" json:"supplier_address"`
	SupplierGSTIN      string `db:"supplier_gstin" json:"supplier_gstin,omitempty"`
	RecipientName      string `db:"recipient_name" json:"recipient_name"`
	RecipientAddress   string `db:"recipient_address" json:"recipient_address"`
	PlaceOfSupplyState string `db:"place_of_supply_state" json:"place_of_supply_state"`
	TaxableTotalMinor  int64  `db:"taxable_total_minor" json:"taxable_total_minor"`
	CGSTMinor          int64  `db:"cgst_minor" json:"cgst_minor"`
	SGSTMinor          int64  `db:"sgst_minor" json:"sgst_minor"`
	IGSTMinor          int64  `db:"igst_minor" json:"igst_minor"`
	CessMinor          int64  `db:"cess_minor" json:"cess_minor"`
	TotalTaxMinor      int64  `db:"total_tax_minor" json:"total_tax_minor"`
	GrandTotalMinor    int64  `db:"grand_total_minor" json:"grand_total_minor"`
	Currency           string `db:"currency" json:"currency"`
	IsReverseCharge    bool   `db:"is_reverse_charge" json:"is_reverse_charge"`
	IsSyntheticQA      bool   `db:"is_synthetic_qa" json:"is_synthetic_qa"`
	Status             string `db:"status" json:"status"`
	PDFStatus          string `db:"pdf_status" json:"pdf_status"`
	PDFObjectKey       string `db:"pdf_object_key" json:"pdf_object_key,omitempty"`
	PDFSHA256          string `db:"pdf_sha256" json:"pdf_sha256,omitempty"`
	IssuedAt           string `db:"issued_at" json:"issued_at"`

	// Enriched order/snapshot context for ORDER BILL SUMMARY PDF rendering
	OrderReferenceCode    string `db:"-" json:"-"`
	OrderDate             string `db:"-" json:"-"`
	PaymentMethod         string `db:"-" json:"-"`
	MerchantName          string `db:"-" json:"-"`
	MerchantGSTIN         string `db:"-" json:"-"`
	MerchantFSSAI         string `db:"-" json:"-"`
	RecipientPhone        string `db:"-" json:"-"`
	PlatformGSTIN         string `db:"-" json:"-"`
	PlatformFSSAI         string `db:"-" json:"-"`
	ItemGrossMinor        int64  `db:"-" json:"-"`
	MerchantDiscountMinor int64  `db:"-" json:"-"`
	DeliveryFeeMinor      int64  `db:"-" json:"-"`
	DeliveryTaxMinor      int64  `db:"-" json:"-"`
	PlatformFeeMinor      int64  `db:"-" json:"-"`
	PlatformFeeTaxMinor   int64  `db:"-" json:"-"`
	SnapTaxableTotalMinor int64  `db:"-" json:"-"`
	SnapCGSTMinor         int64  `db:"-" json:"-"`
	SnapSGSTMinor         int64  `db:"-" json:"-"`
	SnapIGSTMinor         int64  `db:"-" json:"-"`
	SnapTotalTaxMinor     int64  `db:"-" json:"-"`
	SnapGrandTotalMinor   int64  `db:"-" json:"-"`
	PricingMethod         string `db:"-" json:"-"`
}

type BillingDocumentLine struct {
	LineIndex         int    `db:"line_index" json:"line_index"`
	Description       string `db:"description" json:"description"`
	HSNSACCode        string `db:"hsn_sac_code" json:"hsn_sac_code,omitempty"`
	Quantity          int    `db:"quantity" json:"quantity"`
	UnitLabel         string `db:"unit_label" json:"unit_label"`
	UnitPriceMinor    int64  `db:"unit_price_minor" json:"unit_price_minor"`
	DiscountMinor     int64  `db:"discount_minor" json:"discount_minor"`
	TaxableValueMinor int64  `db:"taxable_value_minor" json:"taxable_value_minor"`
	GSTRateBps        int    `db:"gst_rate_bps" json:"gst_rate_bps"`
	CGSTMinor         int64  `db:"cgst_minor" json:"cgst_minor"`
	SGSTMinor         int64  `db:"sgst_minor" json:"sgst_minor"`
	IGSTMinor         int64  `db:"igst_minor" json:"igst_minor"`
	CessMinor         int64  `db:"cess_minor" json:"cess_minor"`
	LineTotalMinor    int64  `db:"line_total_minor" json:"line_total_minor"`
}

// IndianFinancialYear returns YYYY-YY (Apr 1 to Mar 31).
func IndianFinancialYear(t time.Time) string {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	if loc != nil {
		t = t.In(loc)
	}
	year := t.Year()
	if t.Month() < time.April {
		year--
	}
	return fmt.Sprintf("%04d-%02d", year, (year+1)%100)
}

func allocateSequenceTx(ctx context.Context, tx *sqlx.Tx, supplierKey, businessID, docType, fy, prefix string) (string, string, error) {
	if _, err := tx.ExecContext(ctx, `INSERT INTO billing_invoice_series(supplier_key, business_id, document_type, financial_year, prefix, next_sequence)
		VALUES($1, NULLIF($2,'')::uuid, $3, $4, $5, 1) ON CONFLICT (supplier_key, document_type, financial_year) DO NOTHING`,
		supplierKey, businessID, docType, fy, prefix); err != nil {
		return "", "", err
	}
	var seriesID, storedPrefix string
	var seq int64
	if err := tx.QueryRowxContext(ctx, `SELECT id::text, prefix, next_sequence FROM billing_invoice_series
		WHERE supplier_key=$1 AND document_type=$2 AND financial_year=$3 FOR UPDATE`,
		supplierKey, docType, fy).Scan(&seriesID, &storedPrefix, &seq); err != nil {
		return "", "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE billing_invoice_series SET next_sequence = next_sequence + 1 WHERE id=$1::uuid`, seriesID); err != nil {
		return "", "", err
	}
	return seriesID, fmt.Sprintf("%s/%s/%06d", storedPrefix, fy, seq), nil
}

func docTypeForMerchantClass(class string, isSection95 bool) (issuerType, docType, prefix string) {
	if isSection95 {
		return "platform_eco", "tax_invoice", "ABH-ECO"
	}
	switch class {
	case "regular_gst":
		return "merchant", "tax_invoice", "MRC-INV"
	case "composition":
		return "merchant", "bill_of_supply", "MRC-BOS"
	case "unregistered_eligible":
		return "merchant", "commercial_bill", "MRC-BIL"
	default:
		return "merchant", "bill_of_supply", "MRC-EXM"
	}
}

// IssueDocumentsForOrderTx creates supplier-specific immutable billing documents from an order_tax_snapshot.
func IssueDocumentsForOrderTx(ctx context.Context, tx *sqlx.Tx, orderID, orderSource, actorID string, atTime time.Time) ([]BillingDocument, error) {
	if atTime.IsZero() {
		atTime = time.Now().UTC()
	}
	var snap struct {
		ID                  string         `db:"id"`
		CustomerUserID      string         `db:"customer_user_id"`
		SellerBusinessID    string         `db:"seller_business_id"`
		MerchantProfileID   sql.NullString `db:"merchant_tax_profile_id"`
		SupplierGSTIN       sql.NullString `db:"supplier_gstin"`
		PlatformGSTIN       sql.NullString `db:"platform_gstin"`
		PlaceOfSupplyState  string         `db:"place_of_supply_state"`
		DeliveryFeeMinor    int64          `db:"delivery_fee_minor"`
		DeliveryTaxMinor    int64          `db:"delivery_tax_minor"`
		PlatformFeeMinor    int64          `db:"platform_fee_minor"`
		PlatformFeeTaxMinor int64          `db:"platform_fee_tax_minor"`
		IsSyntheticQA       bool           `db:"is_synthetic_qa"`
		ProfileAsOf         time.Time      `db:"profile_as_of"`
	}
	err := tx.QueryRowxContext(ctx, `SELECT id::text, customer_user_id::text, seller_business_id::text,
		merchant_tax_profile_id::text, supplier_gstin, platform_gstin, place_of_supply_state,
		delivery_fee_minor, delivery_tax_minor, platform_fee_minor, platform_fee_tax_minor, is_synthetic_qa,
		COALESCE((SELECT q.created_at FROM checkout_tax_snapshots q WHERE q.id=quote_snapshot_id),created_at) AS profile_as_of
		FROM order_tax_snapshots WHERE order_id=$1::uuid AND order_source=$2`, orderID, orderSource).StructScan(&snap)
	if err != nil {
		return nil, fmt.Errorf("order tax snapshot not found for billing: %w", err)
	}

	var merchantClass, merchantLegalName, merchantAddr string
	if snap.MerchantProfileID.Valid {
		_ = tx.QueryRowxContext(ctx, `SELECT p.gst_classification, p.legal_business_name, COALESCE(b.address_text,'Odisha, India')
			FROM merchant_tax_profiles p JOIN businesses b ON b.id=p.business_id WHERE p.id=$1::uuid`, snap.MerchantProfileID.String).
			Scan(&merchantClass, &merchantLegalName, &merchantAddr)
	}
	if merchantLegalName == "" {
		merchantLegalName = "Abashyaka Partner"
		merchantAddr = "Odisha, India"
	}

	var platLegalName, platAddr string
	if err := tx.QueryRowxContext(ctx, `SELECT legal_name, registered_address FROM platform_legal_profiles
		WHERE status IN ('approved','superseded') AND approved_at <= $1
			AND effective_from <= $1 AND (effective_to IS NULL OR effective_to > $1)
			AND (NOT is_synthetic_profile OR $2)
		ORDER BY is_synthetic_profile DESC,approved_at DESC,id LIMIT 1`, snap.ProfileAsOf, snap.IsSyntheticQA).Scan(&platLegalName, &platAddr); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if platLegalName == "" {
		platLegalName = "Abashyaka Platform (Draft)"
		platAddr = "Cuttack, Odisha, India"
	}

	type lineRow struct {
		LineIndex         int            `db:"line_index"`
		Description       string         `db:"description"`
		HSNSACCode        sql.NullString `db:"hsn_sac_code"`
		Quantity          int            `db:"quantity"`
		UnitPriceMinor    int64          `db:"unit_price_minor"`
		DiscountMinor     int64          `db:"discount_minor"`
		TaxableValueMinor int64          `db:"taxable_value_minor"`
		GSTRateBps        int            `db:"gst_rate_bps"`
		CGSTMinor         int64          `db:"cgst_minor"`
		SGSTMinor         int64          `db:"sgst_minor"`
		IGSTMinor         int64          `db:"igst_minor"`
		CessMinor         int64          `db:"cess_minor"`
		LiabilityOwner    string         `db:"liability_owner"`
		IsSection95       bool           `db:"is_section_9_5"`
	}
	var allLines []lineRow
	if err := tx.SelectContext(ctx, &allLines, `SELECT line_index, description, hsn_sac_code, quantity, unit_price_minor,
		discount_minor, taxable_value_minor, gst_rate_bps, cgst_minor, sgst_minor, igst_minor, cess_minor,
		liability_owner, is_section_9_5 FROM order_line_tax_components WHERE order_snapshot_id=$1::uuid ORDER BY line_index`, snap.ID); err != nil {
		return nil, err
	}

	// Group by issuerType + docType
	type groupKey struct {
		issuerType, docType, prefix, supplierKey, businessID string
	}
	groups := map[groupKey][]lineRow{}
	for _, l := range allLines {
		issuer, docType, prefix := docTypeForMerchantClass(merchantClass, l.IsSection95)
		sKey := "platform_eco"
		bID := ""
		if issuer == "merchant" {
			sKey = "merchant:" + snap.SellerBusinessID
			bID = snap.SellerBusinessID
		}
		k := groupKey{issuer, docType, prefix, sKey, bID}
		groups[k] = append(groups[k], l)
	}

	fy := IndianFinancialYear(atTime)
	issuedDocs := make([]BillingDocument, 0, len(groups)+1)

	for k, gLines := range groups {
		idemKey := fmt.Sprintf("order:%s:%s:%s:%s", orderSource, orderID, k.issuerType, k.docType)
		var existing BillingDocument
		if err := tx.QueryRowxContext(ctx, `SELECT id::text, order_id::text, order_source, customer_user_id::text, seller_business_id::text,
			issuer_type, document_type, COALESCE(original_document_id::text,'') AS original_document_id, financial_year, document_number,
			supplier_legal_name, supplier_address, COALESCE(supplier_gstin,'') AS supplier_gstin, recipient_name, recipient_address,
			place_of_supply_state, taxable_total_minor, cgst_minor, sgst_minor, igst_minor, cess_minor, total_tax_minor, grand_total_minor,
			currency, is_reverse_charge, is_synthetic_qa, status, pdf_status, COALESCE(pdf_object_key,'') AS pdf_object_key,
			COALESCE(pdf_sha256,'') AS pdf_sha256, issued_at::text
			FROM billing_documents WHERE idempotency_key=$1`, idemKey).StructScan(&existing); err == nil {
			issuedDocs = append(issuedDocs, existing)
			continue
		}

		seriesID, docNum, err := allocateSequenceTx(ctx, tx, k.supplierKey, k.businessID, k.docType, fy, k.prefix)
		if err != nil {
			return nil, err
		}

		supName, supAddr, supGSTIN := merchantLegalName, merchantAddr, snap.SupplierGSTIN.String
		if k.issuerType != "merchant" {
			supName, supAddr, supGSTIN = platLegalName, platAddr, snap.PlatformGSTIN.String
		}

		var taxable, cgst, sgst, igst, cess int64
		for _, gl := range gLines {
			taxable += gl.TaxableValueMinor
			cgst += gl.CGSTMinor
			sgst += gl.SGSTMinor
			igst += gl.IGSTMinor
			cess += gl.CessMinor
		}
		totalTax := cgst + sgst + igst + cess
		grand := taxable + totalTax

		var custName, custAddr string
		_ = tx.QueryRowxContext(ctx, `
			SELECT
				COALESCE(NULLIF(o.delivery_address_snapshot->>'recipient_name',''), NULLIF(o.delivery_address_snapshot->>'contact_name',''), NULLIF(u.display_name,''), 'Customer'),
				COALESCE(NULLIF(o.delivery_address,''), NULLIF(o.delivery_address_snapshot->>'formatted_address',''), 'Delivery Address')
			FROM customer_orders o
			LEFT JOIN users u ON u.id = o.customer_user_id
			WHERE o.id = $1::uuid`, orderID).Scan(&custName, &custAddr)
		if custName == "" {
			custName = "Customer"
		}
		if custAddr == "" {
			custAddr = "Delivery Address"
		}

		docID := uuid.NewString()
		_, err = tx.ExecContext(ctx, `INSERT INTO billing_documents(
			id, order_id, order_source, order_tax_snapshot_id, customer_user_id, seller_business_id,
			issuer_type, document_type, series_id, financial_year, document_number, idempotency_key,
			supplier_legal_name, supplier_address, supplier_gstin, recipient_name, recipient_address,
			place_of_supply_state, taxable_total_minor, cgst_minor, sgst_minor, igst_minor, cess_minor,
			total_tax_minor, grand_total_minor, currency, is_reverse_charge, is_synthetic_qa, status, pdf_status
		) VALUES($1::uuid,$2::uuid,$3,$4::uuid,$5::uuid,$6::uuid,$7,$8,$9::uuid,$10,$11,$12,
			$13,$14,NULLIF($15,''),$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,'INR',false,$26,'issued','pending')`,
			docID, orderID, orderSource, snap.ID, snap.CustomerUserID, snap.SellerBusinessID,
			k.issuerType, k.docType, seriesID, fy, docNum, idemKey,
			supName, supAddr, supGSTIN, custName, custAddr, snap.PlaceOfSupplyState,
			taxable, cgst, sgst, igst, cess, totalTax, grand, snap.IsSyntheticQA)
		if err != nil {
			return nil, err
		}
		for idx, gl := range gLines {
			lineTotal := gl.TaxableValueMinor + gl.CGSTMinor + gl.SGSTMinor + gl.IGSTMinor + gl.CessMinor
			if _, err := tx.ExecContext(ctx, `INSERT INTO billing_document_lines(
				document_id, line_index, description, hsn_sac_code, quantity, unit_label,
				unit_price_minor, discount_minor, taxable_value_minor, gst_rate_bps,
				cgst_minor, sgst_minor, igst_minor, cess_minor, line_total_minor
			) VALUES($1::uuid,$2,$3,NULLIF($4,''),$5,'unit',$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
				docID, idx, gl.Description, gl.HSNSACCode.String, gl.Quantity,
				gl.UnitPriceMinor, gl.DiscountMinor, gl.TaxableValueMinor, gl.GSTRateBps,
				gl.CGSTMinor, gl.SGSTMinor, gl.IGSTMinor, gl.CessMinor, lineTotal); err != nil {
				return nil, err
			}
		}
		_, _ = tx.ExecContext(ctx, `INSERT INTO billing_document_audit_events(document_id, event_type, actor_user_id, reason)
			VALUES($1::uuid,'issued',NULLIF($2,'')::uuid,'Issued from immutable order tax snapshot')`, docID, actorID)

		issuedDocs = append(issuedDocs, BillingDocument{
			ID: docID, OrderID: orderID, OrderSource: orderSource, CustomerUserID: snap.CustomerUserID,
			SellerBusinessID: snap.SellerBusinessID, IssuerType: k.issuerType, DocumentType: k.docType,
			FinancialYear: fy, DocumentNumber: docNum, SupplierLegalName: supName, SupplierAddress: supAddr,
			SupplierGSTIN: supGSTIN, RecipientName: custName, RecipientAddress: custAddr,
			PlaceOfSupplyState: snap.PlaceOfSupplyState, TaxableTotalMinor: taxable,
			CGSTMinor: cgst, SGSTMinor: sgst, IGSTMinor: igst, CessMinor: cess,
			TotalTaxMinor: totalTax, GrandTotalMinor: grand, Currency: "INR",
			IsSyntheticQA: snap.IsSyntheticQA, Status: "issued", PDFStatus: "pending",
		})
	}

	return issuedDocs, nil
}

// IssueCreditNoteTx issues an immutable credit note against an issued document, enforcing cumulative bounds.
func IssueCreditNoteTx(ctx context.Context, tx *sqlx.Tx, originalDocID, idempotencyKey, actorID, reason string, refundGrandMinor int64, atTime time.Time) (BillingDocument, error) {
	if atTime.IsZero() {
		atTime = time.Now().UTC()
	}
	var orig BillingDocument
	if err := tx.QueryRowxContext(ctx, `SELECT id::text, order_id::text, order_source, customer_user_id::text, seller_business_id::text,
		issuer_type, document_type, COALESCE(original_document_id::text,'') AS original_document_id, financial_year, document_number,
		supplier_legal_name, supplier_address, COALESCE(supplier_gstin,'') AS supplier_gstin, recipient_name, recipient_address,
		place_of_supply_state, taxable_total_minor, cgst_minor, sgst_minor, igst_minor, cess_minor, total_tax_minor, grand_total_minor,
		currency, is_reverse_charge, is_synthetic_qa, status, pdf_status, COALESCE(pdf_object_key,'') AS pdf_object_key,
		COALESCE(pdf_sha256,'') AS pdf_sha256, issued_at::text
		FROM billing_documents WHERE id=$1::uuid FOR UPDATE`, originalDocID).StructScan(&orig); err != nil {
		return BillingDocument{}, err
	}
	if orig.DocumentType == "credit_note" || orig.Status != "issued" {
		return BillingDocument{}, errors.New("INVALID_STATE: credit note requires an active issued original document")
	}
	if refundGrandMinor <= 0 {
		return BillingDocument{}, errors.New("VALIDATION_ERROR: credit note amount must be positive")
	}

	var existing BillingDocument
	if err := tx.QueryRowxContext(ctx, `SELECT id::text, order_id::text, order_source, customer_user_id::text, seller_business_id::text,
		issuer_type, document_type, COALESCE(original_document_id::text,'') AS original_document_id, financial_year, document_number,
		supplier_legal_name, supplier_address, COALESCE(supplier_gstin,'') AS supplier_gstin, recipient_name, recipient_address,
		place_of_supply_state, taxable_total_minor, cgst_minor, sgst_minor, igst_minor, cess_minor, total_tax_minor, grand_total_minor,
		currency, is_reverse_charge, is_synthetic_qa, status, pdf_status, COALESCE(pdf_object_key,'') AS pdf_object_key,
		COALESCE(pdf_sha256,'') AS pdf_sha256, issued_at::text
		FROM billing_documents WHERE idempotency_key=$1`, idempotencyKey).StructScan(&existing); err == nil {
		if existing.DocumentType != "credit_note" || existing.OriginalDocumentID != originalDocID || existing.GrandTotalMinor != refundGrandMinor {
			return BillingDocument{}, errors.New("CREDIT_NOTE_IDEMPOTENCY_CONFLICT: existing document does not match the requested credit")
		}
		return existing, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return BillingDocument{}, err
	}

	var priorGrand, priorTaxable, priorCGST, priorSGST, priorIGST, priorCess int64
	if err := tx.QueryRowxContext(ctx, `SELECT COALESCE(SUM(grand_total_minor),0), COALESCE(SUM(taxable_total_minor),0),
		COALESCE(SUM(cgst_minor),0), COALESCE(SUM(sgst_minor),0), COALESCE(SUM(igst_minor),0), COALESCE(SUM(cess_minor),0)
		FROM billing_documents WHERE original_document_id=$1::uuid AND document_type='credit_note' AND status='issued'`,
		originalDocID).Scan(&priorGrand, &priorTaxable, &priorCGST, &priorSGST, &priorIGST, &priorCess); err != nil {
		return BillingDocument{}, err
	}
	remaining := orig.GrandTotalMinor - priorGrand
	if remaining < refundGrandMinor {
		return BillingDocument{}, errors.New("CREDIT_LIMIT_EXCEEDED: cumulative credit notes exceed original document amount")
	}
	components, err := allocateCreditComponents(refundGrandMinor, remaining, [5]int64{
		orig.TaxableTotalMinor - priorTaxable, orig.CGSTMinor - priorCGST, orig.SGSTMinor - priorSGST,
		orig.IGSTMinor - priorIGST, orig.CessMinor - priorCess,
	})
	if err != nil {
		return BillingDocument{}, err
	}
	taxable, cgst, sgst, igst, cess := components[0], components[1], components[2], components[3], components[4]
	totalTax := cgst + sgst + igst + cess

	fy := IndianFinancialYear(atTime)
	sKey := orig.IssuerType
	bID := ""
	if orig.IssuerType == "merchant" {
		sKey = "merchant:" + orig.SellerBusinessID
		bID = orig.SellerBusinessID
	}
	seriesID, docNum, err := allocateSequenceTx(ctx, tx, sKey, bID, "credit_note", fy, "CRN")
	if err != nil {
		return BillingDocument{}, err
	}

	cnID := uuid.NewString()
	_, err = tx.ExecContext(ctx, `INSERT INTO billing_documents(
		id, order_id, order_source, customer_user_id, seller_business_id,
		issuer_type, document_type, original_document_id, series_id, financial_year, document_number, idempotency_key,
		supplier_legal_name, supplier_address, supplier_gstin, recipient_name, recipient_address,
		place_of_supply_state, taxable_total_minor, cgst_minor, sgst_minor, igst_minor, cess_minor,
		total_tax_minor, grand_total_minor, currency, is_reverse_charge, is_synthetic_qa, status, pdf_status
	) VALUES($1::uuid,$2::uuid,$3,$4::uuid,$5::uuid,$6,'credit_note',$7::uuid,$8::uuid,$9,$10,$11,
		$12,$13,NULLIF($14,''),$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,'INR',false,$25,'issued','pending')`,
		cnID, orig.OrderID, orig.OrderSource, orig.CustomerUserID, orig.SellerBusinessID,
		orig.IssuerType, originalDocID, seriesID, fy, docNum, idempotencyKey,
		orig.SupplierLegalName, orig.SupplierAddress, orig.SupplierGSTIN, orig.RecipientName, orig.RecipientAddress,
		orig.PlaceOfSupplyState, taxable, cgst, sgst, igst, cess, totalTax, refundGrandMinor, orig.IsSyntheticQA)
	if err != nil {
		return BillingDocument{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO billing_document_lines(
		document_id, line_index, description, quantity, unit_label, unit_price_minor, discount_minor,
		taxable_value_minor, gst_rate_bps, cgst_minor, sgst_minor, igst_minor, cess_minor, line_total_minor
	) VALUES($1::uuid,0,$2,1,'unit',$3,0,$3,0,$4,$5,$6,$7,$8)`,
		cnID, "Credit note adjustment: "+reason, taxable, cgst, sgst, igst, cess, refundGrandMinor); err != nil {
		return BillingDocument{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO billing_document_audit_events(document_id, event_type, actor_user_id, reason)
		VALUES($1::uuid,'issued',NULLIF($2,'')::uuid,$3)`, cnID, actorID, reason); err != nil {
		return BillingDocument{}, err
	}

	return BillingDocument{
		ID: cnID, OrderID: orig.OrderID, OrderSource: orig.OrderSource, CustomerUserID: orig.CustomerUserID,
		SellerBusinessID: orig.SellerBusinessID, IssuerType: orig.IssuerType, DocumentType: "credit_note",
		OriginalDocumentID: originalDocID, FinancialYear: fy, DocumentNumber: docNum,
		SupplierLegalName: orig.SupplierLegalName, SupplierAddress: orig.SupplierAddress, SupplierGSTIN: orig.SupplierGSTIN,
		RecipientName: orig.RecipientName, RecipientAddress: orig.RecipientAddress, PlaceOfSupplyState: orig.PlaceOfSupplyState,
		TaxableTotalMinor: taxable, CGSTMinor: cgst, SGSTMinor: sgst, IGSTMinor: igst, CessMinor: cess,
		TotalTaxMinor: totalTax, GrandTotalMinor: refundGrandMinor, Currency: "INR",
		IsSyntheticQA: orig.IsSyntheticQA, Status: "issued", PDFStatus: "pending",
	}, nil
}

// allocateCreditComponents divides a credit across the remaining original
// taxable and tax components. Adjacent cumulative intervals share a rounding
// boundary, so the credit sums exactly and the final refund exhausts every
// bucket without changing the invoice's original tax treatment.
func allocateCreditComponents(credit, remaining int64, buckets [5]int64) ([5]int64, error) {
	var result [5]int64
	if credit <= 0 || credit > remaining {
		return result, errors.New("CREDIT_LIMIT_EXCEEDED: credit exceeds remaining invoice consideration")
	}
	var boundary, apportioned int64
	for i, bucket := range buckets {
		if bucket < 0 || bucket > remaining-boundary {
			return result, errors.New("CREDIT_INVOICE_MISMATCH: remaining invoice components are inconsistent")
		}
		boundary += bucket
		next := new(big.Int).Mul(big.NewInt(boundary), big.NewInt(credit))
		next.Quo(next, big.NewInt(remaining))
		result[i] = next.Int64() - apportioned
		apportioned = next.Int64()
	}
	if boundary != remaining {
		return result, errors.New("CREDIT_INVOICE_MISMATCH: remaining invoice components do not total to consideration")
	}
	return result, nil
}

// GeneratePDFForDocument generates and stores a private PDF idempotently without altering document numbers or totals.
func (s *Service) GeneratePDFForDocument(ctx context.Context, docID, actorID string) (string, string, error) {
	var doc BillingDocument
	var lines []BillingDocumentLine
	err := s.db.Transaction(ctx, func(tx *sqlx.Tx) error {
		if err := tx.QueryRowxContext(ctx, `SELECT id::text, order_id::text, order_source, customer_user_id::text, seller_business_id::text,
			issuer_type, document_type, COALESCE(original_document_id::text,'') AS original_document_id, financial_year, document_number,
			supplier_legal_name, supplier_address, COALESCE(supplier_gstin,'') AS supplier_gstin, recipient_name, recipient_address,
			place_of_supply_state, taxable_total_minor, cgst_minor, sgst_minor, igst_minor, cess_minor, total_tax_minor, grand_total_minor,
			currency, is_reverse_charge, is_synthetic_qa, status, pdf_status, COALESCE(pdf_object_key,'') AS pdf_object_key,
			COALESCE(pdf_sha256,'') AS pdf_sha256, issued_at::text
			FROM billing_documents WHERE id=$1::uuid FOR UPDATE`, docID).StructScan(&doc); err != nil {
			return err
		}
		return tx.SelectContext(ctx, &lines, `SELECT line_index, description, COALESCE(hsn_sac_code,'') AS hsn_sac_code, quantity, unit_label,
			unit_price_minor, discount_minor, taxable_value_minor, gst_rate_bps, cgst_minor, sgst_minor, igst_minor, cess_minor, line_total_minor
			FROM billing_document_lines WHERE document_id=$1::uuid ORDER BY line_index`, docID)
	})
	if err != nil {
		return "", "", err
	}
	if doc.PDFStatus == "generated" && doc.PDFObjectKey != "" {
		return doc.PDFObjectKey, doc.PDFSHA256, nil
	}
	// Enrich with order, merchant, customer, and checkout tax snapshot details for ORDER BILL SUMMARY layout
	var enrichedCustName, enrichedCustAddr, enrichedCustPhone string
	_ = s.db.QueryRowxContext(ctx, `
		SELECT COALESCE(o.reference_code,''), to_char(o.created_at AT TIME ZONE 'Asia/Kolkata', 'DD Month YYYY'),
		       COALESCE(o.payment_method,''), b.name,
		       COALESCE(NULLIF(o.delivery_address_snapshot->>'recipient_name',''), NULLIF(o.delivery_address_snapshot->>'contact_name',''), NULLIF(u.display_name,''), ''),
		       COALESCE(NULLIF(o.delivery_address,''), NULLIF(o.delivery_address_snapshot->>'formatted_address',''), ''),
		       COALESCE(NULLIF(o.delivery_address_snapshot->>'contact_phone',''), NULLIF(o.delivery_address_snapshot->>'phone',''), NULLIF(u.phone_e164,''), ''),
		       COALESCE((SELECT mtp.gstin FROM merchant_tax_profiles mtp WHERE mtp.business_id=b.id AND mtp.status='approved' ORDER BY mtp.effective_from DESC LIMIT 1), ''),
		       COALESCE((SELECT cl.licence_number FROM compliance_licences cl WHERE cl.owner_type='merchant' AND cl.business_id=b.id AND cl.licence_type IN ('fssai_registration','fssai_state','fssai_central') AND cl.status='approved' ORDER BY cl.issued_at DESC LIMIT 1), ''),
		       COALESCE((SELECT pr.registration_number FROM platform_registrations pr WHERE pr.registration_type='gst_regular' AND pr.status='approved' ORDER BY pr.approved_at DESC NULLS LAST LIMIT 1), ''),
		       COALESCE((SELECT pr.registration_number FROM platform_registrations pr WHERE pr.registration_type='fssai_central' AND pr.status='approved' ORDER BY pr.approved_at DESC NULLS LAST LIMIT 1), ''),
		       COALESCE(s.item_gross_minor, 0), COALESCE(s.merchant_discount_minor, 0),
		       COALESCE(s.delivery_fee_minor, 0), COALESCE(s.delivery_tax_minor, 0),
		       COALESCE(s.platform_fee_minor, 0), COALESCE(s.platform_fee_tax_minor, 0),
		       COALESCE(s.taxable_total_minor, 0), COALESCE(s.cgst_minor, 0), COALESCE(s.sgst_minor, 0),
		       COALESCE(s.igst_minor, 0), COALESCE(s.total_tax_minor, 0), COALESCE(s.grand_total_minor, 0),
		       COALESCE(s.pricing_method, 'inclusive')
		FROM customer_orders o
		JOIN businesses b ON b.id = o.business_id
		LEFT JOIN users u ON u.id = o.customer_user_id
		LEFT JOIN checkout_tax_snapshots s ON s.quote_id = COALESCE(o.checkout_quote_id, o.platform_checkout_quote_id)
		WHERE o.id = $1::uuid
		ORDER BY s.created_at DESC NULLS LAST LIMIT 1`, doc.OrderID).Scan(
		&doc.OrderReferenceCode, &doc.OrderDate, &doc.PaymentMethod, &doc.MerchantName,
		&enrichedCustName, &enrichedCustAddr, &enrichedCustPhone,
		&doc.MerchantGSTIN, &doc.MerchantFSSAI, &doc.PlatformGSTIN, &doc.PlatformFSSAI,
		&doc.ItemGrossMinor, &doc.MerchantDiscountMinor, &doc.DeliveryFeeMinor, &doc.DeliveryTaxMinor,
		&doc.PlatformFeeMinor, &doc.PlatformFeeTaxMinor, &doc.SnapTaxableTotalMinor, &doc.SnapCGSTMinor,
		&doc.SnapSGSTMinor, &doc.SnapIGSTMinor, &doc.SnapTotalTaxMinor, &doc.SnapGrandTotalMinor, &doc.PricingMethod,
	)
	if enrichedCustName != "" {
		doc.RecipientName = enrichedCustName
	}
	if enrichedCustAddr != "" {
		doc.RecipientAddress = enrichedCustAddr
	}
	doc.RecipientPhone = enrichedCustPhone
	pdfBytes, sha := BuildInvoicePDF(doc, lines)
	objKey, err := storePrivatePDF(docID, pdfBytes)
	if err != nil {
		_, _ = s.db.ExecContext(ctx, `UPDATE billing_documents SET pdf_status='failed', pdf_attempts=pdf_attempts+1, pdf_last_error=$2 WHERE id=$1::uuid`, docID, err.Error())
		_, _ = s.db.ExecContext(ctx, `INSERT INTO billing_document_audit_events(document_id, event_type, actor_user_id, reason) VALUES($1::uuid,'pdf_failed',NULLIF($2,'')::uuid,$3)`, docID, actorID, err.Error())
		return "", "", err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE billing_documents SET pdf_status='generated', pdf_object_key=$2, pdf_sha256=$3, pdf_attempts=pdf_attempts+1, pdf_last_error=NULL WHERE id=$1::uuid`, docID, objKey, sha)
	if err == nil {
		_, _ = s.db.ExecContext(ctx, `INSERT INTO billing_document_audit_events(document_id, event_type, actor_user_id, reason) VALUES($1::uuid,'pdf_generated',NULLIF($2,'')::uuid,'PDF stored privately')`, docID, actorID)
	}
	return objKey, sha, err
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

// --- HTTP Endpoints ---

func (s *Service) AdminListDocuments(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		return financialledger.AuthorizeReadTx(r.Context(), tx, actorID)
	}); err != nil {
		writeError(w, 403, "FORBIDDEN", "Admin finance read permission required.")
		return
	}
	docType := strings.TrimSpace(r.URL.Query().Get("document_type"))
	fy := strings.TrimSpace(r.URL.Query().Get("financial_year"))
	docs := []BillingDocument{}
	if err := s.db.SelectContext(r.Context(), &docs, `SELECT id::text, order_id::text, order_source, customer_user_id::text, seller_business_id::text,
		issuer_type, document_type, COALESCE(original_document_id::text,'') AS original_document_id, financial_year, document_number,
		supplier_legal_name, supplier_address, COALESCE(supplier_gstin,'') AS supplier_gstin, recipient_name, recipient_address,
		place_of_supply_state, taxable_total_minor, cgst_minor, sgst_minor, igst_minor, cess_minor, total_tax_minor, grand_total_minor,
		currency, is_reverse_charge, is_synthetic_qa, status, pdf_status, COALESCE(pdf_object_key,'') AS pdf_object_key,
		COALESCE(pdf_sha256,'') AS pdf_sha256, issued_at::text
		FROM billing_documents
		WHERE ($1='' OR document_type=$1) AND ($2='' OR financial_year=$2)
		ORDER BY issued_at DESC LIMIT 200`, docType, fy); err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load billing documents.")
		return
	}
	writeJSON(w, 200, docs)
}

func (s *Service) AdminListSeries(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		return financialledger.AuthorizeReadTx(r.Context(), tx, actorID)
	}); err != nil {
		writeError(w, 403, "FORBIDDEN", "Admin finance read permission required.")
		return
	}
	rows := []map[string]any{}
	qRows, err := s.db.QueryxContext(r.Context(), `SELECT id::text, supplier_key, COALESCE(business_id::text,'') AS business_id, document_type, financial_year, prefix, next_sequence FROM billing_invoice_series ORDER BY financial_year DESC, supplier_key`)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load invoice series.")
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

func (s *Service) AdminIssueOrderDocuments(w http.ResponseWriter, r *http.Request, actorID, orderID string) {
	if _, err := uuid.Parse(orderID); err != nil {
		writeError(w, 400, "INVALID_ID", "Order ID must be a UUID.")
		return
	}
	orderSource := r.URL.Query().Get("order_source")
	if orderSource == "" {
		orderSource = "merchant"
	}
	var docs []BillingDocument
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.post"); err != nil {
			return err
		}
		var err error
		docs, err = IssueDocumentsForOrderTx(r.Context(), tx, orderID, orderSource, actorID, time.Now().UTC())
		return err
	})
	if errors.Is(err, financialledger.ErrUnauthorized) {
		writeError(w, 403, "FORBIDDEN", "Finance posting permission required.")
		return
	}
	if err != nil {
		writeError(w, 400, "BILLING_ISSUE_FAILED", err.Error())
		return
	}
	writeJSON(w, 201, docs)
}

func (s *Service) MerchantListDocuments(w http.ResponseWriter, r *http.Request, businessID string) {
	docs := []BillingDocument{}
	if err := s.db.SelectContext(r.Context(), &docs, `SELECT id::text, order_id::text, order_source, customer_user_id::text, seller_business_id::text,
		issuer_type, document_type, COALESCE(original_document_id::text,'') AS original_document_id, financial_year, document_number,
		supplier_legal_name, supplier_address, COALESCE(supplier_gstin,'') AS supplier_gstin, recipient_name, recipient_address,
		place_of_supply_state, taxable_total_minor, cgst_minor, sgst_minor, igst_minor, cess_minor, total_tax_minor, grand_total_minor,
		currency, is_reverse_charge, is_synthetic_qa, status, pdf_status, COALESCE(pdf_object_key,'') AS pdf_object_key,
		COALESCE(pdf_sha256,'') AS pdf_sha256, issued_at::text
		FROM billing_documents WHERE seller_business_id=$1::uuid ORDER BY issued_at DESC LIMIT 100`, businessID); err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load merchant billing documents.")
		return
	}
	writeJSON(w, 200, docs)
}

func (s *Service) CustomerListOrderDocuments(w http.ResponseWriter, r *http.Request, userID, orderID string) {
	if _, err := uuid.Parse(orderID); err != nil {
		writeError(w, 400, "INVALID_ID", "Order ID must be a UUID.")
		return
	}
	docs := []BillingDocument{}
	if err := s.db.SelectContext(r.Context(), &docs, `SELECT id::text, order_id::text, order_source, customer_user_id::text, seller_business_id::text,
		issuer_type, document_type, COALESCE(original_document_id::text,'') AS original_document_id, financial_year, document_number,
		supplier_legal_name, supplier_address, COALESCE(supplier_gstin,'') AS supplier_gstin, recipient_name, recipient_address,
		place_of_supply_state, taxable_total_minor, cgst_minor, sgst_minor, igst_minor, cess_minor, total_tax_minor, grand_total_minor,
		currency, is_reverse_charge, is_synthetic_qa, status, pdf_status, COALESCE(pdf_object_key,'') AS pdf_object_key,
		COALESCE(pdf_sha256,'') AS pdf_sha256, issued_at::text
		FROM billing_documents WHERE order_id=$1::uuid AND customer_user_id=$2::uuid ORDER BY issued_at ASC`, orderID, userID); err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load order billing documents.")
		return
	}
	// On-demand idempotent issuance if a delivered/paid order has a tax snapshot but no documents yet.
	if len(docs) == 0 {
		var orderSource string
		if err := s.db.QueryRowxContext(r.Context(), `
			SELECT s.order_source
			FROM customer_orders o
			JOIN order_tax_snapshots s ON s.order_id = o.id
			JOIN financial_feature_config f ON f.singleton AND f.statutory_billing_enabled
			WHERE o.id = $1::uuid AND o.customer_user_id = $2::uuid
			  AND (o.status = 'delivered' OR o.payment_status = 'paid')
			LIMIT 1`, orderID, userID).Scan(&orderSource); err == nil {
			_ = s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
				_, err := IssueDocumentsForOrderTx(r.Context(), tx, orderID, orderSource, userID, time.Now().UTC())
				return err
			})
			_ = s.db.SelectContext(r.Context(), &docs, `SELECT id::text, order_id::text, order_source, customer_user_id::text, seller_business_id::text,
				issuer_type, document_type, COALESCE(original_document_id::text,'') AS original_document_id, financial_year, document_number,
				supplier_legal_name, supplier_address, COALESCE(supplier_gstin,'') AS supplier_gstin, recipient_name, recipient_address,
				place_of_supply_state, taxable_total_minor, cgst_minor, sgst_minor, igst_minor, cess_minor, total_tax_minor, grand_total_minor,
				currency, is_reverse_charge, is_synthetic_qa, status, pdf_status, COALESCE(pdf_object_key,'') AS pdf_object_key,
				COALESCE(pdf_sha256,'') AS pdf_sha256, issued_at::text
				FROM billing_documents WHERE order_id=$1::uuid AND customer_user_id=$2::uuid ORDER BY issued_at ASC`, orderID, userID)
		}
	}
	writeJSON(w, 200, docs)
}

func (s *Service) DownloadDocumentPDF(w http.ResponseWriter, r *http.Request, actorID, docID, requiredScope, scopedID string) {
	if _, err := uuid.Parse(docID); err != nil {
		writeError(w, 400, "INVALID_ID", "Document ID must be a UUID.")
		return
	}
	var doc BillingDocument
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if requiredScope == "admin" {
			if err := financialledger.AuthorizeReadTx(r.Context(), tx, actorID); err != nil {
				return err
			}
		}
		return tx.QueryRowxContext(r.Context(), `SELECT id::text, customer_user_id::text, seller_business_id::text, document_number, pdf_status
			FROM billing_documents WHERE id=$1::uuid`, docID).
			Scan(&doc.ID, &doc.CustomerUserID, &doc.SellerBusinessID, &doc.DocumentNumber, &doc.PDFStatus)
	})
	if errors.Is(err, financialledger.ErrUnauthorized) {
		writeError(w, 403, "FORBIDDEN", "Unauthorized document download.")
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "NOT_FOUND", "Billing document not found.")
		return
	}
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load billing document.")
		return
	}
	if requiredScope == "customer" && doc.CustomerUserID != scopedID {
		writeError(w, 403, "FORBIDDEN", "Cross-customer document access denied.")
		return
	}
	if requiredScope == "merchant" && doc.SellerBusinessID != scopedID {
		writeError(w, 403, "FORBIDDEN", "Cross-business document access denied.")
		return
	}
	if doc.PDFStatus != "generated" {
		if _, _, err := s.GeneratePDFForDocument(r.Context(), docID, actorID); err != nil {
			writeError(w, 500, "PDF_GENERATION_FAILED", "Could not generate billing PDF.")
			return
		}
	}
	raw, err := readPrivatePDF(docID)
	if err != nil {
		writeError(w, 404, "PDF_NOT_FOUND", "Stored PDF not found.")
		return
	}
	_, _ = s.db.ExecContext(r.Context(), `INSERT INTO billing_document_audit_events(document_id, event_type, actor_user_id, reason)
		VALUES($1::uuid,'downloaded',NULLIF($2,'')::uuid,$3)`, docID, actorID, "Authorized download ("+requiredScope+")")
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pdf"`, strings.ReplaceAll(doc.DocumentNumber, "/", "-")))
	w.WriteHeader(200)
	_, _ = w.Write(raw)
}
