package utils

import "testing"

func TestCheckMacAddressV1(t *testing.T) {
	data := map[string]bool{
		"01:02:03:04:ab:cd":    true,
		"definitely:not:a:mac": false,
		"01-02-03-04-ab-cd":    false,
		"xx:xx:xx:xx:xx:xx":    false,
	}
	for s, b := range data {
		if r := CheckMacAddressV1(s); r != b {
			t.Fatalf("mac %s: want %t, got %t", s, b, r)
		}
	}
}

func TestCheckIPv4Address(t *testing.T) {
	data := map[string]bool{
		"127.0.0.1":         true,
		"30.120.15.8":       true,
		"255.255.255.255.1": false,
		"256.256.256.256":   false,
		"30.x.x.x":          false,
	}
	for s, b := range data {
		if r := CheckIPv4Address(s); r != b {
			t.Fatalf("ip %s: want %t, got %t", s, b, r)
		}
	}
}

func TestCheckUserID(t *testing.T) {
	data := map[string]bool{
		"xxxxxxxxx@etv1":  false,
		"80560422@etv1":   true,
		"1234567890@etv1": true,
		"invalid-no-at":   false,
	}
	for s, b := range data {
		if r := CheckUserID(s); r != b {
			t.Fatalf("uid %s: want %t, got %t", s, b, r)
		}
	}
}

func TestCheckSNCode(t *testing.T) {
	data := map[string]bool{
		"000100161231015063002D47": true,
		"000200325207021201504CB6": true,
		"000xxxxxxxxxxxxxxx":       false,
		"short123":                 false,
	}
	for s, b := range data {
		if r := CheckSNCode(s); r != b {
			t.Fatalf("sn %s: want %t, got %t", s, b, r)
		}
	}
}
