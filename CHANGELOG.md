# Changelog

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
