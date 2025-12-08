package main

import (
	"context"
	"fmt"
	"go-listen/internal/cameraactivity"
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
	ctx := context.Background()
	cameraHandler, err := cameraactivity.NewCameraActivityClient(ctx, &camera, deviceCommunicator)
	if err != nil {
		t.Fatalf("could not create a new camera activity client: %v", err)
	}
	defer func() {
		if err := cameraHandler.DestroyDevice(ctx); err != nil {
			t.Errorf("Error destroying camera: %v", err)
			return
		}
		t.Log("Camera destroyed")
	}()
	if err := cameraHandler.Connect(ctx, username1, password1); err != nil {
		t.Fatalf("Error connecting camera: %v", err)
	}
	t.Log("Camera connected")
	defer func() {
		if err := cameraHandler.Disconnect(ctx); err != nil {
			t.Errorf("Error disconnecting camera: %v", err)
			return
		}
		t.Log("Camera disconnected")
	}()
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
	// ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	// defer cancel()
	ctx := context.Background()

	done := make(chan error, 2)

	go func() {
		var returnErr error
		cameraHandler1, err := cameraactivity.NewCameraActivityClient(ctx, &camera1, deviceCommunicator)
		if err != nil {
			done <- fmt.Errorf("could not create a new camera activity client: %v", err)
			return
		}
		defer func() {
			if err := cameraHandler1.DestroyDevice(ctx); err != nil {
				t.Logf("error destroying camera: %v", err)
				returnErr = fmt.Errorf("error destroying camera: %v", err)
			} else {
				t.Log("Camera 1 destroyed")
			}
			done <- returnErr
		}()
		t.Log("Connecting camera 1")
		if err := cameraHandler1.Connect(ctx, username1, password1); err != nil {
			t.Logf("error connecting camera: %v", err)
			returnErr = fmt.Errorf("error connecting camera: %v", err)
			return
		}
		t.Log("Camera 1 connected")
		if err := cameraHandler1.Disconnect(ctx); err != nil {
			t.Logf("error disconnecting camera: %v", err)
			returnErr = fmt.Errorf("error disconnecting camera: %v", err)
			return
		}
		t.Log("Camera 1 disconnected")
	}()

	go func() {
		var returnErr error
		cameraHandler2, err := cameraactivity.NewCameraActivityClient(ctx, &camera2, deviceCommunicator)
		if err != nil {
			done <- fmt.Errorf("could not create a new camera activity client: %v", err)
			return
		}
		defer func() {
			if err := cameraHandler2.DestroyDevice(ctx); err != nil {
				t.Logf("error destroying camera: %v", err)
				returnErr = fmt.Errorf("error destroying camera: %v", err)
			} else {
				t.Log("Camera 2 destroyed")
			}
			done <- returnErr
		}()
		t.Log("Connecting camera 2")
		if err := cameraHandler2.Connect(ctx, username2, password2); err != nil {
			t.Logf("error connecting camera: %v", err)
			returnErr = fmt.Errorf("error connecting camera: %v", err)
			return
		}
		t.Log("Camera 2 connected")
		if err := cameraHandler2.Disconnect(ctx); err != nil {
			t.Logf("error disconnecting camera: %v", err)
			returnErr = fmt.Errorf("error disconnecting camera: %v", err)
			return
		}
		t.Log("Camera 2 disconnected")
	}()

	timeout := time.After(15 * time.Second)
	count := 0
	for count < 2 {
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Encountered error in goroutine: %v", err)
			}
			count++
		case <-timeout:
			t.Fatalf("Timeout waiting for both callbacks to return success. Timestamp: %s", time.Now().Format(time.RFC3339))
		}
	}
	t.Log("Both cameras disconnected and destroyed")

}
