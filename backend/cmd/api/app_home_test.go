package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestHomeConfigurationPublication(t *testing.T) {
	db, admin, _, _, _, _, _, _, _, _, _ := newAPISecurityFixture(t)
	const path = "/api/v1/home-banner-images/20261129_0123456789abcdef.webp"
	if _, err := db.Exec(`INSERT INTO media_uploads(purpose,object_key)
		VALUES ('home-banner','home-banner/20261129_0123456789abcdef.webp')`); err != nil {
		t.Fatal(err)
	}
	var area string
	if err := db.Get(&area, `SELECT id::text FROM platform_delivery_localities WHERE slug='kuanpal'`); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	active := homeSlide{
		ID: uuid.NewString(), ImageURL: path, Alt: "Local offers", Size: "compact", Fit: "cover",
		Placement: "home", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
		LocalityIDs: []string{area}, TargetKind: "category", TargetID: "grocery",
	}
	future := active
	future.ID, future.StartsAt, future.EndsAt = uuid.NewString(), now.Add(time.Hour), now.Add(2*time.Hour)
	cfg := defaultHomeConfiguration()
	cfg.Slides = []homeSlide{active, future}
	adminWrite := func(revision int64, action string, expected int) {
		t.Helper()
		body, err := json.Marshal(homeConfigUpdate{Revision: revision, Action: action, Config: cfg})
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		updateAdminHome(nil, db, w, httptest.NewRequest(http.MethodPut, "/", bytes.NewReader(body)), admin)
		if w.Code != expected {
			t.Fatalf("%s returned %d, expected %d, body %s", action, w.Code, expected, w.Body.String())
		}
	}
	publicRead := func(locality string) *homeConfiguration {
		t.Helper()
		w := httptest.NewRecorder()
		getPublicHome(db, w, httptest.NewRequest(http.MethodGet, "/?locality_id="+locality, nil), false)
		var response struct{ Data *homeConfiguration }
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &response) != nil {
			t.Fatalf("public Home returned %d, body %s", w.Code, w.Body.String())
		}
		return response.Data
	}
	adminWrite(0, "save", http.StatusOK)
	if got := publicRead(area); got != nil {
		t.Fatal("draft content was visible to customers")
	}
	adminWrite(1, "publish", http.StatusOK)
	if got := publicRead(area); got == nil || len(got.Slides) != 1 || got.Slides[0].ID != active.ID {
		t.Fatalf("scheduled and targeted slides did not filter correctly: %#v", got)
	}
	if got := publicRead(uuid.NewString()); len(got.Slides) != 0 {
		t.Fatal("locality-targeted slide was visible outside its area")
	}
	adminWrite(1, "restore", http.StatusConflict)
	adminWrite(2, "restore", http.StatusOK)
	if got := publicRead(area); len(got.Slides) != 0 {
		t.Fatal("restore did not remove the published slides")
	}
}
