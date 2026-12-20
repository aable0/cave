// Package storage persists uploaded media under DATA_DIR. File names on disk
// are always built from server-generated IDs, never from client input.
package storage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// ErrTooLarge is returned when an upload exceeds its size limit.
var ErrTooLarge = errors.New("file exceeds the size limit")

const (
	dirPerm  = 0o750
	filePerm = 0o640
	headSize = 512 // bytes kept for content sniffing
)

// safeName matches the only path components this package will touch:
// UUID-style IDs with an optional extension.
var safeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*(\.[a-z0-9]+)?$`)

// Store manages the audio/, covers/ and tmp/ directories under a root.
type Store struct {
	root string
}

// TempFile is an upload that has been written to disk but not yet committed.
type TempFile struct {
	Path string
	Size int64
	Head []byte // first bytes of the file, for type detection
}

// New prepares the directory layout under dataDir and clears leftovers from
// uploads that were interrupted by a previous shutdown.
func New(dataDir string) (*Store, error) {
	s := &Store{root: dataDir}
	for _, dir := range []string{s.audioDir(), s.coverDir(), s.tmpDir()} {
		if err := os.MkdirAll(dir, dirPerm); err != nil {
			return nil, fmt.Errorf("create %s: %w", dir, err)
		}
	}
	entries, err := os.ReadDir(s.tmpDir())
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		os.Remove(filepath.Join(s.tmpDir(), e.Name()))
	}
	return s, nil
}

func (s *Store) audioDir() string { return filepath.Join(s.root, "audio") }
func (s *Store) coverDir() string { return filepath.Join(s.root, "covers") }
func (s *Store) tmpDir() string   { return filepath.Join(s.root, "tmp") }

func checkName(name string) error {
	if !safeName.MatchString(name) {
		return fmt.Errorf("unsafe storage name %q", name)
	}
	return nil
}

// SaveTemp streams r into a temp file under DATA_DIR/tmp (the same
// filesystem as the final location, so committing is an atomic rename).
// It fails with ErrTooLarge once more than maxBytes have been read.
func (s *Store) SaveTemp(r io.Reader, maxBytes int64) (*TempFile, error) {
	f, err := os.CreateTemp(s.tmpDir(), "upload-*")
	if err != nil {
		return nil, err
	}
	path := f.Name()
	fail := func(err error) (*TempFile, error) {
		f.Close()
		os.Remove(path)
		return nil, err
	}

	size, err := io.Copy(f, io.LimitReader(r, maxBytes+1))
	if err != nil {
		return fail(err)
	}
	if size > maxBytes {
		return fail(ErrTooLarge)
	}

	head := make([]byte, headSize)
	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return fail(err)
	}
	if err := f.Chmod(filePerm); err != nil {
		return fail(err)
	}
	if err := f.Sync(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return nil, err
	}
	return &TempFile{Path: path, Size: size, Head: head[:n]}, nil
}

// RemoveTemp deletes a temp file; it is a no-op if the file was already
// committed or removed.
func (s *Store) RemoveTemp(t *TempFile) {
	if t != nil {
		os.Remove(t.Path)
	}
}

// AudioPath returns the on-disk path of a version's audio file.
func (s *Store) AudioPath(demoID, filename string) (string, error) {
	if err := checkName(demoID); err != nil {
		return "", err
	}
	if err := checkName(filename); err != nil {
		return "", err
	}
	return filepath.Join(s.audioDir(), demoID, filename), nil
}

// CoverPath returns the on-disk path of a cover image.
func (s *Store) CoverPath(filename string) (string, error) {
	if err := checkName(filename); err != nil {
		return "", err
	}
	return filepath.Join(s.coverDir(), filename), nil
}

// CommitAudio moves a temp file to audio/{demoID}/{filename}.
func (s *Store) CommitAudio(t *TempFile, demoID, filename string) error {
	dest, err := s.AudioPath(demoID, filename)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), dirPerm); err != nil {
		return err
	}
	return commit(t.Path, dest)
}

// CommitCover moves a temp file to covers/{filename}, replacing any
// existing file of that name.
func (s *Store) CommitCover(t *TempFile, filename string) error {
	dest, err := s.CoverPath(filename)
	if err != nil {
		return err
	}
	return commit(t.Path, dest)
}

func commit(tmpPath, dest string) error {
	if err := os.Rename(tmpPath, dest); err != nil {
		return err
	}
	// Best effort: persist the directory entry so the rename survives power loss.
	if dir, err := os.Open(filepath.Dir(dest)); err == nil {
		dir.Sync()
		dir.Close()
	}
	return nil
}

// RemoveAudio deletes one version's audio file. A missing file is not an error.
func (s *Store) RemoveAudio(demoID, filename string) error {
	path, err := s.AudioPath(demoID, filename)
	if err != nil {
		return err
	}
	return ignoreNotExist(os.Remove(path))
}

// RemoveDemoDir deletes a demo's whole audio directory.
func (s *Store) RemoveDemoDir(demoID string) error {
	if err := checkName(demoID); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(s.audioDir(), demoID))
}

// RemoveCover deletes a cover image. A missing file is not an error.
func (s *Store) RemoveCover(filename string) error {
	path, err := s.CoverPath(filename)
	if err != nil {
		return err
	}
	return ignoreNotExist(os.Remove(path))
}

func ignoreNotExist(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
