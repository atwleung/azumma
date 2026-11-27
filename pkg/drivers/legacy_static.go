package drivers

import "errors"

type LegacyStaticOrakkiDriver struct {
	instanceID string
}

func NewLegacyStaticOrakkiDriver(
	instanceID string,
) *LegacyStaticOrakkiDriver {
	return &LegacyStaticOrakkiDriver{
		instanceID: instanceID,
	}
}

func (d *LegacyStaticOrakkiDriver) RunInstance(
	id, romName string,
) (string, error) {
	if d.instanceID == "" {
		return "", errors.New("static Orakki identifier is empty")
	}

	return d.instanceID, nil
}

func (d *LegacyStaticOrakkiDriver) DeleteInstance(
	id string,
) error {
	return ErrManualReleaseRequired
}
