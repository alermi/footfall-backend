package rssdkwrapper

import (
	"context"
	"errors"
	"github.com/alermi/footfall-backend/external/rssdkadapter"
	"github.com/alermi/footfall-backend/internal/cameraclient"
	"github.com/alermi/footfall-backend/internal/constants"
	"log/slog"
	"runtime/debug"
	"sync"
)

func mapRSErrorToError(rsErrorCode int) error {
	switch rsErrorCode {
	case -22:
		return errors.New("rs_frame_check_crc_failed")
	case -21:
		return errors.New("rs_decode_failed")
	case -20:
		return errors.New("rs_not_support_aac")
	case -19:
		return errors.New("rs_not_support")
	case -18:
		return errors.New("rs_no_permission")
	case -17:
		return errors.New("rs_not_defined")
	case -16:
		return errors.New("rs_unknown_mp4_file")
	case -15:
		return errors.New("rs_hk_mp4_file")
	case -14:
		return errors.New("rs_param_error")
	case -13:
		return errors.New("rs_need_login_first")
	case -12:
		return errors.New("rs_parse_ptz_param_error")
	case -11:
		return errors.New("rs_param_page_not_found")
	case -10:
		return errors.New("rs_need_input_password")
	case -9:
		return errors.New("rs_file_access_error")
	case -8:
		return errors.New("rs_file_not_found")
	case -7:
		return errors.New("rs_record_not_found")
	case -6:
		return errors.New("rs_buffer_too_small")
	case -5:
		return errors.New("rs_session_not_found")
	case -4:
		return errors.New("rs_device_not_found")
	case -3:
		return errors.New("rs_parse_json_error")
	case -2:
		return errors.New("rs_unknown_error")
	case -1:
		return errors.New("rs_fail")
	case 0:
		return nil
	default:
		return errors.New("unknown error code")
	}
}

type connectionCallbackGo struct {
	rssdkadapter.ConnectionCallbackAbstract
}

type ConnectionCallbackGo interface {
	rssdkadapter.ConnectionCallbackAbstract
	deleteConnectionCallbackAbstract()
	IsConnectionCallbackGo()
}

func (cb *connectionCallbackGo) deleteConnectionCallbackAbstract() {
	rssdkadapter.DeleteDirectorConnectionCallbackAbstract(cb.ConnectionCallbackAbstract)
}

func (cb *connectionCallbackGo) IsConnectionCallbackGo() {}

type overwrittenMethodsOnConnectionCallbackAbstract struct {
	cb       rssdkadapter.ConnectionCallbackAbstract
	callback cameraclient.ConnectionCallbackFunc
}

func (om *overwrittenMethodsOnConnectionCallbackAbstract) Handle(param string, userParam uintptr) {
	om.callback(param, userParam)
}

func NewConnectionCallbackGo(callback cameraclient.ConnectionCallbackFunc) ConnectionCallbackGo {
	om := &overwrittenMethodsOnConnectionCallbackAbstract{}
	om.callback = callback
	cb := rssdkadapter.NewDirectorConnectionCallbackAbstract(om)
	om.cb = cb
	newObj := &connectionCallbackGo{ConnectionCallbackAbstract: cb}
	return newObj
}

func deleteConnectionCallbackGo(cb ConnectionCallbackGo) {
	cb.deleteConnectionCallbackAbstract()
}

type SDKAdapter struct{}

var _ cameraclient.DeviceCommunicator = SDKAdapter{}

func (SDKAdapter) Init() error {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	return initSDK()
}
func (SDKAdapter) Uninit() error {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	return uninitSDK()
}
func (SDKAdapter) IsInitialized() bool {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	return checkSDKInitialized()
}
func (SDKAdapter) CreateDevice(ctx context.Context) (uintptr, error) {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	return createDevice(ctx)
}
func (SDKAdapter) DestroyDevice(ctx context.Context, id uintptr) error {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	return destroyDevice(ctx, id)
}
func (SDKAdapter) DeviceLogin(ctx context.Context, deviceID uintptr, callback cameraclient.ConnectionCallbackFunc, ipOrID string, port int, username string, password string, ddnsIDServerAddr string, p2pType string, oemType string, protocol string) error {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	return deviceLogin(ctx, deviceID, callback, ipOrID, port, username, password, ddnsIDServerAddr, p2pType, oemType, protocol)
}
func (SDKAdapter) DeviceLogout(ctx context.Context, deviceID uintptr) error {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	return deviceLogout(ctx, deviceID)
}

// Package-level state tracks initialization of the underlying C++ SDK.
// The SDK must be initialized before use and uninitialized before re-initializing.
var sdkMutex sync.Mutex
var isSDKInitialized bool = false

// adapterCallbacks maps device IDs to their Go callback wrappers,
// enabling CGO callbacks to route back to the correct Go function.
// SWIG keeps director objects alive until they're deleted explicitly. Logout deletes a device's
// callback; after a failed login it stays until uninitSDK, since the SDK may still call back.
var adapterCallbacks map[uintptr]ConnectionCallbackGo

func checkSDKInitialized() bool {
	return isSDKInitialized
}

func setSDKInitialized(initialized bool) {
	isSDKInitialized = initialized
}

func initSDK() error {
	slog.Info("InitSDK called")
	if checkSDKInitialized() {
		return errors.New("sdk already initialized")
	}
	err := rssdkadapter.Rs_sdk_wrapper_init_wrapper("")
	mappedError := mapRSErrorToError(err)
	if mappedError != nil {
		return mappedError
	}
	setSDKInitialized(true)
	adapterCallbacks = make(map[uintptr]ConnectionCallbackGo)
	return nil
}

func uninitSDK() error {
	slog.Info("UninitSDK called")
	if !checkSDKInitialized() {
		return errors.New("sdk is not initialized")
	}
	// Proactively delete any remaining adapter callbacks before tearing down SDK
	if adapterCallbacks != nil {
		for deviceID, cb := range adapterCallbacks {
			if cb != nil {
				deleteConnectionCallbackGo(cb)
				adapterCallbacks[deviceID] = nil
			}
		}
	}
	err := rssdkadapter.Rs_sdk_wrapper_uninit_wrapper("")
	mappedError := mapRSErrorToError(err)
	if mappedError == nil {
		setSDKInitialized(false)
	}
	return mappedError
}

func createDevice(ctx context.Context) (uintptr, error) {
	if !checkSDKInitialized() {
		return 0, errors.New("sdk is not initialized")
	}
	slog.Info("CreateDevice called")
	timeoutContext, cancel := context.WithTimeout(ctx, constants.SDKCreateDeviceCallTimeout)
	defer cancel()

	deviceID, err := createDeviceTimeoutHelper(timeoutContext, getCreateDeviceFunction())
	if err != nil {
		slog.Error("Error on CreateDevice", "error", err)
		return 0, err
	}
	slog.Info("CreateDevice successful", "deviceID", deviceID)
	return deviceID, nil
}

func destroyDevice(ctx context.Context, deviceID uintptr) error {
	if !checkSDKInitialized() {
		return errors.New("sdk is not initialized")
	}
	slog.Info("DestroyDevice called", "deviceID", deviceID)

	timeoutContext, cancel := context.WithTimeout(ctx, constants.SDKDestroyDeviceCallTimeout)
	defer cancel()

	err := timeoutHelper(timeoutContext, getDestroyDeviceFunction(deviceID))
	if err != nil {
		slog.Error("Error on DestroyDevice", "deviceID", deviceID, "error", err)
		return err
	}
	slog.Info("DestroyDevice successful", "deviceID", deviceID)
	return nil
}

func deviceLogin(ctx context.Context, deviceID uintptr, callback cameraclient.ConnectionCallbackFunc, ipOrID string, port int, username string, password string, ddnsIDServerAddr string, p2pType string, oemType string, protocol string) error {
	if !checkSDKInitialized() {
		return errors.New("sdk is not initialized")
	}
	slog.Info("DeviceLogin called", "deviceID", deviceID)
	if adapterCallbacks[deviceID] != nil {
		//TODO: Check if the device is actually logged in. We might have gotten logged out in the meantime.
		slog.Warn("Device callback is not nil on login call. Deleting the callback.", "deviceID", deviceID)
		deleteConnectionCallbackGo(adapterCallbacks[deviceID])
		adapterCallbacks[deviceID] = nil
	}
	adapterCallbacks[deviceID] = NewConnectionCallbackGo(callback)

	timeoutContext, cancel := context.WithTimeout(ctx, constants.SDKLoginCallTimeout)
	defer cancel()

	err := timeoutHelper(timeoutContext, getLoginFunction(deviceID, adapterCallbacks[deviceID], ipOrID, port, username, password, ddnsIDServerAddr, p2pType, oemType, protocol, deviceID))
	if err != nil {
		slog.Error("Error on DeviceLogin", "deviceID", deviceID, "error", err)
		//TODO: Consider cleaning the adapter callback here. However, we need to make sure that the callback is not used after this point when the login fails..
		return err

	}
	slog.Info("DeviceLogin called successfully", "deviceID", deviceID)
	return nil
}

func deviceLogout(ctx context.Context, deviceID uintptr) error {
	if !checkSDKInitialized() {
		return errors.New("sdk is not initialized")
	}
	slog.Info("DeviceLogout called", "deviceID", deviceID)
	timeoutContext, cancel := context.WithTimeout(ctx, constants.SDKLogoutCallTimeout)
	defer cancel()

	err := timeoutHelper(timeoutContext, getLogoutFunction(deviceID))

	if adapterCallbacks[deviceID] != nil {
		slog.Debug("Deleting adapter callback at device logout", "deviceID", deviceID)
		deleteConnectionCallbackGo(adapterCallbacks[deviceID])
		adapterCallbacks[deviceID] = nil
	}
	if err != nil {
		slog.Error("Error on DeviceLogout", "deviceID", deviceID, "error", err)
		return err
	}
	slog.Info("DeviceLogout called successfully", "deviceID", deviceID)
	return nil
}

func getLoginFunction(deviceID uintptr, callback ConnectionCallbackGo, ipOrID string, port int, username string, password string, ddnsIDServerAddr string, p2pType string, oemType string, protocol string, userParam uintptr) func() error {
	return func() error {
		errNum := rssdkadapter.Rs_device_login_wrapper(deviceID, callback, ipOrID, port, username, password, ddnsIDServerAddr, p2pType, oemType, protocol, userParam)
		return mapRSErrorToError(errNum)
	}
}

func getDestroyDeviceFunction(deviceID uintptr) func() error {
	return func() error {
		errNum := rssdkadapter.Rs_destroy_device(deviceID)
		return mapRSErrorToError(errNum)
	}
}

func getLogoutFunction(deviceID uintptr) func() error {
	return func() error {
		errNum := rssdkadapter.Rs_device_logout_wrapper(deviceID)
		return mapRSErrorToError(errNum)
	}
}

func getCreateDeviceFunction() func() (uintptr, error) {
	return func() (uintptr, error) {
		deviceID := rssdkadapter.Rs_create_device()
		if deviceID == 0 {
			return 0, errors.New("could not create device.")
		}
		return deviceID, nil
	}
}

// TODO: Combine the two timeout functions into one. They are almost identical
func timeoutHelper(ctx context.Context, funcToCall func() error) error {
	// Go can't interrupt a C call, so after a timeout this goroutine runs until the call returns.
	// A hung call (DeviceLogin has hung before) keeps it until the worker process exits, which
	// cameraproxy forces when its context ends.
	errorChan := make(chan error, 1)
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic recovered in timeoutHelper goroutine", "panic", rec, "stack", string(debug.Stack()))
				errorChan <- errors.New("panic recovered in timeoutHelper goroutine")
			}
		}()
		errorChan <- funcToCall()
	}()
	select {
	case <-ctx.Done():
		return errors.New("timeout reached")
	case err := <-errorChan:
		return err
	}
}

func createDeviceTimeoutHelper(ctx context.Context, funcToCall func() (uintptr, error)) (uintptr, error) {
	type result struct {
		deviceID uintptr
		err      error
	}

	resultChan := make(chan result, 1)
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic recovered in createDeviceTimeoutHelper goroutine", "panic", rec, "stack", string(debug.Stack()))
				resultChan <- result{deviceID: 0, err: errors.New("panic recovered in createDeviceTimeoutHelper goroutine")}
			}
		}()
		deviceID, err := funcToCall()
		resultChan <- result{deviceID: deviceID, err: err}
	}()
	select {
	case <-ctx.Done():
		return 0, errors.New("timeout reached")
	case res := <-resultChan:
		return res.deviceID, res.err
	}

}
