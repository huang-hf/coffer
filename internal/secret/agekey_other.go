//go:build !darwin

package secret

import "errors"

var errKeychainUnsupported = errors.New("keychain-backed age key is only supported on macOS")

func platformSaveKeychainKey(account, value string) error { return errKeychainUnsupported }

func platformLoadKeychainKey(account string) (string, error) { return "", errKeychainUnsupported }
