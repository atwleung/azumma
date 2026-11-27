package usecases

import (
	"errors"
	"testing"

	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/oraksil/azumma/internal/domain/services"
	"github.com/stretchr/testify/require"
)

type ownershipTestDriver struct {
	MockK8SOrakkiDriver
	instanceID string
	ownerID    string
	failure    error
	calls      int
}

func (d *ownershipTestDriver) ValidateOwnership(
	instanceID, ownerID string,
) error {
	d.calls++

	if d.failure != nil {
		return d.failure
	}

	if instanceID != d.instanceID ||
		ownerID != d.ownerID {
		return errors.New("ownership mismatch")
	}

	return nil
}

func TestValidateGameOwnership(t *testing.T) {
	conf := &services.ServiceConfig{
		StaticOrakkiPool: "tndrcade=orakki-static",
	}

	game := &models.Game{
		Id: 65,
		Orakki: &models.Orakki{
			Id: "orakki-static",
		},
	}

	driver := &ownershipTestDriver{
		instanceID: "orakki-static",
		ownerID:    "orakki-65",
	}

	t.Run("current owner", func(t *testing.T) {
		require.NoError(t,
			validateGameOwnership(conf, driver, game))
	})

	t.Run("historical owner", func(t *testing.T) {
		oldGame := *game
		oldGame.Id = 64

		require.Error(t,
			validateGameOwnership(conf, driver, &oldGame))
	})

	t.Run("wrong emulator", func(t *testing.T) {
		wrongGame := *game
		wrongGame.Orakki = &models.Orakki{
			Id: "orakki-1943b",
		}

		require.Error(t,
			validateGameOwnership(conf, driver, &wrongGame))
	})

	t.Run("database unavailable", func(t *testing.T) {
		unavailable := errors.New("database unavailable")
		failedDriver := &ownershipTestDriver{
			failure: unavailable,
		}

		err := validateGameOwnership(
			conf, failedDriver, game,
		)

		require.Equal(t, unavailable, err)
	})

	t.Run("missing validator", func(t *testing.T) {
		require.Error(t, validateGameOwnership(
			conf, new(MockK8SOrakkiDriver), game,
		))
	})

	t.Run("missing driver", func(t *testing.T) {
		require.Error(t,
			validateGameOwnership(conf, nil, game))
	})

	t.Run("missing game", func(t *testing.T) {
		require.Error(t,
			validateGameOwnership(conf, driver, nil))
	})

	t.Run("missing emulator", func(t *testing.T) {
		require.Error(t, validateGameOwnership(
			conf, driver, &models.Game{Id: 65},
		))
	})

	t.Run("invalid game ID", func(t *testing.T) {
		invalidGame := *game
		invalidGame.Id = 0

		require.Error(t, validateGameOwnership(
			conf, driver, &invalidGame,
		))
	})

	t.Run("missing configuration", func(t *testing.T) {
		require.Error(t,
			validateGameOwnership(nil, driver, game))
	})

	t.Run("conflicting modes", func(t *testing.T) {
		conflicting := *conf
		conflicting.StaticOrakkiId = "orakki-static"

		require.Error(t, validateGameOwnership(
			&conflicting, driver, game,
		))
	})

	t.Run("legacy static compatibility", func(t *testing.T) {
		legacy := &services.ServiceConfig{
			StaticOrakkiId: "orakki-static",
		}

		require.NoError(t,
			validateGameOwnership(legacy, nil, game))
	})

	t.Run("Kubernetes compatibility", func(t *testing.T) {
		kubernetes := &services.ServiceConfig{}

		require.NoError(t,
			validateGameOwnership(kubernetes, nil, game))
	})

	require.Equal(t, 3, driver.calls)
}
