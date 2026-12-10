package usecases

import (
	"errors"
	"testing"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

func TestSignalingICERetrievalTwoPlayersSameToken(t *testing.T) {
	uc, game, _, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	repo := new(MockSignalingRepository)
	uc.SignalingRepo = repo

	token := "AAA"
	lastSeq := int64(10)

	for _, playerID := range []int64{101, 102} {
		ctx := signalingTestSession(playerID)

		gameRepo.On("GetById", game.Id).
			Return(game, nil).Once()

		rows := []*models.Signaling{
			{
				Id:       11,
				GameId:   game.Id,
				PlayerId: playerID,
				Token:    token,
				Data:     signalingTestICE(),
			},
			{
				Id:       12,
				GameId:   game.Id,
				PlayerId: playerID,
				Token:    token,
				Data:     "",
			},
		}

		repo.On(
			"FindByPeer",
			game.Id, playerID, token, lastSeq,
		).Return(rows, nil).Once()

		got, err := uc.GetOrakkiIceCandidates(
			game.Id, token, lastSeq, ctx,
		)

		require.NoError(t, err)
		require.Len(t, got, 2)

		for i, candidate := range got {
			require.Equal(t, game.Id, candidate.Peer.GameId)
			require.Equal(t, playerID, candidate.Peer.PlayerId)
			require.Equal(t, token, candidate.Peer.Token)
			require.Equal(t, rows[i].Id, candidate.Seq)
			require.Equal(t, rows[i].Data,
				candidate.IceBase64Encoded)
		}

		ctx.AssertExpectations(t)
	}

	// Retrieval must not alter game membership.
	require.Len(t, game.Players, 1)
	require.Equal(t, int64(101), game.Players[0].Id)

	repo.AssertExpectations(t)
	repo.AssertNumberOfCalls(t, "FindByPeer", 2)
	gameRepo.AssertExpectations(t)
	msgSvc.AssertNumberOfCalls(t, "Request", 0)
	msgSvc.AssertNumberOfCalls(t, "Send", 0)
}

func TestSignalingICERetrievalRejectInvalidRows(t *testing.T) {
	valid := func() *models.Signaling {
		return &models.Signaling{
			Id:       11,
			GameId:   65,
			PlayerId: 101,
			Token:    "AAA",
			Data:     signalingTestICE(),
		}
	}

	tests := []struct {
		name      string
		rows      []*models.Signaling
		wantError string
	}{
		{
			name: "wrong player",
			rows: []*models.Signaling{
				{Id: 11, GameId: 65, PlayerId: 102, Token: "AAA"},
			},
			wantError: "ICE candidate peer mismatch",
		},
		{
			name: "wrong game",
			rows: []*models.Signaling{
				{Id: 11, GameId: 64, PlayerId: 101, Token: "AAA"},
			},
			wantError: "ICE candidate peer mismatch",
		},
		{
			name: "wrong token",
			rows: []*models.Signaling{
				{Id: 11, GameId: 65, PlayerId: 101, Token: "BBB"},
			},
			wantError: "ICE candidate peer mismatch",
		},
		{
			name: "token case mismatch",
			rows: []*models.Signaling{
				{Id: 11, GameId: 65, PlayerId: 101, Token: "aaa"},
			},
			wantError: "ICE candidate peer mismatch",
		},
		{
			name:      "nil row",
			rows:      []*models.Signaling{nil},
			wantError: "ICE candidate peer mismatch",
		},
		{
			name: "mixed valid and invalid rows",
			rows: []*models.Signaling{
				valid(),
				{Id: 12, GameId: 65, PlayerId: 102, Token: "AAA"},
			},
			wantError: "ICE candidate peer mismatch",
		},
		{
			name: "sequence equals cursor",
			rows: []*models.Signaling{
				{Id: 10, GameId: 65, PlayerId: 101, Token: "AAA"},
			},
			wantError: "invalid ICE candidate sequence",
		},
		{
			name: "sequence below cursor",
			rows: []*models.Signaling{
				{Id: 9, GameId: 65, PlayerId: 101, Token: "AAA"},
			},
			wantError: "invalid ICE candidate sequence",
		},
		{
			name: "duplicate sequence",
			rows: []*models.Signaling{
				valid(), valid(),
			},
			wantError: "invalid ICE candidate sequence",
		},
		{
			name: "decreasing sequence",
			rows: []*models.Signaling{
				{Id: 12, GameId: 65, PlayerId: 101, Token: "AAA"},
				valid(),
			},
			wantError: "invalid ICE candidate sequence",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc, game, _, gameRepo, _ :=
				newSignalingOwnershipFixture()

			repo := new(MockSignalingRepository)
			uc.SignalingRepo = repo

			ctx := signalingTestSession(101)

			gameRepo.On("GetById", game.Id).
				Return(game, nil).Once()

			repo.On(
				"FindByPeer",
				game.Id, int64(101), "AAA", int64(10),
			).Return(tt.rows, nil).Once()

			got, err := uc.GetOrakkiIceCandidates(
				game.Id, "AAA", 10, ctx,
			)

			require.EqualError(t, err, tt.wantError)

			// Never release a partially validated result.
			require.Nil(t, got)

			ctx.AssertExpectations(t)
			repo.AssertExpectations(t)
			gameRepo.AssertExpectations(t)
		})
	}
}

func TestSignalingICERetrievalRejectInvalidRequest(t *testing.T) {
	tests := []struct {
		name      string
		token     string
		lastSeq   int64
		wantError string
	}{
		{
			name:      "empty token",
			token:     "",
			lastSeq:   0,
			wantError: "missing signaling token",
		},
		{
			name:      "negative sequence",
			token:     "AAA",
			lastSeq:   -1,
			wantError: "invalid signaling sequence",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc, game, _, gameRepo, _ :=
				newSignalingOwnershipFixture()

			repo := new(MockSignalingRepository)
			uc.SignalingRepo = repo

			ctx := new(MockSessionContext)

			got, err := uc.GetOrakkiIceCandidates(
				game.Id, tt.token, tt.lastSeq, ctx,
			)

			require.EqualError(t, err, tt.wantError)
			require.Nil(t, got)

			ctx.AssertNumberOfCalls(t, "GetSession", 0)
			gameRepo.AssertNumberOfCalls(t, "GetById", 0)
			repo.AssertNumberOfCalls(t, "FindByPeer", 0)
		})
	}
}

func TestSignalingICERetrievalEmptyResult(t *testing.T) {
	uc, game, _, gameRepo, _ :=
		newSignalingOwnershipFixture()

	repo := new(MockSignalingRepository)
	uc.SignalingRepo = repo

	ctx := signalingTestSession(101)

	gameRepo.On("GetById", game.Id).
		Return(game, nil).Once()

	repo.On(
		"FindByPeer",
		game.Id, int64(101), "AAA", int64(0),
	).Return([]*models.Signaling(nil), nil).Once()

	got, err := uc.GetOrakkiIceCandidates(
		game.Id, "AAA", 0, ctx,
	)

	require.NoError(t, err)
	require.NotNil(t, got)
	require.Empty(t, got)

	ctx.AssertExpectations(t)
	repo.AssertExpectations(t)
	gameRepo.AssertExpectations(t)
}

func TestSignalingICERetrievalRepositoryFailure(t *testing.T) {
	uc, game, _, gameRepo, _ :=
		newSignalingOwnershipFixture()

	repo := new(MockSignalingRepository)
	uc.SignalingRepo = repo

	ctx := signalingTestSession(101)
	repoErr := errors.New("signaling database unavailable")

	gameRepo.On("GetById", game.Id).
		Return(game, nil).Once()

	repo.On(
		"FindByPeer",
		game.Id, int64(101), "AAA", int64(0),
	).Return([]*models.Signaling(nil), repoErr).Once()

	got, err := uc.GetOrakkiIceCandidates(
		game.Id, "AAA", 0, ctx,
	)

	require.Equal(t, repoErr, err)
	require.Nil(t, got)

	ctx.AssertExpectations(t)
	repo.AssertExpectations(t)
	gameRepo.AssertExpectations(t)
}
