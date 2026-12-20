package auth

import (
	"errors"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"iptv-spider-sh/global"
	"iptv-spider-sh/model"
	"iptv-spider-sh/modules/http_client"
	"iptv-spider-sh/modules/jsvm"
	"iptv-spider-sh/modules/store"
	"iptv-spider-sh/utils"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	ErrUserID  = errors.New("错误的 IPTV 账号 (stb.uid)")
	ErrMacAddr = errors.New("错误的机顶盒 MAC 地址 (stb.mac)")
	ErrSNCode  = errors.New("错误的机顶盒 SN 码 (stb.sn)")
	ErrIPAddr  = errors.New("错误的专网 IP 地址 (stb.ip / stb.interface)")
)

var globalClient *Client

type baseConfig struct {
	userID           string
	sn               string
	ip               string
	ifaceName        string
	bindLocalIP      bool
	macAddr          string
	stbType          string
	userAgent        string
	pre4kLogAuthAddr string
}

type Client struct {
	jsVM        *jsvm.VM
	httpClient  *http_client.HttpClient
	htmlDocTemp *goquery.Document
	baseConfig
	model.AuthInfo
}

// currentIP 优先从网卡动态读取最新 VLAN 85 IPv4，应对电信 DHCP 续租变 IP
func (c *Client) currentIP() string {
	if c.ifaceName != "" {
		if ip, err := utils.GetInterfaceIPv4(c.ifaceName); err == nil && ip != "" {
			c.ip = ip
			if c.bindLocalIP {
				c.httpClient.SetLocalIP(ip)
			}
			return ip
		}
	}
	return c.ip
}

func (c *Client) authSetupOne() (*goquery.Document, error) {
	global.LOG.Info("开始认证流程一 (4K/OTT Auth)")
	doc, err := c.pre4kLogAuth()
	if err != nil {
		return nil, err
	}
	doc, err = c.r4kLogAuth(doc)
	if err != nil {
		return nil, err
	}
	doc, err = c.ottAuth(doc)
	if err != nil {
		return nil, err
	}
	channels := c.processChannel(doc)
	global.LOG.Info("认证阶段解析到频道流地址", "count", len(channels))
	if len(channels) > 0 {
		store.Default().UpsertChannels(channels)
	}
	c.htmlDocTemp = doc
	return doc, nil
}

func (c *Client) authSetupTwo() (*goquery.Document, error) {
	global.LOG.Info("开始认证流程二 (EPG Portal Auth)")
	doc, err := c.epgIndex(c.htmlDocTemp)
	if err != nil {
		return nil, err
	}
	doc, err = c.epgLoadBalance(doc)
	if err != nil {
		return nil, err
	}
	doc, err = c.epgPortalAuth(doc)
	if err != nil {
		return nil, err
	}
	c.updateCookies()
	c.epgGetPortal()
	store.Default().SaveAuthInfo(c.AuthInfo)
	global.LOG.Info("认证成功并已缓存会话", "epg_host", c.EPGHostUrl)
	return doc, nil
}

func (c *Client) StartAuth() error {
	_ = c.currentIP()
	if _, err := c.authSetupOne(); err != nil {
		global.LOG.Error("认证流程一失败", "err", err)
		return err
	}
	if _, err := c.authSetupTwo(); err != nil {
		global.LOG.Error("认证流程二失败", "err", err)
		return err
	}
	return nil
}

func (c *Client) HeartBeat() {
	if c.EPGHostUrl == "" {
		return
	}
	u, err := url.Parse(c.EPGHostUrl)
	if err != nil || u.Host == "" {
		return
	}
	uri := fmt.Sprintf("http://%s/iptvepg/heartbeat.jsp", u.Host)
	c.httpClient.Request(uri, "GET", nil)
}

// EnsureAuth avoids redundant full portal logins when cached session and channel stream URLs are still fresh.
func (c *Client) EnsureAuth(channelMaxAge time.Duration) error {
	if !store.Default().HasFreshChannels(channelMaxAge) {
		return c.StartAuth()
	}
	return c.checkSessionState()
}

func (c *Client) loadAuthInfoFromStore() {
	if saved, ok := store.Default().GetAuthInfo(c.UID); ok && saved.JSESSIONID != "" && saved.EPGHostUrl != "" {
		c.AuthInfo = saved
		c.updateCookies()
	}
}

func (c *Client) updateCookies() {
	u, err := url.Parse(c.AuthInfo.EPGHostUrl)
	if err != nil || u.Host == "" {
		global.LOG.Error("解析 EPGHostUrl 失败", "url", c.AuthInfo.EPGHostUrl, "err", err)
		return
	}
	c.httpClient.SetCookies(&http.Cookie{
		Name:     "JSESSIONID",
		Value:    c.AuthInfo.JSESSIONID,
		Path:     "/",
		Domain:   u.Host,
		Secure:   false,
		HttpOnly: true,
	})
}

func NewClient(uid, sn, mac, ip string, options ...ClientOption) (*Client, error) {
	c := &Client{
		jsVM: jsvm.New(),
		baseConfig: baseConfig{
			userID:           strings.TrimSpace(uid),
			sn:               strings.TrimSpace(sn),
			macAddr:          strings.TrimSpace(mac),
			ip:               strings.TrimSpace(ip),
			userAgent:        "webkit;Resolution(PAL,720P,1080P,2106P,4K)",
			pre4kLogAuthAddr: "222.68.208.73:7001",
			stbType:          "B860A",
		},
	}
	for _, opt := range options {
		opt(c)
	}

	if !utils.CheckUserID(c.userID) {
		return nil, ErrUserID
	}
	if !utils.CheckSNCode(c.sn) {
		return nil, ErrSNCode
	}
	if !utils.CheckMacAddressV1(c.macAddr) {
		return nil, ErrMacAddr
	}

	if (c.ip == "" || strings.EqualFold(c.ip, "auto")) && c.ifaceName != "" {
		resolvedIP, err := utils.GetInterfaceIPv4(c.ifaceName)
		if err != nil {
			return nil, fmt.Errorf("%w (%v)", ErrIPAddr, err)
		}
		c.ip = resolvedIP
	}
	if !utils.CheckIPv4Address(c.ip) {
		return nil, ErrIPAddr
	}

	var httpOpts []http_client.HttpClientOption
	httpOpts = append(httpOpts, http_client.WithUserAgent(c.userAgent))
	if c.bindLocalIP {
		httpOpts = append(httpOpts, http_client.WithLocalIP(c.ip))
	}
	c.httpClient = http_client.NewHttpClient(httpOpts...)
	c.UID = c.userID
	c.loadAuthInfoFromStore()
	return c, nil
}

func NewGlobalClient(uid, sn, mac, ip string, options ...ClientOption) (client *Client, err error) {
	if globalClient == nil {
		globalClient, err = NewClient(uid, sn, mac, ip, options...)
		if err != nil {
			return nil, err
		}
	}
	return globalClient, nil
}

func GetGlobalClient() *Client {
	return globalClient
}
