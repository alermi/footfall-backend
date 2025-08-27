package main

import (
	"context"
	"go-listen/internal/camerahandler"
	"go-listen/internal/models"
	"go-listen/internal/rssdkwrapper"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestSingleDeviceConnectAndDisconnect(t *testing.T) {
	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
	username1, _ := os.LookupEnv("TEST_USERNAME_1")
	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
	port1, _ := os.LookupEnv("TEST_PORT_1")
	port1IntValue, _ := strconv.Atoi(port1)

	deviceCommunicator := &rssdkwrapper.SDKWrapper{}
	deviceCommunicator.Init()

	camera := models.Camera{
		ID:               1,
		P2pId:            id1,
		Port:             port1IntValue,
		OemType:          "default",
		Protocol:         "https",
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
	}
	cameraHandler := camerahandler.NewCameraHandler(context.Background(), &camera, deviceCommunicator)
	if err := cameraHandler.Connect(context.Background(), username1, password1); err != nil {
		t.Fatalf("Error connecting camera: %v", err)
	}
	t.Log("Camera connected")
	if err := cameraHandler.Disconnect(); err != nil {
		t.Fatalf("Error disconnecting camera: %v", err)
	}
	t.Log("Camera disconnected")
	if err := cameraHandler.DestroyDevice(); err != nil {
		t.Fatalf("Error destroying camera: %v", err)
	}
	t.Log("Camera destroyed")
}

func TestConcurrentDeviceConnectAndDisconnect(t *testing.T) {
	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
	username1, _ := os.LookupEnv("TEST_USERNAME_1")
	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
	port1, _ := os.LookupEnv("TEST_PORT_1")
	id2, _ := os.LookupEnv("TEST_P2P_ID_2")
	username2, _ := os.LookupEnv("TEST_USERNAME_2")
	password2, _ := os.LookupEnv("TEST_PASSWORD_2")
	port2, _ := os.LookupEnv("TEST_PORT_2")

	port1IntValue, _ := strconv.Atoi(port1)
	port2IntValue, _ := strconv.Atoi(port2)

	deviceCommunicator := &rssdkwrapper.SDKWrapper{}
	deviceCommunicator.Init()

	camera1 := models.Camera{
		ID:               1,
		P2pId:            id1,
		Port:             port1IntValue,
		OemType:          "default",
		Protocol:         "https",
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
	}
	camera2 := models.Camera{
		ID:               2,
		P2pId:            id2,
		Port:             port2IntValue,
		OemType:          "default",
		Protocol:         "https",
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
	}

	cameraHandler1 := camerahandler.NewCameraHandler(context.Background(), &camera1, deviceCommunicator)
	cameraHandler2 := camerahandler.NewCameraHandler(context.Background(), &camera2, deviceCommunicator)

	done := make(chan struct{}, 2)

	go func() {
		t.Log("Connecting camera 1")
		if err := cameraHandler1.Connect(context.Background(), username1, password1); err != nil {
			t.Fatalf("Error connecting camera: %v", err)
		}
		t.Log("Camera 1 connected")
		if err := cameraHandler1.Disconnect(); err != nil {
			t.Fatalf("Error disconnecting camera: %v", err)
		}
		t.Log("Camera 1 disconnected")
		if err := cameraHandler1.DestroyDevice(); err != nil {
			t.Fatalf("Error destroying camera: %v", err)
		}
		t.Log("Camera 1 destroyed")
		done <- struct{}{}
	}()

	go func() {
		t.Log("Connecting camera 2")
		if err := cameraHandler2.Connect(context.Background(), username2, password2); err != nil {
			t.Fatalf("Error connecting camera: %v", err)
		}
		t.Log("Camera 2 connected")
		if err := cameraHandler2.Disconnect(); err != nil {
			t.Fatalf("Error disconnecting camera: %v", err)
		}
		t.Log("Camera 2 disconnected")
		if err := cameraHandler2.DestroyDevice(); err != nil {
			t.Fatalf("Error destroying camera: %v", err)
		}
		t.Log("Camera 2 destroyed")
		done <- struct{}{}
	}()

	timeout := time.After(15 * time.Second)
	count := 0
	for count < 2 {
		select {
		case <-done:
			count++
		case <-timeout:
			t.Fatalf("Timeout waiting for both callbacks to return success. Timestamp: %s", time.Now().Format(time.RFC3339))
		}
	}
	t.Log("Both cameras disconnected and destroyed")

}
