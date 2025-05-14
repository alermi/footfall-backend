package camerahandler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"io"
	"log"
	"net/http"
	"sync"

	"cloud.google.com/go/civil"
	"github.com/lib/pq"
)

type ConnectionCallbackFunc func(param string, userParam uintptr)

type DeviceCommunicator interface {
	Init() error
	Uninit() error
	IsInitialized() bool
	CreateDevice() (uintptr, error)
	DestroyDevice(deviceId uintptr) error
	DeviceLogin(deviceId uintptr, callback ConnectionCallbackFunc, ipOrId string, port int, username string, password string, ddnsIdServerAddr string, p2pType string, oemType string, protocol string, userParam uintptr) error
	DeviceLogout(deviceId uintptr) error
}

type CameraHandler struct {
	camera         *models.Camera
	communicator   DeviceCommunicator
	deviceId       uintptr
	connectionInfo *ConnectionCallbackInfo
}

func NewCameraHandler(camera *models.Camera, communicator DeviceCommunicator) *CameraHandler {
	// if communicator == nil || !communicator.IsInitialized() {
	// 	return nil
	// }
	deviceId, err := communicator.CreateDevice()
	if err != nil {
		log.Println("Error on CreateDevice: ", err)
	}
	return &CameraHandler{camera: camera, communicator: communicator, deviceId: deviceId}
}

func (ch *CameraHandler) GetCameraModel() models.Camera {
	return *ch.camera
}

// TODO: Add context and timeout https://www.youtube.com/watch?v=kaZOXRqFPCw&t=759s
func (ch *CameraHandler) Connect(username string, password string) error {
	loginChannel := make(chan LoginResponse)
	connectionCallbackFunc := createConnectionCallbackFunc(ch.camera, loginChannel)
	err := ch.communicator.DeviceLogin(ch.deviceId, connectionCallbackFunc, ch.camera.P2pId, ch.camera.Port, username, password, "", "tutk", "default", "https", 0)
	if err != nil {
		return err
	}
	loginResponse := <-loginChannel
	if loginResponse.err != nil {
		return err
	}
	ch.connectionInfo = &loginResponse.connectionInfo
	return nil
}

type LoginResponse struct {
	connectionInfo ConnectionCallbackInfo
	err            error
}

// TODO: Add context and timeout https://www.youtube.com/watch?v=kaZOXRqFPCw&t=759s
func createConnectionCallbackFunc(camera *models.Camera, loginChannel chan LoginResponse) ConnectionCallbackFunc {
	return func(param string, userParam uintptr) {
		var connectionResponse ConnectionCallbackParam
		//TODO: Check if SDK is still initialized and we are still logged in
		if err := json.Unmarshal([]byte(param), &connectionResponse); err != nil {
			log.Println("Error parsing main JSON: ", err)
			log.Println("Failed to parse the param: ", param)
			return
		}
		switch connectionResponse.Status {
		case "p2p mode":
			log.Println("Connection response status: ", connectionResponse.Status)
			//TODO: Handle
		case "relay mode":
			log.Println("Connection response status: ", connectionResponse.Status)
			//TODO: Handle
		case "lan mode":
			log.Println("Connection response status: ", connectionResponse.Status)
			//TODO: Handle
		case "none mode":
			log.Println("Connection response status: ", connectionResponse.Status)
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

func (ch *CameraHandler) Disconnect() error {
	logOutErr := ch.communicator.DeviceLogout(ch.deviceId)
	destroyDeviceErr := ch.communicator.DestroyDevice(ch.deviceId)
	//TODO: Handle what happens if the logout fails. Do we need to destroy the device anyway?
	if logOutErr != nil {
		return logOutErr
	}
	if destroyDeviceErr != nil {
		return destroyDeviceErr
	}
	return nil
}

func (ch *CameraHandler) FetchAndStoreCCData(dates []civil.Date, detectionType string, crossType string, storage *storage.Storage, wg *sync.WaitGroup) error {
	defer wg.Done()
	//TODO: Remove
	log.Println("FetchAndStoreCCData called")
	//TODO: Perhaps check that the connection is actually valid instead of just checking if the data is there
	if ch.connectionInfo == nil {
		return errors.New("Connection info is not available")
	}
	fetchAndStoreCrossCountingStats(ch.camera, *ch.connectionInfo, dates, detectionType, crossType, storage)
	return nil
}

func fetchAndStoreCrossCountingStats(camera *models.Camera, connectionInfo ConnectionCallbackInfo, dates []civil.Date, detectionType string, crossType string, storage *storage.Storage) {
	//TODO: Make sure the date list is a reasonable size
	if connectionInfo.IP == "" || connectionInfo.Port == 0 || connectionInfo.Token == "" {
		//TODO: Handle waitgroup, retry
		//TODO: Remove error log or return
		log.Println("Invalid ConnectionCallbackInfo")
		return
	}

	//TODO: Figure out the channel
	channelInfo := connectionInfo.ChannelInfo
	if channelInfo.Data.Param.Type != "array" {
		//TODO: Handle
		log.Println("ChannelInfo type is not array")
		return
	}
	channels := channelInfo.Data.Param.Items
	if len(channels) == 0 {
		log.Println("No channels found")
		return
	}

	//TODO: Remove
	if len(channels) > 1 {
		log.Println("WARNING: More than one channel found: " + fmt.Sprint(channels))
	}

	//TODO: Are we even supposed to send this to all channels? What even are channels?
	//TODO: Handle if there are more than one channel and if it is not CH1
	channel := channels[0]

	// for _, channel := range channels {
	channelName := channel.Channel

	if channelName != "CH1" {
		log.Println("WARNING: Channel is not CH1: " + channelName)
	}
	getStatsWg := sync.WaitGroup{}
	//TODO: Switch to iota
	// crossTypes := []string{"Cross In", "Cross Out"}

	for _, date := range dates {
		// for _, crossType := range crossTypes {
		getStatsWg.Add(1)
		// TODO: Add context and timout if it takes too long: https://www.youtube.com/watch?v=kaZOXRqFPCw

		go func() {
			defer getStatsWg.Done()
			//TODO: Maybe wait for all the responses and save all at once for performance reasons in the future
			vals, err := getCrossCountingDailyStats(connectionInfo, channelName, date, detectionType, crossType)
			if err != nil {
				//TODO: Handle
				log.Println("Error encountered while fetching cross counting daily stats: ", err)
				return
			}
			err = processCrossCountingDailyResponse(camera.ID, crossType, detectionType, date, vals, storage)
			if err != nil {
				//TODO: Handle
				log.Println("Could not save stats for channel", channelName, "on date", date.Year, date.Month, date.Day, "for", crossType, ":", vals, ". Error: ", err)
			}
			log.Println("Saved stats for channel", channelName, "on date", date.Year, date.Month, date.Day, "for", crossType, ":", vals)

		}()
		// }
	}
	getStatsWg.Wait()
}

// TODO: Consider multiple channels for a camera(we arent passing channels currently)
func processCrossCountingDailyResponse(cameraId uint, crossType string, detectionType string, date civil.Date, crossCountingDailyData []int32, storage *storage.Storage) error {
	//TODO: Validate all the inputs including the array length
	dbCrossCountModel := models.CameraDailyCrossCount{
		CameraId:      cameraId,
		CrossType:     crossType,
		DetectionType: detectionType,
		Date:          date,
		HourlyData:    pq.Int32Array(crossCountingDailyData),
	}
	return storage.InsertCameraDailyCrossCount(&dbCrossCountModel)

}

type CrossCountingResponse struct {
	values []int32
	err    error
}

// TODO: Move this to the device communicator
// TODO: Maybe change channel to int? What are the possibilities?
// TODO: Dealing with time. Reconsider time zones when done
// TODO: Make sure these parameters that are passed in make sense
func getCrossCountingDailyStats(info ConnectionCallbackInfo, channel string, date civil.Date, detectionType string, crossType string) ([]int32, error) {
	//TODO: Check if SDK is still initialized and we are still logged in
	extension := "/API/AI/CCStatistics/Set"
	//TODO: Consider https
	url := fmt.Sprintf("http://%s:%d%s", info.IP, info.Port, extension)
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
	}`, channel, date.Year, date.Month, date.Day, detectionType, crossType)

	response, err := sendPOSTRequest(url, body, info.Cookie, info.Token)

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

	val, ok := ccStatsResponse.Data.ChannelInfo[channel]
	if !ok {
		return nil, errors.New("Channel not found in response")
	}

	returnedStats := val.Report
	if len(returnedStats) != 24 {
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
