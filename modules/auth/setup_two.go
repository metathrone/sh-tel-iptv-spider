package auth

import (
	"encoding/hex"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"github.com/robertkrimen/otto"
	"iptv-spider-sh/global"
	"iptv-spider-sh/utils"
	"net/url"
	"strings"
)

func (c *Client) epgIndex(doc *goquery.Document) (*goquery.Document, error) {
	uri, method, formMap := utils.GetFromParamByHtml(doc, "form#epgform")
	if uri == "" {
		uri, method, formMap = utils.GetFromParamByHtml(doc, "form")
	}
	if uri == "" {
		return nil, fmt.Errorf("epgIndex form action is empty")
	}
	c.UserToken = formMap["UserToken"]
	resp := c.httpClient.Request(uri, method, formMap)
	if resp.Err() != nil {
		return nil, fmt.Errorf("epgIndex request failed: %w", resp.Err())
	}
	outDoc := utils.CreateHtmlDocByBytes(resp.LastURL(), resp.GetRespBytes())
	if outDoc == nil {
		return nil, fmt.Errorf("epgIndex empty html document")
	}
	return outDoc, nil
}

func extractQuotedURL(line string) string {
	for _, q := range []string{"'", `"`} {
		first := strings.Index(line, q)
		last := strings.LastIndex(line, q)
		if first >= 0 && last > first {
			return strings.TrimSpace(line[first+1 : last])
		}
	}
	return ""
}

func (c *Client) epgLoadBalance(doc *goquery.Document) (*goquery.Document, error) {
	var uri string
	scs := utils.GetScriptsFormHtml(doc)
	for _, sc := range scs {
		if !strings.Contains(sc, "top.document.location") {
			continue
		}
		for _, s := range strings.Split(sc, "\n") {
			if !strings.Contains(s, "top.document.location") {
				continue
			}
			if extracted := extractQuotedURL(s); extracted != "" {
				uri = extracted
			}
		}
	}
	if uri == "" {
		return nil, fmt.Errorf("epgLoadBalance: top.document.location not found")
	}
	u, err := url.Parse(uri)
	if err != nil {
		return nil, fmt.Errorf("epgLoadBalance invalid url %q: %w", uri, err)
	}
	c.EPGLoginHost = u.Host
	resp := c.httpClient.Request(uri, "GET", nil)
	if resp.Err() != nil {
		return nil, fmt.Errorf("epgLoadBalance request failed: %w", resp.Err())
	}
	outDoc := utils.CreateHtmlDocByBytes(resp.LastURL(), resp.GetRespBytes())
	if outDoc == nil {
		return nil, fmt.Errorf("epgLoadBalance empty html document")
	}
	return outDoc, nil
}

func (c *Client) epgPortalAuth(doc *goquery.Document) (*goquery.Document, error) {
	uri, method, formMap := utils.GetFromParamByHtml(doc, "form")
	if uri == "" {
		return nil, fmt.Errorf("epgPortalAuth form action is empty")
	}

	r := utils.RSA{}
	r.LoadPriKey(utils.GetRSAPriKey())

	token := formMap["UserToken"]
	plainData := utils.InsertStrInUserToken(token)
	if plainData == "" {
		global.LOG.Error("InsertStrInUserToken plainData is empty", "token", token)
		return nil, fmt.Errorf("epgPortalAuth UserToken invalid or too short")
	}
	stbInfo := hex.EncodeToString(r.PriEncrypt([]byte(plainData)))
	formMap["stbtype"] = c.stbType
	formMap["stbinfo"] = strings.ToUpper(stbInfo)

	resp := c.httpClient.Request(uri, method, formMap)
	if resp.Err() != nil {
		return nil, fmt.Errorf("epgPortalAuth request failed: %w", resp.Err())
	}
	respDoc := utils.CreateHtmlDocByBytes(resp.LastURL(), resp.GetRespBytes())
	if respDoc == nil {
		return nil, fmt.Errorf("epgPortalAuth empty html document")
	}

	infoMap := c.parseEpgAuthInfo(respDoc)
	sessionID := strings.TrimSpace(infoMap["SessionID"])
	ipPort := strings.TrimSpace(infoMap["IpPort"])
	frameCode := strings.TrimSpace(infoMap["framecode"])
	if sessionID == "" || ipPort == "" || frameCode == "" {
		return nil, fmt.Errorf("epgPortalAuth incomplete jsSetConfig: SessionID=%q IpPort=%q framecode=%q", sessionID, ipPort, frameCode)
	}

	c.JSESSIONID = sessionID
	c.EPGHostUrl = fmt.Sprintf("http://%s/iptvepg/%s", ipPort, frameCode)
	return respDoc, nil
}

func (c *Client) parseEpgAuthInfo(doc *goquery.Document) map[string]string {
	cache := map[string]string{}
	c.jsVM.Reset()
	c.jsVM.RunScriptForHtml(doc)
	_ = c.jsVM.Set("jsSetConfig", func(call otto.FunctionCall) otto.Value {
		k := call.Argument(0).String()
		v := call.Argument(1).String()
		cache[k] = v
		return otto.Value{}
	})
	for _, sc := range utils.GetScriptsFormHtml(doc) {
		for _, s := range strings.Split(sc, "\n") {
			if strings.Contains(s, "jsSetConfig") {
				c.jsVM.RunScript(s)
			}
		}
	}
	return cache
}

func (c *Client) epgGetPortal() {
	if c.EPGHostUrl == "" {
		return
	}
	uri := fmt.Sprintf("%s/portal.jsp", c.EPGHostUrl)
	c.httpClient.Request(uri, "GET", nil)
}
