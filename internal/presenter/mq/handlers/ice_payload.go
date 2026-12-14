package handlers

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"github.com/oraksil/azumma/internal/domain/models"
)

// orakkiICEEnvelope distinguishes an explicit empty candidate
// from a missing or null candidate field.
type orakkiICEEnvelope struct {
	Peer             models.PeerInfo
	IceBase64Encoded *string
	Seq              int64
}

// iceCandidateInit mirrors the relevant JSON fields of
// Pion WebRTC v2.2.26 without introducing a Pion dependency.
type iceCandidateInit struct {
	Candidate        string  `json:"candidate"`
	SDPMid           *string `json:"sdpMid,omitempty"`
	SDPMLineIndex    *uint16 `json:"sdpMLineIndex,omitempty"`
	UsernameFragment string  `json:"usernameFragment"`
}

func decodeOrakkiICECandidate(
	payload []byte,
) (models.IceCandidate, error) {
	var envelope orakkiICEEnvelope

	if err := json.Unmarshal(payload, &envelope); err != nil {
		return models.IceCandidate{},
			errors.New("invalid ICE envelope JSON")
	}

	if envelope.Peer.Token == "" {
		return models.IceCandidate{},
			errors.New("missing ICE peer token")
	}

	if envelope.Peer.GameId <= 0 {
		return models.IceCandidate{},
			errors.New("invalid ICE game ID")
	}

	if envelope.Peer.PlayerId <= 0 {
		return models.IceCandidate{},
			errors.New("invalid ICE player ID")
	}

	if envelope.IceBase64Encoded == nil {
		return models.IceCandidate{},
			errors.New("missing encoded ICE candidate")
	}

	encoded := *envelope.IceBase64Encoded

	// An explicit empty string is the existing Orakki
	// end-of-candidates signal consumed by Esekki.
	if encoded != "" {
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return models.IceCandidate{},
				errors.New("invalid ICE candidate Base64")
		}

		var candidate iceCandidateInit

		if err := json.Unmarshal(decoded, &candidate); err != nil {
			return models.IceCandidate{},
				errors.New("invalid ICE candidate JSON")
		}

		const prefix = "candidate:"

		if !strings.HasPrefix(candidate.Candidate, prefix) ||
			strings.TrimSpace(
				strings.TrimPrefix(candidate.Candidate, prefix),
			) == "" {
			return models.IceCandidate{},
				errors.New("invalid ICE candidate string")
		}
	}

	return models.IceCandidate{
		Peer:             envelope.Peer,
		IceBase64Encoded: encoded,
		Seq:              envelope.Seq,
	}, nil
}
