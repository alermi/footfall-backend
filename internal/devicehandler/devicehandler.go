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
		log.Println("WARNING: More than one channel found!")
	}

	//TODO: Are we even supposed to send this to all channels? What even are channels?
	for _, channel := range channels {
		channelName := channel.Channel
		getStatsWg := sync.WaitGroup{}
		//TODO: Make sure this list is a reasonable size
		numDates := len(dates)
		getStatsWg.Add(numDates * 2)
		for _, date := range dates {
			//TODO: Switch to iota
			//TODO: Handle Returned errors
			go getCrossCountingStats(connectionResponse.Info, channelName, date, detectionType, "Cross In", &getStatsWg)
			go getCrossCountingStats(connectionResponse.Info, channelName, date, detectionType, "Cross Out", &getStatsWg)
		}
		getStatsWg.Wait()
		logOutWg.Done()
	}
}

// TODO: Maybe change channel to int? What are the possibilities?
// TODO: Dealing with time. Reconsider time zones when done
// TODO: Make sure these parameters that are passed in make sense
func getCrossCountingStats(info ConnectionCallbackInfo, channel string, date Date, detectionType string, crossType string, wg *sync.WaitGroup) error {
	//TODO: Check if SDK is still initialized and we are still logged in
	defer wg.Done()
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
		// TODO: Remove error log or return
		log.Println("Error sending POST request:", err)
		//TODO: Handle waitgroup, retry
		return err
	}

	log.Println("Response status:", response.Status)
	if response.StatusCode != http.StatusOK {
		//TODO: Remove error log or return
		log.Println("Response status not OK. Stopping. Code:", response.StatusCode)
		//TODO: Handle waitgroup, retry
		return errors.New("Response status not OK")
	}
	defer response.Body.Close()
	bodyReader := io.Reader(response.Body)
	var ccStatsResponse CCStatsResponse
	decoder := json.NewDecoder(bodyReader)
	if err = decoder.Decode(&ccStatsResponse); err != nil {
		log.Println("Error parsing CC response JSON: ", err)
		return err
	}

	val, ok := ccStatsResponse.Data.ChannelInfo[channel]
	if !ok {
		log.Println("Channel not found in response")
		return errors.New("Channel not found in response")
	}

	returnedStats := val.Report
	if len(returnedStats) != 24 {
		//TODO: Remove error log or return
		log.Println("Returned stats length is not 24")
		return errors.New("Returned stats length is not 24")
	}

	//TODO: Communicate up with channel
	log.Println("Stats for channel", channel, "on date", date.Year, date.Month, date.Day, "for", crossType, ":", returnedStats)
	return nil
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
