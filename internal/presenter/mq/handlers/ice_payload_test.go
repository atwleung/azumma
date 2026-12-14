package handlers

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

func encodeICEFixture(value string) string {
	return base64.StdEncoding.EncodeToString([]byte(value))
}

func icePayloadFixture(encoded string) string {
	payload, err := json.Marshal(models.IceCandidate{
		Peer: models.PeerInfo{
			Token:    "AAA",
			GameId:   65,
			PlayerId: 101,
		},
		IceBase64Encoded: encoded,
	})
	if err != nil {
		panic(err)
	}
	return string(payload)
}

func TestDecodeOrakkiICECandidate(t *testing.T) {
	pionCandidate := encodeICEFixture(
		`{"candidate":"candidate:foundation 1 udp 2122260223 192.0.2.1 5000 typ host","sdpMLineIndex":0,"usernameFragment":""}`,
	)

	ipv6Candidate := encodeICEFixture(
		`{"candidate":"candidate:foundation 1 udp 2122260223 2001:db8::1 5000 typ host","sdpMLineIndex":0,"usernameFragment":""}`,
	)

	browserStyleCandidate := encodeICEFixture(
		`{"candidate":"candidate:1 1 UDP 2122260223 192.0.2.1 5000 typ host","sdpMid":"0","sdpMLineIndex":0}`,
	)

	tests := []struct {
		name    string
		payload string
		encoded string
		valid   bool
	}{
		{
			name:    "Pion candidate",
			payload: icePayloadFixture(pionCandidate),
			encoded: pionCandidate,
			valid:   true,
		},
		{
			name:    "IPv6 candidate",
			payload: icePayloadFixture(ipv6Candidate),
			encoded: ipv6Candidate,
			valid:   true,
		},
		{
			name:    "browser style candidate",
			payload: icePayloadFixture(browserStyleCandidate),
			encoded: browserStyleCandidate,
			valid:   true,
		},
		{
			name:    "explicit end of candidates",
			payload: icePayloadFixture(""),
			encoded: "",
			valid:   true,
		},
		{
			name:    "empty payload",
			payload: "",
		},
		{
			name:    "null payload",
			payload: `null`,
		},
		{
			name:    "empty object",
			payload: `{}`,
		},
		{
			name:    "malformed outer JSON",
			payload: `{"Peer":`,
		},
		{
			name:    "missing peer",
			payload: `{"IceBase64Encoded":""}`,
		},
		{
			name:    "missing token",
			payload: `{"Peer":{"GameId":65,"PlayerId":101},"IceBase64Encoded":""}`,
		},
		{
			name:    "empty token",
			payload: `{"Peer":{"Token":"","GameId":65,"PlayerId":101},"IceBase64Encoded":""}`,
		},
		{
			name:    "invalid game ID",
			payload: `{"Peer":{"Token":"AAA","GameId":0,"PlayerId":101},"IceBase64Encoded":""}`,
		},
		{
			name:    "invalid player ID",
			payload: `{"Peer":{"Token":"AAA","GameId":65,"PlayerId":-1},"IceBase64Encoded":""}`,
		},
		{
			name:    "missing encoded candidate",
			payload: `{"Peer":{"Token":"AAA","GameId":65,"PlayerId":101}}`,
		},
		{
			name:    "null encoded candidate",
			payload: `{"Peer":{"Token":"AAA","GameId":65,"PlayerId":101},"IceBase64Encoded":null}`,
		},
		{
			name:    "numeric encoded candidate",
			payload: `{"Peer":{"Token":"AAA","GameId":65,"PlayerId":101},"IceBase64Encoded":123}`,
		},
		{
			name:    "invalid Base64",
			payload: icePayloadFixture("not-valid-base64!"),
		},
		{
			name: "invalid inner JSON",
			payload: icePayloadFixture(
				encodeICEFixture(`{"candidate":`),
			),
		},
		{
			name: "null inner JSON",
			payload: icePayloadFixture(
				encodeICEFixture(`null`),
			),
		},
		{
			name: "array inner JSON",
			payload: icePayloadFixture(
				encodeICEFixture(`[]`),
			),
		},
		{
			name: "missing inner candidate",
			payload: icePayloadFixture(
				encodeICEFixture(`{"sdpMLineIndex":0}`),
			),
		},
		{
			name: "null inner candidate",
			payload: icePayloadFixture(
				encodeICEFixture(`{"candidate":null}`),
			),
		},
		{
			name: "empty inner candidate",
			payload: icePayloadFixture(
				encodeICEFixture(`{"candidate":""}`),
			),
		},
		{
			name: "numeric inner candidate",
			payload: icePayloadFixture(
				encodeICEFixture(`{"candidate":123}`),
			),
		},
		{
			name: "invalid candidate prefix",
			payload: icePayloadFixture(
				encodeICEFixture(`{"candidate":"invalid"}`),
			),
		},
		{
			name: "negative media line index",
			payload: icePayloadFixture(
				encodeICEFixture(`{"candidate":"candidate:example","sdpMLineIndex":-1}`),
			),
		},
		{
			name: "overflow media line index",
			payload: icePayloadFixture(
				encodeICEFixture(`{"candidate":"candidate:example","sdpMLineIndex":65536}`),
			),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			candidate, err := decodeOrakkiICECandidate(
				[]byte(tc.payload),
			)

			if !tc.valid {
				require.Error(t, err)
				require.Equal(t, models.IceCandidate{}, candidate)
				return
			}

			require.NoError(t, err)
			require.Equal(t, "AAA", candidate.Peer.Token)
			require.Equal(t, int64(65), candidate.Peer.GameId)
			require.Equal(t, int64(101), candidate.Peer.PlayerId)
			require.Equal(t, tc.encoded, candidate.IceBase64Encoded)
			require.Zero(t, candidate.Seq)
		})
	}
}
