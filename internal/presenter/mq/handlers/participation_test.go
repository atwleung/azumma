package handlers

import (
	"errors"
	"testing"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/domain/services"
	"github.com/oraksil/azumma/internal/domain/usecases"
	"github.com/stretchr/testify/require"
)

type participationTestPlayerRepo struct {
	player   *models.Player
	failure  error
	getCalls int
	lastID   int64
}

func (r *participationTestPlayerRepo) GetById(
	id int64,
) (*models.Player, error) {
	r.getCalls++
	r.lastID = id
	return r.player, r.failure
}

func (r *participationTestPlayerRepo) Save(
	player *models.Player,
) (*models.Player, error) {
	panic("unexpected player repository Save")
}

func TestProcessPlayerParticipation(t *testing.T) {
	domainFailure := errors.New("synthetic repository failure")

	operations := []struct {
		name    string
		process func(*GameHandler, []byte) error
		joining bool
	}{
		{
			name:    "join",
			process: (*GameHandler).processPlayerJoined,
			joining: true,
		},
		{
			name:    "leave",
			process: (*GameHandler).processPlayerLeft,
			joining: false,
		},
	}

	tests := []struct {
		name          string
		payload       string
		invalid       bool
		gameFailure   bool
		playerFailure bool
		saveFailure   bool
	}{
		{
			name:    "valid participation",
			payload: `{"GameId":65,"PlayerId":101}`,
		},
		{
			name:    "malformed JSON",
			payload: `{"GameId":65,`,
			invalid: true,
		},
		{
			name:    "partially decoded JSON",
			payload: `{"GameId":65,"PlayerId":101,"PlayerId":"invalid"}`,
			invalid: true,
		},
		{
			name:    "invalid game ID",
			payload: `{"GameId":0,"PlayerId":101}`,
			invalid: true,
		},
		{
			name:    "invalid player ID",
			payload: `{"GameId":65,"PlayerId":-1}`,
			invalid: true,
		},
		{
			name:        "game repository failure",
			payload:     `{"GameId":65,"PlayerId":101}`,
			gameFailure: true,
		},
		{
			name:          "player repository failure",
			payload:       `{"GameId":65,"PlayerId":101}`,
			playerFailure: true,
		},
		{
			name:        "game persistence failure",
			payload:     `{"GameId":65,"PlayerId":101}`,
			saveFailure: true,
		},
		{
			name:    "missing player ID",
			payload: `{"GameId":65}`,
			invalid: true,
		},
	}

	for _, op := range operations {
		t.Run(op.name, func(t *testing.T) {
			for _, tc := range tests {
				t.Run(tc.name, func(t *testing.T) {
					player := &models.Player{
						Id:   101,
						Name: "Test Player",
					}

					otherPlayer := &models.Player{
						Id:   102,
						Name: "Other Player",
					}

					game := &models.Game{
						Id: 65,
						Orakki: &models.Orakki{
							Id:    "orakki-static",
							State: models.OrakkiStateReady,
						},
						Pack: &models.Pack{
							MaxPlayers: 2,
						},
						Players: []*models.Player{
							otherPlayer,
						},
					}

					if !op.joining {
						game.Players = append(
							game.Players, player,
						)
					}

					initialCount := len(game.Players)

					gameRepo := new(usecases.MockGameRepository)

					playerRepo := &participationTestPlayerRepo{
						player: player,
					}

					handler := &GameHandler{
						GameCtrlUseCase: &usecases.GameCtrlUseCase{
							ServiceConfig: &services.ServiceConfig{},
							GameRepo:      gameRepo,
							PlayerRepo:    playerRepo,
						},
					}

					if !tc.invalid {
						if tc.gameFailure {
							gameRepo.On("GetById", int64(65)).
								Return((*models.Game)(nil), domainFailure).
								Once()
						} else {
							gameRepo.On("GetById", int64(65)).
								Return(game, nil).
								Once()
						}

						if tc.playerFailure {
							playerRepo.failure = domainFailure
						}

						if !tc.gameFailure && !tc.playerFailure {
							if tc.saveFailure {
								gameRepo.On("Save", game).
									Return(game, domainFailure).
									Once()
							} else {
								gameRepo.On("Save", game).
									Return(game, nil).
									Once()
							}
						}
					}

					err := op.process(handler, []byte(tc.payload))

					switch {
					case tc.invalid:
						require.Error(t, err)
						require.Empty(t, gameRepo.Calls)
						require.Zero(t, playerRepo.getCalls)
						require.Len(t, game.Players, initialCount)

					case tc.gameFailure:
						require.True(t, errors.Is(err, domainFailure))
						require.Zero(t, playerRepo.getCalls)
						gameRepo.AssertNumberOfCalls(t, "Save", 0)
						require.Len(t, game.Players, initialCount)

					case tc.playerFailure:
						require.True(t, errors.Is(err, domainFailure))
						require.Equal(t, 1, playerRepo.getCalls)
						gameRepo.AssertNumberOfCalls(t, "Save", 0)
						require.Len(t, game.Players, initialCount)

					case tc.saveFailure:
						require.True(t, errors.Is(err, domainFailure))
						require.Equal(t, 1, playerRepo.getCalls)
						gameRepo.AssertNumberOfCalls(t, "Save", 1)

					default:
						require.NoError(t, err)
						require.Equal(t, 1, playerRepo.getCalls)
						require.Equal(t, int64(101), playerRepo.lastID)

						if op.joining {
							require.Len(t, game.Players, 2)
							require.Equal(t, int64(102), game.Players[0].Id)
							require.Equal(t, int64(101), game.Players[1].Id)
						} else {
							require.Len(t, game.Players, 1)
							require.Equal(t, int64(102), game.Players[0].Id)
						}

						gameRepo.AssertNumberOfCalls(t, "Save", 1)
					}

					gameRepo.AssertExpectations(t)
				})
			}
		})
	}
}
