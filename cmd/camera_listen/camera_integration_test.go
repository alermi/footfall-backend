package main

import (
	"context"
	"fmt"
	"github.com/alermi/footfall-backend/internal/cameraclient"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/rssdkwrapper"
	"github.com/alermi/footfall-backend/internal/testutils"
	"testing"
	"time"
)

func TestSingleDeviceConnectAndDisconnect(t *testing.T) {
	testConfig, err := config.LoadTestConfig()
	if err != nil {
		t.Fatalf("Failed to load test config: %v", err)
	}

	testutils.SkipIfCameraOneConfigMissing(t, testConfig)

	deviceCommunicator := &rssdkwrapper.SDKAdapter{}
	deviceCommunicator.Init()

	cameraConnectionConfig := models.CameraConnectionConfig{
		P2pId:            testConfig.P2PId1,
		Port:             testConfig.Port1,
		OemType:          "default",
		Protocol:         "https",
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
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
	if err := cameraClient.Connect(ctx, testConfig.Username1, testConfig.Password1); err != nil {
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
	testConfig, err := config.LoadTestConfig()
	if err != nil {
		t.Fatalf("Failed to load test config: %v", err)
	}

	testutils.SkipIfCameraOneConfigMissing(t, testConfig)
	testutils.SkipIfCameraTwoConfigMissing(t, testConfig)

	deviceCommunicator := &rssdkwrapper.SDKAdapter{}
	deviceCommunicator.Init()

	camera1 := models.CameraConnectionConfig{
		P2pId:            testConfig.P2PId1,
		Port:             testConfig.Port1,
		OemType:          "default",
		Protocol:         "https",
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
	}
	camera2 := models.CameraConnectionConfig{
		P2pId:            testConfig.P2PId2,
		Port:             testConfig.Port2,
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
		if err := cameraClient1.Connect(ctx, testConfig.Username1, testConfig.Password1); err != nil {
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
		if err := cameraClient2.Connect(ctx, testConfig.Username2, testConfig.Password2); err != nil {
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
