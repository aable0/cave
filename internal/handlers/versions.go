package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"cave/internal/db"
)

func (s *Server) createVersion(w http.ResponseWriter, r *http.Request) {
	demoID := r.PathValue("id")
	// Check the demo exists before reading a potentially large body.
	if _, err := s.DB.GetDemo(r.Context(), demoID); err != nil {
		s.fail(w, r, "demo", err)
		return
	}
	u, e := s.parseUpload(w, r, true, false)
	if e != nil {
		writeAPIError(w, e)
		return
	}
	defer u.cleanup()

	audioType, e := detectAudio(u.audio)
	if e != nil {
		writeAPIError(w, e)
		return
	}
	label, e := validLabel(u.fields["label"])
	if e != nil {
		writeAPIError(w, e)
		return
	}
	duration, e := parseDurationField(u.fields["duration_sec"])
	if e != nil {
		writeAPIError(w, e)
		return
	}
	peaks, e := parsePeaksField(u.fields["peaks_json"])
	if e != nil {
		writeAPIError(w, e)
		return
	}

	versionID := db.NewID()
	audioName := versionID + audioType.Ext
	if err := s.Store.CommitAudio(u.audio.tmp, demoID, audioName); err != nil {
		s.fail(w, r, "demo", err)
		return
	}
	version, err := s.DB.AddVersion(r.Context(), db.Version{
		ID: versionID, DemoID: demoID, Label: label, Filename: audioName,
		OriginalName: originalName(u.audio.name), MimeType: audioType.MIME,
		SizeBytes: u.audio.tmp.Size, DurationSec: duration, PeaksJSON: peaks, CreatedAt: s.Now(),
	})
	if err != nil {
		s.Store.RemoveAudio(demoID, audioName)
		s.fail(w, r, "demo", err)
		return
	}
	writeJSON(w, http.StatusCreated, toVersion(version))
}

func (s *Server) patchVersion(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Label *string `json:"label"`
	}
	if e := decodeJSON(w, r, &body); e != nil {
		writeAPIError(w, e)
		return
	}
	if body.Label == nil {
		writeError(w, http.StatusBadRequest, "label is required")
		return
	}
	label, e := validLabel(*body.Label)
	if e != nil {
		writeAPIError(w, e)
		return
	}
	version, err := s.DB.UpdateVersionLabel(r.Context(), r.PathValue("id"), label, s.Now())
	if err != nil {
		s.fail(w, r, "version", err)
		return
	}
	writeJSON(w, http.StatusOK, toVersion(version))
}

func (s *Server) deleteVersion(w http.ResponseWriter, r *http.Request) {
	version, err := s.DB.DeleteVersion(r.Context(), r.PathValue("id"), s.Now())
	if errors.Is(err, db.ErrLastVersion) {
		writeError(w, http.StatusConflict, "cannot delete the last remaining version; delete the demo instead")
		return
	}
	if err != nil {
		s.fail(w, r, "version", err)
		return
	}
	if err := s.Store.RemoveAudio(version.DemoID, version.Filename); err != nil {
		s.Log.Error("removing version audio failed", "version", version.ID, "err", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) streamVersion(w http.ResponseWriter, r *http.Request) {
	s.serveAudio(w, r, false)
}

func (s *Server) downloadVersion(w http.ResponseWriter, r *http.Request) {
	s.serveAudio(w, r, true)
}

// serveAudio sends a version's file through http.ServeContent, which
// implements Range requests (required by iOS Safari) and conditional GETs.
func (s *Server) serveAudio(w http.ResponseWriter, r *http.Request, attachment bool) {
	version, err := s.DB.GetVersion(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, "version", err)
		return
	}
	path, err := s.Store.AudioPath(version.DemoID, version.Filename)
	if err != nil {
		s.fail(w, r, "version", err)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		s.Log.Error("audio file missing", "version", version.ID, "err", err)
		writeError(w, http.StatusNotFound, "audio file not found")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		s.fail(w, r, "version", err)
		return
	}

	if attachment {
		demo, err := s.DB.GetDemo(r.Context(), version.DemoID)
		if err != nil {
			s.fail(w, r, "demo", err)
			return
		}
		w.Header().Set("Content-Disposition",
			contentDisposition(demo.Title, version.VersionNumber, filepath.Ext(version.Filename)))
	}
	w.Header().Set("Content-Type", version.MimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// A version's bytes never change; a new bounce gets a new version ID.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, "", info.ModTime(), f)
}

// contentDisposition builds `attachment; filename="<title>_v<N>.<ext>"`.
// The plain filename is ASCII-only; when the title has other letters an
// RFC 5987 filename* parameter carries the full UTF-8 name as well.
func contentDisposition(title string, versionNumber int, ext string) string {
	suffix := fmt.Sprintf("_v%d%s", versionNumber, ext)
	ascii := sanitizeTitle(title, true) + suffix
	full := sanitizeTitle(title, false) + suffix
	header := fmt.Sprintf(`attachment; filename="%s"`, ascii)
	if full != ascii {
		header += "; filename*=UTF-8''" + url.PathEscape(full)
	}
	return header
}

// sanitizeTitle reduces a demo title to letters, digits, '-' and '_'
// (whitespace becomes '_'). It returns "demo" if nothing usable is left.
func sanitizeTitle(title string, asciiOnly bool) string {
	const maxRunes = 80
	var b strings.Builder
	count := 0
	lastUnderscore := true // suppresses a leading or repeated '_'
	for _, r := range title {
		if count >= maxRunes {
			break
		}
		switch {
		case unicode.IsSpace(r) || r == '_':
			if !lastUnderscore {
				b.WriteByte('_')
				count++
				lastUnderscore = true
			}
			continue
		case r == '-':
		case r < 128:
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
				continue
			}
		case asciiOnly:
			continue
		case !(unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)):
			continue
		}
		b.WriteRune(r)
		count++
		lastUnderscore = false
	}
	out := strings.Trim(b.String(), "_-")
	if out == "" {
		return "demo"
	}
	return out
}

// originalName tidies the client's filename for storage in the database.
// It is only ever returned as metadata, never used as a path.
func originalName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > 255 {
		name = string(runes[len(runes)-255:]) // keep the extension end
	}
	return name
}
