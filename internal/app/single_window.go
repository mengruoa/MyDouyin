package app

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// windowTitleBarRight returns the width of OS caption buttons at the window's
// top-right corner (Windows/Linux minimize/maximize/close; 0 on macOS).
func windowTitleBarRight(c *ui.Context) float32 {
	if bar := c.TitleBar(); bar.Right > 0 {
		return bar.Right
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "linux" {
		return 138 // three native caption buttons, 46 DIPs each
	}
	return 0
}

// sound is the gain and mute state every player in the single window uses.
func (a *app) sound(appMode) (float64, bool) {
	if a.muted {
		return 0, true
	}
	return a.volume, false
}

// roomSize is the room a mode lays out in: the whole window.
func (a *app) roomSize(c *ui.Context) (float32, float32) {
	return c.Size()
}

// dropPicture hides the main picture surface and lets go of its player.
func (a *app) dropPicture(appMode) {
	a.mainVideo.hide()
	a.mainVideo.player = nil
}
