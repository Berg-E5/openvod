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

| 维度 | 传统 PHP 影视 CMS | OpenVOD CMS (v1.0) |
| :--- | :--- | :--- |
| **部署与资源占用** | 依赖 PHP-FPM + Nginx + 扩展配置 | **无 CGO 单二进制**（内嵌 Vue 3 管理后台）或 Docker Compose 一键编排，2C2G 轻松高并发 |
| **剧集数据模型** | 超长字符串拼接（`第1集$url#第2集$url`） | **23 张规范化表**：独立剧集表支持单集 VIP、试看秒数、片头跳过、多字幕轨与精准增量更新 |
| **视频源模式** | 偏重外链采集 | **双源统一引擎**：原生兼容 MacCMS JSON/XML 采集 + 自有片源直传/FFmpeg ABR 加密切片托管 |
| **前台渲染生态** | 仅传统服务端模板 | **双模前台**：内置 Pongo2 SSR 主题（免编译 `.zip` 热换肤、极致 SEO）+ 官方 Headless Next.js 15 前台 |
| **插件与后台安全** | 装盗版插件易留 Webshell、默认后台路径易扫爆 | **Goja JS 隔离沙箱**（域名白名单 + 超时熔断 + 独立 KV）+ 生产模式无默认密码 + 随机后台路径 + 2FA |

---

## 核心功能全景

### 1. 双模前台渲染与 OLED 影院体验
- **内置 Pongo2 SSR 模板引擎（站长主力模式）**：零编译上传 `.zip` 主题包热安装、不停机热切换；基于 `theme.json` 自动生成后台可视化外观配置表单并实时生效。
- **官方 OLED 暗夜默认主题 (`themes/default`)**：首页轮播推荐、分类多维筛选条（类型 / 地区 / 年份 / 排序）与分页、影片详情（演职员、标签、一键追剧收藏、相关推荐、影评打分）、Artplayer 播放页（多画质切换、实时弹幕收发、片头跳过、外挂字幕、断点续播、下一集自动连播、VIP 试看倒计时拦截）。
- **会员中心 (`/user`)**：内置登录/注册弹窗、跨端观影续播历史、我的追剧收藏夹、VIP 会员/积分卡密在线兑换。
- **Headless Next.js 15 旗舰前台 (`apps/web-next`)**：内置 `hls.js` 播放器、弹幕发送条与全站搜索筛选页 `/browse`，与内置 SSR 共享同一套 `/api/v1/public/*` ViewModel 契约。

### 2. MacCMS 智能采集引擎（JSON & XML）
- 原生兼容全网苹果CMS **JSON 与 XML** 标准接口规范（`?ac=list`、`?ac=detail`）。
- 支持后台一键拉取远端分类并可视化绑定本地分类，未绑定分类自动跳过。
- **多级指纹去重与多线路自动聚合**：自动清理标题噪声词，按标准化片名 + 年份 + 分类合并同一影片的多条播放线路。
- **人工精修字段锁 (`locked_fields`)**：后台手工修改过的海报、简介、备注自动加锁，后续定时采集绝不覆盖。
- **海报本地化转存 & 外链 M3U8 去广告清洗代理**：内置 SSRF 安全校验的海报转存器与 `#EXT-X-DISCONTINUITY` 切片广告清洗代理。
- 内置定时增量调度器（支持 `@hourly`、`@daily`、`@every 30m`）与实时采集日志/取消任务。

### 3. 自有片源托管与 FFmpeg ABR 加密切片流水线
- **浏览器端 SHA-256 秒传 + 5MB 分片上传 + S3/R2 预签名直传**：零依赖实现 AWS SigV4 存储驱动，通吃本地磁盘、Cloudflare R2、MinIO、AWS S3、阿里云 OSS 与腾讯云 COS。
- **智能转码与多清晰度 ABR**：
  - `auto_remux`：检测 H.264/AAC 合规流自动走 `-c copy` 秒级无损切片，几乎不占 CPU。
  - `abr_multi` / `abr_1080p` / `abr_720p`：一次产出多档清晰度 + RFC 8216 `#EXT-X-STREAM-INF` Master Playlist，支持播放器动态切换画质。
  - 支持 NVIDIA `NVENC`、Intel `QSV`、`VAAPI` 硬件加速，且可单独横向扩展 `openvod-transcoder` 独立转码节点。
- **HLS AES-128 动态加密与防盗链**：主密钥 AES-256-GCM 密文存储切片密钥；动态重写主/子播放清单并签发短期过期 HMAC 签名；未签名 `.ts` 分片与清单强制 `403` 拦截。
- **自动封面截帧、预览雪碧图 (Sprite WebVTT) 与外挂字幕**：上传 `.srt` 字幕自动转换为 WebVTT 并挂载到剧集；通过 **SSE** 实时向后台推送 FFmpeg 转码进度条。

### 4. 商业化闭环、插件生态与企业级安全
- **商业化模块**：VIP 专享剧集鉴权、自定义免费试看秒数拦截、VIP/积分卡密批量生成与数据库事务原子核销、可视化广告位管理（首页/详情页/播放器上方）。
- **Goja JS 安全插件沙箱**：支持后台上传 `.zip` 插件包、不停机启停热加载、在线 JSON 配置编辑；注入受限 `openvod` 沙箱对象（`on` Hook、`config`、`kv` 隔离存储、`http` 域名白名单、`log`），死循环脚本超时强制中断。
- **高并发与安全防线**：
  - 三端数据库原生支持：**PostgreSQL 16（首选）**、**MySQL 8.0**、**SQLite 3（单机零依赖）**。
  - **内存 / Redis 7 双模引擎**：支持分布式点击量批量缓冲与 IP 滑动窗口防刷限流。
  - **可插拔 Meilisearch 全文检索**：大库一键接入毫秒级中文容错检索。
  - **安全加固**：生产模式不预置默认密码（强制通过 Web 安装向导初始化）、随机隐藏后台入口、管理员 **RFC 6238 TOTP 2FA 双因素认证**、Refresh Token、安全响应头与管理员操作审计日志。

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

自动拉起 **PostgreSQL 16 + Redis 7 + OpenVOD 主服务（production 模式）+ 独立 Transcoder Worker**，并自动生成随机高强度数据库密码、JWT 密钥、防盗链签名密钥与随机隐藏后台入口：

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
│   ├── domain/                 # 23 张核心表跨方言 GORM 模型
│   ├── httpapi/                # Chi 路由网关、SSE 进度推送与防盗链中间件
│   ├── infra/                  # 数据库(PG/MySQL/SQLite)、缓存(Memory/Redis)、存储(Local/S3)、安全(JWT/TOTP/SSRF/限流)
│   ├── modules/                # 领域模块: catalog / playback / collector / media / identity / community / commerce / search
│   ├── plugin/                 # Goja JS 隔离沙箱插件运行时与 ZIP 安装器
│   └── theme/                  # Pongo2 SSR 模板引擎、热切换与 ZIP 安装器
├── apps/
│   ├── admin/                  # Vue 3 + TypeScript + Vite 管理控制台
│   └── web-next/               # Headless Next.js 15 + hls.js 官方旗舰前台
├── themes/default/             # 官方 OLED 暗夜默认主题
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
