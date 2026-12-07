package cameraclient

import (
	"encoding/json"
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
		PTZAbility                        map[string]interface{} `json:"ptz_ability"`
		SupportSubscribeAPI               []string               `json:"support_subscribe_api"`
		SupportAIPIDLCD                   bool                   `json:"support_ai_pidlcd"`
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
		DevicePreviewAIItem               []string               `json:"device_preview_AI_item"`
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
		SupportHTTPUpgrade       bool   `json:"support_http_upgrade"`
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
		MACAddr                           string `json:"mac_addr"`
		P2PID                             string `json:"p2p_id"`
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
		SupportAINotificationSubscribe    bool   `json:"support_ai_notification_subscribe"`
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
		LocalIP                           string `json:"local_ip"`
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
	IsHTTPS                int         `json:"is_https"`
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

type CCStatsResponse struct {
	Status string `json:"status"`
	Data   struct {
		ChannelInfo map[string]struct {
			Report []int32 `json:"report"`
		} `json:"channel_info"`
	} `json:"data"`
}

type DateTimeResponse struct {
	Result string `json:"result"`
	Data   struct {
		Date       string `json:"date"`
		Time       string `json:"time"`
		DateFormat string `json:"date_format"`
		TimeFormat int    `json:"time_format"`
		TimeZone   string `json:"time_zone"`
	} `json:"data"`
}

type NTPResponse struct {
	Result string `json:"result"`
	Data   struct {
		NTPEnable    bool   `json:"ntp_enable"`
		Server       string `json:"server"`
		CustomServer string `json:"custom_server"`
	} `json:"data"`
}

type DSTResponse struct {
	Result string `json:"result"`
	Data   struct {
		DSTEnable        bool   `json:"dst_enable"`
		TimeOffset       int    `json:"time_offset"`
		DSTMode          string `json:"dst_mode"`
		StartMonth       string `json:"start_month"`
		EndMonth         string `json:"end_month"`
		StartWeek        string `json:"start_week"`
		EndWeek          string `json:"end_week"`
		StartWeekday     string `json:"start_weekday"`
		EndWeekday       string `json:"end_weekday"`
		StartDate        string `json:"start_date"`
		EndDate          string `json:"end_date"`
		StartHour        string `json:"start_hour"`
		EndHour          string `json:"end_hour"`
		SupportCrossYear bool   `json:"support_crossyear"`
	} `json:"data"`
}

type CameraTimeInformation struct {
	DateTime DateTimeInfo `json:"date_time"`
	NTP      *NTPInfo     `json:"ntp,omitempty"`
	DST      *DSTInfo     `json:"dst,omitempty"`
}

type DateTimeInfo struct {
	Date       string    `json:"date"`
	Time       string    `json:"time"`
	DateFormat string    `json:"date_format"`
	TimeFormat int       `json:"time_format"`
	TimeZone   string    `json:"time_zone"`
	ParsedTime time.Time `json:"parsed_time"`
}

type NTPInfo struct {
	NTPEnable    bool   `json:"ntp_enable"`
	Server       string `json:"server"`
	CustomServer string `json:"custom_server"`
}

type DSTInfo struct {
	DSTEnable        bool   `json:"dst_enable"`
	TimeOffset       int    `json:"time_offset"`
	DSTMode          string `json:"dst_mode"`
	StartMonth       string `json:"start_month"`
	EndMonth         string `json:"end_month"`
	StartWeek        string `json:"start_week"`
	EndWeek          string `json:"end_week"`
	StartWeekday     string `json:"start_weekday"`
	EndWeekday       string `json:"end_weekday"`
	StartDate        string `json:"start_date"`
	EndDate          string `json:"end_date"`
	StartHour        string `json:"start_hour"`
	EndHour          string `json:"end_hour"`
	SupportCrossYear bool   `json:"support_crossyear"`
}
