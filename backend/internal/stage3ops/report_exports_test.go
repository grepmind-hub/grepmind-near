package stage3ops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/pkg/database"
)

func TestCAReportExportParityAndSpreadsheetSafety(t *testing.T) {
	const count = 50000
	table := &caReportTable{
		SheetName: "Test register", Headers: []string{"reference", "amount_minor"}, NumericCols: map[int]bool{1: true},
		Rows: make([][]string, count),
	}
	for i := range table.Rows {
		table.Rows[i] = []string{"reference-" + strconv.Itoa(i), strconv.Itoa(i - 25000)}
	}
	table.Rows[0][0] = " \t=42"
	req := httptest.NewRequest(http.MethodGet, "/?scope=synthetic_only", nil)
	recCSV, recXLSX := httptest.NewRecorder(), httptest.NewRecorder()
	writeCAReportCSV(recCSV, req, "test", table)
	writeCAReportXLSX(recXLSX, req, "test", table)
	if recCSV.Code != 200 || recXLSX.Code != 200 {
		t.Fatalf("export status CSV=%d XLSX=%d", recCSV.Code, recXLSX.Code)
	}
	for _, rec := range []*httptest.ResponseRecorder{recCSV, recXLSX} {
		if !strings.Contains(rec.Header().Get("Content-Disposition"), "TEST-DATA-NOT-FOR-STATUTORY-FILING") {
			t.Fatal("missing synthetic export label")
		}
	}
	rows, err := csv.NewReader(recCSV.Body).ReadAll()
	if err != nil || len(rows) != count+1 || rows[1][0] != "' \t=42" {
		t.Fatalf("CSV records=%d err=%v", len(rows), err)
	}
	book, err := zip.NewReader(bytes.NewReader(recXLSX.Body.Bytes()), int64(recXLSX.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := book.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer sheet.Close()
	type cell struct {
		Type  string `xml:"t,attr"`
		Value string `xml:"v"`
		Text  string `xml:"is>t"`
	}
	var decoded struct {
		Rows []struct {
			Cells []cell `xml:"c"`
		} `xml:"sheetData>row"`
		Disclosure string `xml:"headerFooter>oddHeader"`
	}
	if err := xml.NewDecoder(sheet).Decode(&decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Rows) != len(rows) || decoded.Disclosure != "TEST DATA — NOT FOR STATUTORY FILING" {
		t.Fatalf("XLSX records=%d disclosure=%q", len(decoded.Rows), decoded.Disclosure)
	}
	for i, row := range decoded.Rows {
		if len(row.Cells) != 2 || row.Cells[0].Type != "inlineStr" {
			t.Fatalf("invalid XLSX row %d", i)
		}
		if i == 0 {
			if row.Cells[0].Text != rows[0][0] || row.Cells[1].Text != rows[0][1] {
				t.Fatal("headings differ")
			}
			continue
		}
		if row.Cells[0].Text != table.Rows[i-1][0] || row.Cells[1].Type != "n" || row.Cells[1].Value != rows[i][1] {
			t.Fatalf("spreadsheet data differs on row %d", i)
		}
	}
}

func TestCAReportOpeningAndClosingPostGIS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL database")
	}
	db, err := database.Open(dsn, 4, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var actor string
	if err := tx.Get(&actor, `SELECT id::text FROM users WHERE phone_e164='+910000000000' AND status='active'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE financial_feature_config SET financial_posting_enabled=true,updated_by=$1,
		change_reason='Isolated reporting history fixture' WHERE singleton`, actor); err != nil {
		t.Fatal(err)
	}
	// Deferred after db.Close's registration so it runs first: without this the
	// committed gate stays enabled for every later package sharing the database.
	defer func() {
		_, _ = db.Exec(`UPDATE financial_feature_config SET financial_posting_enabled=false,updated_by=$1,
			change_reason='Restore reporting history fixture gate' WHERE singleton`, actor)
	}()
	debit, credit := uuid.NewString(), uuid.NewString()
	code := "task_d_history_" + debit[:8]
	if _, err := tx.Exec(`INSERT INTO financial_accounts(id,account_code,display_name,account_class,currency,normal_side)
		VALUES($1,$3,'Fixture Receivable','asset','INR','debit'),($2,$4,'Fixture Income','revenue','INR','credit')`, debit, credit, code, code+"_income"); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []struct {
		posted string
		amount int64
	}{
		{"2026-03-31T18:29:59Z", 1000}, {"2026-03-31T18:30:00Z", 250}, {"2027-03-31T18:30:00Z", 900},
	} {
		id := uuid.NewString()
		if _, err := tx.Exec(`INSERT INTO financial_journals(id,currency,source_type,source_id,source_event,idempotency_key,request_fingerprint,description,actor_user_id)
			VALUES($1::uuid,'INR','report_fixture',$1::uuid::text,'history',$1::uuid::text,decode(repeat('aa',32),'hex'),'Isolated report fixture',$2)`, id, actor); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO financial_postings(journal_id,account_id,currency,side,amount_minor)
			VALUES($1,$2,'INR','debit',$4),($1,$3,'INR','credit',$4)`, id, debit, credit, fixture.amount); err != nil {
			t.Fatal(err)
		}
		posted, err := time.Parse(time.RFC3339, fixture.posted)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`UPDATE financial_journals SET status='posted',posted_at=$2 WHERE id=$1`, id, posted); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	svc := NewService(db)
	if _, err := svc.scanCARegister(context.Background(), `SELECT n FROM generate_series(1,50001) n ORDER BY n`); err != errCARegisterTooLarge {
		t.Fatalf("expected explicit oversized register rejection, got %v", err)
	}
	for _, scope := range []string{"synthetic_only", "non_synthetic", "combined"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/?type=trial_balance&financial_year=2026-27&scope="+scope, nil)
		svc.ExportCAReportCSV(rec, req, actor)
		if scope != "combined" {
			if rec.Code != 400 || !strings.Contains(rec.Body.String(), "lack authoritative scope") {
				t.Fatalf("scope %s: %d %s", scope, rec.Code, rec.Body.String())
			}
			continue
		}
		if rec.Code != 200 {
			t.Fatalf("trial balance: %d %s", rec.Code, rec.Body.String())
		}
		rows, err := csv.NewReader(rec.Body).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows[1:] {
			if row[0] == code {
				if got := strings.Join(row[3:], ","); got != "250,0,250,1000,1250" {
					t.Fatalf("trial balance debit movement, opening and closing: %s", got)
				}
				return
			}
		}
		t.Fatal("historical fixture account missing from trial balance")
	}
}
