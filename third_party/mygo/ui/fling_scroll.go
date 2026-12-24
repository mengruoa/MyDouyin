package ui

import (
	"math"
	"time"
)

// A precise scroll's fling: a trackpad's swipe and a finger's drag send a
// stream of small scrolls, and the content goes on a little after they stop,
// as a phone's scroll views do after a finger. The engine's fling was only
// ever the one a finger it followed itself left going (touch.go, which phones
// link): a desktop's fingers come as scrolls, and Windows' touch screens make
// no finger of them for it either, so the end of the stream starts it here, on
// every platform that scrolls precisely.

const (
	// scrollPause is how long a stream of precise scrolls pauses before the
	// content stops with it, and its speed and the fling's check a frame.
	scrollPause = 60 * time.Millisecond
	// scrollFlingLeast is how fast the content must go for the fling to keep
	// it going, in DIPs a second.
	scrollFlingLeast = 300
)

// scrollSample is the last precise scroll of a stream, which the fling after
// it takes its speed and its place from.
type scrollSample struct {
	on     bool
	x, y   float32
	vx, vy float32 // DIPs a second, the way the content moves
	at     time.Time
}

// noteScroll keeps a precise scroll for the fling its stream may leave.
func (rt *engine) noteScroll(x, y, dx, dy float32, momentum bool, now time.Time) {
	s := &rt.scrollSample
	// A hand on the content stops what it left going, as a phone's does: even
	// a slight push the other way ends the fling there and then.
	if rt.flinging.on {
		rt.flinging = fling{}
	}
	if momentum {
		// The system's own momentum, as a trackpad's: it needs no fling of
		// ours, and ends the stream's.
		s.on = false
		return
	}
	dt := now.Sub(s.at)
	if s.on && dt > scrollPause {
		// Another stream, not this one's end: its speed is not ours to keep.
		s.on, s.vx, s.vy = false, 0, 0
	}
	if !s.on {
		// A new stream's speed is its own: what the last one left is not the
		// hand's, and after a fling it would start the same one again.
		s.vx, s.vy = 0, 0
	}
	if s.on && dt > 0 {
		secs := float32(dt.Seconds())
		// Smoothed: one small move says little of the speed.
		s.vx = s.vx*0.6 + dx/secs*0.4
		s.vy = s.vy*0.6 + dy/secs*0.4
	}
	s.on, s.x, s.y, s.at = true, x, y, now
	// Only a stream fast enough to fling needs a frame after it pauses.
	// Ordinary wheel/trackpad scrolling must settle in the frame that moved it.
	if math.Hypot(float64(s.vx), float64(s.vy)) >= scrollFlingLeast {
		rt.requestFrame()
	}
}

// scrollFlingStep starts the fling a precise scroll's stream leaves, once it
// has stopped: what it leaves going goes on as touch.go's does, slowing as
// UIKit's does.
func (rt *engine) scrollFlingStep(now time.Time) {
	s := &rt.scrollSample
	if !s.on {
		return
	}
	speed := math.Hypot(float64(s.vx), float64(s.vy))
	if rt.preferences().ReduceMotion || speed < scrollFlingLeast {
		s.on = false
		return
	}
	if now.Sub(s.at) < scrollPause {
		rt.animating = true // a frame to see whether the stream goes on
		return
	}
	s.on = false
	axis := Vertical
	if abs32(s.vx) > abs32(s.vy) {
		axis = Horizontal
	}
	target, axes := rt.panTarget(s.x, s.y, axis)
	if target == 0 {
		return
	}
	vx, vy := s.vx, s.vy
	if axes&Horizontal == 0 {
		vx = 0
	}
	if axes&Vertical == 0 {
		vy = 0
	}
	rt.flinging = fling{on: true, target: target, x: s.x, y: s.y, vx: vx, vy: vy, at: now}
	rt.requestFrame()
}
