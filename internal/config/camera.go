package config

import "fmt"

type CameraFixture struct {
	P2PID    string
	Username string
	Password string
	Port     int
}

// LoadCameraFixture doesn't require its variables because a developer may have zero,
// one or two cameras on hand, and the dev stack must still start without them.
func LoadCameraFixture(number int) (CameraFixture, error) {
	port, err := getEnvOptionalInt(fmt.Sprintf("TEST_PORT_%d", number), 0)
	if err != nil {
		return CameraFixture{}, err
	}
	return CameraFixture{
		P2PID:    getEnvOptional(fmt.Sprintf("TEST_P2P_ID_%d", number), ""),
		Username: getEnvOptional(fmt.Sprintf("TEST_USERNAME_%d", number), ""),
		Password: getEnvOptional(fmt.Sprintf("TEST_PASSWORD_%d", number), ""),
		Port:     port,
	}, nil
}

// IsConfigured reports whether all four values are set, so callers can branch on it
// rather than assume the hardware is present.
func (c CameraFixture) IsConfigured() bool {
	return c.P2PID != "" && c.Username != "" && c.Password != "" && c.Port != 0
}
