package handlers

import "testing"

func TestDecodePlayerParticipation(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		wantErr bool
	}{
		{
			name:    "valid participation",
			payload: `{"GameId":65,"PlayerId":101}`,
		},
		{
			name:    "second player",
			payload: `{"GameId":65,"PlayerId":102}`,
		},
		{
			name:    "additional unknown field",
			payload: `{"GameId":65,"PlayerId":101,"FutureField":"value"}`,
		},
		{
			name:    "empty payload",
			payload: "",
			wantErr: true,
		},
		{
			name:    "null payload",
			payload: `null`,
			wantErr: true,
		},
		{
			name:    "empty object",
			payload: `{}`,
			wantErr: true,
		},
		{
			name:    "malformed JSON",
			payload: `{"GameId":65,"PlayerId":101`,
			wantErr: true,
		},
		{
			name:    "partially decoded object",
			payload: `{"GameId":65,"PlayerId":101,"GameId":"invalid"}`,
			wantErr: true,
		},
		{
			name:    "missing game ID",
			payload: `{"PlayerId":101}`,
			wantErr: true,
		},
		{
			name:    "missing player ID",
			payload: `{"GameId":65}`,
			wantErr: true,
		},
		{
			name:    "zero game ID",
			payload: `{"GameId":0,"PlayerId":101}`,
			wantErr: true,
		},
		{
			name:    "negative game ID",
			payload: `{"GameId":-65,"PlayerId":101}`,
			wantErr: true,
		},
		{
			name:    "zero player ID",
			payload: `{"GameId":65,"PlayerId":0}`,
			wantErr: true,
		},
		{
			name:    "negative player ID",
			payload: `{"GameId":65,"PlayerId":-101}`,
			wantErr: true,
		},
		{
			name:    "string game ID",
			payload: `{"GameId":"65","PlayerId":101}`,
			wantErr: true,
		},
		{
			name:    "string player ID",
			payload: `{"GameId":65,"PlayerId":"101"}`,
			wantErr: true,
		},
		{
			name:    "fractional player ID",
			payload: `{"GameId":65,"PlayerId":101.5}`,
			wantErr: true,
		},
		{
			name:    "array payload",
			payload: `[65,101]`,
			wantErr: true,
		},
		{
			name:    "trailing JSON object",
			payload: `{"GameId":65,"PlayerId":101}{}`,
			wantErr: true,
		},
		{
			name:    "integer overflow",
			payload: `{"GameId":9223372036854775808,"PlayerId":101}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodePlayerParticipation(
				[]byte(tt.payload),
			)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected invalid payload to be rejected")
				}
				if got.GameId != 0 || got.PlayerId != 0 {
					t.Fatal("invalid payload returned partial identity")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			wantPlayerID := int64(101)
			if tt.name == "second player" {
				wantPlayerID = 102
			}

			if got.GameId != 65 || got.PlayerId != wantPlayerID {
				t.Fatalf("unexpected participation: %+v", got)
			}
		})
	}
}
