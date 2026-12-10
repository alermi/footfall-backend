//go:build !norssdk

package rssdkwrapper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/alermi/footfall-backend/internal/cameraclient"
	"github.com/alermi/footfall-backend/internal/testutils"
)

func TestSingleCameraEndToEnd(t *testing.T) {
	fixture := testutils.RequireCamera(t, 1)
	deviceCommunicator := &SDKAdapter{}
	deviceCommunicator.Init()

	deviceID, err := deviceCommunicator.CreateDevice(context.Background())
	if err != nil {
		t.Fatalf("Error on CreateDevice: %v", err)
	}
	defer func() {
		if err := deviceCommunicator.DestroyDevice(context.Background(), deviceID); err != nil {
			t.Errorf("Error on DestroyDevice: %v", err)
		}
	}()

	loginChannel := make(chan error, 1)
	connectionCallbackFunc := buildConnectionCallbackFunc(loginChannel, t)

	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceID, connectionCallbackFunc, fixture.P2PID, fixture.Port, fixture.Username, fixture.Password, "", "tutk", "default", "https"); err != nil {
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

	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceID); err != nil {
		t.Fatalf("Error on DeviceLogout: %v", err)
	}
}

func TestMultipleCamerasOnSameThreadEndToEnd(t *testing.T) {
	fixture1 := testutils.RequireCamera(t, 1)
	fixture2 := testutils.RequireCamera(t, 2)

	deviceCommunicator := &SDKAdapter{}
	deviceCommunicator.Init()

	deviceID1, err := deviceCommunicator.CreateDevice(context.Background())
	if err != nil {
		t.Fatalf("Error creating device: %v", err)
	}

	defer func() {
		if err := deviceCommunicator.DestroyDevice(context.Background(), deviceID1); err != nil {
			t.Errorf("Error on DestroyDevice: %v", err)
		}
	}()

	deviceID2, err := deviceCommunicator.CreateDevice(context.Background())
	if err != nil {
		t.Fatalf("Error creating device: %v", err)
	}

	defer func() {
		if err := deviceCommunicator.DestroyDevice(context.Background(), deviceID2); err != nil {
			t.Errorf("Error on DestroyDevice: %v", err)
		}
	}()

	loginChannel1 := make(chan error, 1)
	loginChannel2 := make(chan error, 1)

	connectionCallbackFunc1 := buildConnectionCallbackFunc(loginChannel1, t)
	connectionCallbackFunc2 := buildConnectionCallbackFunc(loginChannel2, t)

	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceID1, connectionCallbackFunc1, fixture1.P2PID, fixture1.Port, fixture1.Username, fixture1.Password, "", "tutk", "default", "https"); err != nil {
		t.Fatalf("Error on DeviceLogin 1: %v", err)
	}
	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceID2, connectionCallbackFunc2, fixture2.P2PID, fixture2.Port, fixture2.Username, fixture2.Password, "", "tutk", "default", "https"); err != nil {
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

	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceID2); err != nil {
		t.Fatalf("Error on DeviceLogout: %v", err)
	}
	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceID1); err != nil {
		t.Fatalf("Error on DeviceLogout: %v", err)
	}

}

func TestSingleCameraSingleDeviceMultipleConcurrentLogins(t *testing.T) {
	//TODO
}

func TestSingleDeviceMultipleLogouts(t *testing.T) {
	fixture := testutils.RequireCamera(t, 1)
	deviceCommunicator := &SDKAdapter{}
	deviceCommunicator.Init()

	deviceID1, err := deviceCommunicator.CreateDevice(context.Background())
	if err != nil {
		t.Fatalf("Error on CreateDevice: %v", err)
	}

	defer func() {
		if err := deviceCommunicator.DestroyDevice(context.Background(), deviceID1); err != nil {
			t.Errorf("Error on DestroyDevice: %v", err)
		}
	}()

	loginChannel := make(chan error, 1)
	connectionCallbackFunc := buildConnectionCallbackFunc(loginChannel, t)

	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceID1, connectionCallbackFunc, fixture.P2PID, fixture.Port, fixture.Username, fixture.Password, "", "tutk", "default", "https"); err != nil {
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

	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceID1); err != nil {
		t.Fatalf("Error on DeviceLogout: %v", err)
	}

	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceID1); err != nil {
		t.Fatalf("Error on DeviceLogout: %v", err)
	}

}

// TODO: Flaky. Before uncommenting, rewrite with SDKAdapter and testutils.RequireCamera; SDKWrapper no longer exists.
// func TestSingleCameraMultipleDevicesMultipleSerialLogins(t *testing.T) {
// 	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
// 	username1, _ := os.LookupEnv("TEST_USERNAME_1")
// 	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
// 	port1, _ := os.LookupEnv("TEST_PORT_1")
// 	port1IntValue, _ := strconv.Atoi(port1)

// 	deviceCommunicator := &SDKWrapper{}
// 	deviceCommunicator.Init()

// 	deviceID1, err := deviceCommunicator.CreateDevice(context.Background())
// 	if err != nil {
// 		t.Fatalf("Error on CreateDevice: %v", err)
// 	}

// 	deviceID2, err := deviceCommunicator.CreateDevice(context.Background())
// 	if err != nil {
// 		t.Fatalf("Error on CreateDevice: %v", err)
// 	}

// 	loginChannel1 := make(chan error, 1)
// 	loginChannel2 := make(chan error, 1)

// 	connectionCallbackFunc1 := buildConnectionCallbackFunc(loginChannel1, t)
// 	connectionCallbackFunc2 := buildConnectionCallbackFunc(loginChannel2, t)

// 	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceID1, connectionCallbackFunc1, id1, port1IntValue, username1, password1, "", "tutk", "default", "https"); err != nil {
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
// 	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceID2, connectionCallbackFunc2, id1, port1IntValue, username1, password1, "", "tutk", "default", "https"); err != nil {
// 		t.Fatalf("Error on DeviceLogin 2: %v", err)
// 	}

// 	loginTimeout = time.After(15 * time.Second)
// 	select {
// 	case err := <-loginChannel2:
// 		if err != nil {
// 			t.Fatalf("Error on DeviceLogin 2: %v", err)
// 		}
// 	case <-loginTimeout:
// 		t.Fatalf("Timeout waiting for login response")
// 	}

// 	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceID1); err != nil {
// 		t.Fatalf("Error on DeviceLogout: %v", err)
// 	}
// 	//TODO: Test if we are still able to fetch data from device 2 here (After the first logout)
// 	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceID2); err != nil {
// 		t.Fatalf("Error on DeviceLogout: %v", err)
// 	}

// 	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceID1); err != nil {
// 		t.Fatalf("Error on DestroyDevice: %v", err)
// 	}
// 	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceID2); err != nil {
// 		t.Fatalf("Error on DestroyDevice: %v", err)
// 	}
// }

// TODO: Might be flaky. Before uncommenting, rewrite with SDKAdapter and testutils.RequireCamera.
// func TestSingleCameraSingleDeviceMultipleSerialLogins(t *testing.T) {
// 	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
// 	username1, _ := os.LookupEnv("TEST_USERNAME_1")
// 	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
// 	port1, _ := os.LookupEnv("TEST_PORT_1")
// 	port1IntValue, _ := strconv.Atoi(port1)

// 	deviceCommunicator := &SDKWrapper{}
// 	deviceCommunicator.Init()

// 	deviceID1, err := deviceCommunicator.CreateDevice(context.Background())
// 	if err != nil {
// 		t.Fatalf("Error on CreateDevice: %v", err)
// 	}

// 	loginChannel1 := make(chan error, 1)
// 	connectionCallbackFunc1 := buildConnectionCallbackFunc(loginChannel1, t)

// 	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceID1, connectionCallbackFunc1, id1, port1IntValue, username1, password1, "", "tutk", "default", "https"); err != nil {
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

// 	if err := deviceCommunicator.DeviceLogin(context.Background(), deviceID1, connectionCallbackFunc2, id1, port1IntValue, username1, password1, "", "tutk", "default", "https"); err != nil {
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

// 	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceID1); err != nil {
// 		t.Fatalf("Error on DeviceLogout: %v", err)
// 	}

// 	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceID1); err != nil {
// 		t.Fatalf("Error on DestroyDevice: %v", err)
// 	}

// }

// TODO: The second DestroyDevice crashes the SDK. Before uncommenting, avoid that and rewrite with
// SDKAdapter and testutils.RequireCamera.
// func TestSingleDeviceMultipleDestroys(t *testing.T) {
// 	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
// 	username1, _ := os.LookupEnv("TEST_USERNAME_1")
// 	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
// 	port1, _ := os.LookupEnv("TEST_PORT_1")
// 	port1IntValue, _ := strconv.Atoi(port1)

// 	deviceCommunicator := &SDKWrapper{}
// 	deviceCommunicator.Init()

// 	deviceID1, err := deviceCommunicator.CreateDevice(context.Background())
// 	if err != nil {
// 		t.Fatalf("Error on CreateDevice: %v", err)
// 	}

// 	loginChannel := make(chan error, 1)
// 	connectionCallbackFunc := buildConnectionCallbackFunc(loginChannel, t)

// 	deviceCommunicator.DeviceLogin(context.Background(), deviceID1, connectionCallbackFunc, id1, port1IntValue, username1, password1, "", "tutk", "default", "https")

// 	loginTimeout := time.After(15 * time.Second)
// 	select {
// 	case err := <-loginChannel:
// 		if err != nil {
// 			t.Fatalf("Error on DeviceLogin: %v", err)
// 		}
// 	case <-loginTimeout:
// 		t.Fatalf("Timeout waiting for login response")
// 	}

// 	if err := deviceCommunicator.DeviceLogout(context.Background(), deviceID1); err != nil {
// 		t.Fatalf("Error on DeviceLogout: %v", err)
// 	}

// 	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceID1); err != nil {
// 		t.Fatalf("Error on DestroyDevice: %v", err)
// 	}

// 	if err := deviceCommunicator.DestroyDevice(context.Background(), deviceID1); err != nil {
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
		var connectionResponse cameraclient.ConnectionCallbackParam
		if err := json.Unmarshal([]byte(param), &connectionResponse); err != nil {
			loginChannel <- fmt.Errorf("error parsing camera response JSON: %w", err)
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
