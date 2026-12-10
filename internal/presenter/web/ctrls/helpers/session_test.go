package helpers

import (
	"testing"

	"github.com/gin-contrib/sessions"
)

// Only Get is needed by extractPlayer.
// Unexpected calls to other session methods will fail.
type identityTestSession struct {
	sessions.Session
	values map[interface{}]interface{}
}

func (s *identityTestSession) Get(
	key interface{},
) interface{} {
	return s.values[key]
}

func TestExtractPlayerIdentity(t *testing.T) {
	tests := []struct {
		name       string
		playerID   interface{}
		playerName interface{}
		wantErr    bool
		wantID     int64
		wantName   string
	}{
		{
			name:       "valid identity",
			playerID:   int64(101),
			playerName: "Alex",
			wantID:     101,
			wantName:   "Alex",
		},
		{
			name:       "empty nickname compatibility",
			playerID:   int64(101),
			playerName: "",
			wantID:     101,
			wantName:   "",
		},
		{
			name:       "unicode nickname",
			playerID:   int64(102),
			playerName: "玩家",
			wantID:     102,
			wantName:   "玩家",
		},
		{
			name:       "missing player ID",
			playerID:   nil,
			playerName: "Alex",
			wantErr:    true,
		},
		{
			name:       "missing player name",
			playerID:   int64(101),
			playerName: nil,
			wantErr:    true,
		},
		{
			name:    "both values missing",
			wantErr: true,
		},
		{
			name:       "string player ID",
			playerID:   "101",
			playerName: "Alex",
			wantErr:    true,
		},
		{
			name:       "int player ID",
			playerID:   int(101),
			playerName: "Alex",
			wantErr:    true,
		},
		{
			name:       "float player ID",
			playerID:   float64(101),
			playerName: "Alex",
			wantErr:    true,
		},
		{
			name:       "boolean player ID",
			playerID:   true,
			playerName: "Alex",
			wantErr:    true,
		},
		{
			name:       "numeric player name",
			playerID:   int64(101),
			playerName: 123,
			wantErr:    true,
		},
		{
			name:       "byte slice player name",
			playerID:   int64(101),
			playerName: []byte("Alex"),
			wantErr:    true,
		},
		{
			name:       "zero player ID",
			playerID:   int64(0),
			playerName: "Alex",
			wantErr:    true,
		},
		{
			name:       "negative player ID",
			playerID:   int64(-1),
			playerName: "Alex",
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if recover() != nil {
					t.Error(
						"extractPlayer must not panic",
					)
				}
			}()

			store := &identityTestSession{
				values: map[interface{}]interface{}{
					"player_id":   tt.playerID,
					"player_name": tt.playerName,
				},
			}

			player, err := extractPlayer(store)

			if tt.wantErr {
				if err == nil {
					t.Error("expected identity error")
				}

				if player != nil {
					t.Error("invalid identity returned")
				}

				return
			}

			if err != nil {
				t.Fatalf(
					"valid identity rejected: %v",
					err,
				)
			}

			if player == nil {
				t.Fatal("expected player identity")
			}

			if player.Id != tt.wantID {
				t.Error("incorrect player ID")
			}

			if player.Name != tt.wantName {
				t.Error("incorrect player name")
			}
		})
	}
}
