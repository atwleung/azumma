package usecases

import (
	"encoding/base64"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

type lifecycleSignalingRepository struct {
	mu     sync.Mutex
	nextID int64
	rows   []models.Signaling
}

var _ models.SignalingRepository = (*lifecycleSignalingRepository)(nil)

func (r *lifecycleSignalingRepository) Save(
	signaling *models.Signaling,
) (*models.Signaling, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.nextID++

	row := *signaling
	row.Id = r.nextID

	r.rows = append(r.rows, row)

	return &row, nil
}

func (r *lifecycleSignalingRepository) FindByPeer(
	gameID, playerID int64,
	token string,
	sinceID int64,
) ([]*models.Signaling, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := make([]*models.Signaling, 0)

	for _, row := range r.rows {
		if row.GameId == gameID &&
			row.PlayerId == playerID &&
			row.Token == token &&
			row.Id > sinceID {

			copied := row
			result = append(result, &copied)
		}
	}

	return result, nil
}

func (r *lifecycleSignalingRepository) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.rows)
}

func TestSignalingCombinedLifecycle(t *testing.T) {
	uc, game, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	repo := &lifecycleSignalingRepository{}
	uc.SignalingRepo = repo

	peer101 := models.PeerInfo{
		GameId: 65, PlayerId: 101, Token: "AAA",
	}

	peer102 := models.PeerInfo{
		GameId: 65, PlayerId: 102, Token: "AAA",
	}

	offer := signalingTestOffer()

	// Every authorized operation must retrieve game 65.
	gameRepo.On("GetById", int64(65)).
		Return(game, nil).Times(16)

	// Phase 1: SDP negotiation for both players.
	for _, peer := range []models.PeerInfo{
		peer101, peer102,
	} {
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
	}

	t.Log("Phase 1: both SDP negotiations passed")

	// Phase 2: forward player ICE candidates.
	for _, peer := range []models.PeerInfo{
		peer101, peer102,
	} {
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

		ctx := signalingTestSession(peer.PlayerId)

		err := uc.OnPlayerIceCandidate(
			peer.GameId, peer.Token, payload, ctx,
		)

		require.NoError(t, err)
		ctx.AssertExpectations(t)
	}

	require.Zero(t, repo.count())

	t.Log("Phase 2: both player ICE submissions passed")

	// Helper: poll using the authenticated player identity.
	poll := func(
		peer models.PeerInfo,
		cursor int64,
	) []*models.IceCandidate {
		t.Helper()

		ctx := signalingTestSession(peer.PlayerId)

		result, err := uc.GetOrakkiIceCandidates(
			peer.GameId, peer.Token, cursor, ctx,
		)

		require.NoError(t, err)
		require.NotNil(t, result)

		ctx.AssertExpectations(t)

		return result
	}

	// Helper: simulate an incoming emulator ICE event.
	receive := func(peer models.PeerInfo, payload string) {
		t.Helper()

		err := uc.OnOrakkiIceCandidate(
			models.IceCandidate{
				Peer:             peer,
				IceBase64Encoded: payload,
			},
		)

		require.NoError(t, err)
	}

	// Helper: check the complete returned candidate.
	check := func(
		candidate *models.IceCandidate,
		peer models.PeerInfo,
		seq int64,
		payload string,
	) {
		t.Helper()

		require.NotNil(t, candidate)
		require.Equal(t, peer, candidate.Peer)
		require.Equal(t, seq, candidate.Seq)
		require.Equal(t, payload, candidate.IceBase64Encoded)
	}

	// Phase 3: poll before the emulator produces candidates.
	require.Empty(t, poll(peer101, 0))

	t.Log("Phase 3: initial empty polling passed")

	// Phase 4: interleave emulator ICE events.
	receive(peer101, "candidate-A") // ID 1
	receive(peer102, "candidate-B") // ID 2

	first101 := poll(peer101, 0)
	require.Len(t, first101, 1)
	check(first101[0], peer101, 1, "candidate-A")

	first102 := poll(peer102, 0)
	require.Len(t, first102, 1)
	check(first102[0], peer102, 2, "candidate-B")

	cursor101 := first101[0].Seq
	cursor102 := first102[0].Seq

	receive(peer101, "candidate-C") // ID 3
	receive(peer102, "")            // ID 4
	receive(peer101, "")            // ID 5

	require.Equal(t, 5, repo.count())

	t.Log("Phase 4: five interleaved emulator ICE events saved")

	// Phase 5: incremental polling using actual returned cursors.
	next101 := poll(peer101, cursor101)
	require.Len(t, next101, 2)

	check(next101[0], peer101, 3, "candidate-C")
	check(next101[1], peer101, 5, "")

	next102 := poll(peer102, cursor102)
	require.Len(t, next102, 1)

	check(next102[0], peer102, 4, "")

	cursor101 = next101[len(next101)-1].Seq
	cursor102 = next102[len(next102)-1].Seq

	t.Logf(
		"Phase 5: incremental cursors: player101=%d player102=%d",
		cursor101, cursor102,
	)

	// Phase 6: polling after both completion markers.
	require.Empty(t, poll(peer101, cursor101))
	require.Empty(t, poll(peer102, cursor102))

	t.Log("Phase 6: both final polls returned empty lists")

	// Final invariants.
	require.Equal(t, int64(5), cursor101)
	require.Equal(t, int64(4), cursor102)

	require.Equal(t, 16, driver.calls)
	require.Equal(t, 5, repo.count())

	require.Len(t, game.Players, 1)
	require.Equal(t, int64(101), game.Players[0].Id)

	gameRepo.AssertExpectations(t)
	msgSvc.AssertExpectations(t)

	msgSvc.AssertNumberOfCalls(t, "Request", 4)
	msgSvc.AssertNumberOfCalls(t, "Send", 0)

	t.Log("Combined signaling lifecycle passed")
}
