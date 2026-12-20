//go:build ios || android || js

package ui

import (
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// Phones and browsers keep touch.go's selection and their system edit menu.
func touchSelectLinked() bool { return false }

func (rt *engine) touchSelectEvent(*platform.SurfaceEvent) {}
func (rt *engine) touchSelectStep(time.Time)               {}
func (rt *engine) touchSelectSwallows(platform.SurfaceEvent) bool {
	return false
}
func (rt *engine) paintTouchSelectHandles(*Painter)                {}
func (rt *engine) touchSelectMouseDown(float32, float32, int) bool { return false }
func (rt *engine) touchSelectMouseMove(float32, float32) bool      { return false }
func (rt *engine) touchSelectMouseUp(float32, float32, int) bool   { return false }
func (rt *engine) touchSelectMouseCancel()                         {}
