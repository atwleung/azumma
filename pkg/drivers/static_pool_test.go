package drivers

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

const testPoolConfig = "tndrcade=orakki-static,bublbobl=orakki-bublbobl,1943b=orakki-1943b"

type memoryReservationStore struct {
	mu      sync.Mutex
	owners  map[string]string
	failure error
}

func newMemoryReservationStore() *memoryReservationStore {
	return &memoryReservationStore{
		owners: make(map[string]string),
	}
}

func (s *memoryReservationStore) Reserve(
	instanceID, ownerID, romName string,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.failure != nil {
		return s.failure
	}

	if _, exists := s.owners[instanceID]; exists {
		return ErrInstanceOccupied
	}

	for _, owner := range s.owners {
		if owner == ownerID {
			return ErrInstanceOccupied
		}
	}

	s.owners[instanceID] = ownerID
	return nil
}

func (s *memoryReservationStore) ValidateOwnership(
	instanceID, ownerID string,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.failure != nil {
		return s.failure
	}

	owner, exists := s.owners[instanceID]
	if !exists || owner != ownerID {
		return ErrOwnershipMismatch
	}

	return nil
}

func TestStaticPoolInvalidConfig(t *testing.T) {
	configs := []string{
		"",
		"   ",
		"bublbobl",
		"bublbobl=",
		"=orakki-bublbobl",
		"bublbobl=orakki-a,bublbobl=orakki-b",
		"bublbobl=orakki-a,1943b=orakki-a",
		"bublbobl=orakki-a,",
		"BUBLB OBL=orakki-a",
		"bublbobl=orakki/a",
	}

	for _, config := range configs {
		t.Run(config, func(t *testing.T) {
			_, err := NewStaticPoolOrakkiDriver(
				config,
				newMemoryReservationStore(),
			)
			require.Error(t, err)
		})
	}

	_, err := NewStaticPoolOrakkiDriver(testPoolConfig, nil)
	require.Error(t, err)
}

func TestStaticPoolThreeGames(t *testing.T) {
	drv, err := NewStaticPoolOrakkiDriver(
		testPoolConfig,
		newMemoryReservationStore(),
	)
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

	id, err := drv.RunInstance("orakki-68", "bublbobl")
	require.True(t, errors.Is(err, ErrInstanceOccupied))
	require.Empty(t, id)

	id, err = drv.RunInstance("orakki-69", "dino")
	require.True(t, errors.Is(err, ErrUnknownROM))
	require.Empty(t, id)

	id, err = drv.RunInstance("", "1943b")
	require.Error(t, err)
	require.Empty(t, id)

	err = drv.ValidateOwnership(
		"orakki-bublbobl", "orakki-65")
	require.True(t, errors.Is(err, ErrOwnershipMismatch))

	err = drv.ValidateOwnership(
		"orakki-unknown", "orakki-65")
	require.True(t, errors.Is(err, ErrOwnershipMismatch))
}

func TestStaticPoolConcurrentAllocation(t *testing.T) {
	drv, err := NewStaticPoolOrakkiDriver(
		testPoolConfig,
		newMemoryReservationStore(),
	)
	require.NoError(t, err)

	const requests = 100

	start := make(chan struct{})
	results := make(chan error, requests)

	var wg sync.WaitGroup

	for i := 0; i < requests; i++ {
		wg.Add(1)

		go func(n int) {
			defer wg.Done()
			<-start

			_, err := drv.RunInstance(
				fmt.Sprintf("orakki-%d", n+100),
				"bublbobl",
			)

			results <- err
		}(i)
	}

	close(start)
	wg.Wait()
	close(results)

	successes := 0
	occupied := 0

	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrInstanceOccupied):
			occupied++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}

	require.Equal(t, 1, successes)
	require.Equal(t, requests-1, occupied)
}

func TestStaticPoolStoreFailure(t *testing.T) {
	store := newMemoryReservationStore()
	store.failure = errors.New("database unavailable")

	drv, err := NewStaticPoolOrakkiDriver(
		testPoolConfig, store)
	require.NoError(t, err)

	id, err := drv.RunInstance("orakki-65", "1943b")
	require.Equal(t, store.failure, err)
	require.Empty(t, id)

	err = drv.ValidateOwnership(
		"orakki-1943b", "orakki-65")
	require.Equal(t, store.failure, err)
}

func TestStaticPoolNoAutomaticRelease(t *testing.T) {
	drv, err := NewStaticPoolOrakkiDriver(
		testPoolConfig,
		newMemoryReservationStore(),
	)
	require.NoError(t, err)

	id, err := drv.RunInstance("orakki-65", "1943b")
	require.NoError(t, err)

	err = drv.DeleteInstance(id)
	require.True(t,
		errors.Is(err, ErrManualReleaseRequired))

	require.NoError(t,
		drv.ValidateOwnership(id, "orakki-65"))

	_, err = drv.RunInstance("orakki-66", "1943b")
	require.True(t, errors.Is(err, ErrInstanceOccupied))
}

func TestStaticPoolDriverRecreation(t *testing.T) {
	store := newMemoryReservationStore()

	first, err := NewStaticPoolOrakkiDriver(
		testPoolConfig, store)
	require.NoError(t, err)

	id, err := first.RunInstance("orakki-65", "tndrcade")
	require.NoError(t, err)

	second, err := NewStaticPoolOrakkiDriver(
		testPoolConfig, store)
	require.NoError(t, err)

	require.NoError(t,
		second.ValidateOwnership(id, "orakki-65"))

	_, err = second.RunInstance("orakki-66", "tndrcade")
	require.True(t, errors.Is(err, ErrInstanceOccupied))
}
