package auth

import (
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"github.com/robertkrimen/otto"
	"iptv-spider-sh/model"
	"iptv-spider-sh/utils"
)

func (c *Client) pre4kLogAuth() (*goquery.Document, error) {
	u := fmt.Sprintf("http://%s/iptv3a/4kLogAuth.do", c.pre4kLogAuthAddr)
	resp := c.httpClient.Request(u, "GET", map[string]string{
		"Action":     "Login",
		"UserID":     c.userID,
		"SN":         c.sn,
		"Type":       "iptv4k",
		"Mode":       "MENU.SMG-4K",
		"FCCSupport": "1",
	})
	if resp.Err() != nil {
		return nil, fmt.Errorf("pre4kLogAuth request failed: %w", resp.Err())
	}
	doc := utils.CreateHtmlDocByBytes(resp.LastURL(), resp.GetRespBytes())
	if doc == nil {
		return nil, fmt.Errorf("pre4kLogAuth empty html document")
	}
	return doc, nil
}

func (c *Client) r4kLogAuth(doc *goquery.Document) (*goquery.Document, error) {
	uri, method, formMap := utils.GetFromParamByHtml(doc)
	if uri == "" {
		return nil, fmt.Errorf("r4kLogAuth form action is empty")
	}
	resp := c.httpClient.Request(uri, method, formMap)
	if resp.Err() != nil {
		return nil, fmt.Errorf("r4kLogAuth request failed: %w", resp.Err())
	}
	respDoc := utils.CreateHtmlDocByBytes(resp.LastURL(), resp.GetRespBytes())
	if respDoc == nil {
		return nil, fmt.Errorf("r4kLogAuth empty html document")
	}
	if respDoc.Url != nil {
		c.R4kLoginHost = respDoc.Url.Host
	}
	return respDoc, nil
}

func (c *Client) ottAuth(doc *goquery.Document) (*goquery.Document, error) {
	c.jsVM.Reset()
	c.jsVM.RunScriptForHtml(doc)
	encryptToken := c.jsVM.GetString("encrytoken")
	if encryptToken == "" || encryptToken == "undefined" {
		return nil, fmt.Errorf("ottAuth encrytoken not found in page script")
	}
	authModel := model.NewAuthenticator(encryptToken, c.userID, c.sn, c.currentIP(), c.macAddr)

	uri, method, formMap := utils.GetFromParamByHtml(doc)
	if uri == "" {
		return nil, fmt.Errorf("ottAuth form action is empty")
	}
	formMap["authenticator"] = authModel.GetEncryptString()
	resp := c.httpClient.Request(uri, method, formMap)
	if resp.Err() != nil {
		return nil, fmt.Errorf("ottAuth request failed: %w", resp.Err())
	}
	outDoc := utils.CreateHtmlDocByBytes(resp.LastURL(), resp.GetRespBytes())
	if outDoc == nil {
		return nil, fmt.Errorf("ottAuth empty html document")
	}
	return outDoc, nil
}

func (c *Client) processChannel(doc *goquery.Document) []model.Channel {
	var channels []model.Channel
	if doc == nil {
		return channels
	}
	c.jsVM.Reset()
	c.jsVM.RunScriptForHtml(doc)

	_ = c.jsVM.Set("AddChannel", func(call otto.FunctionCall) otto.Value {
		channelStr := call.Argument(0).String()
		ch := GetChannelFormString(channelStr)
		if ch.UserChannelID != "" {
			channels = append(channels, ch)
		}
		return otto.Value{}
	})
	c.jsVM.RunScript(`
		if (typeof channelArray !== 'undefined' && channelArray) {
			for (var i = 0; i < channelArray.length; i++) {
				AddChannel(channelArray[i]);
			}
		}
	`)
	return channels
}
