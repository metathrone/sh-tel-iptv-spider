package model

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

type ChannelInfo struct {
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	TsTime        int       `json:"tsTime"`
	Code          string    `json:"code"`
	AuthCode      string    `json:"authCode"`
	Name          string    `json:"name"`
	ChID          string    `json:"ID"`
	MixNo         string    `json:"mixNo"`
	MediaID       string    `json:"mediaID"`
	IsTs          string    `json:"isTs"`
	IsCharge      string    `json:"isCharge"`
	IsHD          bool      `json:"is_hd"`
	Is4K          bool      `json:"is_4k"`
	IsPullEPG     bool      `json:"is_pull_epg"`
	IsShow        bool      `json:"is_show"`
	CommName      string    `json:"comm_name"`
	LastFetchTime time.Time `json:"last_fetch_time"`
}

func (h *ChannelInfo) ProcessData() {
	name := strings.ToUpper(h.Name)
	h.CommName = name
	if strings.HasSuffix(name, "HD") {
		h.IsHD = true
		c := strings.ReplaceAll(name, "HD", "")
		h.CommName = strings.TrimSpace(c)
	} else if strings.HasSuffix(name, "4K") {
		h.IsHD = true
		h.Is4K = true
		if !strings.HasSuffix(name, "-4K") {
			c := strings.ReplaceAll(name, "4K", "")
			h.CommName = strings.TrimSpace(c)
		}
	} else if strings.Contains(name, "高清") {
		h.IsHD = true
		h.CommName = strings.ReplaceAll(name, "(高清)", "")
	}
}

func (h *ChannelInfo) AutoGroup() string {
	var groups []string
	if strings.Contains(h.CommName, "CCTV") {
		groups = append(groups, "央视")
	} else if strings.Contains(h.Name, "卫视") {
		groups = append(groups, "卫视")
	} else if strings.Contains(h.Name, "购物") {
		groups = append(groups, "购物")
	} else if strings.Contains(h.Name, "年级") {
		groups = append(groups, "空中课堂")
	} else if strings.Contains(h.Name, "百事通") {
		groups = append(groups, "百事通")
	}
	return strings.Join(groups, ",")
}

// RemoveDuplicateChannelInfo ChannelInfo 数组去重
func RemoveDuplicateChannelInfo(in []ChannelInfo) []ChannelInfo {
	newMap := make(map[string]ChannelInfo, len(in))
	for _, child := range in {
		if ch, ok := newMap[child.CommName]; ok {
			newMap[child.CommName] = check(ch, child)
			continue
		}
		newMap[child.CommName] = child
	}
	var newArr []ChannelInfo
	for _, v := range newMap {
		newArr = append(newArr, v)
	}
	sort.Slice(newArr, func(i, j int) bool {
		numi, err := strconv.Atoi(newArr[i].MixNo)
		if err != nil {
			return false
		}
		numj, err := strconv.Atoi(newArr[j].MixNo)
		if err != nil {
			return true
		}
		return numi < numj
	})
	return newArr
}

func check(c1, c2 ChannelInfo) ChannelInfo {
	if c1.Is4K {
		return c1
	} else if c2.Is4K {
		return c2
	} else if c1.IsHD {
		return c1
	}
	return c2
}
