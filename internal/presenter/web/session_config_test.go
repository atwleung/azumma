package web

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func testEncodedKey(size int, value byte) string {
	return base64.StdEncoding.EncodeToString(
		bytes.Repeat([]byte{value}, size),
	)
}

func TestParseSessionKey(t *testing.T) {
	validKey := testEncodedKey(32, 0x42)

	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{"empty", "", true},
		{"invalid base64", "not-valid-base64!", true},
		{"16 bytes", testEncodedKey(16, 0x42), true},
		{"31 bytes", testEncodedKey(31, 0x42), true},
		{"33 bytes", testEncodedKey(33, 0x42), true},
		{"64 bytes", testEncodedKey(64, 0x42), true},
		{"32 bytes", validKey, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSessionKey(
				"SESSION_AUTH_KEY",
				tt.value,
			)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected configuration error")
				}

				if tt.value != "" &&
					strings.Contains(err.Error(), tt.value) {
					t.Fatal("error exposes key material")
				}

				if !strings.Contains(
					err.Error(),
					"SESSION_AUTH_KEY",
				) {
					t.Fatal("error must identify configuration field")
				}

				if len(got) != 0 {
					t.Fatal("invalid key must not be returned")
				}

				return
			}

			if err != nil {
				t.Fatal("valid key was rejected")
			}

			want := bytes.Repeat([]byte{0x42}, 32)

			if !bytes.Equal(got, want) {
				t.Fatal("decoded key does not match")
			}
		})
	}
}

func TestLoadSessionConfig(t *testing.T) {
	authKey := testEncodedKey(32, 0x41)
	encryptionKey := testEncodedKey(32, 0x42)

	tests := []struct {
		name       string
		override   map[string]string
		wantErr    string
		wantSecure bool
		wantMaxAge int
	}{
		{
			name:       "secure defaults",
			wantSecure: true,
			wantMaxAge: 86400,
		},
		{
			name: "missing auth key",
			override: map[string]string{
				"SESSION_AUTH_KEY": "",
			},
			wantErr: "SESSION_AUTH_KEY",
		},
		{
			name: "missing encryption key",
			override: map[string]string{
				"SESSION_ENCRYPTION_KEY": "",
			},
			wantErr: "SESSION_ENCRYPTION_KEY",
		},
		{
			name: "invalid auth key",
			override: map[string]string{
				"SESSION_AUTH_KEY": "invalid!",
			},
			wantErr: "SESSION_AUTH_KEY",
		},
		{
			name: "invalid encryption key",
			override: map[string]string{
				"SESSION_ENCRYPTION_KEY": "invalid!",
			},
			wantErr: "SESSION_ENCRYPTION_KEY",
		},
		{
			name: "identical keys",
			override: map[string]string{
				"SESSION_ENCRYPTION_KEY": authKey,
			},
			wantErr: "SESSION_ENCRYPTION_KEY",
		},
		{
			name: "explicit secure cookie",
			override: map[string]string{
				"SESSION_COOKIE_SECURE": "true",
			},
			wantSecure: true,
			wantMaxAge: 86400,
		},
		{
			name: "local HTTP development",
			override: map[string]string{
				"SESSION_COOKIE_SECURE": "false",
			},
			wantSecure: false,
			wantMaxAge: 86400,
		},
		{
			name: "invalid secure flag",
			override: map[string]string{
				"SESSION_COOKIE_SECURE": "maybe",
			},
			wantErr: "SESSION_COOKIE_SECURE",
		},
		{
			name: "custom lifetime",
			override: map[string]string{
				"SESSION_MAX_AGE_SECONDS": "3600",
			},
			wantSecure: true,
			wantMaxAge: 3600,
		},
		{
			name: "zero lifetime",
			override: map[string]string{
				"SESSION_MAX_AGE_SECONDS": "0",
			},
			wantErr: "SESSION_MAX_AGE_SECONDS",
		},
		{
			name: "negative lifetime",
			override: map[string]string{
				"SESSION_MAX_AGE_SECONDS": "-1",
			},
			wantErr: "SESSION_MAX_AGE_SECONDS",
		},
		{
			name: "excessive lifetime",
			override: map[string]string{
				"SESSION_MAX_AGE_SECONDS": "86401",
			},
			wantErr: "SESSION_MAX_AGE_SECONDS",
		},
		{
			name: "invalid lifetime",
			override: map[string]string{
				"SESSION_MAX_AGE_SECONDS": "tomorrow",
			},
			wantErr: "SESSION_MAX_AGE_SECONDS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := map[string]string{
				"SESSION_AUTH_KEY":       authKey,
				"SESSION_ENCRYPTION_KEY": encryptionKey,
			}

			for k, v := range tt.override {
				env[k] = v
			}

			cfg, err := loadSessionConfig(
				func(name string) string {
					return env[name]
				},
			)

			if tt.wantErr != "" {
				if err == nil {
					t.Fatal("expected configuration error")
				}

				if !strings.Contains(
					err.Error(), tt.wantErr,
				) {
					t.Fatal("incorrect configuration error")
				}

				if cfg != nil {
					t.Fatal("invalid configuration returned")
				}

				for _, name := range []string{
					"SESSION_AUTH_KEY",
					"SESSION_ENCRYPTION_KEY",
				} {
					value := env[name]
					if value != "" &&
						strings.Contains(err.Error(), value) {
						t.Fatal("error exposes key material")
					}
				}

				return
			}

			if err != nil || cfg == nil {
				t.Fatal("valid configuration rejected")
			}

			if cfg.Secure != tt.wantSecure {
				t.Fatal("incorrect Secure setting")
			}

			if cfg.MaxAge != tt.wantMaxAge {
				t.Fatal("incorrect session lifetime")
			}

			if !bytes.Equal(
				cfg.AuthKey,
				bytes.Repeat([]byte{0x41}, 32),
			) {
				t.Fatal("incorrect authentication key")
			}

			if !bytes.Equal(
				cfg.EncryptionKey,
				bytes.Repeat([]byte{0x42}, 32),
			) {
				t.Fatal("incorrect encryption key")
			}
		})
	}
}
