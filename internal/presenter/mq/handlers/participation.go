package handlers

func (h *GameHandler) processPlayerJoined(
	payload []byte,
) error {
	participation, err := decodePlayerParticipation(payload)
	if err != nil {
		return err
	}

	_, err = h.GameCtrlUseCase.JoinGame(
		participation.GameId,
		participation.PlayerId,
	)

	return err
}

func (h *GameHandler) processPlayerLeft(
	payload []byte,
) error {
	participation, err := decodePlayerParticipation(payload)
	if err != nil {
		return err
	}

	return h.GameCtrlUseCase.LeaveGame(
		participation.GameId,
		participation.PlayerId,
	)
}
