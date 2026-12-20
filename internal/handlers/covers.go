package handlers

import (
	"net/http"
	"os"

	"cave/internal/storage"
)

func (s *Server) putCover(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	// Check the demo exists before reading the body.
	if _, err := s.DB.GetDemo(r.Context(), id); err != nil {
		s.fail(w, r, "demo", err)
		return
	}
	u, e := s.parseUpload(w, r, false, true)
	if e != nil {
		writeAPIError(w, e)
		return
	}
	defer u.cleanup()

	coverType, e := detectCover(u.cover)
	if e != nil {
		writeAPIError(w, e)
		return
	}
	name := id + coverType.Ext
	if err := s.Store.CommitCover(u.cover.tmp, name); err != nil {
		s.fail(w, r, "demo", err)
		return
	}
	old, err := s.DB.SetCover(r.Context(), id, &name, s.Now())
	if err != nil {
		// Leave the file alone if it replaced the current cover in place.
		if current, getErr := s.DB.GetDemo(r.Context(), id); getErr != nil ||
			current.CoverFilename == nil || *current.CoverFilename != name {
			s.Store.RemoveCover(name)
		}
		s.fail(w, r, "demo", err)
		return
	}
	if old != nil && *old != name {
		if err := s.Store.RemoveCover(*old); err != nil {
			s.Log.Error("removing replaced cover failed", "demo", id, "err", err)
		}
	}
	s.respondDemo(w, r, http.StatusOK, id)
}

func (s *Server) getCover(w http.ResponseWriter, r *http.Request) {
	demo, err := s.DB.GetDemo(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, "demo", err)
		return
	}
	if demo.CoverFilename == nil {
		writeError(w, http.StatusNotFound, "demo has no cover")
		return
	}
	path, err := s.Store.CoverPath(*demo.CoverFilename)
	if err != nil {
		s.fail(w, r, "cover", err)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		s.Log.Error("cover file missing", "demo", demo.ID, "err", err)
		writeError(w, http.StatusNotFound, "cover file not found")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		s.fail(w, r, "cover", err)
		return
	}

	w.Header().Set("Content-Type", storage.CoverMIME(*demo.CoverFilename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Query().Has("v") {
		// cover_url carries a version stamp, so this exact URL never changes.
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
	http.ServeContent(w, r, "", info.ModTime(), f)
}

func (s *Server) deleteCover(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	old, err := s.DB.SetCover(r.Context(), id, nil, s.Now())
	if err != nil {
		s.fail(w, r, "demo", err)
		return
	}
	if old != nil {
		if err := s.Store.RemoveCover(*old); err != nil {
			s.Log.Error("removing cover failed", "demo", id, "err", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
