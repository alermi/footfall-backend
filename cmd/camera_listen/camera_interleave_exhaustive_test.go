package main

import (
	"context"
	"errors"
	"fmt"
	"go-listen/internal/cameraactivity"
	"go-listen/internal/models"
	"go-listen/internal/rssdkwrapper"
	"os"
	"strconv"
	"testing"
	"time"
)

const (
	INITIAL_LIFECYCLE_STATE LifecycleState = iota
	CREATED_LIFECYCLE_STATE
	CONNECTED_LIFECYCLE_STATE
	DISCONNECTED_LIFECYCLE_STATE
	DESTROYED_LIFECYCLE_STATE

	NUMBER_OF_LIFECYCLE_STATES
)

const NUMBER_OF_LIFECYCLE_TRANSITIONS = NUMBER_OF_LIFECYCLE_STATES - 1

type LifecycleState int

type CameraActivityLifecycle struct {
	camera             models.Camera
	deviceCommunicator cameraactivity.DeviceCommunicator
	lifecycleState     LifecycleState
	cameraActivity     *cameraactivity.CameraActivityClient
	ctx                context.Context
	username           string
	password           string
	t                  *testing.T
}

func NewCameraActivityLifecycle(camera models.Camera, username string, password string, deviceCommunicator cameraactivity.DeviceCommunicator, ctx context.Context, t *testing.T) *CameraActivityLifecycle {
	return &CameraActivityLifecycle{camera: camera, username: username, password: password, deviceCommunicator: deviceCommunicator, ctx: ctx, lifecycleState: 0, t: t, cameraActivity: nil}
}

func (cal *CameraActivityLifecycle) Initialize() error {
	client := cameraactivity.NewCameraActivityClient(cal.ctx, &cal.camera, cal.deviceCommunicator)
	if client == nil {
		return errors.New("client was not created successfully")
	}
	cal.cameraActivity = client
	cal.lifecycleState = CREATED_LIFECYCLE_STATE
	return nil
}

func (cal *CameraActivityLifecycle) Connect() error {
	if err := cal.cameraActivity.Connect(cal.ctx, cal.username, cal.password); err != nil {
		// cal.t.Fatalf("Error connecting camera: %v", err)
		return err
	}
	cal.lifecycleState = CONNECTED_LIFECYCLE_STATE
	return nil
}

func (cal *CameraActivityLifecycle) Disconnect() error {
	if err := cal.cameraActivity.Disconnect(cal.ctx); err != nil {
		// cal.t.Fatalf("Error disconnecting camera: %v", err)
		return err
	}
	cal.lifecycleState = DISCONNECTED_LIFECYCLE_STATE
	return nil
}

func (cal *CameraActivityLifecycle) Destroy() error {
	if err := cal.cameraActivity.DestroyDevice(cal.ctx); err != nil {
		// cal.t.Fatalf("Error destroying camera: %v", err)
		return err
	}
	cal.lifecycleState = DESTROYED_LIFECYCLE_STATE
	return nil
}

func (cal *CameraActivityLifecycle) ProgressToNextState() error {
	switch cal.lifecycleState {
	case INITIAL_LIFECYCLE_STATE:
		return cal.Initialize()
	case CREATED_LIFECYCLE_STATE:
		return cal.Connect()
	case CONNECTED_LIFECYCLE_STATE:
		return cal.Disconnect()
	case DISCONNECTED_LIFECYCLE_STATE:
		return cal.Destroy()
	case DESTROYED_LIFECYCLE_STATE:
		cal.t.Fatal("Camera activity lifecycle is already destroyed")
		return errors.New(("Camera activity lifecycle is already destroyed"))
	default:
		cal.t.Fatalf("Invalid lifecycle state: %d", cal.lifecycleState)
		return fmt.Errorf("Invalid lifecycle state: %d", cal.lifecycleState)

	}
}

func (cal *CameraActivityLifecycle) CleanUp() {
	switch cal.lifecycleState {
	case CREATED_LIFECYCLE_STATE:
		cal.Destroy()
	case CONNECTED_LIFECYCLE_STATE:
		cal.Disconnect()
		cal.Destroy()
	case DISCONNECTED_LIFECYCLE_STATE:
		cal.Destroy()
	}
}

/*
The purpose of this function is to produce the set of unique scenarios where two cameras move through their lifecycle states in an interleaved manner.
It will generate a 2 dimensional slice, where each slice will consist of 1s and 2s. 1 will represent camera 1 moving on to the next state, 2 will represent camera 2 moving on to the next state.
It should NOT produce duplicate scenarios, and should produce all possible unique combinations of 1s and 2s in an array of length 8.
HOWEVER, it should also not produce scenarios where if cameras were flipped, the same scenario would be produced.
For example, [1, 2, 1, 2, 1, 2, 1, 2] and [2, 1, 2, 1, 2, 1, 2, 1] are the same scenario. We should NOT produce both of these scenarios.
*/
const NUM_CAMERAS = 2

func produceInterleavedProgressToNextStateArrays() [][]int {
	// We will solve the duplication problem by fixing the first element to 1 in all scenarios.
	scenariosWithMissingInitialNumber := buildScenariosRecursively(int(NUMBER_OF_LIFECYCLE_TRANSITIONS)-1, int(NUMBER_OF_LIFECYCLE_TRANSITIONS))
	finalResult := make([][]int, len(scenariosWithMissingInitialNumber))
	for i := 0; i < len(scenariosWithMissingInitialNumber); i++ {
		finalResult[i] = append([]int{1}, scenariosWithMissingInitialNumber[i]...)
	}
	return finalResult
}

func buildScenariosRecursively(numOnesLeft int, numTwosLeft int) [][]int {
	if numOnesLeft == 0 {
		returnArray := make([][]int, 1)
		returnArray[0] = make([]int, numTwosLeft)
		for i := 0; i < numTwosLeft; i++ {
			returnArray[0][i] = 2
		}
		return returnArray
	}
	if numTwosLeft == 0 {
		returnArray := make([][]int, 1)
		returnArray[0] = make([]int, numOnesLeft)
		for i := 0; i < numOnesLeft; i++ {
			returnArray[0][i] = 1
		}
		return returnArray
	}
	combinedMatrix := make([][]int, 0)
	arrays1 := buildScenariosRecursively(numOnesLeft-1, numTwosLeft)
	for i := 0; i < len(arrays1); i++ {
		currArray := arrays1[i]
		newArray := append([]int{1}, currArray...)
		combinedMatrix = append([][]int{newArray}, combinedMatrix...)
	}

	arrays2 := buildScenariosRecursively(numOnesLeft, numTwosLeft-1)
	for i := 0; i < len(arrays2); i++ {
		currArray := arrays2[i]
		newArray := append([]int{2}, currArray...)
		combinedMatrix = append([][]int{newArray}, combinedMatrix...)
	}
	return combinedMatrix
}

func TestInterleavedScenarios(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping TestInterleavedScenarios in short mode")
	}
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
	ctx := context.Background()
	scenarios := produceInterleavedProgressToNextStateArrays()
	for i := range len(scenarios) {
		currScenario := scenarios[i]
		t.Run(fmt.Sprintf("scenario-%d: %v", i+1, currScenario), func(t *testing.T) {
			lifecycle1 := NewCameraActivityLifecycle(camera1, username1, password1, deviceCommunicator, ctx, t)
			defer lifecycle1.CleanUp()

			lifecycle2 := NewCameraActivityLifecycle(camera2, username2, password2, deviceCommunicator, ctx, t)
			defer lifecycle2.CleanUp()

			for j := range currScenario {
				time.Sleep(1 * time.Second)
				var err error
				var currLifecycle *CameraActivityLifecycle
				if currScenario[j] == 1 {
					currLifecycle = lifecycle1
				} else {
					currLifecycle = lifecycle2
				}
				nextState := currLifecycle.lifecycleState + 1
				err = currLifecycle.ProgressToNextState()

				if err != nil {
					t.Fatalf("camera with p2p id %s failed to progress to state %d: %v", currLifecycle.camera.P2pId, nextState, err)
				}
			}
		})
	}
}
