package stage3ops

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"grepmind-near/backend/internal/financialledger"

	"github.com/jmoiron/sqlx"
)

// SystemHealthSummary represents global financial readiness, worker state,
// service load, backup status, trial balance, and live gate status for Admin Finance Overview.
type SystemHealthSummary struct {
	APIStatus              string   `json:"api_status"`
	PostgresStatus         string   `json:"postgres_status"`
	MinIOStatus            string   `json:"minio_status"`
	AccountingWorkerStatus string   `json:"accounting_worker_status"`
	CPULoad1m              string   `json:"cpu_load_1m"`
	MemoryUsedPercent      float64  `json:"memory_used_percent"`
	DiskUsedPercent        float64  `json:"disk_used_percent"`
	PendingEvents          int      `json:"pending_events"`
	FailedEvents           int      `json:"failed_events"`
	DraftSettlements       int      `json:"draft_settlements"`
	LiveGatesEnabled       int      `json:"live_gates_enabled"`
	LiveGatesTotal         int      `json:"live_gates_total"`
	RequiredAccountsReady  bool     `json:"required_accounts_ready"`
	MissingAccounts        []string `json:"missing_accounts"`
	TrialBalanceBalanced   bool     `json:"trial_balance_balanced"`
	TotalDebitsMinor       int64    `json:"total_debits_minor"`
	TotalCreditsMinor      int64    `json:"total_credits_minor"`
	LastFailureOrderID     string   `json:"last_failure_order_id,omitempty"`
	LastFailureCode        string   `json:"last_failure_code,omitempty"`
	LastBackupAt           string   `json:"last_backup_at"`
	NextScheduledBackup    string   `json:"next_scheduled_backup"`
	BackupSizeBytes        int64    `json:"backup_size_bytes"`
	BackupIntegrity        string   `json:"backup_integrity"`
	BackupEncryptionStatus string   `json:"backup_encryption_status"`
	WALArchiveStatus       string   `json:"wal_archive_status"`
	OffsiteBackupStatus    string   `json:"offsite_backup_status"`
	BackupStale            bool     `json:"backup_stale"`
	Alerts                 []string `json:"alerts"`
}

var requiredFinancialAccountCodes = []string{
	"rider_fulfillment_cost",
	"rider_payable_liability",
	"merchant_fulfillment_cost",
	"merchant_payable_liability",
	"qa_customer_receipts",
	"cod_collection_clearing",
	"platform_commission_revenue",
	"platform_output_gst_liability",
	"gst_tcs_payable_liability",
	"income_tax_tds_payable_liability",
}

// EvaluateSystemHealthTx inspects global financial readiness without mutating state.
func EvaluateSystemHealthTx(ctx context.Context, tx *sqlx.Tx) (SystemHealthSummary, error) {
	out := SystemHealthSummary{
		LiveGatesTotal:        7,
		RequiredAccountsReady: true,
		MissingAccounts:       []string{},
	}

	var presentCodes []string
	if err := tx.SelectContext(ctx, &presentCodes, `
		SELECT account_code FROM financial_accounts WHERE is_enabled = true
	`); err != nil {
		return out, err
	}
	present := make(map[string]bool, len(presentCodes))
	for _, code := range presentCodes {
		present[code] = true
	}
	for _, req := range requiredFinancialAccountCodes {
		if !present[req] {
			out.RequiredAccountsReady = false
			out.MissingAccounts = append(out.MissingAccounts, req)
		}
	}

	var gates [7]bool
	if err := tx.QueryRowContext(ctx, `
		SELECT upi_enabled, cod_enabled, merchant_settlement_enabled, payout_enabled,
		       real_money_enabled, statutory_tax_enabled, statutory_billing_enabled
		FROM financial_feature_config WHERE singleton
	`).Scan(&gates[0], &gates[1], &gates[2], &gates[3], &gates[4], &gates[5], &gates[6]); err == nil {
		for _, g := range gates {
			if g {
				out.LiveGatesEnabled++
			}
		}
	}

	_ = tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FILTER (WHERE processing_state IN ('pending', 'merchant_posted')),
		       COUNT(*) FILTER (WHERE processing_state = 'failed')
		FROM qa_fulfillment_accounting_events
	`).Scan(&out.PendingEvents, &out.FailedEvents)

	_ = tx.QueryRowContext(ctx, `
		SELECT order_id::text, COALESCE(last_failure_code, '')
		FROM qa_fulfillment_accounting_events
		WHERE processing_state = 'failed'
		ORDER BY created_at DESC LIMIT 1
	`).Scan(&out.LastFailureOrderID, &out.LastFailureCode)

	_ = tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM merchant_settlement_batches WHERE status = 'draft'
	`).Scan(&out.DraftSettlements)

	_ = tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(CASE WHEN p.side='debit' THEN p.amount_minor ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN p.side='credit' THEN p.amount_minor ELSE 0 END), 0)
		FROM financial_postings p
		JOIN financial_journals j ON j.id = p.journal_id
		WHERE j.status = 'posted'
	`).Scan(&out.TotalDebitsMinor, &out.TotalCreditsMinor)
	out.TrialBalanceBalanced = out.TotalDebitsMinor == out.TotalCreditsMinor

	if !out.RequiredAccountsReady || out.FailedEvents > 0 || !out.TrialBalanceBalanced {
		out.AccountingWorkerStatus = "Degraded"
	} else {
		out.AccountingWorkerStatus = "Healthy"
	}

	out.APIStatus = "Healthy"
	out.PostgresStatus = "Healthy"
	out.MinIOStatus = checkMinIOHealth()
	out.CPULoad1m = readCPULoad1m()
	out.MemoryUsedPercent = readMemoryUsedPercent()
	out.DiskUsedPercent = readDiskUsedPercent("/")
	populateBackupMetrics(&out, os.Getenv("BACKUP_STATUS_DIR"))
	return out, nil
}

func checkMinIOHealth() string {
	endpoint := strings.TrimSpace(os.Getenv("MINIO_ENDPOINT"))
	if endpoint == "" {
		endpoint = "http://abashyaka-minio:9000"
	}
	if !strings.HasPrefix(endpoint, "http") {
		endpoint = "http://" + endpoint
	}
	client := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get(strings.TrimRight(endpoint, "/") + "/minio/health/live")
	if err != nil {
		return "Unavailable"
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return "Healthy"
	}
	return "Unavailable"
}

func readCPULoad1m() string {
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return "n/a"
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return "n/a"
	}
	return fields[0]
}

func readMemoryUsedPercent() float64 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	var total, avail float64
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		val, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			continue
		}
		if fields[0] == "MemTotal:" {
			total = val
		} else if fields[0] == "MemAvailable:" {
			avail = val
		}
	}
	if total <= 0 {
		return 0
	}
	return float64(int(((total-avail)/total)*1000)) / 10
}

func readDiskUsedPercent(path string) float64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil || st.Blocks == 0 {
		return 0
	}
	used := st.Blocks - st.Bfree
	return float64(int((float64(used)/float64(st.Blocks))*1000)) / 10
}

func populateBackupMetrics(out *SystemHealthSummary, statusDir string) {
	if strings.TrimSpace(statusDir) == "" {
		statusDir = "/opt/abashyaka/backup-status"
	}
	out.NextScheduledBackup = "02:00 IST (daily)"
	out.BackupEncryptionStatus = "AES-256-CBC supported"
	out.WALArchiveStatus = "Pending activation"
	out.OffsiteBackupStatus = "Pending destination approval"
	out.Alerts = []string{}

	raw, err := os.ReadFile(filepath.Join(statusDir, "status.json"))
	if err != nil {
		out.LastBackupAt = "Unavailable"
		out.BackupIntegrity = "Unknown"
		out.BackupStale = true
		out.Alerts = append(out.Alerts, "Sanitized backup status manifest unavailable")
		return
	}
	var st struct {
		LastSuccessful string `json:"last_successful_backup"`
		SizeBytes      int64  `json:"backup_size_bytes"`
		ChecksumStatus string `json:"checksum_status"`
		Encryption     string `json:"encryption_status"`
		OffsiteStatus  string `json:"offsite_status"`
		Failure        string `json:"failure_category"`
	}
	if err := json.Unmarshal(raw, &st); err != nil || st.LastSuccessful == "" {
		out.LastBackupAt = "Invalid"
		out.BackupIntegrity = "Invalid manifest"
		out.BackupStale = true
		out.Alerts = append(out.Alerts, "Backup status manifest invalid")
		return
	}
	out.LastBackupAt = st.LastSuccessful
	out.BackupSizeBytes = st.SizeBytes
	out.BackupIntegrity = st.ChecksumStatus
	if st.Encryption != "" {
		out.BackupEncryptionStatus = st.Encryption
	}
	if st.OffsiteStatus != "" {
		out.OffsiteBackupStatus = st.OffsiteStatus
	}
	if st.Failure != "" {
		out.Alerts = append(out.Alerts, "Backup failure: "+st.Failure)
	}
	if t, err := time.Parse("20060102T150405Z", st.LastSuccessful); err == nil {
		if time.Since(t) > 26*time.Hour {
			out.BackupStale = true
			out.Alerts = append(out.Alerts, fmt.Sprintf("Stale backup: last backup %s (>26h)", st.LastSuccessful))
		}
	}
	if out.DiskUsedPercent >= 85 {
		out.Alerts = append(out.Alerts, fmt.Sprintf("Low disk space: %.1f%% used", out.DiskUsedPercent))
	}
	if out.MinIOStatus != "Healthy" {
		out.Alerts = append(out.Alerts, "MinIO health check unavailable")
	}
}

// GetSystemHealth handles GET /api/v1/admin/finance/system-health.
func (s *Service) GetSystemHealth(w http.ResponseWriter, r *http.Request, actor string) {
	var summary SystemHealthSummary
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeReadTx(r.Context(), tx, actor); err != nil {
			return err
		}
		var err error
		summary, err = EvaluateSystemHealthTx(r.Context(), tx)
		return err
	})
	if err != nil {
		writeError(w, 500, "SYSTEM_HEALTH_ERROR", "Failed to evaluate financial system health.")
		return
	}
	writeJSON(w, 200, summary)
}
