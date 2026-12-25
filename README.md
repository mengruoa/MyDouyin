# MyDouyin（Windows 触屏版）

基于 Go 与 [MyGo](https://github.com/egoist/mygo) 的 Windows 原生客户端，当前版本 **0.1.0**。界面与文档仅提供简体中文；产品只保留 Windows 桌面端和统一触屏播放器外壳，不再包含 Android / TV、iOS、macOS、Linux、Web、Docker 等平台源码或构建资源。

## 保留的模式

| 模式 | 说明 |
| --- | --- |
| **抖音（MyDouyin）** | 推荐 / 精选、搜索、直播、评论、私信、下载与账号管理 |
| **TikTok（MyTikTok）** | For You、关注、搜索、字幕译中等，与抖音共用触屏舞台 |
| **红果短剧（MyHongguo）** | 短剧与漫剧、追剧、历史、搜索、弹幕与选集 |
| **哔哩哔哩（MyBili）** | 推荐、动态、搜索、视频 / 番剧 / 直播、弹幕、字幕、清晰度、倍速、合集与评论 |
| **YouTube（MyYouTube）** | 搜索、播放、字幕、音轨、清晰度、倍速、章节、合辑与评论 |
| **影视（MyTV / TVBox）** | TVBox 订阅、网盘、直播、搜索；播放、选集、线路、清晰度、音轨、字幕、倍速与外部播放 |
| **聚合直播（MyLive）** | 虎牙 / 斗鱼 / B 站 / 抖音直播订阅、搜索、单直播间播放、清晰度 / 线路与实时弹幕 |
| **番茄小说（MyFanqie）** | 免费章节阅读、书架、评论、听书与自定义书源 |
| **喜马拉雅（MyXimalaya）** | 有声书、播客、文稿、历史与后台播放 |

## 统一触屏播放器

- 所有保留模式只使用触屏外壳（`internal/app/shell.go` 与 `shell_*.go`）绘制播放器界面：中央画面、底部简介、右侧互动栏、底栏与进度条。
- 支持点按显示/隐藏控件、双击播放/暂停、左右拖动进度、双指缩放、长按倍速、亮度与音量滑块、锁定播放器。
- 支持各模式已有能力：抖音 / 红果 / B 站的弹幕、清晰度、字幕、倍速、章节、选集（合集）与互动；YouTube 的清晰度、字幕、音轨、倍速、章节、合辑与评论；MyTV 的清晰度 / 直播线路、音轨、字幕、倍速、选集、线路 / 片源切换与外部播放；MyLive 的清晰度 / 线路、实时弹幕、互动与复位。
- 原桌面播放器、独立视频窗口、多窗口 / 分屏 / 副屏 / 小窗（PiP）均已删除，不提供回退入口。

## 已删除内容

- 非 Windows 平台源码与资源：`tv/android`（Kotlin）、`internal/core`（Android TV 无头核心）、macOS / Linux 专用媒体与系统后端、Darwin 原生视频命令、Android / 跨平台构建与发布脚本、Docker 配置、旧站点部署脚本。
- `third_party/mygo` 仅保留 Windows 编译依赖闭包内的 Go 文件、嵌入式运行资源与许可证；非 Windows 后端、移动端 / Web 运行时、文档、脚本与测试均删除。
- 残留旧功能与命名：人人视频、懂片帝 / 插件、客厅伴侣、分屏 / 副屏 / 多窗口 / 小窗、独立 B 站视频窗口与 MyLive 独立窗口宿主、旧上游日志、英文文档与英文翻译表。

> MyDouyin 是个人开源项目，与上述平台及其关联公司没有任何官方关系。所有数据保存在本地，无遥测；请仅使用个人账号并遵守平台条款。MyTV 不内置片源；MyFanqie 仅阅读免费章节，不绕过付费鉴权。

## 构建（Windows）

需要 Go 1.27.3+ 与 Java 21（仅 MyTV 的可选 T3 源引擎需要）：

```powershell
go build ./...
go vet ./...
go tool mygo build -platform windows/amd64 -o build.noindex/touch-only
```

生成的 Windows 可执行文件位于 `build.noindex/touch-only/windows-amd64/MyDouyin.exe`。

## 文档

- [更新说明](CHANGELOG.md)
- 各模式与触屏操作说明见 `guides/` 目录。

## 许可

本项目基于 [Apache License 2.0](LICENSE) 开源。第三方依赖与素材的许可见 [NOTICE](NOTICE) 与各自仓库。
