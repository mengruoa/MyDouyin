# 合并 upstream 0.3.13 的记录

本分支是触控版（0.4.x），基于 upstream 0.3.4。本次把 `origin/main` 的 0.3.13 合并进来。

## 已合并

- upstream 0.3.5–0.3.13 的全部非触控功能：多窗口播放器、全局默认倍速、B 站 DASH/直播修复、红果云同步、番茄排版、抖音私信/通知、搜索联想防抖、更新器重查、诊断导出等。
- `42a7d959` DASH 音频分段 TS 计数连续修复（先单独 cherry-pick）。
- 英文翻译拆表：采用 upstream 的 `mergeEnText` 结构，把本分支独有的 48 个键放进 `i18n_en_touch.go`，避免重复键 panic。
- 上游 `长按前进倍速`（键盘 →）与本分支 `长按倍速`（手指按住画面）并存：键盘走 `boostRateValue()`，手指走 `boostSpeed()`，两套设置互不覆盖。
- 上游托盘 `SetVisible` 以最小改动反向移植进 vendored mygo（见 `third_party/mygo/PATCH.md`）。`NewSessionWithOptions` 等较新 mygo API 未移植，海外网页会话在本分支仍用无代理会话。

## 因触控冲突而未合并 / 保留本分支行为

- **品牌菜单**：保留本分支 `brand_menu.go`；upstream `mode.go` 里的 `brandMenu`/`brandActions` 不合并（只保留 `quitConfirmDialog`）。
- **嵌入式侧栏**：Windows 上侧栏是窗口自己的一列，播放时不滑走。`dockAway()` 保留 `embeddedDock` 守卫；因此 upstream 的 `TestDockAwayBrowse`、`TestDouyinFullscreenLeftEdgeShowsDouyinSidebar`、`TestDockBackToTopBiliAndYouTubeGrids` 在 Windows 上会失败，这是预期的，不是回归。
- **视频渲染**：保留 `renderStageVideo`（捏合缩放/适应），不用 upstream 的 `surface.video(...)/mainVideo.video(...)`。
- **HUD/指针手势**：保留 `shell.barHidden`、`anyPanel()`、指针移动唤回控制栏、触屏日志；`wantClear` 等已删除的旧签名改用 upstream 的 `want`。
- **触屏播放器外壳**：B 站、红果、YouTube 的外壳分支保留，且外壳优先于 upstream 的沉浸/网页全屏分支。

## 验证

- `go build . ./internal/...` 通过。
- 定向测试 `TestEnglishHasEveryString|TestManualKeyboard|TestTextFocus|TestTouch|TestBoost|TestShell|TestIndicatorTray|TestOverseasSession|TestPlayEnd` 通过。
- `go test -short ./internal/app` 仅上述“嵌入式侧栏”三项预期失败。
- 完整 `go test -short . ./internal/...` 在 300 秒工具上限内未跑完；`cmd/drama-preview` 缺少 `clips/*.mp4` 测试素材，与本次合并无关。
