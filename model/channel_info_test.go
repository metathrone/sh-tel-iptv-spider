package model

import (
	"sort"
	"testing"
)

func TestCanonicalName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"CCTV1", "CCTV-1"},
		{"CCTV-1HD", "CCTV-1"},
		{"CCTV1(高清)", "CCTV-1"},
		{"cctv 1（高清）", "CCTV-1"},
		{"CCTV-5+HD", "CCTV-5+"},
		{"CCTV5PLUS", "CCTV-5+"},
		{"CCTV-4K", "CCTV-4K"},
		{"CCTV4K超高清", "CCTV-4K"},
		{"CCTV-8K", "CCTV-8K"},
		{"湖南卫视HD", "湖南卫视"},
		{"湖南卫视4K超高清", "湖南卫视"},
		{"东方卫视（高清）", "东方卫视"},
		{"五星体育HD", "五星体育"},
	}
	for _, tc := range cases {
		if got := CanonicalName(tc.in); got != tc.want {
			t.Errorf("CanonicalName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRemoveDuplicateChannelInfoDeterministic(t *testing.T) {
	in := []ChannelInfo{
		{MixNo: "101", Name: "湖南卫视"},
		{MixNo: "201", Name: "湖南卫视HD"},
		{MixNo: "301", Name: "湖南卫视4K超高清"},
		{MixNo: "10", Name: "CCTV1"},
		{MixNo: "20", Name: "CCTV-1HD"},
		{MixNo: "15", Name: "CCTV-1(高清)"},
	}
	for i := range in {
		in[i].ProcessData()
	}

	// Run repeatedly to guarantee independence from Go map iteration order
	for run := 0; run < 20; run++ {
		out := RemoveDuplicateChannelInfo(in)
		if len(out) != 2 {
			t.Fatalf("expected 2 deduplicated channels, got %d", len(out))
		}
		if out[0].CommName != "CCTV-1" || out[0].MixNo != "15" {
			t.Fatalf("run %d: expected CCTV-1 winner MixNo=15 (HD tie-break lower MixNo), got %+v", run, out[0])
		}
		if out[1].CommName != "湖南卫视" || out[1].MixNo != "301" || !out[1].Is4K {
			t.Fatalf("run %d: expected 湖南卫视 4K winner MixNo=301, got %+v", run, out[1])
		}
	}
}

func TestAutoGroupAndNaturalSort(t *testing.T) {
	items := []ChannelInfo{
		{MixNo: "50", Name: "东方购物"},
		{MixNo: "40", Name: "新闻综合HD"},
		{MixNo: "30", Name: "东方卫视4K"},
		{MixNo: "12", Name: "CCTV-10HD"},
		{MixNo: "11", Name: "CCTV-5+HD"},
		{MixNo: "10", Name: "CCTV-5HD"},
		{MixNo: "9", Name: "CCTV-2HD"},
		{MixNo: "8", Name: "CCTV-1HD"},
		{MixNo: "13", Name: "CCTV-4K"},
		{MixNo: "25", Name: "浙江卫视HD"},
		{MixNo: "60", Name: "哈哈炫动HD"},
	}
	for i := range items {
		items[i].ProcessData()
	}

	sort.Slice(items, func(i, j int) bool {
		return CompareChannels(items[i].AutoGroup(), items[i], items[j].AutoGroup(), items[j], nil)
	})

	wantOrder := []string{
		"CCTV-4K",
		"东方卫视4K",
		"CCTV-1HD",
		"CCTV-2HD",
		"CCTV-5HD",
		"CCTV-5+HD",
		"CCTV-10HD",
		"浙江卫视HD",
		"哈哈炫动HD",
		"新闻综合HD",
		"东方购物",
	}
	if len(items) != len(wantOrder) {
		t.Fatalf("unexpected len %d", len(items))
	}
	for i, want := range wantOrder {
		if items[i].Name != want {
			t.Errorf("pos %d: got %q (group=%q), want %q", i, items[i].Name, items[i].AutoGroup(), want)
		}
	}
}
