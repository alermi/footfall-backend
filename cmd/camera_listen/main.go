package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go-listen/internal/rssdkwrapper"
	"io"
	"log"
	"net/http"
	"os"
	"time"
)

// TODO: Parse ChannelInfo and DeviceInfo
type ConnectionCallbackInfo struct {
	ActivationPwd          bool   `json:"activation_pwd"`
	ChannelInfo            string `json:"channel_info"`
	Cookie                 string `json:"cookie"`
	DeviceInfo             string `json:"device_info"`
	IP                     string `json:"ip"`
	IsHttps                int    `json:"is_https"`
	PasswordEnc            int    `json:"password_enc"`
	Port                   int    `json:"port"`
	Protocol               string `json:"protocol"`
	RealIPOrID             string `json:"real_ip_or_id"`
	RealPort               int    `json:"real_port"`
	SupportRecoverPassword int    `json:"support_recover_password"`
	SynActivationPwdEnable bool   `json:"syn_activation_pwd_enable"`
	Token                  string `json:"token"`
	UseRecoverPassword     int    `json:"use_recover_password"`
}

type ConnectionCallbackParam struct {
	Info   ConnectionCallbackInfo `json:"info"`
	Status string                 `json:"status"`
	GID    int                    `json:"gid"`
	PID    int                    `json:"pid"`
}

type connectionCallbackGo struct {
	rssdkwrapper.ConnectionCallbackAbstract
}

type ConnectionCallbackGo interface {
	rssdkwrapper.ConnectionCallbackAbstract
	deleteConnectionCallbackAbstract()
	IsConnectionCallbackGo()
}

func (cb *connectionCallbackGo) deleteConnectionCallbackAbstract() {
	rssdkwrapper.DeleteDirectorConnectionCallbackAbstract(cb.ConnectionCallbackAbstract)
}

func (cb *connectionCallbackGo) IsConnectionCallbackGo() {}

type overwrittenMethodsOnConnectionCallbackAbstract struct {
	cb rssdkwrapper.ConnectionCallbackAbstract
}

func (info *ConnectionCallbackInfo) sendPOSTRequest() {
	if info == nil || info.IP == "" || info.Port == 0 || info.Token == "" {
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

func (om *overwrittenMethodsOnConnectionCallbackAbstract) Handle(param string, user_param uintptr) {
	var connectionResponse ConnectionCallbackParam
	if err := json.Unmarshal([]byte(param), &connectionResponse); err != nil {
		log.Println("Error parsing main JSON: %s", err)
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
		connectionResponse.Info.sendPOSTRequest()
	default:
		log.Println("Connection failed with status: ", connectionResponse.Status)
	}

}

func NewConnectionCallbackGo() ConnectionCallbackGo {
	om := &overwrittenMethodsOnConnectionCallbackAbstract{}
	cb := rssdkwrapper.NewDirectorConnectionCallbackAbstract(om)
	om.cb = cb
	return &connectionCallbackGo{ConnectionCallbackAbstract: cb}
}

func DeleteConnectionCallbackGo(cb ConnectionCallbackGo) {
	cb.deleteConnectionCallbackAbstract()
}

func main() {
	// TODO: Remove
	id, _ := os.LookupEnv("TEST_P2P_ID")
	username, _ := os.LookupEnv("TEST_USERNAME")
	password, _ := os.LookupEnv("TEST_PASSWORD")

	rssdkwrapper.Rs_sdk_wrapper_init_wrapper("")
	deviceId := rssdkwrapper.Rs_create_device()

	callback := NewConnectionCallbackGo()
	errorCode := rssdkwrapper.Rs_device_login_wrapper(deviceId, callback, id, 80, username, password, "", "tutk", "default", "https")
	if errorCode != 0 {
		log.Println("Error on login wrapper. Code: ", errorCode)
		//TODO: Handle
	}
	//TODO: Remove
	time.Sleep(10 * time.Second)
}
