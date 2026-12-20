//go:build !ios && !android && !js

package ui

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// touchSelectLinked reports whether raw fingers select selectable text.
func touchSelectLinked() bool { return true }

// touchSelectEvent follows a finger on a desktop touch screen. Windows,
// Linux and browsers report fingers to views that ask for them (Touches); the
// same fingers long-press Selectable text here, in any app whose window uses
// native UI. Phones have their own touch.go, built only there.
func (rt *engine) touchSelectEvent(ev *platform.SurfaceEvent) {
	st := &rt.touchSelect
	x, y := float32(ev.X), float32(ev.Y)
	switch ev.Kind {
	case platform.TouchDown:
		st.consume = false
		if !slices.Contains(st.ids, ev.ID) {
			st.ids = append(st.ids, ev.ID)
		}
		if len(st.ids) != 1 {
			// A second finger: no long press and no drag of the selection.
			st.waiting = false
			if st.owned {
				rt.touchSelectReleasePress(false)
				st.owned = false
			}
			st.handleDrag, st.dragMouse = handleNone, false
			st.down = false
			return
		}
		st.down, st.finger = true, ev.ID
		st.waiting, st.owned = false, false
		st.x0, st.y0, st.x, st.y = x, y, x, y
		if h := rt.touchSelectHandleAt(x, y); h != handleNone {
			// A finger on a selection handle drags that end, not the text
			// under it.
			st.owned, st.handleDrag, st.dragMouse = true, h, false
			rt.pointerX, rt.pointerY, rt.pointerIn = x, y, true
			rt.requestFrame()
			return
		}
		if st.active && !rt.hasVisibleTextSelection() {
			// The selection already went out of sight with the focus.
			rt.touchSelectClearData()
		}
		target, control := rt.touchSelectTarget(x, y)
		if rt.hasVisibleTextSelection() && (!st.active || target == nil && !control) {
			// A new touch puts away a mouse selection, or the finger's old
			// one on plain content, but leaves the old one for its copy
			// control and until a new press over text has chosen its word.
			rt.touchSelectClearData()
		}
		if target != nil {
			st.waiting, st.at = true, rt.now()
			rt.scheduleAt(st.at.Add(longPressDelay))
			rt.requestFrame()
		}
	case platform.TouchMove:
		if !st.down || st.finger != ev.ID {
			return
		}
		st.x, st.y = x, y
		if st.handleDrag != handleNone && st.owned && !st.dragMouse {
			rt.pointerX, rt.pointerY, rt.pointerIn = x, y, true
			rt.touchSelectDragHandle(x, y)
			rt.requestFrame()
			return
		}
		if st.waiting {
			if math.Hypot(float64(x-st.x0), float64(y-st.y0)) < touchSlop {
				return
			}
			st.waiting = false
			if rt.now().Sub(st.at) < longPressDelay {
				// It moved before holding long enough: a scroll, not a
				// selection. An old selection goes as the content moves.
				if rt.hasVisibleTextSelection() {
					rt.touchSelectClearData()
				}
				return
			}
			if rt.touchSelectBegin(x, y) {
				rt.touchSelectMove(x, y)
			}
			return
		}
		if st.active && st.owned {
			rt.touchSelectMove(x, y)
		}
	case platform.TouchUp:
		if st.down && st.finger == ev.ID {
			if st.handleDrag != handleNone && st.owned && !st.dragMouse {
				rt.pointerX, rt.pointerY, rt.pointerIn = x, y, true
				rt.touchSelectDragHandle(x, y)
				st.handleDrag, st.owned, st.consume = handleNone, false, true
				st.down, st.finger = false, 0
			} else {
				if st.waiting {
					st.waiting = false
					if rt.now().Sub(st.at) >= longPressDelay {
						rt.touchSelectBegin(x, y)
					} else if rt.hasVisibleTextSelection() {
						// A quick tap over text is the mouse's caret press,
						// not another touch selection: put the old one away.
						rt.touchSelectClearData()
					}
				}
				if st.owned && st.active {
					// The lift is the last place the finger reached.
					rt.touchSelectMove(x, y)
				}
				if st.owned {
					rt.touchSelectReleasePress(true)
					st.owned = false
					st.consume = true
				}
				st.down, st.finger = false, 0
			}
		}
		st.ids = slices.DeleteFunc(st.ids, func(id uint64) bool { return id == ev.ID })
	case platform.TouchCancel:
		if st.down && st.finger == ev.ID {
			st.waiting = false
			if st.handleDrag != handleNone && st.owned && !st.dragMouse {
				st.handleDrag, st.owned, st.consume = handleNone, false, st.active
			} else if st.owned {
				rt.touchSelectReleasePress(false)
				st.owned = false
				st.consume = st.active
			}
			st.down, st.finger = false, 0
		}
		st.ids = slices.DeleteFunc(st.ids, func(id uint64) bool { return id == ev.ID })
	}
}

// touchSelectStep starts the selection of a press held still for long enough.
// The frame's clock is what the Tester advances, and the timer After arms
// brings the frame due in a window.
func (rt *engine) touchSelectStep(now time.Time) {
	st := &rt.touchSelect
	if !st.down || !st.waiting || len(st.ids) != 1 || now.Sub(st.at) < longPressDelay {
		return
	}
	st.waiting = false
	rt.touchSelectBegin(st.x, st.y)
}

// touchSelectTarget returns the selectable text under x, y: the innermost
// Selectable paragraph or container, unless a control that is not selectable
// text (a button, a link or an editable field) is over it. control says such
// a control took the point, which keeps an existing selection for its copy
// action.
func (rt *engine) touchSelectTarget(x, y float32) (target *state, control bool) {
	for _, id := range rt.touchSelectHitChain(x, y) {
		s := rt.states[id]
		if s == nil || s.flags&(flagDisabled|flagInvisible) != 0 {
			continue
		}
		if s.flags&flagUnselectable != 0 {
			return nil, true
		}
		if s.flags&(flagSelectable|flagEditable) != 0 {
			if s.flags&flagEditable != 0 || s.flags&flagSelectable == 0 {
				return nil, true
			}
			return s, true
		}
		// Plain focusable ancestors, as the root of the window, take no
		// action and do not keep an old selection: pressing one dismisses
		// it. A control that does something keeps it for its copy action.
		if s.flags&(flagClickable|flagDraggable|flagTrackPointer|flagDragWindow|flagContextMenu|flagMenuButton) != 0 {
			return nil, true
		}
	}
	return nil, false
}

// touchSelectBegin selects the word under x, y as a double click does, ready
// for the finger to drag its end. It reports whether it started a selection.
func (rt *engine) touchSelectBegin(x, y float32) bool {
	target, _ := rt.touchSelectTarget(x, y)
	if target == nil {
		return false
	}
	rt.touchSelectClearData()
	if target.textScope == 0 && target.editor != nil {
		// A Selectable paragraph by itself keeps its selection in its own
		// editor, as a text input does, rather than in the shared scope.
		if target.flags&flagEditable != 0 || target.flags&flagSelectable == 0 || !target.editor.laidOut() {
			return false
		}
		rt.focused, rt.focusVisible = target.id, false
		rt.pointerX, rt.pointerY, rt.pointerIn = x, y, true
		target.editor.pressMods = 0
		lx, ly := target.local(x, y)
		target.editor.press(lx, ly, 2, 0)
		rt.pressed, rt.pressButton, rt.pressClicks = target, 0, 2
		target.pressed, target.pressButton, target.pressMods = true, 0, 0
		target.pressPointer, target.pressPressure = PointerTouch, 0.5
		target.pressX, target.pressY = target.local(x, y)
		target.drag.reset(rt.now(), x, y)
		st := &rt.touchSelect
		st.active, st.owned, st.press, st.standalone = true, true, target.id, target.id
		rt.updateTextInput()
		rt.haptic("medium")
		rt.requestFrame()
		return true
	}
	if !rt.pressTextSelection(target, x, y, 0, 2) {
		return false
	}
	st := &rt.touchSelect
	st.active, st.owned = true, true
	st.standalone = 0
	st.press = rt.selection.anchor.id
	if rt.pressed != nil {
		st.press = rt.pressed.id
	}
	rt.pointerX, rt.pointerY, rt.pointerIn = x, y, true
	rt.updateTextInput()
	rt.haptic("medium")
	rt.requestFrame()
	return true
}

// touchSelectMove extends the selection to x, y.
func (rt *engine) touchSelectMove(x, y float32) {
	st := &rt.touchSelect
	if !st.active || !st.owned {
		return
	}
	rt.pointerX, rt.pointerY = x, y
	if st.standalone != 0 {
		if s := rt.states[st.standalone]; s != nil && s.editor != nil {
			s.editor.drag(s.local(x, y))
		}
		rt.requestFrame()
		return
	}
	rt.moveTextSelection(x, y)
	rt.requestFrame()
}

// touchSelectReleasePress ends the drag's hold on the paragraph, leaving the
// selected run as it is.
func (rt *engine) touchSelectReleasePress(final bool) {
	st := &rt.touchSelect
	if p := rt.pressed; p != nil && p.id == st.press {
		if st.standalone != 0 && p.editor != nil {
			if final {
				p.editor.drag(p.local(rt.pointerX, rt.pointerY))
			}
			p.editor.release()
		}
		p.pressed = false
		rt.pressed = nil
		rt.setHover(nil)
	}
	rt.selection.dragging = false
	st.press = 0
	rt.requestFrame()
}

// touchSelectSwallows reports whether ev is part of a finger's selecting
// gesture: its scrolls while it drags, and the synthetic pointer events a
// backend makes of its lift. Other fingers and the mouse still work.
func (rt *engine) touchSelectSwallows(ev platform.SurfaceEvent) bool {
	st := &rt.touchSelect
	if ev.Pointer != platform.PointerTouch {
		return false
	}
	if !st.consume && !(st.owned && st.active) {
		return false
	}
	switch ev.Kind {
	case platform.PointerDown, platform.PointerMove, platform.PointerUp,
		platform.PointerScroll, platform.PointerZoom, platform.PointerLeave:
		if ev.Kind == platform.PointerLeave {
			st.consume = false
		}
		return true
	}
	return false
}

// touchSelectClearData clears the selection itself, leaving the finger's
// gesture state to its caller.
func (rt *engine) touchSelectClearData() {
	rt.selection = textSelection{}
	for _, s := range rt.texts {
		if s.editor != nil && s.flags&flagSelectable != 0 && s.flags&flagEditable == 0 {
			s.editor.anchor, s.editor.caret = 0, 0
		}
	}
	rt.touchSelect.active = false
	rt.touchSelect.standalone = 0
	rt.touchSelect.handleDrag, rt.touchSelect.dragMouse = handleNone, false
	rt.requestFrame()
}
