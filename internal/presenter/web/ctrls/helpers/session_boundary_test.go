package helpers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/oraksil/azumma/internal/domain/models"
)

func TestGinSessionContextWriteBoundary(t *testing.T) {
	tests := []struct {
		name    string
		session *models.Session
		wantErr bool
	}{
		{
			name: "valid session",
			session: &models.Session{
				Player: &models.Player{
					Id:   101,
					Name: "Alex",
				},
			},
		},
		{
			name:    "nil session",
			wantErr: true,
		},
		{
			name:    "nil player",
			session: &models.Session{},
			wantErr: true,
		},
		{
			name: "zero player ID",
			session: &models.Session{
				Player: &models.Player{
					Id:   0,
					Name: "Alex",
				},
			},
			wantErr: true,
		},
		{
			name: "negative player ID",
			session: &models.Session{
				Player: &models.Player{
					Id:   -1,
					Name: "Alex",
				},
			},
			wantErr: true,
		},
		{
			name: "empty nickname compatibility",
			session: &models.Session{
				Player: &models.Player{
					Id:   102,
					Name: "",
				},
			},
		},
		{
			name: "unicode nickname",
			session: &models.Session{
				Player: &models.Player{
					Id:   103,
					Name: "玩家",
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := gin.New()

			// Synthetic test-only keys.
			store := cookie.NewStore(
				bytes.Repeat([]byte{0x41}, 32),
				bytes.Repeat([]byte{0x42}, 32),
			)

			router.Use(
				sessions.Sessions("session", store),
			)

			router.POST("/session", func(c *gin.Context) {
				ctx := NewSessionCtx(c)

				err := ctx.SetSession(tt.session)

				if err != nil {
					c.Status(http.StatusBadRequest)
					return
				}

				c.Status(http.StatusOK)
			})

			router.GET("/session", func(c *gin.Context) {
				ctx := NewSessionCtx(c)

				session, err := ctx.GetSession()

				if err != nil {
					c.Status(http.StatusUnauthorized)
					return
				}

				if tt.session == nil ||
					tt.session.Player == nil {
					t.Error("unexpected readable session")
					c.Status(http.StatusInternalServerError)
					return
				}

				if session.Player.Id != tt.session.Player.Id ||
					session.Player.Name != tt.session.Player.Name {
					t.Error("session identity changed")
					c.Status(http.StatusInternalServerError)
					return
				}

				c.Status(http.StatusOK)
			})

			defer func() {
				if recovered := recover(); recovered != nil {
					t.Errorf(
						"SetSession must not panic: %v",
						recovered,
					)
				}
			}()

			request := httptest.NewRequest(
				http.MethodPost,
				"/session",
				nil,
			)

			response := httptest.NewRecorder()

			router.ServeHTTP(response, request)

			cookies := response.Result().Cookies()

			if tt.wantErr {
				if response.Code != http.StatusBadRequest {
					t.Errorf(
						"expected rejection, got HTTP %d",
						response.Code,
					)
				}

				if len(response.Header().Values("Set-Cookie")) != 0 {
					t.Error(
						"invalid identity generated cookie",
					)
				}

				return
			}

			if response.Code != http.StatusOK {
				t.Fatalf(
					"expected success, got HTTP %d",
					response.Code,
				)
			}

			if len(cookies) != 1 {
				t.Fatalf(
					"expected one session cookie, got %d",
					len(cookies),
				)
			}

			if cookies[0].Name != "session" ||
				cookies[0].Value == "" {
				t.Fatal("invalid session cookie")
			}

			// Verify the cookie on a separate HTTP request.
			readRequest := httptest.NewRequest(
				http.MethodGet,
				"/session",
				nil,
			)

			readRequest.AddCookie(cookies[0])

			readResponse := httptest.NewRecorder()

			router.ServeHTTP(
				readResponse,
				readRequest,
			)

			if readResponse.Code != http.StatusOK {
				t.Errorf(
					"session round trip failed: HTTP %d",
					readResponse.Code,
				)
			}
		})
	}
}
