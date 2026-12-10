package web

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
)

const (
	sessionKeySize       = 32
	defaultSessionMaxAge = 86400
	maxSessionMaxAge     = 86400
)

type SessionConfig struct {
	AuthKey       []byte
	EncryptionKey []byte
	Secure        bool
	MaxAge        int
}

func parseSessionKey(name, value string) ([]byte, error) {
	if value == "" {
		return nil, fmt.Errorf("%s is required", name)
	}

	key, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf(
			"%s must contain valid Base64",
			name,
		)
	}

	if len(key) != sessionKeySize {
		return nil, fmt.Errorf(
			"%s must decode to exactly %d bytes",
			name,
			sessionKeySize,
		)
	}

	return key, nil
}

func loadSessionConfig(
	getenv func(string) string,
) (*SessionConfig, error) {
	authKey, err := parseSessionKey(
		"SESSION_AUTH_KEY",
		getenv("SESSION_AUTH_KEY"),
	)
	if err != nil {
		return nil, err
	}

	encryptionKey, err := parseSessionKey(
		"SESSION_ENCRYPTION_KEY",
		getenv("SESSION_ENCRYPTION_KEY"),
	)
	if err != nil {
		return nil, err
	}

	if bytes.Equal(authKey, encryptionKey) {
		return nil, fmt.Errorf(
			"SESSION_ENCRYPTION_KEY must differ from SESSION_AUTH_KEY",
		)
	}

	secure := true

	switch getenv("SESSION_COOKIE_SECURE") {
	case "", "true":
		secure = true
	case "false":
		secure = false
	default:
		return nil, fmt.Errorf(
			"SESSION_COOKIE_SECURE must be true or false",
		)
	}

	maxAge := defaultSessionMaxAge

	if value := getenv("SESSION_MAX_AGE_SECONDS"); value != "" {
		parsed, err := strconv.Atoi(value)

		if err != nil || parsed < 1 || parsed > maxSessionMaxAge {
			return nil, fmt.Errorf(
				"SESSION_MAX_AGE_SECONDS must be between 1 and %d",
				maxSessionMaxAge,
			)
		}

		maxAge = parsed
	}

	return &SessionConfig{
		AuthKey:       authKey,
		EncryptionKey: encryptionKey,
		Secure:        secure,
		MaxAge:        maxAge,
	}, nil
}

// LoadSessionConfig validates the session configuration
// supplied through the application environment.
func LoadSessionConfig() (*SessionConfig, error) {
	return loadSessionConfig(os.Getenv)
}
