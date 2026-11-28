package auth

import (
	"iptv-spider-sh/global"
	"iptv-spider-sh/modules/store"
	"time"
)

func CleanEPGDetailsData() {
	cutoff := time.Now().AddDate(0, 0, -8).UnixMilli()
	removed := store.Default().CleanEPG(cutoff)
	global.LOG.Info("清理过期 EPGDetails", "removed", removed)
}

func CleanChannelData() {
	cutoff := time.Now().Add(-96 * time.Hour)
	removed := store.Default().CleanChannels(cutoff)
	global.LOG.Info("清理过期 Channel", "removed", removed)
}

func CleanChannelInfoData() {
	cutoff := time.Now().Add(-48 * time.Hour)
	removed := store.Default().CleanChannelInfos(cutoff)
	global.LOG.Info("清理过期 ChannelInfo", "removed", removed)
}
