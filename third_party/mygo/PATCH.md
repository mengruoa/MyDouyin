# A patched MyGo

This directory is `margbug01/mygo` at
`v0.11.2-0.20261210074536-c84a77fc3f44`, the module the app builds with
(`replace github.com/egoist/mygo => ./third_party/mygo` in the repository's
`go.mod`), with two additions.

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

A child `EDIT` at the caret, given the keyboard, is what an editor has and the
touch keyboard shows for. It was tried and taken back out: the engine reads the
control taking the keyboard as the window's own focus going
(`platform.SurfaceBlur`), so a text field stopped taking clicks and typing while
the control held it. It would take the engine's focus and key handling to move
with it, which is a larger change than this patch was.

What stays is the caret above, which Windows' touch keyboard follows without the
window's focus moving.