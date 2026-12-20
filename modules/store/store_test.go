package store

import (
	"iptv-spider-sh/model"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreSplitPersistenceAndBatchEPG(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	epgPath := deriveEPGFile(statePath)

	st := New(statePath)
	st.UpsertChannelInfos([]model.ChannelInfo{
		{MixNo: "1", Name: "CCTV-1HD"},
		{MixNo: "2", Name: "东方卫视4K"},
	})
	st.UpsertChannels([]model.Channel{
		{UserChannelID: "1", ChannelURL: "igmp://233.18.204.1:5140"},
	})
	if !st.HasFreshChannels(time.Hour) {
		t.Fatalf("expected fresh channels")
	}

	// ReplaceEPGBatch must not flush epg.json before SaveAll
	now := time.Now()
	st.ReplaceEPGBatch("CCTV-1", []model.EPGDetails{
		{CommName: "CCTV-1", Name: "新闻联播", StartTime: now.UnixMilli(), EndTime: now.Add(30 * time.Minute).UnixMilli()},
	}, now)
	if _, err := os.Stat(epgPath); !os.IsNotExist(err) {
		t.Fatalf("expected %s not written before SaveAll, got err=%v", epgPath, err)
	}

	if err := st.SaveAll(); err != nil {
		t.Fatalf("SaveAll failed: %v", err)
	}
	if _, err := os.Stat(epgPath); err != nil {
		t.Fatalf("expected %s written after SaveAll: %v", epgPath, err)
	}

	// Reload in a fresh Store instance and verify split files hydrate cleanly
	reloaded := New(statePath)
	epg := reloaded.GetEPG("CCTV-1", now.Add(-time.Hour).UnixMilli())
	if len(epg) != 1 || epg[0].Name != "新闻联播" {
		t.Fatalf("unexpected reloaded EPG: %+v", epg)
	}
	if !reloaded.HasFreshChannels(time.Hour) {
		t.Fatalf("expected reloaded store to report fresh channels")
	}
}
