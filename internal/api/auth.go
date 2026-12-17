package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	sessionCookieName = "vmpire_session"
	sessionTTL        = 24 * time.Hour
)

// AuthConfig holds credentials and signing secret for API authentication.
type AuthConfig struct {
	Username      string
	Password      string
	SessionSecret []byte
}

// NewAuthConfig creates an AuthConfig, generating a random session secret if empty.
func NewAuthConfig(username, password, secret string) (AuthConfig, error) {
	var key []byte
	if secret != "" {
		sum := sha256.Sum256([]byte(secret))
		key = sum[:]
	} else {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return AuthConfig{}, fmt.Errorf("generate session secret: %w", err)
		}
	}

	return AuthConfig{
		Username:      username,
		Password:      password,
		SessionSecret: key,
	}, nil
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if !s.checkCredentials(req.Username, req.Password) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid username or password"})
		return
	}

	expires := time.Now().Add(sessionTTL)
	token := s.signSession(req.Username, expires)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      req.Username,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": false})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	username, ok := s.authenticatedUser(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      username,
	})
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.authenticatedUser(r); !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (s *Server) authenticatedUser(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return "", false
	}
	return s.verifySession(cookie.Value)
}

func (s *Server) checkCredentials(username, password string) bool {
	uGot := sha256.Sum256([]byte(username))
	uWant := sha256.Sum256([]byte(s.auth.Username))
	pGot := sha256.Sum256([]byte(password))
	pWant := sha256.Sum256([]byte(s.auth.Password))

	uMatch := subtle.ConstantTimeCompare(uGot[:], uWant[:]) == 1
	pMatch := subtle.ConstantTimeCompare(pGot[:], pWant[:]) == 1
	return uMatch && pMatch
}

func (s *Server) signSession(username string, expires time.Time) string {
	payload := fmt.Sprintf("%s|%d", username, expires.Unix())
	mac := hmac.New(sha256.New, s.auth.SessionSecret)
	mac.Write([]byte(payload))
	sig := hex.EncodeToString(mac.Sum(nil))
	return payload + "|" + sig
}

func (s *Server) verifySession(token string) (string, bool) {
	parts := strings.Split(token, "|")
	if len(parts) != 3 {
		return "", false
	}
	username, expStr, sigHex := parts[0], parts[1], parts[2]
	if username == "" {
		return "", false
	}

	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().Unix() > expUnix {
		return "", false
	}

	payload := username + "|" + expStr
	mac := hmac.New(sha256.New, s.auth.SessionSecret)
	mac.Write([]byte(payload))
	expectedSig := mac.Sum(nil)

	gotSig, err := hex.DecodeString(sigHex)
	if err != nil || !hmac.Equal(gotSig, expectedSig) {
		return "", false
	}

	return username, true
}
