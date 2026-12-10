package web

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/presenter/web/ctrls/helpers"
)

// All keys in this file are synthetic test-only values.
func securityTestService(auth, encryption byte) *WebService {
	service := NewWebService(&SessionConfig{
		AuthKey: bytes.Repeat(
			[]byte{auth}, 32,
		),
		EncryptionKey: bytes.Repeat(
			[]byte{encryption}, 32,
		),
		Secure: true,
		MaxAge: 3600,
	})

	service.routes.POST(
		"/test/session/create/:id",
		func(c *gin.Context) {
			id, err := strconv.ParseInt(
				c.Param("id"), 10, 64,
			)

			if err != nil || id <= 0 {
				c.Status(http.StatusBadRequest)
				return
			}

			ctx := helpers.NewSessionCtx(c)

			err = ctx.SetSession(&models.Session{
				Player: &models.Player{
					Id:   id,
					Name: "Player-" + strconv.FormatInt(id, 10),
				},
			})

			if err != nil {
				c.Status(http.StatusInternalServerError)
				return
			}

			c.Status(http.StatusOK)
		},
	)

	service.routes.GET(
		"/test/session/read",
		func(c *gin.Context) {
			ctx := helpers.NewSessionCtx(c)

			session, err := ctx.GetSession()

			if err != nil ||
				session == nil ||
				session.Player == nil {
				c.Status(http.StatusUnauthorized)
				return
			}

			c.String(
				http.StatusOK,
				"%d:%s",
				session.Player.Id,
				session.Player.Name,
			)
		},
	)

	return service
}

func securityTestIssueCookie(
	t *testing.T,
	service *WebService,
	id string,
) *http.Cookie {
	t.Helper()

	request := httptest.NewRequest(
		http.MethodPost,
		"https://example.test/test/session/create/"+id,
		nil,
	)

	response := httptest.NewRecorder()

	service.routes.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"cookie issuance failed: HTTP %d",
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

	if cookies[0].Name != "session" ||
		cookies[0].Value == "" {
		t.Fatal("invalid issued cookie")
	}

	return cookies[0]
}

func TestSessionCookieSecurity(t *testing.T) {
	issuer := securityTestService(0x41, 0x42)

	sameKeys := securityTestService(0x41, 0x42)
	wrongAuth := securityTestService(0x43, 0x42)
	wrongEncryption := securityTestService(0x41, 0x44)
	rotatedKeys := securityTestService(0x43, 0x44)

	player101 := securityTestIssueCookie(
		t, issuer, "101",
	)

	player102 := securityTestIssueCookie(
		t, issuer, "102",
	)

	malformed := *player101
	malformed.Value = "not-a-valid-cookie"

	// Modify the decoded bytes of a synthetic cookie,
	// ensuring that its encoded representation remains valid.
	tampered := *player101

	raw, err := base64.URLEncoding.DecodeString(
		tampered.Value,
	)

	if err != nil || len(raw) == 0 {
		t.Fatal("could not decode test cookie")
	}

	raw[len(raw)-1] ^= 0x01

	tampered.Value = base64.URLEncoding.EncodeToString(raw)

	tests := []struct {
		name       string
		service    *WebService
		cookie     *http.Cookie
		wantStatus int
		wantBody   string
	}{
		{
			name:       "valid player 101",
			service:    issuer,
			cookie:     player101,
			wantStatus: http.StatusOK,
			wantBody:   "101:Player-101",
		},
		{
			name:       "valid player 102",
			service:    issuer,
			cookie:     player102,
			wantStatus: http.StatusOK,
			wantBody:   "102:Player-102",
		},
		{
			name:       "missing cookie",
			service:    issuer,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "malformed cookie",
			service:    issuer,
			cookie:     &malformed,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "tampered cookie",
			service:    issuer,
			cookie:     &tampered,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "wrong authentication key",
			service:    wrongAuth,
			cookie:     player101,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "wrong encryption key",
			service:    wrongEncryption,
			cookie:     player101,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "both keys rotated",
			service:    rotatedKeys,
			cookie:     player101,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "independent instance same keys",
			service:    sameKeys,
			cookie:     player101,
			wantStatus: http.StatusOK,
			wantBody:   "101:Player-101",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(
				http.MethodGet,
				"https://example.test/test/session/read",
				nil,
			)

			if tt.cookie != nil {
				request.AddCookie(tt.cookie)
			}

			response := httptest.NewRecorder()

			tt.service.routes.ServeHTTP(
				response, request,
			)

			if response.Code != tt.wantStatus {
				t.Errorf(
					"HTTP status: got %d, want %d",
					response.Code,
					tt.wantStatus,
				)
			}

			if response.Body.String() != tt.wantBody {
				t.Errorf(
					"unexpected response identity: %q",
					response.Body.String(),
				)
			}

			if len(response.Header().Values("Set-Cookie")) != 0 {
				t.Error(
					"read request unexpectedly issued a cookie",
				)
			}
		})
	}
}
