# Changelog

## v2.2.0 (2026-12-31) — 官方原生 Flutter 影视 App (`apps/mobile`) 与站内 App 发行下载中心

在 5 套官方 SSR 主题与 Headless Next.js 之外，正式推出 **OpenVOD 官方原生 Flutter 客户端** 及配套后端发行闭环：

### 1. 官方原生 Flutter 影院 App (`apps/mobile`)
- **原生硬件解码影院播放器 (`CinemaVideoPlayer`)**：基于 Flutter 官方 `video_player`（Android Google Media3 **ExoPlayer** / iOS **AVPlayer**）原生硬解 `.m3u8` / `.mp4`；遇到 `parser_iframe` 网页分享线路自动无缝回退至内嵌 `WebViewWidget` 播放（支持多解析源一键切换）。
- **商业级移动端观影手势与弹幕**：支持单/双击控制、左滑柔光亮度、右滑音量、横滑精准进度预览、**长按屏幕 2.0x 极速倍速**、屏幕锁定防误触、横竖屏全屏切换、跳过片头、**原生实时弹幕轨道与发射**，以及 **10 秒加载超时自动切换备用线路 (Auto-Failover)**。
- **完整业务闭环**：首页（轮播焦点 + 游客/会员「继续观看」横滑进度带 + 分区推荐）、片库筛选（分类/排序/触底分页）、热播榜、搜索（热搜词 + 本地历史）、影片详情（多线路 Tab + 正倒序 + 长剧集快搜 + 收藏 + 顶踩 + 影评）、我的中心（登录/注册/每日签到/卡密兑换/本地续播与收藏/检查版本更新/自定义站点节点切换）。
- **防失联多域名自愈**：启动自动拉取 `/api/v1/public/app/config` 同步备用 API 域名，主域名不可达时自动故障转移。

### 2. 后端 App 发行下载中心、iOS 免签描述文件与管理后台配置
- **站内官方 App 下载落地页 (`GET /app`)**：全主题通用暗夜影院下载页，内置手机扫码二维码、Android 原生 APK 直连下载按钮、版本号与更新日志展示，并在全部 5 套官方主题导航栏新增 `App` 入口。
- **iOS 免签极速版 (`GET /app/ios.mobileconfig`)**：动态生成标准 Apple WebClip 描述文件（确定性 UUID 升级不重复），iPhone 无需 App Store 审核即可全屏安装到桌面、免费永不掉签。
- **后台可视化 App 版本与防失联配置 (`GET/PUT /api/v1/admin/app/config`)**：在「站点设置与治理 → 移动端 App 发布」中一键管理最新版本号、强制更新开关、APK 直链、防失联备用域名与 App 顶部公告。

### 3. GitHub Actions 云端自动编译签名 Android APK
- 新增 `.github/workflows/mobile-apk.yml`（支持手动触发自定义站名/域名/包名出包）并在 `release.yml` 自动集成：每次发布自动运行 `flutter analyze`、`flutter test`、生成绯红影院多分辨率启动图标并产出可直接安装的 `openvod-android-v2.2.0.apk` 附带至 Release。

---

## v2.1.0 (2026-12-31) — 现代智能体验与零负担运维升级版（智能线路测速优选 / 自适应精简后台 / 影院级游客续播与关灯模式）

从“机械照搬传统 PHP 表单”转向**“把复杂留给系统，把简单留给站长和观众”**的现代产品体验升级：

### 1. 智能播放线路友好命名、实测测速与自愈优选 (`POST /api/v1/admin/play-sources/smart-optimize`)
- **告别原始采集代号**：新增内置智能映射与通用命名规则 (`internal/domain/play_source_names.go`)，采集入库自动为新线路分配观众易懂的中文名（如 `rym3u8 -> 如意极速`、`jlm3u8 -> 金龙极速`、`ruyi -> 如意内嵌`、`jlplayer -> 金龙内嵌` 等 40+ 常见资源站代码），且优先将 HLS 直连线路排在网页内嵌线路之前。
- **一键并发测速优选与自愈 (`internal/modules/catalog/smart_sources.go`)**：支持 6 协程并发探测全站线路样本地址，自动修正错配的 `source_type`、美化未命名的原始线路（严格保护站长已手改的中文名）、实时记录健康状态与响应延迟（`健康 · 180ms` / `偏慢` / `失效` / `空线路`），并按“自有切片 → 健康 HLS 延迟升序 → 健康内嵌延迟升序 → 失效降权至 900+”自动重排，支持可选自动停用彻底失效线路。

### 2. 智能仪表盘健康诊断与 3 步快速开站引导 (`GET /api/v1/admin/dashboard/diagnostics`)
- **3 步快速开站引导卡**：自动追踪「1. 配置站点品牌与域名 → 2. 接入资源站并一键采集 → 3. 美化线路名并挑选主题」完成状态，全部就绪或站长点击隐藏后自动退场不占视线。
- **主动健康诊断与一键修复条**：自动扫描并提示原始代号线路、未测速线路、失效线路、未绑分类采集站、无剧集空片以及未处理观众报错/求片工单，支持在工作台首页直接点击「一键美化并测速优选」完成修复。

### 3. 自适应工作区模式（精简核心模式 ↔ 完整专业模式）
- 后台侧边栏底部新增「精简模式 / 完整模式」一键切换开关（持久化保存，默认精简模式）：精简模式仅展示日常高频的 5 个核心域 13 个高频页面，大幅降低新手站长认知负担；随时一键切至完整模式解锁全部 24 个商业/生态/高级功能；`Ctrl+K` 快捷命令面板始终可检索全部 24 个页面并支持一键触发「线路测速优选」，跳转高级模块时自动平滑切换完整模式。

### 4. 全部 5 套官方 SSR 主题现代化观影体验升级 (`themes/*`)
- **免登录「继续观看」进度条**：无需注册即可在浏览器本地记录最近 12 部观影进度（`openvod_recent_watches`），首页顶部动态呈现「继续观看」卡片带（含细进度条、单条移除与一键清空，零影响 SSR 45s 页面缓存）；详情页自动将主按钮升级为 **`继续观看 · 第X集 (MM:SS)`** 并高亮上次观看剧集。
- **影院关灯模式与快捷交互**：播放页新增「关灯模式」按钮（快捷键 `L` / `Esc` 或点击暗幕恢复）与 `N` 键一键下一集；超过 24 集的长剧在详情页与播放页自动浮现「集数快搜框」，播放页自动将当前选集平滑滚入视野。
- **10 秒首帧超时无感切源**：直连 HLS / MP4 播放新增 10 秒加载看门狗，遇源站假死或超时自动静默切至备用线路并给出温馨横幅提示。

---

## v2.0.2 (2026-12-31) — 修复 Artplayer v5 无字幕时初始化崩溃热修复版

- **修复全部 5 套官方主题播放页 Artplayer v5 初始化异常 (`themes/*/pages/play.html`)**：无外挂字幕时不再向 `new Artplayer(opts)` 传入 `subtitle: undefined`（解决 Artplayer v5 严格参数校验抛出 `[Type Error]: 'option.subtitle' require 'object' type, but got 'undefined'` 导致所有 `.m3u8` 影片黑屏无法加载的致命问题），同时外层增加 `try/catch` 自动降级原生 `<video> + hls.js` 播放兜底。

---

## v2.0.1 (2026-12-31) — 采集片源智能识别播放模式与多 CDN 容灾热修复版

彻底修复部分 MacCMS 资源站非 `.m3u8` 网页分享线路（如 `ruyi` `/share/...`、`jlplayer` `/s/...`）无法播放及解析器被忽略的问题：

- **采集线路类型自动识别 (`internal/modules/collector/maccms.go`)**：自动建源时根据剧集地址后缀与线路标识智能识别直链流（`.m3u8`/`.mp4` -> `external_m3u8`）与网页分享/内嵌播放器（`/share/`、`/s/`、`jlplayer` 等 -> `parser_iframe`）。
- **播放解析兜底自愈 (`internal/modules/playback/service.go`)**：即使已有线路被配置为 `external_m3u8`，只要填写了 `primary_parser` 解析前缀或剧集地址为非 `.m3u8`/`.mp4` 的网页分享页，系统自动切换 `iframe` 播放模式（支持 `.mp4` 原生直播与直链分享页备用回退）。
- **播放线路排序生效 (`internal/modules/catalog/service.go`)**：影片详情页严格按后台 `play_sources.sort_order ASC` 排列播放线路 Tab，方便站长优先展示无广告高速 `.m3u8` 线路。
- **全 5 套 SSR 主题与 Next.js 播放器加固**：`play.html` 新增 `hls.js` / `Artplayer` 多 CDN 自动降级（`jsDelivr → unpkg → staticfile`）与原生 `<video>` 兜底；iframe 补齐 `referrerpolicy="no-referrer"` 与 `allow="autoplay; fullscreen"` 防止外站防盗链拦截。

---

## v2.0.0 (2026-12-31) — 站长体验全面对齐苹果CMS v10 里程碑版（采集一体化 / 双模剧集 / 急救箱 / 模板热编辑 / SQLite 零锁并发）

基于对苹果CMS v10 真实生产后台的深度对标与线上实测调优，从底层数据库并发、前台会员注册登录体验到后台 5 大站长高频工作流完成全面革新：

### 1. 彻底根治 SQLite 并发锁死与会员注册登录体验修复
- **SQLite WAL 高并发零锁引擎 (`internal/infra/database/db.go`)**：自动开启 `PRAGMA journal_mode=WAL`、`busy_timeout=15000`、`synchronous=NORMAL` 与连接池单写串行化，并抑制良性 `record not found` 日志刷屏，彻底消除大库后台采集时并发注册/登录/历史接口报错 `SQLITE_BUSY` 或卡顿数秒的问题（新增 12 协程并发压测单测 `TestSQLiteWALConcurrentReadWriteNoBusy`）。
- **会员注册/登录全链路打磨**：
  - 用户名与邮箱登录/找回密码改为**大小写不敏感匹配**，注册邮箱自动规范化小写，重名/重邮箱返回精准中文提示，显式写入 `group_id=2` 并为超管/子管理员自动生成唯一邀请码。
  - 新增 `GET /api/v1/auth/config`：全部 5 套官方主题登录弹窗按需读取站长配置，**未开启 SMTP 邮箱验证时自动隐藏令人困惑的“6 位邮箱验证码”输入框**；新增提交按钮防重复点击加载锁，彻底杜绝弱网/慢响应下的二次误点注册报错。
  - **Web 安装向导安全修复**：安装时若留空隐藏后台路径，自动沿用 `config.yaml` 既有 `admin_path` 不再意外覆盖；后台登录增加角色拦截，普通会员误登后台给出清晰引导提示。

### 2. 资源采集中心一体化（对标苹果CMS 资源库）
- **一键全源采当天 (`POST /api/v1/admin/collect/run-all`)**：顶部新增主操作按钮，一键触发全部已启用资源站 24 小时增量同步。
- **采集任务实时自动进度条**：后台存在运行中采集任务时每 2 秒自动静默轮询进度，展示可视化页进度条与新增/更新/跳过/失败实时计数。
- **一体化「进入资源库」工作台抽屉**：合并原分散的「分类绑定」与「精准补片」入口——顶部平铺全部远端分类胶囊，支持行内点选改绑、**「智能匹配现有分类」** 与 **「一键同步缺失分类并绑定」 (`POST .../sync-categories`)**（自动新建本地缺失子分类并归类至电影/电视剧/动漫/综艺大类），点选分类即时筛选下方远端片单，支持**采集勾选 / 采当前分类当天 / 采本源当天**。
- **可视化定时采集预设**：用下拉菜单（关闭定时 / 每 30 分钟 / 每小时 / 每 6 小时 / 每天凌晨 3 点 / 自定义 Cron）取代手写 Cron 门槛。

### 3. 影片与剧集强力编辑、回收站保护与本地图片直传
- **双模剧集编辑器 (`批量文本模式 ↔ 表格精修模式`)**：对标苹果CMS `vod/info`，支持 `第01集$播放地址` 批量粘贴与表格模式（VIP/试看/片头/字幕/自有媒资）无损互转，内置一键 **「校正集号」「倒序排列」「去前缀」「清空」** 快捷工具。
- **影片完整字段与本地图片直传 (`POST /api/v1/admin/upload/image`)**：补齐 `sub_title`、`directors`、`actors`、`genres`、`language`、`backdrop_url` 字段；海报、剧照、站点 Logo、Favicon 均支持本地图片一键上传与缩略图预览。
- **多维筛选、行内快切、按条件全库批处理与回收站**：影片列表新增按**播放线路（含“无播放地址空片”）**、**封面图状态（无图/外链/本地）**、**热度/评分排序**筛选，支持行内一键切换上线/推荐；新增 **「按条件全库批处理」 (`POST /api/v1/admin/videos/batch-by-filter`)**（支持预览命中数）；删除影片默认软删除进入 **回收站**，支持一键恢复 (`POST /videos/restore`) 与彻底清空 (`POST /videos/purge`)。

### 4. 站长急救箱：全库数据批量替换 & 播放线路批量运维
- **全库数据批量替换 (`POST /api/v1/admin/ops/data-replace`)**：内置 5 大站长高频急救预设（替换海报图床域名 / 替换播放地址域名 / 替换网盘下载域名 / 清理简介广告 / 替换资讯正文），严格表/字段白名单保护，支持先 **「预览命中条数」** 再确认执行。
- **播放线路批量维护 (`POST /play-sources/batch` & `PUT /play-sources/sort`)**：支持多选批量启用/停用、批量设置主解析接口前缀、一键清空失效线路在全库中的所有剧集、以及行内排序权重一键批量保存。

### 5. 独立跨主题「站点基础设置」 & 「模板文件在线热编辑器」
- **独立站点基础设置 (`GET/PUT /api/v1/admin/site/config`)**：统一管理网站名称、主域名、Logo 上传、Favicon 上传、ICP 备案号、联系邮箱、版权文案、自定义 `<head>` 验证代码与页脚统计代码（51.la / GA / Umami），自动注入全部 5 套官方主题，切换主题永不丢失品牌与统计配置。
- **在线模板文件编辑器 (`GET/PUT /api/v1/admin/themes/{id}/file`)**：超级管理员可在「主题市场」直接浏览并在线修改任意主题的 `.html`/`.css`/`.js`/`.json` 文件（含严格路径穿越防护与 `Ctrl+S` 快捷键），保存后零重启实时热重载 Pongo2 模板缓存。

---

## v1.9.0 (2026-12-29) — 官方多风格前台主题矩阵扩展版（内置 5 套差异化 SSR 主题）

新增 **3 套视觉风格与首页排版结构完全差异化的官方 SSR 前台主题**，使 OpenVOD 开箱即内置 **5 套官方主题**，并彻底修复热换肤场景下的浏览器与 Service Worker 样式缓存冲突：

### 1. 新增 3 套官方 SSR 前台主题（差异化结构 + 可视化主题参数）
- **StreamX 巨幕流媒体 (`themes/netflix-stream`)**：曜石黑 (`#09090B`) 沉浸影院视觉，首页采用 **460px 全幅巨幕焦点推荐 + 缩略图轮播切换**、**巨号镂空数字 TOP 10 热播榜**（后台开关可控）以及支持左右快捷滚动按钮的 **横向流媒体轨道 (`scroll-snap`)**。
- **Sakura 樱花二次元追番 (`themes/anime-sakura`)**：浅樱白 (`#FFF9FB`) + 樱花粉 (`#FB7299`) / 晴空蓝 (`#23ADE5`) 二次元番剧美学，内置 **顶部可配置追番公告条**、**左大图推荐 + 右「今日热播番剧榜」双栏首屏**、4 枚粉彩快捷导航磁贴与圆角卡片网格。
- **Classic 经典影视门户 (`themes/classic-portal`)**：面向传统高转化中文影视站的 **双层门户顶栏（居中宽搜索框 + 快捷热词条）**、顶部强档推荐带，以及 **「左侧高密度海报网格 + 右侧 TOP 10 / 频道更新速递侧栏」** 经典双栏门户排版。

### 2. 热换肤防缓存冲突加固与全主题卡片对齐优化
- **三层防旧 CSS 缓存机制**：全部 5 套官方主题统一切换为 `/theme-assets/style.css?theme={{ theme.ID }}&v={{ theme.Version }}`；后端 `/theme-assets/*` 补齐 `Cache-Control` 校验头；PWA Service Worker 升级至 `openvod-pwa-v2` 对主题样式采用网络优先策略，确保后台热切换主题后所有访客秒级生效。
- **海报网格绝对等高对齐**：全 5 套主题 `.poster-wrap img` 统一采用 `position: absolute; inset: 0; object-fit: cover`，彻底消除外链海报与 `/poster-fallback.svg` 混排时的高度微差。
- **全 5 套主题自动化渲染单测**：扩展 `internal/theme/engine_test.go` 逐一验证 5 套主题热切换、首页渲染标记、评分格式化与 PWA 移动端底栏完整性。

---

## v1.8.0 (2026-12-29) — 架构模块化解耦、全核心包单测加固、移动端 PWA 体验与容器化发布收官版

面向长期开源维护与高标准生产交付，对后端路由架构、核心测试覆盖、双端前台细节、前端按需拆包与容器自动化发布完成系统性收口打磨：

### 1. 后端路由模块化拆分 & JSON 备份一键恢复闭环
- **拆分 3,696 行巨石路由文件**：将原 `internal/httpapi/router.go` 无损重构拆分为 8 个高内聚职责文件（`router.go` 核心装配仅 ~240 行，`routes_auth.go`、`routes_public.go`、`routes_admin_catalog.go`、`routes_admin_media.go`、`routes_admin_ecosystem.go`、`routes_admin_editorial.go`、`routes_ssr.go`），极大提升可读性与二次开发效率。
- **跨方言 JSON 备份一键恢复 (`POST /api/v1/admin/ops/restore`)**：与 v1.6 备份导出形成完整闭环，支持 `super_admin` 上传导出的 JSON 备份包在单事务内幂等增量恢复分类/影片/剧集/下载/专题/明星/资讯/采集配置（自动保护 `is_secret` 密文密钥不被误覆盖），后台「SEO 与运维工具」同步上线「导入 JSON 恢复」入口与二次确认弹窗。

### 2. 全核心模块 0 盲区单元测试补齐（22 个业务包全覆盖）
- 补齐此前 6 个零测试核心包的自动化单元测试：
  - `internal/modules/playback/service_test.go`：覆盖多解析线路、M3U8 去广告签名、VIP 试看与全权、分分类 5 维权限矩阵拦截 (`CategoryPopedom`) 与 TVOD 点播解锁。
  - `internal/theme/engine_test.go`：覆盖 `default` / `aurora-light` 双官方主题扫描、路径穿越防护、热参数注入与零重启热换肤渲染。
  - `internal/infra/storage/storage_test.go`：覆盖本地磁盘 CRUD、路径穿越拦截及 AWS SigV4 S3/R2 签名与预签名直传 URL 生成。
  - `internal/modules/watchparty/hub_test.go`：覆盖 WebSocket 一起看房间创建、播放进度实时广播与聊天同步。
  - `internal/modules/healthcheck/service_test.go` & `internal/modules/search/search_test.go`：覆盖 M3U8 `#EXTM3U` 死链探测与 Meilisearch HTTP 检索客户端。
  - `internal/infra/database/backup_test.go` & `internal/httpapi/router_test.go`：覆盖跨库 JSON 备份导出/恢复闭环与 RBAC 403 拦截。

### 3. 前台视觉细节打磨、移动端 PWA 底栏 & Headless Next.js 详情/播放页深度升级
- **双套 SSR 主题细节打磨 (`themes/default` & `themes/aurora-light`)**：
  - 全部影片评分统一使用 `floatformat:1` 格式化为一位小数（彻底消除 `9.200000`）；年份为 `0` 时自动隐藏冗余分隔符。
  - 新增矢量缺图兜底端点 `/poster-fallback.svg` 与全局图片 `error` 事件监听，外链失效或无封面影片优雅展示影院占位图。
  - 新增 **移动端 PWA 底部 App 导航栏**（`<= 768px` 自动启用：首页 / 片库 / 榜单 / 追番 / 我的，适配 `safe-area-inset-bottom` 与双主题毛玻璃质感）。
- **Headless Next.js 15 详情页与播放页深度补齐**：
  - 升级 `/video/[slug]`：支持剧照背景头图、评分/类型标签、演职员跳转、收藏与顶/踩交互、多线路 Tab 切换与选集正倒序、网盘提取码一键复制、相关推荐与影评互动区。
  - 升级 `/play/[episodeId]` 与 `HlsPlayer`：新增线路提示条、多解析接口切换、页面内完整选集/切线列表以及致命解码/网络错误时自动切换同集号备用线路。

### 4. 后台 Vite 按需分包 & GHCR 多架构 Docker 镜像自动发布
- **管理后台路由级代码分割 (Code Splitting)**：`App.vue` 改用 `defineAsyncComponent` 按业务域按需懒加载，核心入口 JS 体积从 `332 KB`（gzip `104 KB`）骤降至 `160 KB`（gzip `57 KB`），首屏加载体积缩减 ~45%。
- **Dockerfile 生产加固 + GHCR 多架构自动发布**：[deploy/Dockerfile](deploy/Dockerfile) 采用 `$BUILDPLATFORM` 原生高速交叉编译、非 `root` 用户 (`USER openvod`) 运行并内置 `/api/v1/health` `HEALTHCHECK`；[release.yml](.github/workflows/release.yml) 新增 `linux/amd64` + `linux/arm64` 多架构镜像自动推送至 `ghcr.io/berg-e5/openvod`。

---

## v1.7.0 (2026-12-29) — 全端生态、双主题热换肤、SMTP 邮件、PWA 与 Prometheus 可观测性版

全面补齐前台生态与企业级运维可观测性最后一块拼图——内置第二套清爽浅色官方主题、Headless Next.js 15 全页面补齐、SMTP 邮箱验证/找回密码、PWA 渐进式桌面安装以及标准 Prometheus `/metrics` 监控：

### 1. 第二套内置官方 SSR 主题 (`themes/aurora-light`) — 开箱零重启热换肤
- 新增 **Aurora Light 清爽浅色影院** 官方主题（明亮 `#F6F8FB` 画布 + 纯白卡片与微阴影 + `#2563EB` 靛蓝主色 + 剧照柔和微光氛围与纯黑影院播放器舞台），与 **Cinema Dark (`themes/default`)** 双官方主题并列，站长在「主题市场与配置」中一键即可零重启体验深浅双风格热切换。
- 同步优化两套主题顶部导航防折行与大焦点轮播卡片最大高度控制，确保 1440px 与移动端视口首屏观感均衡。

### 2. SMTP 邮件服务、注册邮箱验证与邮箱找回密码
- **零依赖 Go SMTP 引擎 (`internal/infra/mailer`)**：支持隐式 TLS (465) 与 STARTTLS (587) 双模式、UTF-8 Base64 精美 HTML 邮件模板、密码加密留空保留机制。
- **会员安全验证闭环**：新增 `POST /api/v1/auth/send-code`（6 位安全验证码，10 分钟缓存有效期）与 `POST /api/v1/auth/reset-password`；支持后台开关「注册强制邮箱验证码校验」。
- **前台与后台全链路 UI**：SSR 主题弹窗升级为 **登录 / 注册 / 找回密码** 三栏切换（含 60 秒倒计时发码按钮）；后台「运营治理」新增专属 **SMTP 邮件** 配置与在线发送测试邮件面板（`super_admin` 权限隔离）。

### 3. Prometheus `/metrics` 可观测性与工作台实时运行指标
- 新增零依赖指标采集中心 (`internal/infra/metrics`)：通过 `GET /metrics` 暴露标准 Prometheus 文本指标（`openvod_http_requests_total`、`openvod_http_request_duration_seconds_*`、`openvod_cache_hits/misses_total`、`openvod_db_*`、`openvod_collector_jobs_total`、`openvod_transcode_jobs_total`、`openvod_health_dead_links_total`、`openvod_go_*`、`openvod_uptime_seconds`），支持可选 `OPENVOD_METRICS_TOKEN` Bearer 鉴权保护。
- 新增 `GET /api/v1/admin/ops/metrics-summary`，并在后台工作台「系统运行环境与实时指标」卡片中直观展示实时 HTTP 请求量、平均延迟、热点缓存命中率与 Go 协程/堆内存占用。

### 4. 前台 PWA 渐进式安装支持
- 新增动态 `/manifest.json`、矢量应用图标 `/pwa-icon.svg` 与网络优先/静态资源缓存 Service Worker `/sw.js`，已接入内置双套 SSR 主题与 Next.js 前台，移动端/桌面浏览器均可一键「添加到主屏幕」以独立全屏 App 形态运行。

### 5. Headless Next.js 15 前台 (`apps/web-next`) 全功能补齐
- 将 `apps/web-next` 从 4 页骨架全面扩充至 **14 个完整 App Router 页面**，新增 `/rank`（多周期排行榜）、`/schedule`（周更追番表）、`/topics` & `/topic/[slug]`（精选专题）、`/actors` & `/actor/[name]`（明星档案库）、`/news` & `/news/[slug]`（影视资讯）、`/gbook`（求片留言板）与 `/user`（完整会员中心：登录/注册/找回密码、签到、卡密核销、积分升级 VIP、历史与收藏），并在 `next.config.ts` 中配置 `/api/v1/*` 与 PWA 端点自动反向代理。

---

## v1.6.0 (2026-12-29) — 生产高并发优化、RBAC 多管理员与运维完成体版

全面补齐生产级高并发承载、采集稳定性、数据安全备份、播放故障自愈与后台工程细节，打造真正的企业级可交付完成体：

### 1. 后台性能与交互体验大升级
- **按需懒加载 + 局部精准刷新**：彻底消除原 `refreshAll()` 每次并发 32 个 HTTP 请求的瓶颈——启动仅拉取核心统计与当前激活页面数据（请求量减少 ~75%），切换业务模块按需懒加载并缓存，保存/翻页仅刷新当前模块。
- **URL Hash 路由同步 (`#/domain/tab`)**：切换任意后台页面自动同步浏览器地址栏，支持 `F5` 刷新留驻当前页以及浏览器前进/后退。
- **全面消除原生 `confirm()` / `prompt()`**：引入与 Arco/Naive 设计系统统一的自定义确认与输入弹窗 (`BaseConfirm.vue`)。
- **补齐编辑抽屉**：为「专题影单 (`topics`)」和「影视资讯 (`articles`)」新增完整右侧滑出编辑抽屉（支持回显并修改专题关联片单与文章正文）。

### 2. 高并发缓存、Gzip 压缩、标准 Cron 与一键数据备份
- **智能 Gzip 压缩中间件**：全站 HTML / JSON / CSS / JS 自动开启 5 级 Gzip 压缩，同时自动透传 SSE 实时流 (`/transcode/events`) 与 WebSocket (`/ws`) 避免缓冲阻塞。
- **Epoch 版本化热点缓存 (`X-OpenVOD-Cache: HIT|MISS`)**：对 `/api/v1/public/bootstrap`、`/home`、`/rankings` 与 SSR 首页 `/`、排行榜 `/rank` 启用内存/Redis 双模热点缓存，后台任何写操作自动 O(1) 递增 Epoch 实时失效，同时支持后台与 `Ctrl+K` 一键手动清缓存 (`POST /api/v1/admin/ops/purge-cache`)。
- **采集引擎工业级加固**：新增零依赖 **标准 5 位 Cron 表达式解析器**（支持 `0 3 * * *`、`*/30 * * * *` 及原有 `@hourly/@every`）、上游 5xx / 网络波动 **3 次指数退避重试**，以及 **4 协程异步海报本地化队列**（不阻塞大库采集吞吐）。
- **一键数据库备份导出 (`GET /api/v1/admin/ops/backup`)**：支持全方言（PostgreSQL / MySQL / SQLite）便携式 **JSON 全量业务备份包** 下载，以及 SQLite 专属 **`VACUUM INTO` 在线热快照 `.db`** 导出。

### 3. 多管理员 RBAC 授权、播放故障自动切线与路由层集成测试
- **多管理员账号与 RBAC 权限分级**：新增 `RequireSuperAdmin` 中间件与后台「多管理员与 RBAC 角色授权」面板；`super_admin` 拥有全权，`editor` 仅限内容片库/采集/审核（自动屏蔽备份导出、全局密钥、2FA/审计与订单核销）。
- **播放器故障自动切线 (Auto-Failover)**：当播放页当前线路遇到 `hls.js` 致命网络/解码错误或源不可用时，自动寻找同集号备用线路无缝切换播放并弹出轻提示横幅。
- **HTTP 路由集成测试 (`internal/httpapi/router_test.go`)**：新增覆盖 Gzip、热点缓存 HIT/MISS 与写失效、RBAC 403 拦截与 JSON 备份导出的全链路 `httptest` 自动化回归测试。

---

## v1.5.0 (2026-12-29) — 现代清爽中后台全面视觉与架构重构版

彻底推翻原有单文件暗黑后台，面向高频站长日常运维重新设计打造 **类 Arco / Naive UI 现代清爽浅色企业级管理控制台**（同步支持一键切换深色护眼模式），并将前端代码彻底模块化拆分重构：

### 1. 现代清爽浅色设计系统与深浅双主题 (`design-system.css`)
- **默认清爽浅色中后台主题**：采用冷静干净的 `#F3F5F9` 画布 + `#FFFFFF` 纯白卡片 + `#E5E8EF` 极细边框 + 企业靛蓝 `#2563EB` 主强调色，全站满足 WCAG AA 4.5:1+ 可读性对比度，所有数据列、ID、热度与价格采用 `tabular-nums` 等宽数字对齐
- **一键深色护眼模式**：顶栏右上角内置浅色/深色主题无缝切换按钮并本地持久化
- **统一 Lucide 线性 SVG 图标体系**：全面引入 `lucide-vue-next`，替代零散文本与原生控件，新增触感滑动开关 (`BaseSwitch`)、居中悬浮 Toast 通知栈 (`ToastStack`，永不遮挡右上角操作栏与抽屉关闭键)

### 2. 顶部一级业务域 + 左侧可折叠二级菜单 + `Ctrl+K` 快捷命令面板
- **6 大顶部一级业务域 (`AdminShell.vue`)**：将 24 个管理功能清晰收拢至 **工作台 / 内容片库 / 片源媒资 / 会员商业 / 运营互动 / 生态安全**，彻底告别冗长拥挤的单列导航，并实时挂载待处理报错工单、求片与待审影评红点角标
- **左侧可折叠二级菜单**：桌面端支持 `224px` 展开态与 `64px` 纯图标窄栏一键切换，移动端自动转为滑出抽屉导航
- **全局 `Ctrl+K` / `⌘K` 快捷命令面板 (`CommandPalette.vue`)**：支持键盘 `↑ ↓ Enter Esc` 模糊秒搜全部 24 个页面、片库影片与高频快捷运维指令（刷新数据 / 点击量刷盘 / 切换主题 / 预览前台）

### 3. 全站右侧滑出抽屉编辑流 (`BaseDrawer.vue`)
- 将影片精修（分 Tab：基础信息 / 商业排期 / TMDB 刮削）、规范化剧集编辑器、网盘下载管理、**完整分类详情与筛选词编辑器**、会员资料编辑、**会员组分分类 5 维权限矩阵**、播放线路配置、采集源与单源策略、资源站精准补片浏览器、远端分类绑定、Goja 插件 JSON 配置与苹果CMS v10 迁移向导全部升级为 **右侧滑出抽屉**，主表上下文清晰可见

### 4. 数据可视化工作台与前端模块化重构
- **全新站长工作台 (`DashboardView.vue`)**：快捷操作条 + 2×3 均衡 KPI 指标卡片 + 各频道分类片量分布条形图 + 运行环境与 SSE 实时通道监控（支持断线 5 秒自动重连）+ 全站热搜 TOP 6 / 缺片告警双栏卡片 + 全新分屏企业级登录页与安装向导 (`AuthViews.vue`)
- **告别 3,500 行单文件**：将原 `App.vue` 彻底拆解为 **17 个高内聚 Vue 3 + TypeScript 模块**（`config/navigation.ts`、`stores/adminStore.ts`、`components/ui/*`、`components/layout/AdminShell.vue`、`views/*`）

---

## v1.4.0 (2026-12-29) — 苹果CMS 真·工业级后台与核心设计深度对齐版

直接逐文件研读开源 `magicblack/maccms10` 后台核心视图源码（`type/`、`user/`、`group/`、`vodplayer/`、`collect/`、`system/`），全面推翻早期简陋表单，对 **6 大核心管理模块与前台联动链路** 完成工业级深度重构：

### 1. 分类管理（完全对齐 `type/index` + `type/info` 并增强）
- **父子二级树形列表 & 实时数据量统计**：支持按模型（`视频 / 资讯 / 明星`）筛选；父分类实时聚合展示自身与全部子分类的影片总数，列表直观缩进 `├ 子分类`，父行内置 **`+ 子分类`** 快捷创建按钮，且删除含子分类的父节点时自动安全拦截
- **表格行内批量快编**：直接在列表表格中修改排序、名称、Slug、状态开关、列表模板、详情模板，一键 `PUT /api/v1/admin/categories/batch` 原子批量提交；支持勾选分类批量启用/停用
- **一键「转移分类数据」(`POST /api/v1/admin/categories/transfer`)**：勾选多个来源分类，将其下全部影片无损迁移至目标分类
- **完整分类编辑弹窗**：支持归属模型 `model_type`、上级分类 `parent_id`、外链跳转 `jump_url`（访问分类页自动 302 跳转）、分类封面 `cover_url`、独立模板覆写（`tpl_list` / `tpl_detail` / `tpl_play`）、每分类独立 SEO（覆写全站模板），以及可视化 **扩展筛选词编辑器 (`FilterSchema` / `type_extend`)**（类型/地区/语言/年代/资源状态/画质版本）
- **SSR 前台二级分类联动**：浏览父分类自动聚合展示其下全部子分类影片，分类页筛选区顶部自动渲染**子分类切换条**，访问子分类时保留同级兄弟子分类导航并继承父分类筛选配置

### 2. 完整后台会员账号管理（对齐 `user/index` + `user/info`）
- 新增独立「**会员账号管理**」面板：支持按关键词（账号/昵称/邮箱/邀请码）、会员组、状态多维检索与分页，展示会员组、VIP 到期时间、当前积分、邀请码与拉新人数、最后登录时间与 IP
- 支持列表**一键封禁/解封状态开关**，编辑弹窗支持修改昵称、邮箱、会员组、**手动调增/扣减积分（自动记入 `point_logs` 审计账本）**、快捷延期 VIP（`+30天` / `+1年` / `清空`）与管理员重置密码

### 3. 会员组「分分类细粒度权限矩阵」+ 多周期积分定价（对齐 `group/info`）
- 会员组升级为苹果CMS 标准 **4 周期积分定价**（`包天 / 包周 / 包月 / 包年`：`points_day/week/month/year`），个人中心 `/user` 同步支持按天/周/月/年多周期自助积分兑换升级
- 新增树形可视化 **分分类权限矩阵配置弹窗 (`category_popedom`)**：按分类精细勾选 `列表页 / 内容页 / 播放页 / 下载页 / 允许试看` 5 维权限，内置 `一键全权 / 允许播放 / 仅列表详情+试看 / 清空全部` 快捷预设，并在 `playback.Service` 播放鉴权链路中实时执行拦截

### 4. 播放线路与解析器深度改造（对齐 `vodplayer/info`）
- 列表升级为支持排序、**行内启用/停用开关**与**完整编辑弹窗**
- 新增 **播放页温馨提示横幅 (`tip`)**（自动展示于播放器上方）与 **单线路 M3U8 去插播广告代理开关 (`enable_ad_filter`)**，支持主解析 + 多条备用解析接口编辑

### 5. 采集源编辑、连通性测试与单源入库策略（对齐 `collect/info`）
- 新增 **「测试接口连通性」(`POST /api/v1/admin/collect/test`)**：实时探测资源站响应延迟、远端分类数并自动识别 **JSON / XML 协议**
- 新增完整采集源编辑弹窗与单源独立 `SyncPolicy`：**附加请求参数 (`attach_param`)、入库模式 (`0=新增+更新 / 1=仅新增 / 2=仅更新`)、限定采集播放器代码 (`filter_from`)、限定采集年份 (`filter_year`) 与单源封面本地化开关 (`sync_pic_opt`)**

### 6. UGC 审核治理、敏感词库与站点安全开关（对齐 `system/configcomment` + `configuser`）
- 新增全站治理配置（`GET/PUT /api/v1/admin/governance`）：支持评论/弹幕总开关、**影评先审后发 (`comment_audit`)**、评论/求片强制登录、**开放/关闭新会员注册 (`allow_register`)**、**全站维护模式 (`maintenance_mode` 前台返回 503 维护公告页、后台正常运维)** 以及全局 **敏感词自动打码 (`***`)**
- 后台「影评审核」面板新增 `已发布 / 待审核` 状态标签与一键 **「审核通过」** 按钮
- 完整提供 PostgreSQL / MySQL 8 / SQLite 三端 `000006_v1_4_maccms_admin_craft.sql` 升级迁移脚本

---

## v1.3.0 (2026-12-29) — 全模块深度产品设计重构版

不再止步于功能清单对齐，而是逐一深度拆解并重构每个模块的底层数据模型、权限矩阵、采集工作流与前后台交互体验：

### 1. 热度榜单系统设计（日/周/月自动滚清 + 独立 `/rank` + 顶踩互动）
- `HitsBuffer` 内置跨日 / 跨 ISO 周 / 跨月自动清零机制（持久化重置游标，重启绝不重复清零），真正驱动「今日热播榜 / 本周飙升榜 / 本月人气榜 / 高分口碑榜」
- 新增独立榜单中心 `/rank`（全站 Top 20 金银铜牌排行 + 各大频道 Top 10 榜单）
- 影片详情页新增「顶 / 踩」实时互动投票 (`up_count` / `down_count`)，片库页新增 A-Z 首字母索引与日/周/高分排序

### 2. 多级会员组权限矩阵与积分经济闭环（`member_groups` + `point_logs`）
- 新增可配置的 4 级会员组（游客 / 普通会员 / 白银 VIP / 黄金至尊 VIP），精细控制：**免 VIP 剧集限制、允许网盘下载、全站免广告 (`ad_free`)、全局试看秒数 (`trysee_sec`)、TVOD 点播折扣 (`discount_pct`) 与积分自助升级价 (`upgrade_points`)**
- 打通真正完整的积分闭环：**每日连签 / 邀请裂变 / 卡密充值 → 积累积分 → 个人中心自助兑换 VIP 会员组 或 按片积分解锁 (`points_play`) → 全链路记录 `point_logs` 积分收支账本**

### 3. 采集引擎深度工作流（精准补片 + 智能分类匹配 + 豆瓣ID查重 + 重名无损合并）
- **资源站实时预浏览 & 精准补片**：后台直接检索上游 MacCMS 资源站，勾选指定单部影片精准采入本地分类（5 秒响应求片留言！）
- **智能一键匹配分类 (`auto-map`)**：自动识别远端 `动作片/国产剧/日漫/大陆综艺` 等分类并映射至本地，自动跳过伦理垃圾分类
- **豆瓣 ID 优先去重 + 重名排查一键无损合并**：后台扫描库中重名影片，一键将重复记录的线路、剧集、网盘下载与热度无损聚合到主影片

### 4. 独立明星档案库与动态 SEO 变量模板引擎
- 新增 `actors` 独立档案表（真实肖像、外文名、性别、地区、职业、生日、中文生平、首字母 A-Z、人气与收藏数），支持 **TMDB 人物一键刮削 (`ScrapeActor`)** 与 `/actors` 职业/地区/字母多维筛选
- 新增 **动态 SEO 变量模板引擎 (`seo.templates`)**：后台可视化定制首页、分类页、详情页、播放页、资讯页、明星页的 Title / Keywords / Description 模板（支持 `{site_name}` `{title}` `{remarks}` `{year}` `{region}` `{category}` `{actors}` `{directors}` `{episode}`），全站自动注入 `<meta>` 与 OpenGraph 标签

### 5. 影院级前台交互与管理后台信息架构重构
- **SSR 前台体验大升级**：导航栏实时搜索下拉联想 + 热搜直达；影片详情页电影级 **Backdrop 剧照毛玻璃头图**；详情页与播放页全面升级为 **多线路 Tab 切换 + 正序/倒序一键翻转选集**
- **Vue 3 管理后台重构**：左侧菜单按 **6 大业务域分组导航**；影片列表新增海报缩略图、日/总热度、分类/状态筛选与完整分页器；新增「重名查重合并」「会员组与积分」「明星档案库」「SEO 模板与一键刷盘/重建索引维护」四大核心面板
- 数据库扩展至 **39 张规范化表**，完整同步 PostgreSQL / MySQL 8 / SQLite 三端 `000005_v1_3_deep_design.sql` 升级脚本

---

## v1.2.0 (2026-12-29) — 深度对标并超越苹果CMS v10（站长运营终极进化版）

深入吸收苹果CMS v10 在影视站长日常运营中的核心精华，并结合 Go 规范化架构重构升级，彻底补齐采集净化、批量运维、网盘下载、多解析降级、资讯明星 SEO 矩阵与站长防失联运营闭环：

### 1. 苹果CMS 级采集治理与火车头推送
- **采集过滤词黑名单 (`filter_keywords`)**：命中 `预告片/花絮/伦理/抢先版` 等垃圾关键词自动跳过不入库
- **文本广告清洗与字段替换 (`replace_rules`)**：入库前按 `旧词=新词` 规则自动清除资源站标题/简介中的赌博水印与推广域名
- **二次更新白名单 (`update_fields`)**：精细控制重复命中影片时仅更新剧集/备注/网盘，防止覆盖人工润色的海报与简介
- **冷启动随机初始点击量 & 初始状态**：支持按区间（如 `200~2000`）生成新片初始热度，支持设为直接发布或入草稿箱审核
- **断点续采 (`start_page` / `last_cursor`)**：大库采集中断自动记录页码游标，后台一键从指定页码续采
- **网盘 / 磁力同步采集 & 独立规范化下载表 (`video_downloads`)**：自动解析 `vod_down_from` / `vod_down_url` 中的夸克、百度、阿里云盘、磁力链与提取码
- **火车头 (Locoy) / Python 爬虫外部推送入库接口**：新增密钥鉴权的 `POST /api/v1/public/collect/push`（同时兼容 JSON 与表单提交），无缝接入苹果CMS 生态采集规则

### 2. 播放容灾与站长批量运维
- **多解析接口自动切换 (`fallback_parsers`)**：解析线路支持配置主解析 + 多条备用解析接口，前台播放页一键切换防卡顿/失效
- **播放页一键报错反馈工单 (`video_reports`)**：访客遇黑屏、错集、画质或字幕问题可直接提交报错工单，直达后台「报错与求片」面板跟踪修复
- **影片列表批量操作 (`POST /api/v1/admin/videos/batch`)**：勾选影片一键执行批量上线/下架、转移分类、设首页推荐、全集设 VIP / 取消 VIP、批量生成随机点击量与批量删除

### 3. SEO 流量矩阵与站长运营工具
- **独立影视资讯 / 影评解说模块 (`articles` + `/news` + `/news/{slug}`)**：支持关联影片、Schema.org `NewsArticle` JSON-LD，自动纳入 `/sitemap-pages.xml` 补齐长尾词收录
- **明星 / 导演作品聚合库 (`/actors` + `/actor/{name}`)**：自动汇聚全站导演与主演作品图谱，详情页演职员名字自动转为 SEO 内链
- **独立求片留言板 (`/gbook`)**：访客在线求片/提建议，管理员后台一键回复并标记「已补片」
- **全站 SEO 友情链接 (`friend_links`) + 首页防失联弹窗公告 (`site_popup`)**：后台可视化管理页脚友链与版本化防失联弹窗（支持修改版本号全量重弹），同步整合 TMDB / 易支付 / Stripe 全局密钥配置页
- 数据库扩展至 **36 张规范化表**，同步提供 PostgreSQL / MySQL 8 / SQLite 三端 `000004_v1_2_maccms_parity.sql` 升级脚本

---

## v1.1.0 (2026-12-29) — 官方应用商店、生态增长与商业化大升级

### 1. 官方插件应用商店 (Official Plugin Marketplace)
- 升级 Goja JS 插件引擎：新增权限受控的宿主机桥接 (`HostBridges`)、公开扩展路由 (`openvod.route` -> `/ext/{pluginID}/*`)、管理员专用路由 (`openvod.adminRoute` -> `/api/v1/admin/plugins/{pluginID}/call/*`)，以及商店一键安装/卸载 (`store/registry.json` + `store/plugins/*`)
- **4 款内置官方应用商店插件（按需一键安装，核心保持极致轻盈）**：
  - `tvbox-source`：**TVBox / 影视仓兼容源接口**，安装后立即暴露 `/ext/tvbox-source/vod` 标准协议，支持 `ac=list` / `ac=detail` / 分类 / 关键词 / 多线路剧集与防盗链 Access Token
  - `maccms-v10-migrator`：**苹果CMS v10 一键无损迁移器**，支持直连旧站 MySQL (`mac_type`/`mac_vod`/`mac_user`) 或导入离线 JSON 快照，自动将 `$$$/#/$` 拼接文本拆解为规范化多线路剧集表，支持 Dry-Run 演练预览与后台迁移向导 UI
  - `seo-indexnow-push`：影片发布后自动向 IndexNow / Bing 提交 URL 加速收录
  - `webhook-notifier`：监听死链巡检 (`health.dead_link`)、订单收款 (`order.paid`) 与转码完成 (`transcode.completed`)，实时推送到 Telegram / 飞书 / 钉钉群机器人

### 2. 站长效率工具套件
- **TMDB 智能刮削器**：影片编辑弹窗内置一键刮削，自动拉取 `zh-CN` 高清海报、背景剧照、演职员、类型、评分与剧情简介，并自动加字段锁防止后续采集覆盖
- **工业级 SEO 套件**：自动生成 `/robots.txt`、千万级分片 Sitemap（`/sitemap.xml`、`/sitemap-pages.xml`、`/sitemap-videos-{page}.xml` 每片 5000 条）以及影片详情页 Schema.org `Movie` / `TVSeries` JSON-LD 结构化数据
- **片源死链并发巡检器**：8 协程并发 SSRF 安全探活，自动校验 HTTP 2xx 与 `#EXTM3U` 响应头，统计线路健康度、落盘 `link_health_checks` 并自动触发插件告警钩子

### 3. 高留存观影与运营体验
- **WebSocket 一起看放映厅 (`/party/{code}`)**：一键发起多人同步放映室，实时同步播放 / 暂停 / 进度条拖拽 / 倍速与群聊弹幕
- **追番 / 追剧周更日历 (`/schedule`)**：周一至周日可视化排期切换
- **编辑精选专题影单 (`/topics`、`/topic/{slug}`)**：支持后台自定义专题封面、简介与精选片单关联
- **全站热搜榜与缺片告警洞察 (`search_keywords`)**：自动记录用户搜索热度与 0 结果搜索词，精准发现站内缺片需求

### 4. 商业化与裂变增长闭环
- **在线订单与支付网关 (`orders`)**：支持易支付 (Epay MD5 签名校验)、Stripe (HMAC-SHA256 Webhook 校验) 及后台人工确认到账，原子发放 VIP / 积分 / 单部点播权益并触发 `order.paid` 插件钩子
- **单部付费点播 (TVOD, `user_purchases`)**：支持按影片设置单独付费点播价（分），未购用户按试看秒数或付费墙拦截，支付成功后永久解锁观看
- **每日连签奖励 (`user_checkins`)**：连续签到阶梯递增积分（基础 10 分 + 连签加成最高 40 分/日）
- **邀请好友裂变 (`referrals`)**：专属邀请码与 `?ref=` 链接自动捕获，好友注册成功立即奖励邀请人 +3 天 VIP 与 +50 积分
- 数据库扩展至 **31 张规范化表**，完整同步 PostgreSQL / MySQL 8 / SQLite 三端 `000003_v1_1_features.sql` 迁移脚本

---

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
