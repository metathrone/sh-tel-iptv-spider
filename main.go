package main

import (
	"github.com/golang-module/carbon"
	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/middleware/recover"
	"github.com/robfig/cron/v3"
	"iptv-spider-sh/global"
	"iptv-spider-sh/initialize"
	"iptv-spider-sh/modules/auth"
	"iptv-spider-sh/modules/store"
	"iptv-spider-sh/router"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	initialize.Viper()
	global.LOG = initialize.Zap()
	global.CACHE = initialize.Cache()

	stateFile := global.CONFIG.Static.StateFile
	if stateFile == "" {
		stateFile = "/tmp/sh-tel-iptv-spider/state.json"
	}
	global.STORE = store.New(stateFile)

	ossType := global.CONFIG.System.OSSType
	if global.CONFIG.OSS.Enable {
		if ossType == "cos" {
			global.COS = initialize.COS()
		} else if ossType == "minio" {
			global.MinioClient = initialize.Minio()
		}
	}

	stb := global.CONFIG.Stb
	var opts []auth.ClientOption
	if stb.Type != "" {
		opts = append(opts, auth.WithSTBType(stb.Type))
	}
	if stb.AuthHost != "" {
		opts = append(opts, auth.With4kLogAuthAddr(stb.AuthHost))
	}
	client, err := auth.NewGlobalClient(stb.UID, stb.SN, stb.MAC, stb.IP, opts...)
	if err != nil {
		global.LOG.Error("New AuthClient: " + err.Error())
		return
	}

	// 单次抓取模式（适合 OpenWrt crontab，运行完即退出释放内存）
	if global.ONCE || global.CONFIG.Static.Once {
		client.FetchChannelList()
		client.FetchChannelProg()
		_ = auth.ExportStaticFiles()
		return
	}

	initialize.InitCron()
	addSpiderCron(client)
	addDataCleanCron()
	addStaticExportCron()
	addUploadCosCron()

	// 启动时抓取一次并导出静态文件
	go func() {
		client.FetchChannelList()
		client.FetchChannelProg()
		_ = auth.ExportStaticFiles()
	}()

	if global.CONFIG.System.Addr == "" {
		global.LOG.Info("HTTP 服务已关闭（纯静态导出守护模式），等待退出信号...")
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		global.CRON.Stop()
		return
	}

	app := iris.New()
	app.Use(recover.New())
	router.InitRouters(app)
	app.ConfigureHost(configHost)
	_ = app.Run(iris.Addr(global.CONFIG.System.Addr), iris.WithoutServerError(iris.ErrServerClosed))
}

func addSpiderCron(c *auth.Client) {
	epgConfig := global.CONFIG.Epg
	var listID, progID cron.EntryID
	listID, _ = global.CRON.AddFunc("@daily", func() {
		c.FetchChannelList()
		_ = auth.ExportStaticFiles()
		logNexTime("Task: 获取频道信息列表;\t\tNextTime: ", listID)
	})
	logNexTime("Add Task: 获取频道信息列表;\t\tNextTime: ", listID)

	if epgConfig.FetchCron != "" {
		progID, _ = global.CRON.AddFunc(epgConfig.FetchCron, func() {
			c.FetchChannelProg()
			_ = auth.ExportStaticFiles()
			logNexTime("Task: 获取频道节目单列表;\t\tNextTime: ", progID)
		})
		logNexTime("Add Task: 获取频道节目单列表;\t\tNextTime: ", progID)
	}
}

func addDataCleanCron() {
	var taskId cron.EntryID
	taskId, _ = global.CRON.AddFunc("@every 2h", func() {
		auth.CleanEPGDetailsData()
		auth.CleanChannelInfoData()
		auth.CleanChannelData()
		logNexTime("Task: 清理过期数据;\t\t\tNextTime: ", taskId)
	})
	logNexTime("Add Task: 清理过期数据;\t\t\tNextTime: ", taskId)
}

func addStaticExportCron() {
	st := global.CONFIG.Static
	if !st.Enable || st.GenerateCron == "" {
		return
	}
	var taskId cron.EntryID
	taskId, _ = global.CRON.AddFunc(st.GenerateCron, func() {
		_ = auth.ExportStaticFiles()
		logNexTime("Task: 导出静态 M3U/EPG;\t\tNextTime: ", taskId)
	})
	logNexTime("Add Task: 导出静态 M3U/EPG;\t\tNextTime: ", taskId)
}

func addUploadCosCron() {
	ossConfig := global.CONFIG.OSS
	if !ossConfig.Enable || ossConfig.UploadCron == "" {
		return
	}
	var taskId0, taskId1 cron.EntryID
	taskId0, _ = global.CRON.AddFunc(ossConfig.UploadCron, func() {
		auth.GenerateAndUploadM3u()
		auth.GenerateAndUploadXmlTv()
		logNexTime("Task: 上传文件至OSS;\t\tNextTime: ", taskId0)
	})
	logNexTime("Add Task: 上传文件至OSS;\t\tNextTime: ", taskId0)

	taskId1, _ = global.CRON.AddFunc("0 25 0,12 * * *", func() {
		auth.GenerateAndUploadXmlTvDays7()
		logNexTime("Task: 上传至OSS-7D;\t\t\tNextTime: ", taskId1)
	})
	logNexTime("Add Task: 上传至OSS-7D;\t\t\tNextTime: ", taskId1)
}

func logNexTime(msg string, id cron.EntryID) {
	t := global.CRON.Entry(id).Next
	global.LOG.Info(msg + carbon.FromStdTime(t).ToString())
}

func configHost(su *iris.Supervisor) {
	su.RegisterOnShutdown(func() {
		println("Server Closed")
	})
}
