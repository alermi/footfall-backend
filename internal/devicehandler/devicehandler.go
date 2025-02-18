package devicehandler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go-listen/internal/rssdkwrapper"
	"io"
	"log"
	"net/http"
	"time"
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
func FetchDeviceData(id string, port int, username string, password string) error {
	if !isSDKInitialized {
		return errors.New("SDK is not initialized")
	}
	deviceId, err := rssdkwrapper.CreateDevice()
	if err != nil {
		return err
	}
	// TODO: Find a way to wait till callback is returned to destroy and logout
	defer rssdkwrapper.DestroyDevice(deviceId)
	// if err := rssdkwrapper.DeviceLogin(deviceId, callback, id, 80, username, password, "", "tutk", "default", "https"); err != nil {
	log.Println("Logging in")
	err = rssdkwrapper.DeviceLogin(deviceId, handleConnectionCallback, id, port, username, password, "", "tutk", "default", "https")
	if err != nil {
		return err
	}

	defer rssdkwrapper.DeviceLogout(deviceId)

	//TODO: Remove
	time.Sleep(10 * time.Second)

	return nil
}

func handleConnectionCallback(param string, user_param uintptr) {
	//TODO: Check if SDK is still initialized and we are still logged in
	var connectionResponse ConnectionCallbackParam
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
		sendPOSTRequest(connectionResponse.Info)
	default:
		log.Println("Connection failed with status: ", connectionResponse.Status)
	}
}

func sendPOSTRequest(info ConnectionCallbackInfo) {
	//TODO: Check if SDK is still initialized and we are still logged in
	if info.IP == "" || info.Port == 0 || info.Token == "" {
		log.Println("Invalid ConnectionCallbackInfo")
		return
	}

	//TODO: Consider https
	extension := "/API/AI/CCStatistics/Set"

	url := fmt.Sprintf("http://%s:%d%s", info.IP, info.Port, extension)
	//TODO: Build this string dynamically
	jsonBody := []byte(`{
		"data": {
			"channel_info": {
				"CH1": {
					"search_date": "2024-11-28",
					"ai_cross_count": true,
					"report_type": "Daily report",
					"detection_type": "Motion",
					"cross_type": "Cross In"
				}
			}
		}
	}`)

	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(jsonBody))

	if err != nil {
		log.Println("Error creating POST request:", err)
		return
	}

	request.Header.Add("Cookie", info.Cookie)
	request.Header.Add("X-csrftoken", info.Token)
	request.Header.Add("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		log.Println("Error sending POST request:", err)
		return
	}
	defer response.Body.Close()

	log.Println("Response status:", response.Status)
	if response.StatusCode != http.StatusOK {
		log.Println("Response status not OK. Stopping. Code:", response.StatusCode)
		return
	}

	bodyBytes, err := io.ReadAll(response.Body)
	if err != nil {
		log.Fatal(err)
	}
	bodyString := string(bodyBytes)
	//TODO: Handle the data
	log.Println("Response Body:", bodyString)
}
