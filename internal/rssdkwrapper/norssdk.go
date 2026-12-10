//go:build norssdk

package rssdkwrapper

import (
	"context"
	"errors"

	"github.com/alermi/footfall-backend/internal/cameraclient"
)

// Builds without the camera SDK, for machines that can't pull its image, use this stub. Every call
// fails, so the app behaves as it does when a camera doesn't answer. A login that pretended to
// succeed wouldn't get further: cameraclient then calls the camera over HTTP at the address the
// login reports, and nothing would answer there.
var errNoSDK = errors.New("this build has no camera SDK")

type SDKAdapter struct{}

var _ cameraclient.DeviceCommunicator = SDKAdapter{}

func (SDKAdapter) Init() error {
	return errNoSDK
}

func (SDKAdapter) Uninit() error {
	return errNoSDK
}

func (SDKAdapter) IsInitialized() bool {
	return false
}

func (SDKAdapter) CreateDevice(context.Context) (uintptr, error) {
	return 0, errNoSDK
}

func (SDKAdapter) DestroyDevice(context.Context, uintptr) error {
	return errNoSDK
}

func (SDKAdapter) DeviceLogin(context.Context, uintptr, cameraclient.ConnectionCallbackFunc,
	string, int, string, string, string, string, string, string) error {
	return errNoSDK
}

func (SDKAdapter) DeviceLogout(context.Context, uintptr) error {
	return errNoSDK
}
