// Package secrets stores router credentials in the OS keychain
// (macOS Keychain, Windows Credential Manager, Secret Service on Linux).
// Credentials must never go into SQLite, logs or reports.
package secrets

import (
	"errors"
	"sync"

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

// Store is where the core keeps credentials. Keychain is the real one,
// Memory keeps demo mode away from the user's real keychain.
type Store interface {
	Get(account string) (string, error)
	Set(account, secret string) error
	Delete(account string) error
}

// Keychain is the OS keychain as a Store.
type Keychain struct{}

// Get implements Store.
func (Keychain) Get(account string) (string, error) { return Get(account) }

// Set implements Store.
func (Keychain) Set(account, secret string) error { return Set(account, secret) }

// Delete implements Store.
func (Keychain) Delete(account string) error { return Delete(account) }

// Memory is an in-memory Store, forgotten when the process ends.
type Memory struct {
	mu sync.Mutex
	m  map[string]string
}

// NewMemory returns an empty Memory store.
func NewMemory() *Memory { return &Memory{m: map[string]string{}} }

// Get implements Store.
func (s *Memory) Get(account string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[account]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

// Set implements Store.
func (s *Memory) Set(account, secret string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[account] = secret
	return nil
}

// Delete implements Store.
func (s *Memory) Delete(account string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, account)
	return nil
}
