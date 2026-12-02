package billing

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
	"grepmind-near/backend/internal/financialledger"
)

// PostBillingRecognitionTx posts balanced double-entry tax and revenue splits for an issued billing document.
// Merchant GST collected is posted to merchant_gst_collected_liability (never platform revenue or platform output GST).
func PostBillingRecognitionTx(ctx context.Context, tx *sqlx.Tx, doc BillingDocument, actorID string) (financialledger.Journal, error) {
	if doc.GrandTotalMinor <= 0 {
		return financialledger.Journal{}, nil
	}
	getAcc := func(code string) (string, error) {
		var id string
		err := tx.GetContext(ctx, &id, `SELECT id::text FROM financial_accounts WHERE account_code=$1 AND currency='INR'`, code)
		return id, err
	}

	var lines []financialledger.Line
	clearingID, err := getAcc("merchant_fulfillment_cost")
	if err != nil {
		return financialledger.Journal{}, err
	}
	merchantPayableID, err := getAcc("merchant_payable_liability")
	if err != nil {
		return financialledger.Journal{}, err
	}
	merchantGSTID, err := getAcc("merchant_gst_collected_liability")
	if err != nil {
		return financialledger.Journal{}, err
	}
	platformGSTID, err := getAcc("platform_output_gst_liability")
	if err != nil {
		return financialledger.Journal{}, err
	}
	platformFeeRevID, err := getAcc("platform_fee_revenue")
	if err != nil {
		return financialledger.Journal{}, err
	}

	if doc.DocumentType == "credit_note" {
		// Reversal entry: debit liabilities/revenue, credit clearing
		if doc.TaxableTotalMinor > 0 {
			if doc.IssuerType == "platform" {
				lines = append(lines, financialledger.Line{AccountID: platformFeeRevID, Side: "debit", Amount: doc.TaxableTotalMinor, Memo: "Credit note platform fee reversal"})
			} else {
				lines = append(lines, financialledger.Line{AccountID: merchantPayableID, Side: "debit", Amount: doc.TaxableTotalMinor, Memo: "Credit note merchant payable reversal"})
			}
		}
		if doc.TotalTaxMinor > 0 {
			taxAcc := merchantGSTID
			if doc.IssuerType == "platform" || doc.IssuerType == "platform_eco" {
				taxAcc = platformGSTID
			}
			lines = append(lines, financialledger.Line{AccountID: taxAcc, Side: "debit", Amount: doc.TotalTaxMinor, Memo: "Credit note GST liability reversal"})
		}
		lines = append(lines, financialledger.Line{AccountID: clearingID, Side: "credit", Amount: doc.GrandTotalMinor, Memo: "Credit note settlement clearing"})
	} else {
		lines = append(lines, financialledger.Line{AccountID: clearingID, Side: "debit", Amount: doc.GrandTotalMinor, Memo: "Statutory billing gross recognition"})
		if doc.TaxableTotalMinor > 0 {
			if doc.IssuerType == "platform" {
				lines = append(lines, financialledger.Line{AccountID: platformFeeRevID, Side: "credit", Amount: doc.TaxableTotalMinor, Memo: "Platform fee revenue"})
			} else {
				lines = append(lines, financialledger.Line{AccountID: merchantPayableID, Side: "credit", Amount: doc.TaxableTotalMinor, Memo: "Merchant net supply consideration"})
			}
		}
		if doc.TotalTaxMinor > 0 {
			taxAcc := merchantGSTID
			memo := "Merchant output GST collected (not platform revenue)"
			if doc.IssuerType == "platform" || doc.IssuerType == "platform_eco" {
				taxAcc = platformGSTID
				memo = "Platform / Section 9(5) output GST liability"
			}
			lines = append(lines, financialledger.Line{AccountID: taxAcc, Side: "credit", Amount: doc.TotalTaxMinor, Memo: memo})
		}
	}

	return financialledger.PostJournalTx(ctx, tx, financialledger.PostInput{
		Currency:       "INR",
		SourceType:     "billing_document",
		SourceID:       doc.ID,
		SourceEvent:    doc.DocumentType,
		IdempotencyKey: fmt.Sprintf("billing-ledger:%s:%s", doc.DocumentType, doc.ID),
		Description:    fmt.Sprintf("Billing recognition %s (%s)", doc.DocumentNumber, doc.IssuerType),
		ActorUserID:    actorID,
		Reason:         "Statutory billing document ledger posting",
		Lines:          lines,
	})
}
