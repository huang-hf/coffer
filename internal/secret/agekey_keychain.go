package secret

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"filippo.io/age"
)

// The marker records that the age key lives in the system keychain. While it
// exists, a missing or unreadable key is an error: coffer must never silently
// fall back to writing plaintext.
const (
	keychainMarkerName = "key.keychain"
	ageKeyService      = "coffer-age-key"
)

var errKeychainItemNotFound = errors.New("age key not found in keychain")

// Replaced in tests.
var (
	saveKeychainKey = platformSaveKeychainKey
	loadKeychainKey = platformLoadKeychainKey
)

func keychainMarkerPath(storeDir string) string {
	return filepath.Join(storeDir, keychainMarkerName)
}

func usesKeychainKey(storeDir string) (bool, error) {
	_, err := os.Stat(keychainMarkerPath(storeDir))
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, fmt.Errorf("checking keychain marker: %w", err)
}

func loadIdentityFromKeychain(storeDir string) (*age.X25519Identity, error) {
	encoded, err := loadKeychainKey(storeDir)
	if err != nil {
		return nil, fmt.Errorf("loading age key from keychain: %w", err)
	}
	identity, err := age.ParseX25519Identity(encoded)
	if err != nil {
		// Do not wrap: the parse error could echo key material.
		return nil, errors.New("age key in keychain is malformed")
	}
	return identity, nil
}

// EnsureKeychainAgeKey makes sure an age key exists in the keychain and that
// the store is marked as using it. An existing key is reused, never replaced.
func EnsureKeychainAgeKey(storeDir string) error {
	if _, err := os.Stat(AgeKeyPath(storeDir)); err == nil {
		return fmt.Errorf("a file-based age key already exists at %s", AgeKeyPath(storeDir))
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("checking age key: %w", err)
	}

	marked, err := usesKeychainKey(storeDir)
	if err != nil {
		return err
	}
	_, err = loadKeychainKey(storeDir)
	switch {
	case err == nil:
	case errors.Is(err, errKeychainItemNotFound) && !marked:
		identity, err := age.GenerateX25519Identity()
		if err != nil {
			return fmt.Errorf("generating age key: %w", err)
		}
		if err := saveKeychainKey(storeDir, identity.String()); err != nil {
			return fmt.Errorf("saving age key to keychain: %w", err)
		}
		stored, err := loadIdentityFromKeychain(storeDir)
		if err != nil {
			return err
		}
		if stored.String() != identity.String() {
			return errors.New("age key read back from keychain does not match")
		}
	default:
		return fmt.Errorf("loading age key from keychain: %w", err)
	}

	if _, err := loadIdentityFromKeychain(storeDir); err != nil {
		return err
	}
	if marked {
		return nil
	}
	if err := os.WriteFile(keychainMarkerPath(storeDir), []byte("age key is stored in the system keychain\n"), 0600); err != nil {
		return fmt.Errorf("writing keychain marker: %w", err)
	}
	return nil
}
