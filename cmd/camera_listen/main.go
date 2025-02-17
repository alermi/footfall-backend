package main

import (
	"go-listen/internal/devicehandler"
	"go-listen/internal/rssdkwrapper"
	"log"
	"os"
	"time"
)

func callback(param string, user_param uintptr) {
	devicehandler.ConnectionCallback(param, user_param)
}

func main() {
	// TODO: Remove
	id, _ := os.LookupEnv("TEST_P2P_ID")
	username, _ := os.LookupEnv("TEST_USERNAME")
	password, _ := os.LookupEnv("TEST_PASSWORD")

	rssdkwrapper.InitSDK()
	deviceId := rssdkwrapper.CreateDevice()

	// errorCode := rssdkadapter.Rs_device_login_wrapper(deviceId, callback, id, 80, username, password, "", "tutk", "default", "https")
	errorCode := rssdkwrapper.DeviceLogin(deviceId, callback, id, 80, username, password, "", "tutk", "default", "https")

	if errorCode != 0 {
		log.Println("Error on login wrapper. Code: ", errorCode)
		//TODO: Handle
	}
	//TODO: Remove
	time.Sleep(10 * time.Second)
}
