package secret

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// EncryptResult counts what EncryptStore did. It never carries secret values.
type EncryptResult struct {
	Encrypted int      // newly written encrypted files
	Verified  int      // plaintext files with a matching encrypted copy
	Removed   int      // plaintext files deleted
	Conflicts []string // secrets whose encrypted copy differs from the plaintext
}

// EncryptStore writes an encrypted copy of every plaintext secret and reads it
// back. Plaintext is deleted only when removePlaintext is set and every secret
// in the store verified.
func EncryptStore(removePlaintext bool) (*EncryptResult, error) {
	s, err := newFileStore()
	if err != nil {
		return nil, err
	}
	if !s.isEncrypted() {
		return nil, errors.New("no age key available")
	}

	paths, err := filepath.Glob(filepath.Join(s.dir, "*", "*"+extPlaintext))
	if err != nil {
		return nil, fmt.Errorf("listing secrets: %w", err)
	}

	res := &EncryptResult{}
	for _, plain := range paths {
		namespace := filepath.Base(filepath.Dir(plain))
		id := namespace + "/" + strings.TrimSuffix(filepath.Base(plain), extPlaintext)

		want, err := s.getPlaintext(plain)
		if err != nil {
			return res, fmt.Errorf("%s: %w", id, err)
		}
		encPath := strings.TrimSuffix(plain, extPlaintext) + extEncrypted
		if _, err := os.Stat(encPath); os.IsNotExist(err) {
			if err := s.writeEncrypted(encPath, want); err != nil {
				return res, fmt.Errorf("%s: %w", id, err)
			}
			res.Encrypted++
		} else if err != nil {
			return res, fmt.Errorf("%s: %w", id, err)
		}

		got, err := s.readEncrypted(encPath)
		if err != nil {
			return res, fmt.Errorf("%s: %w", id, err)
		}
		if !bytes.Equal(got, want) {
			res.Conflicts = append(res.Conflicts, id)
			continue
		}
		res.Verified++
	}

	if !removePlaintext || len(res.Conflicts) > 0 {
		return res, nil
	}
	for _, plain := range paths {
		if err := os.Remove(plain); err != nil {
			return res, fmt.Errorf("removing plaintext: %w", err)
		}
		res.Removed++
	}
	return res, nil
}

func (s *fileStore) writeEncrypted(path string, value []byte) error {
	data, err := json.Marshal(&fileData{Value: string(value)})
	if err != nil {
		return fmt.Errorf("marshaling secret: %w", err)
	}
	encrypted, err := ageEncrypt(data, s.ageKey)
	if err != nil {
		return fmt.Errorf("encrypting secret: %w", err)
	}
	// Write then rename so an interrupted run never leaves a truncated secret.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // created 0600
	if err != nil {
		return fmt.Errorf("writing encrypted secret: %w", err)
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(encrypted)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("writing encrypted secret: %w", err)
	}
	return nil
}

func (s *fileStore) readEncrypted(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading secret: %w", err)
	}
	decrypted, err := ageDecrypt(data, s.ageKey)
	if err != nil {
		return nil, fmt.Errorf("decrypting secret: %w", err)
	}
	var fd fileData
	if err := json.Unmarshal(decrypted, &fd); err != nil {
		return nil, errors.New("parsing decrypted secret failed")
	}
	return []byte(fd.Value), nil
}
