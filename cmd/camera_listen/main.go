package main

import (
	"fmt"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/udpserver"
)

type connectionCallbackGo struct {
	rssdkwrapper.ConnectionCallbackAbstract
}

type ConnectionCallbackGo interface {
	rssdkwrapper.ConnectionCallbackAbstract
	deleteConnectionCallbackAbstract()
	IsConnectionCallbackGo()
}

func (cb *connectionCallbackGo) deleteConnectionCallbackAbstract() {
	rssdkwrapper.DeleteDirectorConnectionCallbackAbstract(cb.ConnectionCallbackAbstract)
}

func (cb *connectionCallbackGo) IsConnectionCallbackGo() {}

type overwrittenMethodsOnConnectionCallbackAbstract struct {
	cb rssdkwrapper.ConnectionCallbackAbstract
}

func (om *overwrittenMethodsOnConnectionCallbackAbstract) Handle(param string, user_param uintptr) {
	// DirectorFooBarAbstractFoo calls the base method FooBarAbstract::Foo.
	fmt.Println("overwrittenMethodsOnConnectionCallbackAbstract called ")

	fmt.Printf("Callback called with param: %s\n", param)
	fmt.Println("User Param: ", user_param)
}

func NewConnectionCallbackGo() ConnectionCallbackGo {
	om := &overwrittenMethodsOnConnectionCallbackAbstract{}
	cb := rssdkwrapper.NewDirectorConnectionCallbackAbstract(om)
	om.cb = cb
	return &connectionCallbackGo{ConnectionCallbackAbstract: cb}
}

func DeleteConnectionCallbackGo(cb ConnectionCallbackGo) {
	cb.deleteConnectionCallbackAbstract()
}
func main() {
	rssdkwrapper.Rs_sdk_wrapper_init_wrapper("")
	deviceId := rssdkwrapper.Rs_create_device()
	fmt.Println("Device ID: ", deviceId)

	fmt.Println("Calling login wrapper")

	callback := NewConnectionCallbackGo()
	// time.AfterFunc(10*time.Second, func() {
	errorCode := rssdkwrapper.Rs_device_login_wrapper(deviceId, callback, "", 80, "", "", "", "tutk", "default", "https")
	fmt.Println("Error Code: ", errorCode)
	// })

	address := "localhost:5001"
	udpserver.StartServer(address)
}
