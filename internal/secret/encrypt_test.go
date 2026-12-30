package secret

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func setup(t *testing.T) (string, map[string]string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	keys := map[string]string{}
	origSave, origLoad := saveKeychainKey, loadKeychainKey
	t.Cleanup(func() { saveKeychainKey, loadKeychainKey = origSave, origLoad })
	saveKeychainKey = func(a, v string) error { keys[a] = v; return nil }
	loadKeychainKey = func(a string) (string, error) {
		if v, ok := keys[a]; ok {
			return v, nil
		}
		return "", errKeychainItemNotFound
	}
	dir, err := StoreDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir, keys
}

func mustStore(t *testing.T) *fileStore {
	t.Helper()
	s, err := newFileStore()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

var samples = map[string]string{
	"simple": "abc", "multiline": "-----BEGIN X-----\nline\n-----END X-----\n",
	"spaces": "  padded  ", "unicode": "密钥🔑", "quotes": `a"b\c$d`, "empty": "", "dotted.name": "v",
}

func TestEncryptStoreKeepsThenRemovesPlaintext(t *testing.T) {
	dir, _ := setup(t)
	s := mustStore(t)
	for n, v := range samples {
		if err := s.Set("ns", n, []byte(v)); err != nil {
			t.Fatal(err)
		}
	}
	if err := EnsureKeychainAgeKey(dir); err != nil {
		t.Fatal(err)
	}
	for _, remove := range []bool{false, true} {
		res, err := EncryptStore(remove)
		if err != nil || res.Verified != len(samples) || len(res.Conflicts) != 0 {
			t.Fatalf("remove=%v res=%+v err=%v", remove, res, err)
		}
		for n, v := range samples {
			got, err := mustStore(t).Get("ns", n)
			if err != nil || string(got) != v {
				t.Errorf("%s: mismatch, err=%v", n, err)
			}
			if exists(filepath.Join(dir, "ns", n+extPlaintext)) == remove {
				t.Errorf("%s: plaintext presence wrong for remove=%v", n, remove)
			}
		}
	}
	if exists(AgeKeyPath(dir)) {
		t.Error("key must not be written to disk")
	}
	if names, _ := mustStore(t).List("ns"); len(names) != len(samples) {
		t.Errorf("List = %v", names)
	}
}

func TestConflictKeepsAllPlaintext(t *testing.T) {
	dir, _ := setup(t)
	plain := mustStore(t)
	_ = plain.Set("ns", "a", []byte("old"))
	_ = plain.Set("ns", "b", []byte("same"))
	if err := EnsureKeychainAgeKey(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := EncryptStore(false); err != nil {
		t.Fatal(err)
	}
	_ = plain.Set("ns", "a", []byte("changed by old binary"))
	res, err := EncryptStore(true)
	if err != nil || len(res.Conflicts) != 1 || res.Removed != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if !exists(filepath.Join(dir, "ns", "b.json")) {
		t.Error("plaintext removed despite conflict")
	}
}

func TestMissingKeychainKeyFailsClosed(t *testing.T) {
	dir, keys := setup(t)
	if err := EnsureKeychainAgeKey(dir); err != nil {
		t.Fatal(err)
	}
	delete(keys, dir)
	if _, err := newFileStore(); err == nil {
		t.Error("store must not open without its key")
	}
	if err := EnsureKeychainAgeKey(dir); err == nil {
		t.Error("must not replace a lost key")
	}
	if err := EnsureAgeKey(dir); !errors.Is(err, ErrAgeKeyAlreadyExists) {
		t.Errorf("init would create a second key: %v", err)
	}
}

func TestSetRemovesStalePlaintext(t *testing.T) {
	dir, _ := setup(t)
	_ = mustStore(t).Set("ns", "a", []byte("old"))
	if err := EnsureKeychainAgeKey(dir); err != nil {
		t.Fatal(err)
	}
	s := mustStore(t)
	if err := s.Set("ns", "a", []byte("new")); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get("ns", "a"); string(got) != "new" || exists(filepath.Join(dir, "ns", "a.json")) {
		t.Error("stale plaintext left behind")
	}
}
