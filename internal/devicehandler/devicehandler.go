package devicehandler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go-listen/internal/models"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/storage"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/lib/pq"
)

var isSDKInitialized bool = false

func Init() error {
	if isSDKInitialized {
		return errors.New("SDK is already initialized")
	}
	err := rssdkwrapper.InitSDK()
	if err != nil {
		return err
	}
	isSDKInitialized = true
	//TODO: add rs_init_log call
	return nil
}

func Uninit() error {
	if !isSDKInitialized {
		return errors.New("SDK is not initialized")
	}
	err := rssdkwrapper.UninitSDK()
	if err != nil {
		return err
	}
	isSDKInitialized = false
	return nil
}

// TODO: Make thread safe
func TriggerCrossCountingDataFetch(camera *models.Camera, username string, password string, dates []Date, detectionType string, storage *storage.Storage) error {
	if !isSDKInitialized {
		return errors.New("SDK is not initialized")
	}
	deviceId, err := rssdkwrapper.CreateDevice()
	if err != nil {
		return err
	}
	defer rssdkwrapper.DestroyDevice(deviceId)
	// if err := rssdkwrapper.DeviceLogin(deviceId, callback, id, 80, username, password, "", "tutk", "default", "https"); err != nil {

	//TODO: Find a way to add timeout to this or make sure it doesnt wait forever if the success is never returned.
	connectionWaitGroup := new(sync.WaitGroup)
	connectionWaitGroup.Add(1)
	connectionCallbackFunc := createCCStatsConnectionCallbackFunc(camera, dates, detectionType, storage, connectionWaitGroup)
	err = rssdkwrapper.DeviceLogin(deviceId, connectionCallbackFunc, camera.P2pId, camera.Port, username, password, "", "tutk", "default", "https", 0)
	if err != nil {
		return err
	}
	defer rssdkwrapper.DeviceLogout(deviceId)

	//TODO: Set a timeout for if the wg never gets called from the callback
	connectionWaitGroup.Wait()
	return nil
}

func createCCStatsConnectionCallbackFunc(camera *models.Camera, dates []Date, detectionType string, storage *storage.Storage, logOutWg *sync.WaitGroup) rssdkwrapper.ConnectionCallbackFunc {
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
			fetchAndStoreCrossCountingStats(camera, connectionResponse, dates, detectionType, storage, logOutWg)
		default:
			log.Println("Connection failed with status: ", connectionResponse.Status)
		}
	}
}

func fetchAndStoreCrossCountingStats(camera *models.Camera, connectionResponse ConnectionCallbackParam, dates []Date, detectionType string, storage *storage.Storage, logOutWg *sync.WaitGroup) {
	//TODO: Make sure the date list is a reasonable size
	if connectionResponse.Info.IP == "" || connectionResponse.Info.Port == 0 || connectionResponse.Info.Token == "" {
		//TODO: Handle waitgroup, retry
		//TODO: Remove error log or return
		log.Println("Invalid ConnectionCallbackInfo")
		return
	}

	//TODO: Figure out the channel
	channelInfo := connectionResponse.Info.ChannelInfo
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
	crossTypes := []string{"Cross In", "Cross Out"}

	respch := make(chan CrossCountingResponse, len(dates)*len(crossTypes))
	for _, date := range dates {
		for _, crossType := range crossTypes {
			getStatsWg.Add(1)
			go func() {
				defer getStatsWg.Done()
				getCrossCountingReponse(connectionResponse.Info, channelName, date, detectionType, crossType, respch)
			}()
		}
	}

	go func() {
		getStatsWg.Wait()
		close(respch)
	}()

	for response := range respch {
		//TODO: Handle Returned errors (maybe retry)
		if response.err != nil {
			log.Println("Error getting cross counting response:", response.err)
			continue
		}
		log.Println("Stats for channel", channelName, "on date", response.data.date.Year, response.data.date.Month, response.data.date.Day, "for", response.data.crossType, ":", response.data.values)
		processCrossCountingResponse(camera.ID, response.data, storage)
	}
	logOutWg.Done()
}

// TODO: Consider multiple channels for a camera(we arent passing channels currently)
func processCrossCountingResponse(cameraId uint, crossCountingData CrossCountingData, storage *storage.Storage) {
	//TODO: Validate all the inputs including the array length

	//TODO: Do not assume the timezone of the camera, calculate, or get it from the camera
	// timeZone := time.FixedZone("UTC+3", 0)
	// countObjects := make([]*models.CameraCrossCount, len(crossCountingData.values))
	// for i, value := range crossCountingData.values {
	// 	hour := i
	// 	crossCount := &models.CameraCrossCount{
	// 		CameraId:      cameraId,
	// 		CrossType:     crossCountingData.crossType,
	// 		DetectionType: crossCountingData.detectionType,
	// 		Timestamp:     time.Date(crossCountingData.date.Year, time.Month(crossCountingData.date.Month), crossCountingData.date.Day, hour, 0, 0, 00, timeZone),
	// 		Count:         uint64(value),
	// 	}
	// 	countObjects[i] = crossCount
	// }
	// storage.InsertCameraCrossCounts(countObjects)

	//TODO: Consider fixing to UTC? I dont think this timezone matters since we are only storing the day portion
	timeZone := time.FixedZone("UTC+3", 0)
	dbCrossCountModel := models.CameraDailyCrossCount{
		CameraId:      cameraId,
		CrossType:     crossCountingData.crossType,
		DetectionType: crossCountingData.detectionType,
		Day:           time.Date(crossCountingData.date.Year, time.Month(crossCountingData.date.Month), crossCountingData.date.Day, 0, 0, 0, 0, timeZone),
		HourlyData:    pq.Int32Array(crossCountingData.values),
	}
	storage.InsertCameraDailyCrossCount(&dbCrossCountModel)

}

type CrossCountingData struct {
	values        []int32
	channel       string
	date          Date
	detectionType string
	crossType     string
}

type CrossCountingResponse struct {
	data CrossCountingData
	err  error
}

// TODO: Add context and timout if it takes too long: https://www.youtube.com/watch?v=kaZOXRqFPCw
func getCrossCountingReponse(info ConnectionCallbackInfo, channel string, date Date, detectionType string, crossType string, respch chan CrossCountingResponse) {
	val, err := getCrossCountingDailyStats(info, channel, date, detectionType, crossType)
	if err != nil {
		respch <- CrossCountingResponse{
			data: CrossCountingData{},
			err:  err,
		}
		return
	}
	response := CrossCountingResponse{
		data: CrossCountingData{
			values:        val,
			channel:       channel,
			date:          date,
			detectionType: detectionType,
			crossType:     crossType,
		},
		err: err,
	}
	respch <- response
	return
}

// TODO: Maybe change channel to int? What are the possibilities?
// TODO: Dealing with time. Reconsider time zones when done
// TODO: Make sure these parameters that are passed in make sense
func getCrossCountingDailyStats(info ConnectionCallbackInfo, channel string, date Date, detectionType string, crossType string) ([]int32, error) {
	//TODO: Check if SDK is still initialized and we are still logged in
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
