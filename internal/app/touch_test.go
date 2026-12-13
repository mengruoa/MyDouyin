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

// A swipe past the feed's end says so, and one above its first video says
// that, rather than doing nothing at all.
func TestTouchSwipePastTheFeedSaysSo(t *testing.T) {
	a, p, tt, x, y := touchTester(t, 1)
	a.playerShell = true
	tt.Frame()
	swipe := func(dy float32) {
		tt.TouchDown(1, x, y)
		tt.TouchMove(1, x, y+dy)
		tt.Frame()
		tt.TouchUp(1, x, y+dy)
		tt.Frame()
		tt.Advance(600 * time.Millisecond)
		tt.Frame()
	}
	swipe(-120) // up: the next video, and there is none
	if p.idx != 0 {
		t.Fatalf("the feed moved to video %d", p.idx)
	}
	if got := a.indicator.label; got != "已经到底了" {
		t.Fatalf("a swipe past the end says %q, want 已经到底了", got)
	}
	swipe(120) // down: the one before, and there is none
	if got := a.indicator.label; got != "已经是第一个了" {
		t.Fatalf("a swipe above the first says %q, want 已经是第一个了", got)
	}
}

// A tap away from the sliders puts them away, and so does the bar going on
// its own: neither leaves a slider open on a bar that comes back later.
func TestTouchSliderClosesWithTheBar(t *testing.T) {
	a, _, tt, x, y := touchTester(t, 1)
	a.playerShell = true
	tt.Frame()
	if err := tt.Click("音量"); err != nil {
		t.Fatalf("音量: %v", err)
	}
	tt.Frame()
	if a.shell.slider != shellSliderVolume {
		t.Fatal("the sound's slider did not open")
	}
	fingerTap(tt, x, y)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.shell.slider != shellSliderNone {
		t.Fatal("a tap away left the slider open")
	}
	if err := tt.Click("音量"); err != nil {
		t.Fatalf("音量: %v", err)
	}
	tt.Frame()
	if a.shell.slider != shellSliderVolume {
		t.Fatal("the sound's slider did not open again")
	}
	a.shell.barHidden = true // the bar goes on its own
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	if a.shell.slider != shellSliderNone {
		t.Fatal("the bar going left the slider open")
	}
}

// A precise scroll turns the sound as the wheel does where no finger is on
// the screen, and a finger's drag is no wheel: the window's own fingers say
// which, wherever the finger landed, which the picture's gesture alone does
// not. A finger that landed on the bar makes no gesture of the picture, and
// its drag used to turn the sound down as it went up.
func TestFingerScrollIsNoWheel(t *testing.T) {
	a, _, tt, x, y := touchTester(t, 1)
	a.playerShell = true
	tt.Frame()
	if a.fingerInput(ui.InputEvent{Kind: ui.InputScroll}) {
		t.Fatal("a precise scroll with no finger on the screen is the wheel's")
	}
	tt.TouchDown(1, x, y)
	tt.Frame()
	if !a.fingerInput(ui.InputEvent{Kind: ui.InputScroll}) {
		t.Fatal("a precise scroll while a finger is on the screen is the finger's")
	}
	tt.TouchUp(1, x, y)
	tt.Frame()
	if a.fingerInput(ui.InputEvent{Kind: ui.InputScroll}) {
		t.Fatal("the finger away, a precise scroll is the wheel's again")
	}
}

// A finger that began on the picture passes over the shell's open volume
// slider without turning the sound: the slider follows the fingers that
// landed on it, and no others, however far they then go.
func TestTouchSwipePassingOverTheVolumeSlider(t *testing.T) {
	a, p, tt, _, _ := touchTester(t, 3)
	a.playerShell = true
	a.setVolume(0.9, false)
	tt.Frame()
	if err := tt.Click("音量"); err != nil {
		t.Fatalf("音量: %v", err)
	}
	tt.Frame()
	sl, ok := tt.Find("上下拖动")
	if !ok || sl.H <= 0 {
		t.Fatalf("the slider: %+v", sl)
	}
	// From the picture, clear of the slider, up and across its column: a hand
	// going up that drifts left, as a thumb does.
	x0, y0 := sl.X+sl.W+40, sl.Y+sl.H+40
	x1, y1 := sl.X+sl.W/2, sl.Y+20
	tt.TouchDown(1, x0, y0)
	tt.Frame()
	for i := 1; i <= 8; i++ {
		f := float32(i) / 8
		tt.TouchMove(1, x0+(x1-x0)*f, y0+(y1-y0)*f)
		tt.Frame()
	}
	tt.TouchUp(1, x1, y1)
	tt.Frame()
	if a.volume != 0.9 {
		t.Fatalf("a finger passing over the slider turned the sound to %v, want 0.9", a.volume)
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if p.idx != 1 {
		t.Fatalf("the finger up left the feed on video %d, want 1", p.idx)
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

// A fling stops where a hand touches the content again, even with a slight
// push the other way, as a phone's scroll views do.
func TestPreciseScrollStopsOnAHand(t *testing.T) {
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
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	for range 4 { // it is going on by itself
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	going := st.Y
	// A slight push back up: the content stops there, and does not go on.
	tt.Scroll(200, 300, 0, -6)
	tt.Frame()
	stopped := st.Y
	for range 10 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if st.Y != stopped {
		t.Fatalf("a hand on the content left the fling going: %v (stopped at %v, was going at %v)", st.Y, stopped, going)
	}
}

// A tap puts the bar away while the video is paused, which otherwise keeps it
// up, and a tap brings it back.
func TestTouchShellHidesTheBarWhilePaused(t *testing.T) {
	a, _, tt, x, y := touchTester(t, 1)
	a.playerShell = true
	a.paused = true
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("a paused video shows the bar")
	}
	fingerTap(tt, x, y)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.stageHUD.visible {
		t.Fatal("a tap put the bar away while paused")
	}
	fingerTap(tt, x, y)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("a second tap brought it back")
	}
}

// A finger dragging the shell's slider and its progress line moves them, as a
// mouse does: Windows sends a finger's drag as precise scrolls, each with
// where the finger is, which the controls follow.
func TestTouchShellDragsWithAFinger(t *testing.T) {
	a, p, tt, _, _ := touchTester(t, 1)
	p.list[0].v.Duration = time.Minute
	a.playerShell = true
	a.setVolume(0.9, false)
	tt.Frame()
	if err := tt.Click("音量"); err != nil {
		t.Fatalf("音量: %v", err)
	}
	tt.Frame()
	sl, ok := tt.Find("上下拖动")
	if !ok || sl.H <= 0 {
		t.Fatalf("the slider: %+v", sl)
	}
	// A finger down near its top, dragged to its foot: the sound goes down.
	x, y0, y1 := sl.X+sl.W/2, sl.Y+8, sl.Y+sl.H-8
	tt.TouchDown(1, x, y0)
	tt.Press(x, y0) // the press the finger makes
	tt.Frame()
	tt.TouchMove(1, x, y1)
	tt.Scroll(x, y1, 0, 6) // a finger's drag: a precise scroll where it is
	tt.Frame()
	tt.TouchUp(1, x, y1)
	tt.Release(x, y1)
	tt.Frame()
	if a.volume > 0.2 {
		t.Fatalf("a finger down the volume slider left the sound at %v", a.volume)
	}
	a.shell.slider = shellSliderNone
	tt.Frame()
	// The progress line, a finger on its quarter.
	bar, ok := tt.Find("进度")
	if !ok || bar.W <= 0 {
		t.Fatalf("the progress line: %+v", bar)
	}
	bx, by := bar.X+bar.W*0.25, bar.Y+bar.H/2
	tt.TouchDown(1, bx, by)
	tt.Press(bx, by)
	tt.Frame()
	tt.TouchMove(1, bx+bar.W*0.5, by)
	tt.Scroll(bx+bar.W*0.5, by, 30, 0)
	tt.Frame()
	if !a.shell.drag {
		t.Fatal("a finger on the line drags it")
	}
	tt.TouchUp(1, bx+bar.W*0.5, by)
	tt.Release(bx+bar.W*0.5, by)
	tt.Advance(400 * time.Millisecond) // the hand away, the video goes there
	tt.Frame()
	if a.shell.drag {
		t.Fatal("the finger away ends the drag")
	}
}

// A pinch zooms about where the fingers are, not the middle of the picture,
// and moving them while they pinch moves the picture with them.
func TestTouchPinchAnchorsWhereTheFingersAre(t *testing.T) {
	a, _, tt, _, _ := touchTester(t, 1)
	a.playerShell = true
	a.resetVideoZoom()
	tt.Frame()
	w := a.pictureBounds.W
	if w <= 0 {
		t.Fatalf("the picture's bounds: %+v", a.pictureBounds)
	}
	// Two fingers left of the middle, parting to twice as far.
	mx, my := w*0.25, float32(300)
	tt.TouchDown(1, mx-40, my)
	tt.TouchDown(2, mx+40, my)
	tt.Frame()
	tt.TouchMove(1, mx-80, my)
	tt.TouchMove(2, mx+80, my)
	tt.Frame()
	if got := a.effectiveVideoZoom(); got < 1.9 || got > 2.1 {
		t.Fatalf("parting twice as far: %v, want 2", got)
	}
	// The point under the fingers keeps still: the picture moved left of its
	// middle to make room for it.
	st := a.dyZoom()
	// At twice the size, the anchor left of the middle pulls the picture right
	// by about the distance from the middle to it.
	if st.panX < w*0.1 || st.panX > w*0.45 {
		t.Fatalf("pan at the anchor %v, want about %v", st.panX, w*0.25)
	}
	// The fingers go right, the same distance apart: the picture follows.
	before := st.panX
	tt.TouchMove(1, mx-80+60, my)
	tt.TouchMove(2, mx+80+60, my)
	tt.Frame()
	if got := a.dyZoom().panX; got < before+55 || got > before+65 {
		t.Fatalf("the picture moved %v with the fingers, want about 60", got-before)
	}
	tt.TouchUp(1, mx-20, my)
	tt.TouchUp(2, mx+140, my)
	tt.Frame()
}

// 弹幕 turned off and on again shows the video's comments again: what was
// loaded goes with the toggle, and loads anew.
func TestDanmakuComesBackWhenTurnedOnAgain(t *testing.T) {
	a, p, tt, _, _ := touchTester(t, 1)
	s := p.list[0]
	a.playerShell = true
	tt.Frame()
	s.dmTo = 32 * time.Second // as though the video had loaded them
	if err := tt.Click("弹幕"); err != nil {
		t.Fatalf("弹幕: %v", err)
	}
	tt.Frame()
	if !a.dmOff || len(s.danmaku) != 0 || s.dmTo != 0 {
		t.Fatalf("off: dmOff=%v %d comments, loaded to %v", a.dmOff, len(s.danmaku), s.dmTo)
	}
	if err := tt.Click("弹幕"); err != nil {
		t.Fatalf("弹幕 again: %v", err)
	}
	tt.Frame()
	if a.dmOff {
		t.Fatal("on again")
	}
	if s.dmTo >= 32*time.Second {
		t.Fatalf("on again: still loaded to %v, so nothing loads", s.dmTo)
	}
}
