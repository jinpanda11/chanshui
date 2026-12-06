package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSponsorsPublicAndAdmin(t *testing.T) {
	s, _, _, _ := testSetup(t)

	// Public endpoint is empty until an admin saves something.
	if r := getJSON(t, s.Handler(), "/api/sponsors"); r.Code != 200 || r.Body.String() != "{\"items\":[]}\n" {
		t.Fatalf("empty sponsors: %d %s", r.Code, r.Body.String())
	}

	// Admin endpoint stays closed while no token is configured.
	if r := getJSON(t, s.Handler(), "/api/admin/sponsors"); r.Code != 404 {
		t.Fatalf("disabled admin exposed: %d", r.Code)
	}

	s.adminToken = "fixture-admin-token-0123456789"

	// Without a bearer token the admin list and save must be rejected.
	if r := getJSON(t, s.Handler(), "/api/admin/sponsors"); r.Code != 401 {
		t.Fatalf("anonymous admin read: %d", r.Code)
	}

	put := func(body any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPut, "/api/admin/sponsors", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+s.adminToken)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w
	}

	w := put(map[string]any{"items": []map[string]any{
		{"id": "sp-acme", "name": " Acme ", "text": "新用户注册送 $5 ", "url": "https://example.com", "expires_at": "2099-12-31", "enabled": true},
		{"id": "sp-acme", "name": "Hidden", "text": "内部测试", "enabled": false},
		{"id": "sp-expired", "name": "Expired", "text": "过期活动", "expires_at": "2000-01-01", "enabled": true},
	}})
	if w.Code != 200 {
		t.Fatalf("save sponsors: %d %s", w.Code, w.Body.String())
	}
	var saved struct {
		Items []Sponsor `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Items) != 3 {
		t.Fatalf("want 3 sponsors, got %d", len(saved.Items))
	}
	if saved.Items[0].Name != "Acme" || saved.Items[0].Text != "新用户注册送 $5" {
		t.Fatalf("sponsor not trimmed: %+v", saved.Items[0])
	}
	if saved.Items[0].ID == saved.Items[1].ID {
		t.Fatalf("duplicate IDs were not replaced: %q", saved.Items[0].ID)
	}

	// Public view only includes enabled sponsors.
	r := getJSON(t, s.Handler(), "/api/sponsors")
	var pub struct {
		Items []Sponsor `json:"items"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if r.Code != 200 || len(pub.Items) != 1 || pub.Items[0].Name != "Acme" || pub.Items[0].ExpiresAt != "2099-12-31" {
		t.Fatalf("public sponsors: %d %s", r.Code, r.Body.String())
	}

	// Admin view returns the disabled entry too.
	adminReq := httptest.NewRequest(http.MethodGet, "/api/admin/sponsors", nil)
	adminReq.Header.Set("Authorization", "Bearer "+s.adminToken)
	adminW := httptest.NewRecorder()
	s.Handler().ServeHTTP(adminW, adminReq)
	if adminW.Code != 200 || !bytes.Contains(adminW.Body.Bytes(), []byte("Hidden")) || !bytes.Contains(adminW.Body.Bytes(), []byte("Expired")) {
		t.Fatalf("admin list: %d %s", adminW.Code, adminW.Body.String())
	}
	// Invalid links are rejected.
	w = put(map[string]any{"items": []map[string]any{
		{"name": "Bad", "text": "x", "url": "javascript:alert(1)", "enabled": true},
	}})
	if w.Code != 400 {
		t.Fatalf("javascript URL accepted: %d %s", w.Code, w.Body.String())
	}
	// Invalid expiry dates are rejected.
	w = put(map[string]any{"items": []map[string]any{
		{"name": "Bad date", "text": "x", "expires_at": "2099/12/31", "enabled": true},
	}})
	if w.Code != 400 {
		t.Fatalf("invalid expiry accepted: %d %s", w.Code, w.Body.String())
	}
}
