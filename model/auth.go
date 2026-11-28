package model

import "time"

type AuthInfo struct {
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	UID          string    `json:"uid"`
	UserToken    string    `json:"user_token"`
	JSESSIONID   string    `json:"jsessionid"`
	BimAuthInfo  string    `json:"bim_auth_info"`
	EPGHostUrl   string    `json:"epg_host_url"`
	EPGLoginHost string    `json:"epg_login_host"`
	R4kLoginHost string    `json:"r4k_login_host"`
}
