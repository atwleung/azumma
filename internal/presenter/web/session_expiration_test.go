package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/presenter/web/ctrls/helpers"
)

func TestSessionCookieCryptographicExpiration(t *testing.T) {
	config := &SessionConfig{
		AuthKey: bytes.Repeat(
			[]byte{0x41}, 32,
		),
		EncryptionKey: bytes.Repeat(
			[]byte{0x42}, 32,
		),
		Secure: true,
		MaxAge: 1,
	}

	service := NewWebService(config)

	// Issue a valid authenticated session.
	service.routes.POST(
		"/test/session/create",
		func(c *gin.Context) {
			sessionCtx := helpers.NewSessionCtx(c)

			err := sessionCtx.SetSession(
				&models.Session{
					Player: &models.Player{
						Id:   101,
						Name: "Alex",
					},
				},
			)

			if err != nil {
				c.Status(
					http.StatusInternalServerError,
				)
				return
			}

			c.Status(http.StatusOK)
		},
	)

	// Read the authenticated player identity.
	service.routes.GET(
		"/test/session/read",
		func(c *gin.Context) {
			sessionCtx := helpers.NewSessionCtx(c)

			session, err := sessionCtx.GetSession()

			if err != nil ||
				session == nil ||
				session.Player == nil {
				c.Status(http.StatusUnauthorized)
				return
			}

			if session.Player.Id != 101 ||
				session.Player.Name != "Alex" {
				c.Status(
					http.StatusInternalServerError,
				)
				return
			}

			c.Status(http.StatusOK)
		},
	)

	// Phase 1: issue a cookie.
	createRequest := httptest.NewRequest(
		http.MethodPost,
		"https://example.test/test/session/create",
		nil,
	)

	createResponse := httptest.NewRecorder()

	service.routes.ServeHTTP(
		createResponse,
		createRequest,
	)

	if createResponse.Code != http.StatusOK {
		t.Fatalf(
			"session creation failed: HTTP %d",
			createResponse.Code,
		)
	}

	cookies := createResponse.Result().Cookies()

	if len(cookies) != 1 {
		t.Fatalf(
			"expected one cookie, got %d",
			len(cookies),
		)
	}

	sessionCookie := cookies[0]

	if sessionCookie.MaxAge != 1 {
		t.Fatalf(
			"HTTP MaxAge: got %d, want 1",
			sessionCookie.MaxAge,
		)
	}

	t.Log("Phase 1: valid cookie issued with MaxAge=1")

	// Submit the cookie manually, without a browser
	// cookie jar enforcing expiration.
	replay := func() int {
		request := httptest.NewRequest(
			http.MethodGet,
			"https://example.test/test/session/read",
			nil,
		)

		request.AddCookie(sessionCookie)

		response := httptest.NewRecorder()

		service.routes.ServeHTTP(
			response,
			request,
		)

		return response.Code
	}

	// Phase 2: verify that the original cookie works.
	if status := replay(); status != http.StatusOK {
		t.Fatalf(
			"fresh cookie rejected: HTTP %d",
			status,
		)
	}

	t.Log("Phase 2: fresh cookie accepted")

	// Phase 3: exceed the configured lifetime.
	// Allow for the codec's whole-second timestamps.
	time.Sleep(3 * time.Second)

	t.Log("Phase 3: configured lifetime exceeded")

	// Phase 4: replay the original expired cookie.
	status := replay()

	if status != http.StatusUnauthorized {
		t.Errorf(
			"expired cookie accepted: HTTP %d, want 401",
			status,
		)
	} else {
		t.Log("Phase 4: expired cookie rejected")
	}
}
