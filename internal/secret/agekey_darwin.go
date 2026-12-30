//go:build darwin

package secret

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// exit status of `security` for errSecItemNotFound
const securityItemNotFound = 44

// platformSaveKeychainKey passes the key over stdin (`security -i`) so that it
// never appears in the process list.
func platformSaveKeychainKey(account, value string) error {
	if strings.ContainsAny(account+value, "\"\\\n\r") {
		return errors.New("unsupported character in keychain account or value")
	}
	cmd := exec.Command("/usr/bin/security", "-i")
	cmd.Stdin = strings.NewReader(fmt.Sprintf(
		"add-generic-password -a \"%s\" -s \"%s\" -w \"%s\"\n", account, ageKeyService, value))
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("security add-generic-password: %w", err)
	}
	return nil
}

func platformLoadKeychainKey(account string) (string, error) {
	out, err := exec.Command("/usr/bin/security", "find-generic-password",
		"-a", account, "-s", ageKeyService, "-w").Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == securityItemNotFound {
			return "", errKeychainItemNotFound
		}
		return "", fmt.Errorf("security find-generic-password: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
