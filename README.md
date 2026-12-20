# sh-tel-iptv-spider（精简纯 Go 免 MySQL 静态文件版）

基于 [denymz/sh-tel-iptv-spider](https://github.com/denymz/sh-tel-iptv-spider) 深度重构的**零数据库、精简纯 Go 静态文件版**，专为 OpenWrt / ImmortalWrt 路由器（如 **MobiPromo CM520-79F `ipq40xx`**）打造。

## 改造与修复亮点
- **彻底移除重依赖**：移除 MySQL/GORM、Iris、MinIO/COS SDK、Beego、Viper、Zap、Resty、Carbon，仅保留 `goquery` + `otto` + `cron` + `yaml.v3`，全部改用标准库 `net/http` 与 `log/slog`，`armv7` 体积瘦身至 **~10 MB**（进 OpenWrt SquashFS 仅 **~3 MB**）。
- **零闪存磨损 & 批量拆分落盘**：状态文件自动拆分为轻量会话/频道元数据（`state.json`）与节目单数据（`state.epg.json`），EPG 抓取全程内存批处理、循环结束一次性原子落盘（避免每频道全量序列化导致的 ARMv7 CPU/GC 抖动）；输出静态订阅文件默认落在 `/tmp/iptv/`，OpenWrt 下软链 `/www/iptv -> /tmp/iptv` 供 `uhttpd` 分发，**对路由器 NAND Flash 零写入磨损**。
- **频道归一化、智能分组排序与自定义覆盖**：
  - `CanonicalName` 统一清洗中英文括号标签、`4K超高清/UHD/FHD/HD/SD/高清/标清` 后缀与 `CCTV-1`/`CCTV-5+` 命名，保留独立 `CCTV-4K`/`CCTV-8K`；按 `4K > HD > SD` 与 `MixNo` 确定性去重。
  - 内置上海电信精细自动分组（`4K` → `央视` → `卫视` → `上海本地` → `体育纪实` → `影视剧场` → `少儿动漫` → `百事通` → `空中课堂` → `其它`）与央视数字自然排序。
  - 支持 `static.overrides` 自定义改名/分组/台标/隐藏（运营商同步不覆盖）、`static.logo_url_template` 零二进制体积膨胀台标模板与 `static.skip_charge` 过滤付费台。
- **原生适配 `rtp2httpd` 满血特性与多格式分发**：
  - `iptv.m3u`：自动输出 `tvg-chno`（数字台号）、清洗字段防语法破坏、带 `?fcc=IP:PORT`（优先频道自带 FCC 地址）的直播源，以及校验 `isTs` 并带 `catchup="default" catchup-days="N" catchup-source="http://<rtp2httpd>/rtsp/...&playseek={utc:YmdHMS}-{utcend:YmdHMS}"` 的回放源（完美适配 Kodi / APTV / TiviMate）。
  - `iptv.txt`：可选输出 `分组,#genre#` 格式，兼容 TVBox 等壳子播放器。
  - `epg.xml` / `epg.xml.gz` / `epg-1d.xml` / `epg-1d.xml.gz`：紧凑 XMLTV 序列化 + Gzip 最高压缩（体积缩小 ~85–90%），内置固定东八区 `+0800`，不依赖系统 `tzdata`。
- **修复多项上游隐患**：修复 AES 分组填充越界 panic、无超时卡死、空指针崩溃、重登新旧 `JSESSIONID` 叠加、单频道异常中断全部 EPG、断网空数据覆盖现有播放列表、`-once` 模式重复认证与漏掉过期清理等问题；新增 `stb.interface`（如 `eth0.85`）+ `stb.ip: 'auto'` 动态适配电信 VLAN 85 DHCP 续租变 IP。

## 快速运行
```bash
# 一次性模式（推荐 OpenWrt crontab，自动复用有效会话、抓取、清理过期数据、导出静态文件后立即退出释放全部内存）
sh-tel-iptv-spider -c /etc/sh-tel-iptv-spider/config.yaml -once

# 常驻守护模式
sh-tel-iptv-spider -c /etc/sh-tel-iptv-spider/config.yaml
```

## 云编译与发布策略
- **仅手动触发**（`workflow_dispatch`），`CGO_ENABLED=0` 静态交叉编译 `linux-armv7` / `linux-arm64` / `linux-amd64`。
- **GitHub Releases 仅保留最新制品**，每次发布自动删除历史 Release 与 Tag。
