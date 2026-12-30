package cli

import (
	"fmt"
	"io"

	"github.com/huang-hf/coffer/internal/secret"
)

func runEncrypt(args []string, stdout io.Writer, stderr io.Writer) int {
	if isHelp(args) {
		fmt.Fprintln(stdout, "Usage: coffer encrypt [--remove-plaintext]")
		fmt.Fprintln(stdout, "Encrypts all stored secrets with an age key kept in the macOS Keychain.")
		fmt.Fprintln(stdout, "Plaintext files are kept unless --remove-plaintext is given.")
		return 0
	}
	remove := false
	for _, arg := range args {
		if arg != "--remove-plaintext" {
			fmt.Fprintf(stderr, "Unknown argument: %s\n", arg)
			return 1
		}
		remove = true
	}

	dir, err := secret.StoreDir()
	if err == nil {
		err = secret.EnsureKeychainAgeKey(dir)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	res, err := secret.EncryptStore(remove)
	if res != nil {
		fmt.Fprintf(stdout, "encrypted: %d, verified: %d, plaintext removed: %d\n", res.Encrypted, res.Verified, res.Removed)
		for _, id := range res.Conflicts {
			fmt.Fprintf(stderr, "Conflict (encrypted copy differs from plaintext): %s\n", id)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if len(res.Conflicts) > 0 {
		return 1
	}
	return 0
}
