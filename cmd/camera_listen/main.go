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

	if err := rssdkwrapper.InitSDK(); err != nil {
		log.Fatal("Error on init SDK. Code:", err)
		return
	}
	deviceId, err := rssdkwrapper.CreateDevice()
	if err != nil {
		log.Println("Could not create device.")
	}

	// errorCode := rssdkadapter.Rs_device_login_wrapper(deviceId, callback, id, 80, username, password, "", "tutk", "default", "https")
	if err := rssdkwrapper.DeviceLogin(deviceId, callback, id, 80, username, password, "", "tutk", "default", "https"); err != nil {
		log.Println("Error on login wrapper. Code: ", err)
		//TODO: Handle
	}
	//TODO: Remove
	time.Sleep(10 * time.Second)

	// TODO: Invalid deviceId caused segfault. Try to find a way to handle this and any other SDK functions
	if err := rssdkwrapper.DeviceLogout(deviceId); err != nil {
		log.Println("Error on logout. Code:", err)
	}

	if err := rssdkwrapper.DestroyDevice(deviceId); err != nil {
		log.Println("Error on destroy device. Code:", err)
	}

	// TODO: Uninit without init caused segfault. Try to find a way to handle this and any other SDK functions
	if err := rssdkwrapper.UninitSDK(); err != nil {
		log.Println("Error on uninit SDK. Code:", err)
	}
}
