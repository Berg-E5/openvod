# OpenVOD CMS 核心 REST API、ViewModel 与 Goja 插件契约

## 1. 通用协议规范

- **Base URL**: `/api/v1`
- **认证方式**: `Authorization: Bearer <access_token>`（JWT HS256/EdDSA）；刷新令牌使用 `HttpOnly` Cookie 或 `/api/v1/auth/refresh`。
- **后台动态前缀**：安装完成后，后台页面挂载在随机路径（如 `/panel-x8k2m`），后台 API 路由可通过 `X-Admin-Entry` 或相同动态前缀 `/api/v1/admin/*`（叠加严格 JWT + Role=super_admin/editor 校验）保护。
- **统一响应包络（Envelope）**：

```json
{
  "code": 0,
  "message": "ok",
  "request_id": "req_01JXYZ...",
  "data": {}
}
```

分页统一格式：

```json
{
  "items": [],
  "pagination": {
    "page": 1,
    "page_size": 24,
    "total": 1280,
    "total_pages": 54
  }
}
```

错误码规范：`0` 成功；`40001` 参数校验失败；`40101` 未登录/Token过期；`40301` 无权限或需VIP；`40401` 资源不存在；`42901` 触发限流；`50001` 内部错误。

---

## 2. 系统安装向导 API（仅未初始化时生效）

| Method | Path | 说明 |
| :--- | :--- | :--- |
| `GET` | `/api/v1/setup/status` | 检查系统是否已完成初始化（`installed: bool`） |
| `POST` | `/api/v1/setup/test-db` | 测试 PostgreSQL / MySQL / SQLite 连通性 |
| `POST` | `/api/v1/setup/install` | 执行表迁移、初始化默认分类/播放源/主题、创建超管、生成随机后台路径并锁定安装状态 |

---

## 3. 前台公共 ViewModel API（同时服务内置 SSR 与 Headless Next.js）

> **设计原则**：Go 内置 SSR 模板与 Next.js 前台共享同一套领域 ViewModel，确保双模前台的数据与业务行为 100% 一致。

| Method | Path | 说明 |
| :--- | :--- | :--- |
| `GET` | `/api/v1/public/bootstrap` | 站点基础配置、当前主题配置值、顶部分类树、SEO 默认项、广告位配置 |
| `GET` | `/api/v1/public/home` | 首页聚合数据（轮播推荐、按分类分组的最新/热播片单、全站榜单） |
| `GET` | `/api/v1/public/videos` | 多条件筛选与分页：`?category=movie&genre=科幻&region=美国&year=2025&sort=latest\|hot\|rating&q=关键词&page=1&page_size=24` |
| `GET` | `/api/v1/public/videos/{slug}` | 影片详情页聚合数据（基础元数据、按 `play_sources` 分组的剧集列表、相关推荐） |
| `GET` | `/api/v1/public/play/{episode_id}` | **核心播放调度接口**：校验权限/VIP，触发 `play.before_resolve` 插件 Hook，返回标准 `PlayManifest` |
| `GET` | `/api/v1/public/hls/key/{key_id}` | 自有加密 HLS 播放的动态 AES-128 解密密钥接口（校验短期一次性 `token` 与 Referer） |
| `GET` | `/api/v1/public/danmaku` | 获取单集弹幕 `?episode_id=101` |
| `POST` | `/api/v1/public/danmaku` | 发送弹幕（登录或按站点策略开放游客限流发弹幕） |
| `GET` | `/api/v1/public/comments` | 获取影评/留言列表 `?video_id=10` |
| `POST` | `/api/v1/public/comments` | 提交影评或求片留言 |

### 核心契约：`PlayManifest`（`GET /api/v1/public/play/{episode_id}`）

```json
{
  "video_id": 1001,
  "episode_id": 8842,
  "episode_title": "第01集",
  "source_code": "self_hls",
  "source_type": "hosted_hls",
  "playback": {
    "mode": "hls",
    "url": "https://cdn.example.com/hls/abc123/master.m3u8?exp=1798500000&sig=...",
    "iframe_url": "",
    "preview_only": false,
    "preview_sec": 0,
    "sprite_vtt": "https://cdn.example.com/hls/abc123/sprite.vtt",
    "intro_end_sec": 85,
    "outro_start_sec": 2580,
    "subtitles": [
      { "lang": "zh-CN", "label": "简体中文", "url": "https://cdn.example.com/subs/8842_zh.vtt" }
    ]
  },
  "next_episode_id": 8843
}
```

---

## 4. 认证与用户中心 API

| Method | Path | 说明 |
| :--- | :--- | :--- |
| `POST` | `/api/v1/auth/register` | 用户注册 |
| `POST` | `/api/v1/auth/login` | 用户名/邮箱登录（支持管理员 TOTP 2FA 二次校验） |
| `POST` | `/api/v1/auth/refresh` | 刷新 Access Token |
| `GET` | `/api/v1/me` | 获取当前登录用户信息、VIP 状态与积分 |
| `GET` | `/api/v1/me/histories` | 获取观影历史列表 |
| `PUT` | `/api/v1/me/histories` | 上报/同步播放进度（`video_id`, `episode_id`, `progress_sec`, `duration_sec`） |
| `GET` | `/api/v1/me/favorites` | 获取收藏/追剧列表 |
| `POST` | `/api/v1/me/favorites/{video_id}` | 收藏影片（`DELETE` 取消收藏） |

---

## 5. 管理后台 API（`/api/v1/admin/*`）

### 5.1 仪表盘与内容管理
| Method | Path | 说明 |
| :--- | :--- | :--- |
| `GET` | `/api/v1/admin/dashboard` | 总影片数、今日新增、待处理转码队列、活跃采集任务、系统资源概览 |
| `GET/POST` | `/api/v1/admin/categories` | 分类列表与创建（`PUT/DELETE /categories/{id}`） |
| `GET/POST` | `/api/v1/admin/videos` | 影片检索与创建（`GET/PUT/DELETE /videos/{id}`；支持批量上下架/批量改分类） |
| `PUT` | `/api/v1/admin/videos/{id}/episodes` | 批量保存/排序某线路剧集（可绑定外链或自有 `asset_id`） |
| `GET/POST` | `/api/v1/admin/play-sources` | 播放线路与解析器配置 CRUD |

### 5.2 智能采集引擎 API
| Method | Path | 说明 |
| :--- | :--- | :--- |
| `GET/POST` | `/api/v1/admin/collect/sources` | 采集站 CRUD（`PUT/DELETE /sources/{id}`） |
| `GET` | `/api/v1/admin/collect/sources/{id}/remote-categories` | 拉取远端资源站分类列表用于可视化绑定 |
| `PUT` | `/api/v1/admin/collect/sources/{id}/mappings` | 保存远端分类与本地分类的映射关系 |
| `POST` | `/api/v1/admin/collect/sources/{id}/run` | 触发采集任务（支持 `hours=24\|168\|0(全量)`，异步进入 Asynq 队列） |
| `GET` | `/api/v1/admin/collect/logs` | 查询采集进度与统计日志 |

### 5.3 自有媒资上传与 FFmpeg 转码 API
| Method | Path | 说明 |
| :--- | :--- | :--- |
| `POST` | `/api/v1/admin/media/upload/init` | 提交 `file_hash` + `filename` + `file_size`，命中秒传直接返回；否则返回 S3 Multipart 预签名直传参数或本地分片上传 ID |
| `POST` | `/api/v1/admin/media/upload/complete` | 通知分片上传完成并自动创建 `TranscodeJob` |
| `GET` | `/api/v1/admin/media/assets` | 自有媒资库列表（含转码进度、清晰度变体、文件大小） |
| `POST` | `/api/v1/admin/media/assets/{id}/retranscode` | 重新触发转码（可切换预设 `auto_remux` / `abr_1080p` / AES 加密开关） |
| `DELETE` | `/api/v1/admin/media/assets/{id}` | 删除媒资并清理对象存储中的原片与切片 |
| `GET` | `/api/v1/admin/transcode/jobs` | 查看转码队列、Worker 节点状态与实时进度 |

### 5.4 主题、插件与系统配置 API
| Method | Path | 说明 |
| :--- | :--- | :--- |
| `GET` | `/api/v1/admin/themes` | 列出所有已安装主题（含 `settings_schema`） |
| `POST` | `/api/v1/admin/themes/upload` | 上传主题 `.zip` 包并校验 `theme.json` |
| `POST` | `/api/v1/admin/themes/{id}/activate` | 原子切换当前启用主题 |
| `PUT` | `/api/v1/admin/themes/{id}/settings` | 保存主题可视化配置项（立即生效并触发 Next.js Revalidate Webhook） |
| `GET` | `/api/v1/admin/plugins` | 列出已安装插件与权限声明 |
| `POST` | `/api/v1/admin/plugins/upload` | 上传 Goja JS 插件包并校验权限清单 |
| `POST` | `/api/v1/admin/plugins/{id}/toggle` | 启停插件（热加载/卸载 Goja VM 池） |
| `PUT` | `/api/v1/admin/plugins/{id}/config` | 更新插件配置项 |
| `GET/PUT` | `/api/v1/admin/settings/{group}` | 读写站点/存储/安全/搜索/CDN 分组配置 |

---

## 6. Goja JS 插件 SDK 契约（`plugin.json` + 沙箱 API）

### 6.1 插件清单 `plugin.json`
```json
{
  "id": "seo-baidu-push",
  "name": "百度与 IndexNow 主动推送",
  "version": "1.0.0",
  "runtime": "goja_js",
  "entry": "main.js",
  "hooks": ["video.after_publish"],
  "permissions": {
    "http_allowlist": ["data.zz.baidu.com", "api.indexnow.org"],
    "kv_storage": true,
    "max_exec_ms": 2000
  },
  "config_schema": [
    { "key": "site_domain", "label": "站点域名", "type": "string", "required": true },
    { "key": "baidu_token", "label": "百度推送 Token", "type": "secret", "required": false }
  ]
}
```

### 6.2 沙箱注入全局对象 `openvod`
插件脚本在隔离的 Goja Runtime 中执行（无 `fs`/`os`/`child_process`，且带有强制执行超时中断 `vm.Interrupt`）：

```javascript
// main.js 示例
openvod.on("video.after_publish", function (ctx) {
  const cfg = openvod.config();
  if (!cfg.baidu_token) return;

  const url = "https://" + cfg.site_domain + "/video/" + ctx.video.slug;
  const resp = openvod.http.post(
    "http://data.zz.baidu.com/urls?site=" + cfg.site_domain + "&token=" + cfg.baidu_token,
    { body: url, headers: { "Content-Type": "text/plain" } }
  );
  openvod.log.info("baidu push status=" + resp.status);
});
```

### 6.3 标准内置 Hook 事件表
| Hook 名称 | 触发时机 | 是否可修改上下文返回值 |
| :--- | :--- | :--- |
| `collect.item_transform` | 采集解析出单条影片后、入库前 | 是（可清洗标题、补全字段或返回 `{skip: true}` 丢弃） |
| `video.before_save` | 影片保存前 | 是 |
| `video.after_publish` | 影片发布或剧集更新后 | 否（异步触发，适合 SEO 推送、缓存刷新、搜索同步） |
| `play.before_resolve` | 返回播放地址前 | 是（可自定义 VIP/广告解锁校验或重写 `play_url`） |
| `transcode.completed` | 自有片源转码切片完成后 | 否（适合消息通知或自动挂片） |
