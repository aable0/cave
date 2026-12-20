package frontend

import (
	"bytes"
	"errors"
	"io/fs"
	"testing"
)

// The embed must compile and open with or without a frontend build. When a
// build is present, index.html has to be a real HTML document.
func TestDist(t *testing.T) {
	fsys := Dist()
	if _, err := fs.Stat(fsys, "."); err != nil {
		t.Fatalf("embedded dist is not readable: %v", err)
	}

	index, err := fs.ReadFile(fsys, "index.html")
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("frontend not built (run `make build-frontend`); only the placeholder is embedded")
	}
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(bytes.ToLower(index), []byte("<!doctype html>")) {
		t.Fatalf("index.html does not look like HTML: %.80s", index)
	}
}
