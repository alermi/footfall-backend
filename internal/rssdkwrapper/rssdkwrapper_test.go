package rssdkwrapper

import (
	"context"
	"encoding/json"
	"errors"
	"go-listen/internal/cameraactivity"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestSingleCameraEndToEnd(t *testing.T) {
	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
	username1, _ := os.LookupEnv("TEST_USERNAME_1")
	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
	port1, _ := os.LookupEnv("TEST_PORT_1")
	port1IntValue, _ := strconv.Atoi(port1)

	deviceCommunicator := &SDKWrapper{}
	deviceCommunicator.Init()

	deviceId, err := deviceCommunicator.CreateDevice(context.Background())
	if err != nil {
		t.Fatalf("Error on CreateDevice: %v", err)
	}

	loginChannel := make(chan error, 1)
	connectionCallbackFunc := buildConnectionCallbackFunc(loginChannel, t)

	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceId, connectionCallbackFunc, id1, port1IntValue, username1, password1, "", "tutk", "default", "https"); err != nil {
		t.Fatalf("Error on DeviceLogin: %v", err)
	}

	loginTimeout := time.After(15 * time.Second)
	select {
	case err := <-loginChannel:
		if err != nil {
			t.Fatalf("Error on DeviceLogin: %v", err)
		}
	case <-loginTimeout:
		t.Fatalf("Timeout waiting for login response")
	}

	logoutTimeout := time.After(5 * time.Second)
	logoutChannel := make(chan error, 1)
	go func() {
		if err := deviceCommunicator.DeviceLogout(context.Background(), deviceId); err != nil {
			logoutChannel <- err
		}
		if err := deviceCommunicator.DestroyDevice(context.Background(), deviceId); err != nil {
			t.Fatalf("Error on DestroyDevice: %v", err)
		}
		logoutChannel <- nil
	}()
	select {
	case err := <-logoutChannel:
		if err != nil {
			t.Fatalf("Error on DeviceLogout: %v", err)
		}
	case <-logoutTimeout:
		t.Fatalf("Timeout waiting for logout and destroy to complete. Timestamp: %s", time.Now().Format(time.RFC3339))
	}
}

func TestMultipleCamerasOnSameThreadEndToEnd(t *testing.T) {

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

	deviceCommunicator := &SDKWrapper{}
	deviceCommunicator.Init()

	deviceId1, err := deviceCommunicator.CreateDevice(context.Background())
	if err != nil {
		t.Fatalf("Error creating device: %v", err)
	}

	deviceId2, err := deviceCommunicator.CreateDevice(context.Background())
	if err != nil {
		t.Fatalf("Error creating device: %v", err)
	}

	loginChannel1 := make(chan error, 1)
	loginChannel2 := make(chan error, 1)

	connectionCallbackFunc1 := buildConnectionCallbackFunc(loginChannel1, t)
	connectionCallbackFunc2 := buildConnectionCallbackFunc(loginChannel2, t)

	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceId1, connectionCallbackFunc1, id1, port1IntValue, username1, password1, "", "tutk", "default", "https"); err != nil {
		t.Fatalf("Error on DeviceLogin 1: %v", err)
	}
	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceId2, connectionCallbackFunc2, id2, port2IntValue, username2, password2, "", "tutk", "default", "https"); err != nil {
		t.Fatalf("Error on DeviceLogin 2: %v", err)
	}

	loginTimeout := time.After(15 * time.Second)
	select {
	case err := <-loginChannel1:
		if err != nil {
			t.Fatalf("Error on DeviceLogin: %v", err)
		}
	case <-loginTimeout:
		t.Fatalf("Timeout waiting for login response")
	}

	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceId2); err != nil {
		t.Fatalf("Error on DeviceLogout: %v", err)
	}
	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceId1); err != nil {
		t.Fatalf("Error on DeviceLogout: %v", err)
	}

	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceId1); err != nil {
		t.Fatalf("Error on DestroyDevice: %v", err)
	}
	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceId2); err != nil {
		t.Fatalf("Error on DestroyDevice: %v", err)
	}

}

func TestSingleCameraSingleDeviceMultipleConcurrentLogins(t *testing.T) {
	//TODO
}

func TestSingleDeviceMultipleLogouts(t *testing.T) {
	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
	username1, _ := os.LookupEnv("TEST_USERNAME_1")
	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
	port1, _ := os.LookupEnv("TEST_PORT_1")
	port1IntValue, _ := strconv.Atoi(port1)

	deviceCommunicator := &SDKWrapper{}
	deviceCommunicator.Init()

	deviceId1, err := deviceCommunicator.CreateDevice(context.Background())
	if err != nil {
		t.Fatalf("Error on CreateDevice: %v", err)
	}

	loginChannel := make(chan error, 1)
	connectionCallbackFunc := buildConnectionCallbackFunc(loginChannel, t)

	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceId1, connectionCallbackFunc, id1, port1IntValue, username1, password1, "", "tutk", "default", "https"); err != nil {
		t.Fatalf("Error on DeviceLogin: %v", err)
	}

	loginTimeout := time.After(15 * time.Second)
	select {
	case err := <-loginChannel:
		if err != nil {
			t.Fatalf("Error on DeviceLogin: %v", err)
		}
	case <-loginTimeout:
		t.Fatalf("Timeout waiting for login response")
	}

	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceId1); err != nil {
		t.Fatalf("Error on DeviceLogout: %v", err)
	}

	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceId1); err != nil {
		t.Fatalf("Error on DestroyDevice: %v", err)
	}

	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceId1); err != nil {
		t.Fatalf("Error on DestroyDevice: %v", err)
	}

}

//TODO: This is flapping. Find a way to avoid it
// func TestSingleCameraMultipleDevicesMultipleSerialLogins(t *testing.T) {
// 	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
// 	username1, _ := os.LookupEnv("TEST_USERNAME_1")
// 	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
// 	port1, _ := os.LookupEnv("TEST_PORT_1")
// 	port1IntValue, _ := strconv.Atoi(port1)

// 	deviceCommunicator := &SDKWrapper{}
// 	deviceCommunicator.Init()

// 	deviceId1, err := deviceCommunicator.CreateDevice(context.Background())
// 	if err != nil {
// 		t.Fatalf("Error on CreateDevice: %v", err)
// 	}

// 	deviceId2, err := deviceCommunicator.CreateDevice(context.Background())
// 	if err != nil {
// 		t.Fatalf("Error on CreateDevice: %v", err)
// 	}

// 	loginChannel1 := make(chan error, 1)
// 	loginChannel2 := make(chan error, 1)

// 	connectionCallbackFunc1 := buildConnectionCallbackFunc(loginChannel1, t)
// 	connectionCallbackFunc2 := buildConnectionCallbackFunc(loginChannel2, t)

// 	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceId1, connectionCallbackFunc1, id1, port1IntValue, username1, password1, "", "tutk", "default", "https"); err != nil {
// 		t.Fatalf("Error on DeviceLogin 1: %v", err)
// 	}

// 	loginTimeout := time.After(15 * time.Second)
// 	select {
// 	case err := <-loginChannel1:
// 		if err != nil {
// 			t.Fatalf("Error on DeviceLogin 1: %v", err)
// 		}
// 	case <-loginTimeout:
// 		t.Fatalf("Timeout waiting for login response")
// 	}
// 	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceId2, connectionCallbackFunc2, id1, port1IntValue, username1, password1, "", "tutk", "default", "https"); err != nil {
// 		t.Fatalf("Error on DeviceLogin 2: %v", err)
// 	}

// 	loginTimeout = time.After(15 * time.Second)
// 	select {
// 	case err := <-loginChannel2:
// 		if err != nil {
// 			//TODO: This is flapping. Find a way to avoid it
// 			t.Fatalf("Error on DeviceLogin 2: %v", err)
// 		}
// 	case <-loginTimeout:
// 		t.Fatalf("Timeout waiting for login response")
// 	}

// 	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceId1); err != nil {
// 		t.Fatalf("Error on DeviceLogout: %v", err)
// 	}
// 	//TODO: Test if we are still able to fetch data from device 2 here (After the first logout)
// 	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceId2); err != nil {
// 		t.Fatalf("Error on DeviceLogout: %v", err)
// 	}

// 	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceId1); err != nil {
// 		t.Fatalf("Error on DestroyDevice: %v", err)
// 	}
// 	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceId2); err != nil {
// 		t.Fatalf("Error on DestroyDevice: %v", err)
// 	}
// }

// TODO: This test might flap. Find a way to avoid it
// func TestSingleCameraSingleDeviceMultipleSerialLogins(t *testing.T) {
// 	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
// 	username1, _ := os.LookupEnv("TEST_USERNAME_1")
// 	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
// 	port1, _ := os.LookupEnv("TEST_PORT_1")
// 	port1IntValue, _ := strconv.Atoi(port1)

// 	deviceCommunicator := &SDKWrapper{}
// 	deviceCommunicator.Init()

// 	deviceId1, err := deviceCommunicator.CreateDevice(context.Background())
// 	if err != nil {
// 		t.Fatalf("Error on CreateDevice: %v", err)
// 	}

// 	loginChannel1 := make(chan error, 1)
// 	connectionCallbackFunc1 := buildConnectionCallbackFunc(loginChannel1, t)

// 	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceId1, connectionCallbackFunc1, id1, port1IntValue, username1, password1, "", "tutk", "default", "https"); err != nil {
// 		t.Fatalf("Error on DeviceLogin: %v", err)
// 	}

// 	loginTimeout := time.After(15 * time.Second)
// 	select {
// 	case err := <-loginChannel1:
// 		if err != nil {
// 			t.Fatalf("Error on DeviceLogin: %v", err)
// 		}
// 	case <-loginTimeout:
// 		t.Fatalf("Timeout waiting for login response 1")
// 	}

// 	loginChannel2 := make(chan error, 1)
// 	connectionCallbackFunc2 := buildConnectionCallbackFunc(loginChannel2, t)

// 	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceId1, connectionCallbackFunc2, id1, port1IntValue, username1, password1, "", "tutk", "default", "https"); err != nil {
// 		t.Fatalf("Error on DeviceLogin: %v", err)
// 	}

// 	loginTimeout = time.After(15 * time.Second)
// 	select {
// 	case err := <-loginChannel2:
// 		if err != nil {
// 			t.Fatalf("Error on DeviceLogin: %v", err)
// 		}
// 	case <-loginTimeout:
// 		t.Fatalf("Timeout waiting for login response 2")
// 	}

// 	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceId1); err != nil {
// 		t.Fatalf("Error on DeviceLogout: %v", err)
// 	}

// 	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceId1); err != nil {
// 		t.Fatalf("Error on DestroyDevice: %v", err)
// 	}

// }

//TODO: Uncomment and find a way to possibly avoid the crash that happens in this test
// func TestSingleDeviceMultipleDestroys(t *testing.T) {
// 	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
// 	username1, _ := os.LookupEnv("TEST_USERNAME_1")
// 	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
// 	port1, _ := os.LookupEnv("TEST_PORT_1")
// 	port1IntValue, _ := strconv.Atoi(port1)

// 	deviceCommunicator := &SDKWrapper{}
// 	deviceCommunicator.Init()

// 	deviceId1, err := deviceCommunicator.CreateDevice(context.Background())
// 	if err != nil {
// 		t.Fatalf("Error on CreateDevice: %v", err)
// 	}

// 	loginChannel := make(chan error, 1)
// 	connectionCallbackFunc := buildConnectionCallbackFunc(loginChannel, t)

// 	deviceCommunicator.DeviceLogin(context.Background(), deviceId1, connectionCallbackFunc, id1, port1IntValue, username1, password1, "", "tutk", "default", "https")

// 	loginTimeout := time.After(15 * time.Second)
// 	select {
// 	case err := <-loginChannel:
// 		if err != nil {
// 			t.Fatalf("Error on DeviceLogin: %v", err)
// 		}
// 	case <-loginTimeout:
// 		t.Fatalf("Timeout waiting for login response")
// 	}

// 	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceId1); err != nil {
// 		t.Fatalf("Error on DeviceLogout: %v", err)
// 	}

// 	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceId1); err != nil {
// 		t.Fatalf("Error on DestroyDevice: %v", err)
// 	}

// 	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceId1); err != nil {
// 		t.Fatalf("Error on DestroyDevice: %v", err)
// 	}
// }

//TODO: TestSingleDeviceDestroyWithoutLogout
//TODO: TestFetchDataAfterLogout
//TODO: TestFetchDataAfterDestroy

//TODO: Test on different threads

//TODO: Try multiple calls on the same device

// LEFT OFF: Multiple login calls on the same device

func buildConnectionCallbackFunc(loginChannel chan error, t *testing.T) func(param string, userParam uintptr) {
	return func(param string, userParam uintptr) {
		var connectionResponse cameraactivity.ConnectionCallbackParam
		if err := json.Unmarshal([]byte(param), &connectionResponse); err != nil {
			t.Fatalf("Error parsing main JSON: %v", err)
			return
		}
		switch connectionResponse.Status {
		case "p2p mode":
			//TODO: Handle
		case "relay mode":
			//TODO: Handle
		case "lan mode":
			//TODO: Handle
		case "none mode":
			//TODO: Handle
		case "success":
			loginChannel <- nil
		default:
			loginChannel <- errors.New("connection failed with status: " + connectionResponse.Status)
		}
	}
}
