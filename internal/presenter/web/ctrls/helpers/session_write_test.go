package helpers

import (
	"errors"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/oraksil/azumma/internal/domain/models"
)

type sessionWriteTestStore struct {
	sessions.Session

	values    map[interface{}]interface{}
	setCalls  int
	saveCalls int
	saveErr   error
}

func (s *sessionWriteTestStore) Set(
	key interface{},
	value interface{},
) {
	s.setCalls++
	s.values[key] = value
}

func (s *sessionWriteTestStore) Save() error {
	s.saveCalls++
	return s.saveErr
}

func TestStorePlayerIdentity(t *testing.T) {
	saveErr := errors.New("session persistence failed")

	tests := []struct {
		name          string
		player        *models.Player
		saveErr       error
		wantErr       bool
		wantSetCalls  int
		wantSaveCalls int
	}{
		{
			name: "valid player",
			player: &models.Player{
				Id:   101,
				Name: "Alex",
			},
			wantSetCalls:  2,
			wantSaveCalls: 1,
		},
		{
			name: "empty nickname compatibility",
			player: &models.Player{
				Id:   101,
				Name: "",
			},
			wantSetCalls:  2,
			wantSaveCalls: 1,
		},
		{
			name: "unicode nickname",
			player: &models.Player{
				Id:   102,
				Name: "玩家",
			},
			wantSetCalls:  2,
			wantSaveCalls: 1,
		},
		{
			name:    "nil player",
			wantErr: true,
		},
		{
			name: "zero player ID",
			player: &models.Player{
				Id:   0,
				Name: "Alex",
			},
			wantErr: true,
		},
		{
			name: "negative player ID",
			player: &models.Player{
				Id:   -1,
				Name: "Alex",
			},
			wantErr: true,
		},
		{
			name: "session save failure",
			player: &models.Player{
				Id:   101,
				Name: "Alex",
			},
			saveErr:       saveErr,
			wantErr:       true,
			wantSetCalls:  2,
			wantSaveCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &sessionWriteTestStore{
				values:  make(map[interface{}]interface{}),
				saveErr: tt.saveErr,
			}

			defer func() {
				if recovered := recover(); recovered != nil {
					t.Errorf(
						"storePlayer must not panic: %v",
						recovered,
					)
				}

				if store.setCalls != tt.wantSetCalls {
					t.Errorf(
						"Set calls: got %d, want %d",
						store.setCalls,
						tt.wantSetCalls,
					)
				}

				if store.saveCalls != tt.wantSaveCalls {
					t.Errorf(
						"Save calls: got %d, want %d",
						store.saveCalls,
						tt.wantSaveCalls,
					)
				}

				if tt.wantSetCalls == 0 &&
					len(store.values) != 0 {
					t.Error(
						"invalid player mutated session",
					)
				}
			}()

			err := storePlayer(store, tt.player)

			if tt.wantErr && err == nil {
				t.Error("expected session write error")
			}

			if !tt.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}

			if tt.saveErr != nil &&
				!errors.Is(err, tt.saveErr) {
				t.Error("original save error not propagated")
			}

			if !tt.wantErr {
				if store.values["player_id"] != tt.player.Id {
					t.Error("incorrect stored player ID")
				}

				if store.values["player_name"] != tt.player.Name {
					t.Error("incorrect stored player name")
				}
			}
		})
	}
}
