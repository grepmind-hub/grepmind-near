package stage3ops

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRequiredFinancialAccountCodesIncludesRiderAndMerchant(t *testing.T) {
	want := map[string]bool{
		"rider_fulfillment_cost":     false,
		"rider_payable_liability":    false,
		"merchant_payable_liability": false,
		"gst_tcs_payable_liability":  false,
	}
	for _, code := range requiredFinancialAccountCodes {
		if _, ok := want[code]; ok {
			want[code] = true
		}
	}
	for code, found := range want {
		if !found {
			t.Fatalf("requiredFinancialAccountCodes missing %s", code)
		}
	}
}

func TestPopulateBackupMetricsFromSanitizedStatus(t *testing.T) {
	dir := t.TempDir()
	status := `{"last_successful_backup":"20261206T104100Z","backup_size_bytes":56832000,"checksum_status":"SHA-256 verified","encryption_status":"AES-256-CBC supported","offsite_status":"Pending destination approval","failure_category":""}`
	if err := os.WriteFile(filepath.Join(dir, "status.json"), []byte(status), 0644); err != nil {
		t.Fatal(err)
	}
	var out SystemHealthSummary
	out.MinIOStatus = "Healthy"
	populateBackupMetrics(&out, dir)
	if out.LastBackupAt != "20261206T104100Z" || out.BackupSizeBytes != 56832000 || out.BackupIntegrity != "SHA-256 verified" {
		t.Fatalf("unexpected backup metrics: %+v", out)
	}
}

func TestPopulateBackupMetricsMissingManifestRaisesAlert(t *testing.T) {
	var out SystemHealthSummary
	populateBackupMetrics(&out, filepath.Join(t.TempDir(), "missing"))
	if !out.BackupStale || len(out.Alerts) == 0 {
		t.Fatalf("expected stale backup alert when status.json is missing, got %+v", out)
	}
}
