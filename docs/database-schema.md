# OpenVOD CMS 数据库设计与多方言适配规范

OpenVOD CMS 默认推荐 **PostgreSQL 16+**，同时原生支持 **MySQL 8.0+**（兼容传统站长宝塔/存量环境）与 **SQLite 3**（单二进制快速体验与个人部署）。

完整可执行 SQL 文件位于：
- PostgreSQL: `migrations/postgres/000001_init_schema.sql`
- MySQL 8.0+: `migrations/mysql/000001_init_schema.sql`
- SQLite 3: `migrations/sqlite/000001_init_schema.sql`

---

## 1. 20 张核心数据表分组总览

| 业务域 | 数据表 | 核心职责 |
| :--- | :--- | :--- |
| **内容与检索** | `categories`, `videos`, `tags`, `video_tags` | 树形栏目、影视主数据、指纹去重键、字段锁、标准标签多对多关联 |
| **统一播放域** | `play_sources`, `video_episodes` | 统一承载“外部采集线路”与“自有托管 HLS 线路”，支持单集试看/片头跳过/多字幕 |
| **自有媒资与转码** | `media_assets`, `transcode_jobs` | 原片 SHA256 秒传、多清晰度 ABR 元信息、AES-128 加密密钥、雪碧图 VTT、异步转码状态机 |
| **采集调度域** | `collect_sources`, `collect_mappings`, `collect_logs` | MacCMS JSON/XML 采集站管理、远端分类映射、断点续采与执行统计 |
| **用户与互动** | `users`, `user_histories`, `user_favorites`, `danmaku`, `comments` | RBAC、2FA、跨端断点续播、追剧收藏、时间轴弹幕、评论与留言求片 |
| **生态与配置** | `themes`, `plugins`, `plugin_kv`, `system_settings` | 主题 Schema 配置、Goja 插件权限声明、插件隔离 KV 存储、全站动态配置 |

---

## 2. 三种数据库方言适配矩阵

为避免在业务代码中散落大量 `if dialect == ...`，所有方言差异集中在 `internal/infra/database` 与 `internal/modules/search` 两个适配层：

| 特性 | PostgreSQL 16（首选） | MySQL 8.0（兼容） | SQLite 3（单机体验） |
| :--- | :--- | :--- | :--- |
| **JSON 列类型** | `JSONB`（支持 GIN 索引） | `JSON` | `TEXT`（应用层通过自定义 `JSONMap/JSONSlice` 编解码） |
| **全文检索（默认）** | `pg_trgm` + `GIN` 索引（支持容错模糊匹配） | `FULLTEXT ... WITH PARSER ngram` | `LIKE`（小库）或可选 `FTS5` 虚拟表 |
| **扩展类型筛选** | `videos.genres @> '["科幻"]'` 或 `video_tags` | 统一走 `video_tags` 关联表索引 | 统一走 `video_tags` 关联表索引 |
| **软删除局部索引** | `WHERE deleted_at IS NULL` 局部索引 | 复合索引首列放 `deleted_at` | 标准复合索引 |
| **纯 Go 无 CGO 驱动** | `pgx/v5` | `go-sql-driver/mysql` | `glebarez/sqlite`（基于 `modernc.org/sqlite`） |

> **工程建议**：`tags + video_tags` 作为多方言通用筛选路径，保证 PostgreSQL、MySQL、SQLite 行为完全一致；PostgreSQL 的 `GIN(genres)` 可作为高频聚合统计的加速手段。

---

## 3. 关键字段 JSON Schema 约定

### 3.1 `categories.filter_schema`
```json
{
  "genres": ["动作", "科幻", "喜剧", "悬疑", "爱情"],
  "regions": ["中国大陆", "中国香港", "美国", "日本", "韩国"],
  "years": [2026, 2025, 2024, 2023, 2022, 2021, 2020],
  "languages": ["国语", "粤语", "英语", "日语", "韩语"]
}
```

### 3.2 `play_sources.parser_config`
```json
{
  "mode": "direct_hls",
  "primary_parser": "",
  "fallback_parsers": [],
  "enable_ad_filter": false,
  "timeout_ms": 5000
}
```

### 3.3 `media_assets.renditions`
```json
[
  { "label": "1080p", "width": 1920, "height": 1080, "bitrate_kbps": 4500, "playlist": "1080p/index.m3u8" },
  { "label": "720p",  "width": 1280, "height": 720,  "bitrate_kbps": 2200, "playlist": "720p/index.m3u8" },
  { "label": "480p",  "width": 854,  "height": 480,  "bitrate_kbps": 1000, "playlist": "480p/index.m3u8" }
]
```

### 3.4 `collect_sources.sync_policy`
```json
{
  "auto_localize_poster": true,
  "dedup_mode": "title_year_category",
  "overwrite_unlocked_fields": true,
  "filter_keywords": ["伦理", "解说"],
  "min_year": 1990
}
```
