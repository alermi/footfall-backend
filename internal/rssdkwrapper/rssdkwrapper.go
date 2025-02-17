package rssdkwrapper

import (
	"go-listen/internal/rssdkadapter"
)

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

func NewConnectionCallbackGo(callback func(param string, user_param uintptr)) ConnectionCallbackGo {
	om := &overwrittenMethodsOnConnectionCallbackAbstract{}
	om.callback = callback
	cb := rssdkadapter.NewDirectorConnectionCallbackAbstract(om)
	om.cb = cb
	return &connectionCallbackGo{ConnectionCallbackAbstract: cb}
}

func DeleteConnectionCallbackGo(cb ConnectionCallbackGo) {
	cb.deleteConnectionCallbackAbstract()
}

func InitSDK() {
	rssdkadapter.Rs_sdk_wrapper_init_wrapper("")
}

func CreateDevice() uintptr {
	return rssdkadapter.Rs_create_device()
}

func DeviceLogin(deviceId uintptr, callback func(param string, user_param uintptr), id string, port int, username string, password string, ddnsIdServerAddr string, p2pType string, oemType string, protocol string) rssdkadapter.Rs_error_code {
	adapterCallback := NewConnectionCallbackGo(callback)
	return rssdkadapter.Rs_device_login_wrapper(deviceId, adapterCallback, id, port, username, password, ddnsIdServerAddr, p2pType, oemType, protocol)
}
