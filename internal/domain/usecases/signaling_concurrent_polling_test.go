package usecases

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

type concurrentPollingResult struct {
	peer       models.PeerInfo
	candidates []*models.IceCandidate
	cursor     int64
	polls      int
}

func TestSignalingConcurrentWritesAndPolling(t *testing.T) {
	const candidatesPerPlayer = 100
	const midpoint = candidatesPerPlayer / 2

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

	// Poll count depends on goroutine scheduling.
	gameRepo.On("GetById", int64(65)).
		Return(game, nil)

	ctx, cancel := context.WithTimeout(
		context.Background(), 10*time.Second,
	)
	defer cancel()

	start := make(chan struct{})
	resume := make(chan struct{})

	writerMidpoint := make(chan int64, len(peers))
	pollerMidpoint := make(chan int64, len(peers))

	results := make(
		chan concurrentPollingResult, len(peers),
	)

	workerErrors := make(chan error, 4)

	var wg sync.WaitGroup
	var ready sync.WaitGroup

	reportError := func(err error) {
		workerErrors <- err
		cancel()
	}

	payloadFor := func(playerID int64, index int) string {
		return fmt.Sprintf(
			"player-%d-candidate-%03d",
			playerID, index,
		)
	}

	wg.Add(4)
	ready.Add(4)

	for _, peer := range peers {
		// Candidate writer.
		go func(peer models.PeerInfo) {
			defer wg.Done()

			ready.Done()
			<-start

			for i := 0; i < candidatesPerPlayer; i++ {
				if ctx.Err() != nil {
					return
				}

				err := uc.OnOrakkiIceCandidate(
					models.IceCandidate{
						Peer: peer,
						IceBase64Encoded: payloadFor(
							peer.PlayerId, i,
						),
					},
				)

				if err != nil {
					reportError(fmt.Errorf(
						"writer %d: %v",
						peer.PlayerId, err,
					))
					return
				}

				if i+1 == midpoint {
					writerMidpoint <- peer.PlayerId

					select {
					case <-resume:
					case <-ctx.Done():
						return
					}
				}
			}
		}(peer)

		// Incremental polling client.
		go func(peer models.PeerInfo) {
			defer wg.Done()

			ready.Done()
			<-start

			result := concurrentPollingResult{
				peer: peer,
			}

			acknowledged := false
			seenPayloads := make(map[string]bool)

			ticker := time.NewTicker(time.Millisecond)
			defer ticker.Stop()

			for {
				if ctx.Err() != nil {
					return
				}

				session := signalingTestSession(
					peer.PlayerId,
				)

				candidates, err :=
					uc.GetOrakkiIceCandidates(
						peer.GameId,
						peer.Token,
						result.cursor,
						session,
					)

				result.polls++

				if err != nil {
					reportError(fmt.Errorf(
						"poller %d: %v",
						peer.PlayerId, err,
					))
					return
				}

				if candidates == nil {
					reportError(fmt.Errorf(
						"poller %d: nil candidate list",
						peer.PlayerId,
					))
					return
				}

				for _, candidate := range candidates {
					if candidate == nil ||
						candidate.Peer != peer {
						reportError(fmt.Errorf(
							"poller %d: peer mismatch",
							peer.PlayerId,
						))
						return
					}

					if candidate.Seq <= result.cursor {
						reportError(fmt.Errorf(
							"poller %d: invalid sequence %d",
							peer.PlayerId, candidate.Seq,
						))
						return
					}

					payload := candidate.IceBase64Encoded

					if seenPayloads[payload] {
						reportError(fmt.Errorf(
							"poller %d: duplicate payload %s",
							peer.PlayerId, payload,
						))
						return
					}

					seenPayloads[payload] = true

					result.candidates = append(
						result.candidates, candidate,
					)

					result.cursor = candidate.Seq
				}

				if len(result.candidates) > candidatesPerPlayer {
					reportError(fmt.Errorf(
						"poller %d: too many candidates",
						peer.PlayerId,
					))
					return
				}

				if !acknowledged &&
					len(result.candidates) >= midpoint {
					pollerMidpoint <- peer.PlayerId
					acknowledged = true
				}

				if len(result.candidates) == candidatesPerPlayer {
					results <- result
					return
				}

				select {
				case <-ticker.C:
				case <-ctx.Done():
					return
				}
			}
		}(peer)
	}

	ready.Wait()
	close(start)

	// Ensure all workers terminate even on a failed assertion.
	defer func() {
		cancel()
		wg.Wait()
	}()

	writersReady := make(map[int64]bool)
	pollersReady := make(map[int64]bool)

	for len(writersReady) < len(peers) ||
		len(pollersReady) < len(peers) {

		select {
		case playerID := <-writerMidpoint:
			require.False(t, writersReady[playerID])
			writersReady[playerID] = true

		case playerID := <-pollerMidpoint:
			require.False(t, pollersReady[playerID])
			pollersReady[playerID] = true

		case err := <-workerErrors:
			t.Fatal(err)

		case <-ctx.Done():
			t.Fatalf(
				"midpoint barrier failed: %v",
				ctx.Err(),
			)
		}
	}

	for _, peer := range peers {
		require.True(t, writersReady[peer.PlayerId])
		require.True(t, pollersReady[peer.PlayerId])
	}

	require.Equal(t, total/2, repo.count())

	t.Log(
		"Phase 1: both pollers retrieved 50 candidates",
	)

	t.Log(
		"Phase 2: midpoint verified with exactly 100 stored records",
	)

	close(resume)

	// Collect both completed polling streams.
	completed := make(
		map[int64]concurrentPollingResult,
	)

	for len(completed) < len(peers) {
		select {
		case result := <-results:
			_, exists := completed[result.peer.PlayerId]
			require.False(t, exists)
			completed[result.peer.PlayerId] = result

		case err := <-workerErrors:
			t.Fatal(err)

		case <-ctx.Done():
			t.Fatalf(
				"polling completion failed: %v",
				ctx.Err(),
			)
		}
	}

	wg.Wait()

	require.Empty(t, workerErrors)
	require.Equal(t, total, repo.count())

	seenIDs := make(map[int64]bool)
	totalPolls := 0

	for _, peer := range peers {
		result, exists := completed[peer.PlayerId]
		require.True(t, exists)

		require.Equal(t, peer, result.peer)
		require.Len(t, result.candidates, candidatesPerPlayer)
		require.True(t, result.polls >= 2)

		totalPolls += result.polls

		var previousSeq int64

		for i, candidate := range result.candidates {
			require.Equal(t, peer, candidate.Peer)

			require.Equal(t,
				payloadFor(peer.PlayerId, i),
				candidate.IceBase64Encoded,
			)

			require.True(t,
				candidate.Seq > previousSeq,
			)

			require.False(t, seenIDs[candidate.Seq])

			seenIDs[candidate.Seq] = true
			previousSeq = candidate.Seq
		}

		require.Equal(t, previousSeq, result.cursor)

		t.Logf(
			"Phase 3: player %d retrieved %d candidates in %d polls; cursor=%d",
			peer.PlayerId,
			len(result.candidates),
			result.polls,
			result.cursor,
		)

		// Final polling must return an empty, non-nil list.
		session := signalingTestSession(peer.PlayerId)

		remaining, err := uc.GetOrakkiIceCandidates(
			peer.GameId,
			peer.Token,
			result.cursor,
			session,
		)

		require.NoError(t, err)
		require.NotNil(t, remaining)
		require.Empty(t, remaining)

		session.AssertExpectations(t)

		totalPolls++
	}

	require.Len(t, seenIDs, total)

	for id := int64(1); id <= int64(total); id++ {
		require.True(t, seenIDs[id],
			"missing sequence ID %d", id)
	}

	require.Equal(t,
		int32(total+totalPolls),
		atomic.LoadInt32(&driver.calls),
	)

	require.Equal(t, total, repo.count())

	require.Len(t, game.Players, 1)
	require.Equal(t, int64(101), game.Players[0].Id)

	gameRepo.AssertExpectations(t)

	gameRepo.AssertNumberOfCalls(
		t, "GetById", total+totalPolls,
	)

	gameRepo.AssertNumberOfCalls(t, "Save", 0)

	msgSvc.AssertExpectations(t)
	msgSvc.AssertNumberOfCalls(t, "Request", 0)
	msgSvc.AssertNumberOfCalls(t, "Send", 0)

	t.Logf(
		"Phase 4: all %d sequence IDs accounted for",
		total,
	)

	t.Logf(
		"Phase 5: both final polls empty; total polls=%d",
		totalPolls,
	)

	t.Log("Concurrent writes and polling experiment passed")
}
