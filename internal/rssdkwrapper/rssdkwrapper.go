package rssdkwrapper

import (
	"errors"
	"go-listen/external/rssdkadapter"
	"go-listen/internal/camerahandler"
	"log"
	"runtime"
	"sync"
)

var sdkMutex sync.Mutex
var isSDKInitialized bool = false

func mapRsErrorToError(rsErrorCode int) error {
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
	callback camerahandler.ConnectionCallbackFunc
}

func (om *overwrittenMethodsOnConnectionCallbackAbstract) Handle(param string, user_param uintptr) {
	om.callback(param, user_param)
}

// TODO: Decide if the SetFinalizer or Delete function should be used
func NewConnectionCallbackGo(callback camerahandler.ConnectionCallbackFunc) ConnectionCallbackGo {
	om := &overwrittenMethodsOnConnectionCallbackAbstract{}
	om.callback = callback
	cb := rssdkadapter.NewDirectorConnectionCallbackAbstract(om)
	om.cb = cb
	newObj := &connectionCallbackGo{ConnectionCallbackAbstract: cb}
	runtime.SetFinalizer(newObj, ConnectionCallbackGo.deleteConnectionCallbackAbstract)
	return newObj
}

//	func DeleteConnectionCallbackGo(cb ConnectionCallbackGo) {
//		cb.deleteConnectionCallbackAbstract()
//	}

type SDKWrapper struct{}

func (_ *SDKWrapper) IsInitialized() bool {
	return isSDKInitialized
}

func (_ *SDKWrapper) Init() error {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	log.Println("InitSDK called")
	if isSDKInitialized {
		return errors.New("SDK already initialized")
	}
	err := rssdkadapter.Rs_sdk_wrapper_init_wrapper("")
	mappedError := mapRsErrorToError(err)
	if mappedError == nil {
		isSDKInitialized = true
	}
	return mappedError
}

func (_ *SDKWrapper) Uninit() error {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	log.Println("UninitSDK called")
	if !isSDKInitialized {
		return errors.New("SDK is not initialized")
	}
	err := rssdkadapter.Rs_sdk_wrapper_uninit_wrapper("")
	mappedError := mapRsErrorToError(err)
	if mappedError == nil {
		isSDKInitialized = false
	}
	return mappedError
}

func (_ *SDKWrapper) CreateDevice() (uintptr, error) {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	log.Println("CreateDevice called")
	deviceId := rssdkadapter.Rs_create_device()
	if deviceId == 0 {
		return 0, errors.New("Could not create device.")
	}
	return deviceId, nil
}

func (_ *SDKWrapper) DestroyDevice(deviceId uintptr) error {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	log.Println("DestroyDevice called for deviceId:", deviceId)
	err := rssdkadapter.Rs_destroy_device(deviceId)
	return mapRsErrorToError(err)
}

func (_ *SDKWrapper) DeviceLogin(deviceId uintptr, callback camerahandler.ConnectionCallbackFunc, ipOrId string, port int, username string, password string, ddnsIdServerAddr string, p2pType string, oemType string, protocol string, userParam uintptr) error {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	log.Println("DeviceLogin called for deviceId:", deviceId)
	adapterCallback := NewConnectionCallbackGo(callback)
	err := rssdkadapter.Rs_device_login_wrapper(deviceId, adapterCallback, ipOrId, port, username, password, ddnsIdServerAddr, p2pType, oemType, protocol, userParam)
	return mapRsErrorToError(err)
}

func (_ *SDKWrapper) DeviceLogout(deviceId uintptr) error {
	sdkMutex.Lock()
	defer sdkMutex.Unlock()
	log.Println("DeviceLogout called for deviceId:", deviceId)
	err := rssdkadapter.Rs_device_logout(deviceId)
	return mapRsErrorToError(err)
}
