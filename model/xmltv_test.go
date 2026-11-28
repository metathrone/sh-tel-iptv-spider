package model

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestXmlTVMarshalAndDedup(t *testing.T) {
	tv := XmlTV{
		Generator: "test",
		Source:    "sh-iptv",
		Channel: []*XmlTvChannel{
			{ID: "1", DisplayName: []DisplayName{{Lang: "zh", Value: "东方卫视"}}},
		},
	}
	out, err := xml.Marshal(&tv)
	if err != nil || !strings.Contains(string(out), "东方卫视") {
		t.Fatalf("marshal failed: %v", err)
	}

	dedup := RemoveDuplicateChannelInfo([]ChannelInfo{
		{MixNo: "2", Name: "东方卫视", CommName: "东方卫视", IsHD: false},
		{MixNo: "201", Name: "东方卫视HD", CommName: "东方卫视", IsHD: true},
	})
	if len(dedup) != 1 || !dedup[0].IsHD {
		t.Fatalf("expected HD channel preferred, got %+v", dedup)
	}
}
