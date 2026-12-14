# A patched MyGo

This directory is `margbug01/mygo` at
`v0.11.2-0.20261210074536-c84a77fc3f44`, the module the app builds with
(`replace github.com/egoist/mygo => ./third_party/mygo` in the repository's
`go.mod`), with three additions.

The third is a backport of upstream 0.3.13's `Tray.SetVisible`: the public
`mygo.Tray.SetVisible(bool)`, the `platform.Tray` method, and the four desktop
backends (Windows, Linux, macOS, fake). Nothing else from the newer upstream
mygo (proxied sessions, page suspend, removable menu-bar icons) is vendored;
the app uses its unproxied session API directly.

## What the patch adds

A **precise scroll's fling**: a trackpad's swipe and a touch screen's finger
drag send a stream of small, precise scrolls, and the content now goes on for a
moment after the stream stops, slowing as UIKit's scroll views do. This is what
scrolling a comments list, a feed or a settings page with a finger was missing
on Windows: mygo's own fling lives in `ui/touch.go`, which only phones link
(`touch_mobile.go` has `//go:build ios || android || js`), and a Windows touch
screen's drag arrives as scroll events rather than as a finger that code
follows.

| File | Change |
|---|---|
| `ui/fling_scroll.go` | New: `noteScroll` keeps the last precise scroll and its speed; `scrollFlingStep` starts the existing `fling` (`ui/touch.go`) once the stream pauses. |
| `ui/input.go` | `platform.PointerScroll` with `ev.Precise` calls `noteScroll`. |
| `ui/runtime.go` | The engine holds `scrollSample`; the frame step runs `scrollFlingStep` + `flingStep` where `touchFuncs` is nil (desktops, where no touch handling of our own runs). |

The fling keeps these of the engine's own: `flingDecay` (0.998 a millisecond),
`flingStop`, `pan` with momentum, and `Preferences.ReduceMotion`. It starts only
above `scrollFlingLeast` (300 DIPs a second) and only when the container under
the pointer scrolls along the axis the content was going.

## Keeping it

- The rest of the module is untouched, so a re-vendor is: copy the new upstream
  module over this one (keeping `ui/fling_scroll.go` and the three edits above),
  and `go build ./...` here and in the app.
- `website`, `docs`, `docs-zh`, `examples`, `benchmarks`, `testdata`, `.github`
  and `.claude` were left out of the copy: neither the app nor `go tool mygo`
  builds them.
- The app's release script archives **tracked** files only (`git archive`), so
  this directory must be committed for `scripts/build-windows.ps1` and
  `scripts/build-release.sh` to find it.

## What the patch adds, second: the window's caret

Windows' touch keyboard follows the **caret of the focused window's thread**
(`GetGUIThreadInfo`'s `hwndCaret`/`rcCaret`), as an edit control has one: a
window that has none — as a view that draws its own text fields — gets no
keyboard, or one that comes and goes at once.

`ui` tells the host where a text field's caret is, and how long the text is
(`SetTextInput` → `internal/windows/surface.go`), so the window now keeps the
thread's caret there for as long as a text field has the focus, and destroys it
`caretHold` (500 ms) after the focus goes — a frame's blip, as a field rebuilt or
a menu opening, must not take the caret away from the keyboard: `CreateCaret`/
`SetCaretPos`/`DestroyCaret`, hid with `HideCaret` where the content draws its
own caret (MYGO_CARET=1 logs where it goes).

| File | Change |
|---|---|
| `internal/windows/surface.go` | `surface.caretShown`/`caretAt`; `showCaret`, `hideCaret` and `dropCaret` (`timerCaret`, `caretHold`), called from `SetTextInput` as a text field takes and loses the focus. |
| `internal/windows/win32.go` | `CreateCaret`, `SetCaretPos`, `HideCaret` and `DestroyCaret` of user32. |

## Tried, and reverted: a native edit control behind the text field

## What the caret does, measured

`cmd/caretprobe` shows what Windows reports of a window's caret
(`GetGUIThreadInfo` for the window's thread) beside what the framework put
there, and with `MYGO_CARET=1` the framework says the same:

```
mygo: text input active=true caret=35,64 1x19        # DIPs, as the field drew it
mygo: caret at 70,128 38 high                        # pixels, at 200% DPI
caretprobe: thread 48140: caret 0x271960 rc=(70,128)-(71,166) flags=0x0 focus=0x271960
```

So the caret is there, at the text field, in the window's own thread, which is
what the touch keyboard and the IME follow: the patch works. `flags` reads 0
because the caret is hidden (`HideCaret`), the content drawing its own, and
`GetGUIThreadInfo` still reports where it is.

Whether Windows then *shows* its touch keyboard for it is another matter, and
not the caret's: in desktop mode the touch keyboard comes by itself only with
"show the touch keyboard when there's no keyboard attached" set, which a
2-in-1 with its keyboard on does not have. That is why the app starts the
keyboard's program itself (softkeyboard.go), and keeps the caret for the IME's
composition window and for `DY_TOUCH_KEYBOARD=system`.

`cmd/kbprobe` lists the windows of the keyboard's programs. It found the bug
the app's look for the keyboard had: TextInputHost keeps a window of the whole
screen up whether its keyboard shows or not, and the app took that for the
keyboard, so it believed one was always up and started none (and closed that
window, not the keyboard, when the focus went). Only a window smaller than the
screen is the keyboard now.

With that fixed, the keyboard does come up, and starting TabTip.exe again is
the toggle that puts it away (Windows 11's keyboard ignores our WM_CLOSE, and
hiding its window would leave it thinking it still shows, so the next start
would hide it instead). The app goes by what the keyboard actually does: it
reads `GetGUIThreadInfo`-like window state every 200 ms, asks to show only on a
finger's tap of a field, and asks to hide only when it sees one up and no field
focused. One the user closed with its own ✕ is nothing to ask again, which is
why it no longer pops back when the focus goes. `cmd/tipprobe` tries the COM
`ITipInvocation` route; on this Windows its CLSID is registered as
`UIHostNoLaunch Class` with no `InprocServer32`, so `CoCreateInstance` finds no
in-process server and the toggle above is used instead.

A child `EDIT` at the caret, given the keyboard, is what an editor has and the
touch keyboard shows for. It was tried and taken back out: the engine reads the
control taking the keyboard as the window's own focus going
(`platform.SurfaceBlur`), so a text field stopped taking clicks and typing while
the control held it. It would take the engine's focus and key handling to move
with it, which is a larger change than this patch was.

What stays is the caret above, which Windows' touch keyboard follows without the
window's focus moving.
