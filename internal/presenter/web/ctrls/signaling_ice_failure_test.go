package ctrls

import (
	"errors"
	"testing"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

func TestHTTPICERejectHistoricalGame(t *testing.T) {
	f := newHTTPICEFixture(t)
	session := f.login(t, "101")

	historicalGame := *f.game
	historicalGame.Id = 64

	f.gameRepo.On("GetById", int64(64)).
		Return(&historicalGame, nil).Once()

	got := f.poll(t,
		"/api/v1/games/64/signaling/ice?token=AAA&last_seq=0",
		session,
	)

	require.JSONEq(t,
		`{"status":"success","data":[]}`, got)

	require.Equal(t, 1, f.driver.calls)
	f.iceRepo.AssertNumberOfCalls(t, "FindByPeer", 0)
}

func TestHTTPICERejectUnavailableReservationStore(t *testing.T) {
	f := newHTTPICEFixture(t)
	session := f.login(t, "101")

	f.driver.failure = errors.New(
		"reservation database unavailable",
	)

	f.gameRepo.On("GetById", int64(65)).
		Return(f.game, nil).Once()

	got := f.poll(t,
		"/api/v1/games/65/signaling/ice?token=AAA&last_seq=0",
		session,
	)

	require.JSONEq(t,
		`{"status":"success","data":[]}`, got)

	require.Equal(t, 1, f.driver.calls)
	f.iceRepo.AssertNumberOfCalls(t, "FindByPeer", 0)
}

func TestHTTPICEGameRepositoryFailure(t *testing.T) {
	f := newHTTPICEFixture(t)
	session := f.login(t, "101")

	f.gameRepo.On("GetById", int64(65)).
		Return(
			(*models.Game)(nil),
			errors.New("game database unavailable"),
		).Once()

	got := f.poll(t,
		"/api/v1/games/65/signaling/ice?token=AAA&last_seq=0",
		session,
	)

	require.JSONEq(t,
		`{"status":"success","data":[]}`, got)

	require.Zero(t, f.driver.calls)
	f.iceRepo.AssertNumberOfCalls(t, "FindByPeer", 0)
}

func TestHTTPICESignalingRepositoryFailure(t *testing.T) {
	f := newHTTPICEFixture(t)
	session := f.login(t, "101")

	f.gameRepo.On("GetById", int64(65)).
		Return(f.game, nil).Once()

	f.iceRepo.On(
		"FindByPeer",
		int64(65), int64(101), "AAA", int64(0),
	).Return(
		[]*models.Signaling(nil),
		errors.New("signaling database unavailable"),
	).Once()

	got := f.poll(t,
		"/api/v1/games/65/signaling/ice?token=AAA&last_seq=0",
		session,
	)

	require.JSONEq(t,
		`{"status":"success","data":[]}`, got)

	require.Equal(t, 1, f.driver.calls)
	f.iceRepo.AssertNumberOfCalls(t, "FindByPeer", 1)
}

func TestHTTPICERejectMixedRepositoryResults(t *testing.T) {
	tests := []struct {
		name string
		row  *models.Signaling
	}{
		{
			name: "wrong player",
			row: &models.Signaling{
				Id: 12, GameId: 65, PlayerId: 102,
				Token: "AAA", Data: "other-player",
			},
		},
		{
			name: "wrong game",
			row: &models.Signaling{
				Id: 12, GameId: 64, PlayerId: 101,
				Token: "AAA", Data: "other-game",
			},
		},
		{
			name: "wrong token",
			row: &models.Signaling{
				Id: 12, GameId: 65, PlayerId: 101,
				Token: "BBB", Data: "other-token",
			},
		},
		{
			name: "duplicate sequence",
			row: &models.Signaling{
				Id: 11, GameId: 65, PlayerId: 101,
				Token: "AAA", Data: "duplicate",
			},
		},
		{
			name: "decreasing sequence",
			row: &models.Signaling{
				Id: 10, GameId: 65, PlayerId: 101,
				Token: "AAA", Data: "old-candidate",
			},
		},
		{
			name: "nil row",
			row:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newHTTPICEFixture(t)
			session := f.login(t, "101")

			f.gameRepo.On("GetById", int64(65)).
				Return(f.game, nil).Once()

			f.iceRepo.On(
				"FindByPeer",
				int64(65), int64(101), "AAA", int64(10),
			).Return([]*models.Signaling{
				{
					Id:       11,
					GameId:   65,
					PlayerId: 101,
					Token:    "AAA",
					Data:     "valid-candidate",
				},
				tt.row,
			}, nil).Once()

			got := f.poll(t,
				"/api/v1/games/65/signaling/ice?token=AAA&last_seq=10",
				session,
			)

			// Reject the entire result, including the
			// otherwise valid first candidate.
			require.JSONEq(t,
				`{"status":"success","data":[]}`, got)

			require.Equal(t, 1, f.driver.calls)
			f.iceRepo.AssertNumberOfCalls(t, "FindByPeer", 1)
		})
	}
}
