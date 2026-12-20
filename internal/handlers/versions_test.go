package handlers

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestUploadV2UpdatesAudioUpdatedAt(t *testing.T) {
	e := newAuthedEnv(t)
	t0 := e.clock
	demo := e.createDemo("Versions", nil, wavPart(wavData(100, 1)))
	v1 := demo.Versions[0]

	t1 := e.advance(48 * time.Hour)
	v2Audio := mp3Data(300, 2)
	v2 := e.addVersion(demo.ID, map[string]string{
		"label": "louder snare, cut intro", "duration_sec": "12.5", "peaks_json": "[0.1,0.9]",
	}, filePart{field: "audio", filename: "v2 final.mp3", contentType: "audio/mpeg", data: v2Audio})

	if v2.VersionNumber != 2 || v2.Label != "louder snare, cut intro" || v2.MimeType != "audio/mpeg" ||
		v2.SizeBytes != int64(len(v2Audio)) || v2.DemoID != demo.ID || !v2.CreatedAt.Equal(t1) ||
		string(v2.Peaks) != "[0.1,0.9]" || v2.OriginalName != "v2 final.mp3" {
		t.Errorf("v2 = %+v", v2)
	}

	got := e.demo(demo.ID)
	if !got.AudioUpdatedAt.Equal(t1) {
		t.Errorf("audio_updated_at = %v, want %v", got.AudioUpdatedAt, t1)
	}
	if !got.UpdatedAt.Equal(t1) {
		t.Errorf("updated_at = %v, want %v", got.UpdatedAt, t1)
	}
	if !got.CreatedAt.Equal(t0) {
		t.Errorf("created_at changed: %v", got.CreatedAt)
	}
	// Both versions remain, newest first.
	if got.VersionCount != 2 || len(got.Versions) != 2 ||
		got.Versions[0].ID != v2.ID || got.Versions[1].ID != v1.ID ||
		got.LatestVersion == nil || got.LatestVersion.ID != v2.ID {
		t.Errorf("versions = %+v", got.Versions)
	}
	e.wantFiles("audio", demo.ID+"/"+v1.ID+".wav", demo.ID+"/"+v2.ID+".mp3")

	// v3 continues the numbering.
	e.advance(time.Minute)
	if v3 := e.addVersion(demo.ID, nil, wavPart(wavData(50, 3))); v3.VersionNumber != 3 || v3.Label != "" || v3.Peaks != nil && string(v3.Peaks) != "null" {
		t.Errorf("v3 = %+v", v3)
	}

	// Unknown demo, missing audio.
	wantError(t, e.upload("POST", "/api/demos/missing/versions", nil, wavPart(wavData(50, 0))), http.StatusNotFound)
	wantError(t, e.upload("POST", "/api/demos/"+demo.ID+"/versions", map[string]string{"label": "x"}), http.StatusBadRequest)
	if n := len(e.filesUnder("audio")); n != 3 {
		t.Errorf("rejected uploads changed the audio dir: %d files", n)
	}
	e.wantFiles("tmp")
}

func TestPatchVersionLabel(t *testing.T) {
	e := newAuthedEnv(t)
	demo := e.createDemo("Labels", nil)
	v1 := demo.Versions[0]
	t1 := e.advance(time.Hour)

	rec := e.rawJSON("PATCH", "/api/versions/"+v1.ID, `{"label":"  rough mix  "}`)
	wantStatus(t, rec, http.StatusOK)
	if got := decode[versionJSON](t, rec); got.Label != "rough mix" || got.ID != v1.ID {
		t.Errorf("patched version = %+v", got)
	}
	got := e.demo(demo.ID)
	if got.Versions[0].Label != "rough mix" {
		t.Errorf("label not persisted: %+v", got.Versions[0])
	}
	// A label edit is metadata: updated_at moves, audio_updated_at does not.
	if !got.UpdatedAt.Equal(t1) || !got.AudioUpdatedAt.Equal(demo.AudioUpdatedAt) {
		t.Errorf("updated_at=%v audio_updated_at=%v", got.UpdatedAt, got.AudioUpdatedAt)
	}

	wantError(t, e.rawJSON("PATCH", "/api/versions/"+v1.ID, `{}`), http.StatusBadRequest)
	wantError(t, e.rawJSON("PATCH", "/api/versions/"+v1.ID, `{"label":"x","version_number":9}`), http.StatusBadRequest)
	wantError(t, e.rawJSON("PATCH", "/api/versions/missing", `{"label":"x"}`), http.StatusNotFound)
}

func TestStreamRangeRequests(t *testing.T) {
	e := newAuthedEnv(t)
	audio := wavData(1000, 5)
	demo := e.createDemo("Stream", nil, wavPart(audio))
	url := "/api/versions/" + demo.Versions[0].ID + "/stream"

	// Full response.
	rec := e.get(url)
	wantStatus(t, rec, http.StatusOK)
	if !bytes.Equal(rec.Body.Bytes(), audio) {
		t.Error("full stream body differs from the upload")
	}
	h := rec.Header()
	if h.Get("Accept-Ranges") != "bytes" || h.Get("Content-Type") != "audio/wav" ||
		h.Get("Content-Length") != "1000" || h.Get("Last-Modified") == "" {
		t.Errorf("headers = %v", h)
	}
	if h.Get("Content-Disposition") != "" {
		t.Error("stream must not be an attachment")
	}

	ranges := []struct {
		header       string
		contentRange string
		want         []byte
	}{
		{"bytes=2-5", "bytes 2-5/1000", audio[2:6]},
		{"bytes=0-0", "bytes 0-0/1000", audio[0:1]},
		{"bytes=990-", "bytes 990-999/1000", audio[990:]},
		{"bytes=-10", "bytes 990-999/1000", audio[990:]},
		{"bytes=500-99999", "bytes 500-999/1000", audio[500:]}, // clamped, as iOS probes do
	}
	for _, c := range ranges {
		rec := e.do("GET", url, nil, map[string]string{"Range": c.header})
		if rec.Code != http.StatusPartialContent {
			t.Errorf("Range %s: status %d", c.header, rec.Code)
			continue
		}
		if got := rec.Header().Get("Content-Range"); got != c.contentRange {
			t.Errorf("Range %s: Content-Range = %q, want %q", c.header, got, c.contentRange)
		}
		if got := rec.Header().Get("Content-Length"); got != fmt.Sprint(len(c.want)) {
			t.Errorf("Range %s: Content-Length = %s", c.header, got)
		}
		if !bytes.Equal(rec.Body.Bytes(), c.want) {
			t.Errorf("Range %s: wrong bytes", c.header)
		}
		if rec.Header().Get("Content-Type") != "audio/wav" {
			t.Errorf("Range %s: Content-Type = %q", c.header, rec.Header().Get("Content-Type"))
		}
	}

	rec = e.do("GET", url, nil, map[string]string{"Range": "bytes=5000-6000"})
	wantStatus(t, rec, http.StatusRequestedRangeNotSatisfiable)

	// HEAD works for players that probe first.
	rec = e.do("HEAD", url, nil, nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Length") != "1000" || rec.Body.Len() != 0 {
		t.Errorf("HEAD: %d len=%s body=%d", rec.Code, rec.Header().Get("Content-Length"), rec.Body.Len())
	}

	// Conditional request is answered from the validator.
	rec = e.do("GET", url, nil, map[string]string{"If-Modified-Since": h.Get("Last-Modified")})
	wantStatus(t, rec, http.StatusNotModified)

	wantError(t, e.get("/api/versions/missing/stream"), http.StatusNotFound)

	// The audio element relies on the cookie; without it there is no audio.
	e.cookie = nil
	wantError(t, e.get(url), http.StatusUnauthorized)
}

func TestDownloadContentDisposition(t *testing.T) {
	e := newAuthedEnv(t)
	audio := wavData(200, 7)
	demo := e.createDemo(`My "Demo" / Mix #1`, nil, wavPart(audio))
	v2 := e.addVersion(demo.ID, nil, filePart{field: "audio", filename: "x.mp3", contentType: "audio/mpeg", data: mp3Data(80, 1)})

	rec := e.get("/api/versions/" + demo.Versions[0].ID + "/download")
	wantStatus(t, rec, http.StatusOK)
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="My_Demo_Mix_1_v1.wav"` {
		t.Errorf("v1 Content-Disposition = %q", got)
	}
	if rec.Header().Get("Content-Type") != "audio/wav" || !bytes.Equal(rec.Body.Bytes(), audio) {
		t.Error("download body or type wrong")
	}

	rec = e.get("/api/versions/" + v2.ID + "/download")
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="My_Demo_Mix_1_v2.mp3"` {
		t.Errorf("v2 Content-Disposition = %q", got)
	}

	// Downloads honour Range too (resumable).
	rec = e.do("GET", "/api/versions/"+demo.Versions[0].ID+"/download", nil, map[string]string{"Range": "bytes=10-19"})
	if rec.Code != http.StatusPartialContent || !bytes.Equal(rec.Body.Bytes(), audio[10:20]) {
		t.Errorf("ranged download: %d", rec.Code)
	}
	wantError(t, e.get("/api/versions/missing/download"), http.StatusNotFound)
}

func TestContentDispositionSanitising(t *testing.T) {
	cases := []struct {
		title string
		num   int
		ext   string
		want  string
	}{
		{"Night Drive", 3, ".mp3", `attachment; filename="Night_Drive_v3.mp3"`},
		{"  spaced   out__title  ", 1, ".wav", `attachment; filename="spaced_out_title_v1.wav"`},
		{"../../etc/passwd", 1, ".wav", `attachment; filename="etcpasswd_v1.wav"`},
		{"a\"b\r\nX-Evil: 1", 1, ".wav", `attachment; filename="ab_X-Evil_1_v1.wav"`},
		{"!!! ???", 2, ".wav", `attachment; filename="demo_v2.wav"`},
		{"", 1, ".mp3", `attachment; filename="demo_v1.mp3"`},
		{"Gece Yürüyüşü", 1, ".wav",
			`attachment; filename="Gece_Yry_v1.wav"; filename*=UTF-8''Gece_Y%C3%BCr%C3%BCy%C3%BC%C5%9F%C3%BC_v1.wav`},
		{"夜", 4, ".mp3", `attachment; filename="demo_v4.mp3"; filename*=UTF-8''%E5%A4%9C_v4.mp3`},
	}
	for _, c := range cases {
		got := contentDisposition(c.title, c.num, c.ext)
		if got != c.want {
			t.Errorf("title %q:\n got  %s\n want %s", c.title, got, c.want)
		}
		if strings.ContainsAny(got, "\r\n") {
			t.Errorf("title %q: header contains a line break", c.title)
		}
	}
}

func TestUploadSizeRejection(t *testing.T) {
	e := newEnvWithLimit(t, 1) // MAX_UPLOAD_MB=1
	e.login()
	const mb = 1 << 20

	// Exactly at the limit is accepted.
	demo := e.createDemo("At limit", nil, wavPart(wavData(mb, 0)))

	// Just over the audio limit, though still within the body cap.
	rec := e.upload("POST", "/api/demos", map[string]string{"title": "big"}, wavPart(wavData(mb+1, 0)))
	if msg := wantError(t, rec, http.StatusRequestEntityTooLarge); !strings.Contains(msg, "1 MB") {
		t.Errorf("error = %q", msg)
	}

	// Far over: rejected from Content-Length before the body is read.
	rec = e.upload("POST", "/api/demos", map[string]string{"title": "huge"}, wavPart(wavData(14*mb, 0)))
	wantError(t, rec, http.StatusRequestEntityTooLarge)

	// Far over with no Content-Length (chunked): http.MaxBytesReader cuts it off.
	body, contentType := multipartBody(t, map[string]string{"title": "chunked"}, []filePart{wavPart(wavData(14*mb, 0))})
	rec = e.do("POST", "/api/demos", io.MultiReader(body), map[string]string{"Content-Type": contentType})
	wantError(t, rec, http.StatusRequestEntityTooLarge)

	// The same limits apply to new versions.
	rec = e.upload("POST", "/api/demos/"+demo.ID+"/versions", nil, wavPart(wavData(mb+1, 0)))
	wantError(t, rec, http.StatusRequestEntityTooLarge)
	body, contentType = multipartBody(t, nil, []filePart{wavPart(wavData(5*mb, 0))})
	rec = e.do("POST", "/api/demos/"+demo.ID+"/versions", io.MultiReader(body), map[string]string{"Content-Type": contentType})
	wantError(t, rec, http.StatusRequestEntityTooLarge)

	// Covers are capped at 10MB regardless of MAX_UPLOAD_MB.
	bigCover := append(pngData(), make([]byte, 10*mb)...)
	rec = e.upload("PUT", "/api/demos/"+demo.ID+"/cover", nil,
		filePart{field: "cover", filename: "c.png", contentType: "image/png", data: bigCover})
	wantError(t, rec, http.StatusRequestEntityTooLarge)

	// Only the accepted upload exists.
	if titles := e.listTitles(""); !equalStrings(titles, []string{"At limit"}) {
		t.Errorf("demos = %v", titles)
	}
	e.wantFiles("audio", demo.ID+"/"+demo.Versions[0].ID+".wav")
	e.wantFiles("covers")
	e.wantFiles("tmp")
}

func TestUploadTypeRejection(t *testing.T) {
	e := newAuthedEnv(t)
	demo := e.createDemo("Existing", nil)

	bad := []struct {
		name string
		file filePart
	}{
		{"extension not allowed", filePart{"audio", "song.flac", "audio/flac", []byte("fLaC\x00\x00\x00\x22")}},
		{"ogg", filePart{"audio", "song.ogg", "audio/ogg", []byte("OggS\x00\x02")}},
		{"no extension", filePart{"audio", "song", "audio/mpeg", mp3Data(64, 0)}},
		{"double extension", filePart{"audio", "song.mp3.exe", "audio/mpeg", mp3Data(64, 0)}},
		{"mp3 extension, png bytes", filePart{"audio", "song.mp3", "audio/mpeg", pngData()}},
		{"wav extension, text bytes", filePart{"audio", "song.wav", "audio/wav", []byte("<html><script>alert(1)</script>")}},
		{"wav extension, mp3 bytes", filePart{"audio", "song.wav", "audio/wav", mp3Data(64, 0)}},
		{"declared type contradicts", filePart{"audio", "song.mp3", "text/html", mp3Data(64, 0)}},
		{"declared type of other format", filePart{"audio", "song.wav", "audio/mpeg", wavData(64, 0)}},
	}
	for _, c := range bad {
		rec := e.upload("POST", "/api/demos", map[string]string{"title": c.name}, c.file)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("create %s: status %d, want 415 (%s)", c.name, rec.Code, rec.Body)
		} else {
			wantError(t, rec, http.StatusUnsupportedMediaType)
		}
		rec = e.upload("POST", "/api/demos/"+demo.ID+"/versions", nil, c.file)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("version %s: status %d, want 415 (%s)", c.name, rec.Code, rec.Body)
		}
	}

	if titles := e.listTitles(""); !equalStrings(titles, []string{"Existing"}) {
		t.Errorf("rejected uploads created demos: %v", titles)
	}
	if got := e.demo(demo.ID); got.VersionCount != 1 {
		t.Errorf("rejected uploads created versions: %d", got.VersionCount)
	}
	e.wantFiles("audio", demo.ID+"/"+demo.Versions[0].ID+".wav")
	e.wantFiles("tmp")
}
