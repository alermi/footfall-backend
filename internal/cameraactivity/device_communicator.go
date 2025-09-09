package cameraactivity

import "context"

// ConnectionCallbackFunc is invoked by the SDK on login events.
type ConnectionCallbackFunc func(param string, userParam uintptr)

// DeviceCommunicator abstracts the SDK/wrapper used to talk to the device.
type DeviceCommunicator interface {
	Init() error
	Uninit() error
	IsInitialized() bool

	CreateDevice(ctx context.Context) (uintptr, error)
	DestroyDevice(ctx context.Context, deviceId uintptr) error

	DeviceLogin(
		ctx context.Context,
		deviceId uintptr,
		callback ConnectionCallbackFunc,
		ipOrId string,
		port int,
		username string,
		password string,
		ddnsIdServerAddr string,
		p2pType string,
		oemType string,
		protocol string,
	) error

	DeviceLogout(ctx context.Context, deviceId uintptr) error
}
