package usecases

import (
	"errors"
	"fmt"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/domain/services"
)

func validateGameOwnership(
	conf *services.ServiceConfig,
	driver services.OrakkiDriver,
	game *models.Game,
) error {
	if conf == nil {
		return errors.New("service configuration unavailable")
	}

	if conf.StaticOrakkiPool == "" {
		return nil
	}

	if conf.StaticOrakkiId != "" {
		return errors.New("conflicting emulator provisioning modes")
	}

	if game == nil || game.Id <= 0 ||
		game.Orakki == nil || game.Orakki.Id == "" {
		return errors.New("invalid game emulator context")
	}

	validator, ok := driver.(services.OrakkiOwnershipValidator)
	if !ok {
		return errors.New("emulator ownership validator unavailable")
	}

	ownerID := fmt.Sprintf("orakki-%d", game.Id)

	return validator.ValidateOwnership(
		game.Orakki.Id,
		ownerID,
	)
}
