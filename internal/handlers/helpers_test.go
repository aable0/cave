package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"cave/internal/auth"
	"cave/internal/config"
	"cave/internal/db"
	"cave/internal/storage"
)

const testPassword = "correct horse"

// env is a full server on a temp DATA_DIR with a real SQLite file and a
// controllable clock.
type env struct {
	t       *testing.T
	srv     *Server
	h       http.Handler
	dataDir string
	clock   time.Time
	cookie  *http.Cookie
}

func newEnv(t *testing.T) *env { return newEnvWithLimit(t, 100) }

func newEnvWithLimit(t *testing.T, maxUploadMB int64) *env {
	t.Helper()
	e := &env{t: t, dataDir: t.TempDir(), clock: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)}
	now := func() time.Time { return e.clock }

	store, err := storage.New(e.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	database, err := db.Open(context.Background(), filepath.Join(e.dataDir, "demovault.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	cfg := config.Config{
		Port: 8080, DataDir: e.dataDir, AppPassword: testPassword,
		SessionSecret: strings.Repeat("s", 32), MaxUploadMB: maxUploadMB, CookieSecure: true,
	}
	e.srv = &Server{
		Cfg: cfg, DB: database, Store: store,
		Auth: auth.New(cfg.AppPassword, cfg.SessionSecret, cfg.CookieSecure, now),
		Now:  now,
		Log:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	e.h = e.srv.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "frontend")
	}))
	return e
}

// newAuthedEnv returns an env that has already logged in.
func newAuthedEnv(t *testing.T) *env {
	e := newEnv(t)
	e.login()
	return e
}

func (e *env) advance(d time.Duration) time.Time {
	e.clock = e.clock.Add(d)
	return e.clock
}

func (e *env) login() {
	e.t.Helper()
	rec := e.json("POST", "/api/auth/login", map[string]string{"password": testPassword})
	if rec.Code != http.StatusOK {
		e.t.Fatalf("login failed: %d %s", rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.CookieName {
			e.cookie = c
		}
	}
	if e.cookie == nil {
		e.t.Fatal("login did not set the session cookie")
	}
}

// do sends a request through the real router, with the session cookie if logged in.
func (e *env) do(method, path string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, path, body)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if e.cookie != nil {
		req.AddCookie(&http.Cookie{Name: e.cookie.Name, Value: e.cookie.Value})
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *env) get(path string) *httptest.ResponseRecorder { return e.do("GET", path, nil, nil) }

func (e *env) json(method, path string, payload any) *httptest.ResponseRecorder {
	e.t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.do(method, path, bytes.NewReader(raw), map[string]string{"Content-Type": "application/json"})
}

func (e *env) rawJSON(method, path, body string) *httptest.ResponseRecorder {
	return e.do(method, path, strings.NewReader(body), map[string]string{"Content-Type": "application/json"})
}

// filePart is one file in a multipart upload.
type filePart struct {
	field, filename, contentType string
	data                         []byte
}

func multipartBody(t *testing.T, fields map[string]string, files []filePart) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	// Files first, so tests prove text fields may follow the audio.
	for _, f := range files {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="`+f.field+`"; filename="`+f.filename+`"`)
		if f.contentType != "" {
			h.Set("Content-Type", f.contentType)
		}
		pw, err := mw.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		pw.Write(f.data)
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := mw.WriteField(k, fields[k]); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, mw.FormDataContentType()
}

func (e *env) upload(method, path string, fields map[string]string, files ...filePart) *httptest.ResponseRecorder {
	e.t.Helper()
	body, contentType := multipartBody(e.t, fields, files)
	return e.do(method, path, body, map[string]string{"Content-Type": contentType})
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %T from %q: %v", v, rec.Body.String(), err)
	}
	return v
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, want, rec.Body)
	}
}

// wantError checks the status and the {"error": "..."} shape.
func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int) string {
	t.Helper()
	wantStatus(t, rec, status)
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("error Content-Type = %q", ct)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body is not JSON: %q", rec.Body.String())
	}
	msg, ok := body["error"].(string)
	if !ok || msg == "" || len(body) != 1 {
		t.Fatalf(`error body is not {"error": "..."}: %s`, rec.Body)
	}
	return msg
}

// ---- sample media ----

func filler(n int, seed byte) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(i)*7 + seed
	}
	return out
}

// wavData returns n bytes that start with a RIFF/WAVE header.
func wavData(n int, seed byte) []byte {
	return append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), filler(n-16, seed)...)
}

// mp3Data returns n bytes that start with an ID3v2 tag.
func mp3Data(n int, seed byte) []byte {
	return append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), filler(n-10, seed)...)
}

func pngData() []byte {
	return append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), filler(64, 1)...)
}

func jpgData() []byte {
	return append([]byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00"), filler(64, 2)...)
}

func wavPart(data []byte) filePart {
	return filePart{field: "audio", filename: "bounce.wav", contentType: "audio/wav", data: data}
}

// ---- common actions ----

func (e *env) createDemo(title string, fields map[string]string, files ...filePart) demoDetailJSON {
	e.t.Helper()
	all := map[string]string{"title": title}
	for k, v := range fields {
		all[k] = v
	}
	if len(files) == 0 {
		files = []filePart{wavPart(wavData(64, 0))}
	}
	rec := e.upload("POST", "/api/demos", all, files...)
	wantStatus(e.t, rec, http.StatusCreated)
	return decode[demoDetailJSON](e.t, rec)
}

func (e *env) addVersion(demoID string, fields map[string]string, file filePart) versionJSON {
	e.t.Helper()
	rec := e.upload("POST", "/api/demos/"+demoID+"/versions", fields, file)
	wantStatus(e.t, rec, http.StatusCreated)
	return decode[versionJSON](e.t, rec)
}

func (e *env) demo(id string) demoDetailJSON {
	e.t.Helper()
	rec := e.get("/api/demos/" + id)
	wantStatus(e.t, rec, http.StatusOK)
	return decode[demoDetailJSON](e.t, rec)
}

func (e *env) listTitles(query string) []string {
	e.t.Helper()
	rec := e.get("/api/demos" + query)
	wantStatus(e.t, rec, http.StatusOK)
	titles := []string{}
	for _, d := range decode[[]demoSummaryJSON](e.t, rec) {
		titles = append(titles, d.Title)
	}
	return titles
}

// ---- disk assertions ----

// filesUnder lists regular files below DATA_DIR/<sub>, relative to it.
func (e *env) filesUnder(sub string) []string {
	e.t.Helper()
	root := filepath.Join(e.dataDir, sub)
	files := []string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(root, path)
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}
	sort.Strings(files)
	return files
}

func (e *env) wantFiles(sub string, want ...string) {
	e.t.Helper()
	got := e.filesUnder(sub)
	sort.Strings(want)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		e.t.Fatalf("files under %s/ = %v, want %v", sub, got, want)
	}
}

func equalStrings(a, b []string) bool {
	return strings.Join(a, "\x00") == strings.Join(b, "\x00") && len(a) == len(b)
}
