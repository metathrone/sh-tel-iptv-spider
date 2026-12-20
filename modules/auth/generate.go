package auth

import (
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"errors"
	"fmt"
	"iptv-spider-sh/config"
	"iptv-spider-sh/global"
	"iptv-spider-sh/model"
	"iptv-spider-sh/modules/m3u"
	"iptv-spider-sh/modules/store"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const xmltvTimeLayout = "20060102150405 -0700"

type exportEntry struct {
	info    model.ChannelInfo
	channel model.Channel
	mapping model.M3u8Mapping
	group   string
}

func resolveExportEntries(includeAll, skipCharge bool) []exportEntry {
	st := global.CONFIG.Static
	channelInfoList := store.Default().ListChannelInfos()
	deduped := model.RemoveDuplicateChannelInfo(channelInfoList)

	entries := make([]exportEntry, 0, len(deduped))
	for _, info := range deduped {
		if !info.IsShow {
			continue
		}
		if skipCharge && info.IsPaidChannel() {
			continue
		}
		channel, _ := store.Default().GetChannel(info.MixNo)
		if channel.ChannelURL == "" {
			continue
		}
		mapping := store.Default().GetMapping(info.CommName)
		if mapping.AutoGroups == "" {
			mapping.AutoGroups = info.AutoGroup()
		}

		// Apply persistent user overrides from config.yaml (operator sync will never overwrite these)
		hidden := false
		if ov, ok := matchChannelOverride(st.Overrides, info); ok {
			if ov.Hide {
				hidden = true
			}
			if strings.TrimSpace(ov.Name) != "" {
				info.Name = strings.TrimSpace(ov.Name)
			}
			if strings.TrimSpace(ov.Group) != "" {
				mapping.CustomGroups = strings.TrimSpace(ov.Group)
			}
			if strings.TrimSpace(ov.Logo) != "" {
				mapping.Logo = strings.TrimSpace(ov.Logo)
			}
		}
		if hidden {
			continue
		}

		group := mapping.CustomGroups
		if group == "" {
			group = mapping.AutoGroups
		}
		if !includeAll && group == "购物" {
			continue
		}

		if mapping.Logo == "" && strings.TrimSpace(st.LogoURLTemplate) != "" {
			mapping.Logo = renderLogoTemplate(st.LogoURLTemplate, info)
		}

		entries = append(entries, exportEntry{
			info:    info,
			channel: channel,
			mapping: mapping,
			group:   group,
		})
	}

	sort.SliceStable(entries, func(i, j int) bool {
		return model.CompareChannels(entries[i].group, entries[i].info, entries[j].group, entries[j].info, st.GroupOrder)
	})
	return entries
}

func matchChannelOverride(overrides []config.ChannelOverride, info model.ChannelInfo) (config.ChannelOverride, bool) {
	for _, ov := range overrides {
		m := strings.TrimSpace(ov.Match)
		if m == "" {
			continue
		}
		if strings.EqualFold(m, info.MixNo) ||
			strings.EqualFold(m, info.CommName) ||
			strings.EqualFold(m, info.Name) {
			return ov, true
		}
	}
	return config.ChannelOverride{}, false
}

func renderLogoTemplate(tpl string, info model.ChannelInfo) string {
	comm := strings.TrimSpace(info.CommName)
	raw := strings.TrimSpace(info.Name)
	if comm == "" {
		comm = raw
	}
	r := strings.NewReplacer(
		"{name}", url.PathEscape(comm),
		"{raw_name}", url.PathEscape(raw),
		"{mix_no}", url.PathEscape(strings.TrimSpace(info.MixNo)),
	)
	return r.Replace(strings.TrimSpace(tpl))
}

func resolveCatchupDays(info model.ChannelInfo, maxDays int) int {
	if maxDays <= 0 {
		maxDays = 7
	}
	if info.TsTime <= 0 {
		return maxDays
	}
	var days int
	switch {
	case info.TsTime >= 86400: // seconds (e.g. 604800 = 7 days)
		days = info.TsTime / 86400
	case info.TsTime >= 24: // hours (e.g. 168 = 7 days)
		days = info.TsTime / 24
	default: // already in days
		days = info.TsTime
	}
	if days < 1 {
		days = 1
	}
	if days > maxDays {
		days = maxDays
	}
	return days
}

func GenerateM3u8(udpxy, scheme, xteve, all string) []byte {
	m3uWriter := m3u.NewWriter()
	m3uWriter.WriteHeaderWithInfo(global.CONFIG.Epg.XmlUrl)

	entries := resolveExportEntries(all == "true", global.CONFIG.Static.SkipCharge)
	for _, e := range entries {
		uri := assemblyUrl(udpxy, scheme, xteve, e.channel.ChannelURL)
		m3uWriter.Write(uri, e.info, e.mapping)
	}
	return m3uWriter.Bytes()
}

func GenerateTimeShiftM3u8() []byte {
	m3uWriter := m3u.NewWriter()
	m3uWriter.WriteHeaderWithInfo(global.CONFIG.Epg.XmlUrl)

	entries := resolveExportEntries(false, global.CONFIG.Static.SkipCharge)
	for _, e := range entries {
		if e.channel.TimeShiftURL == "" || !e.info.SupportsTimeShift() {
			continue
		}
		m3uWriter.Write(e.channel.TimeShiftURL, e.info, e.mapping)
	}
	return m3uWriter.Bytes()
}

// GenerateStaticM3u 生成适配 rtp2httpd（支持 FCC 快速换台 + RTSP 回放）的静态 M3U，返回字节流与有效频道数
func GenerateStaticM3u() ([]byte, int) {
	st := global.CONFIG.Static
	m3uWriter := m3u.NewWriter()
	m3uWriter.WriteHeaderWithInfo(global.CONFIG.Epg.XmlUrl)

	entries := resolveExportEntries(st.IncludeAll, st.SkipCharge)
	for _, e := range entries {
		liveURL := formatRtp2HttpdLiveURL(st.Rtp2HttpdAddr, st.FccAddr, e.channel)
		catchupURL := ""
		catchupDays := 0
		if st.EnableCatchup && e.info.SupportsTimeShift() && e.channel.TimeShiftURL != "" {
			catchupURL = formatRtp2HttpdCatchupURL(st.Rtp2HttpdAddr, e.channel.TimeShiftURL)
			if catchupURL != "" {
				catchupDays = resolveCatchupDays(e.info, st.EpgDays)
			}
		}
		m3uWriter.WriteWithCatchupDays(liveURL, catchupURL, catchupDays, e.info, e.mapping)
	}
	return m3uWriter.Bytes(), len(entries)
}

// GenerateStaticTxt 生成兼容 TVBox / 电视壳子的 TXT 直播源（分组,#genre# 格式）
func GenerateStaticTxt() ([]byte, int) {
	st := global.CONFIG.Static
	entries := resolveExportEntries(st.IncludeAll, st.SkipCharge)

	var buf bytes.Buffer
	lastGroup := ""
	for _, e := range entries {
		grp := e.group
		if grp == "" {
			grp = "其它"
		}
		if grp != lastGroup {
			if buf.Len() > 0 {
				buf.WriteString("\n")
			}
			buf.WriteString(fmt.Sprintf("%s,#genre#\n", strings.ReplaceAll(grp, ",", " ")))
			lastGroup = grp
		}
		liveURL := formatRtp2HttpdLiveURL(st.Rtp2HttpdAddr, st.FccAddr, e.channel)
		title := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(e.info.Name, ",", " "), "\r", " "), "\n", " "))
		buf.WriteString(fmt.Sprintf("%s,%s\n", title, liveURL))
	}
	return buf.Bytes(), len(entries)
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

func gzipBytes(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(data); err != nil {
		_ = zw.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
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

// ExportStaticFiles 将 iptv.m3u、iptv.txt、epg.xml(.gz)、epg-1d.xml(.gz) 原子写入目录；
// 当有效频道数为 0 时拒绝覆盖已有文件以防空数据破坏现有播放列表。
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

	if st.ExportTxt {
		txtBytes, _ := GenerateStaticTxt()
		if err := atomicWriteFile(filepath.Join(outDir, "iptv.txt"), txtBytes); err != nil {
			global.LOG.Warn("写入 iptv.txt 失败", "err", err)
		}
	}

	epgBytes, err := GenerateXmlTv(days)
	if err != nil {
		return err
	}
	if err := atomicWriteFile(filepath.Join(outDir, "epg.xml"), epgBytes); err != nil {
		global.LOG.Error("写入 epg.xml 失败", "err", err)
		return err
	}

	var epgGzLen int
	if st.ShouldExportGzip() {
		if gz, gzErr := gzipBytes(epgBytes); gzErr == nil {
			epgGzLen = len(gz)
			_ = atomicWriteFile(filepath.Join(outDir, "epg.xml.gz"), gz)
		}
	}

	if epg1dBytes, err := GenerateXmlTv(1); err == nil {
		_ = atomicWriteFile(filepath.Join(outDir, "epg-1d.xml"), epg1dBytes)
		if st.ShouldExportGzip() {
			if gz1d, gzErr := gzipBytes(epg1dBytes); gzErr == nil {
				_ = atomicWriteFile(filepath.Join(outDir, "epg-1d.xml.gz"), gz1d)
			}
		}
	}

	global.LOG.Info("静态文件导出完成",
		"dir", outDir,
		"channels", chCount,
		"m3u_bytes", len(m3uBytes),
		"epg_bytes", len(epgBytes),
		"epg_gz_bytes", epgGzLen)
	return nil
}
