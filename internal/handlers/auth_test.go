package handlers

import (
	"net/http"
	"strings"
	"testing"

	"cave/internal/auth"
)

func TestHealthIsPublic(t *testing.T) {
	e := newEnv(t)
	rec := e.get("/api/health")
	wantStatus(t, rec, http.StatusOK)
	if got := decode[map[string]string](t, rec); got["status"] != "ok" {
		t.Errorf("body = %s", rec.Body)
	}
}

func TestProtectedRoutesReturn401JSON(t *testing.T) {
	e := newEnv(t) // not logged in
	routes := []struct{ method, path string }{
		{"GET", "/api/auth/me"},
		{"POST", "/api/auth/logout"},
		{"GET", "/api/demos"},
		{"POST", "/api/demos"},
		{"GET", "/api/demos/x"},
		{"PATCH", "/api/demos/x"},
		{"DELETE", "/api/demos/x"},
		{"PUT", "/api/demos/x/cover"},
		{"GET", "/api/demos/x/cover"},
		{"DELETE", "/api/demos/x/cover"},
		{"POST", "/api/demos/x/versions"},
		{"PATCH", "/api/versions/x"},
		{"DELETE", "/api/versions/x"},
		{"GET", "/api/versions/x/stream"},
		{"GET", "/api/versions/x/download"},
		{"GET", "/api/versions/x/notes"},
		{"POST", "/api/versions/x/notes"},
		{"PATCH", "/api/notes/x"},
		{"DELETE", "/api/notes/x"},
		{"GET", "/api/tags"},
		{"GET", "/api/does-not-exist"}, // unknown paths don't leak past auth
		{"POST", "/api/health"},        // wrong method on a public path
	}
	for _, r := range routes {
		rec := e.do(r.method, r.path, nil, nil)
		if msg := wantError(t, rec, http.StatusUnauthorized); msg != "unauthorized" {
			t.Errorf("%s %s: error = %q", r.method, r.path, msg)
		}
	}
}

func TestLoginLogoutFlow(t *testing.T) {
	e := newEnv(t)

	// Wrong password: 401 and no cookie.
	rec := e.json("POST", "/api/auth/login", map[string]string{"password": "nope"})
	wantError(t, rec, http.StatusUnauthorized)
	if len(rec.Result().Cookies()) != 0 {
		t.Error("failed login set a cookie")
	}
	wantError(t, e.rawJSON("POST", "/api/auth/login", `{"password":`), http.StatusBadRequest)
	wantError(t, e.rawJSON("POST", "/api/auth/login", `{}`), http.StatusUnauthorized)

	// Correct password: cookie with the required attributes.
	rec = e.json("POST", "/api/auth/login", map[string]string{"password": testPassword})
	wantStatus(t, rec, http.StatusOK)
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies", len(cookies))
	}
	c := cookies[0]
	if c.Name != "demovault_session" || !c.HttpOnly || !c.Secure ||
		c.SameSite != http.SameSiteLaxMode || c.MaxAge != 30*24*3600 || c.Path != "/" {
		t.Errorf("cookie attributes wrong: %+v", c)
	}
	e.cookie = c

	rec = e.get("/api/auth/me")
	wantStatus(t, rec, http.StatusOK)
	if !decode[map[string]bool](t, rec)["authenticated"] {
		t.Errorf("me = %s", rec.Body)
	}
	wantStatus(t, e.get("/api/demos"), http.StatusOK)

	// Logged in, unknown API routes are JSON 404s, not the frontend.
	wantError(t, e.get("/api/does-not-exist"), http.StatusNotFound)
	wantError(t, e.do("DELETE", "/api/demos", nil, nil), http.StatusNotFound)

	// Logout clears the cookie.
	rec = e.do("POST", "/api/auth/logout", nil, nil)
	wantStatus(t, rec, http.StatusOK)
	cleared := rec.Result().Cookies()
	if len(cleared) != 1 || cleared[0].Name != auth.CookieName || cleared[0].MaxAge >= 0 || cleared[0].Value != "" {
		t.Errorf("logout did not clear the cookie: %+v", cleared)
	}
	e.cookie = nil
	wantError(t, e.get("/api/auth/me"), http.StatusUnauthorized)
}

func TestExpiredAndForgedSessionsRejected(t *testing.T) {
	e := newAuthedEnv(t)
	wantStatus(t, e.get("/api/auth/me"), http.StatusOK)

	good := e.cookie.Value
	e.cookie.Value = good[:len(good)-2] + "xx"
	wantError(t, e.get("/api/auth/me"), http.StatusUnauthorized)

	e.cookie.Value = good
	e.advance(auth.SessionTTL + 1)
	wantError(t, e.get("/api/auth/me"), http.StatusUnauthorized)
}

func TestFrontendServedOutsideAPI(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{"/", "/library", "/apix"} {
		rec := e.get(path)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "frontend") {
			t.Errorf("GET %s = %d %q", path, rec.Code, rec.Body)
		}
	}
}
