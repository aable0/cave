package handlers

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

const testIndexHTML = `<!doctype html><html><head><title>Cave</title></head><body><div id="root"></div></body></html>`

// builtFrontend mimics a Vite build: index.html, a hashed bundle, a root
// file, and the tracked placeholder.
func builtFrontend() fstest.MapFS {
	return fstest.MapFS{
		"index.html":             {Data: []byte(testIndexHTML)},
		"assets/index-abc1.js":   {Data: []byte(`console.log("cave")`)},
		"assets/font-abc1.woff2": {Data: []byte("wOF2 not really a font")},
		"favicon.svg":            {Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)},
		"manifest.webmanifest":   {Data: []byte(`{"name":"Cave"}`)},
		"icons/icon-192.png":     {Data: []byte("\x89PNG\r\n\x1a\n not really an image")},
		".gitkeep":               {Data: []byte{}},
	}
}

// The PWA files are fetched by the browser and the OS without a session
// (the manifest request carries no cookie), and a manifest served with the
// wrong type is ignored. The image has no mime database to guess from.
func TestSPAServesPWAFiles(t *testing.T) {
	e := newSPAEnv(t, builtFrontend(), false)
	for path, want := range map[string]string{
		"/manifest.webmanifest": "application/manifest+json",
		"/icons/icon-192.png":   "image/png",
	} {
		rec := e.get(path)
		wantStatus(t, rec, http.StatusOK)
		if ct := rec.Header().Get("Content-Type"); ct != want {
			t.Errorf("GET %s: Content-Type = %q, want %q", path, ct, want)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("GET %s: Cache-Control = %q, want no-cache", path, cc)
		}
	}
	// The icons directory itself is not a page.
	wantStatus(t, e.get("/icons/"), http.StatusNotFound)
}

// newSPAEnv is a server whose non-API paths are served by SPA(fsys).
func newSPAEnv(t *testing.T, fsys fstest.MapFS, loggedIn bool) *env {
	t.Helper()
	e := newEnv(t)
	e.h = e.srv.Handler(SPA(fsys))
	if loggedIn {
		e.login()
	}
	return e
}

func wantIndex(t *testing.T, e *env, path string) {
	t.Helper()
	rec := e.get(path)
	wantStatus(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("GET %s: Content-Type = %q, want text/html", path, ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("GET %s: Cache-Control = %q, want no-cache", path, cc)
	}
	if rec.Body.String() != testIndexHTML {
		t.Errorf("GET %s: body is not index.html: %s", path, rec.Body)
	}
}

func TestSPAServesIndexAtRoot(t *testing.T) {
	// No session: the shell itself is public, the API behind it is not.
	e := newSPAEnv(t, builtFrontend(), false)
	wantIndex(t, e, "/")
	wantIndex(t, e, "/index.html")
}

func TestSPAFallsBackToIndexForClientRoutes(t *testing.T) {
	e := newSPAEnv(t, builtFrontend(), false)
	for _, path := range []string{"/demos/test", "/demos/057154c3-2c0f-4dd0-8309-b37ab569774f", "/anything/else/"} {
		wantIndex(t, e, path)
	}
}

func TestSPAIndexRevalidatesWithETag(t *testing.T) {
	e := newSPAEnv(t, builtFrontend(), false)
	etag := e.get("/").Header().Get("ETag")
	if etag == "" {
		t.Fatal("index.html has no ETag")
	}
	rec := e.do("GET", "/demos/test", nil, map[string]string{"If-None-Match": etag})
	wantStatus(t, rec, http.StatusNotModified)
}

func TestSPAServesHashedAssetsAsImmutable(t *testing.T) {
	e := newSPAEnv(t, builtFrontend(), false)

	rec := e.get("/assets/index-abc1.js")
	wantStatus(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Errorf("Content-Type = %q, want javascript", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q, want immutable", cc)
	}
	if rec.Body.String() != `console.log("cave")` {
		t.Errorf("unexpected body: %s", rec.Body)
	}

	rec = e.get("/assets/font-abc1.woff2")
	wantStatus(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); ct != "font/woff2" {
		t.Errorf("woff2 Content-Type = %q, want font/woff2", ct)
	}
}

func TestSPARootFilesAreRevalidated(t *testing.T) {
	e := newSPAEnv(t, builtFrontend(), false)
	rec := e.get("/favicon.svg")
	wantStatus(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/svg+xml") {
		t.Errorf("Content-Type = %q, want image/svg+xml", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", cc)
	}
}

// A missing file must not be answered with index.html: a stale <script>
// would otherwise receive HTML with a 200.
func TestSPAMissingFilesAre404(t *testing.T) {
	e := newSPAEnv(t, builtFrontend(), false)
	for _, path := range []string{"/assets/gone-1234.js", "/assets/", "/assets", "/favicon.ico", "/robots.txt", "/.gitkeep", "/assets/.hidden"} {
		rec := e.get(path)
		wantStatus(t, rec, http.StatusNotFound)
		if strings.Contains(rec.Body.String(), "<div id=\"root\">") {
			t.Errorf("GET %s returned index.html", path)
		}
	}
}

func TestSPARejectsWrites(t *testing.T) {
	e := newSPAEnv(t, builtFrontend(), false)
	rec := e.do("POST", "/demos/test", nil, nil)
	wantStatus(t, rec, http.StatusMethodNotAllowed)
}

// The SPA fallback must never swallow /api/: unknown API routes keep their
// JSON errors, with and without a session.
func TestSPADoesNotHijackAPI(t *testing.T) {
	e := newSPAEnv(t, builtFrontend(), false)

	for _, path := range []string{"/api/does-not-exist", "/api/", "/api/demos/x/y/z"} {
		wantError(t, e.get(path), http.StatusUnauthorized)
	}

	e.login()
	for _, path := range []string{"/api/does-not-exist", "/api/", "/api/demos/x/y/z"} {
		if msg := wantError(t, e.get(path), http.StatusNotFound); msg != "not found" {
			t.Errorf("GET %s: error = %q, want %q", path, msg, "not found")
		}
	}

	// Real API routes still work behind the SPA handler.
	rec := e.get("/api/health")
	wantStatus(t, rec, http.StatusOK)
	rec = e.get("/api/demos")
	wantStatus(t, rec, http.StatusOK)
}

// A binary built without the frontend (fresh clone) still runs the API and
// explains itself on every page route.
func TestSPAWithoutBuild(t *testing.T) {
	e := newSPAEnv(t, fstest.MapFS{".gitkeep": {Data: []byte{}}}, true)

	for _, path := range []string{"/", "/demos/test"} {
		rec := e.get(path)
		wantStatus(t, rec, http.StatusServiceUnavailable)
		if !strings.Contains(rec.Body.String(), "make build-frontend") {
			t.Errorf("GET %s: body does not say how to build the UI: %s", path, rec.Body)
		}
	}
	wantStatus(t, e.get("/api/health"), http.StatusOK)
	wantStatus(t, e.get("/api/does-not-exist"), http.StatusNotFound)
}
