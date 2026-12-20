package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"cave/internal/db"
)

type noteJSON struct {
	ID           string    `json:"id"`
	VersionID    string    `json:"version_id"`
	TimestampSec float64   `json:"timestamp_sec"`
	Body         string    `json:"body"`
	CreatedAt    time.Time `json:"created_at"`
}

func toNote(n db.Note) noteJSON {
	return noteJSON{ID: n.ID, VersionID: n.VersionID, TimestampSec: n.TimestampSec, Body: n.Body, CreatedAt: n.CreatedAt}
}

// noteInput is the body of both POST and PATCH; pointers show which
// fields were sent.
type noteInput struct {
	TimestampSec *float64 `json:"timestamp_sec"`
	Body         *string  `json:"body"`
}

func (in *noteInput) validate() *apiError {
	if in.TimestampSec != nil && *in.TimestampSec < 0 {
		return badRequest("timestamp_sec must be zero or greater")
	}
	if in.Body != nil {
		body := strings.TrimSpace(*in.Body)
		if body == "" {
			return badRequest("body cannot be empty")
		}
		if utf8.RuneCountInString(body) > maxNoteLen {
			return badRequest(fmt.Sprintf("body must be at most %d characters", maxNoteLen))
		}
		in.Body = &body
	}
	return nil
}

func (s *Server) listNotes(w http.ResponseWriter, r *http.Request) {
	versionID := r.PathValue("id")
	if _, err := s.DB.GetVersion(r.Context(), versionID); err != nil {
		s.fail(w, r, "version", err)
		return
	}
	notes, err := s.DB.ListNotes(r.Context(), versionID)
	if err != nil {
		s.fail(w, r, "notes", err)
		return
	}
	out := make([]noteJSON, 0, len(notes))
	for _, n := range notes {
		out = append(out, toNote(n))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createNote(w http.ResponseWriter, r *http.Request) {
	var in noteInput
	if e := decodeJSON(w, r, &in); e != nil {
		writeAPIError(w, e)
		return
	}
	if in.TimestampSec == nil || in.Body == nil {
		writeError(w, http.StatusBadRequest, "timestamp_sec and body are required")
		return
	}
	if e := in.validate(); e != nil {
		writeAPIError(w, e)
		return
	}
	versionID := r.PathValue("id")
	if _, err := s.DB.GetVersion(r.Context(), versionID); err != nil {
		s.fail(w, r, "version", err)
		return
	}
	note, err := s.DB.CreateNote(r.Context(), db.Note{
		ID: db.NewID(), VersionID: versionID, TimestampSec: *in.TimestampSec,
		Body: *in.Body, CreatedAt: s.Now(),
	})
	if err != nil {
		s.fail(w, r, "note", err)
		return
	}
	writeJSON(w, http.StatusCreated, toNote(note))
}

func (s *Server) patchNote(w http.ResponseWriter, r *http.Request) {
	var in noteInput
	if e := decodeJSON(w, r, &in); e != nil {
		writeAPIError(w, e)
		return
	}
	if in.TimestampSec == nil && in.Body == nil {
		writeError(w, http.StatusBadRequest, "send timestamp_sec and/or body")
		return
	}
	if e := in.validate(); e != nil {
		writeAPIError(w, e)
		return
	}
	note, err := s.DB.UpdateNote(r.Context(), r.PathValue("id"), in.Body, in.TimestampSec)
	if err != nil {
		s.fail(w, r, "note", err)
		return
	}
	writeJSON(w, http.StatusOK, toNote(note))
}

func (s *Server) deleteNote(w http.ResponseWriter, r *http.Request) {
	if err := s.DB.DeleteNote(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, r, "note", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
