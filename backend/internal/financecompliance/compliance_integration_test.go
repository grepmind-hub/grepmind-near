package financecompliance

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"grepmind-near/backend/pkg/database"
)

func TestComplianceAndTaxMasterIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set; skipping Stage 1 compliance DB integration tests")
	}
	db, err := database.Open(dsn, 5, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	svc := NewService(db)
	var rootID string
	if err := db.Get(&rootID, `SELECT id::text FROM users WHERE phone_e164='+910000000000' AND status='active'`); err != nil {
		t.Fatal(err)
	}

	makerID := uuid.NewString()
	checkerID := uuid.NewString()
	plainAdminID := uuid.NewString()
	for _, u := range []struct{ id, phone string }{
		{makerID, "+9191" + uuid.NewString()[:8]},
		{checkerID, "+9192" + uuid.NewString()[:8]},
		{plainAdminID, "+9193" + uuid.NewString()[:8]},
	} {
		if _, err := db.Exec(`INSERT INTO users(id,phone_e164,status) VALUES($1,$2,'active') ON CONFLICT(phone_e164) DO NOTHING`, u.id, u.phone); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin') ON CONFLICT DO NOTHING`, u.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO financial_access_grants(user_id,permission,granted_by,approved_by,reason) VALUES($1,'finance.configure',$3,$4,'Stage 1 test'),($2,'finance.configure',$3,$4,'Stage 1 test') ON CONFLICT DO NOTHING`, makerID, checkerID, plainAdminID, rootID); err != nil {
		t.Fatal(err)
	}

	// 1. Plain admin without finance.configure cannot create tax rule
	body, _ := json.Marshal(map[string]any{
		"rule_name": "Grocery 5% GST", "scope_type": "category", "category_slug": "grocery",
		"gst_rate_bps": 500, "is_tax_inclusive": true, "liability_owner": "merchant", "state_code": "21",
	})
	recDenied := httptest.NewRecorder()
	svc.CreateTaxRule(recDenied, httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/tax-master/rules", bytes.NewReader(body)), plainAdminID)
	if recDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for plain admin CreateTaxRule, got %d", recDenied.Code)
	}

	// 2. Maker creates tax rule
	recCreate := httptest.NewRecorder()
	svc.CreateTaxRule(recCreate, httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/tax-master/rules", bytes.NewReader(body)), makerID)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 for CreateTaxRule, got %d (%s)", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recCreate.Body.Bytes(), &created)

	// 3. Maker cannot self-approve
	decideBody, _ := json.Marshal(map[string]string{"decision": "approved", "reason": "CA approved"})
	recSelf := httptest.NewRecorder()
	svc.DecideTaxRule(recSelf, httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/tax-master/rules/"+created.Data.ID+"/decision", bytes.NewReader(decideBody)), makerID, created.Data.ID)
	if recSelf.Code != http.StatusForbidden {
		t.Fatalf("expected 403 SELF_APPROVAL_FORBIDDEN, got %d", recSelf.Code)
	}

	// 4. Checker approves rule
	recApprove := httptest.NewRecorder()
	svc.DecideTaxRule(recApprove, httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/tax-master/rules/"+created.Data.ID+"/decision", bytes.NewReader(decideBody)), checkerID, created.Data.ID)
	if recApprove.Code != http.StatusOK {
		t.Fatalf("expected 200 for checker DecideTaxRule, got %d (%s)", recApprove.Code, recApprove.Body.String())
	}

	// 5. Overlapping second rule for exact same scope/state is rejected on approval
	recCreate2 := httptest.NewRecorder()
	svc.CreateTaxRule(recCreate2, httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/tax-master/rules", bytes.NewReader(body)), makerID)
	var created2 struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recCreate2.Body.Bytes(), &created2)
	recOverlap := httptest.NewRecorder()
	svc.DecideTaxRule(recOverlap, httptest.NewRequest(http.MethodPost, "/api/v1/admin/finance/tax-master/rules/"+created2.Data.ID+"/decision", bytes.NewReader(decideBody)), checkerID, created2.Data.ID)
	if recOverlap.Code != http.StatusConflict {
		t.Fatalf("expected 409 CONFLICT on overlapping approved rule, got %d (%s)", recOverlap.Code, recOverlap.Body.String())
	}

	// 6. Compliance audit log is immutable
	if _, err := db.Exec(`DELETE FROM compliance_audit_events WHERE entity_id=$1::uuid`, created.Data.ID); err == nil {
		t.Fatal("expected immutable compliance_audit_events trigger to reject DELETE")
	}

	post := func(payload any, actor string, handler func(http.ResponseWriter, *http.Request, string), want int) string {
		t.Helper()
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(raw)), actor)
		if rec.Code != want {
			t.Fatalf("expected %d, got %d: %s", want, rec.Code, rec.Body.String())
		}
		var result struct{ Data struct{ ID string } }
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Data.ID
	}
	t.Setenv("APP_ENV", "qa")
	profile := map[string]any{"legal_name": "Abashyaka Demo Entity", "trade_name": "Abashyaka Demo",
		"entity_type": "llp", "registered_address": "Demo Registered Office, Odisha",
		"state_code": "21", "pan": "DEMOA0000A", "tan": "DEMO00000A", "cin_or_llpin": "DEMO-0001",
		"synthetic": true, "public_details": map[string]string{"brand_name": "Demo brand", "support_email": "support@example.test",
			"privacy_url": "https://example.test/privacy", "pan": "forbidden"}}
	post(profile, plainAdminID, svc.CreatePlatformLegalProfile, http.StatusForbidden)
	publicDetails := profile["public_details"].(map[string]string)
	publicDetails["website"] = "javascript:alert(1)"
	post(profile, makerID, svc.CreatePlatformLegalProfile, http.StatusBadRequest)
	delete(publicDetails, "website")
	profileID := post(profile, makerID, svc.CreatePlatformLegalProfile, http.StatusCreated)
	approve := map[string]string{"decision": "approved", "reason": "Independent disposable QA review"}
	decideProfile := func(id string) func(http.ResponseWriter, *http.Request, string) {
		return func(w http.ResponseWriter, r *http.Request, actor string) {
			svc.DecidePlatformLegalProfile(w, r, actor, id)
		}
	}
	post(approve, makerID, decideProfile(profileID), http.StatusForbidden)
	post(approve, checkerID, decideProfile(profileID), http.StatusOK)
	for kind, number := range map[string]string{"gst_regular": "21ABCDE1234F1Z5", "gst_tcs": "21ABCDE1234F2Z5", "fssai_central": "10000000000001"} {
		id := post(map[string]string{"legal_profile_id": profileID, "registration_type": kind, "registration_number": number,
			"issuing_authority": "Disposable QA", "state_code": "21"}, makerID, svc.CreatePlatformRegistration, http.StatusCreated)
		post(approve, checkerID, func(w http.ResponseWriter, r *http.Request, actor string) {
			svc.DecidePlatformRegistration(w, r, actor, id)
		}, http.StatusOK)
	}
	licenceID := post(map[string]string{"owner_type": "platform", "licence_type": "fssai_central",
		"licence_number": "DEMO-FSSAI-QA", "issuing_authority": "Disposable QA"}, makerID,
		func(w http.ResponseWriter, r *http.Request, actor string) { svc.CreateLicence(w, r, actor, "", true) }, http.StatusCreated)
	post(approve, checkerID, func(w http.ResponseWriter, r *http.Request, actor string) {
		svc.DecideLicence(w, r, actor, licenceID)
	}, http.StatusOK)
	profile["legal_name"] = "Abashyaka Demo Revised Entity"
	replacementID := post(profile, makerID, svc.CreatePlatformLegalProfile, http.StatusCreated)
	checkPublic := func(id, legalName string) {
		t.Helper()
		rec := httptest.NewRecorder()
		svc.GetPublicBusinessProfile(rec, httptest.NewRequest(http.MethodGet, "/api/v1/platform/business-profile", nil))
		var body struct{ Data map[string]any }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK ||
			rec.Header().Get("Cache-Control") != "no-store" || len(body.Data) != 7 ||
			body.Data["version"] != id || body.Data["legal_name"] != legalName ||
			body.Data["registered_address"] != profile["registered_address"] || body.Data["trade_name"] != profile["trade_name"] ||
			body.Data["synthetic"] != true || bytes.Contains(rec.Body.Bytes(), []byte("forbidden")) ||
			bytes.Contains(rec.Body.Bytes(), []byte("DEMOA0000A")) || !bytes.Contains(rec.Body.Bytes(), []byte("support@example.test")) {
			t.Fatalf("unexpected public profile version, cache or fields: status=%d decode=%v", rec.Code, err)
		}
		registrations, ok := body.Data["registrations"].([]any)
		if !ok || (id == profileID && len(registrations) != 3) || (id == replacementID && len(registrations) != 0) {
			t.Fatalf("published registrations are not linked to the selected profile: %v", registrations)
		}
	}
	checkPublic(profileID, "Abashyaka Demo Entity")
	var activeID string
	if err := db.Get(&activeID, `SELECT id::text FROM platform_legal_profiles WHERE status='approved'`); err != nil || activeID != profileID {
		t.Fatalf("pending replacement changed active profile %q: %v", activeID, err)
	}
	post(approve, checkerID, decideProfile(replacementID), http.StatusOK)
	checkPublic(replacementID, "Abashyaka Demo Revised Entity")
	t.Setenv("APP_ENV", "production")
	rec := httptest.NewRecorder()
	svc.GetPublicBusinessProfile(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNotFound || bytes.Contains(rec.Body.Bytes(), []byte("Demo Revised Entity")) {
		t.Fatalf("synthetic profile available outside QA: %d", rec.Code)
	}
	var active, history, registrations, licences int
	if err := db.QueryRow(`SELECT
		(SELECT count(*) FROM platform_legal_profiles WHERE status='approved' AND id=$1),
		(SELECT count(*) FROM platform_legal_profiles WHERE status='superseded' AND id=$2 AND effective_to IS NOT NULL),
		(SELECT count(*) FROM platform_registrations WHERE legal_profile_id=$2 AND status='approved'),
		(SELECT count(*) FROM compliance_licences WHERE id=$3 AND status='approved')`, replacementID, profileID, licenceID).
		Scan(&active, &history, &registrations, &licences); err != nil || active != 1 || history != 1 || registrations != 3 || licences != 1 {
		t.Fatalf("demo profile active=%d history=%d registrations=%d licences=%d: %v", active, history, registrations, licences, err)
	}
}
