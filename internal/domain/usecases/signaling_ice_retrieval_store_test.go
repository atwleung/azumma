package usecases

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSignalingICERetrievalRejectUnavailableStore(t *testing.T) {
	uc, game, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	repo := new(MockSignalingRepository)
	uc.SignalingRepo = repo

	driver.failure = errors.New("database unavailable")

	ctx := signalingTestSession(101)

	gameRepo.On("GetById", game.Id).
		Return(game, nil).Once()

	got, err := uc.GetOrakkiIceCandidates(
		game.Id, "AAA", 0, ctx,
	)

	require.Equal(t, driver.failure, err)
	require.Nil(t, got)
	require.Equal(t, 1, driver.calls)

	repo.AssertNumberOfCalls(t, "FindByPeer", 0)
	repo.AssertNumberOfCalls(t, "Save", 0)
	msgSvc.AssertNumberOfCalls(t, "Request", 0)
	msgSvc.AssertNumberOfCalls(t, "Send", 0)

	ctx.AssertExpectations(t)
	gameRepo.AssertExpectations(t)
}
