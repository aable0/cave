// Package handlers holds the HTTP API: thin handlers that validate input,
// call the db and storage packages, and return JSON.
package handlers

import (
	"log/slog"
	"net/http"
	"time"

	"cave/internal/auth"
	"cave/internal/config"
	"cave/internal/db"
	"cave/internal/storage"
)

// Server carries the dependencies shared by all handlers.
type Server struct {
	Cfg   config.Config
	DB    *db.DB
	Store *storage.Store
	Auth  *auth.Auth
	Now   func() time.Time
	Log   *slog.Logger
}

// Handler builds the full route table. frontend serves every non-API path.
func (s *Server) Handler(frontend http.Handler) http.Handler {
	api := http.NewServeMux()

	// Public endpoints.
	api.HandleFunc("GET /api/health", s.health)
	api.HandleFunc("POST /api/auth/login", s.login)

	// Everything else under /api/ requires a session.
	protected := func(pattern string, h http.HandlerFunc) {
		api.Handle(pattern, s.Auth.Middleware(h))
	}
	protected("POST /api/auth/logout", s.logout)
	protected("GET /api/auth/me", s.me)

	protected("GET /api/demos", s.listDemos)
	protected("POST /api/demos", s.createDemo)
	protected("GET /api/demos/{id}", s.getDemo)
	protected("PATCH /api/demos/{id}", s.patchDemo)
	protected("DELETE /api/demos/{id}", s.deleteDemo)
	protected("PUT /api/demos/{id}/cover", s.putCover)
	protected("GET /api/demos/{id}/cover", s.getCover)
	protected("DELETE /api/demos/{id}/cover", s.deleteCover)

	protected("POST /api/demos/{id}/versions", s.createVersion)
	protected("PATCH /api/versions/{id}", s.patchVersion)
	protected("DELETE /api/versions/{id}", s.deleteVersion)
	protected("GET /api/versions/{id}/stream", s.streamVersion)
	protected("GET /api/versions/{id}/download", s.downloadVersion)

	protected("GET /api/versions/{id}/notes", s.listNotes)
	protected("POST /api/versions/{id}/notes", s.createNote)
	protected("PATCH /api/notes/{id}", s.patchNote)
	protected("DELETE /api/notes/{id}", s.deleteNote)

	protected("GET /api/tags", s.listTags)

	// Catch-all so an unknown API path or method gets a JSON error (behind
	// auth) instead of the mux's plain-text reply or the frontend.
	protected("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})

	root := http.NewServeMux()
	root.Handle("/api/", api)
	root.Handle("/", frontend)
	return root
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
