package usecases

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

// Immutable ownership configuration with an atomic call counter.
type concurrentOwnershipDriver struct {
	MockK8SOrakkiDriver
	instanceID string
	ownerID    string
	calls      int32
}

func (d *concurrentOwnershipDriver) ValidateOwnership(
	instanceID, ownerID string,
) error {
	atomic.AddInt32(&d.calls, 1)

	if instanceID != d.instanceID ||
		ownerID != d.ownerID {
		return fmt.Errorf("ownership mismatch")
	}

	return nil
}

func TestSignalingConcurrentCandidateWrites(t *testing.T) {
	const candidatesPerPlayer = 100

	uc, game, _, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	driver := &concurrentOwnershipDriver{
		instanceID: "orakki-static",
		ownerID:    "orakki-65",
	}

	repo := &lifecycleSignalingRepository{}

	uc.OrakkiDriver = driver
	uc.SignalingRepo = repo

	peers := []models.PeerInfo{
		{GameId: 65, PlayerId: 101, Token: "AAA"},
		{GameId: 65, PlayerId: 102, Token: "AAA"},
	}

	total := len(peers) * candidatesPerPlayer

	// 200 writes plus two final retrieval operations.
	gameRepo.On("GetById", int64(65)).
		Return(game, nil).Times(total + len(peers))

	start := make(chan struct{})
	results := make(chan error, total)

	var wg sync.WaitGroup
	var ready sync.WaitGroup

	wg.Add(len(peers))
	ready.Add(len(peers))

	for _, peer := range peers {
		go func(peer models.PeerInfo) {
			defer wg.Done()

			ready.Done()
			<-start

			for i := 0; i < candidatesPerPlayer; i++ {
				payload := fmt.Sprintf(
					"player-%d-candidate-%03d",
					peer.PlayerId, i,
				)

				err := uc.OnOrakkiIceCandidate(
					models.IceCandidate{
						Peer:             peer,
						IceBase64Encoded: payload,
					},
				)

				results <- err
			}
		}(peer)
	}

	// Release both writers only after both are ready.
	ready.Wait()
	close(start)

	wg.Wait()
	close(results)

	completed := 0

	for err := range results {
		require.NoError(t, err)
		completed++
	}

	require.Equal(t, total, completed)
	require.Equal(t, total, repo.count())

	require.Equal(t, int32(total),
		atomic.LoadInt32(&driver.calls))

	t.Logf(
		"Phase 1: %d concurrent candidate writes passed",
		completed,
	)

	// Verify isolation through the actual retrieval use case.
	seenIDs := make(map[int64]bool)

	for _, peer := range peers {
		ctx := signalingTestSession(peer.PlayerId)

		candidates, err := uc.GetOrakkiIceCandidates(
			peer.GameId, peer.Token, 0, ctx,
		)

		require.NoError(t, err)
		require.Len(t, candidates, candidatesPerPlayer)

		expectedPayloads := make(map[string]bool)

		for i := 0; i < candidatesPerPlayer; i++ {
			expectedPayloads[fmt.Sprintf(
				"player-%d-candidate-%03d",
				peer.PlayerId, i,
			)] = true
		}

		var previousSeq int64

		for _, candidate := range candidates {
			require.NotNil(t, candidate)
			require.Equal(t, peer, candidate.Peer)

			require.True(t,
				candidate.Seq > previousSeq,
				"non-increasing sequence",
			)

			require.False(t,
				seenIDs[candidate.Seq],
				"duplicate global sequence ID",
			)

			seenIDs[candidate.Seq] = true
			previousSeq = candidate.Seq

			require.True(t,
				expectedPayloads[candidate.IceBase64Encoded],
				"unexpected or duplicate payload: %s",
				candidate.IceBase64Encoded,
			)

			delete(expectedPayloads,
				candidate.IceBase64Encoded)
		}

		require.Empty(t, expectedPayloads)

		ctx.AssertExpectations(t)

		t.Logf(
			"Phase 2: player %d retrieved %d isolated candidates",
			peer.PlayerId, len(candidates),
		)
	}

	require.Len(t, seenIDs, total)

	// Verify the complete global sequence ID range.
	for id := int64(1); id <= int64(total); id++ {
		require.True(t, seenIDs[id],
			"missing sequence ID %d", id)
	}

	require.Equal(t, int32(total+len(peers)),
		atomic.LoadInt32(&driver.calls))

	require.Equal(t, total, repo.count())

	require.Len(t, game.Players, 1)
	require.Equal(t, int64(101), game.Players[0].Id)

	gameRepo.AssertExpectations(t)
	gameRepo.AssertNumberOfCalls(
		t, "GetById", total+len(peers),
	)
	gameRepo.AssertNumberOfCalls(t, "Save", 0)

	msgSvc.AssertExpectations(t)
	msgSvc.AssertNumberOfCalls(t, "Request", 0)
	msgSvc.AssertNumberOfCalls(t, "Send", 0)

	t.Logf(
		"Phase 3: all %d sequence IDs unique and accounted for",
		total,
	)

	t.Log("Concurrent candidate write experiment passed")
}
