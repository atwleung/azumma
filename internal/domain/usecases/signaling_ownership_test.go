package usecases

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/domain/services"
	"github.com/stretchr/testify/require"
)

func newSignalingOwnershipFixture() (
	*SignalingUseCase,
	*models.Game,
	*ownershipTestDriver,
	*MockGameRepository,
	*MockMessageService,
) {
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

	driver := &ownershipTestDriver{
		instanceID: "orakki-static",
		ownerID:    "orakki-65",
	}

	gameRepo := new(MockGameRepository)
	msgSvc := new(MockMessageService)

	uc := &SignalingUseCase{
		ServiceConfig: &services.ServiceConfig{
			StaticOrakkiPool: "tndrcade=orakki-static",
		},
		OrakkiDriver:   driver,
		GameRepo:       gameRepo,
		MessageService: msgSvc,
	}

	return uc, game, driver, gameRepo, msgSvc
}

func signalingTestSession(playerID int64) *MockSessionContext {
	ctx := new(MockSessionContext)
	ctx.On("GetSession").Return(&models.Session{
		Player: &models.Player{Id: playerID},
	}, nil).Once()
	return ctx
}

func signalingTestOffer() string {
	return base64.StdEncoding.EncodeToString(
		[]byte(`{"type":"offer","sdp":"test-offer"}`),
	)
}

func TestSignalingOwnershipTwoPlayers(t *testing.T) {
	uc, game, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	offer := signalingTestOffer()

	// Player 102 is deliberately not yet in game.Players.
	players := []models.PeerInfo{
		{GameId: 65, PlayerId: 101, Token: "AAA"},
		{GameId: 65, PlayerId: 102, Token: "BBB"},
	}

	for _, peer := range players {
		gameRepo.On("GetById", int64(65)).
			Return(game, nil).Once()

		expectedAnswer := models.SdpInfo{
			Peer: peer,
			SdpBase64Encoded: base64.StdEncoding.EncodeToString(
				[]byte(`{"type":"answer","sdp":"test-answer"}`),
			),
		}

		response, err := json.Marshal(expectedAnswer)
		require.NoError(t, err)

		msgSvc.On(
			"Request",
			"orakki-static",
			models.MsgSetupWithNewOffer,
			models.SdpInfo{
				Peer:             peer,
				SdpBase64Encoded: offer,
			},
			10*time.Second,
		).Return(response, nil).Once()

		ctx := signalingTestSession(peer.PlayerId)

		answer, err := uc.NewOffer(
			65, peer.Token, offer, ctx,
		)

		require.NoError(t, err)
		require.NotNil(t, answer)
		require.Equal(t, expectedAnswer, *answer)

		ctx.AssertExpectations(t)
	}

	require.Equal(t, 2, driver.calls)

	// SDP negotiation must not alter game membership.
	require.Len(t, game.Players, 1)
	require.Equal(t, int64(101), game.Players[0].Id)

	gameRepo.AssertExpectations(t)
	msgSvc.AssertExpectations(t)
}

func TestSignalingOwnershipRejectHistoricalGame(t *testing.T) {
	uc, game, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	game.Id = 64

	gameRepo.On("GetById", int64(64)).
		Return(game, nil).Once()

	answer, err := uc.NewOffer(
		64, "OLD", signalingTestOffer(),
		signalingTestSession(101),
	)

	require.Error(t, err)
	require.Nil(t, answer)
	require.Equal(t, 1, driver.calls)

	msgSvc.AssertNumberOfCalls(t, "Request", 0)
	gameRepo.AssertExpectations(t)
}

func TestSignalingOwnershipRejectUnavailableStore(t *testing.T) {
	uc, game, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	driver.failure = errors.New("database unavailable")

	gameRepo.On("GetById", int64(65)).
		Return(game, nil).Once()

	answer, err := uc.NewOffer(
		65, "AAA", signalingTestOffer(),
		signalingTestSession(101),
	)

	require.Equal(t, driver.failure, err)
	require.Nil(t, answer)
	require.Equal(t, 1, driver.calls)

	msgSvc.AssertNumberOfCalls(t, "Request", 0)
	gameRepo.AssertExpectations(t)
}

func TestSignalingOwnershipRejectMalformedOffer(t *testing.T) {
	uc, _, driver, gameRepo, msgSvc :=
		newSignalingOwnershipFixture()

	for _, raw := range []string{
		`{"type":123}`,
		`{"type":null}`,
		`{"type":[]}`,
		`{"type":"answer"}`,
		`{}`,
		`not-json`,
	} {
		offer := base64.StdEncoding.EncodeToString(
			[]byte(raw),
		)

		ctx := new(MockSessionContext)

		answer, err := uc.NewOffer(
			65, "AAA", offer, ctx,
		)

		require.Error(t, err)
		require.Nil(t, answer)
		ctx.AssertNumberOfCalls(t, "GetSession", 0)
	}

	require.Zero(t, driver.calls)
	gameRepo.AssertNumberOfCalls(t, "GetById", 0)
	msgSvc.AssertNumberOfCalls(t, "Request", 0)
}

func TestSignalingOwnershipRejectInvalidResponse(t *testing.T) {
	peer := models.PeerInfo{
		GameId: 65, PlayerId: 101, Token: "AAA",
	}

	validAnswer := models.SdpInfo{
		Peer: peer,
		SdpBase64Encoded: base64.StdEncoding.EncodeToString(
			[]byte(`{"type":"answer","sdp":"test-answer"}`),
		),
	}

	wrongPlayer := validAnswer
	wrongPlayer.Peer.PlayerId = 102

	wrongGame := validAnswer
	wrongGame.Peer.GameId = 64

	wrongToken := validAnswer
	wrongToken.Peer.Token = "BBB"

	emptyAnswer := validAnswer
	emptyAnswer.SdpBase64Encoded = ""

	encode := func(answer models.SdpInfo) []byte {
		data, err := json.Marshal(answer)
		require.NoError(t, err)
		return data
	}

	cases := []struct {
		name     string
		response interface{}
		rpcError error
	}{
		{"nil response", nil, nil},
		{"empty bytes", []byte{}, nil},
		{"wrong response type", "not bytes", nil},
		{"malformed JSON", []byte("{"), nil},
		{"JSON null", []byte("null"), nil},
		{"wrong player", encode(wrongPlayer), nil},
		{"wrong game", encode(wrongGame), nil},
		{"wrong token", encode(wrongToken), nil},
		{"empty SDP", encode(emptyAnswer), nil},
		{"RPC failure", nil, errors.New("RPC failed")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			uc, game, driver, gameRepo, msgSvc :=
				newSignalingOwnershipFixture()

			offer := signalingTestOffer()

			gameRepo.On("GetById", int64(65)).
				Return(game, nil).Once()

			msgSvc.On(
				"Request",
				"orakki-static",
				models.MsgSetupWithNewOffer,
				models.SdpInfo{
					Peer:             peer,
					SdpBase64Encoded: offer,
				},
				10*time.Second,
			).Return(tc.response, tc.rpcError).Once()

			answer, err := uc.NewOffer(
				65, "AAA", offer,
				signalingTestSession(101),
			)

			require.Error(t, err)
			require.Nil(t, answer)
			require.Equal(t, 1, driver.calls)

			gameRepo.AssertExpectations(t)
			msgSvc.AssertExpectations(t)
		})
	}
}
