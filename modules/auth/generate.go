package auth

import (
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/golang-module/carbon"
	"iptv-spider-sh/global"
	"iptv-spider-sh/model"
	"iptv-spider-sh/modules/m3u"
	"iptv-spider-sh/modules/store"
	"iptv-spider-sh/utils"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const timeFormat = carbon.ShortDateTimeLayout + " -0700"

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

// GenerateStaticM3u 生成适配 rtp2httpd（支持 FCC 快速换台 + RTSP 回放）的静态 M3U 播放列表
func GenerateStaticM3u() []byte {
	st := global.CONFIG.Static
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
		if !st.IncludeAll && (m3u8Mapping.AutoGroups == "购物" || m3u8Mapping.CustomGroups == "购物") {
			continue
		}

		liveURL := formatRtp2HttpdLiveURL(st.Rtp2HttpdAddr, st.FccAddr, channel)
		catchupURL := ""
		if st.EnableCatchup && channel.TimeShiftURL != "" {
			catchupURL = formatRtp2HttpdCatchupURL(st.Rtp2HttpdAddr, channel.TimeShiftURL)
		}
		m3uWriter.WriteWithCatchup(liveURL, catchupURL, info, m3u8Mapping)
	}
	return m3uWriter.Bytes()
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
	now := carbon.Now()
	xmlTv := model.XmlTV{
		Generator: fmt.Sprintf("%s %s", global.CONFIG.Epg.Generator, now.ToDateTimeString()),
		Source:    global.CONFIG.Epg.Source,
	}

	channelInfoList := store.Default().ListChannelInfos()
	newChanInfo := model.RemoveDuplicateChannelInfo(channelInfoList)
	minEndTime := now.SubDays(daysAgo).TimestampMilli()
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
			xmlTv.Program = append(xmlTv.Program, &model.Program{
				Channel: chId,
				Title:   []*model.Title{{Lang: "zh"}},
				Desc:    []*model.Desc{{Lang: "zh"}},
			})
			continue
		}

		epgData := store.Default().GetEPG(info.CommName, minEndTime)
		for _, epg := range epgData {
			startTime := carbon.CreateFromTimestampMilli(epg.StartTime).Layout(timeFormat)
			endTime := carbon.CreateFromTimestampMilli(epg.EndTime).Layout(timeFormat)
			xmlTv.Program = append(xmlTv.Program, &model.Program{
				Channel: chId,
				Start:   startTime,
				Stop:    endTime,
				Title:   []*model.Title{{Lang: "zh", Value: epg.Name}},
				Desc:    []*model.Desc{{Lang: "zh"}},
			})
		}
	}

	epgBytes, err := xml.MarshalIndent(&xmlTv, "", "  ")
	if err != nil {
		global.LOG.Error("节目表单生成出错: " + err.Error())
		return nil, errors.New("节目表单生成出错")
	}
	epgBytes = append([]byte(model.PrefixHeader+"\n"), epgBytes...)
	return epgBytes, nil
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

// ExportStaticFiles 将 iptv.m3u、epg.xml、epg-1d.xml 原子写入本地静态目录（如 /www/iptv）
func ExportStaticFiles() error {
	st := global.CONFIG.Static
	if !st.Enable {
		return nil
	}
	outDir := st.OutputDir
	if outDir == "" {
		outDir = "/www/iptv"
	}
	days := st.EpgDays
	if days <= 0 {
		days = 7
	}

	m3uBytes := GenerateStaticM3u()
	if err := atomicWriteFile(filepath.Join(outDir, "iptv.m3u"), m3uBytes); err != nil {
		global.LOG.Error("写入 iptv.m3u 失败: " + err.Error())
		return err
	}

	epgBytes, err := GenerateXmlTv(days)
	if err != nil {
		return err
	}
	if err := atomicWriteFile(filepath.Join(outDir, "epg.xml"), epgBytes); err != nil {
		global.LOG.Error("写入 epg.xml 失败: " + err.Error())
		return err
	}

	epg1dBytes, err := GenerateXmlTv(1)
	if err == nil {
		_ = atomicWriteFile(filepath.Join(outDir, "epg-1d.xml"), epg1dBytes)
	}

	global.LOG.Info(fmt.Sprintf("静态文件导出完成 -> %s (iptv.m3u: %dB, epg.xml: %dB)", outDir, len(m3uBytes), len(epgBytes)))
	return nil
}

func GenerateAndUploadM3u() {
	m3uBytes := GenerateStaticM3u()
	utils.UploadToOSS("/sh/tel-xteve.m3u", m3uBytes)
}

func GenerateAndUploadXmlTv() {
	xmlTvBytes, _ := GenerateXmlTv(1)
	utils.UploadToOSS("/sh/tel-epg.xml", xmlTvBytes)
}

func GenerateAndUploadXmlTvDays7() {
	xmlTvBytes, _ := GenerateXmlTv(7)
	utils.UploadToOSS("/sh/tel-epg-7.xml", xmlTvBytes)
}
