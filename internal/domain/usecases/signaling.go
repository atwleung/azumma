package usecases

import (
	"encoding/json"
	"errors"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/domain/services"
	"github.com/oraksil/azumma/pkg/utils"

	"time"
)

type SignalingUseCase struct {
	OrakkiDriver   services.OrakkiDriver
	ServiceConfig  *services.ServiceConfig
	MessageService services.MessageService
	GameRepo       models.GameRepository
	SignalingRepo  models.SignalingRepository
}

func (uc *SignalingUseCase) NewOffer(
	gameId int64,
	token, b64EncodedOffer string,
	sessionCtx services.SessionContext,
) (*models.SdpInfo, error) {
	var offer map[string]interface{}
	if err := utils.DecodeFromB64EncodedJsonStr(
		b64EncodedOffer, &offer,
	); err != nil {
		return nil, err
	}

	if v, ok := offer["type"].(string); !ok || v != "offer" {
		return nil, errors.New("invalid sdp type")
	}

	if token == "" {
		return nil, errors.New("missing signaling token")
	}

	session, err := getSignalingSession(sessionCtx)
	if err != nil {
		return nil, err
	}

	game, err := uc.getAuthorizedSignalingGame(gameId)
	if err != nil {
		return nil, err
	}

	if game.Orakki.State != models.OrakkiStateReady {
		return nil, errors.New("game machine is not ready for signaling")
	}

	peer := models.PeerInfo{
		Token:    token,
		GameId:   game.Id,
		PlayerId: session.Player.Id,
	}

	resp, err := uc.MessageService.Request(
		game.Orakki.Id,
		models.MsgSetupWithNewOffer,
		models.SdpInfo{
			Peer:             peer,
			SdpBase64Encoded: b64EncodedOffer,
		},
		10*time.Second,
	)
	if err != nil {
		return nil, err
	}

	respBytes, ok := resp.([]byte)
	if !ok || len(respBytes) == 0 {
		return nil, errors.New("missing SDP response")
	}

	var answer models.SdpInfo
	if err := json.Unmarshal(respBytes, &answer); err != nil {
		return nil, err
	}

	if answer.SdpBase64Encoded == "" {
		return nil, errors.New("empty SDP answer")
	}

	if answer.Peer != peer {
		return nil, errors.New("SDP response peer mismatch")
	}

	return &answer, nil
}

func (uc *SignalingUseCase) GetOrakkiIceCandidates(
	gameId int64,
	token string,
	lastSeq int64,
	sessionCtx services.SessionContext,
) ([]*models.IceCandidate, error) {

	if token == "" {
		return nil, errors.New("missing signaling token")
	}

	if lastSeq < 0 {
		return nil, errors.New("invalid signaling sequence")
	}

	session, err := getSignalingSession(sessionCtx)
	if err != nil {
		return nil, err
	}

	game, err := uc.getAuthorizedSignalingGame(gameId)
	if err != nil {
		return nil, err
	}

	playerId := session.Player.Id

	signalings, err := uc.SignalingRepo.FindByPeer(
		game.Id, playerId, token, lastSeq,
	)
	if err != nil {
		return nil, err
	}

	iceCandidates := make(
		[]*models.IceCandidate, 0, len(signalings),
	)

	previousSeq := lastSeq

	for _, s := range signalings {
		if s == nil ||
			s.GameId != game.Id ||
			s.PlayerId != playerId ||
			s.Token != token {
			return nil, errors.New("ICE candidate peer mismatch")
		}

		if s.Id <= previousSeq {
			return nil, errors.New("invalid ICE candidate sequence")
		}

		iceCandidates = append(iceCandidates, &models.IceCandidate{
			Peer: models.PeerInfo{
				Token:    s.Token,
				GameId:   s.GameId,
				PlayerId: s.PlayerId,
			},
			IceBase64Encoded: s.Data,
			Seq:              s.Id,
		})

		previousSeq = s.Id
	}

	return iceCandidates, nil
}

func (uc *SignalingUseCase) OnOrakkiIceCandidate(
	iceCandidate models.IceCandidate,
) error {
	if iceCandidate.Peer.Token == "" {
		return errors.New("missing signaling token")
	}

	if iceCandidate.Peer.PlayerId <= 0 {
		return errors.New("invalid signaling player")
	}

	game, err := uc.getAuthorizedSignalingGame(
		iceCandidate.Peer.GameId,
	)
	if err != nil {
		return err
	}

	signaling := models.Signaling{
		Token:    iceCandidate.Peer.Token,
		GameId:   game.Id,
		PlayerId: iceCandidate.Peer.PlayerId,
		Data:     iceCandidate.IceBase64Encoded,
	}

	_, err = uc.SignalingRepo.Save(&signaling)
	return err
}

func (uc *SignalingUseCase) OnPlayerIceCandidate(
	gameId int64,
	token, b64EncodedIceCandidate string,
	sessionCtx services.SessionContext,
) error {
	if token == "" {
		return errors.New("missing signaling token")
	}

	session, err := getSignalingSession(sessionCtx)
	if err != nil {
		return err
	}

	game, err := uc.getAuthorizedSignalingGame(gameId)
	if err != nil {
		return err
	}

	peer := models.PeerInfo{
		Token:    token,
		GameId:   game.Id,
		PlayerId: session.Player.Id,
	}

	resp, err := uc.MessageService.Request(
		game.Orakki.Id,
		models.MsgRemoteIceCandidate,
		models.IceCandidate{
			Peer:             peer,
			IceBase64Encoded: b64EncodedIceCandidate,
		},
		5*time.Second,
	)

	if err != nil {
		return err
	}

	return validateICEAcknowledgment(resp, peer)
}

func validateICEAcknowledgment(
	resp interface{},
	expectedPeer models.PeerInfo,
) error {
	payload, ok := resp.([]byte)
	if !ok {
		return errors.New("unexpected ICE acknowledgment type")
	}

	if len(payload) == 0 {
		return errors.New("missing ICE acknowledgment")
	}

	var result *models.IceCandidateResult

	if err := json.Unmarshal(payload, &result); err != nil {
		return errors.New("invalid ICE acknowledgment JSON")
	}

	if result == nil {
		return errors.New("null ICE acknowledgment")
	}

	if result.Peer != expectedPeer {
		return errors.New("ICE acknowledgment peer mismatch")
	}

	if !result.Success {
		return errors.New("ICE candidate rejected by Orakki")
	}

	if result.Error != "" {
		return errors.New("contradictory ICE acknowledgment")
	}

	return nil
}

func (uc *SignalingUseCase) CreateUserAuth(userId string) (*models.TurnAuth, error) {
	username, password := utils.NewTurnAuth(
		userId,
		uc.ServiceConfig.TurnServerSecretKey,
		uc.ServiceConfig.TurnServerTTL,
	)

	return &models.TurnAuth{
		Username: username,
		Password: password,
	}, nil
}

func (uc *SignalingUseCase) getAuthorizedSignalingGame(
	gameId int64,
) (*models.Game, error) {
	if gameId <= 0 {
		return nil, errors.New("invalid game ID")
	}

	game, err := uc.GameRepo.GetById(gameId)
	if err != nil {
		return nil, err
	}

	if game == nil || game.Id != gameId ||
		game.Orakki == nil || game.Orakki.Id == "" {
		return nil, errors.New("invalid game emulator context")
	}

	if err := validateGameOwnership(
		uc.ServiceConfig, uc.OrakkiDriver, game,
	); err != nil {
		return nil, err
	}

	return game, nil
}

func getSignalingSession(
	sessionCtx services.SessionContext,
) (*models.Session, error) {
	if sessionCtx == nil {
		return nil, errors.New("missing signaling session")
	}

	session, err := sessionCtx.GetSession()
	if err != nil {
		return nil, err
	}

	if session == nil || session.Player == nil ||
		session.Player.Id <= 0 {
		return nil, errors.New("invalid signaling player")
	}

	return session, nil
}
