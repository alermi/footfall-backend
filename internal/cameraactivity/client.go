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
	"log"
	"net/http"
	"time"

	"cloud.google.com/go/civil"
)

type ConnectionCallbackFunc func(param string, userParam uintptr)

type DeviceCommunicator interface {
	Init() error
	Uninit() error
	IsInitialized() bool
	CreateDevice(ctx context.Context) (uintptr, error)
	DestroyDevice(ctx context.Context, deviceId uintptr) error
	DeviceLogin(ctx context.Context, deviceId uintptr, callback ConnectionCallbackFunc, ipOrId string, port int, username string, password string, ddnsIdServerAddr string, p2pType string, oemType string, protocol string) error
	DeviceLogout(ctx context.Context, deviceId uintptr) error
}

type CameraActivityClient struct {
	camera         *models.Camera
	communicator   DeviceCommunicator
	deviceId       uintptr
	connectionInfo *ConnectionCallbackInfo
	channelName    string
}

// TODO: Probably move the create device outside the constructor
func NewCameraActivityClient(ctx context.Context, camera *models.Camera, communicator DeviceCommunicator) *CameraActivityClient {
	//TODO: Reconsider this
	// if communicator == nil || !communicator.IsInitialized() {
	// 	return nil
	// }
	deviceId, err := communicator.CreateDevice(ctx)
	if err != nil {
		log.Println("Error on CreateDevice: ", err)
	}
	return &CameraActivityClient{camera: camera, communicator: communicator, deviceId: deviceId, channelName: ""}
}

func (ch *CameraActivityClient) DestroyDevice(ctx context.Context) error {
	//TODO: Reconsider initializing the context here
	destroyDeviceErr := ch.communicator.DestroyDevice(ctx, ch.deviceId)

	if destroyDeviceErr != nil {
		log.Println("Error on DestroyDevice: ", destroyDeviceErr)
		return destroyDeviceErr
	}
	return nil
}

func (ch *CameraActivityClient) GetCameraModel() models.Camera {
	return *ch.camera
}

// TODO: Add context and timeout https://www.youtube.com/watch?v=kaZOXRqFPCw&t=759s
func (ch *CameraActivityClient) Connect(ctx context.Context, username string, password string) error {
	timeoutContext, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	loginChannel := make(chan LoginResponse)
	connectionCallbackFunc := createConnectionCallbackFunc(loginChannel)
	//TODO: Reconsider initializing the context here
	err := ch.communicator.DeviceLogin(timeoutContext, ch.deviceId, connectionCallbackFunc, ch.camera.P2pId, ch.camera.Port, username, password, ch.camera.DdnsIdServerAddr, ch.camera.P2pType, ch.camera.OemType, ch.camera.Protocol)
	if err != nil {
		log.Println("Error on DeviceLogin: ", err)
		return err
	}
	select {
	case <-timeoutContext.Done():
		log.Println("Context timed out while waiting for login response")
		return errors.New("Login timed out")
	case loginResponse := <-loginChannel:
		// Successfully received login response
		log.Println("Login response received")
		if loginResponse.err != nil {
			log.Println("Error in login response: ", loginResponse.err)
			return loginResponse.err
		}
		connectionInfo := loginResponse.connectionInfo
		if connectionInfo.IP == "" || connectionInfo.Port == 0 || connectionInfo.Token == "" {
			return errors.New("Invalid ConnectionCallbackInfo")
		}
		channelInfo := connectionInfo.ChannelInfo
		if channelInfo.Data.Param.Type != "array" {
			return errors.New("ChannelInfo type is not array")
		}
		channels := channelInfo.Data.Param.Items
		if len(channels) == 0 {
			return errors.New("No channels found")
		}

		//TODO: Figure out the channel

		//TODO: Remove
		if len(channels) > 1 {
			// log.Println("WARNING: More than one channel found: " + fmt.Sprint(channels))
			return errors.New("More than one channel found")
		}

		//TODO: Are we even supposed to send this to all channels? What even are channels?
		//TODO: Handle if there are more than one channel and if it is not CH1
		channel := channels[0]

		// for _, channel := range channels {
		ch.channelName = channel.Channel

		if ch.channelName != "CH1" {
			log.Println("WARNING: Channel is not CH1: " + ch.channelName)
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
			log.Println("Error parsing main JSON: ", err)
			log.Println("Failed to parse the param: ", param)
			return
		}
		log.Println("Connection response status: ", connectionResponse.Status)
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
				err:            errors.New("Connection failed with status: " + connectionResponse.Status),
			}
		}
	}
}

func (ch *CameraActivityClient) Disconnect(ctx context.Context) error {
	//TODO: Reconsider initializing the context here
	logOutErr := ch.communicator.DeviceLogout(ctx, ch.deviceId)
	//TODO: Handle what happens if the logout fails. Do we need to destroy the device anyway?

	if logOutErr != nil {
		log.Println("Error on DeviceLogout: ", logOutErr)
		return logOutErr
	}

	return nil
}

type FetchResponse struct {
	val []int32
	err error
}

func (ch *CameraActivityClient) FetchCrossCountingDailyStat(ctx context.Context, date civil.Date, detectionType models.DetectionType, crossType models.CrossType, timeout time.Duration, retryCount int) ([]int32, error) {
	// defer wg.Done()

	timeoutContext, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	respch := make(chan FetchResponse)

	go func() {
		vals, err := ch.getCrossCountingDailyStats(date, detectionType, crossType)

		respch <- FetchResponse{
			val: vals,
			err: err,
		}

	}()
	//TODO: Maybe remove the retry here
	for {
		select {
		case <-timeoutContext.Done():
			log.Println("Context timed out for date: ", date.Year, date.Month, date.Day, "and channel: ", ch.channelName)
			//TODO: Handle timeout. Retry?
			if retryCount > 0 {
				log.Println("Retrying fetchCrossCountingDailyStats for date: ", date.Year, date.Month, date.Day, "and channel: ", ch.channelName)
				val, err := ch.FetchCrossCountingDailyStat(ctx, date, detectionType, crossType, timeout, retryCount-1)
				if err == nil {
					log.Println("Fetch succeeded after retry")
				}
				return val, err
			}
			return nil, errors.New("Fetch timed out")
		case resp := <-respch:
			if resp.err != nil {
				log.Println("Error encountered while fetching cross counting daily stats: ", resp.err)
				//TODO: Handle error. Retry?
				if retryCount > 0 {
					log.Println("Retrying fetchCrossCountingDailyStats for date: ", date.Year, date.Month, date.Day, "and channel: ", ch.channelName)
					val, err := ch.FetchCrossCountingDailyStat(ctx, date, detectionType, crossType, timeout, retryCount-1)
					if err == nil {
						log.Println("Fetch succeeded after retry")
					}
					return val, err
				}
				return nil, resp.err
			}
			return resp.val, nil
		}
	}
}

type CrossCountingResponse struct {
	values []int32
	err    error
}

// TODO: Move this to the device communicator
// TODO: Maybe change channel to int? What are the possibilities?
// TODO: Dealing with time. Reconsider time zones when done
// TODO: Make sure these parameters that are passed in make sense
func (ch *CameraActivityClient) getCrossCountingDailyStats(date civil.Date, detectionType models.DetectionType, crossType models.CrossType) ([]int32, error) {
	//TODO: Check if SDK is still initialized and we are still logged in
	extension := "/API/AI/CCStatistics/Set"
	//TODO: Consider https
	url := fmt.Sprintf("http://%s:%d%s", ch.connectionInfo.IP, ch.connectionInfo.Port, extension)
	body := fmt.Sprintf(`{
		"data": {
			"channel_info": {
				"%s": {
					"search_date": "%d-%d-%d",
					"report_type": "Daily report",
					"detection_type": "%s",
					"cross_type": "%s"
				}
			}
		}
	}`, ch.channelName, date.Year, date.Month, date.Day, string(detectionType), string(crossType))

	// log.Println("Sending POST request for date: ", date.Year, date.Month, date.Day)
	response, err := sendPOSTRequest(url, body, ch.connectionInfo.Cookie, ch.connectionInfo.Token)
	// log.Println("Received POST response: ", response)
	if err != nil {
		return nil, err
	}

	if response.StatusCode != http.StatusOK {
		return nil, errors.New("Response status not OK")
	}
	defer response.Body.Close()
	bodyReader := io.Reader(response.Body)
	var ccStatsResponse CCStatsResponse
	decoder := json.NewDecoder(bodyReader)
	if err = decoder.Decode(&ccStatsResponse); err != nil {
		return nil, err
	}

	val, ok := ccStatsResponse.Data.ChannelInfo[ch.channelName]
	if !ok {
		return nil, errors.New("Channel not found in response")
	}

	returnedStats := val.Report
	if len(returnedStats) != constants.HOURS_IN_DAY {
		return nil, errors.New("Returned stats length is not 24")
	}

	return returnedStats, nil
}

func sendPOSTRequest(url string, body string, cookie string, token string) (*http.Response, error) {
	jsonBody := []byte(body)
	//TODO: Consider https
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(jsonBody))

	if err != nil {
		log.Println("Error creating POST request:", err)
		return nil, err
	}

	request.Header.Add("Cookie", cookie)
	request.Header.Add("X-csrftoken", token)
	request.Header.Add("Content-Type", "application/json")

	return http.DefaultClient.Do(request)
}
