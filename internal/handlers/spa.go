package handlers

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

const (
	cacheImmutable  = "public, max-age=31536000, immutable"
	cacheRevalidate = "no-cache"
)

// Types the standard library only knows from the host's mime database,
// which a minimal container image does not have.
var spaContentTypes = map[string]string{
	".woff2":       "font/woff2",
	".webmanifest": "application/manifest+json",
}

// SPA serves the built single-page app from fsys (index.html at its root).
//
// A path that names a file is served as that file. Any other path without a
// file extension is a client-side route and gets index.html, so deep links
// and reloads work. A missing asset is a 404 rather than index.html, so a
// stale <script> tag fails loudly instead of receiving HTML.
//
// Vite content-hashes everything under /assets/, so those are cached
// forever; index.html and the other root files are revalidated every time.
// The router mounts this on "/" only, so it never sees /api/ requests.
func SPA(fsys fs.FS) http.Handler {
	index, indexErr := fs.ReadFile(fsys, "index.html")
	sum := sha256.Sum256(index)
	indexETag := `"` + hex.EncodeToString(sum[:8]) + `"`

	serveIndex := func(w http.ResponseWriter, r *http.Request) {
		if indexErr != nil {
			http.Error(w, "Cave web UI is not built into this binary. Run `make build-frontend` and rebuild, "+
				"or use the Vite dev server (`make dev-frontend`). The API is available under /api/.",
				http.StatusServiceUnavailable)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", cacheRevalidate)
		h.Set("ETag", indexETag)
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" || name == "index.html" {
			serveIndex(w, r)
			return
		}
		// Dotfiles (the dist/.gitkeep placeholder) are never served.
		if strings.HasPrefix(name, ".") || strings.Contains(name, "/.") {
			http.NotFound(w, r)
			return
		}

		info, err := fs.Stat(fsys, name)
		if err == nil && !info.Mode().IsRegular() {
			http.NotFound(w, r) // a build directory such as /assets/: no listings
			return
		}
		if err == nil {
			h := w.Header()
			if ct, ok := spaContentTypes[path.Ext(name)]; ok {
				h.Set("Content-Type", ct)
			}
			if strings.HasPrefix(name, "assets/") {
				h.Set("Cache-Control", cacheImmutable)
			} else {
				h.Set("Cache-Control", cacheRevalidate)
			}
			http.ServeFileFS(w, r, fsys, name)
			return
		}

		if strings.HasPrefix(name, "assets/") || path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		serveIndex(w, r)
	})
}
