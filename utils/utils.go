package utils

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"math/rand"
	"net"
	"strconv"
	"strings"
)

// GenerateIP convert ip format (e.g. 30.1.2.3 -> 030,001,002,003)
func GenerateIP(ip string, sep string) string {
	if ip == "" {
		return ""
	}
	ipArr := strings.Split(ip, ".")
	for i, s := range ipArr {
		switch len(s) {
		case 1:
			ipArr[i] = "00" + s
		case 2:
			ipArr[i] = "0" + s
		}
	}
	return strings.Join(ipArr, sep)
}

// GetInterfaceIPv4 动态获取指定网卡（如 eth0.85）的 IPv4 地址，应对 VLAN 85 DHCP 续租变 IP
func GetInterfaceIPv4(ifaceName string) (string, error) {
	iface, err := net.InterfaceByName(ifaceName)
	if err != nil {
		return "", err
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return "", err
	}
	for _, addr := range addrs {
		var ip net.IP
		switch v := addr.(type) {
		case *net.IPNet:
			ip = v.IP
		case *net.IPAddr:
			ip = v.IP
		}
		if ip == nil || ip.IsLoopback() {
			continue
		}
		if v4 := ip.To4(); v4 != nil {
			return v4.String(), nil
		}
	}
	return "", fmt.Errorf("interface %s has no IPv4 address", ifaceName)
}

func GenerateRandomInt(length int) string {
	var b strings.Builder
	b.Grow(length)
	for i := 0; i < length; i++ {
		b.WriteString(strconv.Itoa(rand.Intn(10)))
	}
	return b.String()
}

// InsertStrInUserToken 插入特定字符串
func InsertStrInUserToken(token string) string {
	const index = 7
	const iStr = "37AE"
	if len(token) <= index {
		return ""
	}
	return token[:index] + iStr + token[index:]
}

func RemoveStrInUserToken(token string) string {
	const index = 7
	if len(token) <= index+4 {
		return ""
	}
	return token[:index] + token[index+4:]
}

func CalcMD5KeyForRequest(params ...string) string {
	var b strings.Builder
	for _, param := range params {
		if param != "" {
			b.WriteString(param)
		}
	}
	md5sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(md5sum[:])
}
