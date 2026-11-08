package cameraclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/constants"
	"github.com/alermi/footfall-backend/internal/models"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"cloud.google.com/go/civil"
)

func logFDs(label string) int {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	slog.Debug("FD count", "label", label, "count", len(entries))
	return len(entries)
}

const (
	ApiPathSystemConfigDateTimeGet = "/API/SystemConfig/DateTime/Get"
	ApiPathSystemConfigNTPGet      = "/API/SystemConfig/NTP/Get"
	ApiPathSystemConfigDSTGet      = "/API/SystemConfig/DST/Get"
	ApiPathAICCStatisticsSet       = "/API/AI/CCStatistics/Set"

	ApiResultSuccess = "success"
)

type CameraClient struct {
	cameraConnectionConfig models.CameraConnectionConfig
	communicator           DeviceCommunicator
	deviceId               uintptr
	connectionInfo         *ConnectionCallbackInfo
	channelName            string
	httpClient             *http.Client
}

// TODO: Probably move the create device outside the constructor
func NewCameraClient(ctx context.Context, deviceCommunicator DeviceCommunicator, cameraConnectionConfig models.CameraConnectionConfig) (*CameraClient, error) {
	fdBefore := logFDs("NewCameraClient_start")
	if deviceCommunicator == nil {
		return nil, errors.New("communicator is nil")
	}
	if !deviceCommunicator.IsInitialized() {
		return nil, errors.New("communicator was not initialized")
	}
	deviceId, err := deviceCommunicator.CreateDevice(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create a communicator device: %w", err)
	}
	fdAfterCreate := logFDs("NewCameraClient_after_CreateDevice")
	httpClient := &http.Client{
		Timeout: constants.HTTP_CLIENT_TIMEOUT,
	}
	fdAfterHttp := logFDs("NewCameraClient_after_HttpClient")
	slog.Info("NewCameraClient FD delta", "create_device_delta", fdAfterCreate-fdBefore, "http_client_delta", fdAfterHttp-fdAfterCreate)
	return &CameraClient{cameraConnectionConfig: cameraConnectionConfig, communicator: deviceCommunicator, deviceId: deviceId, channelName: "", httpClient: httpClient}, nil
}

func (ch *CameraClient) DestroyDevice(ctx context.Context) error {
	fdBefore := logFDs("DestroyDevice_start")
	// Close idle HTTP connections before destroying device
	ch.httpClient.CloseIdleConnections()
	fdAfterHttpClose := logFDs("DestroyDevice_after_CloseIdleConnections")

	destroyDeviceErr := ch.communicator.DestroyDevice(ctx, ch.deviceId)
	fdAfterDestroy := logFDs("DestroyDevice_after_destroy")

	slog.Info("DestroyDevice FD delta", "http_close_delta", fdAfterHttpClose-fdBefore, "device_destroy_delta", fdAfterDestroy-fdAfterHttpClose)

	if destroyDeviceErr != nil {
		slog.Error("Error on DestroyDevice", "error", destroyDeviceErr)
		return destroyDeviceErr
	}
	return nil
}

func (ch *CameraClient) GetCameraConnectionConfig() models.CameraConnectionConfig {
	return ch.cameraConnectionConfig
}

func (ch *CameraClient) Connect(ctx context.Context, username string, password string) error {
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
			loginChannel <- LoginResponse{
				connectionInfo: ConnectionCallbackInfo{},
				err:            fmt.Errorf("error parsing main JSON in connection callback func: %w", err),
			}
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
			loginChannel <- LoginResponse{
				connectionInfo: connectionResponse.Info,
				err:            nil,
			}
		default:
			loginChannel <- LoginResponse{
				connectionInfo: ConnectionCallbackInfo{},
				err:            fmt.Errorf("connection failed with status: %s", connectionResponse.Status),
			}
		}
	}
}

func (ch *CameraClient) Disconnect(ctx context.Context) error {
	logOutErr := ch.communicator.DeviceLogout(ctx, ch.deviceId)

	if logOutErr != nil {
		slog.Error("Error on DeviceLogout", "error", logOutErr)
		return logOutErr
	}

	return nil
}

func (ch *CameraClient) FetchCameraTimeInformation(ctx context.Context) (*CameraTimeInformation, error) {
	if ch.connectionInfo == nil {
		return nil, errors.New("connection info is nil")
	}

	result := &CameraTimeInformation{}

	dateTimeInfo, err := ch.fetchDateTime(ctx)
	if err != nil {
		return nil, err
	}
	result.DateTime = *dateTimeInfo

	if ntpInfo := ch.fetchNTPConfig(ctx); ntpInfo != nil {
		result.NTP = ntpInfo
	}

	if dstInfo := ch.fetchDSTConfig(ctx); dstInfo != nil {
		result.DST = dstInfo
	}

	return result, nil
}

func (ch *CameraClient) fetchDateTime(ctx context.Context) (*DateTimeInfo, error) {
	reqBody := map[string]interface{}{
		"data": map[string]interface{}{},
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request body: %w", err)
	}

	response, err := ch.sendPOSTRequestToCamera(ctx, ApiPathSystemConfigDateTimeGet, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("failed to send POST request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("response status not OK (%v)", response.StatusCode)
	}

	var dateTimeResponse DateTimeResponse
	if err := json.NewDecoder(response.Body).Decode(&dateTimeResponse); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if dateTimeResponse.Result != ApiResultSuccess {
		return nil, fmt.Errorf("camera returned error result: %s", dateTimeResponse.Result)
	}

	cameraTime, err := parseCameraDateTime(dateTimeResponse)
	if err != nil {
		return nil, fmt.Errorf("failed to parse camera date/time: %w", err)
	}

	return &DateTimeInfo{
		Date:       dateTimeResponse.Data.Date,
		Time:       dateTimeResponse.Data.Time,
		DateFormat: dateTimeResponse.Data.DateFormat,
		TimeFormat: dateTimeResponse.Data.TimeFormat,
		TimeZone:   dateTimeResponse.Data.TimeZone,
		ParsedTime: cameraTime,
	}, nil
}

func (ch *CameraClient) fetchNTPConfig(ctx context.Context) *NTPInfo {
	reqBody := map[string]interface{}{
		"data": map[string]interface{}{},
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		slog.Warn("Failed to marshal NTP request body", "error", err)
		return nil
	}

	response, err := ch.sendPOSTRequestToCamera(ctx, ApiPathSystemConfigNTPGet, bytes.NewReader(jsonBody))
	if err != nil {
		slog.Warn("Failed to send NTP request", "error", err)
		return nil
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		slog.Warn("Camera NTP API returned non-OK status", "status", response.StatusCode)
		return nil
	}

	var ntpResponse NTPResponse
	if err := json.NewDecoder(response.Body).Decode(&ntpResponse); err != nil {
		slog.Warn("Failed to decode NTP response", "error", err)
		return nil
	}

	if ntpResponse.Result != ApiResultSuccess {
		slog.Warn("Camera NTP API returned error result", "result", ntpResponse.Result)
		return nil
	}

	return &NTPInfo{
		NTPEnable:    ntpResponse.Data.NTPEnable,
		Server:       ntpResponse.Data.Server,
		CustomServer: ntpResponse.Data.CustomServer,
	}
}

func (ch *CameraClient) fetchDSTConfig(ctx context.Context) *DSTInfo {
	reqBody := map[string]interface{}{
		"data": map[string]interface{}{},
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		slog.Warn("Failed to marshal DST request body", "error", err)
		return nil
	}

	response, err := ch.sendPOSTRequestToCamera(ctx, ApiPathSystemConfigDSTGet, bytes.NewReader(jsonBody))
	if err != nil {
		slog.Warn("Failed to send DST request", "error", err)
		return nil
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		slog.Warn("Camera DST API returned non-OK status", "status", response.StatusCode)
		return nil
	}

	var dstResponse DSTResponse
	if err := json.NewDecoder(response.Body).Decode(&dstResponse); err != nil {
		slog.Warn("Failed to decode DST response", "error", err)
		return nil
	}

	if dstResponse.Result != ApiResultSuccess {
		slog.Warn("Camera DST API returned error result", "result", dstResponse.Result)
		return nil
	}

	return &DSTInfo{
		DSTEnable:        dstResponse.Data.DSTEnable,
		TimeOffset:       dstResponse.Data.TimeOffset,
		DSTMode:          dstResponse.Data.DSTMode,
		StartMonth:       dstResponse.Data.StartMonth,
		EndMonth:         dstResponse.Data.EndMonth,
		StartWeek:        dstResponse.Data.StartWeek,
		EndWeek:          dstResponse.Data.EndWeek,
		StartWeekday:     dstResponse.Data.StartWeekday,
		EndWeekday:       dstResponse.Data.EndWeekday,
		StartDate:        dstResponse.Data.StartDate,
		EndDate:          dstResponse.Data.EndDate,
		StartHour:        dstResponse.Data.StartHour,
		EndHour:          dstResponse.Data.EndHour,
		SupportCrossYear: dstResponse.Data.SupportCrossYear,
	}
}

func parseCameraDateTime(response DateTimeResponse) (time.Time, error) {
	dateStr := response.Data.Date
	timeStr := response.Data.Time
	dateFormat := response.Data.DateFormat
	timeZoneStr := response.Data.TimeZone

	var layout string
	switch dateFormat {
	case "DD/MM/YYYY":
		layout = "02/01/2006 15:04:05"
	case "MM/DD/YYYY":
		layout = "01/02/2006 15:04:05"
	case "YYYY/MM/DD":
		layout = "2006/01/02 15:04:05"
	case "YYYY-MM-DD":
		layout = "2006-01-02 15:04:05"
	default:
		return time.Time{}, fmt.Errorf("unsupported date format: %s", dateFormat)
	}

	dateTimeStr := fmt.Sprintf("%s %s", dateStr, timeStr)

	parsedTime, err := time.Parse(layout, dateTimeStr)
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to parse date/time string '%s' with layout '%s': %w", dateTimeStr, layout, err)
	}

	location, err := parseTimeZone(timeZoneStr)
	if err != nil {
		slog.Warn("Failed to parse timezone, using UTC", "timezone", timeZoneStr, "error", err)
		location = time.UTC
	}

	parsedTime = time.Date(
		parsedTime.Year(),
		parsedTime.Month(),
		parsedTime.Day(),
		parsedTime.Hour(),
		parsedTime.Minute(),
		parsedTime.Second(),
		parsedTime.Nanosecond(),
		location,
	)

	return parsedTime, nil
}

func parseTimeZone(tzStr string) (*time.Location, error) {
	if tzStr == "" {
		return time.UTC, nil
	}

	if tzStr == "GMT" || tzStr == "UTC" {
		return time.UTC, nil
	}

	var sign int
	var hours, minutes int
	if _, err := fmt.Sscanf(tzStr, "GMT+%d:%d", &hours, &minutes); err == nil {
		sign = 1
	} else if _, err := fmt.Sscanf(tzStr, "GMT-%d:%d", &hours, &minutes); err == nil {
		sign = -1
	} else {
		return nil, fmt.Errorf("unsupported timezone format: %s", tzStr)
	}

	offsetSeconds := sign * (hours*3600 + minutes*60)
	location := time.FixedZone(tzStr, offsetSeconds)
	return location, nil
}

func (ch *CameraClient) FetchCrossCountingDailyStat(ctx context.Context, date civil.Date, detectionType models.DetectionType, crossType models.CrossType, timeout time.Duration) (val []int32, err error) {
	timeoutContext, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return ch.getCrossCountingDailyStats(timeoutContext, date, detectionType, crossType)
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
func (ch *CameraClient) getCrossCountingDailyStats(ctx context.Context, date civil.Date, detectionType models.DetectionType, crossType models.CrossType) ([]int32, error) {
	//TODO: Check if SDK is still initialized and we are still logged in
	if ch.connectionInfo == nil {
		return nil, errors.New("connection info is nil")
	}
	if ch.channelName == "" {
		return nil, errors.New("channel name not set; ensure Connect() was called successfully")
	}

	reqBody := ccRequestBody{
		Data: ccRequestData{
			ChannelInfo: ccChannelInfo{
				ch.channelName: ccSearchParams{
					SearchDate:    date.String(),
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
	response, err := ch.sendPOSTRequestToCamera(ctx, ApiPathAICCStatisticsSet, bytes.NewReader(jsonBody))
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

func (ch *CameraClient) sendPOSTRequestToCamera(ctx context.Context, apiPath string, bodyReader io.Reader) (*http.Response, error) {
	if ch.connectionInfo == nil {
		return nil, errors.New("connection info is nil")
	}
	//TODO: Consider https
	url := fmt.Sprintf("http://%s:%d%s", ch.connectionInfo.IP, ch.connectionInfo.Port, apiPath)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bodyReader)

	if err != nil {
		slog.Error("Error creating POST request", "error", err)
		return nil, err
	}

	request.Header.Add("Cookie", ch.connectionInfo.Cookie)
	request.Header.Add("X-csrftoken", ch.connectionInfo.Token)
	request.Header.Add("Content-Type", "application/json")

	return ch.httpClient.Do(request)
}
