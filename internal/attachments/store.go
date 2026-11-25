// Package attachments stores alert files content-addressed on disk.
package attachments

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

type Store struct {
	Dir string // <data>/attachments
}

func New(dataDir string) (*Store, error) {
	dir := filepath.Join(dataDir, "attachments")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create attachments dir: %w", err)
	}
	return &Store{Dir: dir}, nil
}

var ErrTooLarge = errors.New("attachment too large")

type Saved struct {
	SHA256 []byte
	Path   string // relative: ab/cd/<sha>
	Size   int64
}

// Save writes r to disk (at most limit bytes) and returns its content address.
func (s *Store) Save(r io.Reader, limit int64) (Saved, error) {
	tmp, err := os.CreateTemp(s.Dir, ".upload-*")
	if err != nil {
		return Saved{}, err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, limit+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return Saved{}, err
	}
	if n > limit {
		return Saved{}, ErrTooLarge
	}
	sum := h.Sum(nil)
	hexsum := hex.EncodeToString(sum)
	rel := filepath.Join(hexsum[0:2], hexsum[2:4], hexsum)
	dst := filepath.Join(s.Dir, rel)
	if _, err := os.Stat(dst); err == nil {
		return Saved{SHA256: sum, Path: filepath.ToSlash(rel), Size: n}, nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return Saved{}, err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return Saved{}, err
	}
	return Saved{SHA256: sum, Path: filepath.ToSlash(rel), Size: n}, nil
}

// Abs returns the absolute path of a stored file.
func (s *Store) Abs(rel string) string { return filepath.Join(s.Dir, filepath.FromSlash(rel)) }

// Remove deletes a stored file (ignoring missing files).
func (s *Store) Remove(rel string) error {
	err := os.Remove(s.Abs(rel))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Prune deletes stored files not in keep (paths as stored in the database).
// Files younger than an hour are left alone so in-flight uploads aren't lost.
func (s *Store) Prune(keep []string) (int, error) {
	set := make(map[string]bool, len(keep))
	for _, k := range keep {
		set[filepath.FromSlash(k)] = true
	}
	removed := 0
	err := filepath.WalkDir(s.Dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(s.Dir, p)
		if err != nil || set[rel] {
			return nil
		}
		if info, err := d.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
			if os.Remove(p) == nil {
				removed++
			}
		}
		return nil
	})
	return removed, err
}
