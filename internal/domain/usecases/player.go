package usecases

import (
	"errors"
	"time"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/domain/services"
)

type PlayerUseCase struct {
	PlayerRepo models.PlayerRepository
}

func (uc *PlayerUseCase) CreateNewPlayer(
	nickName string, sessionCtx services.SessionContext) (*models.Player, error) {

	session, err := sessionCtx.GetSession()
	if session != nil {
		return nil, errors.New("a player already exists in session")
	}

	newPlayer, err := uc.PlayerRepo.Save(&models.Player{
		Name:                nickName,
		TotalCoinsUsed:      0,
		CoinsUsedInCharging: 0,
		ChargingStartedAt:   time.Now().UTC().Add(-(time.Second * time.Duration(models.TIME_TO_A_COIN_IN_SECS))),
	})
	if err != nil {
		return nil, err
	}

	// A session must represent a persisted player.
	if newPlayer == nil || newPlayer.Id <= 0 {
		return nil, errors.New(
			"invalid persisted player identity",
		)
	}

	// Establish the session before reporting success.
	session = &models.Session{Player: newPlayer}

	if err := sessionCtx.SetSession(session); err != nil {
		return nil, err
	}

	return newPlayer, nil
}

func (uc *PlayerUseCase) GetPlayerFromSession(
	sessionCtx services.SessionContext) (*models.Player, error) {
	return uc.playerFromSession(sessionCtx)
}

func (uc *PlayerUseCase) UseCoin(numCoins int, sessionCtx services.SessionContext) (*models.Player, error) {
	player, err := uc.playerFromSession(sessionCtx)
	if err != nil {
		return nil, err
	}

	ok := player.UseCoins(numCoins)
	if !ok {
		return nil, errors.New("not enough coins")
	}

	player, err = uc.PlayerRepo.Save(player)

	return player, err
}

func (uc *PlayerUseCase) playerFromSession(sessionCtx services.SessionContext) (*models.Player, error) {
	session, err := sessionCtx.GetSession()
	if err != nil {
		return nil, err
	}

	player, err := uc.PlayerRepo.GetById(session.Player.Id)
	if err != nil {
		return nil, err
	}

	return player, nil
}
