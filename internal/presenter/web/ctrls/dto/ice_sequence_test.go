package dto

import (
	"encoding/json"
	"testing"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

func TestIcesToDtoPreservesSequence(t *testing.T) {
	peer := models.PeerInfo{
		Token:    "AAA",
		GameId:   65,
		PlayerId: 101,
	}

	candidates := []*models.IceCandidate{
		{
			Peer:             peer,
			IceBase64Encoded: "candidate-A",
			Seq:              1,
		},
		{
			Peer:             peer,
			IceBase64Encoded: "candidate-F",
			Seq:              6,
		},
		{
			Peer:             peer,
			IceBase64Encoded: "",
			Seq:              7,
		},
	}

	mapped := IcesToDto(candidates)

	require.Len(t, mapped, len(candidates))

	for i, candidate := range candidates {
		require.Equal(t, candidate.Peer.Token, mapped[i].Token)
		require.Equal(t, candidate.IceBase64Encoded, mapped[i].Base64Encoded)
	}

	// Verify the actual serialized HTTP payload.
	encoded, err := json.Marshal(mapped)
	require.NoError(t, err)

	require.JSONEq(t, `[
        {"token":"AAA","encoded":"candidate-A","seq":1},
        {"token":"AAA","encoded":"candidate-F","seq":6},
        {"token":"AAA","encoded":"","seq":7}
    ]`, string(encoded))

	// Verify sequence propagation in the DTO itself.
	for i, candidate := range candidates {
		require.Equal(t, candidate.Seq, mapped[i].Seq)
	}
}

func TestIcesToDtoEmptyJSONList(t *testing.T) {
	mapped := IcesToDto([]*models.IceCandidate{})

	require.NotNil(t, mapped)
	require.Len(t, mapped, 0)

	encoded, err := json.Marshal(mapped)
	require.NoError(t, err)
	require.Equal(t, "[]", string(encoded))
}
