package usecases

import (
	"errors"
	"testing"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/mock"
)

// Test-local repository with deterministic results
// and observable database write attempts.
type playerCreationTestRepository struct {
	result    *models.Player
	saveErr   error
	saveCalls int
}

func (r *playerCreationTestRepository) Save(
	player *models.Player,
) (*models.Player, error) {
	r.saveCalls++
	return r.result, r.saveErr
}

func (r *playerCreationTestRepository) GetById(
	id int64,
) (*models.Player, error) {
	panic("unexpected GetById call")
}

func TestCreateNewPlayerSessionPersistence(t *testing.T) {
	dbErr := errors.New("database save failed")
	sessionErr := errors.New("session save failed")
	noSessionErr := errors.New("no player info found in session")

	validPlayer := &models.Player{
		Id:   101,
		Name: "Alex",
	}

	tests := []struct {
		name             string
		existingSession  *models.Session
		repoResult       *models.Player
		repoErr          error
		sessionErr       error
		wantErr          bool
		wantSpecificErr  error
		wantRepoCalls    int
		wantSessionCalls int
	}{
		{
			name:             "successful creation",
			repoResult:       validPlayer,
			wantRepoCalls:    1,
			wantSessionCalls: 1,
		},
		{
			name:            "database save failure",
			repoErr:         dbErr,
			wantErr:         true,
			wantSpecificErr: dbErr,
			wantRepoCalls:   1,
		},
		{
			name: "existing player session",
			existingSession: &models.Session{
				Player: validPlayer,
			},
			wantErr: true,
		},
		{
			name:             "session save failure",
			repoResult:       validPlayer,
			sessionErr:       sessionErr,
			wantErr:          true,
			wantSpecificErr:  sessionErr,
			wantRepoCalls:    1,
			wantSessionCalls: 1,
		},
		{
			name:          "nil repository result",
			wantErr:       true,
			wantRepoCalls: 1,
		},
		{
			name: "zero repository player ID",
			repoResult: &models.Player{
				Id:   0,
				Name: "Alex",
			},
			wantErr:       true,
			wantRepoCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &playerCreationTestRepository{
				result:  tt.repoResult,
				saveErr: tt.repoErr,
			}

			ctx := &MockSessionContext{}

			if tt.existingSession != nil {
				ctx.On("GetSession").
					Return(tt.existingSession, nil).
					Once()
			} else {
				ctx.On("GetSession").
					Return(
						(*models.Session)(nil),
						noSessionErr,
					).
					Once()
			}

			// Allow the call so that RED tests can
			// observe incorrect writes without
			// terminating inside the mock.
			ctx.On("SetSession", mock.Anything).
				Return(tt.sessionErr).
				Maybe()

			uc := &PlayerUseCase{
				PlayerRepo: repo,
			}

			player, err := uc.CreateNewPlayer(
				"Alex",
				ctx,
			)

			if tt.wantErr {
				if err == nil {
					t.Error("expected creation error")
				}

				if player != nil {
					t.Error(
						"failed creation returned player",
					)
				}
			} else {
				if err != nil {
					t.Errorf(
						"unexpected creation error: %v",
						err,
					)
				}

				if player != tt.repoResult {
					t.Error("incorrect player returned")
				}
			}

			if tt.wantSpecificErr != nil &&
				!errors.Is(err, tt.wantSpecificErr) {
				t.Error("original error not propagated")
			}

			if repo.saveCalls != tt.wantRepoCalls {
				t.Errorf(
					"repository writes: got %d, want %d",
					repo.saveCalls,
					tt.wantRepoCalls,
				)
			}

			ctx.AssertNumberOfCalls(
				t,
				"GetSession",
				1,
			)

			ctx.AssertNumberOfCalls(
				t,
				"SetSession",
				tt.wantSessionCalls,
			)

			if tt.wantSessionCalls == 1 {
				ctx.AssertCalled(
					t,
					"SetSession",
					&models.Session{
						Player: tt.repoResult,
					},
				)
			}
		})
	}
}
