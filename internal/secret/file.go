package secret

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"filippo.io/age"
)

const (
	extPlaintext = ".json"
	extEncrypted = ".json.age"
)

type fileStore struct {
	dir      string
	ageKey   *age.X25519Identity
	ageKeyID string // cache of identity.Recipient().String() for display
}

type fileData struct {
	Value string `json:"value"`
}

func newFileStore() (*fileStore, error) {
	dir, err := StoreDir()
	if err != nil {
		return nil, err
	}

	fs := &fileStore{dir: dir}

	// Try to load age key — if not found, operate in plain mode
	keyPath := AgeKeyPath(dir)
	key, err := LoadAgeKey(keyPath)
	if err != nil {
		return nil, err
	}
	if key != nil {
		fs.ageKey = key
		fs.ageKeyID = key.Recipient().String()
	}

	return fs, nil
}

func (s *fileStore) isEncrypted() bool {
	return s.ageKey != nil
}

func (s *fileStore) getPaths(namespace, name string) (plain, encrypted string) {
	base := filepath.Join(s.dir, namespace, name)
	return base + extPlaintext, base + extEncrypted
}

func (s *fileStore) Set(namespace, name string, value []byte) error {
	dir := filepath.Join(s.dir, namespace)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("creating namespace directory: %w", err)
	}

	plainPath, encPath := s.getPaths(namespace, name)
	if s.isEncrypted() {
		if err := s.writeEncrypted(encPath, value); err != nil {
			return err
		}
		// Do not leave a stale plaintext copy of an updated secret behind.
		if err := os.Remove(plainPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("removing plaintext secret: %w", err)
		}
		return nil
	}

	fmt.Fprintln(os.Stderr, "Warning: no encryption key configured; storing this secret in PLAINTEXT. Run 'coffer encrypt' (macOS) or 'coffer init' to enable encryption.")
	jsonData, err := json.Marshal(&fileData{Value: string(value)})
	if err != nil {
		return fmt.Errorf("marshaling secret: %w", err)
	}
	if err := os.WriteFile(plainPath, jsonData, 0600); err != nil {
		return fmt.Errorf("writing secret: %w", err)
	}
	return nil
}

// Get reads a secret. If the age key is loaded, it decrypts the .json.age file.
// Falls back to plain .json for backward compatibility.
func (s *fileStore) Get(namespace, name string) ([]byte, error) {
	plainPath, encPath := s.getPaths(namespace, name)

	if s.isEncrypted() {
		if _, err := os.Stat(encPath); os.IsNotExist(err) {
			// Fallback: plaintext .json (legacy)
			return s.getPlaintext(plainPath)
		}
		return s.readEncrypted(encPath)
	}

	return s.getPlaintext(plainPath)
}

func (s *fileStore) getPlaintext(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("secret not found")
		}
		return nil, fmt.Errorf("reading secret: %w", err)
	}

	var fd fileData
	if err := json.Unmarshal(data, &fd); err != nil {
		return nil, fmt.Errorf("parsing secret: %w", err)
	}
	return []byte(fd.Value), nil
}

func (s *fileStore) Delete(namespace, name string) error {
	plainPath, encPath := s.getPaths(namespace, name)

	removed := false
	for _, p := range []string{plainPath, encPath} {
		if err := os.Remove(p); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return fmt.Errorf("deleting secret: %w", err)
		}
		removed = true
	}

	if !removed {
		return fmt.Errorf("secret '%s/%s' does not exist in the store", namespace, name)
	}

	return nil
}

// List returns all secret names in a namespace, from both .json and .json.age files.
func (s *fileStore) List(namespace string) ([]string, error) {
	dir := filepath.Join(s.dir, namespace)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading namespace directory: %w", err)
	}

	seen := make(map[string]struct{})
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, extEncrypted) {
			seen[strings.TrimSuffix(name, extEncrypted)] = struct{}{}
		} else if strings.HasSuffix(name, extPlaintext) {
			seen[strings.TrimSuffix(name, extPlaintext)] = struct{}{}
		}
	}

	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}

func (s *fileStore) backendKind() BackendKind {
	if s.isEncrypted() {
		return BackendFileEncrypted
	}
	return BackendFilePlain
}

// modTime stats the encrypted file first, then the plaintext one.
func (s *fileStore) modTime(namespace, name string) (time.Time, bool) {
	plainPath, encPath := s.getPaths(namespace, name)
	for _, p := range []string{encPath, plainPath} {
		if fi, err := os.Stat(p); err == nil {
			return fi.ModTime(), true
		}
	}
	return time.Time{}, false
}
