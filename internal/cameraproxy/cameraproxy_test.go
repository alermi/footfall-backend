package cameraproxy

import (
	"github.com/alermi/footfall-backend/internal/models"
	"strings"
	"testing"
)

func TestCheckCameraConnection_ErrorDoesNotLeakCredentials(t *testing.T) {
	sf := &CameraSubprocessProxy{}
	credentials := models.CameraCredentials{
		Username: "sensitive_user_12345",
		Password: "sensitive_pass_67890",
	}
	config := models.CameraConnectionConfig{
		P2pId:            "TEST-P2P-ID",
		Port:             8000,
		DdnsIdServerAddr: "ddns.example.com",
		P2pType:          "p2p",
		OemType:          "oem",
		Protocol:         "proto",
	}

	err := sf.CheckCameraConnection(t.Context(), credentials, config)
	if err == nil {
		t.Skip("binary not available in this environment; skipping error content check")
	}

	errMsg := err.Error()
	if strings.Contains(errMsg, credentials.Username) {
		t.Errorf("error message contains username: %s", errMsg)
	}
	if strings.Contains(errMsg, credentials.Password) {
		t.Errorf("error message contains password: %s", errMsg)
	}
	if !strings.Contains(errMsg, config.P2pId) {
		t.Errorf("error message should contain p2p_id for debuggability, got: %s", errMsg)
	}
}
