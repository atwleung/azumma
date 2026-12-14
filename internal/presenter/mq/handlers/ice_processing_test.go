package handlers

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/domain/services"
	"github.com/oraksil/azumma/internal/domain/usecases"
	"github.com/stretchr/testify/require"
)

type iceProcessingTestDriver struct {
	failure      error
	calls        int
	lastInstance string
	lastOwner    string
}

func (d *iceProcessingTestDriver) RunInstance(
	id, romName string,
) (string, error) {
	panic("unexpected RunInstance")
}

func (d *iceProcessingTestDriver) DeleteInstance(
	id string,
) error {
	panic("unexpected DeleteInstance")
}

func (d *iceProcessingTestDriver) ValidateOwnership(
	instanceID, ownerID string,
) error {
	d.calls++
	d.lastInstance = instanceID
	d.lastOwner = ownerID
	return d.failure
}

func TestProcessOrakkiIceCandidate(t *testing.T) {
	pionCandidate := encodeICEFixture(
		`{"candidate":"candidate:foundation 1 udp 2122260223 192.0.2.1 5000 typ host","sdpMLineIndex":0,"usernameFragment":""}`,
	)

	ipv6Candidate := encodeICEFixture(
		`{"candidate":"candidate:foundation 1 udp 2122260223 2001:db8::1 5000 typ host","sdpMLineIndex":0,"usernameFragment":""}`,
	)

	domainFailure := errors.New("synthetic domain failure")

	suppliedSequence, err := json.Marshal(models.IceCandidate{
		Peer: models.PeerInfo{
			Token:    "AAA",
			GameId:   65,
			PlayerId: 101,
		},
		IceBase64Encoded: pionCandidate,
		Seq:              999999,
	})
	require.NoError(t, err)

	tests := []struct {
		name             string
		payload          string
		encoded          string
		invalid          bool
		gameFailure      bool
		ownershipFailure bool
		saveFailure      bool
	}{
		{
			name:    "valid Pion candidate",
			payload: icePayloadFixture(pionCandidate),
			encoded: pionCandidate,
		},
		{
			name:    "valid IPv6 candidate",
			payload: icePayloadFixture(ipv6Candidate),
			encoded: ipv6Candidate,
		},
		{
			name:    "explicit completion marker",
			payload: icePayloadFixture(""),
			encoded: "",
		},
		{
			name:    "publisher supplied sequence ignored",
			payload: string(suppliedSequence),
			encoded: pionCandidate,
		},
		{
			name:    "malformed outer JSON",
			payload: `{"Peer":`,
			invalid: true,
		},
		{
			name:    "missing encoded candidate",
			payload: `{"Peer":{"Token":"AAA","GameId":65,"PlayerId":101}}`,
			invalid: true,
		},
		{
			name:    "null encoded candidate",
			payload: `{"Peer":{"Token":"AAA","GameId":65,"PlayerId":101},"IceBase64Encoded":null}`,
			invalid: true,
		},
		{
			name:    "invalid Base64",
			payload: icePayloadFixture("invalid!"),
			invalid: true,
		},
		{
			name: "invalid inner JSON",
			payload: icePayloadFixture(
				encodeICEFixture(`{"candidate":`),
			),
			invalid: true,
		},
		{
			name:    "invalid peer identity",
			payload: `{"Peer":{"Token":"AAA","GameId":65,"PlayerId":0},"IceBase64Encoded":""}`,
			invalid: true,
		},
		{
			name:    "partially decoded outer JSON",
			payload: `{"Peer":{"Token":"AAA","GameId":65,"PlayerId":101},"IceBase64Encoded":"","Seq":"invalid"}`,
			invalid: true,
		},
		{
			name:        "game repository failure",
			payload:     icePayloadFixture(pionCandidate),
			encoded:     pionCandidate,
			gameFailure: true,
		},
		{
			name:             "ownership failure",
			payload:          icePayloadFixture(pionCandidate),
			encoded:          pionCandidate,
			ownershipFailure: true,
		},
		{
			name:        "signaling persistence failure",
			payload:     icePayloadFixture(pionCandidate),
			encoded:     pionCandidate,
			saveFailure: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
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
					{Id: 101},
				},
			}

			gameRepo := new(usecases.MockGameRepository)
			signalingRepo := new(usecases.MockSignalingRepository)
			driver := &iceProcessingTestDriver{}

			handler := &SignalingHandler{
				SignalingUseCase: &usecases.SignalingUseCase{
					ServiceConfig: &services.ServiceConfig{
						StaticOrakkiPool: "tndrcade=orakki-static",
					},
					OrakkiDriver:  driver,
					GameRepo:      gameRepo,
					SignalingRepo: signalingRepo,
				},
			}

			expectedRecord := &models.Signaling{
				Id:       0,
				Token:    "AAA",
				GameId:   65,
				PlayerId: 101,
				Data:     tc.encoded,
			}

			if !tc.invalid {
				if tc.gameFailure {
					gameRepo.On(
						"GetById", int64(65),
					).Return(
						(*models.Game)(nil),
						domainFailure,
					).Once()
				} else {
					gameRepo.On(
						"GetById", int64(65),
					).Return(game, nil).Once()
				}

				if tc.ownershipFailure {
					driver.failure = domainFailure
				}

				if !tc.gameFailure && !tc.ownershipFailure {
					if tc.saveFailure {
						signalingRepo.On(
							"Save", expectedRecord,
						).Return(
							(*models.Signaling)(nil),
							domainFailure,
						).Once()
					} else {
						savedRecord := *expectedRecord
						savedRecord.Id = 42

						signalingRepo.On(
							"Save", expectedRecord,
						).Return(
							&savedRecord, nil,
						).Once()
					}
				}
			}

			err := handler.processOrakkiIceCandidate(
				[]byte(tc.payload),
			)

			switch {
			case tc.invalid:
				require.Error(t, err)
				require.Empty(t, gameRepo.Calls)
				require.Empty(t, signalingRepo.Calls)
				require.Zero(t, driver.calls)

			case tc.gameFailure:
				require.True(t, errors.Is(err, domainFailure))
				require.Empty(t, signalingRepo.Calls)
				require.Zero(t, driver.calls)

			case tc.ownershipFailure:
				require.Error(t, err)
				require.Empty(t, signalingRepo.Calls)
				require.Equal(t, 1, driver.calls)

			case tc.saveFailure:
				require.True(t, errors.Is(err, domainFailure))
				require.Equal(t, 1, driver.calls)
				signalingRepo.AssertNumberOfCalls(t, "Save", 1)

			default:
				require.NoError(t, err)
				require.Equal(t, 1, driver.calls)
				signalingRepo.AssertNumberOfCalls(t, "Save", 1)
			}

			if driver.calls > 0 {
				require.Equal(t, "orakki-static", driver.lastInstance)
				require.Equal(t, "orakki-65", driver.lastOwner)
			}

			gameRepo.AssertExpectations(t)
			signalingRepo.AssertExpectations(t)
		})
	}
}
