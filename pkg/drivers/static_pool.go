package drivers

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrInstanceOccupied      = errors.New("emulator is occupied")
	ErrUnknownROM            = errors.New("unsupported ROM")
	ErrOwnershipMismatch     = errors.New("emulator ownership mismatch")
	ErrManualReleaseRequired = errors.New("emulator requires manual reset")
)

type ReservationStore interface {
	Reserve(instanceID, ownerID, romName string) error
	ValidateOwnership(instanceID, ownerID string) error
}

type StaticPoolOrakkiDriver struct {
	instances map[string]string
	store     ReservationStore
}

var staticPoolROMPattern = regexp.MustCompile(`^[a-z0-9_]{1,16}$`)
var staticPoolIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,127}$`)

func NewStaticPoolOrakkiDriver(
	config string,
	store ReservationStore,
) (*StaticPoolOrakkiDriver, error) {
	if store == nil {
		return nil, errors.New("reservation store is required")
	}

	if strings.TrimSpace(config) == "" {
		return nil, errors.New("static pool configuration is empty")
	}

	instances := make(map[string]string)
	usedIDs := make(map[string]bool)

	for _, entry := range strings.Split(config, ",") {
		parts := strings.Split(entry, "=")
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid static pool entry: %q", entry)
		}

		romName := strings.TrimSpace(parts[0])
		instanceID := strings.TrimSpace(parts[1])

		if !staticPoolROMPattern.MatchString(romName) {
			return nil, fmt.Errorf("invalid ROM name: %q", romName)
		}

		if !staticPoolIDPattern.MatchString(instanceID) {
			return nil, fmt.Errorf("invalid Orakki identifier: %q", instanceID)
		}

		if _, exists := instances[romName]; exists {
			return nil, fmt.Errorf("duplicate ROM mapping: %s", romName)
		}

		if usedIDs[instanceID] {
			return nil, fmt.Errorf("duplicate Orakki identifier: %s", instanceID)
		}

		instances[romName] = instanceID
		usedIDs[instanceID] = true
	}

	return &StaticPoolOrakkiDriver{
		instances: instances,
		store:     store,
	}, nil
}

func (d *StaticPoolOrakkiDriver) RunInstance(
	id, romName string,
) (string, error) {
	if !staticPoolIDPattern.MatchString(id) {
		return "", errors.New("invalid reservation owner identifier")
	}

	instanceID, exists := d.instances[romName]
	if !exists {
		return "", fmt.Errorf("%w: %s", ErrUnknownROM, romName)
	}

	if err := d.store.Reserve(instanceID, id, romName); err != nil {
		return "", err
	}

	return instanceID, nil
}

func (d *StaticPoolOrakkiDriver) DeleteInstance(id string) error {
	// Never release an emulator without confirming that its
	// previous game and WebRTC sessions have been terminated.
	return fmt.Errorf("%w: %s", ErrManualReleaseRequired, id)
}

func (d *StaticPoolOrakkiDriver) ValidateOwnership(
	instanceID, ownerID string,
) error {
	if !staticPoolIDPattern.MatchString(ownerID) {
		return ErrOwnershipMismatch
	}

	for _, configuredID := range d.instances {
		if configuredID == instanceID {
			return d.store.ValidateOwnership(instanceID, ownerID)
		}
	}

	return ErrOwnershipMismatch
}
