// Package secrets stores router credentials in the OS keychain
// (macOS Keychain, Windows Credential Manager, Secret Service on Linux).
// Credentials must never go into SQLite, logs or reports.
package secrets

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// service groups all Lanlord entries in the keychain.
const service = "lanlord"

// ErrNotFound is returned when no secret is stored for the account.
var ErrNotFound = errors.New("secret not found")

// Get returns the secret stored for account.
func Get(account string) (string, error) {
	s, err := keyring.Get(service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotFound
	}
	return s, err
}

// Set stores secret for account, replacing any old value.
func Set(account, secret string) error {
	return keyring.Set(service, account, secret)
}

// Delete removes the secret for account. Deleting a missing secret is not an error.
func Delete(account string) error {
	err := keyring.Delete(service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
