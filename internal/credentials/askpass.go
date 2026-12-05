package credentials

import (
	"fmt"
	"os"
)

const AskpassEnv = "SSHERIF_ASKPASS"
const SecretRefEnv = "SSHERIF_SECRET_REF"

func IsAskpass() bool {
	return os.Getenv(AskpassEnv) == "1"
}

// RunAskpass implements the SSH_ASKPASS helper contract. It reads the secret
// reference from the environment, looks it up in the OS keychain, and prints
// the secret to stdout for ssh to consume.
func RunAskpass(store Store) int {
	ref := os.Getenv(SecretRefEnv)
	if ref == "" {
		fmt.Fprintln(os.Stderr, "ssherif askpass: missing secret reference")
		return 1
	}
	secret, err := store.Get(ref)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ssherif askpass: %v\n", err)
		return 1
	}
	fmt.Fprintln(os.Stdout, secret)
	return 0
}
