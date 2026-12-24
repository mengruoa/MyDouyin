//go:build !ios && !android && !js

package ui

// touchSelectHandleReach is how far from a handle's knob, in DIPs, a pointer
// or finger takes it. It is larger than the knob's 9-DIP radius, as touch
// targets are on phones.
const touchSelectHandleReach = 18

// touchSelectHitChain is the hit chain under x, y leaving out elements faded
// out to nothing. Those can still take a pointer for controls that fade in
// and out, but their invisible text is no text a finger can choose: a
// measuring copy under a folded paragraph would otherwise take the press
// and show handles with no highlight over them.
func (rt *engine) touchSelectHitChain(x, y float32) []uint64 {
	for i := len(rt.hits) - 1; i >= 0; i-- {
		h := &rt.hits[i]
		if h.st.transparent || !rt.contains(h.st, h.r, x, y) {
			continue
		}
		var chain []uint64
		for s := h.st; s != nil; s = rt.states[s.parent] {
			chain = append(chain, s.id)
			if s.parent == 0 {
				break
			}
		}
		return chain
	}
	return nil
}

// touchSelectHandlePoints returns where the teardrops of the current finger
// selection hang: the start and end carets' bottom points, in window DIPs.
func (rt *engine) touchSelectHandlePoints() (start, end Point, ok bool) {
	st := &rt.touchSelect
	if !st.active || !rt.hasVisibleTextSelection() {
		return start, end, false
	}
	var first, last *state
	var firstAt, lastAt int
	if id := st.standalone; id != 0 {
		first = rt.states[id]
		if first == nil || first.editor == nil {
			return start, end, false
		}
		firstAt, lastAt = first.editor.selection()
		last = first
	} else {
		a, b, selected := rt.textSelectionBounds()
		if !selected {
			return start, end, false
		}
		first, last = rt.states[a.id], rt.states[b.id]
		firstAt, lastAt = a.at, b.at
	}
	start, okStart := rt.touchSelectCaretPoint(first, firstAt)
	end, okEnd := rt.touchSelectCaretPoint(last, lastAt)
	return start, end, okStart && okEnd
}

// touchSelectCaretPoint returns the bottom of the caret before rune at in s,
// in window DIPs.
func (rt *engine) touchSelectCaretPoint(s *state, at int) (Point, bool) {
	if s == nil || s.editor == nil || s.editor.layout == nil {
		return Point{}, false
	}
	ed := s.editor
	at = max(0, min(at, ed.buf.n))
	x, y, h := ed.layout.Caret(at)
	wx, wy := s.world.Point(s.x+ed.originX-ed.scrollX+x, s.y+ed.originY+y+h)
	return Point{X: wx, Y: wy}, true
}

// touchSelectHandleAt returns the selection handle under x, y, choosing the
// nearer knob when both are within reach.
func (rt *engine) touchSelectHandleAt(x, y float32) int {
	st := &rt.touchSelect
	if !st.active || !rt.hasVisibleTextSelection() {
		return handleNone
	}
	start, end, ok := rt.touchSelectHandlePoints()
	if !ok {
		return handleNone
	}
	// The knobs hang a radius out from their tips and sit 11 DIPs below them.
	const reach2 = touchSelectHandleReach * touchSelectHandleReach
	dxs, dys := x-(start.X-9), y-(start.Y+11)
	dxe, dye := x-(end.X+9), y-(end.Y+11)
	ds, de := dxs*dxs+dys*dys, dxe*dxe+dye*dye
	if ds <= reach2 && ds <= de {
		return handleStart
	}
	if de <= reach2 {
		return handleEnd
	}
	return handleNone
}

// paintTouchSelectHandles draws the two handles over the window's content,
// as the phone's selection does.
func (rt *engine) paintTouchSelectHandles(p *Painter) {
	start, end, ok := rt.touchSelectHandlePoints()
	if !ok {
		return
	}
	color := p.Theme().Accent
	drawTeardrop(p, start.X, start.Y, color, -1)
	drawTeardrop(p, end.X, end.Y, color, 1)
}

// touchSelectDragHandle moves the held handle to x, y, keeping at least one
// rune selected and never letting the start pass the end. It reports whether
// the selected range changed.
func (rt *engine) touchSelectDragHandle(x, y float32) bool {
	st := &rt.touchSelect
	if !st.active {
		return false
	}
	switch st.handleDrag {
	case handleStart, handleEnd:
	default:
		return false
	}
	var changed bool
	if id := st.standalone; id != 0 {
		changed = rt.touchSelectDragStandaloneHandle(id, x, y)
	} else {
		changed = rt.touchSelectDragSharedHandle(x, y)
	}
	if changed {
		rt.haptic("selection")
		rt.requestFrame()
	}
	return changed
}

// touchSelectDragStandaloneHandle adjusts the selection in one paragraph's
// own editor.
func (rt *engine) touchSelectDragStandaloneHandle(id uint64, x, y float32) bool {
	st := &rt.touchSelect
	s := rt.states[id]
	if s == nil || s.editor == nil || !s.editor.laidOut() {
		return false
	}
	ed := s.editor
	first, last := ed.selection()
	if first >= last {
		return false
	}
	lx, ly := s.local(x, y)
	at := max(0, min(ed.hit(lx, ly), ed.buf.n))
	ed.dragging = false
	if st.handleDrag == handleStart {
		if at >= last {
			at = last - 1
		}
		if at == first {
			return false
		}
		ed.anchor, ed.caret = at, last
	} else {
		if at <= first {
			at = first + 1
		}
		if at == last {
			return false
		}
		ed.anchor, ed.caret = first, at
	}
	return true
}

// touchSelectDragSharedHandle adjusts a Selectable container's selection,
// across its paragraphs.
func (rt *engine) touchSelectDragSharedHandle(x, y float32) bool {
	st := &rt.touchSelect
	scope := rt.selection.scope
	if scope == 0 {
		return false
	}
	first, last, selected := rt.textSelectionBounds()
	if !selected {
		return false
	}
	p := rt.textSelectionAt(scope, x, y)
	if p.id == 0 {
		return false
	}
	if st.handleDrag == handleStart {
		if rt.compareTextPoints(p, last) >= 0 {
			p = rt.touchSelectTextPointBefore(last, scope)
		}
		if p.id == 0 || rt.compareTextPoints(p, first) == 0 {
			return false
		}
		rt.selection.anchor, rt.selection.caret = p, last
	} else {
		if rt.compareTextPoints(p, first) <= 0 {
			p = rt.touchSelectTextPointAfter(first, scope)
		}
		if p.id == 0 || rt.compareTextPoints(p, last) == 0 {
			return false
		}
		rt.selection.anchor, rt.selection.caret = first, p
	}
	rt.selection.unit, rt.selection.dragging = 0, false
	rt.selection.start = [2]textPoint{}
	rt.syncTextSelection()
	return true
}

// touchSelectTextPointBefore returns the rune before p in scope, across its
// paragraphs, or the zero point at its start.
func (rt *engine) touchSelectTextPointBefore(p textPoint, scope uint64) textPoint {
	if s := rt.states[p.id]; s != nil && s.editor != nil && p.at > 0 {
		return textPoint{p.id, min(p.at-1, s.editor.buf.n)}
	}
	for i := rt.textPointIndex(p) - 1; i >= 0; i-- {
		if s := rt.texts[i]; s.textScope == scope && s.editor != nil {
			return textPoint{s.id, max(s.editor.buf.n-1, 0)}
		}
	}
	return textPoint{}
}

// touchSelectTextPointAfter returns the rune after p in scope, across its
// paragraphs, or the zero point at its end.
func (rt *engine) touchSelectTextPointAfter(p textPoint, scope uint64) textPoint {
	if s := rt.states[p.id]; s != nil && s.editor != nil && p.at < s.editor.buf.n {
		return textPoint{p.id, p.at + 1}
	}
	for i := rt.textPointIndex(p) + 1; i < len(rt.texts); i++ {
		if s := rt.texts[i]; s.textScope == scope && s.editor != nil {
			return textPoint{s.id, 0}
		}
	}
	return textPoint{}
}

// touchSelectMouseDown takes a primary mouse press on a selection handle, so
// that it drags the handle instead of starting a new mouse selection.
func (rt *engine) touchSelectMouseDown(x, y float32, button int) bool {
	st := &rt.touchSelect
	if button != 0 || st.dragMouse || st.owned {
		return false
	}
	h := rt.touchSelectHandleAt(x, y)
	if h == handleNone {
		return false
	}
	st.handleDrag, st.dragMouse = h, true
	rt.pointerX, rt.pointerY, rt.pointerIn = x, y, true
	rt.requestFrame()
	return true
}

// touchSelectMouseMove drags a handle held by the mouse.
func (rt *engine) touchSelectMouseMove(x, y float32) bool {
	st := &rt.touchSelect
	if !st.dragMouse || st.handleDrag == handleNone {
		return false
	}
	rt.pointerX, rt.pointerY, rt.pointerIn = x, y, true
	rt.touchSelectDragHandle(x, y)
	rt.requestFrame()
	return true
}

// touchSelectMouseUp lets go of a handle held by the mouse.
func (rt *engine) touchSelectMouseUp(x, y float32, button int) bool {
	st := &rt.touchSelect
	if button != 0 || !st.dragMouse {
		return false
	}
	rt.pointerX, rt.pointerY, rt.pointerIn = x, y, true
	rt.touchSelectDragHandle(x, y)
	st.handleDrag, st.dragMouse = handleNone, false
	rt.setHover(rt.hitChain(x, y))
	rt.requestFrame()
	return true
}

// touchSelectMouseCancel ends a mouse handle drag the system took away.
func (rt *engine) touchSelectMouseCancel() {
	st := &rt.touchSelect
	if st.dragMouse {
		st.handleDrag, st.dragMouse = handleNone, false
		rt.requestFrame()
	}
}
