// Package auth implements the single-user password check and the signed,
// stateless session cookie.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	// CookieName is the session cookie's name.
	CookieName = "demovault_session"
	// SessionTTL is how long a login stays valid.
	SessionTTL = 30 * 24 * time.Hour

	tokenVersion = "v1"
)

// Auth verifies the password and issues/validates session cookies.
type Auth struct {
	password string
	secret   []byte
	secure   bool
	now      func() time.Time
}

// New builds an Auth. password is the plaintext password or a bcrypt hash
// (prefix "$2"); secret signs the cookies; secure sets the cookie's Secure
// flag; now is the clock (nil means time.Now).
func New(password, secret string, secure bool, now func() time.Time) *Auth {
	if now == nil {
		now = time.Now
	}
	return &Auth{password: password, secret: []byte(secret), secure: secure, now: now}
}

// CheckPassword reports whether candidate matches the configured password.
func (a *Auth) CheckPassword(candidate string) bool {
	if strings.HasPrefix(a.password, "$2") {
		return bcrypt.CompareHashAndPassword([]byte(a.password), []byte(candidate)) == nil
	}
	// Hash both sides first: ConstantTimeCompare returns early on a length
	// mismatch, which would otherwise reveal the password's length.
	want := sha256.Sum256([]byte(a.password))
	got := sha256.Sum256([]byte(candidate))
	return subtle.ConstantTimeCompare(want[:], got[:]) == 1
}

func (a *Auth) sign(payload string) string {
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// NewToken returns a signed token of the form "v1.<expiry unix>.<signature>".
func (a *Auth) NewToken() string {
	payload := tokenVersion + "." + strconv.FormatInt(a.now().Add(SessionTTL).Unix(), 10)
	return payload + "." + a.sign(payload)
}

// ValidToken reports whether token carries a valid signature and has not expired.
func (a *Auth) ValidToken(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != tokenVersion {
		return false
	}
	payload := parts[0] + "." + parts[1]
	if !hmac.Equal([]byte(parts[2]), []byte(a.sign(payload))) {
		return false
	}
	expiry, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return false
	}
	return a.now().Unix() < expiry
}

// SetSessionCookie issues a fresh session cookie.
func (a *Auth) SetSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    a.NewToken(),
		Path:     "/",
		Expires:  a.now().Add(SessionTTL),
		MaxAge:   int(SessionTTL / time.Second),
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie tells the browser to drop the session cookie.
func (a *Auth) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// Authenticated reports whether the request carries a valid session cookie.
func (a *Auth) Authenticated(r *http.Request) bool {
	c, err := r.Cookie(CookieName)
	return err == nil && a.ValidToken(c.Value)
}

// Middleware rejects unauthenticated requests with a 401 JSON error.
func (a *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.Authenticated(r) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"unauthorized"}` + "\n"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
