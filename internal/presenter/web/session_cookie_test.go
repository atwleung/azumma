package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

func TestSessionCookieSecurityAttributes(t *testing.T) {
	tests := []struct {
		name   string
		secure bool
		maxAge int
	}{
		{
			name:   "secure defaults",
			secure: true,
			maxAge: 86400,
		},
		{
			name:   "custom lifetime",
			secure: true,
			maxAge: 3600,
		},
		{
			name:   "local HTTP development",
			secure: false,
			maxAge: 3600,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &SessionConfig{
				AuthKey: bytes.Repeat(
					[]byte{0x41}, 32,
				),
				EncryptionKey: bytes.Repeat(
					[]byte{0x42}, 32,
				),
				Secure: tt.secure,
				MaxAge: tt.maxAge,
			}

			service := NewWebService(config)

			service.routes.GET(
				"/test/session",
				func(c *gin.Context) {
					session := sessions.Default(c)

					session.Set(
						"player_id",
						int64(101),
					)

					session.Set(
						"player_name",
						"Alex",
					)

					if err := session.Save(); err != nil {
						c.Status(
							http.StatusInternalServerError,
						)
						return
					}

					c.Status(http.StatusOK)
				},
			)

			request := httptest.NewRequest(
				http.MethodGet,
				"/test/session",
				nil,
			)

			response := httptest.NewRecorder()

			service.routes.ServeHTTP(
				response,
				request,
			)

			if response.Code != http.StatusOK {
				t.Fatalf(
					"unexpected HTTP status: %d",
					response.Code,
				)
			}

			cookies := response.Result().Cookies()

			if len(cookies) != 1 {
				t.Fatalf(
					"expected one cookie, got %d",
					len(cookies),
				)
			}

			cookie := cookies[0]

			if cookie.Name != "session" {
				t.Errorf(
					"unexpected cookie name: %s",
					cookie.Name,
				)
			}

			if cookie.Value == "" {
				t.Error("empty session cookie")
			}

			if cookie.Path != "/" {
				t.Errorf(
					"Path: got %q, want /",
					cookie.Path,
				)
			}

			if cookie.Domain != "" {
				t.Error(
					"session cookie must be host-only",
				)
			}

			if !cookie.HttpOnly {
				t.Error("HttpOnly must be enabled")
			}

			if cookie.Secure != tt.secure {
				t.Errorf(
					"Secure: got %v, want %v",
					cookie.Secure,
					tt.secure,
				)
			}

			if cookie.SameSite != http.SameSiteLaxMode {
				t.Errorf(
					"SameSite: got %v, want Lax",
					cookie.SameSite,
				)
			}

			if cookie.MaxAge != tt.maxAge {
				t.Errorf(
					"MaxAge: got %d, want %d",
					cookie.MaxAge,
					tt.maxAge,
				)
			}
		})
	}
}
