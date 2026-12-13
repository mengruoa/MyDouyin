package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// touchTester is a feed of n videos at the window's usual size, with the
// fingers' gestures over the picture at x, y in it.
func touchTester(t *testing.T, n int) (*app, *page, *ui.Tester, float32, float32) {
	t.Helper()
	p := stub("推荐", n)
	a := withRoots(&app{pages: []*page{p}})
	tt := newTester(a)
	tt.Frame()
	return a, p, tt, 610, 350
}

// fingerTap taps x, y with a finger, as Windows sends it: the finger's own
// touches, the tap the framework makes of them, and the pointer gone as it
// lifts (no hover is left to show the bar).
func fingerTap(tt *ui.Tester, x, y float32) {
	tt.TouchDown(1, x, y)
	tt.UsePointer(ui.PointerTouch, 0.5)
	tt.ClickAt(x, y)
	tt.Frame() // the finger lands
	tt.TouchUp(1, x, y) // and lifts
	tt.Frame()
	tt.UsePointer(ui.PointerMouse, 0)
}

// One finger going up moves the feed on, and down back; two fingers parting
// size the picture instead.
func TestTouchOneFingerSwipeVideos(t *testing.T) {
	a, p, tt, x, y := touchTester(t, 3)
	a.setVolume(0.5, false)
	swipe := func(dy float32) {
		tt.TouchDown(1, x, y)
		tt.TouchMove(1, x, y+dy)
		tt.Frame()
		tt.TouchUp(1, x, y+dy)
		tt.Frame()
		tt.Advance(600 * time.Millisecond) // step's own pause between videos
		tt.Frame()
	}
	swipe(-100)
	if p.idx != 1 {
		t.Fatalf("a finger up: video %d, want 1", p.idx)
	}
	swipe(100)
	if p.idx != 0 {
		t.Fatalf("a finger down: video %d, want 0", p.idx)
	}
	if a.volume != 0.5 {
		t.Fatalf("a finger turned the sound to %v, want 0.5", a.volume)
	}
	if p.idx != 0 {
		t.Fatalf("the feed ended on video %d", p.idx)
	}
}

// Two fingers parting size the picture, and 还原屏幕 puts it back whole.
func TestTouchPinchZooms(t *testing.T) {
	a, _, tt, x, y := touchTester(t, 2)
	a.playerShell = true
	a.resetVideoZoom()
	tt.Frame()
	// Farther apart: the picture grows.
	tt.TouchDown(1, x-40, y)
	tt.TouchDown(2, x+40, y)
	tt.Frame()
	tt.TouchMove(1, x-90, y)
	tt.TouchMove(2, x+90, y)
	tt.Frame()
	if got := a.effectiveVideoZoom(); got <= 1.05 {
		t.Fatalf("two fingers parting: the picture at %v, want more than 1", got)
	}
	tt.TouchUp(1, x-90, y)
	tt.TouchUp(2, x+90, y)
	tt.Frame()
	if !a.hasCustomZoom() {
		t.Fatal("the pinch left the picture sized")
	}
	if err := tt.Click("还原屏幕"); err != nil {
		t.Fatalf("还原屏幕 takes a finger: %v; %q", err, tt.Texts())
	}
	tt.Frame()
	if a.hasCustomZoom() {
		t.Fatalf("还原屏幕 left the picture at %v", a.effectiveVideoZoom())
	}
}

// One finger going sideways takes the video somewhere else, its bar showing
// where, and does not turn the sound.
func TestTouchOneFingerSeek(t *testing.T) {
	a, p, tt, x, y := touchTester(t, 2)
	s := p.list[0]
	s.v.Duration = 60 * time.Second
	ready(t, s)
	a.setVolume(0.5, false)
	tt.Frame()
	tt.TouchDown(1, x, y)
	tt.Frame()
	tt.TouchMove(1, x+120, y)
	tt.Frame()
	if !a.dragging || a.dragAt <= 0 {
		t.Fatalf("a finger sideways: dragging=%t dragAt=%v", a.dragging, a.dragAt)
	}
	tt.TouchUp(1, x+120, y)
	tt.Frame()
	if a.dragging {
		t.Fatal("the bar goes on dragging once the finger lifted")
	}
	if a.indicator.label != "进度" {
		t.Fatalf("a finger sideways: the indicator says %q, want 进度", a.indicator.label)
	}
	if a.volume != 0.5 {
		t.Fatalf("a finger sideways turned the sound to %v", a.volume)
	}
	if p.idx != 0 {
		t.Fatalf("a finger sideways moved the feed to video %d", p.idx)
	}
}

// A finger held still plays the video at boostRate until it lifts.
func TestTouchHoldBoosts(t *testing.T) {
	a, p, tt, x, y := touchTester(t, 2)
	tt.TouchDown(1, x, y)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if a.touch.boost || a.rate() == boostRate {
		t.Fatalf("a finger down 200ms: boost=%t rate=%v", a.touch.boost, a.rate())
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.touch.boost || a.rate() != boostRate {
		t.Fatalf("a finger held 600ms: boost=%t rate=%v", a.touch.boost, a.rate())
	}
	tt.TouchUp(1, x, y)
	tt.Frame()
	if a.touch.boost || a.rate() == boostRate {
		t.Fatalf("the finger lifted: boost=%t rate=%v", a.touch.boost, a.rate())
	}
	if p.idx != 0 || a.paused {
		t.Fatalf("a held finger moved the feed to %d or paused %t", p.idx, a.paused)
	}
}

// A tap shows the player's bar or hides it, and plays nothing; two taps play
// or pause it, as the mouse's click does.
func TestTouchTapAndDoubleTap(t *testing.T) {
	a, p, tt, x, y := touchTester(t, 2)
	tt.Move(x, y) // the pointer rests over the picture, which shows the bar
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("the pointer over the picture shows no bar")
	}
	fingerTap(tt, x, y)
	if a.paused {
		t.Fatal("a tap paused the video: the framework's click reached the picture")
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.stageHUD.activeAt.IsZero() {
		t.Fatal("a tap did not hide the bar")
	}
	fingerTap(tt, x, y)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.stageHUD.activeAt.IsZero() {
		t.Fatal("a second tap did not show the bar again")
	}
	if a.paused {
		t.Fatal("two taps apart paused the video")
	}
	// Two taps within the window play or pause, and leave the bar as it was.
	fingerTap(tt, x, y)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	fingerTap(tt, x, y)
	tt.Frame()
	if !a.paused {
		t.Fatal("two taps did not pause the video")
	}
	if p.idx != 0 {
		t.Fatalf("two taps moved the feed to video %d", p.idx)
	}
}

// A bar a tap hid comes back as the pointer moves over the picture, and its
// buttons take the mouse again: hiding it is no latch.
func TestTouchHiddenBarComesBack(t *testing.T) {
	a, _, tt, x, y := touchTester(t, 2)
	tt.Move(x, y)
	tt.Frame()
	fingerTap(tt, x, y)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.stageHUD.activeAt.IsZero() {
		t.Fatal("a tap did not hide the bar")
	}
	tt.Move(x+30, y+20)
	tt.Frame()
	if a.stageHUD.activeAt.IsZero() {
		t.Fatal("the pointer moving over the picture did not bring the bar back")
	}
	if !a.stageHUD.visible {
		t.Fatal("the bar the pointer brought back shows not")
	}
	if err := tt.Click("暂停"); err != nil {
		t.Fatalf("the bar's button takes no click: %v", err)
	}
	tt.Frame()
	if !a.paused {
		t.Fatal("the bar's button clicked, and the video plays on")
	}
}

// A finger on the bar's button clicks it, as the mouse's click does.
func TestTouchBarButtonTakesAFinger(t *testing.T) {
	a, _, tt, x, y := touchTester(t, 2)
	tt.Move(x, y)
	tt.Frame()
	r, ok := tt.Find("暂停")
	if !ok {
		t.Fatalf("no pause button: %v", tt.Texts())
	}
	fingerTap(tt, r.X+r.W/2, r.Y+r.H/2)
	if !a.paused {
		t.Fatal("a finger on the pause button paused nothing")
	}
}

// A finger's drag makes the precise scrolls a trackpad's swipe does, and is a
// gesture's: one finger up moves the feed on once, and the scrolls it makes do
// not move it again.
func TestTouchFingerScrollDoesNotStep(t *testing.T) {
	a, p, tt, x, y := touchTester(t, 3)
	a.setVolume(0.5, false)
	tt.TouchDown(1, x, y)
	tt.Frame()
	// As the gesture makes of a finger going up: precise scrolls, and the
	// finger itself moving.
	tt.Scroll(x, y, 0, 6)
	tt.TouchMove(1, x, y-60)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	tt.TouchUp(1, x, y-60)
	tt.Frame()
	if p.idx != 1 {
		t.Fatalf("a finger's drag moved the feed to video %d, want 1", p.idx)
	}
	if a.volume != 0.5 {
		t.Fatalf("a finger's drag turned the sound to %v, want 0.5", a.volume)
	}
}

// A trackpad's swipe still moves the feed, with no finger on the screen.
func TestTrackpadSwipeStillSteps(t *testing.T) {
	_, p, tt, x, y := touchTester(t, 3)
	for range 20 {
		tt.Scroll(x, y, 0, 6)
		tt.Advance(16 * time.Millisecond)
	}
	tt.Frame()
	if p.idx != 1 {
		t.Fatalf("a trackpad's swipe moved the feed to video %d, want 1", p.idx)
	}
}

// A finger's drag and the mouse's wheel both move the feed on, once each.
func TestTouchDoesNotScrollTheFeed(t *testing.T) {
	a, p, tt, x, y := touchTester(t, 3)
	tt.TouchDown(1, x, y)
	tt.Frame()
	tt.TouchMove(1, x, y-60)
	tt.Frame()
	tt.TouchUp(1, x, y-60)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if p.idx != 1 {
		t.Fatalf("one finger moved the feed to video %d, want 1", p.idx)
	}
	a.lastNav = time.Time{} // step's own pause between videos, which is the wall's
	tt.Wheel(x, y, 0, 40)
	tt.Frame()
	if p.idx != 2 {
		t.Fatalf("the mouse's wheel moved the feed to video %d, want 2", p.idx)
	}
	// Neither left the video playing faster.
	if a.touch.boost {
		t.Fatal("the gestures left the video boosted")
	}
}

// A precise scroll, as a trackpad's swipe and a finger's drag make, goes on a
// little after the stream stops: what third_party/mygo's fling adds, and what
// scrolling with a finger did not do before it (评论区, 列表, 设置页).
func TestPreciseScrollGoesOn(t *testing.T) {
	var st ui.ScrollState
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c.Key("list")).Fill().TrackScroll(&st).Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				for i := range 60 {
					ui.Box(c.Key(fmt.Sprint("row", i))).Height(40).Width(200)
				}
			})
		})
	}, 400, 600)
	tt.Frame()
	for range 5 {
		tt.Scroll(200, 300, 0, 30)
		tt.Advance(16 * time.Millisecond)
	}
	tt.Frame()
	dragged := st.Y
	if dragged < 100 {
		t.Fatalf("the scrolls moved the content %v, want about 150", dragged)
	}
	// The fingers lift: the content goes on by itself.
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	for range 12 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if st.Y <= dragged+20 {
		t.Fatalf("a precise scroll left nothing going: %v then %v", dragged, st.Y)
	}
	// And it slows to a stop, as UIKit's deceleration does.
	prev := st.Y
	for range 200 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if st.Y == prev {
			return
		}
		prev = st.Y
	}
	t.Fatalf("the fling never stopped: still at %v", st.Y)
}
