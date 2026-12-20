package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const secret = "0123456789abcdef0123456789abcdef"

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestCheckPasswordPlaintext(t *testing.T) {
	a := New("hunter2", secret, true, nil)
	if !a.CheckPassword("hunter2") {
		t.Error("correct password rejected")
	}
	for _, bad := range []string{"", "hunter", "hunter22", "HUNTER2"} {
		if a.CheckPassword(bad) {
			t.Errorf("wrong password %q accepted", bad)
		}
	}
}

func TestCheckPasswordBcrypt(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(hash), "$2") {
		t.Fatalf("unexpected hash prefix: %s", hash)
	}
	a := New(string(hash), secret, true, nil)
	if !a.CheckPassword("hunter2") {
		t.Error("correct password rejected")
	}
	if a.CheckPassword("wrong") {
		t.Error("wrong password accepted")
	}
	// The hash itself must not work as the password.
	if a.CheckPassword(string(hash)) {
		t.Error("bcrypt hash accepted as password")
	}
}

func TestTokenValidation(t *testing.T) {
	c := &clock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	a := New("pw", secret, true, c.now)
	token := a.NewToken()

	if !a.ValidToken(token) {
		t.Fatal("fresh token rejected")
	}

	// Tampering with the expiry or the signature invalidates it.
	parts := strings.Split(token, ".")
	forged := parts[0] + ".99999999999." + parts[2]
	for name, bad := range map[string]string{
		"forged expiry": forged,
		"bad signature": parts[0] + "." + parts[1] + ".AAAA",
		"empty":         "",
		"garbage":       "not-a-token",
		"wrong version": "v2." + parts[1] + "." + parts[2],
	} {
		if a.ValidToken(bad) {
			t.Errorf("%s accepted", name)
		}
	}

	// A different secret rejects it.
	if New("pw", strings.Repeat("x", 32), true, c.now).ValidToken(token) {
		t.Error("token accepted under a different secret")
	}

	// It expires after 30 days.
	c.t = c.t.Add(SessionTTL - time.Second)
	if !a.ValidToken(token) {
		t.Error("token rejected just before expiry")
	}
	c.t = c.t.Add(2 * time.Second)
	if a.ValidToken(token) {
		t.Error("expired token accepted")
	}
}

func TestSessionCookieAttributes(t *testing.T) {
	for _, secure := range []bool{true, false} {
		a := New("pw", secret, secure, nil)
		rec := httptest.NewRecorder()
		a.SetSessionCookie(rec)
		cookies := rec.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("got %d cookies", len(cookies))
		}
		c := cookies[0]
		if c.Name != "demovault_session" || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode ||
			c.Secure != secure || c.Path != "/" || c.MaxAge != 30*24*60*60 {
			t.Errorf("secure=%v: unexpected cookie %+v", secure, c)
		}
		if !a.ValidToken(c.Value) {
			t.Error("cookie value is not a valid token")
		}
	}
}

func TestMiddleware(t *testing.T) {
	a := New("pw", secret, false, nil)
	h := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/demos", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q", ct)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != `{"error":"unauthorized"}` {
		t.Errorf("body = %s", body)
	}

	req := httptest.NewRequest("GET", "/api/demos", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: a.NewToken()})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTeapot {
		t.Errorf("valid cookie: status %d", rec.Code)
	}

	req = httptest.NewRequest("GET", "/api/demos", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: "v1.1.bogus"})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("bad cookie: status %d", rec.Code)
	}
}
