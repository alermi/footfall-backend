package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/cameraclient"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/rssdkwrapper"
	"github.com/alermi/footfall-backend/internal/testutils"
	"testing"
	"time"
)

const (
	InitialLifecycleState LifecycleState = iota
	CreatedLifecycleState
	ConnectedLifecycleState
	DisconnectedLifecycleState
	DestroyedLifecycleState

	NumberOfLifecycleStates
)

const NumberOfLifecycleTransitions = NumberOfLifecycleStates - 1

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
	return &CameraLifecycle{camera: camera, username: username, password: password, deviceCommunicator: deviceCommunicator, ctx: ctx, lifecycleState: InitialLifecycleState, t: t, cameraClient: nil}
}

func (cal *CameraLifecycle) Initialize() error {
	client, err := cameraclient.NewCameraClient(cal.ctx, cal.deviceCommunicator, cal.camera)
	if err != nil {
		return fmt.Errorf("client was not created successfully: %w", err)
	}
	cal.cameraClient = client
	cal.lifecycleState = CreatedLifecycleState
	return nil
}

func (cal *CameraLifecycle) Connect() error {
	if err := cal.cameraClient.Connect(cal.ctx, cal.username, cal.password); err != nil {
		return err
	}
	cal.lifecycleState = ConnectedLifecycleState
	return nil
}

func (cal *CameraLifecycle) Disconnect() error {
	if err := cal.cameraClient.Disconnect(cal.ctx); err != nil {
		return err
	}
	cal.lifecycleState = DisconnectedLifecycleState
	return nil
}

func (cal *CameraLifecycle) Destroy() error {
	if err := cal.cameraClient.DestroyDevice(cal.ctx); err != nil {
		return err
	}
	cal.lifecycleState = DestroyedLifecycleState
	return nil
}
func (cal *CameraLifecycle) ProgressToNextState() error {
	switch cal.lifecycleState {
	case InitialLifecycleState:
		return cal.Initialize()
	case CreatedLifecycleState:
		return cal.Connect()
	case ConnectedLifecycleState:
		return cal.Disconnect()
	case DisconnectedLifecycleState:
		return cal.Destroy()
	case DestroyedLifecycleState:
		return errors.New("camera lifecycle is already destroyed")
	default:
		return fmt.Errorf("invalid lifecycle state: %d", cal.lifecycleState)
	}
}
func (cal *CameraLifecycle) CleanUp() {
	switch cal.lifecycleState {
	case CreatedLifecycleState:
		cal.Destroy()
	case ConnectedLifecycleState:
		cal.Disconnect()
		cal.Destroy()
	case DisconnectedLifecycleState:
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
const NumCameras = 2

func produceInterleavedProgressToNextStateArrays() [][]int {
	// We will solve the duplication problem by fixing the first element to 1 in all scenarios.
	scenariosWithMissingInitialNumber := buildScenariosRecursively(int(NumberOfLifecycleTransitions)-1, int(NumberOfLifecycleTransitions))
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
	ctx := context.Background()
	scenarios := produceInterleavedProgressToNextStateArrays()
	for i, currScenario := range scenarios {
		t.Run(fmt.Sprintf("scenario-%d: %v", i+1, currScenario), func(t *testing.T) {
			lifecycle1 := NewCameraLifecycle(camera1, fixture1.Username, fixture1.Password, deviceCommunicator, ctx, t)
			defer lifecycle1.CleanUp()

			lifecycle2 := NewCameraLifecycle(camera2, fixture2.Username, fixture2.Password, deviceCommunicator, ctx, t)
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
					t.Fatalf("camera with p2p id %s failed to progress to state %d: %v", currLifecycle.camera.P2PID, nextState, err)
				}
			}
		})
	}
}
