# OpenVOD 主题开发手册（Pongo2 SSR 规范）

OpenVOD 内置基于 Django/Jinja2 语法的 **Pongo2** 模板引擎，支持将主题打包为 `.zip` 在管理后台一键热安装与零重启切换。

## 1. 标准主题目录结构

```text
my-theme/
├── theme.json          # 必须：主题元信息与后台可视化表单 Schema
├── layouts/
│   └── base.html       # 基础布局（导航、搜索、登录弹窗、页脚）
├── pages/
│   ├── home.html       # 首页
│   ├── category.html   # 分类筛选与搜索结果页
│   ├── detail.html     # 影片详情、选集与影评页
│   ├── play.html       # 播放器与弹幕页
│   └── user.html       # 会员中心（VIP、卡密兑换、续播、收藏）
└── static/
    └── style.css       # 静态资源，挂载于 /theme-assets/*
```

## 2. `theme.json` 配置 Schema

后台会根据 `settings_schema` 自动生成可视化配置表单，保存后在所有模板中通过 `{{ theme_settings.<key> }}` 直接读取：

```json
{
  "id": "my-cinema",
  "name": "我的影院主题",
  "version": "1.0.0",
  "engine": "pongo2",
  "author": "YourName",
  "settings_schema": [
    { "key": "site_title", "label": "站点标题", "type": "string", "default": "OpenVOD" },
    { "key": "primary_color", "label": "品牌主色", "type": "color", "default": "#E11D48" }
  ]
}
```

## 3. 内置模板上下文变量

- `site.Categories`：可见导航分类列表
- `ads.home_top` / `ads.detail_banner` / `ads.player_top`：后台启用的广告位 HTML（使用 `|safe` 输出）
- `home.Featured` / `home.Latest` / `home.Hot` / `home.Sections`：首页聚合片单
- `detail.Video` / `detail.PlayLines` / `detail.Related`：影片详情与按线路分组的剧集
- `manifest`：当前播放清单（`VideoTitle`, `EpisodeTitle`, `NextEpisodeID`, `Playback`）

## 4. 打包与发布

直接将目录压缩为 `my-cinema.zip`（确保压缩包根目录或单层子目录下包含 `theme.json`），进入后台 **主题与热切换 -> 上传主题 .zip 包** 即可秒级安装。
