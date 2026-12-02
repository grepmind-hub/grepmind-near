package billing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func escapePDFText(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `(`, `\(`)
	s = strings.ReplaceAll(s, `)`, `\)`)
	return s
}

// BuildInvoicePDF renders a valid, polished single-page A4 PDF 1.4 invoice with zero external dependencies.
func BuildInvoicePDF(doc BillingDocument, lines []BillingDocumentLine) ([]byte, string) {
	var c bytes.Buffer
	drawText := func(font string, size float64, x, y float64, r, g, b float64, txt string) {
		c.WriteString(fmt.Sprintf("BT /%s %.1f Tf %.3f %.3f %.3f rg 1 0 0 1 %.1f %.1f Tm (%s) Tj ET\n",
			font, size, r, g, b, x, y, escapePDFText(txt)))
	}
	drawRect := func(x, y, w, h, r, g, b float64) {
		c.WriteString(fmt.Sprintf("%.3f %.3f %.3f rg %.1f %.1f %.1f %.1f re f\n", r, g, b, x, y, w, h))
	}
	drawLine := func(x1, y1, x2, y2, r, g, b float64) {
		c.WriteString(fmt.Sprintf("%.3f %.3f %.3f RG 0.6 w %.1f %.1f m %.1f %.1f l S\n", r, g, b, x1, y1, x2, y2))
	}
	trunc := func(s string, max int) string {
		if len(s) <= max {
			return s
		}
		return s[:max-3] + "..."
	}

	y := 802.0
	if doc.IsSyntheticQA {
		drawRect(40, y-18, 515, 22, 0.99, 0.94, 0.78)
		drawText("F2", 9.5, 48, y-11, 0.57, 0.25, 0.05, "TEST / NOT A TAX INVOICE (SYNTHETIC QA DOCUMENT)")
		y -= 28
	}

	// Header banner (Abashyaka Metallic Teal)
	drawRect(40, y-38, 515, 42, 0.06, 0.46, 0.43)
	docTitle := strings.ToUpper(strings.ReplaceAll(doc.DocumentType, "_", " "))
	drawText("F2", 15, 50, y-18, 1, 1, 1, fmt.Sprintf("ABASHYAKA  |  %s", docTitle))
	drawText("F1", 9, 50, y-31, 0.85, 0.96, 0.95, fmt.Sprintf("Document No: %s   |   FY: %s   |   Status: %s", doc.DocumentNumber, doc.FinancialYear, strings.ToUpper(doc.Status)))
	y -= 54

	// Supplier & Recipient / Order Details
	drawText("F2", 9.5, 40, y, 0.06, 0.46, 0.43, "SUPPLIER DETAILS")
	drawText("F2", 9.5, 310, y, 0.06, 0.46, 0.43, "DOCUMENT & ORDER DETAILS")
	y -= 14
	drawText("F2", 10, 40, y, 0.09, 0.13, 0.20, trunc(doc.SupplierLegalName, 44))
	drawText("F1", 9.5, 310, y, 0.20, 0.25, 0.33, fmt.Sprintf("Recipient: %s", trunc(doc.RecipientName, 34)))
	y -= 13
	drawText("F1", 9, 40, y, 0.28, 0.33, 0.40, trunc(doc.SupplierAddress, 48))
	drawText("F1", 9, 310, y, 0.28, 0.33, 0.40, fmt.Sprintf("Place of Supply: State %s", doc.PlaceOfSupplyState))
	y -= 13
	if doc.SupplierGSTIN != "" {
		drawText("F1", 9, 40, y, 0.28, 0.33, 0.40, fmt.Sprintf("GSTIN: %s", doc.SupplierGSTIN))
	}
	drawText("F1", 9, 310, y, 0.28, 0.33, 0.40, fmt.Sprintf("Order Ref: %s", trunc(doc.OrderID, 36)))
	y -= 13
	drawText("F1", 9, 310, y, 0.28, 0.33, 0.40, fmt.Sprintf("Issuer: %s (%s)", doc.IssuerType, doc.OrderSource))
	if doc.OriginalDocumentID != "" {
		y -= 13
		drawText("F1", 9, 310, y, 0.28, 0.33, 0.40, fmt.Sprintf("Original Doc: %s", trunc(doc.OriginalDocumentID, 36)))
	}
	y -= 20

	// Table header
	drawRect(40, y-16, 515, 20, 0.94, 0.97, 0.97)
	drawLine(40, y+4, 555, y+4, 0.78, 0.85, 0.85)
	drawLine(40, y-16, 555, y-16, 0.78, 0.85, 0.85)
	drawText("F2", 8.5, 45, y-9, 0.09, 0.13, 0.20, "#")
	drawText("F2", 8.5, 65, y-9, 0.09, 0.13, 0.20, "Item Description")
	drawText("F2", 8.5, 265, y-9, 0.09, 0.13, 0.20, "HSN/SAC")
	drawText("F2", 8.5, 330, y-9, 0.09, 0.13, 0.20, "Qty")
	drawText("F2", 8.5, 370, y-9, 0.09, 0.13, 0.20, "Taxable (INR)")
	drawText("F2", 8.5, 445, y-9, 0.09, 0.13, 0.20, "GST %")
	drawText("F2", 8.5, 495, y-9, 0.09, 0.13, 0.20, "Total (INR)")
	y -= 28

	for _, l := range lines {
		if y < 140 {
			break
		}
		drawText("F1", 9, 45, y, 0.09, 0.13, 0.20, fmt.Sprintf("%d", l.LineIndex+1))
		drawText("F1", 9, 65, y, 0.09, 0.13, 0.20, trunc(l.Description, 34))
		drawText("F1", 9, 265, y, 0.28, 0.33, 0.40, l.HSNSACCode)
		drawText("F1", 9, 332, y, 0.09, 0.13, 0.20, fmt.Sprintf("%d", l.Quantity))
		drawText("F1", 9, 375, y, 0.09, 0.13, 0.20, fmt.Sprintf("%.2f", float64(l.TaxableValueMinor)/100.0))
		drawText("F1", 9, 445, y, 0.28, 0.33, 0.40, fmt.Sprintf("%.2f%%", float64(l.GSTRateBps)/100.0))
		drawText("F2", 9, 498, y, 0.09, 0.13, 0.20, fmt.Sprintf("%.2f", float64(l.LineTotalMinor)/100.0))
		drawLine(40, y-6, 555, y-6, 0.90, 0.93, 0.93)
		y -= 18
	}

	y -= 10
	// Summary Box (Right aligned)
	drawRect(330, y-84, 225, 88, 0.97, 0.99, 0.99)
	drawLine(330, y+4, 555, y+4, 0.78, 0.85, 0.85)
	drawText("F1", 9, 340, y-10, 0.28, 0.33, 0.40, "Taxable Total:")
	drawText("F1", 9, 485, y-10, 0.09, 0.13, 0.20, fmt.Sprintf("Rs. %.2f", float64(doc.TaxableTotalMinor)/100.0))
	drawText("F1", 9, 340, y-24, 0.28, 0.33, 0.40, "CGST:")
	drawText("F1", 9, 485, y-24, 0.09, 0.13, 0.20, fmt.Sprintf("Rs. %.2f", float64(doc.CGSTMinor)/100.0))
	drawText("F1", 9, 340, y-38, 0.28, 0.33, 0.40, "SGST:")
	drawText("F1", 9, 485, y-38, 0.09, 0.13, 0.20, fmt.Sprintf("Rs. %.2f", float64(doc.SGSTMinor)/100.0))
	drawText("F1", 9, 340, y-52, 0.28, 0.33, 0.40, "IGST / Cess:")
	drawText("F1", 9, 485, y-52, 0.09, 0.13, 0.20, fmt.Sprintf("Rs. %.2f", float64(doc.IGSTMinor+doc.CessMinor)/100.0))
	drawLine(330, y-60, 555, y-60, 0.06, 0.46, 0.43)
	drawText("F2", 10.5, 340, y-75, 0.06, 0.46, 0.43, fmt.Sprintf("Grand Total (%s):", doc.Currency))
	drawText("F2", 10.5, 485, y-75, 0.06, 0.46, 0.43, fmt.Sprintf("Rs. %.2f", float64(doc.GrandTotalMinor)/100.0))

	drawText("F1", 8.5, 40, y-75, 0.28, 0.33, 0.40, fmt.Sprintf("Reverse Charge: %t", doc.IsReverseCharge))
	drawLine(40, 52, 555, 52, 0.85, 0.88, 0.88)
	drawText("F1", 8, 40, 38, 0.45, 0.50, 0.55, "This is a computer-generated billing document. Powered by Abashyaka.")

	stream := c.String()
	objects := []string{
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n",
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n",
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R /F2 6 0 R >> >> >>\nendobj\n",
		fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(stream), stream),
		"5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n",
		"6 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>\nendobj\n",
	}

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, obj := range objects {
		offsets[i+1] = out.Len()
		out.WriteString(obj)
	}
	xrefOffset := out.Len()
	out.WriteString(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objects)+1))
	for i := 1; i <= len(objects); i++ {
		out.WriteString(fmt.Sprintf("%010d 00000 n \n", offsets[i]))
	}
	out.WriteString(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xrefOffset))

	raw := out.Bytes()
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:])
}

func billingMinIOClient() (*minio.Client, string, bool, error) {
	endpoint := strings.TrimSpace(os.Getenv("MINIO_ENDPOINT"))
	accessKey := strings.TrimSpace(os.Getenv("MINIO_ACCESS_KEY"))
	secretKey := strings.TrimSpace(os.Getenv("MINIO_SECRET_KEY"))
	if endpoint == "" || accessKey == "" || secretKey == "" {
		return nil, "", false, nil
	}
	useSSL := strings.EqualFold(strings.TrimSpace(os.Getenv("MINIO_USE_SSL")), "true")
	bucket := strings.TrimSpace(os.Getenv("MINIO_BILLING_BUCKET"))
	if bucket == "" {
		bucket = "abashyaka-private-billing"
	}
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	return client, bucket, true, err
}

// storePrivatePDF persists generated PDF bytes in private MinIO storage (or isolated local test dir) and returns its object key.
func storePrivatePDF(docID string, pdfBytes []byte) (string, error) {
	objectKey := fmt.Sprintf("private/billing/%s.pdf", docID)
	if client, bucket, configured, err := billingMinIOClient(); configured {
		if err != nil {
			return "", err
		}
		ctx := context.Background()
		exists, err := client.BucketExists(ctx, bucket)
		if err != nil {
			return "", err
		}
		if !exists {
			if err := client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
				return "", err
			}
		}
		_, err = client.PutObject(ctx, bucket, objectKey, bytes.NewReader(pdfBytes), int64(len(pdfBytes)), minio.PutObjectOptions{
			ContentType: "application/pdf",
		})
		if err != nil {
			return "", err
		}
		return objectKey, nil
	}
	env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if env == "" {
		env = strings.ToLower(strings.TrimSpace(os.Getenv("ENV")))
	}
	if env == "production" || env == "staging" {
		return "", fmt.Errorf("MINIO_REQUIRED: private MinIO configuration is mandatory in %s (local fallback prohibited)", env)
	}
	if !testing.Testing() && env != "test" && env != "development" && os.Getenv("BILLING_ALLOW_LOCAL_STORAGE_FOR_TEST") != "1" {
		return "", fmt.Errorf("MINIO_REQUIRED: private MinIO configuration is mandatory outside isolated dev/test")
	}
	baseDir := os.Getenv("BILLING_PRIVATE_STORAGE_DIR")
	if baseDir == "" {
		baseDir = filepath.Join(os.TempDir(), "abashyaka-private-billing")
	}
	if err := os.MkdirAll(baseDir, 0o700); err != nil {
		return "", err
	}
	fullPath := filepath.Join(baseDir, docID+".pdf")
	if err := os.WriteFile(fullPath, pdfBytes, 0o600); err != nil {
		return "", err
	}
	return objectKey, nil
}

func readPrivatePDF(docID string) ([]byte, error) {
	objectKey := fmt.Sprintf("private/billing/%s.pdf", docID)
	if client, bucket, configured, err := billingMinIOClient(); configured {
		if err != nil {
			return nil, err
		}
		obj, err := client.GetObject(context.Background(), bucket, objectKey, minio.GetObjectOptions{})
		if err != nil {
			return nil, err
		}
		defer obj.Close()
		return io.ReadAll(obj)
	}
	env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if env == "" {
		env = strings.ToLower(strings.TrimSpace(os.Getenv("ENV")))
	}
	if env == "production" || env == "staging" {
		return nil, fmt.Errorf("MINIO_REQUIRED: private MinIO configuration is mandatory in %s (local fallback prohibited)", env)
	}
	if !testing.Testing() && env != "test" && env != "development" && os.Getenv("BILLING_ALLOW_LOCAL_STORAGE_FOR_TEST") != "1" {
		return nil, fmt.Errorf("MINIO_REQUIRED: private MinIO configuration is mandatory outside isolated dev/test")
	}
	baseDir := os.Getenv("BILLING_PRIVATE_STORAGE_DIR")
	if baseDir == "" {
		baseDir = filepath.Join(os.TempDir(), "abashyaka-private-billing")
	}
	return os.ReadFile(filepath.Join(baseDir, docID+".pdf"))
}
