package model

type EPGDetails struct {
	CommName          string `json:"comm_name"`
	InterRecordStatus string `json:"interRecordStatus"`
	Name              string `json:"name"`
	ChannelName       string `json:"channelName"`
	StartTime         int64  `json:"startTime"`
	ID                string `json:"ID"`
	EndTime           int64  `json:"endTime"`
	MixNo             string `json:"mixNo"`
	ChannelID         string `json:"channelID"`
	Status            string `json:"status"`
}
