package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/robfig/cron/v3"
	"gopkg.in/yaml.v3"
	"iptv-spider-sh/config"
	"iptv-spider-sh/global"
	"iptv-spider-sh/modules/auth"
	"iptv-spider-sh/modules/store"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func loadConfig() error {
	var cfgPath string
	flag.StringVar(&cfgPath, "c", "", "config file path")
	flag.BoolVar(&global.ONCE, "once", false, "fetch once, export static files and exit")
	flag.Parse()

	if cfgPath == "" {
		if envPath := os.Getenv("GO_CONFIG"); envPath != "" {
			cfgPath = envPath
		} else {
			cfgPath = "config.yaml"
		}
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return fmt.Errorf("read config %s: %w", cfgPath, err)
	}
	cfg := &config.Server{}
	if err := yaml.Unmarshal(raw, cfg); err != nil {
		return fmt.Errorf("parse config %s: %w", cfgPath, err)
	}
	global.CONFIG = cfg

	level := slog.LevelInfo
	switch strings.ToLower(cfg.Log.Level) {
	case "debug":
		level = slog.LevelDebug
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	global.LOG = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	return nil
}

func main() {
	if err := loadConfig(); err != nil {
		slog.Error("加载配置失败", "err", err)
		os.Exit(1)
	}

	stateFile := global.CONFIG.Static.StateFile
	if stateFile == "" {
		stateFile = "/tmp/sh-tel-iptv-spider/state.json"
	}
	store.Init(stateFile)

	stb := global.CONFIG.Stb
	client, err := auth.NewGlobalClient(
		stb.UID, stb.SN, stb.MAC, stb.IP,
		auth.WithSTBType(stb.Type),
		auth.With4kLogAuthAddr(stb.AuthHost),
		auth.WithInterface(stb.Interface),
		auth.WithBindLocalIP(stb.BindLocalIP),
	)
	if err != nil {
		global.LOG.Error("初始化 IPTV 认证客户端失败", "err", err)
		os.Exit(1)
	}

	// 单次抓取模式（适合 OpenWrt crontab，执行完毕立即退出释放全部内存）
	if global.ONCE || global.CONFIG.Static.Once {
		runFullSync(client)
		return
	}

	global.CRON = cron.New(cron.WithSeconds(), cron.WithLocation(global.CSTZone))
	addSpiderCron(client)
	addDataCleanCron()
	addStaticExportCron()
	global.CRON.Start()

	go runFullSync(client)

	if strings.TrimSpace(global.CONFIG.System.Addr) == "" {
		global.LOG.Info("守护模式已启动（无 HTTP 监听，低内存运行）")
		waitForShutdown()
		return
	}

	mux := buildHTTPMux(client)
	srv := &http.Server{
		Addr:              global.CONFIG.System.Addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		global.LOG.Info("HTTP 服务已启动", "addr", global.CONFIG.System.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			global.LOG.Error("HTTP 服务异常退出", "err", err)
		}
	}()
	waitForShutdown()
	_ = srv.Close()
}

func runFullSync(c *auth.Client) {
	global.TaskMu.Lock()
	defer global.TaskMu.Unlock()
	if err := c.EnsureAuth(12 * time.Hour); err != nil {
		global.LOG.Warn("刷新频道流地址认证失败，尝试复用缓存会话", "err", err)
	}
	c.FetchChannelList()
	c.FetchChannelProg()
	// 同时服务 -once 与首次启动，避免长期 crontab -once 运行导致 state/epg 缓存无限膨胀
	auth.CleanEPGDetailsData()
	auth.CleanChannelInfoData()
	auth.CleanChannelData()
	_ = auth.ExportStaticFiles()
}

func waitForShutdown() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	if global.CRON != nil {
		global.CRON.Stop()
	}
}

func addSpiderCron(c *auth.Client) {
	var listID, progID cron.EntryID
	listID, _ = global.CRON.AddFunc("0 5 4 * * *", func() {
		global.TaskMu.Lock()
		defer global.TaskMu.Unlock()
		_ = c.StartAuth()
		c.FetchChannelList()
		_ = auth.ExportStaticFiles()
		logNext("获取频道信息列表", listID)
	})
	logNext("已注册定时任务: 获取频道信息列表", listID)

	if global.CONFIG.Epg.FetchCron != "" {
		progID, _ = global.CRON.AddFunc(global.CONFIG.Epg.FetchCron, func() {
			global.TaskMu.Lock()
			defer global.TaskMu.Unlock()
			c.FetchChannelProg()
			_ = auth.ExportStaticFiles()
			logNext("获取频道节目单列表", progID)
		})
		logNext("已注册定时任务: 获取频道节目单列表", progID)
	}
}

func addDataCleanCron() {
	var taskID cron.EntryID
	taskID, _ = global.CRON.AddFunc("@every 4h", func() {
		global.TaskMu.Lock()
		defer global.TaskMu.Unlock()
		auth.CleanEPGDetailsData()
		auth.CleanChannelInfoData()
		auth.CleanChannelData()
		logNext("清理过期数据", taskID)
	})
	logNext("已注册定时任务: 清理过期数据", taskID)
}

func addStaticExportCron() {
	st := global.CONFIG.Static
	if !st.Enable || st.GenerateCron == "" {
		return
	}
	var taskID cron.EntryID
	taskID, _ = global.CRON.AddFunc(st.GenerateCron, func() {
		global.TaskMu.Lock()
		defer global.TaskMu.Unlock()
		_ = auth.ExportStaticFiles()
		logNext("导出静态 M3U/EPG", taskID)
	})
	logNext("已注册定时任务: 导出静态 M3U/EPG", taskID)
}

func logNext(name string, id cron.EntryID) {
	if global.CRON == nil {
		return
	}
	next := global.CRON.Entry(id).Next.In(global.CSTZone).Format("2006-01-02 15:04:05")
	global.LOG.Info(name, "next", next)
}

func buildHTTPMux(c *auth.Client) *http.ServeMux {
	mux := http.NewServeMux()
	outDir := global.CONFIG.Static.OutputDir
	if outDir == "" {
		outDir = "/tmp/iptv"
	}
	mux.Handle("/iptv/", http.StripPrefix("/iptv/", http.FileServer(http.Dir(outDir))))

	mux.HandleFunc("/api/schedule", func(w http.ResponseWriter, r *http.Request) {
		type item struct {
			ID       int       `json:"id"`
			PrevTime time.Time `json:"prev_time"`
			NextTime time.Time `json:"next_time"`
		}
		var out []item
		if global.CRON != nil {
			for _, e := range global.CRON.Entries() {
				out = append(out, item{ID: int(e.ID), PrevTime: e.Prev, NextTime: e.Next})
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(out)
	})

	mux.HandleFunc("/api/run", func(w http.ResponseWriter, r *http.Request) {
		task := r.URL.Query().Get("task")
		go func() {
			global.TaskMu.Lock()
			defer global.TaskMu.Unlock()
			switch task {
			case "clean":
				auth.CleanChannelData()
				auth.CleanChannelInfoData()
				auth.CleanEPGDetailsData()
			case "update-chi":
				_ = c.StartAuth()
				c.FetchChannelList()
			case "update-epg":
				c.FetchChannelProg()
			case "export-static", "":
				_ = auth.ExportStaticFiles()
			}
		}()
		_, _ = w.Write([]byte("OK"))
	})

	mux.HandleFunc("/api/m3u8", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var data []byte
		if q.Get("udpxy") == "" && q.Get("scheme") == "" && q.Get("xteve") == "" {
			data, _ = auth.GenerateStaticM3u()
		} else {
			data = auth.GenerateM3u8(q.Get("udpxy"), q.Get("scheme"), q.Get("xteve"), q.Get("all"))
		}
		w.Header().Set("Content-Disposition", "attachment; filename=iptv.m3u")
		w.Header().Set("Content-Type", "audio/x-mpegurl; charset=utf-8")
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/api/epg", func(w http.ResponseWriter, r *http.Request) {
		days, err := strconv.Atoi(r.URL.Query().Get("daysAgo"))
		if err != nil || days <= 0 {
			days = global.CONFIG.Static.EpgDays
		}
		data, err := auth.GenerateXmlTv(days)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		_, _ = w.Write(data)
	})

	return mux
}
