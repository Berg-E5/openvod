# Changelog

## v1.0.0 (2026-12-29) — General Availability (GA)

### 核心架构与高并发
- Go 模块化单体 `openvod-server` + 独立转码节点 `openvod-transcoder`（零 CGO 静态编译）
- 三端数据库原生支持：PostgreSQL 16（首选）、MySQL 8.0、SQLite 3（单二进制体验）
- 双模缓存与限流驱动（内存单机模式 / Redis 7 集群模式），内置点击量批量缓冲与 IP 滑动窗口防刷
- 可插拔全文检索：数据库检索 + Meilisearch 毫秒级中文/容错检索驱动

### 片源采集与自有媒资转码
- 完整兼容苹果CMS **JSON & XML** 采集协议，支持远端分类绑定、指纹去重、手动编辑字段锁与定时调度
- 支持采集海报本地化转存与外链 M3U8 去广告清洗代理
- 自有视频大文件分片上传、浏览器 SHA-256 秒传、S3/Cloudflare R2 SigV4 预签名直传
- FFmpeg 自动 Remux、**多清晰度自适应 ABR HLS（1080p/720p/480p Master Playlist）**、AES-128 切片加密 + 动态 Key 防盗链、雪碧图 VTT、外挂字幕（SRT 自动转 WebVTT）与 SSE 实时转码进度推送

### 双模前台、商业化与扩展生态
- 内置 Pongo2 OLED 暗夜主题（支持 `.zip` 热上传、可视化参数配置热生效、会员中心 `/user`、弹幕、影评、VIP 试看拦截与片头跳过）
- 官方 Headless Next.js 15 旗舰前台（内置 `hls.js` 播放器与筛选浏览页）
- Goja JS 安全插件沙箱（`.zip` 热上传、启停热加载、隔离 `plugin_kv` 存储、执行超时熔断、HTTP 白名单）
- VIP 卡密批量生成与原子核销、可视化广告位管理、管理员 RFC 6238 TOTP 2FA 与操作审计日志
- 完整 GitHub Actions CI + 多平台 Release 交叉编译工作流、Linux 一键安装脚本与 Caddy 自动 HTTPS 模板
