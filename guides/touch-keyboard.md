# Windows 触屏键盘

本客户端在 Windows 平板上为触屏外壳的弹幕输入框、搜索框、评论与私信输入框提供系统触屏键盘支持。

- 手指点按文本输入框时，应用会请求系统触屏键盘（TabTip / 触摸键盘）；输入框失焦后收起。
- 可设置环境变量 `DY_TOUCH_KEYBOARD=system` 使用系统默认行为；默认手动模式通过 `ShellExecute(TabTip.exe)` 弹出键盘。
- 实现位于 `internal/app/softkeyboard.go`、`softkeyboard_windows.go`，MyGo 的 Windows 补丁位于 `third_party/mygo` 的 Windows 相关文件。
- 仅 Windows 支持该能力，其他平台实现已删除。
