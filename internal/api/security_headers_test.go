package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSecurityHeadersMiddleware(t *testing.T) {
	authCfg, err := NewAuthConfig("admin", "secret", "test-session-secret")
	if err != nil {
		t.Fatalf("NewAuthConfig: %v", err)
	}
	srv := NewServer(nil, authCfg)
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html>"))
	})
	handler := SecurityHeaders(mux)

	for _, tc := range []struct {
		path             string
		wantStatus       int
		wantCacheControl string
	}{
		{path: "/", wantStatus: http.StatusOK, wantCacheControl: ""},
		{path: "/api/health", wantStatus: http.StatusOK, wantCacheControl: "no-store"},
		{path: "/api/auth/me", wantStatus: http.StatusUnauthorized, wantCacheControl: "no-store"},
		{path: "/api/vms", wantStatus: http.StatusUnauthorized, wantCacheControl: "no-store"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != tc.wantStatus {
			t.Errorf("%s: status = %d, want %d", tc.path, rec.Code, tc.wantStatus)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options = %q, want nosniff", tc.path, got)
		}
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("%s: X-Frame-Options = %q, want DENY", tc.path, got)
		}
		if got := rec.Header().Get("Referrer-Policy"); got != "same-origin" {
			t.Errorf("%s: Referrer-Policy = %q, want same-origin", tc.path, got)
		}
		if got := rec.Header().Get("Content-Security-Policy"); got != defaultCSP {
			t.Errorf("%s: Content-Security-Policy = %q, want %q", tc.path, got, defaultCSP)
		}
		if got := rec.Header().Get("Cache-Control"); got != tc.wantCacheControl {
			t.Errorf("%s: Cache-Control = %q, want %q", tc.path, got, tc.wantCacheControl)
		}
	}
}
