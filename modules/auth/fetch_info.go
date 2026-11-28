package auth

import (
	"encoding/json"
	"fmt"
	"github.com/golang-module/carbon"
	"go.uber.org/zap"
	"iptv-spider-sh/global"
	"iptv-spider-sh/model"
	"iptv-spider-sh/modules/store"
	"strconv"
	"strings"
	"time"
)

func (c *Client) checkSessionState() error {
	now := carbon.Now()
	if !c.AuthInfo.UpdatedAt.IsZero() && c.AuthInfo.UpdatedAt.Unix() > now.SubHours(1).Timestamp() {
		global.LOG.Info("AuthInfo 更新时间在60分钟以内, 跳过检测")
		return nil
	}
	global.LOG.Info("Check session state")
	p := "service/auth/AuthByAjax.jsp?action=auth"
	uri := fmt.Sprintf("%s/%s", c.EPGHostUrl, p)
	resp := c.httpClient.Request(uri, "GET", nil)
	cont := resp.GetResp().Header().Get("Content-Type")
	if !strings.Contains(cont, "json") {
		global.LOG.Info("Session expired, reAuth")
		return c.StartAuth()
	}
	c.AuthInfo.UpdatedAt = now.ToStdTime()
	c.AuthInfo.BimAuthInfo = string(resp.GetRespBytes())
	store.Default().SaveAuthInfo(c.AuthInfo)
	global.LOG.Info("Session OK")
	return nil
}

func (c *Client) FetchChannelList() {
	err := c.checkSessionState()
	if err != nil {
		global.LOG.Error("FetchChannelList checkSessionState Err: " + err.Error())
		global.LOG.Error("跳过此次更新")
		return
	}
	global.LOG.Info("开始更新频道信息列表")
	p := "function/ajax/epg7getChannelByAjax.jsp"
	uri := fmt.Sprintf("%s/%s", c.EPGHostUrl, p)
	resp := c.httpClient.Request(uri, "POST", map[string]string{
		"action": "getChannelList",
		"cateID": "000406",
	})
	var respJson model.JsonResponse[model.ChannelInfo]
	err = json.Unmarshal(resp.GetRespBytes(), &respJson)
	if err != nil {
		global.LOG.Error("FetchChannelList Unmarshal Err: " + err.Error())
		return
	}
	if len(respJson.Data) == 0 {
		global.LOG.Error("FetchChannelList Err: No Data!")
		return
	}
	global.LOG.Info(fmt.Sprintf("FetchChannelList Data Length: %d", len(respJson.Data)))
	store.Default().UpsertChannelInfos(respJson.Data)
	global.LOG.Info("频道信息列表更新完成")
}

func (c *Client) FetchChannelProg() {
	err := c.checkSessionState()
	if err != nil {
		global.LOG.Error("FetchChannelProg checkSessionState Err: " + err.Error())
		global.LOG.Error("跳过此次更新")
		return
	}
	global.LOG.Info("开始更新节目信息列表; 如果后续没有任何输出, 可能是近期更新过")

	p := "function/ajax/epg7getChannelByAjax.jsp"
	uri := fmt.Sprintf("%s/%s", c.EPGHostUrl, p)

	channelInfoList := store.Default().ListUniqueCommNameChannels()
	now := carbon.Now()
	for _, ch := range channelInfoList {
		lft := carbon.FromStdTime(ch.LastFetchTime)
		if (!ch.LastFetchTime.IsZero() && lft.Gt(now.SubHours(4))) || !ch.IsPullEPG || !ch.IsShow {
			continue
		}
		endTime := now.AddDays(3).TimestampMilli()
		startTime := now.SubDays(7).TimestampMilli()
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
		var respJson model.JsonResponse[model.EPGDetails]
		err := json.Unmarshal(resp.GetRespBytes(), &respJson)
		if err != nil {
			global.LOG.Error("FetchChannelProg Unmarshal Err: "+err.Error(),
				zap.Any("SessionID", c.JSESSIONID),
				zap.Any("Params", params))
			return
		}
		if len(respJson.Data) == 0 {
			global.LOG.Warn("FetchChannelProg Err: No Data!",
				zap.Any("CommName", ch.CommName))
			continue
		}
		daysAgo := now.SubDays(7).TimestampMilli()
		var des []model.EPGDetails
		for _, details := range respJson.Data {
			if details.EndTime < daysAgo {
				continue
			}
			details.CommName = ch.CommName
			des = append(des, details)
		}
		store.Default().ReplaceEPG(ch.CommName, des)
		global.LOG.Info("GetChannelProg: ",
			zap.Any("CommName", ch.CommName),
			zap.Any("Data Length", len(des)))
		store.Default().UpdateChannelInfoFetchTime(ch.CommName, time.Now())
		time.Sleep(time.Millisecond * 500)
	}
	global.LOG.Info("更新节目信息列表完成")
}
