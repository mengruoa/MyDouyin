# Windows 触摸键盘：诊断记录与结论

本文留存 0.4.3 之后针对 Windows 11 平板触摸键盘的调查。结论先行：**本机的 system（跟随 caret）模式不可用，保留 manual（应用主动启动 TabTip）模式；失焦自动收起在本机无法可靠实现，与 PiliPlus 搜索框的行为一致。**

## 设备与现象

- Windows 11 24H2（10.0.26100），平板形态但**插着键盘**。
- 手指点自绘输入框：键盘能弹出（manual 模式），但输入框失焦/离开页面后键盘不自动收起。
- 键盘自带 ✕ 关闭后，再失焦不会重新弹出（已由 `tapWasEditing` 修复）。
- 设置 `DY_TOUCH_KEYBOARD=system` 后：键盘只闪不到 1 秒就消失。

## PiliPlus 是怎么做的（不是“黑科技”）

[PiliPlus](https://github.com/bggRGjQaUbCoE/PiliPlus) 是 Flutter 应用，它**没有**自己开关触摸键盘：

- Flutter Windows 引擎把 `TextInput.show` / `TextInput.hide` 明确实现为空操作：
  [text_input_plugin.cc](https://github.com/flutter/engine/blob/main/shell/platform/windows/text_input_plugin.cc)。
- 键盘由 Windows 的 IME/caret 机制驱动：引擎在光标处放一个 1×1 系统 caret，处理 `WM_IME_SETCONTEXT`、`WM_IME_STARTCOMPOSITION`、`WM_IME_ENDCOMPOSITION`：
  [text_input_manager.cc](https://github.com/flutter/engine/blob/main/shell/platform/windows/text_input_manager.cc)、
  [flutter_window.cc](https://github.com/flutter/engine/blob/main/shell/platform/windows/flutter_window.cc)。
- `EditableText` 聚焦时 `TextInput.attach` + `show()`，失焦/销毁时 `close()` → `TextInput.clearClient` → 引擎中止输入法组合。

所以 PiliPlus 看到的“奇葩”行为其实是 Flutter + Windows 11 的固有表现：

| 场景 | 表现 | 原因 |
|---|---|---|
| 每个文本框要再点一下才弹 | 第一下只给焦点，第二下才走 `requestKeyboard()`；Windows 在插键盘时不会为程序化焦点自动弹触摸键盘 | Flutter 手势 + Windows 策略 |
| 搜索框失焦键盘不收 | 搜索页 `autofocus: true`，`FocusNode` 存在 controller 里；点不可聚焦区域不会移走 Flutter 焦点；提交后返回还会 `requestFocus()` | 焦点从未真正离开；`hide` 又是空操作 |
| 评论/弹幕离开页面自动收 | 页面是独立路由/浮层，销毁时 `EditableText.dispose()` 关闭输入连接；`chat_bottom_container` 切到表情/更多面板时显式 `unfocus()` | 页面生命周期 + 显式焦点管理，不是键盘 API |

参考 PiliPlus 仓库的 `lib/pages/common/search/common_search_page.dart`、`lib/pages/search/controller.dart`、`lib/pages/common/publish/common_publish_page.dart`，以及其 fork 的 `chat_bottom_container/lib/panel_container.dart`（调查时浅克隆在工作区 `.research/PiliPlus` 与 `.research/flutter_chat_packages`，不在本仓库内）。

## MyDouyin 的两套模式

- **manual（默认）**：`DY_TOUCH_KEYBOARD` 非 `system`。手指点文本框时由应用 `ShellExecute(TabTip.exe)` 弹键盘；失焦后理论上再启动一次 toggle 收起。代码见 [softkeyboard.go](../internal/app/softkeyboard.go)、[softkeyboard_windows.go](../internal/app/softkeyboard_windows.go)。
- **system**：`DY_TOUCH_KEYBOARD=system`。不启动 TabTip，完全依赖框架的系统 caret：
  [surface.go](../third_party/mygo/internal/windows/surface.go#L698-L747) 在聚焦时 `CreateCaret`，失焦 500ms（`caretHold`）后 `DestroyCaret`。

## 实测记录

### 键盘弹起时的窗口枚举（`kbprobe`）

键盘可见时，键盘程序名下只有 TextInputHost 的全屏宿主窗口（如 `0x30376`，`1440×960`，`Windows.UI.Core.CoreWindow`）；**没有任何子窗口**。Windows 11 的触摸键盘画在这个全屏宿主内部，没有可枚举的键盘 HWND。因此：

- `keyboardShown()` 永远读不到“键盘弹着”，manual 模式的失焦收起条件不成立。
- UIA 枚举不到键盘的关闭按钮。
- 给宿主发 `WM_CLOSE` 返回 **Access is denied**（UIPI，宿主是高完整性进程）。

### WinRT / COM 尝试

- WinRT `InputPane`（`OccludedRect` + `TryHide`）在本机 `RoGetActivationFactory` 返回 `0x8000001D`（`RO_E_CLOSED`）；强行调用 vtable 会崩进程。代码已删除，**不要再引入**。
- `ITipInvocation` 探针用 `CLSCTX_INPROC_SERVER` 得到 `REGDB_E_CLASSNOTREG`（CLSID 注册为 `UIHostNoLaunch Class`，只有 AppID）；`CLSCTX_LOCAL_SERVER` 尚未试过，但即使成功也只是 toggle，仍缺可靠的“当前是否弹着”信号。

### system 模式（两次实测日志）

1. 07:54:07.262：文本焦点 `false → true`，caret 建在 `(1108,38)-(1109,74)`；`focus=0x2e196a`，`active/foreground=0x440c4a`。**之后没有 `true → false`**，即 app 一直认为输入框有焦点，但键盘仍闪后消失。
2. 07:56:42.562：caret `0x63022c`，类名 `MyGoSurface`（我们自己的子窗口），焦点也在它上面；顶层 `MyGoWindow` 是 active/foreground。随后每 200ms 采样一次，连续 2.4 秒 caret 位置与 HWND **完全不变**，键盘还是消失。

结论：不是焦点被抢，也不是 caret 被撤；**Windows 11 在插键盘时不会因为自绘子窗口上的 caret 持续显示触摸键盘**，只在触摸那一刻闪一下。system 模式在本机走不通。

## 最终判定

- 保留 manual 模式为默认；现有稳定 dev 包 `MyDouyin-dev/MyDouyin.exe`（sha256 前缀 `4B58F19B86595D21`）。
- system 模式判定为不可用；`DY_TOUCH_KEYBOARD=system` 仅作诊断开关保留。
- “失焦自动收起”不再追求：本机拿不到键盘的开关状态，也没有可发消息的键盘 HWND；这与 PiliPlus 搜索框的表现一致。
- 若将来真要解决，只有两条根治路线：给应用做 TSF text store（让 Windows 真正把自绘框当文本框），或自绘屏内键盘。两者都是大工程。

## 诊断工具

- `cmd/caretprobe`：显示系统 caret 与 `GetGUIThreadInfo` 的 HWND/矩形；`MYGO_CARET=1` 打开框架侧日志（注意：重定向到文件且日志每帧输出时会堵住管道，导致程序卡死）。
- `cmd/kbprobe`：枚举键盘程序的顶层/子窗口。
- `cmd/evprobe`：原始输入事件。
- `MyDouyin-dev/touch.log`：应用侧键盘/触摸日志，由 `touch-log.on` 打开。
- 诊断期间产生的 `MyDouyin-sys.exe` / `MyDouyin-sys2.exe` 仅用于上述两次实测，不是发布包。
