package m3u

import (
	"bytes"
	"fmt"
	"iptv-spider-sh/model"
	"strings"
)

type Writer struct {
	buf bytes.Buffer
}

func cleanAttr(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, `"`, "")
	return strings.TrimSpace(s)
}

func cleanTitle(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, ",", " ")
	return strings.TrimSpace(s)
}

func (m *Writer) WriteHeaderWithInfo(xmlUrl string) {
	cleaned := cleanAttr(xmlUrl)
	if cleaned == "" {
		m.WriteHeader()
		return
	}
	m.buf.WriteString(fmt.Sprintf(`#EXTM3U x-tvg-url="%s" url-tvg="%s" catchup="default"`, cleaned, cleaned))
	m.buf.WriteString("\n")
}

func (m *Writer) WriteHeader() {
	m.buf.WriteString("#EXTM3U catchup=\"default\"\n")
}

func (m *Writer) Write(uri string, info model.ChannelInfo, ext model.M3u8Mapping) {
	m.WriteWithCatchupDays(uri, "", 0, info, ext)
}

func (m *Writer) WriteWithCatchup(uri, catchupSource string, info model.ChannelInfo, ext model.M3u8Mapping) {
	m.WriteWithCatchupDays(uri, catchupSource, 0, info, ext)
}

func (m *Writer) WriteWithCatchupDays(uri, catchupSource string, catchupDays int, info model.ChannelInfo, ext model.M3u8Mapping) {
	groups := ext.CustomGroups
	if groups == "" {
		groups = ext.AutoGroups
	}
	tvgID := cleanAttr(info.MixNo)
	tvgName := cleanAttr(info.CommName)
	logo := cleanAttr(ext.Logo)
	group := cleanAttr(groups)
	title := cleanTitle(info.Name)
	cleanURI := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(uri, "\r", ""), "\n", ""))

	m.buf.WriteString("\n")
	m.buf.WriteString(fmt.Sprintf(`#EXTINF:-1 tvg-id="%s" tvg-chno="%s" tvg-name="%s"`, tvgID, tvgID, tvgName))
	if catchupSource != "" {
		m.buf.WriteString(` catchup="default"`)
		if catchupDays > 0 {
			m.buf.WriteString(fmt.Sprintf(` catchup-days="%d"`, catchupDays))
		}
		m.buf.WriteString(fmt.Sprintf(` catchup-source="%s"`, cleanAttr(catchupSource)))
	}
	if logo != "" {
		m.buf.WriteString(fmt.Sprintf(` tvg-logo="%s"`, logo))
	}
	if group != "" {
		m.buf.WriteString(fmt.Sprintf(` group-title="%s"`, group))
	}
	m.buf.WriteString(fmt.Sprintf(",%s\n%s", title, cleanURI))
}

func (m *Writer) Bytes() []byte {
	return m.buf.Bytes()
}

func (m *Writer) Strings() string {
	return m.buf.String()
}

func NewWriter() *Writer {
	return &Writer{}
}
