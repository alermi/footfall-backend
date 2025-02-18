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

	if err := rssdkwrapper.InitSDK(); err != 0 {
		log.Println("Error on init SDK. Code: ", err)
		return
	}
	deviceId := rssdkwrapper.CreateDevice()
	if deviceId == 0 {
		log.Println("Could not create device.")
	}

	// errorCode := rssdkadapter.Rs_device_login_wrapper(deviceId, callback, id, 80, username, password, "", "tutk", "default", "https")
	if err := rssdkwrapper.DeviceLogin(deviceId, callback, id, 80, username, password, "", "tutk", "default", "https"); err != 0 {
		log.Println("Error on login wrapper. Code: ", err)
		//TODO: Handle
	}
	//TODO: Remove
	time.Sleep(10 * time.Second)

	if err := rssdkwrapper.DeviceLogout(deviceId); err != 0 {
		log.Println("Error on logout. Code: ", err)
	}

	if err := rssdkwrapper.DestroyDevice(deviceId); err != 0 {
		log.Println("Error on destroy device. Code: ", err)
	}

	if err := rssdkwrapper.UninitSDK(); err != 0 {
		log.Println("Error on uninit SDK. Code: ", err)
	}
}
