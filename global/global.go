package global

import (
	"github.com/robfig/cron/v3"
	"iptv-spider-sh/config"
	"log/slog"
	"sync"
	"time"
)

// CSTZone 固定东八区时区，避免精简版 OpenWrt 缺少 /usr/share/zoneinfo 导致 LoadLocation 返回 nil 引发 panic 或时区偏移
var CSTZone = time.FixedZone("CST", 8*3600)

var (
	ONCE   bool
	CONFIG = &config.Server{}
	LOG    = slog.Default()
	CRON   *cron.Cron
	TaskMu sync.Mutex
)
