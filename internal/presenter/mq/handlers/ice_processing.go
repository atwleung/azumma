package handlers

func (h *SignalingHandler) processOrakkiIceCandidate(
	payload []byte,
) error {
	candidate, err := decodeOrakkiICECandidate(payload)
	if err != nil {
		return err
	}

	return h.SignalingUseCase.OnOrakkiIceCandidate(candidate)
}
