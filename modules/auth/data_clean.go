package auth

import (
	"fmt"
	"github.com/golang-module/carbon"
	"iptv-spider-sh/global"
	"iptv-spider-sh/modules/store"
)

// CleanEPGDetailsData 节目单数据清理
func CleanEPGDetailsData() {
	t := carbon.Now().SubDays(8).TimestampMilli()
	removed := store.Default().CleanEPG(t)
	global.LOG.Info(fmt.Sprintf("清理 EPGDetails;\t条件 end_time < %d, 移除: %d", t, removed))
}

// CleanChannelData 频道列表数据清理
func CleanChannelData() {
	t := carbon.Now().SubHours(96)
	removed := store.Default().CleanChannels(t.ToStdTime())
	global.LOG.Info(fmt.Sprintf("清理 Channel;\t条件 updated_at < %s, 移除: %d", t.ToString(), removed))
}

// CleanChannelInfoData 频道信息数据清理
func CleanChannelInfoData() {
	t := carbon.Now().SubHours(48)
	removed := store.Default().CleanChannelInfos(t.ToStdTime())
	global.LOG.Info(fmt.Sprintf("清理 ChannelInfo;\t条件 updated_at < %s, 移除: %d", t.ToString(), removed))
}
