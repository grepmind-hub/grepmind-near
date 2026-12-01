package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/internal/discovery"
	"grepmind-near/backend/internal/moderation"
	"grepmind-near/backend/internal/notifications"
	"grepmind-near/backend/internal/operations"
	"grepmind-near/backend/internal/platformcommerce"
	"grepmind-near/backend/pkg/config"
)

func TestMerchantWebPasswordLifecycle(t *testing.T) {
	db, owner, member, admin, unrelated, shop, otherShop, _, _, _, _ := newAPISecurityFixture(t)
	migration, err := os.ReadFile("../../migrations/056_merchant_web_credentials.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ALTER TABLE sessions ADD COLUMN user_agent TEXT, ADD COLUMN ip_address TEXT`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(migration)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles(user_id,role) VALUES($1,'admin')`, admin); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Env: "test", JWTSecret: "merchant-web-integration-only-secret", JWTAccessTTL: time.Hour, JWTRefreshTTL: time.Hour}
	svc := auth.NewService(db, cfg)
	router := setupRouter(svc, discovery.NewService(db, cfg), moderation.NewService(db, cfg), nil,
		notifications.NewHub(db.DB), operations.NewService(db), platformcommerce.NewService(db))
	token := func(id string) string {
		t.Helper()
		access, _, err := svc.IssueTokensForUser(t.Context(), id, "integration test", "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		return access
	}
	adminToken, mobileToken := token(admin), token(owner)
	request := func(method, path, bearer string, body map[string]string, status int) map[string]any {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(string(payload)))
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s returned %d, expected %d", method, path, w.Code, status)
		}
		var result struct{ Data json.RawMessage }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal("response is not JSON")
		}
		var data map[string]any
		_ = json.Unmarshal(result.Data, &data)
		return data
	}
	base := "/api/v1/admin/businesses/" + shop + "/web-access"
	ownerPath := base + "/" + owner
	login := "/api/v1/auth/merchant-web/login"
	directory := "/api/v1/merchant/businesses"
	request(http.MethodPost, ownerPath, "", nil, 401)
	request(http.MethodPost, ownerPath, mobileToken, nil, 403)
	request(http.MethodPost, base+"/"+unrelated, adminToken, nil, 403)
	request(http.MethodGet, base, adminToken, nil, 200)
	if _, err := db.Exec(`UPDATE businesses SET name='Hotel Chandan' WHERE id=$1`, shop); err != nil {
		t.Fatal(err)
	}
	var merchantCode string
	if err := db.Get(&merchantCode, `SELECT merchant_code FROM businesses WHERE id=$1`, shop); err != nil {
		t.Fatal(err)
	}
	issued := request(http.MethodPost, ownerPath, adminToken, nil, 200)
	username, password := issued["username"].(string), issued["temporary_password"].(string)
	if username != "hotel-chandan-"+strings.ToLower(merchantCode) || len(password) != 12 {
		t.Fatal("unexpected username or temporary password format")
	}
	credentials := map[string]string{"username": strings.ToUpper(username), "password": password}
	first := request(http.MethodPost, login, "", credentials, 200)
	if first["password_change_required"] != true || first["access_token"] != nil || first["refresh_token"] != nil {
		t.Fatal("temporary password should only unlock password setup")
	}
	credentials["new_password"] = "Local17"
	request(http.MethodPost, login, "", credentials, 400)
	credentials["new_password"] = "Local178"
	active := request(http.MethodPost, login, "", credentials, 200)
	access, refresh := active["access_token"].(string), active["refresh_token"].(string)
	delete(credentials, "new_password")
	request(http.MethodPost, login, "", credentials, 401)
	request(http.MethodGet, directory, access, nil, 200)
	request(http.MethodGet, "/api/v1/merchant/businesses/"+otherShop+"/bank-beneficiary", access, nil, 403)
	request(http.MethodPost, "/api/v1/merchant/businesses/"+shop+"/bank-beneficiary", access, nil, 403)
	profileRoute := "/api/v1/merchant/profile?business_id=" + shop
	request(http.MethodPatch, profileRoute, access, map[string]string{"name": "Updated isolated store"}, 200)
	if profile := request(http.MethodGet, profileRoute, access, nil, 200); profile["name"] != "Updated isolated store" {
		t.Fatal("profile changes did not persist")
	}
	request(http.MethodPatch, "/api/v1/merchant/profile?business_id="+otherShop, access,
		map[string]string{"name": "Unauthorized store update"}, 403)
	request(http.MethodGet, "/api/v1/merchant/products?business_id="+otherShop, access, nil, 403)
	request(http.MethodGet, "/api/v1/me", access, nil, 401)
	request(http.MethodGet, base, access, nil, 401)
	rotated := request(http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{"refresh_token": refresh}, 200)
	webAccess, webRefresh := rotated["access_token"].(string), rotated["refresh_token"].(string)
	request(http.MethodGet, directory, webAccess, nil, 200)
	request(http.MethodGet, "/api/v1/me", webAccess, nil, 401)

	reset := request(http.MethodPost, ownerPath, adminToken, nil, 200)
	if reset["username"] != username {
		t.Fatal("password reset changed the username")
	}
	request(http.MethodGet, directory, webAccess, nil, 401)
	request(http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{"refresh_token": webRefresh}, 401)
	request(http.MethodGet, directory, mobileToken, nil, 200)
	request(http.MethodPost, login, "", map[string]string{"username": username, "password": "Local178"}, 401)
	credentials["password"], credentials["new_password"] = reset["temporary_password"].(string), "second sample merchant password"
	active = request(http.MethodPost, login, "", credentials, 200)
	request(http.MethodDelete, ownerPath, adminToken, nil, 200)
	request(http.MethodGet, directory, active["access_token"].(string), nil, 401)
	request(http.MethodGet, directory, mobileToken, nil, 200)
	staff := request(http.MethodPost, base+"/"+member, adminToken, nil, 200)
	if !strings.HasSuffix(staff["username"].(string), "-"+member[:8]) {
		t.Fatal("staff username must have a distinct member suffix")
	}
	const legacyUsername = "merchant-22222222222222222222222222222222"
	if _, err := db.Exec(`UPDATE merchant_web_credentials SET username=$1 WHERE user_id=$2`, legacyUsername, member); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPost, login, "", map[string]string{
		"username": legacyUsername, "password": staff["temporary_password"].(string),
	}, 200)
	if _, err := db.Exec(`UPDATE merchant_web_credentials SET temporary_until=now()-interval '1 hour' WHERE user_id=$1`, member); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPost, login, "", map[string]string{
		"username": legacyUsername, "password": staff["temporary_password"].(string),
	}, 401)
	staff = request(http.MethodPost, base+"/"+member, adminToken, nil, 200)
	if staff["username"] == legacyUsername {
		t.Fatal("reset must replace legacy username")
	}
	staffPassword := "sample staff testing password"
	request(http.MethodPost, login, "", map[string]string{
		"username": staff["username"].(string), "password": staff["temporary_password"].(string),
		"new_password": staffPassword,
	}, 200)
	staffSession := request(http.MethodPost, login, "", map[string]string{
		"username": staff["username"].(string), "password": staffPassword,
	}, 200)
	staffAccess := staffSession["access_token"].(string)
	request(http.MethodPatch, profileRoute, staffAccess, map[string]string{"name": "Unauthorized staff update"}, 403)
	request(http.MethodGet, "/api/v1/merchant/products?business_id="+shop, staffAccess, nil, 200)
	request(http.MethodGet, "/api/v1/merchant/products?business_id="+otherShop, staffAccess, nil, 403)
	if _, err := db.Exec(`UPDATE business_members SET status='revoked' WHERE business_id=$1 AND user_id=$2`, shop, member); err != nil {
		t.Fatal(err)
	}
	request(http.MethodGet, directory, staffAccess, nil, 401)
	request(http.MethodPost, base+"/"+member, adminToken, nil, 403)
	unknown := map[string]string{"username": "merchant-11111111111111111111111111111111", "password": "wrong password"}
	for i := 0; i < 10; i++ {
		request(http.MethodPost, login, "", unknown, 401)
	}
	request(http.MethodPost, login, "", unknown, 429)
	var audits int
	if err := db.Get(&audits, `SELECT count(*) FROM audit_logs WHERE target_type='merchant_web_user' AND reason=$1`, shop); err != nil || audits != 5 {
		t.Fatalf("expected five audit rows, got %d (%v)", audits, err)
	}
}
