# sh-tel-iptv-spider（精简纯 Go 免 MySQL 静态文件版）

基于 [denymz/sh-tel-iptv-spider](https://github.com/denymz/sh-tel-iptv-spider) 深度重构的**零数据库、精简纯 Go 静态文件版**，专为 OpenWrt / ImmortalWrt 路由器（如 **MobiPromo CM520-79F `ipq40xx`**）打造。

## 改造与修复亮点
- **彻底移除重依赖**：移除 MySQL/GORM、Iris、MinIO/COS SDK、Beego、Viper、Zap、Resty、Carbon，仅保留 `goquery` + `otto` + `cron` + `yaml.v3`，全部改用标准库 `net/http` 与 `log/slog`，`armv7` 体积瘦身至 **~10 MB**（进 OpenWrt SquashFS 仅 **~3 MB**）。
- **零闪存磨损设计**：状态文件（`/tmp/sh-tel-iptv-spider/state.json`）与输出的静态订阅文件（`/tmp/iptv/`）默认全部落在 `/tmp` 内存盘，OpenWrt 下通过 `/www/iptv -> /tmp/iptv` 软链直接供 `uhttpd` 分发，**对路由器 NAND Flash 零写入磨损**。
- **原生适配 `rtp2httpd` 满血特性**：
  - `iptv.m3u`：自动生成带 `?fcc=IP:PORT`（优先频道自带 FCC 地址）的直播源，以及带 `catchup="default" catchup-source="http://<rtp2httpd>/rtsp/...&playseek={utc:YmdHMS}-{utcend:YmdHMS}"` 的回放源（完美适配 Kodi / APTV / TiviMate）。
  - `epg.xml` / `epg-1d.xml`：紧凑 XMLTV 序列化，内置固定东八区 `+0800`，不依赖系统 `tzdata`。
- **修复多项上游隐患**：修复 AES 分组填充越界 panic、无超时卡死、空指针崩溃、重登新旧 `JSESSIONID` 叠加、单频道异常中断全部 EPG、断网空数据覆盖现有播放列表等问题；新增 `stb.interface`（如 `eth0.85`）+ `stb.ip: 'auto'` 动态适配电信 VLAN 85 DHCP 续租变 IP。

## 快速运行
```bash
# 一次性模式（推荐 OpenWrt crontab，执行完即退出释放全部内存）
sh-tel-iptv-spider -c /etc/sh-tel-iptv-spider/config.yaml -once

# 常驻守护模式
sh-tel-iptv-spider -c /etc/sh-tel-iptv-spider/config.yaml
```

## 云编译与发布策略
- **仅手动触发**（`workflow_dispatch`），`CGO_ENABLED=0` 静态交叉编译 `linux-armv7` / `linux-arm64` / `linux-amd64`。
- **GitHub Releases 仅保留最新制品**，每次发布自动删除历史 Release 与 Tag。
