package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/cameraclient"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/rssdkwrapper"
	"github.com/alermi/footfall-backend/internal/testutils"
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

type CameraLifecycle struct {
	camera             models.CameraConnectionConfig
	deviceCommunicator cameraclient.DeviceCommunicator
	lifecycleState     LifecycleState
	cameraClient       *cameraclient.CameraClient
	ctx                context.Context
	username           string
	password           string
	t                  *testing.T
}

func NewCameraLifecycle(camera models.CameraConnectionConfig, username string, password string, deviceCommunicator cameraclient.DeviceCommunicator, ctx context.Context, t *testing.T) *CameraLifecycle {
	return &CameraLifecycle{camera: camera, username: username, password: password, deviceCommunicator: deviceCommunicator, ctx: ctx, lifecycleState: INITIAL_LIFECYCLE_STATE, t: t, cameraClient: nil}
}

func (cal *CameraLifecycle) Initialize() error {
	client, err := cameraclient.NewCameraClient(cal.ctx, cal.deviceCommunicator, cal.camera)
	if err != nil {
		return fmt.Errorf("client was not created successfully: %w", err)
	}
	cal.cameraClient = client
	cal.lifecycleState = CREATED_LIFECYCLE_STATE
	return nil
}

func (cal *CameraLifecycle) Connect() error {
	if err := cal.cameraClient.Connect(cal.ctx, cal.username, cal.password); err != nil {
		return err
	}
	cal.lifecycleState = CONNECTED_LIFECYCLE_STATE
	return nil
}

func (cal *CameraLifecycle) Disconnect() error {
	if err := cal.cameraClient.Disconnect(cal.ctx); err != nil {
		return err
	}
	cal.lifecycleState = DISCONNECTED_LIFECYCLE_STATE
	return nil
}

func (cal *CameraLifecycle) Destroy() error {
	if err := cal.cameraClient.DestroyDevice(cal.ctx); err != nil {
		return err
	}
	cal.lifecycleState = DESTROYED_LIFECYCLE_STATE
	return nil
}
func (cal *CameraLifecycle) ProgressToNextState() error {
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
		return errors.New("camera lifecycle is already destroyed")
	default:
		return fmt.Errorf("invalid lifecycle state: %d", cal.lifecycleState)
	}
}
func (cal *CameraLifecycle) CleanUp() {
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
	ctx := context.Background()
	scenarios := produceInterleavedProgressToNextStateArrays()
	for i, currScenario := range scenarios {
		t.Run(fmt.Sprintf("scenario-%d: %v", i+1, currScenario), func(t *testing.T) {
			lifecycle1 := NewCameraLifecycle(camera1, testConfig.Username1, testConfig.Password1, deviceCommunicator, ctx, t)
			defer lifecycle1.CleanUp()

			lifecycle2 := NewCameraLifecycle(camera2, testConfig.Username2, testConfig.Password2, deviceCommunicator, ctx, t)
			defer lifecycle2.CleanUp()

			for j := range currScenario {
				time.Sleep(1 * time.Second)
				var err error
				var currLifecycle *CameraLifecycle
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
