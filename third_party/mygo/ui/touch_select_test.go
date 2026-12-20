package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// fingerScroll sends the precise scroll a desktop touch backend makes of a
// finger's move, marked as touch as the window backend marks it.
func fingerScroll(tt *Tester, x, y, dx, dy float32) {
	tt.rt.event(platform.SurfaceEvent{
		Kind: platform.PointerScroll, Pointer: platform.PointerTouch,
		X: float64(x), Y: float64(y), DX: float64(dx), DY: float64(dy), Precise: true,
	})
}

// fingerTap sends the synthetic pointer press and release a touch backend
// makes when a finger lifts without panning; right is its long hold.
func fingerTap(tt *Tester, x, y float32, right bool) {
	button := 0
	if right {
		button = 1
	}
	tt.rt.event(platform.SurfaceEvent{Kind: platform.PointerDown, Pointer: platform.PointerTouch, X: float64(x), Y: float64(y), Button: button, Clicks: 1})
	tt.rt.event(platform.SurfaceEvent{Kind: platform.PointerUp, Pointer: platform.PointerTouch, X: float64(x), Y: float64(y), Button: button, Clicks: 1})
	tt.rt.event(platform.SurfaceEvent{Kind: platform.PointerLeave, Pointer: platform.PointerTouch})
	tt.settle()
}

// Holding a finger on selectable text selects the word under it, dragging
// extends the selection, and lifting leaves it selected for copying without
// opening the mouse's context menu.
func TestTouchLongPressSelectsAndDragsText(t *testing.T) {
	const sentence = "Order 12345 shipped now"
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Padding(20).Children(func() {
			coreText(c, sentence).Selectable()
		})
	}, 400, 160)
	tt.Frame()
	x, y := selectableAt(t, tt, sentence, 8)
	tt.TouchDown(1, x, y)
	tt.Advance(480 * time.Millisecond)
	if tt.rt.touchSelect.active {
		t.Fatal("a short hold already selected text")
	}
	tt.Advance(30 * time.Millisecond)
	if !tt.rt.touchSelect.active || !tt.rt.hasVisibleTextSelection() {
		t.Fatal("holding still on selectable text did not start a selection")
	}
	if tt.rt.touchSelect.standalone == 0 {
		t.Fatal("the Selectable paragraph alone did not use its own editor for the selection")
	}
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "12345" {
		t.Fatalf("the long press selected %q, want the word under the finger %q", got, "12345")
	}

	// Dragging to the right expands from the chosen word through the last.
	endX, endY := selectableAt(t, tt, sentence, len(sentence)-2)
	tt.TouchMove(1, endX, endY)
	fingerScroll(tt, endX, endY, -40, 0)
	tt.Frame()
	tt.TouchUp(1, endX, endY)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "12345 shipped now" {
		t.Fatalf("dragging the selection copied %q, want %q", got, "12345 shipped now")
	}

	// The mouse's right-click the touch backend makes of a held finger is
	// the selection's, not a context menu's.
	fingerTap(tt, x, y, true)
	if menu := tt.Menu(); len(menu) != 0 {
		t.Fatalf("lifting the selecting finger opened a context menu: %q", menu)
	}
	if !tt.rt.touchSelect.active || tt.Clipboard() != "12345 shipped now" {
		t.Fatal("the lift lost the selection or its text")
	}
}

// A Selectable container's paragraphs share one selection, which a long
// press can drag from one paragraph into another.
func TestTouchLongPressSelectsAcrossSelectableContainer(t *testing.T) {
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Selectable().Padding(20).Gap(6).Children(func() {
			coreText(c, "alpha beta")
			coreText(c, "gamma delta")
		})
	}, 400, 180)
	tt.Frame()
	x, y := selectableAt(t, tt, "alpha beta", 7)
	tt.TouchDown(3, x, y)
	tt.Advance(520 * time.Millisecond)
	if tt.rt.selection.scope == 0 || !tt.rt.hasVisibleTextSelection() {
		t.Fatalf("no shared selection began: %+v", tt.rt.selection)
	}
	if tt.rt.touchSelect.standalone != 0 {
		t.Fatal("a Selectable container's selection was kept by one paragraph alone")
	}
	ex, ey := selectableAt(t, tt, "gamma delta", 8)
	tt.TouchMove(3, ex, ey)
	tt.Frame()
	tt.TouchUp(3, ex, ey)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "beta\ngamma delta" {
		t.Fatalf("a selection across paragraphs copied %q", got)
	}
	// Holding on a later word (clear of the handles already showing) and
	// dragging back to an earlier paragraph selects in the other direction.
	gx, gy := selectableAt(t, tt, "gamma delta", 8)
	tt.TouchDown(4, gx, gy)
	tt.Advance(520 * time.Millisecond)
	ax, ay := selectableAt(t, tt, "alpha beta", 1)
	tt.TouchMove(4, ax, ay)
	tt.Frame()
	tt.TouchUp(4, ax, ay)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "alpha beta\ngamma delta" {
		t.Fatalf("a selection dragged backward across paragraphs copied %q", got)
	}
}

// A finger's scrolls do not move the list while it drags out a selection.
func TestTouchSelectionKeepsFingerScrollFromScrolling(t *testing.T) {
	var scroll ScrollState
	var lines []string
	for i := 0; i < 20; i++ {
		lines = append(lines, "selectable paragraph")
	}
	tt := coreNewTester(func(c *context) {
		coreScroll(c).Fill().Selectable().TrackScroll(&scroll).Padding(12).Gap(6).Children(func() {
			for _, line := range lines {
				coreText(c, line).Shrink(0)
			}
		})
	}, 320, 220)
	tt.Frame()
	x, y := selectableAt(t, tt, lines[0], 3)
	tt.TouchDown(1, x, y)
	tt.Advance(520 * time.Millisecond)
	if !tt.rt.touchSelect.active {
		t.Fatal("the long press did not select text in the list")
	}
	tt.TouchMove(1, x+70, y+4)
	fingerScroll(tt, x+70, y+4, 0, -70)
	tt.Frame()
	if scroll.Y != 0 {
		t.Fatalf("the selecting finger scrolled the list to %v", scroll.Y)
	}
	tt.TouchUp(1, x+70, y+4)
	tt.Frame()
	if scroll.Y != 0 {
		t.Fatalf("lifting the selected finger scrolled the list to %v", scroll.Y)
	}
}

// Moving before the hold is due, or putting a second finger down, is a scroll
// or pinch and selects nothing; a finger the system cancels selects nothing.
func TestTouchSelectionIgnoredWhenFingerMovesOrIsCanceled(t *testing.T) {
	var scroll ScrollState
	tt := coreNewTester(func(c *context) {
		coreScroll(c).Fill().TrackScroll(&scroll).Children(func() {
			coreColumn(c).Padding(12).Gap(60).Children(func() {
				coreText(c, "alpha beta gamma").Selectable()
				coreText(c, "delta epsilon").Selectable()
			})
		})
	}, 320, 100)
	tt.Frame()
	x, y := selectableAt(t, tt, "alpha beta gamma", 2)
	tt.TouchDown(1, x, y)
	tt.Advance(100 * time.Millisecond)
	tt.TouchMove(1, x+20, y)
	fingerScroll(tt, x+20, y, 0, 40)
	tt.Frame()
	if tt.rt.touchSelect.active {
		t.Fatal("a moving finger selected text instead of scrolling")
	}
	if scroll.Y == 0 {
		t.Fatal("the finger's scroll was lost after its press moved")
	}
	tt.TouchUp(1, x+20, y)
	tt.Advance(600 * time.Millisecond)
	if tt.rt.touchSelect.active {
		t.Fatal("a movement before the hold time still selected text later")
	}

	// A second finger gives the gesture to scrolling.
	tt2 := coreNewTester(func(c *context) {
		coreColumn(c).Padding(12).Children(func() { coreText(c, "alpha beta gamma").Selectable() })
	}, 320, 220)
	tt2.Frame()
	sx, sy := selectableAt(t, tt2, "alpha beta gamma", 2)
	tt2.TouchDown(2, sx, sy)
	tt2.TouchDown(3, sx+30, sy)
	tt2.Advance(600 * time.Millisecond)
	if tt2.rt.touchSelect.active {
		t.Fatal("two fingers selected text")
	}
	tt2.TouchUp(2, sx, sy)
	tt2.TouchUp(3, sx+30, sy)

	// A hold the system takes away selects nothing.
	tt3 := coreNewTester(func(c *context) {
		coreColumn(c).Padding(12).Children(func() { coreText(c, "alpha beta gamma").Selectable() })
	}, 320, 220)
	tt3.Frame()
	cx, cy := selectableAt(t, tt3, "alpha beta gamma", 2)
	tt3.TouchDown(4, cx, cy)
	tt3.Advance(200 * time.Millisecond)
	tt3.TouchCancel(4)
	tt3.Advance(500 * time.Millisecond)
	if tt3.rt.touchSelect.active {
		t.Fatal("a canceled finger selected text")
	}
}

// The synthetic pointer events that end a selecting lift are swallowed, but
// the next finger's tap on a copy control reaches it and leaves the
// selection for the control to copy.
func TestTouchSelectionNextTapReachesControl(t *testing.T) {
	clicks := 0
	const sentence = "alpha beta gamma"
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Fill().Children(func() {
			coreText(c, sentence).Selectable()
			if coreButtonBase(c).Absolute().Top(120).Left(220).Size(80, 40).KeepFocus().Label("Copy").Clicked() {
				clicks++
			}
		})
	}, 400, 240)
	tt.Frame()
	x, y := selectableAt(t, tt, sentence, 2)
	tt.TouchDown(1, x, y)
	tt.Advance(520 * time.Millisecond)
	tt.TouchUp(1, x, y)
	tt.Frame()
	if !tt.rt.touchSelect.active {
		t.Fatal("the hold and lift selected nothing")
	}
	// The tap a backend synthesizes for the long hold itself is swallowed.
	fingerTap(tt, x, y, true)
	if clicks != 0 {
		t.Fatal("the selecting lift clicked a control")
	}
	if !tt.rt.touchSelect.active {
		t.Fatal("the synthetic right click cleared the selection")
	}

	// A new finger taps the control: its synthetic click gets through.
	tt.TouchDown(2, 250, 140)
	tt.TouchUp(2, 250, 140)
	fingerTap(tt, 250, 140, false)
	if clicks != 1 {
		t.Fatalf("tapping the copy control clicked it %d times, want once", clicks)
	}
	if !tt.rt.touchSelect.active {
		t.Fatal("tapping the copy control put the selection away before it could copy")
	}
}

// A finger landing on plain background puts the old selection away, not
// hiding its highlight behind a later scroll.
func TestTouchSelectionDismissesOnPlainTouch(t *testing.T) {
	const sentence = "alpha beta gamma"
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Fill().Padding(12).Children(func() {
			coreText(c, sentence).Selectable()
		})
	}, 400, 240)
	tt.Frame()
	x, y := selectableAt(t, tt, sentence, 2)
	tt.TouchDown(1, x, y)
	tt.Advance(520 * time.Millisecond)
	tt.TouchUp(1, x, y)
	tt.Frame()
	if !tt.rt.touchSelect.active || !tt.rt.hasVisibleTextSelection() {
		t.Fatal("the hold selected nothing to dismiss")
	}
	tt.TouchDown(2, 350, 210)
	tt.Frame()
	if tt.rt.touchSelect.active || tt.rt.hasVisibleTextSelection() {
		t.Fatal("a new touch on plain background kept the old selection")
	}
	tt.TouchUp(2, 350, 210)
}

// After a finger chooses text, two accent-colored teardrops show below the
// selection's two ends, over the rest of the window.
func TestTouchSelectionDrawsHandlesAtBothEnds(t *testing.T) {
	const sentence = "Order 12345 shipped now"
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Padding(20).Children(func() {
			coreText(c, sentence).Selectable()
		})
	}, 400, 160)
	tt.Frame()
	before := append([]byte(nil), tt.Image().Pix...)
	x, y := selectableAt(t, tt, sentence, 8)
	tt.TouchDown(1, x, y)
	tt.Advance(520 * time.Millisecond)
	start, end, ok := tt.rt.touchSelectHandlePoints()
	if !ok {
		t.Fatal("a selected word has no handle positions")
	}
	if start.X >= end.X || start.Y != end.Y {
		t.Fatalf("handles at %+v and %+v do not hang from the two ends of one line", start, end)
	}
	img := tt.Image()
	for name, knob := range map[string]Point{
		"start": {X: start.X - 9, Y: start.Y + 11},
		"end":   {X: end.X + 9, Y: end.Y + 11},
	} {
		px, py := int(knob.X+0.5), int(knob.Y+0.5)
		at := py*img.Stride + px*4
		now := img.Pix[at : at+4]
		was := before[at : at+4]
		if now[3] == 0 || string(now) == string(was) {
			t.Errorf("the %s handle did not paint its knob at (%d,%d): before %v, after %v", name, px, py, was, now)
		}
	}
}

// Dragging the two handles of a Selectable paragraph adjusts the start and
// end of its selection, and the copy shortcut takes the adjusted range.
func TestTouchSelectionHandlesDragStandaloneRange(t *testing.T) {
	const sentence = "alpha beta gamma delta"
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Padding(20).Children(func() {
			coreText(c, sentence).Selectable()
		})
	}, 420, 160)
	tt.Frame()
	x, y := selectableAt(t, tt, sentence, 7)
	tt.TouchDown(1, x, y)
	tt.Advance(520 * time.Millisecond)
	tt.TouchUp(1, x, y)
	tt.Frame()
	if got := tt.rt.touchSelect.standalone; got == 0 {
		t.Fatal("the paragraph alone did not select through its editor")
	}
	start, end, ok := tt.rt.touchSelectHandlePoints()
	if !ok {
		t.Fatal("the chosen word has no handles")
	}
	oldStart, oldEnd := start, end

	// The start handle goes left to the beginning of the first word.
	sx, sy := start.X-9, start.Y+11
	ax, ay := selectableAt(t, tt, sentence, 0)
	tt.TouchDown(2, sx, sy)
	if tt.rt.touchSelect.handleDrag != handleStart || !tt.rt.touchSelect.owned {
		t.Fatalf("touching the start knob holds handle %d, owned %v", tt.rt.touchSelect.handleDrag, tt.rt.touchSelect.owned)
	}
	tt.TouchMove(2, ax, ay)
	fingerScroll(tt, ax, ay, 30, 0)
	tt.Frame()
	tt.TouchUp(2, ax, ay)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "alpha beta" {
		t.Fatalf("dragging the start handle left copied %q, want %q", got, "alpha beta")
	}
	start, end, _ = tt.rt.touchSelectHandlePoints()
	if start.X >= oldStart.X || end.X != oldEnd.X {
		t.Fatalf("dragging the start handle moved the ends to %+v and %+v, from %+v and %+v", start, end, oldStart, oldEnd)
	}

	// The end handle goes right to the end of the last word.
	ex, ey := end.X+9, end.Y+11
	tx, ty := selectableAt(t, tt, sentence, len(sentence))
	tt.TouchDown(3, ex, ey)
	if tt.rt.touchSelect.handleDrag != handleEnd {
		t.Fatalf("touching the end knob holds handle %d", tt.rt.touchSelect.handleDrag)
	}
	tt.TouchMove(3, tx, ty)
	tt.Frame()
	tt.TouchUp(3, tx, ty)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != sentence {
		t.Fatalf("dragging the end handle right copied %q, want %q", got, sentence)
	}

	// The end handle goes back to shrink the selection to its first word.
	start, end, _ = tt.rt.touchSelectHandlePoints()
	ex, ey = end.X+9, end.Y+11
	tx, ty = selectableAt(t, tt, sentence, len("alpha"))
	tt.TouchDown(4, ex, ey)
	tt.TouchMove(4, tx, ty)
	tt.Frame()
	tt.TouchUp(4, tx, ty)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "alpha" {
		t.Fatalf("shrinking from the end handle copied %q, want %q", got, "alpha")
	}
}

// A Selectable container's handles drag its shared selection across
// paragraphs with the mouse too, as the handles of a phone do under a
// pointer.
func TestTouchSelectionHandlesDragSharedRangeWithMouse(t *testing.T) {
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Selectable().Padding(20).Gap(6).Children(func() {
			coreText(c, "alpha beta")
			coreText(c, "gamma delta")
		})
	}, 400, 180)
	tt.Frame()
	x, y := selectableAt(t, tt, "alpha beta", 7)
	tt.TouchDown(1, x, y)
	tt.Advance(520 * time.Millisecond)
	tt.TouchUp(1, x, y)
	tt.Frame()
	if tt.rt.selection.scope == 0 || tt.rt.touchSelect.standalone != 0 {
		t.Fatalf("the container did not hold a shared selection: %+v", tt.rt.selection)
	}
	_, end, ok := tt.rt.touchSelectHandlePoints()
	if !ok {
		t.Fatal("the shared selection has no handles")
	}
	ex, ey := end.X+9, end.Y+11
	tx, ty := selectableAt(t, tt, "gamma delta", len("gamma delta"))
	tt.Press(ex, ey)
	if !tt.rt.touchSelect.dragMouse || tt.rt.touchSelect.handleDrag != handleEnd {
		t.Fatalf("mouse pressing the end knob: mouse=%v handle=%d", tt.rt.touchSelect.dragMouse, tt.rt.touchSelect.handleDrag)
	}
	tt.Move(tx, ty)
	tt.Frame()
	tt.Release(tx, ty)
	tt.Frame()
	if tt.rt.touchSelect.dragMouse || tt.rt.touchSelect.handleDrag != handleNone {
		t.Fatal("releasing the mouse did not let go of the handle")
	}
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "beta\ngamma delta" {
		t.Fatalf("dragging the shared end handle copied %q, want %q", got, "beta\ngamma delta")
	}

	// The start handle then goes back to the first paragraph's first rune.
	start, _, _ := tt.rt.touchSelectHandlePoints()
	sx, sy := start.X-9, start.Y+11
	ax, ay := selectableAt(t, tt, "alpha beta", 0)
	tt.Press(sx, sy)
	if tt.rt.touchSelect.handleDrag != handleStart {
		t.Fatalf("mouse pressing the start knob holds handle %d", tt.rt.touchSelect.handleDrag)
	}
	tt.Move(ax, ay)
	tt.Frame()
	tt.Release(ax, ay)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "alpha beta\ngamma delta" {
		t.Fatalf("dragging the shared start handle copied %q", got)
	}
}

// Handles keep at least one rune selected: dragging either past the other
// stops at its neighbour rather than inverting or emptying the range.
func TestTouchSelectionHandlesKeepSelectionNonEmpty(t *testing.T) {
	const sentence = "alpha beta"
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Padding(20).Children(func() {
			coreText(c, sentence).Selectable()
		})
	}, 360, 140)
	tt.Frame()
	x, y := selectableAt(t, tt, sentence, 7)
	tt.TouchDown(1, x, y)
	tt.Advance(520 * time.Millisecond)
	tt.TouchUp(1, x, y)
	tt.Frame()
	start, end, _ := tt.rt.touchSelectHandlePoints()
	// Drag the start knob past the end: only the last rune stays chosen.
	rightX, rightY := selectableAt(t, tt, sentence, len(sentence))
	tt.TouchDown(2, start.X-9, start.Y+11)
	tt.TouchMove(2, rightX+30, rightY)
	tt.Frame()
	tt.TouchUp(2, rightX+30, rightY)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "a" {
		t.Fatalf("dragging the start past the end left %q, want the last rune %q", got, "a")
	}
	// Drag the end knob past the start: it stops one rune after the start.
	start, end, _ = tt.rt.touchSelectHandlePoints()
	leftX, leftY := selectableAt(t, tt, sentence, 0)
	tt.TouchDown(3, end.X+9, end.Y+11)
	tt.TouchMove(3, leftX-30, leftY)
	tt.Frame()
	tt.TouchUp(3, leftX-30, leftY)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "a" {
		t.Fatalf("dragging the end past the start changed the rune to %q", got)
	}
	if _, _, ok := tt.rt.touchSelectHandlePoints(); !ok {
		t.Fatal("the one-rune selection lost its handles")
	}
}

// A transparent copy of a paragraph, as a folded long comment keeps under it
// to measure its full height, is not the text a finger selects. Choosing the
// copy made handles show over it with no highlight, because it painted
// nothing to highlight.
func TestTouchSelectionIgnoresTransparentMeasuringCopy(t *testing.T) {
	const full = "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda"
	var shown, hidden *node
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Fill().Padding(20).Children(func() {
			shown = coreText(c, full).Selectable().MaxLines(1)
			whole := coreColumn(c).Absolute().Top(20).Left(20).Opacity(0).PassThrough().AccessHidden(true)
			whole.Children(func() {
				hidden = coreText(c, full).Selectable()
			})
		})
	}, 500, 160)
	tt.Frame()
	if shown == nil || hidden == nil {
		t.Fatal("the shown and measuring copies were not built")
	}
	hs := tt.rt.states[hidden.id]
	if hs == nil || !hs.transparent {
		t.Fatal("the measuring copy was not recorded as transparent")
	}
	for _, s := range tt.rt.texts {
		if s.id == hidden.id {
			t.Fatal("the transparent measuring copy was collected as selectable text")
		}
	}
	x, y := selectableAt(t, tt, full, 8)
	tt.TouchDown(1, x, y)
	tt.Advance(520 * time.Millisecond)
	if tt.rt.focused != shown.id {
		t.Fatalf("the long press focused %d, want the shown paragraph %d rather than the transparent copy %d", tt.rt.focused, shown.id, hidden.id)
	}
	if !tt.rt.touchSelect.active || !tt.rt.hasVisibleTextSelection() {
		t.Fatal("the shown paragraph did not keep a visible selection")
	}
	if _, _, ok := tt.rt.touchSelectHandlePoints(); !ok {
		t.Fatal("the visible selection has no handles")
	}
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "beta" {
		t.Fatalf("the long press copied %q, want %q", got, "beta")
	}
}
