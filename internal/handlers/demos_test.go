package handlers

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCreateDemoWithV1(t *testing.T) {
	e := newAuthedEnv(t)
	audio := wavData(2048, 3)
	t0 := e.clock

	demo := e.createDemo("  Night Drive  ", map[string]string{
		"version_label": "first bounce",
		"bpm":           "124",
		"musical_key":   "F# minor",
		"lyrics":        "la la",
		"notes":         "needs a bridge",
		"tags":          "House, sketch,house",
		"duration_sec":  "187.25",
		"peaks_json":    "[0, 0.5, 1]",
	}, filePart{field: "audio", filename: "../../etc/Evil Name.WAV", contentType: "audio/x-wav", data: audio})

	if demo.Title != "Night Drive" || demo.BPM == nil || *demo.BPM != 124 ||
		demo.MusicalKey == nil || *demo.MusicalKey != "F# minor" ||
		demo.Lyrics != "la la" || demo.Notes != "needs a bridge" || demo.CoverURL != nil {
		t.Errorf("demo fields wrong: %+v", demo)
	}
	if !equalStrings(demo.Tags, []string{"house", "sketch"}) {
		t.Errorf("tags = %v", demo.Tags)
	}
	for name, ts := range map[string]time.Time{
		"created_at": demo.CreatedAt, "updated_at": demo.UpdatedAt, "audio_updated_at": demo.AudioUpdatedAt,
	} {
		if !ts.Equal(t0) {
			t.Errorf("%s = %v, want %v", name, ts, t0)
		}
	}
	if demo.VersionCount != 1 || len(demo.Versions) != 1 || demo.LatestVersion == nil {
		t.Fatalf("expected exactly v1: %+v", demo)
	}
	v := demo.Versions[0]
	if v.VersionNumber != 1 || v.Label != "first bounce" || v.MimeType != "audio/wav" ||
		v.SizeBytes != int64(len(audio)) || v.DurationSec == nil || *v.DurationSec != 187.25 ||
		string(v.Peaks) != "[0,0.5,1]" || v.NoteCount != 0 || v.DemoID != demo.ID {
		t.Errorf("v1 wrong: %+v peaks=%s", v, v.Peaks)
	}
	// The client's filename is kept only as metadata, without its path.
	if v.OriginalName != "Evil Name.WAV" {
		t.Errorf("original_name = %q", v.OriginalName)
	}

	// On disk: audio/{demo_id}/{version_id}.wav and nothing else.
	e.wantFiles("audio", demo.ID+"/"+v.ID+".wav")
	e.wantFiles("tmp")
	e.wantFiles("covers")
	stored, err := os.ReadFile(filepath.Join(e.dataDir, "audio", demo.ID, v.ID+".wav"))
	if err != nil || !bytes.Equal(stored, audio) {
		t.Errorf("stored audio differs from upload (err=%v)", err)
	}

	// GET returns the same thing.
	if got := e.demo(demo.ID); got.Title != demo.Title || len(got.Versions) != 1 {
		t.Errorf("GET detail = %+v", got)
	}
	wantError(t, e.get("/api/demos/nope"), http.StatusNotFound)
}

func TestCreateDemoWithCoverAndJSONTags(t *testing.T) {
	e := newAuthedEnv(t)
	demo := e.createDemo("With cover", map[string]string{"tags": `["Deep House", "wip"]`},
		filePart{field: "audio", filename: "a.mp3", contentType: "application/octet-stream", data: mp3Data(100, 0)},
		filePart{field: "cover", filename: "art.JPEG", contentType: "image/jpeg", data: jpgData()},
	)
	if !equalStrings(demo.Tags, []string{"deep house", "wip"}) {
		t.Errorf("tags = %v", demo.Tags)
	}
	if demo.CoverURL == nil || !strings.HasPrefix(*demo.CoverURL, "/api/demos/"+demo.ID+"/cover?v=") {
		t.Errorf("cover_url = %v", demo.CoverURL)
	}
	if demo.Versions[0].MimeType != "audio/mpeg" {
		t.Errorf("mime = %s", demo.Versions[0].MimeType)
	}
	e.wantFiles("audio", demo.ID+"/"+demo.Versions[0].ID+".mp3")
	e.wantFiles("covers", demo.ID+".jpg")
}

func TestCreateDemoValidation(t *testing.T) {
	e := newAuthedEnv(t)
	audio := wavPart(wavData(64, 0))
	cases := []struct {
		name   string
		fields map[string]string
		files  []filePart
		status int
	}{
		{"missing title", map[string]string{}, []filePart{audio}, 400},
		{"blank title", map[string]string{"title": "   "}, []filePart{audio}, 400},
		{"missing audio", map[string]string{"title": "x"}, nil, 400},
		{"empty audio", map[string]string{"title": "x"}, []filePart{wavPart(nil)}, 400},
		{"bad bpm", map[string]string{"title": "x", "bpm": "fast"}, []filePart{audio}, 400},
		{"bpm out of range", map[string]string{"title": "x", "bpm": "0"}, []filePart{audio}, 400},
		{"bad duration", map[string]string{"title": "x", "duration_sec": "-1"}, []filePart{audio}, 400},
		{"bad peaks", map[string]string{"title": "x", "peaks_json": "{}"}, []filePart{audio}, 400},
		{"peaks out of range", map[string]string{"title": "x", "peaks_json": "[0.2, 1.5]"}, []filePart{audio}, 400},
		{"bad tags json", map[string]string{"title": "x", "tags": "[1,2]"}, []filePart{audio}, 400},
		{"two audio files", map[string]string{"title": "x"}, []filePart{audio, audio}, 400},
		{"unexpected file field", map[string]string{"title": "x"},
			[]filePart{audio, {field: "stems", filename: "s.zip", data: []byte("PK")}}, 400},
		{"bad cover type", map[string]string{"title": "x"},
			[]filePart{audio, {field: "cover", filename: "c.gif", contentType: "image/gif", data: []byte("GIF89a")}}, 415},
	}
	for _, c := range cases {
		rec := e.upload("POST", "/api/demos", c.fields, c.files...)
		if rec.Code != c.status {
			t.Errorf("%s: status = %d, want %d (%s)", c.name, rec.Code, c.status, rec.Body)
			continue
		}
		wantError(t, rec, c.status)
	}

	// Not multipart at all.
	wantError(t, e.rawJSON("POST", "/api/demos", `{"title":"x"}`), http.StatusBadRequest)

	// Nothing was created or left on disk.
	if titles := e.listTitles(""); len(titles) != 0 {
		t.Errorf("demos created by rejected requests: %v", titles)
	}
	e.wantFiles("audio")
	e.wantFiles("covers")
	e.wantFiles("tmp")
}

func TestListDemosEmptyIsArray(t *testing.T) {
	e := newAuthedEnv(t)
	for _, path := range []string{"/api/demos", "/api/tags"} {
		rec := e.get(path)
		wantStatus(t, rec, http.StatusOK)
		if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
			t.Errorf("GET %s = %s, want []", path, body)
		}
	}
}

func TestListFilterSortSearch(t *testing.T) {
	e := newAuthedEnv(t)

	a := e.createDemo("Alpha", map[string]string{"tags": "house,sketch"})
	e.advance(time.Hour)
	e.createDemo("Bravo", map[string]string{"tags": "house"})
	e.advance(time.Hour)
	e.createDemo("Charlie", map[string]string{"tags": "techno", "notes": "Dark PAD idea, 100% wet"})
	e.advance(time.Hour)
	// A new bounce of the oldest demo moves it to the top of the default sort.
	e.addVersion(a.ID, nil, wavPart(wavData(64, 9)))

	cases := []struct {
		query string
		want  []string
	}{
		{"", []string{"Alpha", "Charlie", "Bravo"}}, // audio_updated_at desc
		{"?sort=audio_updated_at&order=desc", []string{"Alpha", "Charlie", "Bravo"}},
		{"?sort=audio_updated_at&order=asc", []string{"Bravo", "Charlie", "Alpha"}},
		{"?sort=created_at", []string{"Charlie", "Bravo", "Alpha"}},
		{"?sort=created_at&order=asc", []string{"Alpha", "Bravo", "Charlie"}},

		{"?tag=house", []string{"Alpha", "Bravo"}},
		{"?tag=house,sketch", []string{"Alpha"}}, // AND, not OR
		{"?tag=sketch&tag=house", []string{"Alpha"}},
		{"?tag=HOUSE,%20Sketch", []string{"Alpha"}}, // case-insensitive, trimmed
		{"?tag=house,house", []string{"Alpha", "Bravo"}},
		{"?tag=house,techno", []string{}},
		{"?tag=unknown", []string{}},
		{"?tag=house&sort=created_at&order=asc", []string{"Alpha", "Bravo"}},

		{"?q=dark%20pad", []string{"Charlie"}}, // matches general notes
		{"?q=BRAV", []string{"Bravo"}},         // matches title, case-insensitive
		{"?q=100%25", []string{"Charlie"}},     // % is literal
		{"?q=a&tag=house", []string{"Alpha", "Bravo"}},
		{"?q=zzz", []string{}},
	}
	for _, c := range cases {
		if got := e.listTitles(c.query); !equalStrings(got, c.want) {
			t.Errorf("GET /api/demos%s = %v, want %v", c.query, got, c.want)
		}
	}

	wantError(t, e.get("/api/demos?sort=title"), http.StatusBadRequest)
	wantError(t, e.get("/api/demos?sort=id%3BDROP%20TABLE%20demos"), http.StatusBadRequest)
	wantError(t, e.get("/api/demos?order=sideways"), http.StatusBadRequest)

	// List items carry the latest version summary and count.
	rec := e.get("/api/demos")
	first := decode[[]demoSummaryJSON](t, rec)[0]
	if first.Title != "Alpha" || first.VersionCount != 2 ||
		first.LatestVersion == nil || first.LatestVersion.VersionNumber != 2 ||
		!equalStrings(first.Tags, []string{"house", "sketch"}) {
		t.Errorf("list item = %+v", first)
	}
	if strings.Contains(rec.Body.String(), "peaks") || strings.Contains(rec.Body.String(), "lyrics") {
		t.Error("list response should not include peaks or lyrics")
	}

	// Tag counts.
	type tag struct {
		Name      string `json:"name"`
		DemoCount int    `json:"demo_count"`
	}
	tags := decode[[]tag](t, e.get("/api/tags"))
	want := []tag{{"house", 2}, {"sketch", 1}, {"techno", 1}}
	if len(tags) != len(want) {
		t.Fatalf("tags = %+v", tags)
	}
	for i := range want {
		if tags[i] != want[i] {
			t.Errorf("tags[%d] = %+v, want %+v", i, tags[i], want[i])
		}
	}
}

func TestPatchDemo(t *testing.T) {
	e := newAuthedEnv(t)
	demo := e.createDemo("Original", map[string]string{"bpm": "120", "musical_key": "A minor", "tags": "house,sketch"})
	t1 := e.advance(time.Hour)

	rec := e.rawJSON("PATCH", "/api/demos/"+demo.ID,
		`{"title":"Renamed","lyrics":"verse one","notes":"general","tags":["Techno","sketch"]}`)
	wantStatus(t, rec, http.StatusOK)
	got := decode[demoDetailJSON](t, rec)
	if got.Title != "Renamed" || got.Lyrics != "verse one" || got.Notes != "general" ||
		!equalStrings(got.Tags, []string{"sketch", "techno"}) {
		t.Errorf("after patch: %+v", got)
	}
	// Untouched fields stay; metadata edits move updated_at but not audio_updated_at.
	if got.BPM == nil || *got.BPM != 120 || got.MusicalKey == nil || *got.MusicalKey != "A minor" {
		t.Errorf("absent fields were changed: %+v", got)
	}
	if !got.UpdatedAt.Equal(t1) || !got.AudioUpdatedAt.Equal(demo.AudioUpdatedAt) || !got.CreatedAt.Equal(demo.CreatedAt) {
		t.Errorf("timestamps: updated=%v audio=%v created=%v", got.UpdatedAt, got.AudioUpdatedAt, got.CreatedAt)
	}

	// null clears nullable fields; a tag nobody uses any more disappears.
	rec = e.rawJSON("PATCH", "/api/demos/"+demo.ID, `{"bpm":null,"musical_key":null,"tags":[]}`)
	wantStatus(t, rec, http.StatusOK)
	got = decode[demoDetailJSON](t, rec)
	if got.BPM != nil || got.MusicalKey != nil || len(got.Tags) != 0 || got.Title != "Renamed" {
		t.Errorf("after clearing: %+v", got)
	}
	if !strings.Contains(rec.Body.String(), `"tags":[]`) || !strings.Contains(rec.Body.String(), `"bpm":null`) {
		t.Errorf("empty values not serialised as []/null: %s", rec.Body)
	}
	if body := strings.TrimSpace(e.get("/api/tags").Body.String()); body != "[]" {
		t.Errorf("unused tags still listed: %s", body)
	}

	rec = e.rawJSON("PATCH", "/api/demos/"+demo.ID, `{"bpm":98}`)
	wantStatus(t, rec, http.StatusOK)
	if got := decode[demoDetailJSON](t, rec); got.BPM == nil || *got.BPM != 98 {
		t.Errorf("bpm = %v", got.BPM)
	}

	bad := []string{
		`{}`, `{"title":""}`, `{"title":null}`, `{"bpm":"fast"}`, `{"bpm":12.5}`, `{"bpm":5000}`,
		`{"tags":"house"}`, `{"tags":null}`, `{"lyrics":5}`, `{"colour":"red"}`, `[1]`, `not json`,
	}
	for _, body := range bad {
		rec := e.rawJSON("PATCH", "/api/demos/"+demo.ID, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("PATCH %s: status %d, want 400", body, rec.Code)
		}
	}
	wantError(t, e.rawJSON("PATCH", "/api/demos/missing", `{"title":"x"}`), http.StatusNotFound)
}
