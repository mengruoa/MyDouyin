package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// frameSheetEdge is the most pixels a preview sheet is decoded to a side:
// Bilibili's HD sheets, 4800×2700, come at half their size, a frame 240×135
// for a box at most 200 points wide; every other sheet is smaller and whole.
const frameSheetEdge = 2400

// seekTip is what floats over a progress bar w wide under the pointer, at
// pointer of it, as bilibili.com's: the frame at t from fr, drawn from im, when
// the video has preview frames, and text, its time and what is there, below.
// It is built in the bar's Children.

// miniProgress is bilibili.com's thin line along a stage's foot while its
// controls are hidden (#335): how far the video is, at() of dur, without
// moving the mouse, in fill as the bar's played stretch. It fades in as the
// controls (controlsAlpha) fade out.
func (a *app) miniProgress(c *ui.Context, key string, at func() time.Duration, dur time.Duration, playing bool, controlsAlpha float32, fill ui.Color) {
	if dur <= 0 || controlsAlpha >= 0.99 {
		return
	}
	ui.Box(c.Key(key)).Absolute().Left(0).Right(0).Bottom(0).Height(3).
		Opacity(1 - controlsAlpha).PassThrough().Label(tl("迷你进度条")).
		Draw(func(p *ui.Painter, r ui.Rect) {
			f := max(0, min(1, float32(at())/float32(dur)))
			if playing {
				p.AnimationFrameRate(progressFPS)
			}
			p.Fill(r, ui.RGBA(255, 255, 255, 0.25), 0)
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * f, H: r.H}, fill, 0)
		})
}
