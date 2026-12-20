package auth

import (
	"encoding/json"
	"fmt"
	"iptv-spider-sh/global"
	"iptv-spider-sh/model"
	"iptv-spider-sh/modules/store"
	"strconv"
	"strings"
	"time"
)

func (c *Client) checkSessionState() error {
	if c.EPGHostUrl == "" || c.JSESSIONID == "" {
		return c.StartAuth()
	}
	now := time.Now()
	if !c.AuthInfo.UpdatedAt.IsZero() && now.Sub(c.AuthInfo.UpdatedAt) < 55*time.Minute {
		return nil
	}
	global.LOG.Info("校验 EPG 会话状态")
	uri := fmt.Sprintf("%s/service/auth/AuthByAjax.jsp?action=auth", c.EPGHostUrl)
	resp := c.httpClient.Request(uri, "GET", nil)
	if resp.Err() != nil || !strings.Contains(strings.ToLower(resp.ContentType()), "json") {
		global.LOG.Info("EPG 会话已过期，正在重新认证")
		return c.StartAuth()
	}
	c.AuthInfo.UpdatedAt = now
	c.AuthInfo.BimAuthInfo = string(resp.GetRespBytes())
	store.Default().SaveAuthInfo(c.AuthInfo)
	return nil
}

func (c *Client) FetchChannelList() {
	if err := c.checkSessionState(); err != nil {
		global.LOG.Error("FetchChannelList 会话不可用，跳过此次更新", "err", err)
		return
	}
	global.LOG.Info("开始更新频道信息列表")
	uri := fmt.Sprintf("%s/function/ajax/epg7getChannelByAjax.jsp", c.EPGHostUrl)
	resp := c.httpClient.Request(uri, "POST", map[string]string{
		"action": "getChannelList",
		"cateID": "000406",
	})
	if resp.Err() != nil {
		global.LOG.Error("FetchChannelList 请求失败", "err", resp.Err())
		return
	}
	var respJson model.JsonResponse[model.ChannelInfo]
	if err := json.Unmarshal(resp.GetRespBytes(), &respJson); err != nil {
		// 会话中途失效时重试一次完整认证（含重新同步组播/FCC/回放地址）
		global.LOG.Warn("解析频道列表失败，尝试重新认证后重试", "err", err)
		if authErr := c.StartAuth(); authErr != nil {
			return
		}
		uri = fmt.Sprintf("%s/function/ajax/epg7getChannelByAjax.jsp", c.EPGHostUrl)
		resp = c.httpClient.Request(uri, "POST", map[string]string{
			"action": "getChannelList",
			"cateID": "000406",
		})
		if err := json.Unmarshal(resp.GetRespBytes(), &respJson); err != nil {
			global.LOG.Error("重试解析频道列表仍失败", "err", err)
			return
		}
	}
	if len(respJson.Data) == 0 {
		global.LOG.Warn("FetchChannelList 返回空列表")
		return
	}
	store.Default().UpsertChannelInfos(respJson.Data)
	global.LOG.Info("频道信息列表更新完成", "count", len(respJson.Data))
}

func (c *Client) FetchChannelProg() {
	if err := c.checkSessionState(); err != nil {
		global.LOG.Error("FetchChannelProg 会话不可用，跳过此次更新", "err", err)
		return
	}
	channelInfoList := store.Default().ListUniqueCommNameChannels()
	if len(channelInfoList) == 0 {
		global.LOG.Info("本地尚无频道元数据，先拉取频道列表")
		c.FetchChannelList()
		channelInfoList = store.Default().ListUniqueCommNameChannels()
	}

	global.LOG.Info("开始更新节目单 (EPG)", "channels", len(channelInfoList))
	now := time.Now().In(global.CSTZone)
	startTime := now.AddDate(0, 0, -7).UnixMilli()
	endTime := now.AddDate(0, 0, 3).UnixMilli()

	reAuthedOnce := false
	updatedChannels := 0
	totalPrograms := 0

	defer func() {
		if updatedChannels > 0 {
			if err := store.Default().SaveAll(); err != nil {
				global.LOG.Error("批量落盘 EPG 状态失败", "err", err)
			}
		}
	}()

	for _, ch := range channelInfoList {
		if (!ch.LastFetchTime.IsZero() && now.Sub(ch.LastFetchTime) < 4*time.Hour) || !ch.IsPullEPG || !ch.IsShow {
			continue
		}
		uri := fmt.Sprintf("%s/function/ajax/epg7getChannelByAjax.jsp", c.EPGHostUrl)
		params := map[string]string{
			"action":    "getChannelProg",
			"code":      ch.Code,
			"channelID": ch.ChID,
			"endTime":   strconv.FormatInt(endTime, 10),
			"startTime": strconv.FormatInt(startTime, 10),
			"offset":    "0",
			"limit":     "2000",
		}
		resp := c.httpClient.Request(uri, "POST", params)
		if resp.Err() != nil {
			global.LOG.Warn("拉取单频道 EPG 网络错误，跳过该频道继续", "channel", ch.CommName, "err", resp.Err())
			continue
		}

		var respJson model.JsonResponse[model.EPGDetails]
		if err := json.Unmarshal(resp.GetRespBytes(), &respJson); err != nil {
			// 修复原版单频道报错直接 return 中断全部后续频道的缺陷；若是中途掉会话则重登一次重试
			if !reAuthedOnce && !strings.Contains(strings.ToLower(resp.ContentType()), "json") {
				reAuthedOnce = true
				global.LOG.Warn("拉取 EPG 中途会话失效，重新认证一次", "channel", ch.CommName)
				if authErr := c.StartAuth(); authErr == nil {
					uri = fmt.Sprintf("%s/function/ajax/epg7getChannelByAjax.jsp", c.EPGHostUrl)
					resp = c.httpClient.Request(uri, "POST", params)
					err = json.Unmarshal(resp.GetRespBytes(), &respJson)
				}
			}
			if err != nil {
				global.LOG.Warn("解析单频道 EPG 失败，跳过继续", "channel", ch.CommName, "err", err)
				continue
			}
		}

		if len(respJson.Data) == 0 {
			continue
		}

		var des []model.EPGDetails
		for _, details := range respJson.Data {
			if details.EndTime < startTime {
				continue
			}
			details.CommName = ch.CommName
			des = append(des, details)
		}
		store.Default().ReplaceEPGBatch(ch.CommName, des, time.Now())
		updatedChannels++
		totalPrograms += len(des)
		time.Sleep(300 * time.Millisecond)
	}
	global.LOG.Info("节目单 (EPG) 更新完成", "updated_channels", updatedChannels, "programs", totalPrograms)
}
