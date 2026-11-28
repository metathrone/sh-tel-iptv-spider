package model

import "time"

type Channel struct {
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	ChannelID      string    `json:"channel_id" key:"ChannelID"`
	UserChannelID  string    `json:"user_channel_id" key:"UserChannelID"`
	ChannelURL     string    `json:"channel_url" key:"ChannelURL"`
	TimeShift      string    `json:"time_shift" key:"TimeShift"`
	ChannelSDP     string    `json:"channel_sdp" key:"ChannelSDP"`
	TimeShiftURL   string    `json:"time_shift_url" key:"TimeShiftURL"`
	ChannelType    string    `json:"channel_type" key:"ChannelType"`
	ChannelFCCPort string    `json:"channel_fcc_port" key:"ChannelFCCPort"`
	ChannelFCCIP   string    `json:"channel_fcc_ip" key:"ChannelFCCIP"`
}
