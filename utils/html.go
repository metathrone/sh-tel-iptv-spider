package utils

import (
	"bytes"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"iptv-spider-sh/global"
	"net/url"
	"strings"
)

func CreateHtmlDocByBytes(uri string, resp []byte) *goquery.Document {
	if len(resp) == 0 {
		return nil
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp))
	if err != nil || doc == nil {
		if err != nil {
			global.LOG.Error("parse html failed", "uri", uri, "err", err)
		}
		return nil
	}
	doc.Url, _ = url.Parse(uri)
	return doc
}

func GetFromParamByHtml(d *goquery.Document, sec ...string) (uri, method string, formMap map[string]string) {
	formMap = map[string]string{}
	if d == nil {
		return
	}
	s := "form"
	if len(sec) == 1 && sec[0] != "" {
		s = sec[0]
	}
	nodes := d.Find(s)
	if len(nodes.Nodes) == 0 {
		return
	}
	form := nodes.First()
	uri = strings.TrimSpace(form.AttrOr("action", ""))
	if uri != "" && !strings.HasPrefix(uri, "http") && d.Url != nil {
		base := fmt.Sprintf("%s://%s", d.Url.Scheme, d.Url.Host)
		if strings.HasPrefix(uri, "/") {
			uri = base + uri
		} else {
			i := strings.LastIndex(d.Url.Path, "/")
			if i >= 0 {
				uri = fmt.Sprintf("%s%s/%s", base, d.Url.Path[:i], uri)
			} else {
				uri = fmt.Sprintf("%s/%s", base, uri)
			}
		}
	}
	method = form.AttrOr("method", "get")
	// 查找表单下所有嵌套层级的 input 标签，忽略无 name 的按钮字段
	form.Find("input").Each(func(_ int, sel *goquery.Selection) {
		k := strings.TrimSpace(sel.AttrOr("name", ""))
		if k == "" {
			return
		}
		formMap[k] = sel.AttrOr("value", "")
	})
	return
}

func GetScriptsFormHtml(d *goquery.Document) []string {
	if d == nil {
		return nil
	}
	var scriptsArr []string
	d.Find("script").Each(func(_ int, s *goquery.Selection) {
		if len(s.Nodes) == 0 || s.Nodes[0].FirstChild == nil {
			return
		}
		scriptsArr = append(scriptsArr, s.Nodes[0].FirstChild.Data)
	})
	return scriptsArr
}
