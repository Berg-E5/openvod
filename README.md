# OpenVOD CMS

<p align="center">
  <strong>现代化开源影视内容管理系统（Go + Vue 3 + Next.js + PostgreSQL / MySQL / SQLite + Redis）</strong>
</p>

<p align="center">
  <a href="https://github.com/Berg-E5/openvod/actions/workflows/ci.yml"><img src="https://github.com/Berg-E5/openvod/actions/workflows/ci.yml/badge.svg" alt="CI Status" /></a>
  <a href="https://github.com/Berg-E5/openvod/releases"><img src="https://img.shields.io/github/v/release/Berg-E5/openvod?color=E11D48" alt="Latest Release" /></a>
  <img src="https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white" alt="Go 1.25+" />
  <img src="https://img.shields.io/badge/Vue-3-4FC08D?logo=vue.js&logoColor=white" alt="Vue 3" />
  <img src="https://img.shields.io/badge/Next.js-15-000000?logo=next.js&logoColor=white" alt="Next.js 15" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License" /></a>
</p>

---

## 项目简介

**OpenVOD CMS** 是一套面向站长与开发者群体的**现代化通用开源影视点播管理系统**。

传统影视 CMS（如苹果CMS v10 等 PHP 程序）虽然在建站门槛与采集生态上非常成功，但长期面临四大工程痛点：**剧集以超长拼接字符串存储难以扩展、难以无缝托管自有视频与 FFmpeg 转码切片、默认后台/盗版主题插件安全风险高、大库高并发下数据库检索易成瓶颈**。

OpenVOD 从零采用 **Go 模块化单体 + 独立转码 Worker** 架构重新设计，保留“一键部署、免编译热换肤、兼容 MacCMS 采集生态”的站长友好体验，同时补齐现代流媒体系统所需的 **多清晰度 ABR HLS、AES-128 动态加密防盗链、Goja JS 安全插件沙箱、Redis 高并发限流缓冲、Meilisearch 全文检索与 VIP 卡密商业闭环**。

### 与传统影视 CMS 核心对比

| 维度 | 传统 PHP 影视 CMS | OpenVOD CMS (v2.0) |
| :--- | :--- | :--- |
| **管理后台与架构体验** | 传统 iframe 多框架界面，视觉陈旧 | **现代清爽浅色中后台（类 Arco / Naive UI，支持深浅切换）**：顶部 6 大一级域 + 可折叠二级栏 + 右侧滑出抽屉 + `Ctrl+K` 命令面板 + Hash 路由 + 按需懒加载 + **多管理员 RBAC (`super_admin`/`editor`)** |
| **部署与资源占用** | 依赖 PHP-FPM + Nginx + 扩展配置 | **无 CGO 单二进制**（内嵌 Vue 3 管理后台）或 Docker Compose 一键编排，2C2G 轻松高并发 |
| **分类与会员权限模型** | 二级树形分类、分分类权限、多周期积分升级 | **完整对齐并超越**：父子二级分类树（实时片数统计 + 行内快编 + 数据转移 + 可视化筛选词/独立SEO/模板/外链跳转）+ 完整会员管理 + **4 周期积分升级** + **分分类 5 维权限矩阵 (`list/detail/play/down/trysee`)** + 积分账本 |
| **采集与片库治理** | 接口连通测试、资源库一键绑类、批量文本剧集、数据替换、模板编辑 | **全面对齐并超越**：**一体化资源库工作台**（一键同步缺失分类并绑定 + 一键全源采当天 + 2秒实时进度条 + 可视化定时预设）、**双模剧集编辑器（批量文本 `第01集$URL` ↔ 表格精修 + 校正集号/倒序/去前缀）**、**影片回收站**、**按条件全库批处理**、**全库数据批量替换急救箱**、**播放线路批量运维**、**跨主题全局站点设置**与 **模板文件在线热编辑** |
| **前台体验、UGC 与 SEO** | 排行榜、资讯、明星、求片、审核、SEO 模板 | **影院级深度交互**：二级分类联动筛选、剧照毛玻璃详情页、多线路 Tab + 正倒序选集、线路温馨提示条、搜索联想、**日/周/月滚清排行榜 `/rank`**、明星档案库 `/actors`、资讯 `/news`、求片 `/gbook`、**WebSocket 一起看 `/party`**、UGC 先审后发 + 敏感词打码 + 全站维护模式、**动态 SEO 变量模板** |
| **插件与后台安全** | 装盗版插件易留 Webshell、默认后台路径易扫爆 | **Goja JS 隔离沙箱 + 官方插件商店**（权限分级 + 域名白名单 + 超时熔断）+ 6 大业务域分组后台 + 生产无默认密码 + 随机后台路径 + 2FA |

---

## 核心功能全景

### 1. 双模前台渲染与 OLED 影院体验
- **内置 Pongo2 SSR 模板引擎（站长主力模式）**：零编译上传 `.zip` 主题包热安装、不停机热切换；基于 `theme.json` 自动生成后台可视化外观配置表单并实时生效。
- **5 套内置官方 SSR 主题零重启热换肤**：
  1. **Cinema Dark (`themes/default`)**：经典 OLED 暗夜影院默认主题；
  2. **Aurora Light (`themes/aurora-light`)**：清爽浅色现代杂志影院主题；
  3. **StreamX 巨幕流媒体 (`themes/netflix-stream`)**：曜石黑全幅巨幕推荐位 + 巨号镂空 TOP 10 热播榜 + 横向滑动流媒体轨道；
  4. **Sakura 樱花二次元追番 (`themes/anime-sakura`)**：浅樱粉晴空蓝二次元视觉 + 顶部追番公告条 + 左推荐右热播双栏首屏 + 圆角快捷磁贴；
  5. **Classic 经典影视门户 (`themes/classic-portal`)**：高密度经典中文门户双层居中搜索顶栏 + 频道左图右榜双栏信息流。
  全部内置主题均自带 **主题隔离缓存防冲突 (`?theme=...`)**、**PWA 渐进式安装与移动端底部 App 导航栏**、**缺图 SVG 优雅兜底**及 **登录/注册/邮箱找回密码** 闭环。
- **会员中心 (`/user`)**：内置登录/注册/邮箱找回密码弹窗、跨端观影续播历史、我的追剧收藏夹、VIP 会员/积分卡密在线兑换与多周期积分升级。
- **Headless Next.js 15 旗舰前台 (`apps/web-next`)**：完整覆盖首页、片库筛选 `/browse`、完整交互详情页 `/video/[slug]`（收藏/顶踩/多线路/网盘下载/影评/推荐）、多线路防故障切线播放器 `/play/[episodeId]`、排行榜 `/rank`、追番表 `/schedule`、专题 `/topics`、明星库 `/actors`、资讯 `/news`、求片 `/gbook` 与会员中心 `/user` 全量 14 个页面，与 Go SSR 共享同一套 `/api/v1/public/*` 契约。

### 2. MacCMS 级智能采集引擎（JSON / XML + 治理规则 + 火车头推送）
- 原生兼容全网苹果CMS **JSON 与 XML** 标准接口规范（`?ac=list`、`?ac=detail`），支持远端分类可视化绑定与**断点续采 (`start_page` / `last_cursor`)**。
- **采集治理与内容净化**：过滤词黑名单（拦截预告片/花絮/垃圾片）、文本广告替换规则（`旧词=新词` 自动剥离水印和赌博域名）、二次更新白名单（保护人工精修海报与简介）、冷启动随机初始点击量、入库状态选择（直接发布/草稿审核）以及**网盘/磁力下载地址自动同步**。
- **火车头 (Locoy) / Python 爬虫外部推送入库**：内置密钥保护的 `POST /api/v1/public/collect/push` 接口，同时兼容 JSON 与表单格式。
- **多级指纹去重、人工精修字段锁 (`locked_fields`)、海报本地化转存 & 外链 M3U8 去广告清洗代理**。

### 3. 自有片源托管与 FFmpeg ABR 加密切片流水线
- **浏览器端 SHA-256 秒传 + 5MB 分片上传 + S3/R2 预签名直传**：零依赖实现 AWS SigV4 存储驱动，通吃本地磁盘、Cloudflare R2、MinIO、AWS S3、阿里云 OSS 与腾讯云 COS。
- **智能转码与多清晰度 ABR**：
  - `auto_remux`：检测 H.264/AAC 合规流自动走 `-c copy` 秒级无损切片，几乎不占 CPU。
  - `abr_multi` / `abr_1080p` / `abr_720p`：一次产出多档清晰度 + RFC 8216 `#EXT-X-STREAM-INF` Master Playlist，支持播放器动态切换画质。
  - 支持 NVIDIA `NVENC`、Intel `QSV`、`VAAPI` 硬件加速，且可单独横向扩展 `openvod-transcoder` 独立转码节点。
- **HLS AES-128 动态加密与防盗链**：主密钥 AES-256-GCM 密文存储切片密钥；动态重写主/子播放清单并签发短期过期 HMAC 签名；未签名 `.ts` 分片与清单强制 `403` 拦截。
- **自动封面截帧、预览雪碧图 (Sprite WebVTT) 与外挂字幕**：上传 `.srt` 字幕自动转换为 WebVTT 并挂载到剧集；通过 **SSE** 实时向后台推送 FFmpeg 转码进度条。

### 4. 官方插件应用商店 (Plugin Marketplace) — v1.1 新增
OpenVOD 内置基于 Goja JS 沙箱权限模型的**官方应用商店**，保持核心极简的同时按需一键安装扩展能力：
- **TVBox / 影视仓兼容源接口 (`tvbox-source`)**：一键安装即暴露 `/ext/tvbox-source/vod` 标准接口，支持 TVBox、影视仓、CatVod 客户端订阅及 Access Token 防盗链。
- **苹果CMS v10 一键无损迁移器 (`maccms-v10-migrator`)**：支持直连旧站 MySQL 或导入离线 JSON 快照，自动拆分 `$$$/#/$` 为规范化多线路剧集表并支持 Dry-Run 演练预览。
- **IndexNow / Bing SEO 自动推送 (`seo-indexnow-push`)**：影片发布自动提交搜索引擎加速收录。
- **运维告警推送 (`webhook-notifier`)**：监听死链巡检、订单收款、转码完成事件，实时推送至 Telegram / 飞书 / 钉钉群机器人。

### 5. 站长效率、SEO 内容矩阵与全链路商业化
- **站长运维与容灾**：影片列表**批量操作**（批量上下架/改分类/推荐/全集 VIP/随机点击量/删除）、**多解析接口备用切换**、**播放页一键报错反馈工单**、**网盘/磁力资源下载区**（夸克/百度/阿里/磁力 + 提取码一键复制）、**TMDB 中文一键刮削**与 **8 协程并发死链巡检**。
- **SEO 与高留存内容矩阵**：独立**影视资讯 / 解说文章 (`/news`)**、**明星 / 导演作品聚合库 (`/actors`)**、**公开求片留言板 (`/gbook`)**、**WebSocket 一起看放映厅 (`/party/{code}`)**、**追番周更日历 (`/schedule`)**、**编辑精选专题 (`/topics`)**、**页脚友情链接**、**首页防失联弹窗公告**，以及 `/robots.txt`、5000 条/片分片 `/sitemap.xml` 与 Schema.org `Movie`/`TVSeries`/`NewsArticle` JSON-LD。
- **商业化与裂变闭环**：在线订单系统（支持易支付 MD5 校验、Stripe HMAC-SHA256 Webhook 及后台确认）、**单部付费点播 (TVOD)**、VIP 试看拦截、卡密批量生成与原子核销、可视化广告位、**每日连签积分阶梯奖励**与**邀请好友裂变送 VIP**。
- **高并发、可观测性与安全防线**：PostgreSQL 16 / MySQL 8 / SQLite 3 三端原生支持（39 张规范化表，6 套升级迁移脚本）、全站智能 Gzip 压缩、Epoch 版本化热点缓存（自动写失效 + 一键清理）、**标准 Prometheus `/metrics` 监控端点与工作台实时运行指标**、**SMTP 邮件发信服务（注册邮箱验证与找回密码）**、内存 / Redis 7 双模限流、**一键 JSON/SQLite 备份导出与在线 JSON 恢复闭环**、多管理员 RBAC 分权、播放故障自动切线、UGC 先审后发与维护模式、管理员 **RFC 6238 TOTP 2FA**、操作审计日志与 **非 root 多架构 GHCR 容器镜像 (`ghcr.io/berg-e5/openvod`)**。

---

## 系统架构概览

```mermaid
flowchart TD
    User["访客 / 会员 / 站长"] --> Edge["Caddy / Nginx / CDN (HTTPS & 静态缓存)"]
    Edge --> GoSSR["Go 内置 Pongo2 SSR 前台"]
    Edge --> NextWeb["Headless Next.js 15 前台 (可选)"]
    Edge --> VueAdmin["内嵌 Vue 3 管理后台 (embed.FS)"]

    subgraph Core ["OpenVOD 核心服务 (Go 单二进制)"]
        API["Chi 路由 + 安全头 + IP 限流 + JWT/RBAC"]
        Catalog["片库 / 筛选 / 点击缓冲 / Meilisearch 同步"]
        Playback["统一播放调度 / VIP 试看 / 防盗链签名 / M3U8 去广告"]
        Collector["MacCMS JSON/XML 采集 / 去重 / 字段锁 / 海报转存"]
        Media["分片上传 / SHA256 秒传 / SSE 进度 / 动态 HLS 密钥"]
        Commerce["VIP 卡密 / 广告位 / 弹幕 / 影评 / 续播收藏"]
        Ext["Goja JS 插件沙箱 + Pongo2 主题热切换"]
    end

    GoSSR --> Core
    NextWeb --> API
    VueAdmin --> API

    Core --> DB["PostgreSQL 16 / MySQL 8 / SQLite 3"]
    Core --> Cache["Redis 7 / 内存双模缓存与限流"]
    Core --> Storage["本地磁盘 / Cloudflare R2 / S3 / OSS"]
    Media --> Worker["FFmpeg 转码 Worker (内嵌或独立 GPU/CPU 节点)"]
    Worker --> Storage
```

完整架构拆解见：[docs/architecture.md](docs/architecture.md)

---

## 快速部署指南

### 方式一：Linux 生产环境一键部署（推荐）

自动拉取官方多架构镜像（`ghcr.io/berg-e5/openvod:latest`，支持 `linux/amd64` 与 `linux/arm64`，低配服务器免本地编译）并拉起 **PostgreSQL 16 + Redis 7 + OpenVOD 主服务（production 模式）+ 独立 Transcoder Worker**，同时自动生成随机高强度数据库密码、JWT 密钥、防盗链签名密钥与随机隐藏后台入口：

```bash
git clone https://github.com/Berg-E5/openvod.git
cd openvod
bash deploy/install.sh
```

> 生产模式默认**不创建任何默认管理员密码**。部署完成后，请打开脚本输出的隐藏后台入口（如 `http://你的IP:8080/panel-xxxx/`）完成 2 分钟 **Web 安装向导**，自行设置管理员账号密码，并建议在后台「安全与审计」中开启 **2FA 双因素认证**。

如需开启 **Caddy 自动 HTTPS** 或 **Meilisearch 全文检索**（先将 `deploy/caddy/Caddyfile` 中的 `:80` 替换为你的域名）：

```bash
docker compose --env-file .env -f deploy/docker-compose.yml --profile https --profile search up -d
```

### 方式二：单二进制极速体验（Windows / Linux / macOS）

前往 [GitHub Releases](https://github.com/Berg-E5/openvod/releases) 下载对应平台压缩包解压：

```bash
cp config.example.yaml config.yaml
./openvod-server -config config.yaml
# Windows PowerShell:
# Copy-Item config.example.yaml config.yaml
# .\openvod-server.exe -config config.yaml
```

默认以 `development` 模式使用纯 Go 无 CGO 的 **SQLite** 零依赖启动，自动初始化演示分类与开源测试片：
- **影院前台**：`http://localhost:8080/`
- **会员中心**：`http://localhost:8080/user`
- **管理后台**：`http://localhost:8080/panel-openvod/`（仅开发模式默认账号：`admin` / `openvod123`）

### 方式三：源码本地开发与构建

> 环境要求：Go 1.25+、Node.js 20+、FFmpeg（如需本地测试自有片源切片转码）

```bash
git clone https://github.com/Berg-E5/openvod.git
cd openvod

# 1. 启动 Go 后端（已自带预构建的内嵌后台，可直接跑）
cp config.example.yaml config.yaml
go test ./...
go run ./cmd/server -config config.yaml

# 2. 二次开发 Vue 3 管理后台（可选）
cd apps/admin && npm install && npm run dev
# 构建并重新嵌入 Go 二进制：npm run build

# 3. 启动 Headless Next.js 15 前台（可选）
cd apps/web-next && npm install && npm run dev
```

---

## 核心环境变量配置

支持通过 `config.yaml` 或环境变量覆盖（适用于 Docker / Kubernetes 部署）：

| 环境变量 | 说明 | 示例值 |
| :--- | :--- | :--- |
| `OPENVOD_ENV` | 运行模式（`production` 强制走安装向导，无默认密码） | `production` |
| `OPENVOD_LISTEN_ADDR` | HTTP 监听地址 | `:8080` |
| `OPENVOD_BASE_URL` | 站点对外完整域名（用于签名 HLS 播放清单与 Key 地址） | `https://vod.example.com` |
| `OPENVOD_ADMIN_PATH` | 自定义随机隐藏管理后台路径 | `/panel-a8f3c1` |
| `OPENVOD_DB_DRIVER` | 数据库驱动：`postgres` / `mysql` / `sqlite` | `postgres` |
| `OPENVOD_DB_DSN` | 数据库连接串 | `host=postgres user=openvod ...` |
| `OPENVOD_REDIS_ADDR` | 启用 Redis 集群缓存、点击缓冲与分布式限流 | `redis:6379` |
| `OPENVOD_MEILI_HOST` | 启用 Meilisearch 全文检索引擎 | `http://meilisearch:7700` |
| `OPENVOD_JWT_SECRET` | JWT 签发密钥（生产务必 32+ 位随机串） | `<random-hex-64>` |
| `OPENVOD_PLAY_SIGN_SECRET` | HLS 防盗链签名与 AES-128 密钥加密主密钥 | `<random-hex-64>` |

---

## 仓库目录结构

```text
openvod/
├── cmd/
│   ├── server/                 # 主服务入口 (API + Pongo2 SSR + 内嵌后台 + 安装向导)
│   └── transcoder/             # 独立 FFmpeg 转码切片 Worker 节点
├── internal/
│   ├── config/                 # YAML + 环境变量配置加载
│   ├── domain/                 # 39 张核心表跨方言 GORM 模型
│   ├── httpapi/                # Chi 路由网关、SEO、插件扩展路由与 SSE/WebSocket
│   ├── infra/                  # 数据库(PG/MySQL/SQLite)、缓存(Memory/Redis)、存储(Local/S3)、安全(JWT/TOTP/SSRF/限流)
│   ├── modules/                # 领域模块: catalog / playback / collector / media / scraper / seo / healthcheck / migrator / watchparty / identity / community / commerce / search
│   ├── plugin/                 # Goja JS 隔离沙箱插件运行时、HostBridges 与官方商店安装器
│   └── theme/                  # Pongo2 SSR 模板引擎、热切换与 ZIP 安装器
├── apps/
│   ├── admin/                  # Vue 3 + TypeScript + Vite 管理控制台（含应用商店与迁移向导）
│   └── web-next/               # Headless Next.js 15 + hls.js 官方旗舰前台
├── store/                      # 官方插件应用商店目录（registry.json + tvbox-source / maccms-v10-migrator 等）
├── themes/default/             # 官方 OLED 暗夜默认主题（含一起看 / 追番表 / 专题 / 成长中心）
├── plugins/example-seo-push/   # Goja 插件开发示例
├── migrations/                 # PostgreSQL / MySQL 8 / SQLite 三端 SQL DDL 脚本
├── deploy/                     # Dockerfile、Docker Compose、Caddyfile 与 Linux 一键安装脚本
└── docs/                       # 架构、数据库、API 契约、主题与插件开发文档
```

---

## 开发文档与索引

- 系统架构全景：[docs/architecture.md](docs/architecture.md)
- 数据库设计与三端 DDL 规范：[docs/database-schema.md](docs/database-schema.md)
- REST API 与 Goja SDK 契约：[docs/api-contract.md](docs/api-contract.md)
- 主题开发手册（Pongo2）：[docs/theme-dev-guide.md](docs/theme-dev-guide.md)
- 插件开发手册（Goja JS 沙箱）：[docs/plugin-dev-guide.md](docs/plugin-dev-guide.md)
- 版本更新日志：[CHANGELOG.md](CHANGELOG.md)

---

## 合规与开源声明

- 本项目为通用开源视频内容管理系统框架，内置演示数据仅采用 Blender 基金会开源合法测试片源。请使用者严格遵守所在国家与地区的法律法规，仅用于合法授权的音视频内容托管、教育、企业内训、私有媒体库或合规内容站点建设。
- 本项目基于 [MIT License](LICENSE) 开源，欢迎提交 Issue、PR、主题与插件共建生态。
