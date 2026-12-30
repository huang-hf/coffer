//go:build darwin

package secret

import (
	"errors"
	"os"
	"os/exec"
	"testing"
)

// Touches the real login keychain, under a unique throwaway account.
func TestRealKeychainRoundTrip(t *testing.T) {
	if os.Getenv("COFFER_TEST_KEYCHAIN") != "1" {
		t.Skip("set COFFER_TEST_KEYCHAIN=1 to run")
	}
	account := t.TempDir() + "/with space"
	if _, err := platformLoadKeychainKey(account); !errors.Is(err, errKeychainItemNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
	t.Cleanup(func() {
		_ = exec.Command("/usr/bin/security", "delete-generic-password", "-a", account, "-s", ageKeyService).Run()
	})
	if err := platformSaveKeychainKey(account, "AGE-SECRET-KEY-1DUMMY"); err != nil {
		t.Fatal(err)
	}
	if got, err := platformLoadKeychainKey(account); err != nil || got != "AGE-SECRET-KEY-1DUMMY" {
		t.Fatalf("round trip failed: %v", err)
	}
}
