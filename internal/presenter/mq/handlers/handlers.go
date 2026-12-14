package handlers

import (
	"log"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/domain/usecases"
	"github.com/sangwonl/mqrpc"
)

type GameHandler struct {
	GameCtrlUseCase *usecases.GameCtrlUseCase
}

func (h *GameHandler) handlePlayerJoined(ctx *mqrpc.Context) interface{} {
	if err := h.processPlayerJoined(ctx.GetMessage().Payload); err != nil {
		log.Printf("MQ message processing failed: %s", models.MsgPlayerJoined)
	}

	return nil
}

func (h *GameHandler) handlePlayerJoinFailed(ctx *mqrpc.Context) interface{} {
	return nil
}

func (h *GameHandler) handlePlayerLeft(ctx *mqrpc.Context) interface{} {
	if err := h.processPlayerLeft(ctx.GetMessage().Payload); err != nil {
		log.Printf("MQ message processing failed: %s", models.MsgPlayerLeft)
	}

	return nil
}

func (h *GameHandler) Routes() []Route {
	return []Route{
		{MsgType: models.MsgPlayerJoined, Handler: h.handlePlayerJoined},
		{MsgType: models.MsgPlayerLeft, Handler: h.handlePlayerLeft},
	}
}

type SignalingHandler struct {
	SignalingUseCase *usecases.SignalingUseCase
}

func (h *SignalingHandler) handleOrakkiIceCandidate(ctx *mqrpc.Context) interface{} {
	if err := h.processOrakkiIceCandidate(ctx.GetMessage().Payload); err != nil {
		log.Printf("MQ message processing failed: %s", models.MsgRemoteIceCandidate)
	}
	return nil
}

func (h *SignalingHandler) Routes() []Route {
	return []Route{
		{MsgType: models.MsgRemoteIceCandidate, Handler: h.handleOrakkiIceCandidate},
	}
}
