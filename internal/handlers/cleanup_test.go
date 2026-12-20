package handlers

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func pngPart() filePart {
	return filePart{field: "cover", filename: "art.png", contentType: "image/png", data: pngData()}
}

func TestDeleteVersionRemovesFileAndGuardsLastVersion(t *testing.T) {
	e := newAuthedEnv(t)
	t0 := e.clock
	demo := e.createDemo("Cleanup", nil)
	v1 := demo.Versions[0]
	e.advance(time.Hour)
	v2 := e.addVersion(demo.ID, nil, wavPart(wavData(64, 1)))
	e.advance(time.Hour)
	v3 := e.addVersion(demo.ID, nil, filePart{field: "audio", filename: "c.mp3", data: mp3Data(64, 2)})
	t3 := e.clock
	e.wantFiles("audio", demo.ID+"/"+v1.ID+".wav", demo.ID+"/"+v2.ID+".wav", demo.ID+"/"+v3.ID+".mp3")

	// Deleting an older version removes just its file and keeps the audio date.
	t4 := e.advance(time.Hour)
	wantStatus(t, e.do("DELETE", "/api/versions/"+v2.ID, nil, nil), http.StatusNoContent)
	e.wantFiles("audio", demo.ID+"/"+v1.ID+".wav", demo.ID+"/"+v3.ID+".mp3")
	got := e.demo(demo.ID)
	if got.VersionCount != 2 || !got.AudioUpdatedAt.Equal(t3) || !got.UpdatedAt.Equal(t4) {
		t.Errorf("after deleting v2: count=%d audio=%v updated=%v", got.VersionCount, got.AudioUpdatedAt, got.UpdatedAt)
	}
	wantError(t, e.get("/api/versions/"+v2.ID+"/stream"), http.StatusNotFound)
	wantError(t, e.do("DELETE", "/api/versions/"+v2.ID, nil, nil), http.StatusNotFound)

	// Deleting the newest version moves audio_updated_at back to the remaining one.
	wantStatus(t, e.do("DELETE", "/api/versions/"+v3.ID, nil, nil), http.StatusNoContent)
	e.wantFiles("audio", demo.ID+"/"+v1.ID+".wav")
	if got := e.demo(demo.ID); !got.AudioUpdatedAt.Equal(t0) || got.LatestVersion.ID != v1.ID {
		t.Errorf("after deleting v3: audio=%v latest=%v", got.AudioUpdatedAt, got.LatestVersion.ID)
	}

	// The last remaining version cannot be deleted; its file stays playable.
	rec := e.do("DELETE", "/api/versions/"+v1.ID, nil, nil)
	if msg := wantError(t, rec, http.StatusConflict); !strings.Contains(msg, "last remaining version") {
		t.Errorf("error = %q", msg)
	}
	e.wantFiles("audio", demo.ID+"/"+v1.ID+".wav")
	wantStatus(t, e.get("/api/versions/"+v1.ID+"/stream"), http.StatusOK)

	// The freed number is reused by the next upload (documented behaviour).
	if next := e.addVersion(demo.ID, nil, wavPart(wavData(64, 3))); next.VersionNumber != 2 {
		t.Errorf("next version number = %d", next.VersionNumber)
	}
}

func TestDeleteDemoRemovesAllFiles(t *testing.T) {
	e := newAuthedEnv(t)
	keep := e.createDemo("Keep", map[string]string{"tags": "shared,keep"}, wavPart(wavData(64, 0)), pngPart())
	gone := e.createDemo("Gone", map[string]string{"tags": "shared,gone"}, wavPart(wavData(64, 1)), pngPart())
	v2 := e.addVersion(gone.ID, nil, wavPart(wavData(64, 2)))
	note := e.addNote(v2.ID, 1, "x")
	e.wantFiles("covers", keep.ID+".png", gone.ID+".png")

	wantStatus(t, e.do("DELETE", "/api/demos/"+gone.ID, nil, nil), http.StatusNoContent)

	// Only the other demo's files remain, and the audio directory itself is gone.
	e.wantFiles("audio", keep.ID+"/"+keep.Versions[0].ID+".wav")
	e.wantFiles("covers", keep.ID+".png")
	if dirs := e.filesUnder("audio"); len(dirs) != 1 {
		t.Errorf("audio files = %v", dirs)
	}

	// Every record went with it.
	wantError(t, e.get("/api/demos/"+gone.ID), http.StatusNotFound)
	wantError(t, e.get("/api/demos/"+gone.ID+"/cover"), http.StatusNotFound)
	wantError(t, e.get("/api/versions/"+v2.ID+"/stream"), http.StatusNotFound)
	wantError(t, e.get("/api/versions/"+v2.ID+"/notes"), http.StatusNotFound)
	wantError(t, e.rawJSON("PATCH", "/api/notes/"+note.ID, `{"body":"x"}`), http.StatusNotFound)
	wantError(t, e.do("DELETE", "/api/demos/"+gone.ID, nil, nil), http.StatusNotFound)

	if titles := e.listTitles(""); !equalStrings(titles, []string{"Keep"}) {
		t.Errorf("remaining demos = %v", titles)
	}
	// Tags used only by the deleted demo are no longer listed.
	body := e.get("/api/tags").Body.String()
	if strings.Contains(body, "gone") || !strings.Contains(body, `"shared"`) || !strings.Contains(body, `"keep"`) {
		t.Errorf("tags after delete = %s", body)
	}
}

func TestCoverLifecycle(t *testing.T) {
	e := newAuthedEnv(t)
	demo := e.createDemo("Covers", nil)
	base := "/api/demos/" + demo.ID + "/cover"

	wantError(t, e.get(base), http.StatusNotFound) // no cover yet

	// Upload.
	e.advance(time.Minute)
	rec := e.upload("PUT", base, nil, pngPart())
	wantStatus(t, rec, http.StatusOK)
	got := decode[demoDetailJSON](t, rec)
	if got.CoverURL == nil || !strings.HasPrefix(*got.CoverURL, base+"?v=") {
		t.Fatalf("cover_url = %v", got.CoverURL)
	}
	if !got.AudioUpdatedAt.Equal(demo.AudioUpdatedAt) || !got.UpdatedAt.After(demo.UpdatedAt) {
		t.Errorf("cover upload timestamps: audio=%v updated=%v", got.AudioUpdatedAt, got.UpdatedAt)
	}
	e.wantFiles("covers", demo.ID+".png")
	firstURL := *got.CoverURL

	// Serve: the stamped URL is immutable, the bare one revalidates.
	rec = e.get(firstURL)
	wantStatus(t, rec, http.StatusOK)
	if rec.Header().Get("Content-Type") != "image/png" || rec.Body.String() != string(pngData()) {
		t.Errorf("cover response wrong: %v", rec.Header())
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") || !strings.Contains(cc, "private") {
		t.Errorf("stamped Cache-Control = %q", cc)
	}
	if cc := e.get(base).Header().Get("Cache-Control"); cc != "private, no-cache" {
		t.Errorf("bare Cache-Control = %q", cc)
	}

	// Replace with a different extension: old file removed, URL stamp changes.
	e.advance(time.Minute)
	rec = e.upload("PUT", base, nil, filePart{field: "cover", filename: "new.jpeg", contentType: "image/jpeg", data: jpgData()})
	wantStatus(t, rec, http.StatusOK)
	e.wantFiles("covers", demo.ID+".jpg")
	if got := decode[demoDetailJSON](t, rec); got.CoverURL == nil || *got.CoverURL == firstURL {
		t.Errorf("cover_url did not change: %v", got.CoverURL)
	}
	if rec := e.get(base); rec.Header().Get("Content-Type") != "image/jpeg" || rec.Body.String() != string(jpgData()) {
		t.Errorf("replaced cover response wrong: %v", rec.Header())
	}

	// Rejected uploads leave the current cover untouched.
	bad := []filePart{
		{field: "cover", filename: "c.gif", contentType: "image/gif", data: []byte("GIF89a")},
		{field: "cover", filename: "c.png", contentType: "image/png", data: []byte("<svg onload=alert(1)>")},
		{field: "cover", filename: "c.svg", contentType: "image/svg+xml", data: []byte("<svg/>")},
	}
	for _, f := range bad {
		wantError(t, e.upload("PUT", base, nil, f), http.StatusUnsupportedMediaType)
	}
	wantError(t, e.upload("PUT", base, map[string]string{"x": "y"}), http.StatusBadRequest)  // no file
	wantError(t, e.upload("PUT", base, nil, wavPart(wavData(64, 0))), http.StatusBadRequest) // audio not accepted here
	e.wantFiles("covers", demo.ID+".jpg")
	e.wantFiles("tmp")

	// Delete.
	wantStatus(t, e.do("DELETE", base, nil, nil), http.StatusNoContent)
	e.wantFiles("covers")
	wantError(t, e.get(base), http.StatusNotFound)
	if got := e.demo(demo.ID); got.CoverURL != nil {
		t.Errorf("cover_url after delete = %v", *got.CoverURL)
	}
	wantStatus(t, e.do("DELETE", base, nil, nil), http.StatusNoContent) // idempotent

	wantError(t, e.upload("PUT", "/api/demos/missing/cover", nil, pngPart()), http.StatusNotFound)
	wantError(t, e.do("DELETE", "/api/demos/missing/cover", nil, nil), http.StatusNotFound)
}

// A database failure after the files were moved into place must not leave
// them behind.
func TestDatabaseFailureCleansUpFiles(t *testing.T) {
	e := newAuthedEnv(t)
	demo := e.createDemo("Existing", nil)
	existing := demo.ID + "/" + demo.Versions[0].ID + ".wav"

	exec := func(stmt string) {
		t.Helper()
		if _, err := e.srv.DB.SQL().Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TRIGGER fail_versions BEFORE INSERT ON versions
	      BEGIN SELECT RAISE(ABORT, 'simulated failure'); END`)

	// New demo with audio and cover.
	rec := e.upload("POST", "/api/demos", map[string]string{"title": "Doomed", "tags": "doomed"},
		wavPart(wavData(64, 1)), pngPart())
	if msg := wantError(t, rec, http.StatusInternalServerError); strings.Contains(msg, "simulated") {
		t.Errorf("internal error detail leaked to the client: %q", msg)
	}
	// New version on an existing demo.
	rec = e.upload("POST", "/api/demos/"+demo.ID+"/versions", nil, wavPart(wavData(64, 2)))
	wantError(t, rec, http.StatusInternalServerError)

	e.wantFiles("audio", existing)
	e.wantFiles("covers")
	e.wantFiles("tmp")

	// The transaction rolled back completely: no demo row, no tag.
	if titles := e.listTitles(""); !equalStrings(titles, []string{"Existing"}) {
		t.Errorf("demos = %v", titles)
	}
	if body := strings.TrimSpace(e.get("/api/tags").Body.String()); body != "[]" {
		t.Errorf("tags = %s", body)
	}
	if got := e.demo(demo.ID); got.VersionCount != 1 || !got.AudioUpdatedAt.Equal(demo.AudioUpdatedAt) {
		t.Errorf("existing demo changed: %+v", got)
	}

	// A failing cover update removes the new file and keeps the row unchanged.
	exec(`DROP TRIGGER fail_versions`)
	exec(`CREATE TRIGGER fail_cover BEFORE UPDATE OF cover_filename ON demos
	      BEGIN SELECT RAISE(ABORT, 'simulated failure'); END`)
	wantError(t, e.upload("PUT", "/api/demos/"+demo.ID+"/cover", nil, pngPart()), http.StatusInternalServerError)
	e.wantFiles("covers")
	e.wantFiles("tmp")
	if got := e.demo(demo.ID); got.CoverURL != nil {
		t.Error("cover_url set despite the failed update")
	}
}
