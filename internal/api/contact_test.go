package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSiteContactPublicAndAdmin(t *testing.T) {
	s, _, _, _ := testSetup(t)

	if r := getJSON(t, s.Handler(), "/api/site/contact"); r.Code != 200 || r.Body.String() != "{\"contact\":\"\",\"enabled\":true}\n" {
		t.Fatalf("empty contact: %d %s", r.Code, r.Body.String())
	}
	if r := getJSON(t, s.Handler(), "/api/admin/contact"); r.Code != 404 {
		t.Fatalf("disabled admin exposed: %d", r.Code)
	}

	s.adminToken = "fixture-admin-token-0123456789"
	if r := getJSON(t, s.Handler(), "/api/admin/contact"); r.Code != 401 {
		t.Fatalf("anonymous admin read: %d", r.Code)
	}

	put := func(body any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPut, "/api/admin/contact", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+s.adminToken)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w
	}

	w := put(map[string]any{"contact": "  support@example.com  ", "enabled": true})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "support@example.com") || strings.Contains(w.Body.String(), "  support") {
		t.Fatalf("save email: %d %s", w.Code, w.Body.String())
	}
	if r := getJSON(t, s.Handler(), "/api/site/contact"); r.Code != 200 || !strings.Contains(r.Body.String(), "support@example.com") || !strings.Contains(r.Body.String(), "\"enabled\":true") {
		t.Fatalf("public contact: %d %s", r.Code, r.Body.String())
	}

	w = put(map[string]any{"contact": "https://t.me/chanshui", "enabled": false})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "https://t.me/chanshui") {
		t.Fatalf("save hidden link: %d %s", w.Code, w.Body.String())
	}
	if r := getJSON(t, s.Handler(), "/api/site/contact"); r.Code != 200 || !strings.Contains(r.Body.String(), "\"enabled\":false") || !strings.Contains(r.Body.String(), "https://t.me/chanshui") {
		t.Fatalf("hidden public contact: %d %s", r.Code, r.Body.String())
	}

	w = put(map[string]any{"contact": strings.Repeat("x", 501), "enabled": true})
	if w.Code != 400 {
		t.Fatalf("oversized contact accepted: %d %s", w.Code, w.Body.String())
	}
}
