package cameraclient

import "context"

// ConnectionCallbackFunc is invoked by the SDK on login events.
type ConnectionCallbackFunc func(param string, userParam uintptr)

// DeviceCommunicator abstracts the SDK/wrapper used to talk to the device.
type DeviceCommunicator interface {
	Init() error
	Uninit() error
	IsInitialized() bool

	CreateDevice(ctx context.Context) (uintptr, error)
	DestroyDevice(ctx context.Context, deviceID uintptr) error

	DeviceLogin(
		ctx context.Context,
		deviceID uintptr,
		callback ConnectionCallbackFunc,
		ipOrID string,
		port int,
		username string,
		password string,
		ddnsIDServerAddr string,
		p2pType string,
		oemType string,
		protocol string,
	) error

	DeviceLogout(ctx context.Context, deviceID uintptr) error
}
