# Patched MyGo for the touch build

This directory is `margbug01/mygo` at
`v0.11.2-0.20261223102513-491fcf09493b` (commit `491fcf09493b`,
2026-12-23), the module the app builds with (`replace github.com/egoist/mygo
=> ./third_party/mygo`). It carries the fork's touch-selection, scroll-fling,
and Windows caret patches described below.

The previous pin was `v0.11.2-0.20261210074536-c84a77fc3f44`. The earlier
`Tray.SetVisible` backport is no longer a patch: upstream now provides
`Tray.SetVisible` and `Tray.Occluded` on all desktop backends.

## Re-vendoring

1. Copy upstream `margbug01/mygo` at the chosen commit over this directory.
2. Remove `.git`, `website`, `docs`, `docs-zh`, `examples`, `benchmarks`,
   `testdata`, `.github`, and `.claude` (not built by the app or `go tool mygo`).
3. Re-apply the custom changes below. The only upstream files that overlap
   custom edits are `ui/input.go` and `internal/windows/surface.go`;
   `internal/windows/win32.go` applies directly.
4. Run `gofmt` on changed Go files, `go test ./ui` here, then
   `go test ./internal/app ./internal/media -run '^$'` in the app, followed by
   the touch/selection/sidebar tests listed at the bottom.

## 1. Touch text selection and draggable handles

Added files:

| File | Purpose |
|---|---|
| `ui/selection_extra.go` | Public `Element` methods `HasTextSelection`, `TouchSelecting`, `TouchSelectionBounds`, `CopyTouchSelection`, `ClearTouchSelection`; selection state helpers |
| `ui/touch_select.go` | Long-press text selection state machine, gesture ownership, copy, dismiss, highlight and handle geometry |
| `ui/touch_select_desktop.go` | Desktop integration |
| `ui/touch_select_handles_desktop.go` | Draggable selection handles painted and hit-tested by the engine |
| `ui/touch_select_other.go` | Build-tagged stubs where the desktop implementation does not apply |
| `ui/touch_select_test.go` | Long-press selection, scroll suppression, dismissal, handles and transparency tests |

Modified files (all are unchanged by upstream between the old and new pin, so
the fork versions are kept as-is):

- `ui/context.go`: `state.transparent` marks faded elements whose text shows no selection.
- `ui/input.go`: raw-touch forwarding to `touchSelectEvent`, swallowing selected
  gestures, mouse/pen selection hooks and pointer device/pressure on observed
  pointer events; also the fling hook below.
- `ui/runtime.go`: `engine.touchSelect` state and per-frame `touchSelectStep`.
- `ui/paint.go`: `paintTouchSelectHandles`.
- `ui/textselection.go`: ignore transparent measuring/faded copies.
- `ui/observe_input_test.go`: `TestObservePointerReportsDevice`.

## 2. Precise scroll fling for desktop trackpads and touch screens

New file `ui/fling_scroll.go`: `noteScroll` keeps the last precise scroll and
its speed; `scrollFlingStep` starts the existing `fling` from `ui/touch.go` once
the stream pauses. The fling keeps the engine's decay, stop, momentum panning
and `Preferences.ReduceMotion`; it starts only above `scrollFlingLeast` and
only for a container that scrolls along the gesture. Only a stream whose
smoothed speed reaches `scrollFlingLeast` requests the post-pause frame or
sets `animating`; ordinary low-speed scrolling must still settle in its own
frame (covered by upstream's `TestInViewBuildsAgainAfterScroll`,
`TestInViewUnusedBuildsOnce`, `TestOutlineKeepsRows` and `TestDiffFrameAllocs`).

Hooks:

- `ui/input.go` `engine.event`, `platform.PointerScroll`: after
  `rt.scroll(&ev)` (upstream changed the signature from scalar arguments; the
  old patch's call must be adapted), call
  `rt.noteScroll(rt.pointerX, rt.pointerY, ev.DX, ev.DY, ev.Momentum, rt.now())`
  when `ev.Precise`.
- `ui/runtime.go`: `engine.scrollSample` field; in the frame step's desktop
  branch run `rt.scrollFlingStep(now)` and `rt.flingStep(now)`.

## 3. Windows caret for the touch keyboard / IME

Windows' touch keyboard follows the caret of the focused window's thread.
MyGo draws its own caret, so `internal/windows/surface.go` tells Windows where
it is, hidden, using the thread caret and removes it after a short hold when
focus goes (a frame's blip does not take it away).

- `internal/windows/win32.go`: user32 `CreateCaret`, `SetCaretPos`, `HideCaret`,
  `DestroyCaret` procedures.
- `internal/windows/surface.go`: `surface.caretShown`/`caretAt` fields,
  `caretLog` (`MYGO_CARET=1`), `timerCaret`/`caretHold`, `showCaret`/`hideCaret`/
  `dropCaret`, and calls from `SetTextInput`. Upstream at `491fcf09` computes
  `active, caret := imeEnabled(t), t.Caret`; keep that line and add only the
  optional debug log after it. Place the two new fields beside `input` in the
  `surface` struct.

## Verification

From this directory:

```sh
go test ./ui -run '^(TestTouchLongPress|TestTouchSelection|TestVideoPlayerDetachAsyncClose|TestObservePointerReportsDevice)'
```

From the repository root:

```sh
go test ./internal/app -run 'TestTouchShell|TestRightSidebarSwipeDoesNotStepVideos|TestTouchBiliPGCEpisodeCardAndFilmSidebar|TestTouchVideoInfo|TestShortcutRepeat1042'
go test ./internal/media -run '^$'
```

The app's release scripts archive tracked files only, so this directory
including `PATCH.md` and the added files must remain committed.
