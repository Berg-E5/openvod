# OpenVOD Mobile — 官方原生 Flutter 影视客户端

基于 **Flutter 3** 开发的跨平台原生影院客户端（Android / iOS），原生直连 OpenVOD CMS `/api/v1/*` 开放接口。

## 核心特性
- **原生硬件解码播放**：Android 底层采用 Google Media3 **ExoPlayer**、iOS 采用 **AVPlayer** 原生硬解 `.m3u8` / `.mp4` 流媒体；遇到 `parser_iframe` 网页分享线路自动无缝切入内嵌 WebView 播放。
- **影院级交互手势**：左滑柔光亮度、右滑音量、横滑精准快进/快退、双击暂停、**长按屏幕 2.0x 极速倍速**、屏幕锁防误触、横竖屏全屏切换与跳过片头。
- **高可用与防失联**：10 秒首帧加载看门狗自动切换备用线路；内置多备用 API 域名自动探测；启动时通过 `/api/v1/public/app/config` 自动检查新版本。
- **实时弹幕与续播**：支持弹幕开关、实时发射上屏、游客本地继续观看进度条，以及会员登录/注册/签到/卡密兑换与云端历史同步。

## 方式一：GitHub Actions 云端一键编译签名 APK（推荐，免本地装 Android Studio）
1. 在 GitHub 仓库点击 **Actions → Build Mobile APK → Run workflow**，可自定义：
   - `api_base_url`：默认 `https://lumavod.com`
   - `app_name`：默认 `光影点播`
   - `app_id`：默认 `com.lumavod.app`
2. 每次推送 `v*` 版本标签时，Release 工作流也会自动产出已签名的 `openvod-android-<tag>.apk` 并附带在 GitHub Release 中。

## 方式二：本地开发与构建
```bash
cd apps/mobile
flutter create --platforms=android,ios --project-name openvod_mobile --org com.lumavod.app .
flutter pub get
flutter test
flutter build apk --release \
  --dart-define=API_BASE_URL=https://lumavod.com \
  --dart-define=APP_NAME=光影点播
```
