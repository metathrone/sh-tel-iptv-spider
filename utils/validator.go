package utils

import (
	"regexp"
	"strings"
)

const (
	macV1Regex  = "^[a-fA-F0-9]{2}(:[a-fA-F0-9]{2}){5}$"
	ipv4Regex   = `^(\b25[0-5]|\b2[0-4][0-9]|\b[01]?[0-9][0-9]?)(\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)){3}$`
	userIdRegex = `^[0-9A-Za-z._-]{4,32}@[0-9A-Za-z._-]{2,16}$`
	snRegex     = `^[0-9A-Za-z]{12,36}$`
)

func CheckMacAddressV1(mac string) bool {
	m, err := regexp.MatchString(macV1Regex, mac)
	return err == nil && m
}

func CheckIPv4Address(ip string) bool {
	m, err := regexp.MatchString(ipv4Regex, ip)
	return err == nil && m
}

func CheckUserID(id string) bool {
	if strings.Contains(strings.ToLower(id), "xxxx") {
		return false
	}
	m, err := regexp.MatchString(userIdRegex, id)
	return err == nil && m
}

func CheckSNCode(sn string) bool {
	if strings.Contains(strings.ToLower(sn), "xxxx") {
		return false
	}
	m, err := regexp.MatchString(snRegex, sn)
	return err == nil && m
}
