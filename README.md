# sh-tel-iptv-spider（免 MySQL 静态文件版）

基于 [denymz/sh-tel-iptv-spider](https://github.com/denymz/sh-tel-iptv-spider) 改造的**零数据库、纯 Go 静态文件版**，专为 OpenWrt / ImmortalWrt 路由器（如 **MobiPromo CM520-79F `ipq40xx`**）打造。

## 改造特性
- **完全移除 MySQL / GORM 依赖**：改用纯 Go 内存 + 原子 JSON 状态文件（默认存 `/tmp/sh-tel-iptv-spider/state.json`，不损耗路由器闪存），`CGO_ENABLED=0` 零依赖跨平台静态编译。
- **直接输出静态订阅文件**：原子写入到 `static.output_dir`（默认 `/www/iptv/`，直接复用 OpenWrt 自带 `uhttpd` 提供局域网访问）：
  - `iptv.m3u`：自动生成适配 **`rtp2httpd`** 的直播地址（自动带 `?fcc=IP:PORT` 快速换台）与回放地址（`catchup="default" catchup-source="http://<rtp2httpd>/rtsp/...&playseek={utc:YmdHMS}-{utcend:YmdHMS}"`）。
  - `epg.xml`：完整回看 EPG（默认 7 天）。
  - `epg-1d.xml`：轻量 1 天 EPG。
- **双运行模式**：
  - **一次性模式（推荐路由器 `crontab`）**：`sh-tel-iptv-spider -c /etc/sh-tel-iptv-spider/config.yaml -once`，抓完并导出静态文件后立即退出，平时 **0 内存占用**。
  - **守护进程模式**：按 `cron` 定时刷新频道、EPG 并导出静态文件（`system.addr: ''` 时不启 HTTP 服务）。

## 云编译与产物
- GitHub Actions 仅手动触发（`workflow_dispatch`），每次发布自动清理旧 Release，**仅保留最新制品**。
- 编译产物：
  - `sh-tel-iptv-spider-linux-armv7`（适配 CM520-79F `ipq40xx`）
  - `sh-tel-iptv-spider-linux-arm64`（适配 AX6000 / 斐讯 N1）
  - `sh-tel-iptv-spider-linux-amd64`（适配 x86_64 软路由/Linux）
