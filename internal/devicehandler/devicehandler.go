package devicehandler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
)

func ConnectionCallback(param string, user_param uintptr) {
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
		SendPOSTRequest(connectionResponse.Info)
	default:
		log.Println("Connection failed with status: ", connectionResponse.Status)
	}
}

func SendPOSTRequest(info ConnectionCallbackInfo) {
	if info.IP == "" || info.Port == 0 || info.Token == "" {
		log.Println("Invalid ConnectionCallbackInfo")
		return
	}

	//TODO: Consider https
	extension := "/API/AI/CCStatistics/Set"

	url := fmt.Sprintf("http://%s:%d%s", info.IP, info.Port, extension)
	log.Println("URL: ", url)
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
