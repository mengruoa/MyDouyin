# 更新说明

## 0.1.0

> 精简重发的首个版本（仅简体中文、仅 Windows、单窗口触屏客户端）。所有保留模式统一到触屏播放器外壳；原桌面播放器界面、独立窗口宿主、非 Windows 平台源码、残留旧功能命名与文档已彻底删除。

### 统一触屏播放器

- **外壳成为唯一播放器界面**：抖音、TikTok、红果、哔哩哔哩（含直播）强制使用触屏外壳，原桌面播放器底栏、进度条、右键/悬浮菜单、侧边抽屉回退分支和「触屏播放器外壳」开关已删除；不再保留旧播放器作为回退。
- **YouTube 触屏适配**：新增 `shell_youtube.go`，由外壳提供播放/暂停、点按控件、双击暂停、拖动进度、双指缩放、长按倍速、亮度、音量、锁定；底栏/简介可切换清晰度、字幕（含 AI 字幕）、音轨、章节、倍速、合辑选集、稍后再看；右侧栏可点赞、打开评论面板、复制链接、订阅、下载与浏览器打开。
- **MyTV（TVBox）触屏适配**：新增 `shell_tv.go`，支持 VOD 与直播；播放/暂停、拖动进度、倍速、音量、全屏、亮度、锁定、清晰度（直播线路）、多音轨、外挂/内嵌/AI 字幕、选集；⋯ 菜单提供线路切换、同片多片源、4K 海外源、在线搜索字幕、收藏与外部播放。
- **MyLive（聚合直播）触屏适配**：移除多宫格 / 分屏桌面网格，改为单直播间触屏舞台；支持播放/暂停、复位、实时弹幕开关与输入、互动抽屉、清晰度与线路选择、音量、全屏、亮度、锁定及直播信息。
- **共用组件**：外壳新增可选音轨菜单与「⋯」模式扩展动作；抖音、红果、B 站的弹幕、选集、评论、清晰度、字幕、章节、倍速、稍后再看、投币等保持可用。

### 删除旧播放器与残留脚手架

- **旧桌面播放器 UI**：删除抖音旧标题/侧栏/底栏/图文控制条、B 站旧控制栏/进度/菜单/经典抽屉头/详情抽屉、红果旧控制栏/进度/菜单、B 站直播旧顶栏与底栏、YouTube 旧舞台/控制栏/菜单/抽屉、MyTV 旧舞台/控制栏/菜单/选集抽屉/投屏菜单、MyLive 旧多宫格舞台与窗口宿主。
- **独立窗口宿主**：删除 `internal/app/bili_window.go`、`internal/app/live_window.go` 及其引用；B 站与 MyLive 不再有独立窗口、多窗口管理、窗口尺寸设置、分屏或小窗代码路径。
- **旧功能**：彻底删除人人视频、懂片帝 / 插件系统、客厅伴侣、分屏 / 副屏 / 多窗口 / 小窗（PiP）、英文翻译表与英文文档；相关菜单、快捷键、设置与文案不再残留。
- **旧上游日志与不实文档**：删除 `ROADMAP.md`、`PROGRESS.md`、`PERFORMANCE.md`、`CONTRIBUTING.md` 等旧记录与英文说明，指南重写为 Windows 触屏版实际能力。

### 删除非 Windows 平台

- **Android / TV**：删除整个 `tv/android`（Gradle、Kotlin、Android 资源与旧模式图标）、`internal/core`（Android TV 无头 HTTP/WebSocket 核心）、`cmd/tvcore`、`internal/tvbox/android_spider.go` 及 Android 原生桥接回退；清理 `internal/drama` 等未被 Windows 产品调用的代码。
- **其他平台**：删除 `cmd/nativevideo`（Darwin）、`internal/app/heic_darwin.go`、`internal/media` 的 Darwin / Linux / GStreamer / AVFoundation 后端、Darwin/Linux 系统代理、响度、音乐、字幕、图层与平台文件；删除 `internal/fq/tts` 的 Darwin/Linux 后端、`internal/tiktok/dpapi_other.go` 等非 Windows 文件。
- **构建与部署**：删除 `.dockerignore`、Android TV 构建脚本、跨平台发布脚本、站点 / 配置 / 引擎发布脚本与旧构建脚本；仅保留 Windows 构建脚本与安装器片段。
- **third_party/mygo 精简**：仅保留 Windows 下 `go build ./...` 与 `go tool mygo build` 编译依赖闭包中的 Go 文件、嵌入式运行资源、`LICENSE`、`go.mod`、`go.sum`；删除 728 个非 Windows 后端、移动端 / Web 运行时、文档、脚本与测试文件。

### 兼容性说明

- 仅支持 Windows；界面、帮助与文档仅简体中文。
- 不再提供 Android / TV、iOS、macOS、Linux、Web、Docker、客厅伴侣、插件、分屏、多窗口、小窗或旧桌面播放器入口；不存在隐藏开关。
- MyTV 的 T3 源引擎仅作为 Windows 可选的本地 JVM 引擎保留，不再使用旧伴侣命名或 Android 原生桥接；纯 Go 的 CMS / T4 源、网盘与直播无需该引擎。
