package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Touch gestures over a player, for touch screens (Windows 10 and 11 tablets
// and 2-in-1s, which report a finger's moves and pressure; a platform that
// reports none, as macOS's, never sees one):
//
//	one finger up or down      the next video, or the one before, in a feed
//	one finger left or right   takes the video back or on, from where it plays
//	two fingers pinching       zooms the picture in or out, 100% to 300%
//	a finger held still        plays at 长按倍速 until it lifts (长按倍速)
//	a tap                      shows the player's bar, or hides it
//	two taps                   plays or pauses the video
//
// The sound and the brightness are the shell's own sliders at the stage's left
// (shell.go), not gestures: a finger up or down is the feed's now.
//
// MyGo hands a finger the mouse's events as well, a tap clicking and a drag
// scrolling, which the player reads as the mouse's (a click plays or pauses,
// the wheel switches videos): the fingers' events are the gestures' instead,
// so that one touch does one thing, and a mouse over the same picture still
// does what it did. A precise scroll the stage sees waits a frame (takeScroll),
// which tells a trackpad's swipe from a finger's by the fingers the window
// saw: the hand a finger makes scrolls as a trackpad's do, and comes of no
// element that says so itself.

const (
	// touchSlop is how far a finger moves, in DIPs, before it pans rather
	// than taps: about a millimeter, as UIKit's and Android's.
	touchSlop = 8
	// touchHold is how long a finger stays still before it plays at
	// boostRate, as UIKit's long press recognizer does.
	touchHold = 500 * time.Millisecond
	// touchTapWindow is how long a tap waits for another to make it two.
	touchTapWindow = 300 * time.Millisecond
	// touchSwipe is how far fingers go, in DIPs, before the feed or a 图文
	// post's pictures move on.
	touchSwipe = 44
	// touchReach is how far apart two taps are still the same spot, in
	// DIPs: the double click rectangle, about.
	touchReach = 40
)

// touchMode is what the fingers over a player are doing.
type touchMode uint8

const (
	touchIdle touchMode = iota
	touchTap            // down, not yet moved past the slop nor held
	touchSeek           // one finger left or right: where it plays
	touchStep           // one finger up or down: another video
	touchPinch          // two fingers closing or parting: the picture's size
	touchBoost          // held still: boostRate until it lifts
	touchPhoto          // one finger left or right: a 图文 post's pictures
)

// stageScroll is a precise scroll the stage saw, which the frame after takes
// for the trackpad's, unless a finger made it (takeScroll).
type stageScroll struct {
	dx, dy float32
	at     time.Time
	queued bool
}

// stageTouch is what the fingers over the player did, and what a tap left the
// player's bar as.
type stageTouch struct {
	// fingers says the window saw a finger down, or lifting, this frame.
	fingers bool
	// boost says a finger holds the picture, playing at boostRate.
	boost bool
	// scroll is a precise scroll of the stage, waiting for a frame to tell
	// whose it was.
	scroll stageScroll

	on      bool // a finger is down
	count int // how many, of which the first two count
	mode    touchMode
	x0, y0  float32 // where the gesture began: the fingers' middle
	x, y    float32 // where it is now
	w, h    float32 // the picture's size, which its moves are a part of
	at      time.Time
	pos, of time.Duration // where the video played then, and how long it is
	// lastDist and lastX, lastY are where a pinch was the frame before: how far
	// apart the fingers were, and their middle, which its moves are against.
	lastDist, lastX, lastY float32

	// wasVisible is whether the bar showed as the fingers landed, which a tap
	// hides if it did, and shows if it did not.
	wasVisible bool
	// pending says a tap is waiting for a second one, which plays or
	// pauses; on its own it shows the bar or hides it, as it showed then.
	pending        bool
	pendingVisible bool
	tapAt          time.Time
	tapX, tapY     float32
}

// fromFinger reports whether an input event comes of a finger. A press and a
// release say so; a scroll does not (the engine keeps the device of the last
// press, which a finger's drag makes none of), which takeScroll tells by the
// fingers the window saw.
func fromFinger(ev ui.InputEvent) bool { return ev.Pointer == ui.PointerTouch }

// fingerInput reports whether ev comes of a finger: its press or release says
// so, and a scroll or a pinch while its fingers are down is its too, which the
// engine reports as the mouse's (a finger's drag comes as precise scrolls).
func (a *app) fingerInput(ev ui.InputEvent) bool {
	if fromFinger(ev) {
		return true
	}
	switch ev.Kind {
	case ui.InputScroll, ui.InputZoom:
		// The window's own fingers say it, not only the picture's gesture: a
		// finger that landed on the bar, the rail or a slider makes no gesture
		// of the picture, and its drag would turn the sound as the wheel does
		// (#the sound an up-swipe turned).
		return a.touch.on || a.touch.fingers
	}
	return false
}

// frac is where along the video a seeking finger is, from 0 to 1.
func (g *stageTouch) frac() float32 {
	if g.w <= 0 || g.of <= 0 {
		return 0
	}
	f := (float64(g.pos) + float64(g.x-g.x0)/float64(g.w)*float64(g.of)) / float64(g.of)
	return float32(math.Max(0, math.Min(1, f)))
}

// touchPlayer is what the fingers do in the player they are over.
type touchPlayer struct {
	// picture is what they land on, whose fingers they are.
	picture ui.Element
	// span reports where the video showing plays, and how long it is.
	span func() (at, of time.Duration, ok bool)
	// seekPreview shows where a finger took it, from 0 to 1 along the video.
	seekPreview func(frac float32)
	// seekEnd ends a seek: commit says the video goes there.
	seekEnd func(at time.Duration, commit bool)
	// step moves a feed to another video: 1 the next, -1 the one before.
	step func(d int)
	// photo moves a 图文 post's pictures: 1 the next, -1 the one before.
	photo func(d int)
	// toggle plays or pauses the video showing.
	toggle func()
	// paused says whether the video showing is paused, which a tap on its
	// picture, its play button, plays again.
	paused func() bool
	// bar says whether the player's bar shows, and shows or hides it, which a
	// tap toggles: nil where the player has no bar of its own.
	bar    func() bool
	setBar func(now time.Time, show bool)
	// swipe moves the player on as a trackpad's swipe does, a feed's next video
	// or a series' next episode: nil where a swipe moves nothing.
	swipe func(dx, dy float32)
	// tap lets a mode take a finger's tap first: a bullet comment under it is
	// paused to read and copy, instead of toggling the player's bar.
	tap func(x, y float32) bool
}

// observeTouch hears the fingers the window saw this frame, which every stage
// of it reads: one of them makes a precise scroll a gesture's, and one on a
// text field asks for the touch keyboard (softkeyboard.go).
func (a *app) observeTouch(fingers []ui.Touch) {
	if on := len(fingers) > 0; on != a.touch.fingers {
		touchLogf("窗口的手指 %d 根", len(fingers))
	}
	a.touch.fingers = len(fingers) > 0
	for _, f := range fingers {
		if f.Phase == ui.TouchBegan {
			// Whether a field had the focus as the finger landed tells a tap
			// that takes it from one that takes the focus away.
			a.softKeyboard.tapWasEditing = a.textEditing
			a.softKeyboard.tapped = true
			return
		}
	}
}

// touchUpdate follows the fingers over the player of p this frame, and does
// what they ask.
func (a *app) touchUpdate(c *ui.Context, p touchPlayer) {
	g := &a.touch
	now := c.Now()
	a.takeScroll(p)
	// Locked, the player takes no finger but the lock's own (shell.go): the
	// gestures wait for it to be let go.
	if a.shell.locked {
		if g.boost {
			a.setTouchBoost(false)
		}
		g.on, g.count, g.mode, g.pending = false, 0, touchIdle, false
		return
	}
	// A tap alone shows the bar, or hides it, once another cannot make it two.
	if g.pending && now.Sub(g.tapAt) >= touchTapWindow {
		g.pending = false
		a.shell.closePanels() // a tap away puts the shell's menus away (shell.go)
		show := !g.pendingVisible
		a.shell.barHidden = !show
		if p.setBar != nil {
			p.setBar(now, show)
		}
	}
	var down, lifted int
	var canceled bool
	var sx, sy, lx, ly float32
	var first, second ui.Touch // the first two fingers, whose parting is a pinch
	for _, f := range p.picture.Touches() {
		switch f.Phase {
		case ui.TouchBegan, ui.TouchMoved, ui.TouchStationary:
			if down == 0 {
				first = f
			} else if down == 1 {
				second = f
			}
			down++
			sx, sy = sx+f.X, sy+f.Y
		case ui.TouchEnded:
			lifted++
			lx, ly = lx+f.X, ly+f.Y
		case ui.TouchCanceled:
			lifted++
			canceled = true
			lx, ly = lx+f.X, ly+f.Y
		}
	}
	var dist float32
	if down >= 2 {
		dist = float32(math.Hypot(float64(second.X-first.X), float64(second.Y-first.Y)))
	}
	switch {
	case down > 0 && !g.on:
		a.touchBegin(now, down, sx/float32(down), sy/float32(down), p)
	case down > 0:
		a.touchMove(now, down, sx/float32(down), sy/float32(down), dist, p)
	case g.on && lifted > 0:
		g.x, g.y = lx/float32(lifted), ly/float32(lifted)
		a.touchEnd(now, p, canceled)
	}
	if g.pending {
		c.After(touchTapWindow)
	}
}

// takeScroll moves the player on as a precise scroll asked, which a trackpad's
// swipe made and no finger: a finger's drag makes the same events, and is a
// gesture's instead (touchMove).
func (a *app) takeScroll(p touchPlayer) {
	s := a.touch.scroll
	if !s.queued {
		return
	}
	a.touch.scroll = stageScroll{}
	touchLogf("画面滚动 dx=%.1f dy=%.1f 有手指=%v 有swipe=%v", s.dx, s.dy, a.touch.fingers, p.swipe != nil)
	if a.touch.fingers || p.swipe == nil {
		return // a finger made it: one finger up or down turns the sound, sideways seeks
	}
	// A swipe is a stream of scrolls, which may last past step's 400 ms: the
	// ones closer than 200 ms are the same swipe, one step.
	if same := s.at.Sub(a.swipeAt) < 200*time.Millisecond; same {
		a.swipeAt = s.at
		return
	}
	a.swipeAt = s.at
	p.swipe(s.dx, s.dy)
}

// touchBegin starts the gesture of the fingers that landed.
func (a *app) touchBegin(now time.Time, fingers int, x, y float32, p touchPlayer) {
	g := &a.touch
	keep := stageTouch{fingers: g.fingers, boost: g.boost, scroll: g.scroll, pending: g.pending, pendingVisible: g.pendingVisible, tapAt: g.tapAt, tapX: g.tapX, tapY: g.tapY}
	*g = keep
	g.on, g.count, g.mode, g.at = true, fingers, touchTap, now
	g.x0, g.y0, g.x, g.y = x, y, x, y
	if p.bar != nil {
		g.wasVisible = p.bar() // what a tap of these fingers toggles
	}
	if b := p.picture.Bounds(); b.W > 0 && b.H > 0 {
		g.w, g.h = b.W, b.H
	}
	if p.span != nil {
		g.pos, g.of, _ = p.span()
	}
	touchLogf("手势开始 手指=%d at=(%.0f,%.0f) 画面=%.0f×%.0f 进度=%v/%v", fingers, x, y, g.w, g.h, g.pos, g.of)
}

// touchMove goes on with the gesture: past the slop a finger moves the feed on
// or the place, two close or part to size the picture, and one held still plays
// it faster. dist is how far the first two fingers are apart, 0 with one.
func (a *app) touchMove(now time.Time, fingers int, x, y, dist float32, p touchPlayer) {
	g := &a.touch
	g.x, g.y = x, y
	switch {
	case g.count == 1 && fingers >= 2:
		// A second finger: from here on, a pinch, from where they are.
		g.count, g.mode = 2, touchPinch
		g.x0, g.y0 = x, y // from where they are: no jump
		g.lastDist, g.lastX, g.lastY = dist, x, y
	case fingers > g.count:
		g.count = min(fingers, 2)
	}
	if g.mode == touchTap {
		if math.Hypot(float64(x-g.x0), float64(y-g.y0)) < touchSlop {
			if now.Sub(g.at) >= touchHold {
				g.mode = touchBoost
				a.setTouchBoost(true)
				// The badge at the top says so (boostBadge): the bar stays as
				// it was, hidden or shown.
			}
			return
		}
		dx, dy := math.Abs(float64(x-g.x0)), math.Abs(float64(y-g.y0))
		switch {
		case g.count >= 2:
			g.mode = touchPinch
			g.lastDist, g.lastX, g.lastY = dist, x, y
		case dx > dy && p.span != nil && g.of > 0:
			g.mode = touchSeek
		case dx > dy && p.photo != nil:
			g.mode = touchPhoto
		case dx > dy:
			g.mode = touchIdle // nothing goes sideways here
		default:
			g.mode = touchStep // one finger up or down: another video
		}
		touchLogf("手势判定 dx=%.0f dy=%.0f 手指=%d → %s", dx, dy, g.count, touchModeName(g.mode))
		a.showTouchBar(p, now) // the bar shows the place or the speed a finger sets
	}
	switch g.mode {
	case touchSeek:
		if p.seekPreview != nil {
			p.seekPreview(g.frac())
		}
	case touchPinch:
		if g.lastDist > 0 && dist > 0 {
			a.pinchBy(dist/g.lastDist, x, y, g.w, g.h, x-g.lastX, y-g.lastY)
		}
		g.lastDist, g.lastX, g.lastY = dist, x, y
	}
}

// touchEnd does what the fingers asked as the last of them lifts.
// showTouchBar brings the player's bar up as a gesture asks: what a tap put
// away comes back with it (shell.go).
func (a *app) showTouchBar(p touchPlayer, now time.Time) {
	a.shell.barHidden = false
	if p.setBar != nil {
		p.setBar(now, true)
	}
}

func (a *app) touchEnd(now time.Time, p touchPlayer, canceled bool) {
	g := &a.touch
	mode := g.mode
	touchLogf("手势结束 %s 位移=(%.0f,%.0f) 取消=%v", touchModeName(mode), g.x-g.x0, g.y-g.y0, canceled)
	g.on, g.count, g.mode = false, 0, touchIdle
	switch mode {
		case touchBoost:
		a.setTouchBoost(false)
	case touchSeek:
		if p.seekEnd != nil {
			at := time.Duration(float64(g.frac()) * float64(g.of))
			p.seekEnd(at, !canceled)
		}
	case touchStep:
		if !canceled && p.step != nil && math.Abs(float64(g.y-g.y0)) >= touchSwipe {
			// Fingers going up move the feed on, as the wheel's do.
			p.step(onOff(g.y < g.y0, 1, -1))
		}
	case touchPinch:
		// A pinch back to nothing shows the picture whole again.
		if !canceled && a.effectiveVideoZoom() <= 1.05 {
			a.resetVideoZoom()
		}
	case touchPhoto:
		if !canceled && p.photo != nil && math.Abs(float64(g.x-g.x0)) >= touchSwipe {
			// A finger going left brings the next picture in, as a carousel's.
			p.photo(onOff(g.x < g.x0, 1, -1))
		}
	case touchTap:
		if !canceled {
			if p.tap != nil && p.tap(g.x0, g.y0) {
				return
			}
			a.touchTap(now, p, g.x0, g.y0)
		}
	}
}

// touchTap counts a tap: two play or pause the video, one shows the player's
// bar or hides it, once the window of a double tap has passed.
func (a *app) touchTap(now time.Time, p touchPlayer, x, y float32) {
	g := &a.touch
	near := math.Abs(float64(x-g.tapX)) < touchReach && math.Abs(float64(y-g.tapY)) < touchReach
	if g.pending && now.Sub(g.tapAt) <= touchTapWindow && near {
		g.pending = false
		if p.toggle != nil {
			p.toggle()
		}
		return
	}
	g.pending, g.pendingVisible = true, g.wasVisible
	g.tapAt, g.tapX, g.tapY = now, x, y
}


// touchSound turns the sound to v, from 0 to 1, showing it, as the wheel
// turns it.
func (a *app) touchSound(v float64) {
	v = math.Round(math.Max(0, math.Min(1, v))*100) / 100
	if v == a.loudness() {
		return
	}
	a.setVolume(v, false)
	a.indicate("音量", fmt.Sprintf("%d%%", int(math.Round(v*100))))
}

// setTouchBoost plays the video showing at boostRate while on, as a finger
// held still asks, and back as it lifts.
func (a *app) setTouchBoost(on bool) {
	if a.touch.boost == on {
		return
	}
	a.touch.boost = on
	a.applyRate()
}

// shownVideoSpan reports where the video showing plays, and how long it is,
// where it seeks: the sound's clock, or the picture's for a video without
// one, as the controls bar reads them.
func (a *app) shownVideoSpan() (at, of time.Duration, ok bool) {
	s := a.shownVideo()
	if s == nil || s.v.Live != nil || galleryPost(s.v) || s.vp == nil {
		return 0, 0, false
	}
	of = s.v.Duration
	if s.ap != nil && s.ap.Duration() > 0 {
		of = s.ap.Duration()
	}
	if of <= 0 {
		return 0, 0, false
	}
	return s.at(), of, true
}

// stageSwipe moves the 抖音 feed on as a scroll over it does: through a 图文
// post's pictures sideways, to the next video or the one before up and down.
func (a *app) stageSwipe(dx, dy float32) {
	if s := a.shownVideo(); s != nil && len(s.photos()) > 1 && math.Abs(float64(dx)) > math.Abs(float64(dy)) {
		a.stepPhoto(s, onOff(dx > 0, 1, -1))
		return
	}
	switch {
	case dy > 0:
		a.step(1)
	case dy < 0:
		a.step(-1)
	}
}

// stageTouchPlayer is what the fingers over the 抖音 stage do there.
func (a *app) stageTouchPlayer(picture ui.Element) touchPlayer {
	return touchPlayer{
		picture: picture,
		span:    a.shownVideoSpan,
		seekPreview: func(frac float32) {
			// The bar shows where the fingers took it, as dragging its own
			// line does.
			a.dragging, a.dragAt = true, frac
		},
		seekEnd: func(at time.Duration, commit bool) {
			a.dragging = false
			if s := a.shownVideo(); s != nil && commit {
				a.seek(s, at)
				a.indicate("进度", fmt.Sprintf("%d:%02d", int(at/time.Minute), int(at/time.Second)%60))
			}
		},
		step: func(d int) {
			// As the mouse's drag does: a gesture is over as it ends, so it
			// waits for no wheel's momentum to pass.
			if p := a.cur(); p != nil {
				a.stepVideo(p, d, time.Now())
			}
		},
		photo: func(d int) {
			if s := a.shownVideo(); s != nil && len(s.photos()) > 1 {
				a.stepPhoto(s, d) // a 图文 post's pictures, as the wheel's sideways scroll did
			}
		},
		toggle: a.toggle,
		paused: func() bool { return a.paused },
		bar:    func() bool { return a.stageHUD.visible },
		setBar: func(now time.Time, show bool) {
			// The bar shows for controlsHideAfter, or hides at once, as a tap
			// asks; hidden, its buttons take no finger either, and a pointer
			// moving over the picture brings it back.
			if show {
				a.stageHUD.activeAt, a.stageHUD.hold = now, now.Add(controlsHideAfter)
			} else {
				a.stageHUD.activeAt, a.stageHUD.hold = time.Time{}, time.Time{}
			}
		},
		swipe: a.stageSwipe,
		tap:   a.tapStageDanmaku,
	}
}

// indicateSeek shows where a finger took the video, as the bar shows it.
func (a *app) indicateSeek(at time.Duration) {
	a.indicate("进度", fmt.Sprintf("%d:%02d", int(at/time.Minute), int(at/time.Second)%60))
}

// hgTouchPlayer is what the fingers over the 红果 player do there.
func (a *app) hgTouchPlayer(hp *hgPlayer, picture ui.Element) touchPlayer {
	return touchPlayer{
		picture: picture,
		span: func() (at, of time.Duration, ok bool) {
			if hp.pl.vp == nil || hp.loading {
				return 0, 0, false
			}
			at, of = hp.at(), hp.duration()
			return at, of, of > 0
		},
		seekPreview: func(frac float32) { hp.dragging, hp.dragAt = true, frac },
		seekEnd: func(at time.Duration, commit bool) {
			hp.dragging = false
			if commit {
				a.hgSeek(hp, at)
				a.indicateSeek(at)
			}
		},
		step:   func(d int) { a.hgSwipe(d) },
		toggle: a.hgTogglePlay,
		paused: func() bool { return hp.paused },
		bar:    func() bool { return hp.hud.visible },
		setBar: hp.hud.setShown,
		tap:    func(x, y float32) bool { return a.tapDanmakuField(&hp.dm, x, y) },
		swipe: func(dx, dy float32) {
			// As the wheel does: another episode, or in 刷剧 another drama.
			a.hgSwipe(onOff(dy > 0, 1, -1))
		},
	}
}

// biliTouchPlayer is what the fingers over the B 站 player do there.
func (a *app) biliTouchPlayer(bp *biliPlayer, picture ui.Element) touchPlayer {
	return touchPlayer{
		picture: picture,
		span: func() (at, of time.Duration, ok bool) {
			if bp.pl.vp == nil {
				return 0, 0, false
			}
			at, of = bp.at(), bp.duration()
			return at, of, of > 0
		},
		seekPreview: func(frac float32) { bp.dragging, bp.dragAt = true, frac },
		seekEnd: func(at time.Duration, commit bool) {
			bp.dragging = false
			if commit {
				a.biliSeek(bp, at)
				a.indicateSeek(at)
			}
		},
		step: func(d int) {
			if cover, ok := a.biliStepTarget(d); ok {
				a.biliBeginSlide(bp, cover, d)
			}
			a.biliStepPart(d)
		},
		toggle: a.biliTogglePlay,
		paused: func() bool { return bp.paused },
		bar:    func() bool { return bp.hud.visible },
		setBar: bp.hud.setShown,
		tap: func(x, y float32) bool {
			return a.tapDanmakuField(&bp.dm, x, y-bp.dmBandTop)
		},
	}
}

// biliLiveTouchPlayer is what the fingers over a B 站 live room do there,
// which has no place to go to and nothing to step through.
func (a *app) biliLiveTouchPlayer(lp *biliLivePlayer, picture ui.Element) touchPlayer {
	return touchPlayer{
		picture: picture,
		toggle:  a.biliToggleLivePlay,
		paused:  func() bool { return lp.paused },
		bar:     func() bool { return lp.hud.visible },
		setBar:  lp.hud.setShown,
	}
}

// ytTouchPlayer is what the fingers over the YouTube player do there.
func (a *app) ytTouchPlayer(yp *ytPlayer, picture ui.Element) touchPlayer {
	return touchPlayer{
		picture: picture,
		span: func() (at, of time.Duration, ok bool) {
			if yp.pl.vp == nil {
				return 0, 0, false
			}
			at, of = yp.at(), yp.duration()
			return at, of, of > 0
		},
		seekPreview: func(frac float32) { yp.dragging, yp.dragAt = true, frac },
		seekEnd: func(at time.Duration, commit bool) {
			yp.dragging = false
			if commit {
				a.ytSeekRelative(at - yp.at())
				a.indicateSeek(at)
			}
		},
		toggle: a.ytTogglePlay,
		paused: func() bool { return yp.paused },
		bar:    func() bool { return yp.hud.visible },
		setBar: yp.hud.setShown,
	}
}

// rrTouchPlayer is what the fingers over the 人人视频 player do there.
func (a *app) rrTouchPlayer(rp *rrPlayer, picture ui.Element) touchPlayer {
	return touchPlayer{
		picture: picture,
		span: func() (at, of time.Duration, ok bool) {
			if rp.pl.vp == nil {
				return 0, 0, false
			}
			at, of = rp.at(), rp.duration()
			return at, of, of > 0
		},
		seekPreview: func(frac float32) { rp.dragging, rp.dragAt = true, frac },
		seekEnd: func(at time.Duration, commit bool) {
			rp.dragging = false
			if commit {
				a.rrSeek(rp, at)
				a.indicateSeek(at)
			}
		},
		step:   func(d int) { a.rrStepEpisode(d) },
		toggle: a.rrTogglePlay,
		paused: func() bool { return rp.paused },
		bar:    func() bool { return rp.hud.visible },
		setBar: rp.hud.setShown,
	}
}

// tvTouchPlayer is what the fingers over the MyTV player do there.
func (a *app) tvTouchPlayer(tp *tvPlayer, picture ui.Element) touchPlayer {
	return touchPlayer{
		picture: picture,
		span: func() (at, of time.Duration, ok bool) {
			if tp.pl.vp == nil || tp.live {
				return 0, 0, false
			}
			at, of = tp.at(), tp.duration()
			return at, of, of > 0
		},
		seekPreview: func(frac float32) { tp.dragging, tp.dragAt = true, frac },
		seekEnd: func(at time.Duration, commit bool) {
			tp.dragging = false
			if commit {
				a.tvSeek(tp, at)
				a.indicateSeek(at)
			}
		},
		step:   func(d int) { a.tvStepEpisode(d) },
		toggle: a.tvTogglePlay,
		paused: func() bool { return tp.paused },
		bar:    func() bool { return tp.hud.visible },
		setBar: tp.hud.setShown,
	}
}

// pluginTouchPlayer is what the fingers over a plugin's player do there.
func (a *app) pluginTouchPlayer(p *pluginApp, pl *pluginPlayer, picture ui.Element) touchPlayer {
	return touchPlayer{
		picture: picture,
		span: func() (at, of time.Duration, ok bool) {
			if pl.pl.vp == nil || pl.isLive() {
				return 0, 0, false
			}
			at, of = pl.at(), pl.duration()
			return at, of, of > 0
		},
		seekPreview: func(frac float32) { pl.dragging, pl.dragAt = true, frac },
		seekEnd: func(at time.Duration, commit bool) {
			pl.dragging = false
			if commit {
				a.pluginSeek(pl, at)
				a.indicateSeek(at)
			}
		},
		step:   func(d int) { a.pluginStepEpisodeFor(p, d) },
		toggle: func() { a.pluginTogglePlayFor(p) },
		paused: func() bool { return pl.paused },
		bar:    func() bool { return pl.hud.visible },
		setBar: pl.hud.setShown,
	}
}
