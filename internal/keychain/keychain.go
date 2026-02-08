package keychain

import (
	"errors"
	"fmt"
	"os"

	"github.com/99designs/keyring"
)

const (
	serviceName = "warroom"
	keyName     = "openrouter_api_key"
	envVar      = "OPENROUTER_API_KEY"
)

func openKeyring() (keyring.Keyring, error) {
	return keyring.Open(keyring.Config{
		ServiceName: serviceName,
	})
}

// GetOpenRouterAPIKey returns the OpenRouter API key from the environment
// first, then from macOS Keychain (or system keyring on other platforms).
// Returns empty string if not set anywhere.
func GetOpenRouterAPIKey() string {
	if k := os.Getenv(envVar); k != "" {
		return k
	}
	k, err := getFromKeyring()
	if err != nil || k == "" {
		return ""
	}
	return k
}

func getFromKeyring() (string, error) {
	ring, err := openKeyring()
	if err != nil {
		return "", err
	}
	item, err := ring.Get(keyName)
	if err != nil {
		if errors.Is(err, keyring.ErrKeyNotFound) {
			return "", nil
		}
		return "", err
	}
	return string(item.Data), nil
}

// StoreOpenRouterAPIKey saves the API key in the system keyring (macOS Keychain).
// It does not overwrite the environment variable; env always takes precedence at read time.
func StoreOpenRouterAPIKey(apiKey string) error {
	if apiKey == "" {
		return errors.New("API key cannot be empty")
	}
	ring, err := openKeyring()
	if err != nil {
		return fmt.Errorf("failed to open keyring: %w", err)
	}
	err = ring.Set(keyring.Item{
		Key:  keyName,
		Data: []byte(apiKey),
	})
	if err != nil {
		return fmt.Errorf("failed to store API key: %w", err)
	}
	return nil
}

// DeleteOpenRouterAPIKey removes the API key from the keyring.
// It does not unset the environment variable.
func DeleteOpenRouterAPIKey() error {
	ring, err := openKeyring()
	if err != nil {
		return fmt.Errorf("failed to open keyring: %w", err)
	}
	err = ring.Remove(keyName)
	if err != nil && !errors.Is(err, keyring.ErrKeyNotFound) {
		return fmt.Errorf("failed to delete API key: %w", err)
	}
	return nil
}
