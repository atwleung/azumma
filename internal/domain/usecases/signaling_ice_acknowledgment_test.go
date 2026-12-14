package usecases

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

func successfulICEAck(
	t *testing.T,
	peer models.PeerInfo,
) []byte {
	t.Helper()

	payload, err := json.Marshal(models.IceCandidateResult{
		Peer:    peer,
		Success: true,
	})

	require.NoError(t, err)
	return payload
}

func TestPlayerICEAcknowledgment(t *testing.T) {
	peer := models.PeerInfo{
		GameId:   65,
		PlayerId: 101,
		Token:    "AAA",
	}

	encode := func(result interface{}) []byte {
		payload, err := json.Marshal(result)
		require.NoError(t, err)
		return payload
	}

	wrongPlayer := peer
	wrongPlayer.PlayerId = 102

	wrongGame := peer
	wrongGame.GameId = 66

	wrongToken := peer
	wrongToken.Token = "BBB"

	rpcError := errors.New("synthetic RPC failure")

	cases := []struct {
		name     string
		response interface{}
		rpcErr   error
		wantErr  string
	}{
		{
			name:     "accepted",
			response: successfulICEAck(t, peer),
		},
		{
			name: "explicit rejection",
			response: encode(models.IceCandidateResult{
				Peer:  peer,
				Error: "ICE candidate rejected",
			}),
			wantErr: "ICE candidate rejected by Orakki",
		},
		{
			name:    "transport failure",
			rpcErr:  rpcError,
			wantErr: rpcError.Error(),
		},
		{
			name:     "empty response",
			response: []byte{},
			wantErr:  "missing ICE acknowledgment",
		},
		{
			name:     "typed nil response",
			response: []byte(nil),
			wantErr:  "missing ICE acknowledgment",
		},
		{
			name:     "nil interface",
			response: nil,
			wantErr:  "unexpected ICE acknowledgment type",
		},
		{
			name:     "legacy null",
			response: []byte("null"),
			wantErr:  "null ICE acknowledgment",
		},
		{
			name:     "malformed JSON",
			response: []byte("{"),
			wantErr:  "invalid ICE acknowledgment JSON",
		},
		{
			name:     "unexpected response type",
			response: "success",
			wantErr:  "unexpected ICE acknowledgment type",
		},
		{
			name: "missing success field",
			response: encode(struct {
				Peer models.PeerInfo
			}{Peer: peer}),
			wantErr: "ICE candidate rejected by Orakki",
		},
		{
			name:     "wrong player",
			response: successfulICEAck(t, wrongPlayer),
			wantErr:  "ICE acknowledgment peer mismatch",
		},
		{
			name:     "wrong game",
			response: successfulICEAck(t, wrongGame),
			wantErr:  "ICE acknowledgment peer mismatch",
		},
		{
			name:     "wrong token",
			response: successfulICEAck(t, wrongToken),
			wantErr:  "ICE acknowledgment peer mismatch",
		},
		{
			name: "contradictory acknowledgment",
			response: encode(models.IceCandidateResult{
				Peer:    peer,
				Success: true,
				Error:   "unexpected failure",
			}),
			wantErr: "contradictory ICE acknowledgment",
		},
		{
			name:     "empty object",
			response: []byte("{}"),
			wantErr:  "ICE acknowledgment peer mismatch",
		},
		{
			name:     "JSON array",
			response: []byte("[]"),
			wantErr:  "invalid ICE acknowledgment JSON",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			uc, game, driver, gameRepo, msgSvc :=
				newSignalingOwnershipFixture()

			payload := signalingTestICE()

			gameRepo.On("GetById", int64(65)).
				Return(game, nil).Once()

			msgSvc.On(
				"Request",
				"orakki-static",
				models.MsgRemoteIceCandidate,
				models.IceCandidate{
					Peer:             peer,
					IceBase64Encoded: payload,
				},
				5*time.Second,
			).Return(tc.response, tc.rpcErr).Once()

			ctx := signalingTestSession(peer.PlayerId)

			err := uc.OnPlayerIceCandidate(
				peer.GameId,
				peer.Token,
				payload,
				ctx,
			)

			if tc.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				require.Equal(t, tc.wantErr, err.Error())
			}

			if tc.rpcErr != nil {
				require.True(t, err == tc.rpcErr)
			}

			require.Equal(t, 1, driver.calls)

			ctx.AssertExpectations(t)
			gameRepo.AssertExpectations(t)
			msgSvc.AssertExpectations(t)
		})
	}
}
