package app

// tapDanmakuField handles a finger's tap over a mode's bullet comments, at
// x, y in its layer: on a comment it pauses that one, on a paused one it
// keeps it paused, and elsewhere it lets a paused comment fly on again and
// puts the copy button away. It reports whether the tap was the comments'
// rather than the stage's.
func (a *app) tapDanmakuField(f *dmField, x, y float32) bool {
	if a.dmOff || f == nil {
		return false
	}
	if f.pickAt(a, x, y) {
		return true
	}
	if f.pick != nil {
		f.unpick()
		return true
	}
	return false
}

// tapStageDanmaku is the same for the 抖音 feed's picture.
func (a *app) tapStageDanmaku(x, y float32) bool {
	s := a.shownVideo()
	if s == nil {
		return false
	}
	return a.tapDanmakuField(&s.dm, x, y)
}
