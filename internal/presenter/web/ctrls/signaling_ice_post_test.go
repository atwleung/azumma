package ctrls

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

func TestHTTPICEPostAcknowledgment(t *testing.T) {
	peer := models.PeerInfo{
		GameId:   65,
		PlayerId: 101,
		Token:    "AAA",
	}

	candidate := base64.StdEncoding.EncodeToString(
		[]byte(`{"candidate":"candidate:1 1 UDP 2122260223 192.0.2.1 5000 typ host"}`),
	)

	encode := func(result models.IceCandidateResult) []byte {
		payload, err := json.Marshal(result)
		require.NoError(t, err)
		return payload
	}

	wrongPeer := peer
	wrongPeer.PlayerId = 102

	cases := []struct {
		name     string
		response interface{}
		rpcErr   error
		success  bool
	}{
		{
			name: "accepted",
			response: encode(models.IceCandidateResult{
				Peer:    peer,
				Success: true,
			}),
			success: true,
		},
		{
			name: "explicit rejection",
			response: encode(models.IceCandidateResult{
				Peer:  peer,
				Error: "ICE candidate rejected",
			}),
		},
		{
			name:     "missing acknowledgment",
			response: []byte(nil),
		},
		{
			name:     "legacy null",
			response: []byte("null"),
		},
		{
			name:     "malformed acknowledgment",
			response: []byte("{"),
		},
		{
			name: "wrong peer",
			response: encode(models.IceCandidateResult{
				Peer:    wrongPeer,
				Success: true,
			}),
		},
		{
			name: "transport failure",
			rpcErr: errors.New(
				"synthetic RPC transport failure",
			),
		},
		{
			name: "contradictory acknowledgment",
			response: encode(models.IceCandidateResult{
				Peer:    peer,
				Success: true,
				Error:   "unexpected failure",
			}),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newHTTPICEFixtureWithRPC(t, 1)

			session := f.login(t, "101")

			f.gameRepo.On("GetById", int64(65)).
				Return(f.game, nil).Once()

			f.msgSvc.On(
				"Request",
				"orakki-static",
				models.MsgRemoteIceCandidate,
				models.IceCandidate{
					Peer:             peer,
					IceBase64Encoded: candidate,
				},
				5*time.Second,
			).Return(tc.response, tc.rpcErr).Once()

			body, err := json.Marshal(map[string]string{
				"token":         peer.Token,
				"ice_candidate": candidate,
			})
			require.NoError(t, err)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/games/65/signaling/ice",
				bytes.NewReader(body),
			)

			req.Header.Set(
				"Content-Type",
				"application/json",
			)
			req.AddCookie(session)

			rec := httptest.NewRecorder()
			f.router.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code)

			require.Contains(
				t,
				rec.Header().Get("Content-Type"),
				"application/json",
			)

			if tc.success {
				var result struct {
					Status string `json:"status"`
				}

				require.NoError(t, json.Unmarshal(
					rec.Body.Bytes(), &result,
				))

				require.Equal(
					t, "success", result.Status,
				)
			} else {
				require.JSONEq(t, `{
					"status":"fail",
					"data":{
						"code":400,
						"message":"failed to post ice candidate"
					}
				}`, rec.Body.String())
			}

			require.Equal(t, 1, f.driver.calls)

			f.iceRepo.AssertNumberOfCalls(
				t, "FindByPeer", 0,
			)
		})
	}
}
