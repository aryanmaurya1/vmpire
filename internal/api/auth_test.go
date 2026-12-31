package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewAuthConfigGeneratesRandomSecretWhenEmpty(t *testing.T) {
	a, err := NewAuthConfig("admin", "pass", "")
	if err != nil {
		t.Fatalf("NewAuthConfig: %v", err)
	}
	b, err := NewAuthConfig("admin", "pass", "")
	if err != nil {
		t.Fatalf("NewAuthConfig second: %v", err)
	}
	if len(a.SessionSecret) != 32 || len(b.SessionSecret) != 32 {
		t.Fatalf("expected 32-byte random secrets, got %d and %d", len(a.SessionSecret), len(b.SessionSecret))
	}
	if bytes.Equal(a.SessionSecret, b.SessionSecret) {
		t.Fatal("expected two random session secrets to differ")
	}
}

func TestSessionSignAndVerify(t *testing.T) {
	authCfg, err := NewAuthConfig("admin", "s3cr3t", "fixed-secret")
	if err != nil {
		t.Fatalf("NewAuthConfig: %v", err)
	}
	srv := NewServer(nil, authCfg)

	validToken := srv.signSession("admin", time.Now().Add(time.Hour))
	if user, ok := srv.verifySession(validToken); !ok || user != "admin" {
		t.Fatalf("expected valid token for admin, got (%q, %v)", user, ok)
	}

	expiredToken := srv.signSession("admin", time.Now().Add(-time.Minute))
	if _, ok := srv.verifySession(expiredToken); ok {
		t.Fatal("expected expired token to be rejected")
	}

	tampered := strings.Replace(validToken, "admin", "other", 1)
	if _, ok := srv.verifySession(tampered); ok {
		t.Fatal("expected tampered token to be rejected")
	}

	for _, malformed := range []string{"", "onlyone", "a|b", "|123|abcd", "admin|notanint|abcd", "admin|9999999999|zz"} {
		if _, ok := srv.verifySession(malformed); ok {
			t.Fatalf("expected malformed token %q to be rejected", malformed)
		}
	}
}

func TestAuthLoginMeLogoutFlow(t *testing.T) {
	authCfg, err := NewAuthConfig("admin", "correct-horse", "test-secret")
	if err != nil {
		t.Fatalf("NewAuthConfig: %v", err)
	}
	srv := NewServer(nil, authCfg)
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// Invalid JSON body -> 400.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader("{bad")))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed login JSON, got %d", rec.Code)
	}

	// Wrong credentials -> 401.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"admin","password":"wrong"}`)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad password, got %d", rec.Code)
	}

	// Valid credentials -> 200 + HttpOnly cookie.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"admin","password":"correct-horse"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d: %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != sessionCookieName || !cookies[0].HttpOnly {
		t.Fatalf("unexpected login cookies: %+v", cookies)
	}
	sessionCookie := cookies[0]

	// /api/auth/me with cookie -> 200.
	meReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	meReq.AddCookie(sessionCookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, meReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/auth/me, got %d", rec.Code)
	}
	var meBody map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &meBody); err != nil {
		t.Fatalf("decode /api/auth/me: %v", err)
	}
	if meBody["authenticated"] != true || meBody["username"] != "admin" {
		t.Fatalf("unexpected /api/auth/me body: %+v", meBody)
	}

	// /api/auth/logout clears cookie.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", rec.Code)
	}
	logoutCookies := rec.Result().Cookies()
	if len(logoutCookies) != 1 || logoutCookies[0].MaxAge >= 0 {
		t.Fatalf("expected cleared cookie on logout, got %+v", logoutCookies)
	}
}
