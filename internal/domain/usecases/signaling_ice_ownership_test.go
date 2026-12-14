package usecases

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/domain/services"
	"github.com/stretchr/testify/require"
)

func signalingTestICE() string {
	return base64.StdEncoding.EncodeToString([]byte(
		`{"candidate":"candidate:1 1 UDP 2122260223 192.0.2.1 5000 typ host","sdpMid":"0","sdpMLineIndex":0}`,
	))
}

func TestSignalingICEOwnershipTwoPlayers(t *testing.T) {
	uc, game, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	signalingRepo := new(MockSignalingRepository)
	uc.SignalingRepo = signalingRepo

	peers := []models.PeerInfo{
		{GameId: 65, PlayerId: 101, Token: "AAA"},
		{GameId: 65, PlayerId: 102, Token: "BBB"},
	}

	for _, peer := range peers {
		for _, payload := range []string{
			signalingTestICE(),
			"",
		} {
			candidate := models.IceCandidate{
				Peer:             peer,
				IceBase64Encoded: payload,
			}

			// Browser -> Orakki.
			gameRepo.On("GetById", int64(65)).
				Return(game, nil).Once()

			msgSvc.On(
				"Request",
				"orakki-static",
				models.MsgRemoteIceCandidate,
				candidate,
				5*time.Second,
			).Return(successfulICEAck(t, peer), nil).Once()

			ctx := signalingTestSession(peer.PlayerId)

			require.NoError(t, uc.OnPlayerIceCandidate(
				peer.GameId,
				peer.Token,
				payload,
				ctx,
			))

			ctx.AssertExpectations(t)

			// Orakki -> signaling repository.
			gameRepo.On("GetById", int64(65)).
				Return(game, nil).Once()

			expected := &models.Signaling{
				Token:    peer.Token,
				GameId:   peer.GameId,
				PlayerId: peer.PlayerId,
				Data:     payload,
			}

			signalingRepo.On("Save", expected).
				Return(expected, nil).Once()

			require.NoError(t,
				uc.OnOrakkiIceCandidate(candidate),
			)
		}
	}

	require.Equal(t, 8, driver.calls)

	msgSvc.AssertNumberOfCalls(t, "Request", 4)
	signalingRepo.AssertNumberOfCalls(t, "Save", 4)

	// ICE negotiation must not change membership.
	require.Len(t, game.Players, 1)
	require.Equal(t, int64(101), game.Players[0].Id)

	gameRepo.AssertExpectations(t)
	msgSvc.AssertExpectations(t)
	signalingRepo.AssertExpectations(t)
}

func TestSignalingICEOwnershipRejectHistoricalGame(t *testing.T) {
	uc, game, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	signalingRepo := new(MockSignalingRepository)
	uc.SignalingRepo = signalingRepo

	game.Id = 64

	gameRepo.On("GetById", int64(64)).
		Return(game, nil).Twice()

	ctx := signalingTestSession(101)

	err := uc.OnPlayerIceCandidate(
		64, "OLD", signalingTestICE(), ctx,
	)
	require.EqualError(t, err, "ownership mismatch")

	err = uc.OnOrakkiIceCandidate(models.IceCandidate{
		Peer: models.PeerInfo{
			GameId:   64,
			PlayerId: 101,
			Token:    "OLD",
		},
		IceBase64Encoded: signalingTestICE(),
	})
	require.EqualError(t, err, "ownership mismatch")

	require.Equal(t, 2, driver.calls)
	msgSvc.AssertNumberOfCalls(t, "Request", 0)
	signalingRepo.AssertNumberOfCalls(t, "Save", 0)

	ctx.AssertExpectations(t)
	gameRepo.AssertExpectations(t)
}

func TestSignalingICEOwnershipRejectUnavailableStore(t *testing.T) {
	uc, game, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	signalingRepo := new(MockSignalingRepository)
	uc.SignalingRepo = signalingRepo

	driver.failure = errors.New("database unavailable")

	gameRepo.On("GetById", int64(65)).
		Return(game, nil).Twice()

	ctx := signalingTestSession(101)

	err := uc.OnPlayerIceCandidate(
		65, "AAA", signalingTestICE(), ctx,
	)
	require.Equal(t, driver.failure, err)

	err = uc.OnOrakkiIceCandidate(models.IceCandidate{
		Peer: models.PeerInfo{
			GameId:   65,
			PlayerId: 101,
			Token:    "AAA",
		},
		IceBase64Encoded: signalingTestICE(),
	})
	require.Equal(t, driver.failure, err)

	require.Equal(t, 2, driver.calls)
	msgSvc.AssertNumberOfCalls(t, "Request", 0)
	signalingRepo.AssertNumberOfCalls(t, "Save", 0)

	ctx.AssertExpectations(t)
	gameRepo.AssertExpectations(t)
}

func TestSignalingICEOwnershipRejectInvalidPeer(t *testing.T) {
	uc, _, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	signalingRepo := new(MockSignalingRepository)
	uc.SignalingRepo = signalingRepo

	ctx := new(MockSessionContext)

	require.EqualError(t,
		uc.OnPlayerIceCandidate(
			65, "", signalingTestICE(), ctx,
		),
		"missing signaling token",
	)

	ctx.AssertNumberOfCalls(t, "GetSession", 0)

	require.EqualError(t,
		uc.OnOrakkiIceCandidate(models.IceCandidate{
			Peer: models.PeerInfo{
				GameId:   65,
				PlayerId: 101,
			},
		}),
		"missing signaling token",
	)

	for _, playerID := range []int64{0, -1} {
		require.EqualError(t,
			uc.OnOrakkiIceCandidate(models.IceCandidate{
				Peer: models.PeerInfo{
					GameId:   65,
					PlayerId: playerID,
					Token:    "AAA",
				},
			}),
			"invalid signaling player",
		)
	}

	require.Zero(t, driver.calls)
	gameRepo.AssertNumberOfCalls(t, "GetById", 0)
	msgSvc.AssertNumberOfCalls(t, "Request", 0)
	signalingRepo.AssertNumberOfCalls(t, "Save", 0)
}

func TestSignalingOwnershipRejectInvalidSession(t *testing.T) {
	sessionError := errors.New("session unavailable")

	cases := []struct {
		name           string
		missingContext bool
		session        *models.Session
		sessionErr     error
		expected       string
	}{
		{
			name:           "missing context",
			missingContext: true,
			expected:       "missing signaling session",
		},
		{
			name:       "session error",
			sessionErr: sessionError,
			expected:   "session unavailable",
		},
		{
			name:     "nil session",
			expected: "invalid signaling player",
		},
		{
			name:     "nil player",
			session:  &models.Session{},
			expected: "invalid signaling player",
		},
		{
			name: "zero player ID",
			session: &models.Session{
				Player: &models.Player{Id: 0},
			},
			expected: "invalid signaling player",
		},
		{
			name: "negative player ID",
			session: &models.Session{
				Player: &models.Player{Id: -1},
			},
			expected: "invalid signaling player",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			uc, _, driver, gameRepo, msgSvc :=
				newSignalingOwnershipFixture()

			var ctx services.SessionContext
			mockCtx := new(MockSessionContext)

			if !tc.missingContext {
				mockCtx.On("GetSession").
					Return(tc.session, tc.sessionErr).Twice()
				ctx = mockCtx
			}

			// SDP and ICE must both reject invalid sessions.
			answer, err := uc.NewOffer(
				65, "AAA", signalingTestOffer(), ctx,
			)
			require.EqualError(t, err, tc.expected)
			require.Nil(t, answer)

			err = uc.OnPlayerIceCandidate(
				65, "AAA", signalingTestICE(), ctx,
			)
			require.EqualError(t, err, tc.expected)

			require.Zero(t, driver.calls)
			gameRepo.AssertNumberOfCalls(t, "GetById", 0)
			msgSvc.AssertNumberOfCalls(t, "Request", 0)

			mockCtx.AssertExpectations(t)
		})
	}
}

func TestSignalingOwnershipRejectGameRepositoryFailure(t *testing.T) {
	uc, _, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	signalingRepo := new(MockSignalingRepository)
	uc.SignalingRepo = signalingRepo

	repoError := errors.New("game repository unavailable")

	gameRepo.On("GetById", int64(65)).
		Return((*models.Game)(nil), repoError).Times(3)

	sdpCtx := signalingTestSession(101)
	iceCtx := signalingTestSession(101)

	answer, err := uc.NewOffer(
		65, "AAA", signalingTestOffer(), sdpCtx,
	)
	require.Equal(t, repoError, err)
	require.Nil(t, answer)

	err = uc.OnPlayerIceCandidate(
		65, "AAA", signalingTestICE(), iceCtx,
	)
	require.Equal(t, repoError, err)

	err = uc.OnOrakkiIceCandidate(models.IceCandidate{
		Peer: models.PeerInfo{
			GameId:   65,
			PlayerId: 101,
			Token:    "AAA",
		},
		IceBase64Encoded: signalingTestICE(),
	})
	require.Equal(t, repoError, err)

	require.Zero(t, driver.calls)
	msgSvc.AssertNumberOfCalls(t, "Request", 0)
	signalingRepo.AssertNumberOfCalls(t, "Save", 0)

	sdpCtx.AssertExpectations(t)
	iceCtx.AssertExpectations(t)
	gameRepo.AssertExpectations(t)
}

func TestSignalingICEOwnershipPropagateSideEffectErrors(t *testing.T) {
	uc, game, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	signalingRepo := new(MockSignalingRepository)
	uc.SignalingRepo = signalingRepo

	candidate := models.IceCandidate{
		Peer: models.PeerInfo{
			GameId:   65,
			PlayerId: 101,
			Token:    "AAA",
		},
		IceBase64Encoded: signalingTestICE(),
	}

	gameRepo.On("GetById", int64(65)).
		Return(game, nil).Twice()

	rpcError := errors.New("ICE RPC failed")

	msgSvc.On(
		"Request",
		"orakki-static",
		models.MsgRemoteIceCandidate,
		candidate,
		5*time.Second,
	).Return(nil, rpcError).Once()

	ctx := signalingTestSession(101)

	err := uc.OnPlayerIceCandidate(
		65, "AAA", candidate.IceBase64Encoded, ctx,
	)
	require.Equal(t, rpcError, err)

	saveError := errors.New("ICE persistence failed")

	expected := &models.Signaling{
		Token:    "AAA",
		GameId:   65,
		PlayerId: 101,
		Data:     candidate.IceBase64Encoded,
	}

	signalingRepo.On("Save", expected).
		Return((*models.Signaling)(nil), saveError).Once()

	err = uc.OnOrakkiIceCandidate(candidate)
	require.Equal(t, saveError, err)

	require.Equal(t, 2, driver.calls)

	ctx.AssertExpectations(t)
	gameRepo.AssertExpectations(t)
	msgSvc.AssertExpectations(t)
	signalingRepo.AssertExpectations(t)
}
