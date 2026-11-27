package usecases

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/domain/services"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newOwnershipGameFixture() (
	*GameCtrlUseCase,
	*models.Game,
	*ownershipTestDriver,
	*MockGameRepository,
	*MockMessageService,
) {
	game := &models.Game{
		Id: 65,
		Orakki: &models.Orakki{
			Id:    "orakki-static",
			State: models.OrakkiStateInit,
		},
		Pack: &models.Pack{
			MaxPlayers: 2,
		},
		Players: []*models.Player{
			{Id: 1},
		},
	}

	driver := &ownershipTestDriver{
		instanceID: "orakki-static",
		ownerID:    "orakki-65",
	}

	repo := new(MockGameRepository)
	msg := new(MockMessageService)

	uc := &GameCtrlUseCase{
		ServiceConfig: &services.ServiceConfig{
			StaticOrakkiPool: "tndrcade=orakki-static",
			ProvisionMaxWait: 5,
		},
		OrakkiDriver:   driver,
		GameRepo:       repo,
		MessageService: msg,
	}

	return uc, game, driver, repo, msg
}

func TestGameOwnershipRejectHistoricalPreparation(t *testing.T) {
	uc, game, _, repo, msg := newOwnershipGameFixture()
	game.Id = 64

	uc.postProvisionHandler(game)

	require.Empty(t, msg.Calls)
	require.Empty(t, repo.Calls)
	require.Equal(t, models.OrakkiStateInit, game.Orakki.State)
}

func TestGameOwnershipRejectUnavailableStore(t *testing.T) {
	uc, game, driver, repo, msg := newOwnershipGameFixture()
	driver.failure = errors.New("database unavailable")

	uc.postProvisionHandler(game)

	require.Empty(t, msg.Calls)
	require.Empty(t, repo.Calls)
}

func TestGameOwnershipAllowPreparation(t *testing.T) {
	uc, game, _, repo, msg := newOwnershipGameFixture()

	response, err := json.Marshal(models.Orakki{
		Id:    "orakki-static",
		State: models.OrakkiStateReady,
	})
	require.NoError(t, err)

	msg.On(
		"Request",
		"orakki-static",
		models.MsgPrepareOrakki,
		&models.PrepareOrakki{GameId: 65},
		5*time.Second,
	).Return(response, nil).Once()

	repo.On("Save", game).Return(game, nil).Once()

	msg.On(
		"Send",
		"orakki-static",
		models.MsgStartGame,
		&models.GameInfo{GameId: 65, MaxPlayers: 2},
	).Return(nil).Once()

	uc.postProvisionHandler(game)

	require.Equal(t, int64(65), game.Id)
	require.Equal(t, models.OrakkiStateReady, game.Orakki.State)

	repo.AssertExpectations(t)
	msg.AssertExpectations(t)
}

func TestGameOwnershipRejectStartAfterOwnershipFailure(t *testing.T) {
	uc, game, driver, repo, msg := newOwnershipGameFixture()

	response, err := json.Marshal(models.Orakki{
		Id:    "orakki-static",
		State: models.OrakkiStateReady,
	})
	require.NoError(t, err)

	msg.On(
		"Request",
		"orakki-static",
		models.MsgPrepareOrakki,
		&models.PrepareOrakki{GameId: 65},
		5*time.Second,
	).Return(response, nil).Once()

	repo.On("Save", game).
		Run(func(args mock.Arguments) {
			driver.failure = errors.New("ownership unavailable")
		}).
		Return(game, nil).Once()

	uc.postProvisionHandler(game)

	msg.AssertNumberOfCalls(t, "Request", 1)
	msg.AssertNumberOfCalls(t, "Send", 0)

	repo.AssertExpectations(t)
	msg.AssertExpectations(t)
}

func TestGameOwnershipRejectHistoricalJoinToken(t *testing.T) {
	uc, game, _, repo, msg := newOwnershipGameFixture()
	game.Id = 64

	session := new(MockSessionContext)

	repo.On("GetById", int64(64)).
		Return(game, nil).Once()

	token, err := uc.CanJoinGame(64, session)

	require.Error(t, err)
	require.Empty(t, token)
	require.Empty(t, session.Calls)
	require.Empty(t, msg.Calls)

	repo.AssertNumberOfCalls(t, "Save", 0)
	repo.AssertExpectations(t)
}

func TestGameOwnershipAllowCurrentJoinToken(t *testing.T) {
	uc, game, _, repo, msg := newOwnershipGameFixture()

	session := new(MockSessionContext)

	repo.On("GetById", int64(65)).
		Return(game, nil).Once()

	session.On("GetSession").
		Return(&models.Session{
			Player: &models.Player{Id: 2},
		}, nil).Once()

	token, err := uc.CanJoinGame(65, session)

	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.Empty(t, msg.Calls)

	repo.AssertExpectations(t)
	session.AssertExpectations(t)
}

func TestGameOwnershipRejectHistoricalJoin(t *testing.T) {
	uc, game, _, repo, msg := newOwnershipGameFixture()
	game.Id = 64

	repo.On("GetById", int64(64)).
		Return(game, nil).Once()

	result, err := uc.JoinGame(64, 2)

	require.Error(t, err)
	require.Nil(t, result)
	require.Len(t, game.Players, 1)
	require.Empty(t, msg.Calls)

	repo.AssertNumberOfCalls(t, "Save", 0)
	repo.AssertExpectations(t)
}
