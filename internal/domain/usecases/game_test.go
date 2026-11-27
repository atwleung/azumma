package usecases

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/domain/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestGameFetchUseCaseFindAvailablePacks(t *testing.T) {
	// given
	mockPackRepo := new(MockPackRepository)
	useCase := GameFetchUseCase{
		PackRepo: mockPackRepo,
	}

	mockPacks := []*models.Pack{
		{Id: 1, Title: "Cadilacs", Description: "Game", MaxPlayers: 3},
		{Id: 2, Title: "Bobl Bubl", Description: "Game", MaxPlayers: 2},
	}
	mockPackRepo.On("FindAll", 0, 2).Return(mockPacks)

	// when
	packs := useCase.GetAllPacks(0, 2)

	// then
	assert.Equal(t, len(packs), 2)
	mockPackRepo.AssertExpectations(t)

	// given
	mockPackRepo.On("FindAll", 2, 2).Return(mockPacks)

	// when
	packs = useCase.GetAllPacks(1, 2)

	// then
	assert.Equal(t, len(packs), 2)
	mockPackRepo.AssertExpectations(t)
}

func TestGameCtrlUseCaseCreateNewGame(t *testing.T) {
	mockPackRepo := new(MockPackRepository)
	mockGameRepo := new(MockGameRepository)
	mockDriver := new(MockK8SOrakkiDriver)
	mockMsgSvc := new(MockMessageService)
	mockSessionCtx := new(MockSessionContext)
	serviceConf := newServiceConfig()

	mockPlayer := models.Player{
		Id:   1,
		Name: "player0123",
	}

	mockPack := models.Pack{
		Id:         1,
		Title:      "Bubble Bobble",
		Maker:      "TAITO",
		RomName:    "bublbobl",
		MaxPlayers: 2,
	}

	mockSession := models.Session{
		Player: &mockPlayer,
	}

	instanceID := "orakki-1"

	readyResponse, err := json.Marshal(models.Orakki{
		Id:    instanceID,
		State: models.OrakkiStateReady,
	})
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})

	mockPackRepo.On("GetById", 1).
		Return(&mockPack, nil).Once()

	mockGameRepo.On("Save", mock.Anything).
		Return(mock.Anything, nil).Times(3)

	mockDriver.On("RunInstance", "orakki-1").
		Return(instanceID, nil).Once()

	mockSessionCtx.On("GetSession").
		Return(&mockSession, nil).Once()

	mockMsgSvc.On(
		"Request",
		instanceID,
		models.MsgPrepareOrakki,
		&models.PrepareOrakki{GameId: 1},
		5*time.Second,
	).Return(readyResponse, nil).Once()

	mockMsgSvc.On(
		"Send",
		instanceID,
		models.MsgStartGame,
		&models.GameInfo{GameId: 1, MaxPlayers: 2},
	).Run(func(args mock.Arguments) {
		close(done)
	}).Return(nil).Once()

	useCase := GameCtrlUseCase{
		PackRepo:       mockPackRepo,
		GameRepo:       mockGameRepo,
		OrakkiDriver:   mockDriver,
		MessageService: mockMsgSvc,
		ServiceConfig:  serviceConf,
	}

	game, err := useCase.CreateNewGame(1, mockSessionCtx)
	if err != nil {
		t.Fatal(err)
	}
	if game == nil {
		t.Fatal("expected a game")
	}

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for game provisioning")
	}

	assert.Equal(t, instanceID, game.Orakki.Id)
	assert.Equal(t, models.OrakkiStateReady, game.Orakki.State)
	assert.Equal(t, 1, len(game.Players))
	assert.Equal(t, &mockPlayer, game.Players[0])

	mockPackRepo.AssertExpectations(t)
	mockGameRepo.AssertExpectations(t)
	mockDriver.AssertExpectations(t)
	mockSessionCtx.AssertExpectations(t)
	mockMsgSvc.AssertExpectations(t)
}

func newServiceConfig() *services.ServiceConfig {
	return &services.ServiceConfig{
		StaticOrakkiId:   "",
		ProvisionMaxWait: time.Duration(5),
	}
}
