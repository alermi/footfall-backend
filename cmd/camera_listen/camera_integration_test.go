package main

import (
	"context"
	"fmt"
	"github.com/alermi/footfall-backend/internal/cameraclient"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/rssdkwrapper"
	"github.com/alermi/footfall-backend/internal/testutils"
	"testing"
	"time"
)

func TestSingleDeviceConnectAndDisconnect(t *testing.T) {
	fixture := testutils.RequireCamera(t, 1)

	deviceCommunicator := &rssdkwrapper.SDKAdapter{}
	deviceCommunicator.Init()

	cameraConnectionConfig := models.CameraConnectionConfig{
		P2PID:            fixture.P2PID,
		Port:             fixture.Port,
		OEMType:          "default",
		Protocol:         "https",
		DDNSIDServerAddr: "",
		P2PType:          "tutk",
	}
	ctx := context.Background()
	cameraClient, err := cameraclient.NewCameraClient(ctx, deviceCommunicator, cameraConnectionConfig)
	if err != nil {
		t.Fatalf("could not create a new camera client: %v", err)
	}
	defer func() {
		if err := cameraClient.DestroyDevice(ctx); err != nil {
			t.Errorf("Error destroying camera: %v", err)
			return
		}
		t.Log("Camera destroyed")
	}()
	if err := cameraClient.Connect(ctx, fixture.Username, fixture.Password); err != nil {
		t.Fatalf("Error connecting camera: %v", err)
	}
	t.Log("Camera connected")
	defer func() {
		if err := cameraClient.Disconnect(ctx); err != nil {
			t.Errorf("Error disconnecting camera: %v", err)
			return
		}
		t.Log("Camera disconnected")
	}()
}

func TestConcurrentDeviceConnectAndDisconnect(t *testing.T) {
	fixture1 := testutils.RequireCamera(t, 1)
	fixture2 := testutils.RequireCamera(t, 2)

	deviceCommunicator := &rssdkwrapper.SDKAdapter{}
	deviceCommunicator.Init()

	camera1 := models.CameraConnectionConfig{
		P2PID:            fixture1.P2PID,
		Port:             fixture1.Port,
		OEMType:          "default",
		Protocol:         "https",
		DDNSIDServerAddr: "",
		P2PType:          "tutk",
	}
	camera2 := models.CameraConnectionConfig{
		P2PID:            fixture2.P2PID,
		Port:             fixture2.Port,
		OEMType:          "default",
		Protocol:         "https",
		DDNSIDServerAddr: "",
		P2PType:          "tutk",
	}
	// ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	// defer cancel()
	ctx := context.Background()

	done := make(chan error, 2)

	go func() {
		var returnErr error
		cameraClient1, err := cameraclient.NewCameraClient(ctx, deviceCommunicator, camera1)
		if err != nil {
			done <- fmt.Errorf("could not create a new camera client: %v", err)
			return
		}
		defer func() {
			if err := cameraClient1.DestroyDevice(ctx); err != nil {
				t.Logf("error destroying camera: %v", err)
				returnErr = fmt.Errorf("error destroying camera: %v", err)
			} else {
				t.Log("Camera 1 destroyed")
			}
			done <- returnErr
		}()
		t.Log("Connecting camera 1")
		if err := cameraClient1.Connect(ctx, fixture1.Username, fixture1.Password); err != nil {
			t.Logf("error connecting camera: %v", err)
			returnErr = fmt.Errorf("error connecting camera: %v", err)
			return
		}
		t.Log("Camera 1 connected")
		if err := cameraClient1.Disconnect(ctx); err != nil {
			t.Logf("error disconnecting camera: %v", err)
			returnErr = fmt.Errorf("error disconnecting camera: %v", err)
			return
		}
		t.Log("Camera 1 disconnected")
	}()

	go func() {
		var returnErr error
		cameraClient2, err := cameraclient.NewCameraClient(ctx, deviceCommunicator, camera2)
		if err != nil {
			done <- fmt.Errorf("could not create a new camera client: %v", err)
			return
		}
		defer func() {
			if err := cameraClient2.DestroyDevice(ctx); err != nil {
				t.Logf("error destroying camera: %v", err)
				returnErr = fmt.Errorf("error destroying camera: %v", err)
			} else {
				t.Log("Camera 2 destroyed")
			}
			done <- returnErr
		}()
		t.Log("Connecting camera 2")
		if err := cameraClient2.Connect(ctx, fixture2.Username, fixture2.Password); err != nil {
			t.Logf("error connecting camera: %v", err)
			returnErr = fmt.Errorf("error connecting camera: %v", err)
			return
		}
		t.Log("Camera 2 connected")
		if err := cameraClient2.Disconnect(ctx); err != nil {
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
