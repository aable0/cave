package handlers

import (
	"net/http"
	"testing"
)

func (e *env) addNote(versionID string, ts float64, body string) noteJSON {
	e.t.Helper()
	rec := e.json("POST", "/api/versions/"+versionID+"/notes", map[string]any{"timestamp_sec": ts, "body": body})
	wantStatus(e.t, rec, http.StatusCreated)
	return decode[noteJSON](e.t, rec)
}

func (e *env) notes(versionID string) []noteJSON {
	e.t.Helper()
	rec := e.get("/api/versions/" + versionID + "/notes")
	wantStatus(e.t, rec, http.StatusOK)
	return decode[[]noteJSON](e.t, rec)
}

func TestVersionBoundTimestampedNotes(t *testing.T) {
	e := newAuthedEnv(t)
	demo := e.createDemo("Notes", nil)
	v1 := demo.Versions[0]
	v2 := e.addVersion(demo.ID, nil, wavPart(wavData(64, 4)))

	first := e.addNote(v1.ID, 42.5, "  duck pad on chorus  ")
	if first.VersionID != v1.ID || first.TimestampSec != 42.5 || first.Body != "duck pad on chorus" || first.ID == "" {
		t.Errorf("created note = %+v", first)
	}
	e.addNote(v1.ID, 3, "intro too long")
	e.addNote(v1.ID, 10.25, "snare too quiet")
	only := e.addNote(v2.ID, 7, "v2: snare fixed")

	// Ordered by timestamp, not by creation.
	got := e.notes(v1.ID)
	if len(got) != 3 || got[0].TimestampSec != 3 || got[1].TimestampSec != 10.25 || got[2].TimestampSec != 42.5 {
		t.Errorf("v1 notes = %+v", got)
	}
	// Notes stay with their version.
	if got := e.notes(v2.ID); len(got) != 1 || got[0].ID != only.ID {
		t.Errorf("v2 notes = %+v", got)
	}

	// Note counts appear on the demo detail (versions are newest first).
	detail := e.demo(demo.ID)
	if detail.Versions[0].NoteCount != 1 || detail.Versions[1].NoteCount != 3 {
		t.Errorf("note counts: v2=%d v1=%d", detail.Versions[0].NoteCount, detail.Versions[1].NoteCount)
	}

	// PATCH body only, timestamp only, then both.
	rec := e.rawJSON("PATCH", "/api/notes/"+first.ID, `{"body":"duck pad harder"}`)
	wantStatus(t, rec, http.StatusOK)
	if n := decode[noteJSON](t, rec); n.Body != "duck pad harder" || n.TimestampSec != 42.5 {
		t.Errorf("after body patch: %+v", n)
	}
	rec = e.rawJSON("PATCH", "/api/notes/"+first.ID, `{"timestamp_sec":1.5}`)
	wantStatus(t, rec, http.StatusOK)
	if n := decode[noteJSON](t, rec); n.Body != "duck pad harder" || n.TimestampSec != 1.5 {
		t.Errorf("after timestamp patch: %+v", n)
	}
	// It now sorts first.
	if got := e.notes(v1.ID); got[0].ID != first.ID {
		t.Errorf("re-timed note not first: %+v", got)
	}
	rec = e.rawJSON("PATCH", "/api/notes/"+first.ID, `{"timestamp_sec":0,"body":"start"}`)
	wantStatus(t, rec, http.StatusOK)
	if n := decode[noteJSON](t, rec); n.Body != "start" || n.TimestampSec != 0 {
		t.Errorf("after full patch: %+v", n)
	}

	// Validation.
	for _, body := range []string{
		`{}`, `{"body":"x"}`, `{"timestamp_sec":1}`, `{"timestamp_sec":-1,"body":"x"}`,
		`{"timestamp_sec":1,"body":"   "}`, `{"timestamp_sec":"1","body":"x"}`, `{"timestamp_sec":1,"body":"x","extra":1}`,
	} {
		if rec := e.rawJSON("POST", "/api/versions/"+v1.ID+"/notes", body); rec.Code != http.StatusBadRequest {
			t.Errorf("POST %s: status %d, want 400", body, rec.Code)
		}
	}
	for _, body := range []string{`{}`, `{"body":""}`, `{"timestamp_sec":-0.1}`} {
		if rec := e.rawJSON("PATCH", "/api/notes/"+first.ID, body); rec.Code != http.StatusBadRequest {
			t.Errorf("PATCH %s: status %d, want 400", body, rec.Code)
		}
	}
	wantError(t, e.rawJSON("POST", "/api/versions/missing/notes", `{"timestamp_sec":1,"body":"x"}`), http.StatusNotFound)
	wantError(t, e.get("/api/versions/missing/notes"), http.StatusNotFound)
	wantError(t, e.rawJSON("PATCH", "/api/notes/missing", `{"body":"x"}`), http.StatusNotFound)

	// DELETE.
	wantStatus(t, e.do("DELETE", "/api/notes/"+first.ID, nil, nil), http.StatusNoContent)
	wantError(t, e.do("DELETE", "/api/notes/"+first.ID, nil, nil), http.StatusNotFound)
	if got := e.notes(v1.ID); len(got) != 2 {
		t.Errorf("after delete: %d notes", len(got))
	}

	// Deleting a version takes its notes with it and leaves the other version's alone.
	wantStatus(t, e.do("DELETE", "/api/versions/"+v2.ID, nil, nil), http.StatusNoContent)
	wantError(t, e.rawJSON("PATCH", "/api/notes/"+only.ID, `{"body":"x"}`), http.StatusNotFound)
	if got := e.notes(v1.ID); len(got) != 2 {
		t.Errorf("v1 notes after deleting v2: %d", len(got))
	}
}
