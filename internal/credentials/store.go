package credentials

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

const (
	serviceName       = "ssherif"
	legacyServiceName = "ys-ssh"
)

var (
	ErrNotFound    = errors.New("secret not found")
	ErrUnavailable = errors.New("credential store unavailable")
)

type Store interface {
	Get(ref string) (string, error)
	Set(ref, secret string) error
	Delete(ref string) error
}

type KeyringStore struct{}

func (KeyringStore) Get(ref string) (string, error) {
	if ref == "" {
		return "", ErrNotFound
	}
	secret, err := keyring.Get(serviceName, ref)
	if errors.Is(err, keyring.ErrNotFound) {
		return migrateLegacySecret(ref)
	}
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return secret, nil
}

// migrateLegacySecret reads a secret stored under the legacy service name and
// copies it to the new one so existing keychain entries keep working.
func migrateLegacySecret(ref string) (string, error) {
	secret, err := keyring.Get(legacyServiceName, ref)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	_ = keyring.Set(serviceName, ref, secret)
	return secret, nil
}

func (KeyringStore) Set(ref, secret string) error {
	if ref == "" {
		return fmt.Errorf("secret reference is empty")
	}
	if err := keyring.Set(serviceName, ref, secret); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return nil
}

func (KeyringStore) Delete(ref string) error {
	if ref == "" {
		return nil
	}
	err := keyring.Delete(serviceName, ref)
	newMissing := errors.Is(err, keyring.ErrNotFound)
	if err != nil && !newMissing {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	legacyErr := keyring.Delete(legacyServiceName, ref)
	legacyMissing := errors.Is(legacyErr, keyring.ErrNotFound)
	if legacyErr != nil && !legacyMissing {
		return fmt.Errorf("%w: %v", ErrUnavailable, legacyErr)
	}
	if newMissing && legacyMissing {
		return ErrNotFound
	}
	return nil
}
