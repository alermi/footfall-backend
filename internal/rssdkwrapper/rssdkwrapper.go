package rssdkwrapper

import (
	"errors"
	"go-listen/internal/rssdkadapter"
	"log"
	"runtime"
)

// Error codes for reference:
// typedef enum {
//     rs_frame_check_crc_failed = -22,
//     rs_decode_failed = - 21,
//     rs_not_support_aac = -20,
//     rs_not_support = -19,
//     rs_no_permission = -18,
//     rs_not_defined = -17,
//     rs_unknown_mp4_file = -16,
//     rs_hk_mp4_file = -15,
//     rs_param_error = -14,
//     rs_need_login_first = -13,
//     rs_parse_ptz_param_error = -12,
//     rs_param_page_not_found = -11,
//     rs_need_input_password = -10,
//     rs_file_access_error = -9,
//     rs_file_not_found = -8,
//     rs_record_not_found = -7,
//     rs_buffer_too_small = -6,
//     rs_session_not_found = -5,
//     rs_device_not_found = -4,
//     rs_parse_json_error = -3,
//     rs_unknown_error = -2,
//     rs_fail = -1,
//     rs_success = 0
// }rs_error_code;

func mapRsErrorToError(rsErrorCode int) error {
	log.Println("rsErrorCode: ", rsErrorCode)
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
	callback func(param string, user_param uintptr)
}

func (om *overwrittenMethodsOnConnectionCallbackAbstract) Handle(param string, user_param uintptr) {
	om.callback(param, user_param)
}

// TODO: Decide if the SetFinalizer or Delete function should be used
func NewConnectionCallbackGo(callback func(param string, user_param uintptr)) ConnectionCallbackGo {
	om := &overwrittenMethodsOnConnectionCallbackAbstract{}
	om.callback = callback
	cb := rssdkadapter.NewDirectorConnectionCallbackAbstract(om)
	om.cb = cb
	newObj := &connectionCallbackGo{ConnectionCallbackAbstract: cb}
	runtime.SetFinalizer(newObj, ConnectionCallbackGo.deleteConnectionCallbackAbstract)
	return newObj
}

// func DeleteConnectionCallbackGo(cb ConnectionCallbackGo) {
// 	cb.deleteConnectionCallbackAbstract()
// }

func InitSDK() error {
	err := rssdkadapter.Rs_sdk_wrapper_init_wrapper("")
	return mapRsErrorToError(err)
}

func UninitSDK() error {
	err := rssdkadapter.Rs_sdk_wrapper_uninit_wrapper("")
	return mapRsErrorToError(err)
}

func CreateDevice() (uintptr, error) {
	deviceId := rssdkadapter.Rs_create_device()
	if deviceId == 0 {
		return 0, errors.New("Could not create device.")
	}
	return deviceId, nil
}

func DestroyDevice(deviceId uintptr) error {
	err := rssdkadapter.Rs_destroy_device(deviceId)
	return mapRsErrorToError(err)
}

func DeviceLogin(deviceId uintptr, callback func(param string, user_param uintptr), id string, port int, username string, password string, ddnsIdServerAddr string, p2pType string, oemType string, protocol string) error {
	adapterCallback := NewConnectionCallbackGo(callback)
	err := rssdkadapter.Rs_device_login_wrapper(deviceId, adapterCallback, id, port, username, password, ddnsIdServerAddr, p2pType, oemType, protocol)
	return mapRsErrorToError(err)
}

func DeviceLogout(deviceId uintptr) error {
	err := rssdkadapter.Rs_device_logout(deviceId)
	return mapRsErrorToError(err)
}
