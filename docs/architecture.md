# 通用开源影视 CMS 系统架构设计方案

> **目标定位**：面向站长与开发者群体的现代化开源影视 CMS。在保留传统影视 CMS（如 MacCMS）“一键部署、采集生态丰富、主题易切换”核心优势的基础上，彻底重构底层数据模型、视频转码托管能力、安全性与可扩展架构。

---

## 1. 设计理念与核心破局点

传统影视 CMS（以苹果CMS v10 为代表）虽市占率高，但在现代工程与实际运营中存在四大结构性痛点。本系统从零设计时优先解决以下问题：

| 传统影视 CMS 痛点 | 本系统架构解法 |
| :--- | :--- |
| **剧集数据以超长拼接字符串存储**（如 `第1集$url#第2集$url`），更新慢、无法挂载单集属性（画质/字幕/试看/跳过片头） | **规范化片源与剧集模型**，统一抽象外部采集链接与自有转码媒资，支持单集精细化控制与增量更新 |
| **重耦合单体架构**，只适合挂外链，难以无缝接入自有视频上传、FFmpeg 切片与对象存储分发 | **双片源统一引擎**：内置大文件分片直传 + 独立 Go/FFmpeg 转码 Worker + 多云对象存储（S3/R2/OSS/本地） |
| **现代前后端分离 vs 站长一键换主题的矛盾**：纯 Next.js 难以让不懂编译的站长热切换主题 | **双模前端架构**：后台内嵌 Vue 3 SPA；前台同时支持 **Go 内置 SSR 模板主题（免编译热切换）** 与 **Headless Next.js 旗舰前台** |
| **安全与生态隐患**：默认后台易扫爆、装盗版模板/插件易被植入 Webshell、模糊搜索拖垮数据库 | **安全沙箱与性能分级**：随机后台入口、禁用模板代码执行、WASM/JS 沙箱插件、Redis 计数缓冲 + 可插拔全文搜索 |

---

## 2. 系统总体架构

采用 **Modular Monolith（模块化单体）+ 可选独立 Worker** 架构：小站点可单机单二进制/Docker 一键跑通，大站点可按模块无痛水平扩展。

```mermaid
flowchart TD
    Client["用户端 (PC / Mobile / App / 小程序)"] --> Edge["边缘与接入层 (CDN / Caddy / Nginx / WAF)"]
    AdminUser["站长 / 运营人员"] --> Edge

    subgraph Presentation ["展现层 (双模前台 + 内嵌后台)"]
        GoSSR["Go 内置 SSR 模板引擎 (免编译热切换主题 / 极致SEO)"]
        NextWeb["Headless Next.js 前台 (可选独立部署 / ISR / 旗舰体验)"]
        VueAdmin["Vue 3 管理后台 (embed.FS 打包进主程序)"]
    end

    Edge --> GoSSR
    Edge --> NextWeb
    Edge --> VueAdmin
    Edge -.->|"HLS 切片 / 海报图片直出"| ObjStore

    subgraph CoreApp ["核心服务层 (Go Modular Monolith)"]
        Gateway["API 网关与安全中间件 (JWT / RBAC / 限流 / 防盗链签名)"]
        ContentMod["内容与检索模块 (影片 / 分类 / 专题 / 筛选 / 搜索)"]
        PlayMod["统一播放调度模块 (线路路由 / 解析器 / 弹幕 / 历史)"]
        CollectMod["智能采集引擎 (MacCMS协议兼容 / 指纹去重 / 图片转存)"]
        MediaMod["自有媒资管理 (分片直传签名 / 资产元数据 / AES密钥发放)"]
        OpsMod["用户与运营模块 (会员 / 卡密 / 广告位 / 评论留言)"]
        ExtKernel["扩展内核 (Hook 事件总线 / 插件沙箱 / 主题配置引擎)"]
    end

    GoSSR --> ContentMod
    NextWeb --> Gateway
    VueAdmin --> Gateway
    Gateway --> ContentMod
    Gateway --> PlayMod
    Gateway --> CollectMod
    Gateway --> MediaMod
    Gateway --> OpsMod
    CoreApp <--> ExtKernel

    subgraph AsyncLayer ["异步任务层 (Redis Asynq / 内存队列降级)"]
        QCollect["采集与图片转存 Worker"]
        QTranscode["独立 FFmpeg 转码切片 Worker (支持多机/GPU扩展)"]
    end

    CollectMod --> QCollect
    MediaMod --> QTranscode

    subgraph StorageLayer ["存储与基础设施层"]
        DB["PostgreSQL (首选) / MySQL 8"]
        Cache["Redis (缓存 / 队列 / 浏览量缓冲 / 分布式锁)"]
        Search["内置 FTS (默认) / Meilisearch (可选大站增强)"]
        ObjStore["存储抽象层 (本地磁盘 / S3 / Cloudflare R2 / OSS)"]
    end

    CoreApp --> DB
    CoreApp --> Cache
    CoreApp --> Search
    CoreApp --> ObjStore
    QCollect --> DB
    QCollect --> ObjStore
    QTranscode --> ObjStore
    QTranscode --> DB
```

---

## 3. 核心技术选型

| 层次 | 推荐技术栈 | 选型理由与降级兼容策略 |
| :--- | :--- | :--- |
| **后端语言与框架** | **Go 1.23+** + `Chi` 或 `Fiber/Gin` + `Wire/Fx` | 单二进制编译部署、高并发低内存（2C2G VPS 可稳跑高流量）、原生并发极适合采集与任务调度 |
| **ORM 与数据库驱动** | `GORM`（或 `Ent`）+ `goose` 迁移工具 | 首选 **PostgreSQL 16**（原生数组、JSONB、`pg_trgm` 检索表现优异），通过抽象层兼容 **MySQL 8.0**（及单机体验模式下的 **SQLite**） |
| **缓存与异步队列** | **Redis 7** + `hibiken/asynq` | `Asynq` 自带任务重试、定时 Cron、优先级队列与监控；小站支持配置降级为纯内存缓存（`otter`）+ 内存队列 |
| **管理后台前端** | **Vue 3** + TypeScript + Vite + Naive UI / Arco Design | 生态成熟、表单与表格开发效率极高；构建产物通过 Go `embed.FS` 嵌入主程序，零额外运维 |
| **前台展现（双模）** | 模式 A：`Pongo2` / `Jet`（Go SSR 模板）<br>模式 B：**Next.js (App Router)** + Tailwind CSS | 模式 A 面向普通站长与模板市场，支持后台上传 ZIP 热切换；模式 B 作为官方现代旗舰前台，支持 SSR/ISR 独立部署 |
| **Web 播放器** | **Artplayer** + `hls.js` + `artplayer-plugin-danmuku` | 原生支持 m3u8、画质切换、缩略图雪碧图预览、弹幕、记忆播放与自定义插件，移动端手势友好 |
| **视频处理与存储** | **FFmpeg 7** + `aws-sdk-go-v2`（S3 协议统一适配） | 一套 S3 SDK 通吃 Cloudflare R2、MinIO、AWS S3、阿里云 OSS、腾讯云 COS，同时提供 `LocalFS` 驱动 |
| **全文检索（分级）** | 默认：PG `pg_trgm` / MySQL `ngram`<br>进阶：**Meilisearch** | 10 万条数据以内零外部依赖；超过 10 万条可通过配置一键启用 Meilisearch 获得毫秒级容错与拼音搜索 |

---

## 4. 核心数据库模型设计

彻底摒弃旧式 CMS 的反范式字符串拼接，采用 **影片元数据（`videos`）— 播放源（`play_sources`）— 剧集（`video_episodes`）— 自有媒资（`media_assets`）** 四层解耦设计。

### 4.1 核心实体关系图（ER Diagram）

```mermaid
erDiagram
    CATEGORIES ||--o{ VIDEOS : "belongs_to"
    VIDEOS ||--o{ VIDEO_EPISODES : "has_many"
    PLAY_SOURCES ||--o{ VIDEO_EPISODES : "provides"
    MEDIA_ASSETS ||--o{ VIDEO_EPISODES : "backs_optional"
    MEDIA_ASSETS ||--o{ TRANSCODE_JOBS : "processed_by"
    COLLECT_SOURCES ||--o{ COLLECT_MAPPINGS : "maps"
    CATEGORIES ||--o{ COLLECT_MAPPINGS : "target"
    VIDEOS ||--o{ USER_HISTORIES : "watched"
    USERS ||--o{ USER_HISTORIES : "tracks"
    VIDEO_EPISODES ||--o{ DANMAKU : "contains"

    CATEGORIES {
        bigint id PK
        bigint parent_id
        string name
        string slug UK
        int sort_order
        jsonb filter_schema "地区/类型/年份配置"
    }

    VIDEOS {
        bigint id PK
        bigint category_id FK
        string slug UK
        string title
        string normalized_title "标准化标题用于去重"
        string sub_title
        int release_year
        string region
        string language
        jsonb genres "扩展类型标签"
        string poster_url
        string backdrop_url
        text synopsis
        string remarks "如:更新至12集/HD"
        decimal rating
        bigint hits_total
        bigint hits_day
        bigint hits_week
        bigint hits_month
        string tmdb_id
        string douban_id
        jsonb locked_fields "防采集覆盖字段锁"
        smallint status "0草稿 1发布 2下架"
        timestamp updated_at
    }

    PLAY_SOURCES {
        bigint id PK
        string code UK "如:self_hls / ffzy_m3u8"
        string name "前台展示线路名"
        string source_type "hosted_hls / external_m3u8 / parser"
        jsonb parser_config "解析接口与备用线路"
        int weight
        boolean enabled
    }

    VIDEO_EPISODES {
        bigint id PK
        bigint video_id FK
        bigint source_id FK
        bigint asset_id FK "自有片源ID(外链为NULL)"
        int episode_no
        string title "如:第01集 / 抢先版"
        string play_url "外链URL或逻辑路径"
        int duration_sec
        int intro_end_sec "片头结束秒数"
        int outro_start_sec "片尾开始秒数"
        boolean is_vip
        int preview_sec "非会员试看秒数"
        string raw_hash "采集增量比对哈希"
    }

    MEDIA_ASSETS {
        bigint id PK
        string file_hash UK "SHA256秒传去重"
        string storage_driver "local/s3/r2/oss"
        string source_key "原片路径"
        string master_m3u8_key "切片主索引路径"
        string sprite_vtt_key "预览雪碧图VTT"
        jsonb renditions "1080p/720p/480p元信息"
        string hls_key_id "AES-128加密密钥ID"
        bigint file_size
        int duration_sec
        smallint transcode_status "0待处理 1转码中 2完成 3失败"
    }

    TRANSCODE_JOBS {
        bigint id PK
        bigint asset_id FK
        string preset "转码预设(remux/abr_1080p)"
        smallint status
        int progress_pct
        string worker_id
        text error_msg
    }

    COLLECT_SOURCES {
        bigint id PK
        string name
        string api_url
        string protocol "maccms_json / maccms_xml"
        int rate_limit_qps
        jsonb sync_policy "去重与覆盖规则"
        timestamp last_synced_at
    }

    COLLECT_MAPPINGS {
        bigint id PK
        bigint collect_source_id FK
        string remote_type_id
        bigint local_category_id FK
    }

    USERS {
        bigint id PK
        string username UK
        string email UK
        string password_hash
        smallint role
        timestamp vip_expire_at
        int points
    }

    USER_HISTORIES {
        bigint id PK
        bigint user_id FK
        bigint video_id FK
        bigint episode_id FK
        int progress_sec
        timestamp updated_at
    }

    DANMAKU {
        bigint id PK
        bigint episode_id FK
        bigint user_id FK
        decimal time_offset
        string color
        smallint mode
        string content
    }
```

### 4.2 关键索引与性能细节

1. **多条件筛选优化**：在 `videos` 表建立联合索引 `(status, category_id, release_year, updated_at DESC)` 与 `(status, category_id, region, hits_total DESC)`；对扩展分类标签（`genres`）在 PG 下建 `GIN` 索引，MySQL 下维护 `video_tags(tag_id, video_id)` 关联表，彻底避免 `LIKE '%动作%'` 全表扫描。
2. **字段锁机制（`locked_fields`）**：站长在后台手工修正了某部影片的海报、简介或评分后，自动将该字段写入 `locked_fields`（如 `["poster_url", "synopsis"]`）。后续采集任务自动更新剧集时，会跳过已锁定字段，只追加新剧集。
3. **点击量无锁缓冲**：前台播放或浏览时不直接 `UPDATE videos`，而是写入 Redis 哈希 `hits:buffer:{video_id}` 与排行榜 ZSET，由后台定时任务每 5 分钟批量 `MERGE/UPDATE` 回写数据库，并按日/周/月滚动清零。

---

## 5. 核心业务链路设计

### 5.1 链路一：兼容苹果CMS协议的智能采集引擎

为冷启动就拥有海量外部资源站生态，系统原生实现 **MacCMS v10 JSON/XML 采集协议**（`?ac=list`、`?ac=detail&h=24&pg=1`）。

```mermaid
flowchart LR
    Cron["定时调度 / 手动触发"] --> Fetcher["采集抓取器 (令牌桶限速 + SSRF防护 + 断点记录)"]
    Fetcher --> Parser["协议适配器 (MacCMS JSON / XML / 插件自定义源)"]
    Parser --> Filter["分类映射与规则过滤 (屏蔽词 / 指定分类)"]
    Filter --> Matcher["多级指纹去重引擎"]
    Matcher -->|"命中已有影片"| Merge["增量合并线路与剧集 (尊重 locked_fields)"]
    Matcher -->|"新影片"| Create["创建影片主记录与剧集"]
    Merge --> ImgQueue["异步图片本地化/转存 WebP 队列"]
    Create --> ImgQueue
    ImgQueue --> Hook["触发 onVideoSynced 事件 (更新搜索索引 / 刷新缓存)"]
```

* **多级指纹去重算法**：
  1. 优先比对外部权威 ID（若资源站提供 `douban_id` / `tmdb_id`）。
  2. 其次比对 `normalized_title`（去除中英文标点、全半角转换、统一罗马数字与中文章节、去除 `HD/BD/抢先版` 噪声后缀）+ `release_year`（允许 ±1 年容错）+ 顶级分类大类（电影/剧集/动漫/综艺互不误合并）。
  3. 命中同一部影片时，自动将不同采集站的播放线路挂载到同一 `video_id` 下，实现**单影片多线路无缝切换**。
* **外链 M3U8 净化代理（可选增强模块）**：针对部分免费资源站 m3u8 切片中插入第三方贴片广告的问题，提供可开关的 `M3U8 Proxy Filter`，基于 `#EXT-X-DISCONTINUITY` 标签与分片域名/时长特征做规则过滤并短时缓存清洗后的清单。

---

### 5.2 链路二：自有片源直传、FFmpeg 切片转码与防盗链分发

解决站长自建片库时“服务器带宽被打满、转码卡死主站、视频地址被盗链”三大核心问题。

```mermaid
sequenceDiagram
    participant Admin as Vue 3 后台
    participant API as Go 核心服务
    participant Store as 对象存储 (S3/R2/OSS)
    participant Queue as Redis Asynq
    participant Worker as FFmpeg 转码 Worker
    participant Player as 前端 Artplayer

    Admin->>API: 1. 提交文件 SHA256 与元信息 (请求上传)
    alt 命中已有 file_hash
        API-->>Admin: 秒传成功，直接返回已有 asset_id
    else 新文件上传
        API-->>Admin: 返回 S3 Multipart 预签名直传 URL (不走后端流量)
        Admin->>Store: 2. 浏览器直传原片分片 (支持断点续传)
        Admin->>API: 3. 通知上传完成，绑定转码预设
        API->>Queue: 4. 投递 TranscodeJob
        Queue->>Worker: 5. Worker 拉取任务并下载原片
        Worker->>Worker: 6. ffprobe 探测流信息 (合规流直接 Remux 秒切 / 否则 ABR 转码 + AES-128 加密 + 雪碧图)
        Worker->>Store: 7. 上传 master.m3u8 + ts/m4s 分片 + VTT 雪碧图
        Worker->>API: 8. 回调更新状态与资产元信息 (WS 推送进度条)
    end

    Player->>API: 9. 请求播放某剧集 (校验会员/试看权限)
    API-->>Player: 返回带 HMAC 过期签名的 master.m3u8 与动态 Key 接口
    Player->>Store: 10. 经由 CDN 拉取加密切片 (边缘校验签名/Referer)
    Player->>API: 11. 携带短期一次性 Token 获取 HLS 解密 Key
    API-->>Player: 下发 16 字节 AES-128 Key 并开始播放
```

* **智能 Remux 快速路径（极度省 CPU）**：`ffprobe` 检测原片编码若已为 `H.264 + AAC` 且码率/分辨率符合目标规格，自动走 `-c copy -f hls` 无损快速切片，**2GB 电影可在数秒内切片完成**，几乎不占 CPU。
* **弹性硬件加速**：Transcoder Worker 独立编译，支持部署在主服务器外的高性价比独立转码机上，配置支持自动探测或指定 `NVENC`（NVIDIA）、`QSV`（Intel 核显）、`VAAPI` 硬件转码，也支持转码完成后按策略自动删除原片以节省存储费用。

---

### 5.3 链路三：双模前端渲染与主题市场生态

这是面向站长群体的核心护城河：**既能让非程序员站长 1 分钟换皮肤，也能让专业团队用 Next.js 深度定制。**

1. **统一 ViewModel 数据契约**：
   - Go 业务层输出统一的聚合数据服务（`HomeViewModel`、`CategoryFilterViewModel`、`VideoDetailViewModel`、`PlayManifest`）。
   - **内置 SSR 模板引擎（模式 A）**直接将 ViewModel 注入 `Pongo2/Jet` 模板标签。
   - **Headless API（模式 B）**将同一 ViewModel 通过 `/api/v1/public/*` 暴露给 Next.js（支持 ISR + 后台变更 Webhook 自动触发 `revalidateTag` 刷新静态缓存）。
2. **标准化主题包规范（`theme.json`）**：
   - 主题以标准 `.zip` 分发，内置 `theme.json` 描述元信息与 **JSON Schema 配置声明**。
   - 后台自动根据该 Schema 渲染出可视化的“主题外观配置页”（Logo、主色、首页楼层编排、广告位代码、SEO TDK 模板），站长无需触碰任何模板代码即可完成全站个性化配置。
   - 主题热更新采用原子目录切换 + 模板编译缓存失效，切换零停机。

```json
{
  "id": "cinema-dark",
  "name": "暗夜影院",
  "version": "1.2.0",
  "engine": "pongo2",
  "min_cms_version": "1.0.0",
  "settings_schema": [
    { "key": "primary_color", "label": "品牌主色", "type": "color", "default": "#E50914" },
    { "key": "home_hero_limit", "label": "首页轮播数量", "type": "number", "default": 6 },
    { "key": "ad_player_top", "label": "播放器顶部广告槽", "type": "textarea", "default": "" }
  ]
}
```

---

### 5.4 链路四：Go 安全插件系统架构

> [!WARNING]
> **架构避坑提示**：切勿使用 Go 标准库 `plugin`（`.so`）构建开源 CMS 的插件生态。它在 Linux 下要求主程序与插件的 Go 版本、依赖树完全一致，不支持卸载且不支持 Windows/跨架构编译，会彻底毁掉社区插件体验。

本系统采用 **“双层安全插件模型”**，兼顾 80% 常规插件的便捷安全与 20% 重型插件的能力上限：

1. **L1 沙箱脚本插件（主力，占 80%+ 生态）**：
   - 基于 **WASM（`wazero`，纯 Go 无 CGO）** 或 **嵌入式 JS 引擎（`goja`）** 运行插件逻辑。
   - **核心优势**：跨平台编译一次到处运行、支持后台一键安装/启停/卸载/热更新、**严格权限沙箱**（插件必须在 `plugin.json` 中声明需要访问的域名白名单、Hook 事件和存储命名空间，无法读取服务器文件或执行系统命令，从根源杜绝盗版插件留后门）。
   - **适用场景**：自定义采集解析适配器、支付通道（易支付/Stripe/USDT）、百度/Bing SEO 主动推送、短代码挂件、播放前自定义鉴权、通知机器人（Telegram/飞书/邮件）。
2. **L2 外部进程 / Webhook 插件（重型扩展）**：
   - 基于标准 **gRPC（HashiCorp `go-plugin`）** 或 **带签名 HTTP Webhook** 接入。
   - **适用场景**：AI 语音转字幕与翻译、第三方网盘挂载网关、独立高并发弹幕/推荐引擎等重计算模块，进程隔离不拖垮主服务。
3. **标准 Hook 扩展点（Extension Points）**：
   - **数据流**：`video.before_save`、`video.after_publish`、`collect.item_transform`
   - **播放流**：`play.before_resolve`（可实现看广告解锁/试看/地区限制）、`play.url_rewrite`
   - **用户与交易**：`user.registered`、`order.paid`
   - **界面注入**：后台自定义菜单路由 + 前台 Head/Footer/播放器插槽注入。

---

## 6. 安全与高并发保障方案

影视 CMS 是公网扫描器和自动化攻击的重灾区，安全设计必须“默认开启”而非事后打补丁：

1. **隐身式管理后台**：
   - 初次通过 Web 安装向导部署时，强制生成随机后台访问路径（如 `/panel-7a9f2c`），彻底消除 `/admin.php` 被爆破的风险；支持绑定独立后台域名与 TOTP 双因素认证（2FA）。
2. **SSRF 严格防护**：
   - 采集请求、外链 m3u8 代理与远程图片转存全部经过自定义 Go `http.Transport.DialContext`，在建连前拦截所有私网与元数据网段（`127.0.0.0/8`、`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`169.254.169.254` 及 IPv6 本地地址），防止利用采集功能探测内网。
3. **模板与 XSS 安全**：
   - SSR 模板引擎默认开启 HTML 自动转义，白名单暴露安全函数，禁止反射调用任意对象方法；评论/弹幕入库与输出双层过滤；用户上传文件严格校验 Magic Bytes 与扩展名白名单。
4. **多级缓存与抗突发流量**：
   - **L1（CDN/Nginx）**：静态资源、WebP 海报、HLS 分片、未登录访客的首页/分类/详情 HTML 缓存（30~300 秒微缓存即可抵御百倍突发流量）。
   - **L2（进程内缓存 `otter`）**：站点全局配置、分类树、导航、活跃插件列表（微秒级读取，保护 Redis）。
   - **L3（Redis）**：热门筛选分页、榜单、用户会话、点击量异步缓冲、分布式任务锁（防止定时采集重入）。

---

## 7. 一键部署方案与工程目录规划

### 7.1 三级渐进式部署形态

| 部署档位 | 适用场景 | 组件构成 | 最低配置 |
| :--- | :--- | :--- | :--- |
| **极简体验版** | 个人测试 / 极小站 | 单 Go 二进制（内置 SQLite + 内存缓存 + 本地存储 + 后台 + SSR 前台） | 1C 1G |
| **标准站长版（主推）** | 90% 公开影视站点 | `docker compose up -d`：Go 主程序 + PostgreSQL + Redis + Caddy（自动 HTTPS） | 2C 4G |
| **高并发分布式版** | 大流量 / 自有片库运营 | 多副本无状态 Go 服务 + 独立 GPU/CPU 转码节点池 + 云 RDS/Redis + R2/CDN + Next.js 前台 + Meilisearch | 按需弹性扩展 |

> [!TIP]
> **安装体验细节**：首次启动若未检测到配置文件，系统自动进入 **Web 安装向导（Setup Wizard）**：在线检测数据库连接、测试 Redis 与存储桶连通性、自动执行 Schema 迁移、生成随机后台路径、创建超级管理员并初始化默认分类与主题，全程 2 分钟零命令行操作。

### 7.2 推荐开源仓库 Monorepo 结构

```text
open-vod-cms/
├── cmd/
│   ├── server/                 # 主服务入口 (集成 API + SSR + 内嵌 Vue 后台 + 安装向导)
│   └── transcoder/             # 独立 FFmpeg 转码切片 Worker 入口 (可单独部署)
├── internal/
│   ├── bootstrap/              # 配置加载、依赖注入、Web 安装向导状态机
│   ├── domain/                 # 核心领域模型与 Repository 接口 (与具体数据库解耦)
│   ├── modules/
│   │   ├── catalog/            # 影片、分类、专题、演员、筛选
│   │   ├── playback/           # 播放源、剧集、解析器、防盗链签名、弹幕、历史
│   │   ├── collector/          # MacCMS 协议抓取、指纹去重、图片本地化
│   │   ├── media/              # 分片上传预签名、媒资管理、转码任务调度
│   │   ├── identity/           # 用户、RBAC、JWT、2FA、会员与卡密
│   │   └── search/             # 搜索抽象层 (PG FTS / MySQL ngram / Meilisearch)
│   ├── theme/                  # Pongo2/Jet SSR 渲染引擎、主题包加载与热切换
│   ├── plugin/                 # Hook 总线、WASM/JS 沙箱运行时、Webhook 扩展点
│   ├── storage/                # 统一存储驱动 (Local / S3 / R2 / OSS)
│   └── infra/                  # DB 迁移、Redis、Asynq、SSRF安全HTTP客户端、日志监控
├── apps/
│   ├── admin/                  # Vue 3 + TypeScript 管理后台 (构建产物嵌入主二进制)
│   └── web-next/               # 官方 Headless Next.js 旗舰前台主题 (可选独立部署)
├── themes/
│   └── default/                # 官方默认内置 Go SSR 模板主题 (含 theme.json)
├── sdk/
│   └── plugin-sdk/             # 插件开发脚手架、类型定义与示例插件
├── deploy/
│   ├── docker-compose.yml      # 站长一键生产编排
│   ├── Dockerfile              # 多阶段构建 (前端构建 + Go 编译 -> 极简镜像)
│   └── caddy/                  # 自动 HTTPS 与防盗链反向代理模板
└── docs/                       # 架构文档、主题开发手册、插件 SDK 文档、API 文档
```

---

## 8. 推荐研发路线图（从 MVP 到完整生态）

建议严格按 **“先跑通核心闭环，再叠加转码托管，最后开放生态”** 的三阶段推进，避免前期战线过长：

1. **Phase 1 — V0.1 最小可用核心闭环（MVP）**
   - 搭建 Monorepo 骨架、PG/MySQL 双驱动迁移、Web 安装向导与随机后台入口。
   - 完成分类、影片、播放源、规范化剧集 CRUD 与多条件筛选查询。
   - 实现 **MacCMS JSON 采集引擎**（含分类映射、多级去重、字段锁、定时增量任务）。
   - 完成一套官方内置 Go SSR 默认主题（集成 Artplayer + Hls.js）与 Vue 3 基础管理后台。
   - 产出标准 `docker-compose.yml` 一键部署包。
2. **Phase 2 — V0.5 自有片源托管与高并发增强**
   - 抽象统一存储层（Local / S3 / Cloudflare R2），实现后台大文件分片直传与 SHA256 秒传。
   - 实现独立 `cmd/transcoder` Worker（`ffprobe` 自动 Remux / ABR 多码率 HLS / AES-128 加密 / 预览雪碧图）。
   - 上线播放 URL 签名防盗链、动态 Key 鉴权、点击量 Redis 缓冲与外链图片自动 WebP 转存。
3. **Phase 3 — V1.0 生态化与商业运营扩展**
   - 完善 `theme.json` 规范与后台可视化主题编辑器、支持主题 ZIP 热安装。
   - 上线插件内核（Hook 事件总线 + 沙箱运行时 + 官方示例插件：SEO 推送、Meilisearch 同步、支付网关）。
   - 发布官方 **Headless Next.js 旗舰主题**，补齐用户中心、历史同步、弹幕系统、会员卡密与权限控制。
