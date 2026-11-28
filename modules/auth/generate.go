package auth

import (
	"encoding/xml"
	"errors"
	"fmt"
	"iptv-spider-sh/global"
	"iptv-spider-sh/model"
	"iptv-spider-sh/modules/m3u"
	"iptv-spider-sh/modules/store"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const xmltvTimeLayout = "20060102150405 -0700"

func GenerateM3u8(udpxy, scheme, xteve, all string) []byte {
	m3uWriter := m3u.NewWriter()
	m3uWriter.WriteHeaderWithInfo(global.CONFIG.Epg.XmlUrl)

	channelInfoList := store.Default().ListChannelInfos()
	newChanInfo := model.RemoveDuplicateChannelInfo(channelInfoList)
	for _, info := range newChanInfo {
		if !info.IsShow {
			continue
		}
		channel, _ := store.Default().GetChannel(info.MixNo)
		if channel.ChannelURL == "" {
			continue
		}
		m3u8Mapping := store.Default().GetMapping(info.CommName)
		if all != "true" && (m3u8Mapping.AutoGroups == "购物" || m3u8Mapping.CustomGroups == "购物") {
			continue
		}
		uri := assemblyUrl(udpxy, scheme, xteve, channel.ChannelURL)
		m3uWriter.Write(uri, info, m3u8Mapping)
	}
	return m3uWriter.Bytes()
}

func GenerateTimeShiftM3u8() []byte {
	m3uWriter := m3u.NewWriter()
	m3uWriter.WriteHeaderWithInfo(global.CONFIG.Epg.XmlUrl)

	channelInfoList := store.Default().ListChannelInfos()
	newChanInfo := model.RemoveDuplicateChannelInfo(channelInfoList)
	for _, info := range newChanInfo {
		if !info.IsShow {
			continue
		}
		channel, _ := store.Default().GetChannel(info.MixNo)
		if channel.TimeShiftURL == "" {
			continue
		}
		m3u8Mapping := store.Default().GetMapping(info.CommName)
		if m3u8Mapping.AutoGroups == "购物" || m3u8Mapping.CustomGroups == "购物" {
			continue
		}
		m3uWriter.Write(channel.TimeShiftURL, info, m3u8Mapping)
	}
	return m3uWriter.Bytes()
}

// GenerateStaticM3u 生成适配 rtp2httpd（支持 FCC 快速换台 + RTSP 回放）的静态 M3U，返回字节流与有效频道数
func GenerateStaticM3u() ([]byte, int) {
	st := global.CONFIG.Static
	m3uWriter := m3u.NewWriter()
	m3uWriter.WriteHeaderWithInfo(global.CONFIG.Epg.XmlUrl)

	channelInfoList := store.Default().ListChannelInfos()
	newChanInfo := model.RemoveDuplicateChannelInfo(channelInfoList)
	written := 0
	for _, info := range newChanInfo {
		if !info.IsShow {
			continue
		}
		channel, _ := store.Default().GetChannel(info.MixNo)
		if channel.ChannelURL == "" {
			continue
		}
		m3u8Mapping := store.Default().GetMapping(info.CommName)
		if !st.IncludeAll && (m3u8Mapping.AutoGroups == "购物" || m3u8Mapping.CustomGroups == "购物") {
			continue
		}

		liveURL := formatRtp2HttpdLiveURL(st.Rtp2HttpdAddr, st.FccAddr, channel)
		catchupURL := ""
		if st.EnableCatchup && channel.TimeShiftURL != "" {
			catchupURL = formatRtp2HttpdCatchupURL(st.Rtp2HttpdAddr, channel.TimeShiftURL)
		}
		m3uWriter.WriteWithCatchup(liveURL, catchupURL, info, m3u8Mapping)
		written++
	}
	return m3uWriter.Bytes(), written
}

func formatRtp2HttpdLiveURL(rtp2httpdAddr, fallbackFcc string, ch model.Channel) string {
	u, err := url.Parse(ch.ChannelURL)
	if err != nil || u.Host == "" {
		return ch.ChannelURL
	}
	if rtp2httpdAddr == "" {
		return ch.ChannelURL
	}
	base := fmt.Sprintf("http://%s/rtp/%s", strings.TrimRight(rtp2httpdAddr, "/"), u.Host)
	fcc := ""
	if ch.ChannelFCCIP != "" && ch.ChannelFCCPort != "" {
		fcc = fmt.Sprintf("%s:%s", ch.ChannelFCCIP, ch.ChannelFCCPort)
	} else if fallbackFcc != "" {
		fcc = fallbackFcc
	}
	if fcc != "" {
		return fmt.Sprintf("%s?fcc=%s", base, fcc)
	}
	return base
}

func formatRtp2HttpdCatchupURL(rtp2httpdAddr, tsURL string) string {
	u, err := url.Parse(tsURL)
	if err != nil || u.Host == "" {
		return ""
	}
	rawPath := u.RequestURI()
	sep := "?"
	if strings.Contains(rawPath, "?") {
		sep = "&"
	}
	playseek := sep + "playseek={utc:YmdHMS}-{utcend:YmdHMS}"
	if rtp2httpdAddr == "" {
		return tsURL + playseek
	}
	return fmt.Sprintf("http://%s/rtsp/%s%s%s", strings.TrimRight(rtp2httpdAddr, "/"), u.Host, rawPath, playseek)
}

func assemblyUrl(udpxy, scheme, xteve, uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Host == "" {
		return uri
	}
	if xteve == "true" {
		return fmt.Sprintf("udp://@%s", u.Host)
	} else if udpxy != "" {
		return fmt.Sprintf("http://%s/udp/%s", udpxy, u.Host)
	} else if scheme != "" {
		return fmt.Sprintf("%s://%s", scheme, u.Host)
	}
	return uri
}

func GenerateXmlTv(daysAgo int) ([]byte, error) {
	if daysAgo < 1 {
		daysAgo = 1
	} else if daysAgo > 7 {
		daysAgo = 7
	}
	now := time.Now().In(global.CSTZone)
	xmlTv := model.XmlTV{
		Generator: fmt.Sprintf("%s %s", global.CONFIG.Epg.Generator, now.Format("2006-01-02 15:04:05")),
		Source:    global.CONFIG.Epg.Source,
	}

	channelInfoList := store.Default().ListChannelInfos()
	newChanInfo := model.RemoveDuplicateChannelInfo(channelInfoList)
	minEndTime := now.AddDate(0, 0, -daysAgo).UnixMilli()
	for _, info := range newChanInfo {
		if !info.IsShow {
			continue
		}
		chId := info.MixNo
		xmlTv.Channel = append(xmlTv.Channel, &model.XmlTvChannel{
			ID:          chId,
			DisplayName: []model.DisplayName{{Lang: "zh", Value: info.CommName}},
		})
		if !info.IsPullEPG {
			continue
		}

		epgData := store.Default().GetEPG(info.CommName, minEndTime)
		for _, epg := range epgData {
			startTime := time.UnixMilli(epg.StartTime).In(global.CSTZone).Format(xmltvTimeLayout)
			endTime := time.UnixMilli(epg.EndTime).In(global.CSTZone).Format(xmltvTimeLayout)
			xmlTv.Program = append(xmlTv.Program, &model.Program{
				Channel: chId,
				Start:   startTime,
				Stop:    endTime,
				Title:   []*model.Title{{Lang: "zh", Value: epg.Name}},
				Desc:    []*model.Desc{{Lang: "zh"}},
			})
		}
	}

	// 使用紧凑 Marshal（3.5 万条节目单可减少 ~35% 体积与内存占用）
	epgBytes, err := xml.Marshal(&xmlTv)
	if err != nil {
		global.LOG.Error("节目表单生成出错", "err", err)
		return nil, errors.New("节目表单生成出错")
	}
	out := make([]byte, 0, len(model.PrefixHeader)+1+len(epgBytes))
	out = append(out, []byte(model.PrefixHeader+"\n")...)
	out = append(out, epgBytes...)
	return out, nil
}

func atomicWriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ExportStaticFiles 将 iptv.m3u、epg.xml、epg-1d.xml 原子写入目录；当有效频道数为 0 时拒绝覆盖已有文件
func ExportStaticFiles() error {
	st := global.CONFIG.Static
	if !st.Enable {
		return nil
	}
	outDir := st.OutputDir
	if outDir == "" {
		outDir = "/tmp/iptv"
	}
	days := st.EpgDays
	if days <= 0 {
		days = 7
	}

	m3uBytes, chCount := GenerateStaticM3u()
	if chCount == 0 {
		global.LOG.Warn("有效频道数为 0，跳过覆盖静态文件以保护现有播放列表", "output_dir", outDir)
		return errors.New("no valid channels to export")
	}

	if err := atomicWriteFile(filepath.Join(outDir, "iptv.m3u"), m3uBytes); err != nil {
		global.LOG.Error("写入 iptv.m3u 失败", "err", err)
		return err
	}

	epgBytes, err := GenerateXmlTv(days)
	if err != nil {
		return err
	}
	if err := atomicWriteFile(filepath.Join(outDir, "epg.xml"), epgBytes); err != nil {
		global.LOG.Error("写入 epg.xml 失败", "err", err)
		return err
	}

	if epg1dBytes, err := GenerateXmlTv(1); err == nil {
		_ = atomicWriteFile(filepath.Join(outDir, "epg-1d.xml"), epg1dBytes)
	}

	global.LOG.Info("静态文件导出完成",
		"dir", outDir,
		"channels", chCount,
		"m3u_bytes", len(m3uBytes),
		"epg_bytes", len(epgBytes))
	return nil
}
