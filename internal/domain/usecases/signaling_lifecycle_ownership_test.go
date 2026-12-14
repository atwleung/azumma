package usecases

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

func TestSignalingLifecycleOwnershipChange(t *testing.T) {
	uc, game, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	repo := &lifecycleSignalingRepository{}
	uc.SignalingRepo = repo

	peer := models.PeerInfo{
		GameId:   65,
		PlayerId: 101,
		Token:    "AAA",
	}

	offer := signalingTestOffer()

	gameRepo.On("GetById", int64(65)).
		Return(game, nil).Times(8)

	// Phase 1: establish an authorized signaling lifecycle.
	expectedAnswer := models.SdpInfo{
		Peer: peer,
		SdpBase64Encoded: base64.StdEncoding.EncodeToString(
			[]byte(`{"type":"answer","sdp":"test-answer"}`),
		),
	}

	response, err := json.Marshal(expectedAnswer)
	require.NoError(t, err)

	msgSvc.On(
		"Request",
		"orakki-static",
		models.MsgSetupWithNewOffer,
		models.SdpInfo{
			Peer:             peer,
			SdpBase64Encoded: offer,
		},
		10*time.Second,
	).Return(response, nil).Once()

	ctx := signalingTestSession(peer.PlayerId)

	answer, err := uc.NewOffer(
		peer.GameId, peer.Token, offer, ctx,
	)

	require.NoError(t, err)
	require.NotNil(t, answer)
	require.Equal(t, expectedAnswer, *answer)

	ctx.AssertExpectations(t)

	payload := base64.StdEncoding.EncodeToString(
		[]byte(`{"candidate":"synthetic-player-ice"}`),
	)

	msgSvc.On(
		"Request",
		"orakki-static",
		models.MsgRemoteIceCandidate,
		models.IceCandidate{
			Peer:             peer,
			IceBase64Encoded: payload,
		},
		5*time.Second,
	).Return(successfulICEAck(t, peer), nil).Once()

	ctx = signalingTestSession(peer.PlayerId)

	require.NoError(t,
		uc.OnPlayerIceCandidate(
			peer.GameId, peer.Token, payload, ctx,
		),
	)

	ctx.AssertExpectations(t)

	require.NoError(t,
		uc.OnOrakkiIceCandidate(models.IceCandidate{
			Peer:             peer,
			IceBase64Encoded: "authorized-candidate",
		}),
	)

	require.Equal(t, 1, repo.count())

	ctx = signalingTestSession(peer.PlayerId)

	candidates, err := uc.GetOrakkiIceCandidates(
		peer.GameId, peer.Token, 0, ctx,
	)

	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, peer, candidates[0].Peer)
	require.Equal(t, int64(1), candidates[0].Seq)
	require.Equal(t,
		"authorized-candidate",
		candidates[0].IceBase64Encoded,
	)

	ctx.AssertExpectations(t)

	require.Equal(t, 4, driver.calls)

	t.Log("Phase 1: authorized lifecycle established")

	// Phase 2: simulate emulator ownership reassignment.
	driver.ownerID = "orakki-66"

	t.Log("Phase 2: emulator ownership changed to orakki-66")

	// Phase 3: reject a new SDP offer from the former owner.
	ctx = signalingTestSession(peer.PlayerId)

	answer, err = uc.NewOffer(
		peer.GameId, peer.Token, offer, ctx,
	)

	require.EqualError(t, err, "ownership mismatch")
	require.Nil(t, answer)

	ctx.AssertExpectations(t)

	t.Log("Former owner SDP rejected")

	// Phase 4: reject player ICE submission.
	ctx = signalingTestSession(peer.PlayerId)

	err = uc.OnPlayerIceCandidate(
		peer.GameId, peer.Token, payload, ctx,
	)

	require.EqualError(t, err, "ownership mismatch")

	ctx.AssertExpectations(t)

	t.Log("Former owner player ICE rejected")

	// Phase 5: reject emulator ICE for the historical game.
	err = uc.OnOrakkiIceCandidate(models.IceCandidate{
		Peer:             peer,
		IceBase64Encoded: "unauthorized-candidate",
	})

	require.EqualError(t, err, "ownership mismatch")
	require.Equal(t, 1, repo.count())

	t.Log("Historical game emulator ICE rejected")

	// Phase 6: reject retrieval of previously stored ICE.
	ctx = signalingTestSession(peer.PlayerId)

	candidates, err = uc.GetOrakkiIceCandidates(
		peer.GameId, peer.Token, 0, ctx,
	)

	require.EqualError(t, err, "ownership mismatch")
	require.Nil(t, candidates)

	ctx.AssertExpectations(t)

	t.Log("Previously stored ICE not disclosed")

	// Final invariants.
	require.Equal(t, 8, driver.calls)
	require.Equal(t, 1, repo.count())

	require.Len(t, game.Players, 1)
	require.Equal(t, int64(101), game.Players[0].Id)

	gameRepo.AssertExpectations(t)
	gameRepo.AssertNumberOfCalls(t, "GetById", 8)

	msgSvc.AssertExpectations(t)
	msgSvc.AssertNumberOfCalls(t, "Request", 2)
	msgSvc.AssertNumberOfCalls(t, "Send", 0)

	t.Log("Ownership change lifecycle passed")
}
