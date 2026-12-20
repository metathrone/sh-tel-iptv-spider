package auth

import (
	"compress/gzip"
	"io"
	"iptv-spider-sh/config"
	"iptv-spider-sh/global"
	"iptv-spider-sh/model"
	"iptv-spider-sh/modules/store"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExportStaticFilesFeatures(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "iptv")
	stateFile := filepath.Join(dir, "state.json")

	global.LOG = slog.New(slog.NewTextHandler(io.Discard, nil))
	exportGz := true
	global.CONFIG = &config.Server{
		Epg: config.Epg{
			Generator: "test-gen",
			Source:    "test-src",
			XmlUrl:    "http://192.168.1.1/iptv/epg.xml.gz",
		},
		Static: config.Static{
			Enable:          true,
			OutputDir:       outDir,
			StateFile:       stateFile,
			Rtp2HttpdAddr:   "192.168.1.1:5140",
			FccAddr:         "124.75.25.213:7777",
			EnableCatchup:   true,
			EpgDays:         7,
			IncludeAll:      false,
			SkipCharge:      true,
			LogoURLTemplate: "https://iptv.home.rushia.eu.org/logos/{name}.png",
			ExportGzip:      &exportGz,
			ExportTxt:       true,
			Overrides: []config.ChannelOverride{
				{Match: "CCTV-1", Name: "CCTV-1 综合", Group: "央视"},
				{Match: "东方卫视", Hide: false, Logo: "https://custom.example/dfws.png"},
				{Match: "99", Hide: true},
			},
		},
	}

	st := store.Init(stateFile)
	st.UpsertChannelInfos([]model.ChannelInfo{
		{MixNo: "1", Name: "CCTV1HD", IsTs: "1", TsTime: 604800, IsCharge: "0"},
		{MixNo: "2", Name: "东方卫视4K", IsTs: "0", IsCharge: "0"},
		{MixNo: "3", Name: "收费测试HD", IsTs: "1", IsCharge: "1"},
		{MixNo: "4", Name: "东方购物", IsTs: "0", IsCharge: "0"},
		{MixNo: "99", Name: "隐藏频道HD", IsTs: "0", IsCharge: "0"},
	})
	st.UpsertChannels([]model.Channel{
		{UserChannelID: "1", ChannelURL: "igmp://233.18.204.1:5140", ChannelFCCIP: "10.1.1.1", ChannelFCCPort: "8027", TimeShiftURL: "rtsp://10.2.2.2/ch1.smil"},
		{UserChannelID: "2", ChannelURL: "igmp://233.18.204.2:5140", TimeShiftURL: "rtsp://10.2.2.2/ch2.smil"},
		{UserChannelID: "3", ChannelURL: "igmp://233.18.204.3:5140"},
		{UserChannelID: "4", ChannelURL: "igmp://233.18.204.4:5140"},
		{UserChannelID: "99", ChannelURL: "igmp://233.18.204.99:5140"},
	})
	now := time.Now().In(global.CSTZone)
	st.ReplaceEPGBatch("CCTV-1", []model.EPGDetails{
		{CommName: "CCTV-1", Name: "晚间新闻", StartTime: now.UnixMilli(), EndTime: now.Add(30 * time.Minute).UnixMilli()},
	}, now)
	_ = st.SaveAll()

	if err := ExportStaticFiles(); err != nil {
		t.Fatalf("ExportStaticFiles failed: %v", err)
	}

	// Verify M3U
	m3uRaw, err := os.ReadFile(filepath.Join(outDir, "iptv.m3u"))
	if err != nil {
		t.Fatalf("read iptv.m3u: %v", err)
	}
	m3uText := string(m3uRaw)
	for _, mustContain := range []string{
		`#EXTM3U x-tvg-url="http://192.168.1.1/iptv/epg.xml.gz" url-tvg="http://192.168.1.1/iptv/epg.xml.gz" catchup="default"`,
		`tvg-chno="1"`,
		`catchup="default" catchup-days="7" catchup-source="http://192.168.1.1:5140/rtsp/10.2.2.2/ch1.smil?playseek={utc:YmdHMS}-{utcend:YmdHMS}"`,
		`tvg-logo="https://iptv.home.rushia.eu.org/logos/CCTV-1.png"`,
		`,CCTV-1 综合`,
		`http://192.168.1.1:5140/rtp/233.18.204.1:5140?fcc=10.1.1.1:8027`,
		`tvg-logo="https://custom.example/dfws.png"`,
		`http://192.168.1.1:5140/rtp/233.18.204.2:5140?fcc=124.75.25.213:7777`,
	} {
		if !strings.Contains(m3uText, mustContain) {
			t.Errorf("iptv.m3u missing expected substring:\n  want: %s\n  full:\n%s", mustContain, m3uText)
		}
	}
	for _, mustNotContain := range []string{"收费测试", "东方购物", "隐藏频道", "ch2.smil"} {
		if strings.Contains(m3uText, mustNotContain) {
			t.Errorf("iptv.m3u unexpectedly contains %q", mustNotContain)
		}
	}

	// Verify TXT
	txtRaw, err := os.ReadFile(filepath.Join(outDir, "iptv.txt"))
	if err != nil {
		t.Fatalf("read iptv.txt: %v", err)
	}
	txt := string(txtRaw)
	if !strings.Contains(txt, "4K,#genre#") || !strings.Contains(txt, "央视,#genre#") || !strings.Contains(txt, "CCTV-1 综合,") {
		t.Errorf("unexpected iptv.txt:\n%s", txt)
	}

	// Verify epg.xml.gz is valid gzip containing expected programme
	gzFile, err := os.Open(filepath.Join(outDir, "epg.xml.gz"))
	if err != nil {
		t.Fatalf("open epg.xml.gz: %v", err)
	}
	defer gzFile.Close()
	zr, err := gzip.NewReader(gzFile)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	defer zr.Close()
	xmlDecompressed, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("read gzip: %v", err)
	}
	if !strings.Contains(string(xmlDecompressed), "晚间新闻") {
		t.Errorf("epg.xml.gz missing programme 晚间新闻")
	}
	if _, err := os.Stat(filepath.Join(outDir, "epg-1d.xml.gz")); err != nil {
		t.Errorf("missing epg-1d.xml.gz: %v", err)
	}
}
