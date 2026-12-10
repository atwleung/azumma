package usecases

import (
	"errors"
	"testing"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

func TestSignalingICERetrievalRejectHistoricalGame(t *testing.T) {
	uc, game, _, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	repo := new(MockSignalingRepository)
	uc.SignalingRepo = repo

	// The emulator belongs to game 65,
	// not the historical game 64.
	game.Id = 64

	ctx := signalingTestSession(101)

	gameRepo.On("GetById", int64(64)).
		Return(game, nil).Once()

	got, err := uc.GetOrakkiIceCandidates(
		64, "AAA", 0, ctx,
	)

	require.Error(t, err)
	require.Nil(t, got)

	ctx.AssertExpectations(t)
	gameRepo.AssertExpectations(t)

	repo.AssertNumberOfCalls(t, "FindByPeer", 0)
	msgSvc.AssertNumberOfCalls(t, "Request", 0)
	msgSvc.AssertNumberOfCalls(t, "Send", 0)
}

func TestSignalingICERetrievalRejectInvalidSession(t *testing.T) {
	t.Run("nil session context", func(t *testing.T) {
		uc, game, _, gameRepo, _ :=
			newSignalingOwnershipFixture()

		repo := new(MockSignalingRepository)
		uc.SignalingRepo = repo

		got, err := uc.GetOrakkiIceCandidates(
			game.Id, "AAA", 0, nil,
		)

		require.Error(t, err)
		require.Nil(t, got)

		gameRepo.AssertNumberOfCalls(t, "GetById", 0)
		repo.AssertNumberOfCalls(t, "FindByPeer", 0)
	})

	tests := []struct {
		name       string
		session    *models.Session
		sessionErr error
	}{
		{
			name:       "session lookup failure",
			sessionErr: errors.New("session unavailable"),
		},
		{
			name: "nil session",
		},
		{
			name:    "nil player",
			session: &models.Session{},
		},
		{
			name: "zero player ID",
			session: &models.Session{
				Player: &models.Player{Id: 0},
			},
		},
		{
			name: "negative player ID",
			session: &models.Session{
				Player: &models.Player{Id: -1},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc, game, _, gameRepo, _ :=
				newSignalingOwnershipFixture()

			repo := new(MockSignalingRepository)
			uc.SignalingRepo = repo

			ctx := new(MockSessionContext)

			ctx.On("GetSession").
				Return(tt.session, tt.sessionErr).Once()

			got, err := uc.GetOrakkiIceCandidates(
				game.Id, "AAA", 0, ctx,
			)

			require.Error(t, err)
			require.Nil(t, got)

			ctx.AssertExpectations(t)
			gameRepo.AssertNumberOfCalls(t, "GetById", 0)
			repo.AssertNumberOfCalls(t, "FindByPeer", 0)
		})
	}
}

func TestSignalingICERetrievalRejectGameLookupFailure(t *testing.T) {
	uc, game, _, gameRepo, _ :=
		newSignalingOwnershipFixture()

	repo := new(MockSignalingRepository)
	uc.SignalingRepo = repo

	ctx := signalingTestSession(101)

	gameRepo.On("GetById", game.Id).
		Return(
			(*models.Game)(nil),
			errors.New("game database unavailable"),
		).Once()

	got, err := uc.GetOrakkiIceCandidates(
		game.Id, "AAA", 0, ctx,
	)

	require.Error(t, err)
	require.Nil(t, got)

	ctx.AssertExpectations(t)
	gameRepo.AssertExpectations(t)
	repo.AssertNumberOfCalls(t, "FindByPeer", 0)
}

func TestSignalingICERetrievalSamePlayerDifferentGames(t *testing.T) {
	for _, gameID := range []int64{65, 66} {
		uc, game, driver, gameRepo, _ :=
			newSignalingOwnershipFixture()

		game.Id = gameID

		if gameID == 66 {
			driver.ownerID = "orakki-66"
		}

		repo := new(MockSignalingRepository)
		uc.SignalingRepo = repo

		ctx := signalingTestSession(101)

		gameRepo.On("GetById", gameID).
			Return(game, nil).Once()

		rows := []*models.Signaling{
			{
				Id:       gameID + 100,
				GameId:   gameID,
				PlayerId: 101,
				Token:    "AAA",
				Data:     signalingTestICE(),
			},
		}

		repo.On(
			"FindByPeer",
			gameID, int64(101), "AAA", int64(0),
		).Return(rows, nil).Once()

		got, err := uc.GetOrakkiIceCandidates(
			gameID, "AAA", 0, ctx,
		)

		require.NoError(t, err)
		require.Len(t, got, 1)
		require.Equal(t, gameID, got[0].Peer.GameId)
		require.Equal(t, int64(101), got[0].Peer.PlayerId)
		require.Equal(t, "AAA", got[0].Peer.Token)
		require.Equal(t, rows[0].Id, got[0].Seq)

		ctx.AssertExpectations(t)
		gameRepo.AssertExpectations(t)
		repo.AssertExpectations(t)
		repo.AssertNumberOfCalls(t, "FindByPeer", 1)
	}
}
