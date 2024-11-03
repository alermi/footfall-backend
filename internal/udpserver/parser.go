package udpserver

import (
	"encoding/json"
)

// Define the structure of the JSON data
type DevNetInfo struct {
	DeviceName  string `json:"device_name"`
	MAC         string `json:"mac"`
	IP          string `json:"ip"`
	Phy         string `json:"phy"`
	ChannelName string `json:"ChannelName"`
}

type IntAlarm struct {
	AlarmVal   bool   `json:"alarm_val"`
	IntSubtype string `json:"int_subtype"`
}

type IntAlarmEx struct {
	AlarmVal   bool   `json:"alarm_val"`
	IntSubtype string `json:"int_subtype"`
}

type ChannelAlarm struct {
	IntAlarm   IntAlarm          `json:"int_alarm"`
	IntAlarmEx []IntAlarmEx      `json:"int_alarm_ex"`
	Channel    string            `json:"channel"`
	RecordFlag map[string]string `json:"record_flag"`
}

type AlarmList struct {
	Time         string         `json:"time"`
	ChannelAlarm []ChannelAlarm `json:"channel_alarm"`
}

type Data struct {
	DevNetInfo  []DevNetInfo `json:"dev_net_info"`
	AlarmList   []AlarmList  `json:"alarm_list"`
	SubscribeID int          `json:"subscribe_id"`
	DataPos     int          `json:"data_pos"`
}

type ParsedData struct {
	Data Data `json:"data"`
}

// ParseBuffer parses the JSON data from the buffer
func ParseBuffer(buf []byte) (*ParsedData, error) {
	var data ParsedData
	err := json.Unmarshal(buf, &data)
	if err != nil {
		return nil, err
	}
	return &data, nil
}
