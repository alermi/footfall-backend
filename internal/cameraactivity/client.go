package cameraactivity

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go-listen/internal/constants"
	"go-listen/internal/models"
	"io"
	"log/slog"
	"net/http"
	"time"

	"cloud.google.com/go/civil"
)

type CameraActivityClient struct {
	cameraConnectionConfig models.CameraConnectionConfig
	communicator           DeviceCommunicator
	deviceId               uintptr
	connectionInfo         *ConnectionCallbackInfo
	channelName            string
	httpClient             *http.Client
}

// TODO: Probably move the create device outside the constructor
func NewCameraActivityClient(ctx context.Context, cameraConnectionConfig models.CameraConnectionConfig, communicator DeviceCommunicator) (*CameraActivityClient, error) {
	if communicator == nil {
		return nil, errors.New("communicator is nil")
	}
	if !communicator.IsInitialized() {
		return nil, errors.New("communicator was not initialized")
	}
	deviceId, err := communicator.CreateDevice(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create a communicator device: %w", err)
	}
	httpClient := &http.Client{
		Timeout: constants.HTTP_CLIENT_TIMEOUT,
	}
	return &CameraActivityClient{cameraConnectionConfig: cameraConnectionConfig, communicator: communicator, deviceId: deviceId, channelName: "", httpClient: httpClient}, nil
}

func (ch *CameraActivityClient) DestroyDevice(ctx context.Context) error {
	destroyDeviceErr := ch.communicator.DestroyDevice(ctx, ch.deviceId)

	if destroyDeviceErr != nil {
		slog.Error("Error on DestroyDevice", "error", destroyDeviceErr)
		return destroyDeviceErr
	}
	return nil
}

func (ch *CameraActivityClient) GetCameraConnectionConfig() models.CameraConnectionConfig {
	return ch.cameraConnectionConfig
}

// TODO: Add context and timeout https://www.youtube.com/watch?v=kaZOXRqFPCw&t=759s
func (ch *CameraActivityClient) Connect(ctx context.Context, username string, password string) error {
	timeoutContext, cancel := context.WithTimeout(ctx, constants.CLIENT_CONNECT_TIMEOUT)
	defer cancel()
	loginChannel := make(chan LoginResponse, 1)
	connectionCallbackFunc := createConnectionCallbackFunc(loginChannel)
	//TODO: Reconsider initializing the context here
	err := ch.communicator.DeviceLogin(timeoutContext, ch.deviceId, connectionCallbackFunc, ch.cameraConnectionConfig.P2pId, ch.cameraConnectionConfig.Port, username, password, ch.cameraConnectionConfig.DdnsIdServerAddr, ch.cameraConnectionConfig.P2pType, ch.cameraConnectionConfig.OemType, ch.cameraConnectionConfig.Protocol)
	if err != nil {
		slog.Error("Error on DeviceLogin", "error", err)
		return err
	}
	select {
	case <-timeoutContext.Done():
		slog.Warn("Context timed out while waiting for login response")
		return errors.New("login timed out")
	case loginResponse := <-loginChannel:
		// Successfully received login response
		slog.Info("Login response received")
		if loginResponse.err != nil {
			slog.Error("Error in login response", "error", loginResponse.err)
			return loginResponse.err
		}
		connectionInfo := loginResponse.connectionInfo
		if connectionInfo.IP == "" || connectionInfo.Port == 0 || connectionInfo.Token == "" {
			return errors.New("invalid ConnectionCallbackInfo")
		}
		channelInfo := connectionInfo.ChannelInfo
		if channelInfo.Data.Param.Type != "array" {
			return errors.New("ChannelInfo type is not array")
		}
		channels := channelInfo.Data.Param.Items
		if len(channels) == 0 {
			return errors.New("no channels found")
		}

		//TODO: Figure out the channel

		//TODO: Remove
		if len(channels) > 1 {
			// log.Println("WARNING: More than one channel found: " + fmt.Sprint(channels))
			return errors.New("more than one channel found")
		}

		//TODO: Are we even supposed to send this to all channels? What even are channels?
		//TODO: Handle if there are more than one channel and if it is not CH1
		channel := channels[0]

		// for _, channel := range channels {
		ch.channelName = channel.Channel

		if ch.channelName != "CH1" {
			slog.Warn("Channel is not CH1", "channel_name", ch.channelName)
		}
		ch.connectionInfo = &loginResponse.connectionInfo

		return nil
	}
}

type LoginResponse struct {
	connectionInfo ConnectionCallbackInfo
	err            error
}

// TODO: Add context and timeout https://www.youtube.com/watch?v=kaZOXRqFPCw&t=759s
func createConnectionCallbackFunc(loginChannel chan LoginResponse) ConnectionCallbackFunc {
	return func(param string, userParam uintptr) {
		var connectionResponse ConnectionCallbackParam
		//TODO: Check if SDK is still initialized and we are still logged in
		if err := json.Unmarshal([]byte(param), &connectionResponse); err != nil {
			slog.Error("Error parsing main JSON in connection callback func", "error", err)
			return
		}
		slog.Debug("Connection response status", "status", connectionResponse.Status)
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
			// 	//TODO: Find a way to add timeout to this or make sure it doesnt wait forever if the success is never returned.
			loginChannel <- LoginResponse{
				connectionInfo: connectionResponse.Info,
				err:            nil,
			}
		default:
			loginChannel <- LoginResponse{
				connectionInfo: connectionResponse.Info,
				err:            errors.New("connection failed with status: " + connectionResponse.Status),
			}
		}
	}
}

func (ch *CameraActivityClient) Disconnect(ctx context.Context) error {
	//TODO: Reconsider initializing the context here
	logOutErr := ch.communicator.DeviceLogout(ctx, ch.deviceId)
	//TODO: Handle what happens if the logout fails. Do we need to destroy the device anyway?

	if logOutErr != nil {
		slog.Error("Error on DeviceLogout", "error", logOutErr)
		return logOutErr
	}

	return nil
}

type FetchResponse struct {
	val []int32
	err error
}

func (ch *CameraActivityClient) FetchCrossCountingDailyStat(ctx context.Context, date civil.Date, detectionType models.DetectionType, crossType models.CrossType, timeout time.Duration) (val []int32, err error) {
	timeoutContext, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return ch.getCrossCountingDailyStats(timeoutContext, date, detectionType, crossType)
}

type CrossCountingResponse struct {
	values []int32
	err    error
}

type ccSearchParams struct {
	SearchDate    string `json:"search_date"`
	ReportType    string `json:"report_type"`
	DetectionType string `json:"detection_type"`
	CrossType     string `json:"cross_type"`
}

type ccChannelInfo map[string]ccSearchParams

type ccRequestData struct {
	ChannelInfo ccChannelInfo `json:"channel_info"`
}
type ccRequestBody struct {
	Data ccRequestData `json:"data"`
}

// TODO: Move this to the device communicator
// TODO: Maybe change channel to int? What are the possibilities?
// TODO: Dealing with time. Reconsider time zones when done
// TODO: Make sure these parameters that are passed in make sense
func (ch *CameraActivityClient) getCrossCountingDailyStats(ctx context.Context, date civil.Date, detectionType models.DetectionType, crossType models.CrossType) ([]int32, error) {
	//TODO: Check if SDK is still initialized and we are still logged in
	if ch.connectionInfo == nil {
		return nil, errors.New("connection info is nil")
	}
	extension := "/API/AI/CCStatistics/Set"
	//TODO: Consider https
	url := fmt.Sprintf("http://%s:%d%s", ch.connectionInfo.IP, ch.connectionInfo.Port, extension)

	reqBody := ccRequestBody{
		Data: ccRequestData{
			ChannelInfo: ccChannelInfo{
				ch.channelName: ccSearchParams{
					SearchDate:    fmt.Sprintf("%d-%d-%d", date.Year, date.Month, date.Day),
					ReportType:    "Daily report",
					DetectionType: string(detectionType),
					CrossType:     string(crossType),
				},
			},
		},
	}
	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}
	response, err := sendPOSTRequest(ctx, url, bytes.NewReader(jsonBody), ch.connectionInfo.Cookie, ch.connectionInfo.Token, ch.httpClient)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("response status not OK (%v)", response.StatusCode)
	}

	var ccStatsResponse CCStatsResponse
	decoder := json.NewDecoder(response.Body)
	if err = decoder.Decode(&ccStatsResponse); err != nil {
		return nil, err
	}

	val, ok := ccStatsResponse.Data.ChannelInfo[ch.channelName]
	if !ok {
		return nil, errors.New("channel not found in response")
	}

	returnedStats := val.Report
	if len(returnedStats) != constants.HOURS_IN_DAY {
		return nil, errors.New("returned stats length is not 24")
	}

	return returnedStats, nil
}

func sendPOSTRequest(ctx context.Context, url string, bodyReader io.Reader, cookie string, token string, httpClient *http.Client) (*http.Response, error) {
	//TODO: Consider https
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bodyReader)

	if err != nil {
		slog.Error("Error creating POST request", "error", err)
		return nil, err
	}

	request.Header.Add("Cookie", cookie)
	request.Header.Add("X-csrftoken", token)
	request.Header.Add("Content-Type", "application/json")

	return httpClient.Do(request)
}
