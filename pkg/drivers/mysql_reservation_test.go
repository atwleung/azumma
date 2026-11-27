package drivers

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func openReservationTestDB(t *testing.T) *sqlx.DB {
	t.Helper()

	dsn := os.Getenv("ORAKSIL_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("MySQL integration test DSN not configured")
	}

	db, err := sqlx.Connect("mysql", dsn)
	require.NoError(t, err)

	t.Cleanup(func() {
		db.Close()
	})

	var database string
	require.NoError(t,
		db.Get(&database, "SELECT DATABASE()"))

	// Safety guard: never clear the production database.
	require.Equal(t, "reservation_test", database)

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)

	return db
}

func resetReservationTestDB(t *testing.T, db *sqlx.DB) {
	t.Helper()

	_, err := db.Exec("DELETE FROM orakki_reservation")
	require.NoError(t, err)
}

func TestMySQLReservationConcurrentAllocation(t *testing.T) {
	db1 := openReservationTestDB(t)
	db2 := openReservationTestDB(t)

	resetReservationTestDB(t, db1)

	stores := []*MySQLReservationStore{
		NewMySQLReservationStore(db1),
		NewMySQLReservationStore(db2),
	}

	const requests = 100

	type result struct {
		owner string
		err   error
	}

	start := make(chan struct{})
	results := make(chan result, requests)

	var wg sync.WaitGroup

	for i := 0; i < requests; i++ {
		wg.Add(1)

		go func(n int) {
			defer wg.Done()
			<-start

			owner := fmt.Sprintf("orakki-%d", n+100)

			err := stores[n%2].Reserve(
				"orakki-bublbobl",
				owner,
				"bublbobl",
			)

			results <- result{owner, err}
		}(i)
	}

	close(start)
	wg.Wait()
	close(results)

	successes := 0
	occupied := 0
	winner := ""

	for r := range results {
		switch {
		case r.err == nil:
			successes++
			winner = r.owner

		case errors.Is(r.err, ErrInstanceOccupied):
			occupied++

		default:
			t.Fatalf("unexpected reservation error: %v", r.err)
		}
	}

	require.Equal(t, 1, successes)
	require.Equal(t, requests-1, occupied)

	var count int

	require.NoError(t, db2.Get(&count,
		"SELECT COUNT(*) FROM orakki_reservation"))

	require.Equal(t, 1, count)

	require.NoError(t, stores[1].ValidateOwnership(
		"orakki-bublbobl", winner))

	t.Logf("successes=%d occupied=%d winner=%s rows=%d",
		successes, occupied, winner, count)
}

func TestMySQLReservationThreeGames(t *testing.T) {
	db := openReservationTestDB(t)
	resetReservationTestDB(t, db)

	store := NewMySQLReservationStore(db)

	drv, err := NewStaticPoolOrakkiDriver(
		testPoolConfig, store)
	require.NoError(t, err)

	games := []struct {
		rom      string
		owner    string
		instance string
	}{
		{"tndrcade", "orakki-65", "orakki-static"},
		{"bublbobl", "orakki-66", "orakki-bublbobl"},
		{"1943b", "orakki-67", "orakki-1943b"},
	}

	for _, game := range games {
		id, err := drv.RunInstance(game.owner, game.rom)

		require.NoError(t, err)
		require.Equal(t, game.instance, id)

		require.NoError(t,
			drv.ValidateOwnership(id, game.owner))
	}

	var count int

	require.NoError(t, db.Get(&count,
		"SELECT COUNT(*) FROM orakki_reservation"))

	require.Equal(t, 3, count)

	err = drv.ValidateOwnership(
		"orakki-1943b", "orakki-65")

	require.True(t, errors.Is(err, ErrOwnershipMismatch))
}

func TestMySQLReservationDuplicateOwner(t *testing.T) {
	db := openReservationTestDB(t)
	resetReservationTestDB(t, db)

	store := NewMySQLReservationStore(db)

	require.NoError(t, store.Reserve(
		"orakki-static", "orakki-65", "tndrcade"))

	err := store.Reserve(
		"orakki-1943b", "orakki-65", "1943b")

	require.True(t, errors.Is(err, ErrInstanceOccupied))

	require.NoError(t, store.ValidateOwnership(
		"orakki-static", "orakki-65"))

	err = store.ValidateOwnership(
		"orakki-1943b", "orakki-65")

	require.True(t, errors.Is(err, ErrOwnershipMismatch))
}

func TestMySQLReservationConnectionRecreation(t *testing.T) {
	db1 := openReservationTestDB(t)
	resetReservationTestDB(t, db1)

	store1 := NewMySQLReservationStore(db1)

	require.NoError(t, store1.Reserve(
		"orakki-static", "orakki-65", "tndrcade"))

	require.NoError(t, db1.Close())

	db2 := openReservationTestDB(t)
	store2 := NewMySQLReservationStore(db2)

	require.NoError(t, store2.ValidateOwnership(
		"orakki-static", "orakki-65"))

	err := store2.Reserve(
		"orakki-static", "orakki-66", "tndrcade")

	require.True(t, errors.Is(err, ErrInstanceOccupied))
}

func TestMySQLReservationConnectionFailure(t *testing.T) {
	db := openReservationTestDB(t)

	store := NewMySQLReservationStore(db)

	drv, err := NewStaticPoolOrakkiDriver(
		testPoolConfig, store)
	require.NoError(t, err)

	require.NoError(t, db.Close())

	id, err := drv.RunInstance("orakki-65", "1943b")

	require.Empty(t, id)
	require.True(t,
		errors.Is(err, ErrReservationStoreUnavailable))

	err = drv.ValidateOwnership(
		"orakki-1943b", "orakki-65")

	require.True(t,
		errors.Is(err, ErrReservationStoreUnavailable))
}
