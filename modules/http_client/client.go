package http_client

import (
	"io"
	"iptv-spider-sh/global"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"
)

type HttpClient struct {
	client    *http.Client
	userAgent string
	localIP   string

	mu          sync.RWMutex
	hostCookies map[string]map[string]string
	lastBody    []byte
	lastHeader  http.Header
	lastURL     string
	lastErr     error
}

type HttpClientOption func(client *HttpClient)

func WithUserAgent(ua string) HttpClientOption {
	return func(c *HttpClient) {
		if ua != "" {
			c.userAgent = ua
		}
	}
}

func WithLocalIP(ip string) HttpClientOption {
	return func(c *HttpClient) {
		c.localIP = strings.TrimSpace(ip)
	}
}

func NewHttpClient(opts ...HttpClientOption) *HttpClient {
	c := &HttpClient{
		userAgent:   "webkit;Resolution(PAL,720P,1080P,2106P,4K)",
		hostCookies: make(map[string]map[string]string),
	}
	for _, opt := range opts {
		opt(c)
	}
	c.rebuildClient()
	return c
}

func (c *HttpClient) SetLocalIP(ip string) {
	ip = strings.TrimSpace(ip)
	if c.localIP == ip {
		return
	}
	c.localIP = ip
	c.rebuildClient()
}

func (c *HttpClient) rebuildClient() {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	if c.localIP != "" {
		if parsed := net.ParseIP(c.localIP); parsed != nil {
			dialer.LocalAddr = &net.TCPAddr{IP: parsed}
		}
	}
	jar, _ := cookiejar.New(nil)
	c.client = &http.Client{
		Timeout: 20 * time.Second,
		Jar:     jar,
		Transport: &http.Transport{
			DialContext:           dialer.DialContext,
			MaxIdleConns:          32,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
		},
	}
}

// SetCookies 按 host + cookie Name 覆盖更新，避免旧 JSESSIONID 叠加污染会话
func (c *HttpClient) SetCookies(cookies ...*http.Cookie) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, ck := range cookies {
		if ck == nil || ck.Name == "" {
			continue
		}
		host := ck.Domain
		if c.hostCookies[host] == nil {
			c.hostCookies[host] = make(map[string]string)
		}
		c.hostCookies[host][ck.Name] = ck.Value
		if c.client != nil && c.client.Jar != nil && host != "" {
			u := &url.URL{Scheme: "http", Host: host, Path: "/"}
			c.client.Jar.SetCookies(u, []*http.Cookie{ck})
		}
	}
}

func (c *HttpClient) Request(uri, method string, form map[string]string) *HttpClient {
	c.lastBody = nil
	c.lastHeader = make(http.Header)
	c.lastURL = uri
	c.lastErr = nil

	if strings.TrimSpace(uri) == "" {
		c.lastErr = io.ErrUnexpectedEOF
		return c
	}

	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = "GET"
	}

	parsedURL, err := url.Parse(uri)
	if err != nil {
		c.lastErr = err
		global.LOG.Error("invalid request url", "uri", uri, "err", err)
		return c
	}

	var bodyReader io.Reader
	if method == "GET" && len(form) > 0 {
		q := parsedURL.Query()
		for k, v := range form {
			q.Set(k, v)
		}
		parsedURL.RawQuery = q.Encode()
	} else if method == "POST" && len(form) > 0 {
		vals := url.Values{}
		for k, v := range form {
			vals.Set(k, v)
		}
		bodyReader = strings.NewReader(vals.Encode())
	}

	req, err := http.NewRequest(method, parsedURL.String(), bodyReader)
	if err != nil {
		c.lastErr = err
		global.LOG.Error("build request failed", "uri", uri, "err", err)
		return c
	}
	req.Header.Set("User-Agent", c.userAgent)
	if method == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	c.mu.RLock()
	if cks, ok := c.hostCookies[parsedURL.Host]; ok {
		for k, v := range cks {
			req.AddCookie(&http.Cookie{Name: k, Value: v})
		}
	}
	c.mu.RUnlock()

	global.LOG.Debug("http request", "method", method, "url", parsedURL.String())
	resp, err := c.client.Do(req)
	if err != nil {
		c.lastErr = err
		global.LOG.Error("http request failed", "method", method, "url", parsedURL.String(), "err", err)
		return c
	}
	defer resp.Body.Close()

	c.lastHeader = resp.Header
	if resp.Request != nil && resp.Request.URL != nil {
		c.lastURL = resp.Request.URL.String()
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		c.lastErr = err
		global.LOG.Error("read response body failed", "url", parsedURL.String(), "err", err)
		return c
	}
	c.lastBody = data
	return c
}

func (c *HttpClient) GetRespBytes() []byte {
	return c.lastBody
}

func (c *HttpClient) ContentType() string {
	if c.lastHeader == nil {
		return ""
	}
	return c.lastHeader.Get("Content-Type")
}

func (c *HttpClient) LastURL() string {
	return c.lastURL
}

func (c *HttpClient) Err() error {
	return c.lastErr
}
