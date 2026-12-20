package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	s, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	return s, root
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func tmpCount(t *testing.T, root string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "tmp"))
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestSaveCommitRemoveAudio(t *testing.T) {
	s, root := newStore(t)
	content := []byte("RIFF\x00\x00\x00\x00WAVEdata-goes-here")

	tmp, err := s.SaveTemp(bytes.NewReader(content), 1024)
	if err != nil {
		t.Fatal(err)
	}
	if tmp.Size != int64(len(content)) || !bytes.Equal(tmp.Head, content) {
		t.Errorf("temp file size=%d head=%q", tmp.Size, tmp.Head)
	}
	if filepath.Dir(tmp.Path) != filepath.Join(root, "tmp") {
		t.Errorf("temp file outside DATA_DIR/tmp: %s", tmp.Path)
	}

	if err := s.CommitAudio(tmp, "demo-1", "ver-1.wav"); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "audio", "demo-1", "ver-1.wav")
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("committed file: %v %q", err, got)
	}
	if tmpCount(t, root) != 0 {
		t.Error("temp file left behind after commit")
	}
	s.RemoveTemp(tmp) // no-op after commit
	if !exists(dest) {
		t.Fatal("RemoveTemp deleted the committed file")
	}

	if err := s.RemoveAudio("demo-1", "ver-1.wav"); err != nil {
		t.Fatal(err)
	}
	if exists(dest) {
		t.Error("audio file still present")
	}
	if err := s.RemoveAudio("demo-1", "ver-1.wav"); err != nil {
		t.Errorf("removing a missing file should not fail: %v", err)
	}
	if err := s.RemoveDemoDir("demo-1"); err != nil || exists(filepath.Join(root, "audio", "demo-1")) {
		t.Errorf("RemoveDemoDir: %v", err)
	}
}

func TestSaveTempEnforcesLimit(t *testing.T) {
	s, root := newStore(t)
	if _, err := s.SaveTemp(strings.NewReader("123456"), 5); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
	if tmpCount(t, root) != 0 {
		t.Error("oversized upload left a temp file")
	}
	if _, err := s.SaveTemp(strings.NewReader("12345"), 5); err != nil {
		t.Errorf("upload exactly at the limit rejected: %v", err)
	}
}

func TestUnsafeNamesRejected(t *testing.T) {
	s, root := newStore(t)
	outside := filepath.Join(root, "outside.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", ".", "..", "../outside.txt", "a/b", `a\b`, ".hidden", "x y", "nul\x00"} {
		if _, err := s.AudioPath(bad, "v.mp3"); err == nil {
			t.Errorf("demo id %q accepted", bad)
		}
		if _, err := s.AudioPath("demo", bad); err == nil {
			t.Errorf("audio filename %q accepted", bad)
		}
		if _, err := s.CoverPath(bad); err == nil {
			t.Errorf("cover filename %q accepted", bad)
		}
		if err := s.RemoveDemoDir(bad); err == nil {
			t.Errorf("RemoveDemoDir(%q) accepted", bad)
		}
	}
	if !exists(outside) {
		t.Error("file outside the store was removed")
	}
}

func TestNewClearsStaleTempFiles(t *testing.T) {
	_, root := newStore(t)
	stale := filepath.Join(root, "tmp", "upload-stale")
	if err := os.WriteFile(stale, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(root); err != nil {
		t.Fatal(err)
	}
	if exists(stale) {
		t.Error("stale temp file survived a restart")
	}
}

func TestCoverCommitReplaces(t *testing.T) {
	s, root := newStore(t)
	for _, body := range []string{"first", "second"} {
		tmp, err := s.SaveTemp(strings.NewReader(body), 100)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.CommitCover(tmp, "demo-1.png"); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := os.ReadFile(filepath.Join(root, "covers", "demo-1.png"))
	if string(got) != "second" {
		t.Errorf("cover content = %q", got)
	}
	if err := s.RemoveCover("demo-1.png"); err != nil || exists(filepath.Join(root, "covers", "demo-1.png")) {
		t.Errorf("RemoveCover: %v", err)
	}
}

func TestDetectAudio(t *testing.T) {
	id3 := []byte("ID3\x04\x00\x00\x00\x00\x00\x00")
	frame := []byte{0xFF, 0xFB, 0x90, 0x00}
	wav := []byte("RIFF\x24\x00\x00\x00WAVEfmt ")
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

	ok := []struct {
		name, ct string
		head     []byte
		ext, mt  string
	}{
		{"a.mp3", "audio/mpeg", id3, ".mp3", "audio/mpeg"},
		{"a.MP3", "application/octet-stream", frame, ".mp3", "audio/mpeg"},
		{"a.mp3", "", frame, ".mp3", "audio/mpeg"},
		{"bounce.final.wav", "audio/x-wav", wav, ".wav", "audio/wav"},
		{"a.wav", "audio/wav; charset=binary", wav, ".wav", "audio/wav"},
	}
	for _, c := range ok {
		ft, err := DetectAudio(c.name, c.ct, c.head)
		if err != nil || ft.Ext != c.ext || ft.MIME != c.mt {
			t.Errorf("DetectAudio(%q, %q) = %+v, %v", c.name, c.ct, ft, err)
		}
	}

	bad := []struct {
		name, ct string
		head     []byte
	}{
		{"a.flac", "audio/flac", []byte("fLaC")},    // extension not allowed
		{"a.mp3.exe", "audio/mpeg", id3},            // only the last extension counts
		{"noext", "audio/mpeg", id3},                // no extension
		{"a.mp3", "audio/mpeg", png},                // right extension, wrong bytes
		{"a.wav", "audio/wav", id3},                 // bytes of the other audio type
		{"a.mp3", "text/html", id3},                 // declared type contradicts
		{"a.wav", "audio/mpeg", wav},                // declared type is for the other extension
		{"a.mp3", "audio/mpeg", nil},                // empty
		{"a.mp3", "audio/mpeg", []byte{0xFF, 0xF9}}, // frame sync with reserved layer
	}
	for _, c := range bad {
		if _, err := DetectAudio(c.name, c.ct, c.head); !errors.Is(err, ErrUnsupportedType) {
			t.Errorf("DetectAudio(%q, %q) err = %v, want ErrUnsupportedType", c.name, c.ct, err)
		}
	}
}

func TestDetectCover(t *testing.T) {
	jpg := []byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00")
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	webp := []byte("RIFF\x1a\x00\x00\x00WEBPVP8 ")

	ok := []struct {
		name, ct string
		head     []byte
		ext, mt  string
	}{
		{"c.jpg", "image/jpeg", jpg, ".jpg", "image/jpeg"},
		{"c.JPEG", "image/jpeg", jpg, ".jpg", "image/jpeg"}, // normalised to .jpg
		{"c.png", "image/png", png, ".png", "image/png"},
		{"c.webp", "", webp, ".webp", "image/webp"},
	}
	for _, c := range ok {
		ft, err := DetectCover(c.name, c.ct, c.head)
		if err != nil || ft.Ext != c.ext || ft.MIME != c.mt {
			t.Errorf("DetectCover(%q) = %+v, %v", c.name, ft, err)
		}
	}
	bad := []struct {
		name, ct string
		head     []byte
	}{
		{"c.gif", "image/gif", []byte("GIF89a")},
		{"c.svg", "image/svg+xml", []byte("<svg>")},
		{"c.png", "image/png", jpg},
		{"c.jpg", "image/png", jpg},
		{"c.png", "image/png", []byte("<html>")},
	}
	for _, c := range bad {
		if _, err := DetectCover(c.name, c.ct, c.head); !errors.Is(err, ErrUnsupportedType) {
			t.Errorf("DetectCover(%q, %q) err = %v, want ErrUnsupportedType", c.name, c.ct, err)
		}
	}
	if CoverMIME("x.jpg") != "image/jpeg" || CoverMIME("x.webp") != "image/webp" {
		t.Error("CoverMIME mapping wrong")
	}
}
