package ctrls

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/domain/services"
	"github.com/oraksil/azumma/internal/domain/usecases"
	"github.com/oraksil/azumma/internal/presenter/web/ctrls/helpers"

	"github.com/stretchr/testify/require"
)

type httpICEOwnershipDriver struct {
	services.OrakkiDriver
	calls   int
	failure error
}

func (d *httpICEOwnershipDriver) ValidateOwnership(
	instanceID, ownerID string,
) error {
	d.calls++

	if d.failure != nil {
		return d.failure
	}

	if instanceID != "orakki-static" ||
		ownerID != "orakki-65" {
		return errors.New("ownership mismatch")
	}

	return nil
}

var _ services.OrakkiOwnershipValidator = (*httpICEOwnershipDriver)(nil)

type httpICEFixture struct {
	router   *gin.Engine
	game     *models.Game
	driver   *httpICEOwnershipDriver
	gameRepo *usecases.MockGameRepository
	iceRepo  *usecases.MockSignalingRepository
	msgSvc   *usecases.MockMessageService
}

func newHTTPICEFixture(t *testing.T) *httpICEFixture {
	t.Helper()
	return newHTTPICEFixtureWithRPC(t, 0)
}

func newHTTPICEFixtureWithRPC(
	t *testing.T,
	expectedRequests int,
) *httpICEFixture {
	t.Helper()

	f := &httpICEFixture{
		game: &models.Game{
			Id: 65,
			Orakki: &models.Orakki{
				Id:    "orakki-static",
				State: models.OrakkiStateReady,
			},
			Pack: &models.Pack{
				MaxPlayers: 2,
			},
			Players: []*models.Player{
				{Id: 101},
			},
		},
		driver:   &httpICEOwnershipDriver{},
		gameRepo: new(usecases.MockGameRepository),
		iceRepo:  new(usecases.MockSignalingRepository),
		msgSvc:   new(usecases.MockMessageService),
	}

	uc := &usecases.SignalingUseCase{
		ServiceConfig: &services.ServiceConfig{
			StaticOrakkiPool: "tndrcade=orakki-static",
		},
		OrakkiDriver:   f.driver,
		GameRepo:       f.gameRepo,
		SignalingRepo:  f.iceRepo,
		MessageService: f.msgSvc,
	}

	ctrl := &SignalingController{
		SignalingUseCase: uc,
	}

	f.router = gin.New()

	// Test-only key. Never use the production signing key.
	store := cookie.NewStore(
		[]byte("http-ice-regression-test-key-only"),
	)

	f.router.Use(sessions.Sessions("session", store))

	// Register the actual production controller routes.
	for _, route := range ctrl.Routes() {
		if route.Spec == "GET /api/v1/games/:game_id/signaling/ice" {
			f.router.GET(
				"/api/v1/games/:game_id/signaling/ice",
				route.Handler,
			)
		}

		if route.Spec == "POST /api/v1/games/:game_id/signaling/ice" {
			f.router.POST(
				"/api/v1/games/:game_id/signaling/ice",
				route.Handler,
			)
		}
	}

	// Synthetic login routes exist only in this test router.
	for _, playerID := range []int64{101, 102} {
		id := playerID
		path := "/test/login/101"

		if id == 102 {
			path = "/test/login/102"
		}

		f.router.POST(path, func(c *gin.Context) {
			err := helpers.NewSessionCtx(c).SetSession(
				&models.Session{
					Player: &models.Player{
						Id:   id,
						Name: "test-player",
					},
				},
			)

			require.NoError(t, err)
			c.Status(http.StatusNoContent)
		})
	}

	t.Cleanup(func() {
		f.gameRepo.AssertExpectations(t)
		f.iceRepo.AssertExpectations(t)

		f.iceRepo.AssertNumberOfCalls(t, "Save", 0)
		f.msgSvc.AssertExpectations(t)
		f.msgSvc.AssertNumberOfCalls(
			t, "Request", expectedRequests,
		)
		f.msgSvc.AssertNumberOfCalls(t, "Send", 0)

		require.Len(t, f.game.Players, 1)
		require.Equal(t, int64(101), f.game.Players[0].Id)
	})

	return f
}

func (f *httpICEFixture) login(
	t *testing.T,
	player string,
) *http.Cookie {
	t.Helper()

	req := httptest.NewRequest(
		http.MethodPost,
		"/test/login/"+player,
		nil,
	)

	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code)

	for _, c := range rec.Result().Cookies() {
		if c.Name == "session" {
			return c
		}
	}

	t.Fatal("session cookie not issued")
	return nil
}

func (f *httpICEFixture) poll(
	t *testing.T,
	path string,
	session *http.Cookie,
) string {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)

	if session != nil {
		req.AddCookie(session)
	}

	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(
		t, rec.Header().Get("Content-Type"),
		"application/json",
	)

	return rec.Body.String()
}

func TestHTTPICERejectInvalidRequests(t *testing.T) {
	tests := []struct {
		name  string
		path  string
		login bool
		want  string
	}{
		{
			name: "missing session",
			path: "/api/v1/games/65/signaling/ice?token=AAA",
			want: `{"status":"fail","data":{"code":400,"message":"invalid session"}}`,
		},
		{
			name:  "malformed game ID",
			path:  "/api/v1/games/abc/signaling/ice?token=AAA",
			login: true,
			want:  `{"status":"fail","data":{"code":400,"message":"invalid game id"}}`,
		},
		{
			name:  "game ID overflow",
			path:  "/api/v1/games/9223372036854775808/signaling/ice?token=AAA",
			login: true,
			want:  `{"status":"fail","data":{"code":400,"message":"invalid game id"}}`,
		},
		{
			name:  "malformed sequence",
			path:  "/api/v1/games/65/signaling/ice?token=AAA&last_seq=abc",
			login: true,
			want:  `{"status":"fail","data":{"code":400,"message":"invalid signaling query"}}`,
		},
		{
			name:  "sequence overflow",
			path:  "/api/v1/games/65/signaling/ice?token=AAA&last_seq=9223372036854775808",
			login: true,
			want:  `{"status":"fail","data":{"code":400,"message":"invalid signaling query"}}`,
		},
		{
			name:  "empty token",
			path:  "/api/v1/games/65/signaling/ice?token=&last_seq=0",
			login: true,
			want:  `{"status":"success","data":[]}`,
		},
		{
			name:  "negative sequence",
			path:  "/api/v1/games/65/signaling/ice?token=AAA&last_seq=-1",
			login: true,
			want:  `{"status":"success","data":[]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newHTTPICEFixture(t)

			var session *http.Cookie

			if tt.login {
				session = f.login(t, "101")
			}

			got := f.poll(t, tt.path, session)

			require.JSONEq(t, tt.want, got)

			f.gameRepo.AssertNumberOfCalls(t, "GetById", 0)
			f.iceRepo.AssertNumberOfCalls(t, "FindByPeer", 0)
			require.Zero(t, f.driver.calls)
		})
	}
}

func TestHTTPICEPeerIsolationAndSequence(t *testing.T) {
	f := newHTTPICEFixture(t)

	player101 := f.login(t, "101")
	player102 := f.login(t, "102")

	f.gameRepo.On("GetById", int64(65)).
		Return(f.game, nil).Times(4)

	f.iceRepo.On(
		"FindByPeer", int64(65), int64(101),
		"AAA", int64(0),
	).Return([]*models.Signaling{
		{
			Id: 1, GameId: 65, PlayerId: 101,
			Token: "AAA", Data: "candidate-A",
		},
		{
			Id: 6, GameId: 65, PlayerId: 101,
			Token: "AAA", Data: "candidate-F",
		},
		{
			Id: 7, GameId: 65, PlayerId: 101,
			Token: "AAA", Data: "",
		},
	}, nil).Once()

	f.iceRepo.On(
		"FindByPeer", int64(65), int64(102),
		"AAA", int64(0),
	).Return([]*models.Signaling{
		{
			Id: 2, GameId: 65, PlayerId: 102,
			Token: "AAA", Data: "candidate-B",
		},
	}, nil).Once()

	f.iceRepo.On(
		"FindByPeer", int64(65), int64(101),
		"AAA", int64(1),
	).Return([]*models.Signaling{
		{
			Id: 6, GameId: 65, PlayerId: 101,
			Token: "AAA", Data: "candidate-F",
		},
		{
			Id: 7, GameId: 65, PlayerId: 101,
			Token: "AAA", Data: "",
		},
	}, nil).Once()

	f.iceRepo.On(
		"FindByPeer", int64(65), int64(101),
		"AAA", int64(7),
	).Return([]*models.Signaling{}, nil).Once()

	path := "/api/v1/games/65/signaling/ice?token=AAA"

	require.JSONEq(t, `{
        "status":"success",
        "data":[
            {"token":"AAA","encoded":"candidate-A","seq":1},
            {"token":"AAA","encoded":"candidate-F","seq":6},
            {"token":"AAA","encoded":"","seq":7}
        ]
    }`, f.poll(t, path+"&last_seq=0", player101))

	require.JSONEq(t, `{
        "status":"success",
        "data":[
            {"token":"AAA","encoded":"candidate-B","seq":2}
        ]
    }`, f.poll(t, path+"&last_seq=0", player102))

	require.JSONEq(t, `{
        "status":"success",
        "data":[
            {"token":"AAA","encoded":"candidate-F","seq":6},
            {"token":"AAA","encoded":"","seq":7}
        ]
    }`, f.poll(t, path+"&last_seq=1", player101))

	require.JSONEq(t, `{
        "status":"success",
        "data":[]
    }`, f.poll(t, path+"&last_seq=7", player101))

	require.Equal(t, 4, f.driver.calls)
	f.iceRepo.AssertNumberOfCalls(t, "FindByPeer", 4)
}
