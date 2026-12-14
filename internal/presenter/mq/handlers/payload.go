package handlers

import (
	"encoding/json"
	"errors"

	"github.com/oraksil/azumma/internal/domain/models"
)

func decodePlayerParticipation(
	payload []byte,
) (models.PlayerParticipation, error) {
	var participation models.PlayerParticipation

	if err := json.Unmarshal(payload, &participation); err != nil {
		return models.PlayerParticipation{},
			errors.New("invalid player participation JSON")
	}

	if participation.GameId <= 0 {
		return models.PlayerParticipation{},
			errors.New("invalid participation game ID")
	}

	if participation.PlayerId <= 0 {
		return models.PlayerParticipation{},
			errors.New("invalid participation player ID")
	}

	return participation, nil
}
