package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/tindahan-storefront/internal/shop"
)

// Store keeps the catalog in memory and in one plain JSON file on disk. There
// is no database and no server beyond this binary. The file sits wherever the
// owner points -data at, so it can live in a backed-up folder or on a pen
// drive. Writes go to a temporary file in the same directory and are renamed
// over the old one, so a crash or a full disk leaves the previous good file
// intact rather than half of a new one.
type Store struct {
	mu      sync.RWMutex
	path    string
	catalog *shop.Catalog
}

// OpenStore loads the data file, or starts an empty catalog if there is not one
// yet. It does not create the file until something is saved, so running the
// tool just to look leaves nothing behind. An empty file is refused rather than
// opened as new, because that would hide a truncated or lost catalog.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, catalog: shop.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new catalog", absolute)
	}
	loaded := shop.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON: %w", absolute, err)
	}
	loaded.Normalise()
	s.catalog = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the owner always knows which file they are editing.
func (s *Store) Path() string { return s.path }

// Read runs fn against the catalog under a read lock. fn must not keep the
// pointer or change anything behind it.
func (s *Store) Read(fn func(c *shop.Catalog)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.catalog)
}

// Write runs fn against a copy of the catalog under a write lock, saves the
// copy, and only then makes it the catalog. If fn or the save fails, memory and
// disk both still hold what they held before.
func (s *Store) Write(fn func(c *shop.Catalog) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(s.catalog)
	if err != nil {
		return fmt.Errorf("could not copy the catalog: %w", err)
	}
	next := shop.New()
	if err := json.Unmarshal(raw, next); err != nil {
		return fmt.Errorf("could not copy the catalog: %w", err)
	}
	next.Normalise()
	if err := fn(next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.catalog = next
	return nil
}

// save writes the data file atomically: a temporary file in the same
// directory, flushed to disk, then renamed over the target.
func (s *Store) save(catalog *shop.Catalog) error {
	raw, err := json.MarshalIndent(catalog, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the catalog: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	// The catalog carries a business's own WhatsApp number. Owner-only.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
