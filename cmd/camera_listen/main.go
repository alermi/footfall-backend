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

type ChannelInfo struct {
	Result string `json:"result"`
	Data   struct {
		Param struct {
			Type    string `json:"type"`
			MinSize int    `json:"min_size"`
			MaxSize int    `json:"max_size"`
			Items   []struct {
				Channel            string   `json:"channel"`
				ConnectStatus      string   `json:"connect_status"`
				Ability            []string `json:"ability"`
				IntelligentAbility []string `json:"intelligent_ability"`
			} `json:"items"`
		} `json:"channel_param"`
	} `json:"data"`
}

type DeviceInfo struct {
	Result string `json:"result"`
	Data   struct {
		DeviceMainMenu                    []string               `json:"device_main_menu"`
		EncodeTypeAbility                 []string               `json:"encode_type_ability"`
		ConcentrateLinkageScheduleAbility []string               `json:"concentrate_linkage_schedule_ability"`
		PtzAbility                        map[string]interface{} `json:"ptz_ability"`
		SupportSubscribeApi               []string               `json:"support_subscribe_api"`
		SupportAiPidlcd                   bool                   `json:"support_ai_pidlcd"`
		SupportFaceConfig                 bool                   `json:"support_face_config"`
		SupportRepeatVisitor              bool                   `json:"support_repeat_visitor"`
		SupportFaceAttendance             bool                   `json:"support_face_attendance"`
		SupportHumanVehicleSearch         bool                   `json:"support_human_vehicle_search"`
		SupportPidLcdSearch               bool                   `json:"support_PidLcd_search"`
		SupportHeatMap                    bool                   `json:"support_heat_map"`
		SupportLicensePlate               bool                   `json:"support_license_plate"`
		SupportLpdEnhance                 bool                   `json:"support_lpd_enhance"`
		SupportIntrusionSearch            bool                   `json:"support_Intrusion_search"`
		SupportRegionEntranceSearch       bool                   `json:"support_RegionEntrance_search"`
		SupportRegionExitingSearch        bool                   `json:"support_RegionExiting_search"`
		DevicePreviewAiItem               []string               `json:"device_preview_AI_item"`
		SupportOcclusionDetection         bool                   `json:"support_occlusion_detection"`
		DevicePreviewAbility              []string               `json:"device_preview_ability"`
		DevPlayBackcap                    int                    `json:"dev_play_backcap"`
		DevType                           int64                  `json:"dev_type"`
		DeviceType                        string                 `json:"device_type"`
		Sound                             bool                   `json:"sound"`
		LiveSoundDisable                  map[string]bool        `json:"live_sound_disable"`
		CheckFtpUpgrade                   bool                   `json:"check_ftp_upgrade"`
		SupportScreenShots                bool                   `json:"support_screen_shots"`
		ChannelNum                        int                    `json:"channel_num"`
		StreamProfile                     struct {
			Type  string   `json:"type"`
			Items []string `json:"items"`
		} `json:"stream_profile"`
		DefaultStream            string `json:"default_stream"`
		SupportFtpUpgrade        bool   `json:"support_ftp_upgrade"`
		SupportHttpUpgrade       bool   `json:"support_http_upgrade"`
		SupportGetUpgradeUrlpw   bool   `json:"support_get_upgradeUrlpw"`
		BackupVideoEncryptionPwd struct {
			Type   string `json:"type"`
			MinLen int    `json:"min_len"`
			MaxLen int    `json:"max_len"`
		} `json:"backup_video_encryption_pwd"`
		SupportBackupVideoEncryption bool   `json:"support_backup_video_encryption"`
		PushType                     string `json:"push_type"`
		PushinfoType                 struct {
			Type  string   `json:"type"`
			Items []string `json:"items"`
		} `json:"pushinfo_type"`
		LocalAlarminNum                   int    `json:"local_alarmin_num"`
		LocalAlarmoutNum                  int    `json:"local_alarmout_num"`
		SupportIeDownSnap                 bool   `json:"support_ie_down_snap"`
		PreviewNum                        int    `json:"preview_num"`
		MacAddr                           string `json:"mac_addr"`
		P2pId                             string `json:"p2p_id"`
		Manufacturer                      string `json:"manufacturer"`
		SupportSmart                      bool   `json:"support_smart"`
		SupportSmartRecord                bool   `json:"support_smart_record"`
		SupportSubstreamPlayback          bool   `json:"support_substream_playback"`
		SupportPirRecord                  bool   `json:"support_pir_record"`
		SupportFloodLight                 bool   `json:"support_flood_light"`
		SupportRecordTag                  bool   `json:"support_record_tag"`
		SupportAac                        bool   `json:"support_aac"`
		SupportHlsServer                  bool   `json:"support_hls_server"`
		SupportSpeaker                    bool   `json:"support_speaker"`
		SupportAudioVolume                bool   `json:"support_audio_volume"`
		SupportSoundRecord                bool   `json:"support_sound_record"`
		SupportManualRecord               bool   `json:"support_manual_record"`
		SupportVideoCoverRecord           bool   `json:"support_video_cover_record"`
		SupportMoreChnPlayback            bool   `json:"support_more_chn_playback"`
		SupportAiNotificationSubscribe    bool   `json:"support_ai_notification_subscribe"`
		IshideNotificationIntervalnew824  bool   `json:"ishide_notification_intervalnew_8.2.4"`
		SupportPlaybackNewRecDetail       bool   `json:"support_playback_new_rec_detail"`
		SupportPlaybackNewRecFileDownload bool   `json:"support_playback_new_rec_file_download"`
		SupportIoRecord                   bool   `json:"support_io_record"`
		SupportAnr                        bool   `json:"support_ANR"`
		EnableEncryption                  bool   `json:"enable_encryption"`
		MediaPort                         int    `json:"media_port"`
		MediaExternalPort                 int    `json:"media_external_port"`
		UpgradeFileMaxSize                int    `json:"upgrade_file_max_size"`
		UpgradeHeadTransSize              int    `json:"upgrade_head_trans_size"`
		SupportEventchkSnap               bool   `json:"support_eventchk_snap"`
		LocalIp                           string `json:"local_ip"`
		StreamLinkage                     string `json:"stream_linkage"`
		FrModelVersion                    int    `json:"FR_model_version"`
		FdModelVersion                    int    `json:"FD_model_version"`
		SupportParamImportExport          bool   `json:"support_param_import_export"`
		SupportSoundDetection             bool   `json:"support_sound_detection"`
		SupportRoi                        bool   `json:"support_ROI"`
		SupportRecordTypeEx               bool   `json:"support_record_type_ex"`
		SupportDisarmingOnlyset           bool   `json:"support_disarming_onlyset"`
		SupportRecorderSmd                bool   `json:"support_recorder_smd"`
		SupportLogcollection              bool   `json:"support_logcollection"`
	} `json:"data"`
}

type ConnectionCallbackInfo struct {
	ActivationPwd          bool        `json:"activation_pwd"`
	ChannelInfo            ChannelInfo `json:"channel_info"`
	Cookie                 string      `json:"cookie"`
	DeviceInfo             DeviceInfo  `json:"device_info"`
	IP                     string      `json:"ip"`
	IsHttps                int         `json:"is_https"`
	PasswordEnc            int         `json:"password_enc"`
	Port                   int         `json:"port"`
	Protocol               string      `json:"protocol"`
	RealIPOrID             string      `json:"real_ip_or_id"`
	RealPort               int         `json:"real_port"`
	SupportRecoverPassword int         `json:"support_recover_password"`
	SynActivationPwdEnable bool        `json:"syn_activation_pwd_enable"`
	Token                  string      `json:"token"`
	UseRecoverPassword     int         `json:"use_recover_password"`
}

func (info *ConnectionCallbackInfo) UnmarshalJSON(data []byte) error {
	type Alias ConnectionCallbackInfo
	aux := &struct {
		ChannelInfo string `json:"channel_info"`
		DeviceInfo  string `json:"device_info"`
		*Alias
	}{
		Alias: (*Alias)(info),
	}

	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	if err := json.Unmarshal([]byte(aux.ChannelInfo), &info.ChannelInfo); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(aux.DeviceInfo), &info.DeviceInfo); err != nil {
		return err
	}

	return nil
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
