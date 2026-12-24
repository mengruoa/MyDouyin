# MyDouyin（精简分支）

基于 Go 与 [MyGo](https://github.com/egoist/mygo) 的原生桌面客户端，当前版本 **0.1.0**。界面与文档仅提供简体中文。

## 保留的模式

桌面端在单窗口内提供以下内置模式：

| 模式 | 说明 |
| --- | --- |
| **抖音（MyDouyin）** | 推荐 / 精选、搜索、直播、评论、私信、下载与账号管理 |
| **红果短剧（MyHongguo）** | 短剧与漫剧、追剧、历史、搜索与播放 |
| **TikTok（MyTikTok）** | For You、关注、搜索、字幕译中等 |
| **哔哩哔哩（MyBili）** | 推荐、动态、搜索、视频 / 番剧 / 直播播放、下载、弹幕与账号 |
| **YouTube（MyYouTube）** | 搜索、播放、字幕、音轨、登录与下载 |
| **影视（MyTV / TVBox）** | TVBox 订阅、网盘、直播、搜索与外部播放器 |
| **番茄小说（MyFanqie）** | 免费章节阅读、书架、评论、听书与自定义书源 |
| **聚合直播（MyLive）** | 虎牙 / 斗鱼 / B 站 / 抖音直播与多宫格同看 |
| **喜马拉雅（MyXimalaya）** | 有声书、播客、文稿、历史与后台播放 |

> MyDouyin 是个人开源项目，与上述平台及其关联公司没有任何官方关系。所有数据保存在本地，无遥测；请仅使用个人账号并遵守平台条款。MyTV 不内置片源；MyFanqie 仅阅读免费章节，不绕过付费鉴权。

## 0.1.0 精简范围

本版本是在上游历史基础上的清理重发，**不包含**以下已删除能力：

- 人人视频（MyRenren）模式及其登录、播放、历史、弹幕与界面。
- 分屏、副屏独立窗口、弹出副窗、多窗口模式、小窗 / 画中画（PiP）及切走自动小窗。
- 客厅电视伴侣、桌面伴侣服务端 / 客户端、Android TV 伴侣同步、独立伴侣服务与 Docker 部署。
- 第三方插件系统、插件市场、懂片帝 / 网络电台插件、插件模式与相关 CLI。
- 英文界面与英文翻译表、双语语言切换；仅保留简体中文。
- 上游更新日志、同步台账与全部自动化测试代码及测试夹具。

保留的核心播放、登录、平台客户端与单窗口桌面主流程继续可用，包括 Windows 播放 / 音频 / 登录风控等修复。

## 构建（Windows）

需要 Go 1.27.3+（仓库通过 `go tool mygo` 使用 MyGo 工具链）：

```powershell
go build ./...
go vet ./...
go tool mygo build -platform windows/amd64 -o build.noindex/release
```

生成的 Windows 可执行文件位于 `build.noindex/release/windows-amd64/MyDouyin.exe`。

## 文档

- [更新说明](CHANGELOG.md)
- [路线图](ROADMAP.md)
- [进度记录](PROGRESS.md)
- [性能记录](PERFORMANCE.md)
- 各保留模式的使用指南见 `guides/` 目录。

## 许可

本项目基于 [Apache License 2.0](LICENSE) 开源。第三方依赖与素材的许可见 [NOTICE](NOTICE) 与各自仓库。
