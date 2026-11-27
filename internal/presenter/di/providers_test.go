package di

import (
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/oraksil/azumma/internal/domain/services"
	"github.com/oraksil/azumma/pkg/drivers"
	"github.com/stretchr/testify/require"
)

func TestSelectOrakkiDriverLegacyStatic(t *testing.T) {
	conf := &services.ServiceConfig{
		StaticOrakkiId: "orakki-static",
	}

	drv, err := selectOrakkiDriver(conf, nil)

	require.NoError(t, err)
	require.IsType(t, &drivers.LegacyStaticOrakkiDriver{}, drv)

	id, err := drv.RunInstance("orakki-65", "tndrcade")

	require.NoError(t, err)
	require.Equal(t, "orakki-static", id)
}

func TestSelectOrakkiDriverStaticPool(t *testing.T) {
	conf := &services.ServiceConfig{
		StaticOrakkiPool: "tndrcade=orakki-static,bublbobl=orakki-bublbobl,1943b=orakki-1943b",
	}

	db, err := sqlx.Open("mysql",
		"test:test@tcp(127.0.0.1:3306)/reservation_test")
	require.NoError(t, err)
	defer db.Close()

	drv, err := selectOrakkiDriver(conf, db)

	require.NoError(t, err)
	require.IsType(t, &drivers.StaticPoolOrakkiDriver{}, drv)
}

func TestSelectOrakkiDriverConflictingModes(t *testing.T) {
	conf := &services.ServiceConfig{
		StaticOrakkiId:   "orakki-static",
		StaticOrakkiPool: "tndrcade=orakki-static",
	}

	drv, err := selectOrakkiDriver(conf, nil)

	require.Error(t, err)
	require.Nil(t, drv)
	require.Contains(t, err.Error(), "mutually exclusive")
}

func TestSelectOrakkiDriverInvalidPool(t *testing.T) {
	db, err := sqlx.Open("mysql",
		"test:test@tcp(127.0.0.1:3306)/reservation_test")
	require.NoError(t, err)
	defer db.Close()

	conf := &services.ServiceConfig{
		StaticOrakkiPool: "invalid-mapping",
	}

	drv, err := selectOrakkiDriver(conf, db)

	require.Error(t, err)
	require.Nil(t, drv)
}

func TestSelectOrakkiDriverMissingDatabase(t *testing.T) {
	conf := &services.ServiceConfig{
		StaticOrakkiPool: "tndrcade=orakki-static",
	}

	drv, err := selectOrakkiDriver(conf, nil)

	require.Error(t, err)
	require.Nil(t, drv)
	require.Contains(t, err.Error(), "MySQL database is required")
}

func TestSelectOrakkiDriverMissingKubeconfig(t *testing.T) {
	conf := &services.ServiceConfig{}

	drv, err := selectOrakkiDriver(conf, nil)

	require.Error(t, err)
	require.Nil(t, drv)
}
