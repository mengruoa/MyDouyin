package ui

// HasTextSelection reports whether the window holds a visible, non-empty
// selection of selectable text, in a Selectable container or a Selectable
// paragraph alone. Apps that also take a drag for a gesture ask it to let a
// drag over text select as it always does.
func (e Element) HasTextSelection() bool {
	n := e.lookup()
	if n == nil {
		return false
	}
	return n.c.rt.hasVisibleTextSelection()
}

// hasVisibleTextSelection reports whether selectable text shows a selection
// in this window, either the shared selection of a container or the editor's
// own selection of a paragraph selecting alone.
func (rt *engine) hasVisibleTextSelection() bool {
	if sel := rt.selection; sel.scope != 0 && (sel.anchor.id != sel.caret.id || sel.anchor.at != sel.caret.at) {
		f := rt.states[rt.focused]
		if rt.windowFocus() && f != nil && f.textScope == sel.scope && f.flags&flagDisabled == 0 && !f.transparent {
			return true
		}
	}
	for _, s := range rt.texts {
		if s.editor != nil && s.flags&flagSelectable != 0 && s.flags&flagEditable == 0 &&
			!s.transparent && s.editor.anchor != s.editor.caret && rt.textSelectionVisible(s) {
			return true
		}
	}
	return false
}

// TouchSelecting reports whether a finger's long press chose selectable text
// that is still selected and showing. Its copy action uses the methods below;
// a mouse drag does not set it.
func (e Element) TouchSelecting() bool {
	n := e.lookup()
	if n == nil {
		return false
	}
	rt := n.c.rt
	return rt.touchSelect.active && rt.hasVisibleTextSelection()
}

// TouchSelectionBounds returns where the finger's selected text shows, in
// window DIPs, for placing a copy action over it. ok is false where no touch
// selection shows.
func (e Element) TouchSelectionBounds() (r Rect, ok bool) {
	n := e.lookup()
	if n == nil {
		return r, false
	}
	rt := n.c.rt
	if !rt.touchSelect.active || !rt.hasVisibleTextSelection() {
		return r, false
	}
	add := func(s *state, from, to int) {
		if s == nil || s.editor == nil || s.editor.layout == nil || from >= to {
			return
		}
		ox, oy := s.x+s.editor.originX-s.editor.scrollX, s.y+s.editor.originY
		for _, part := range s.editor.layout.Selection(from, to) {
			if part.W <= 0 || part.H <= 0 {
				continue
			}
			q := transformRect(s.world, Rect{ox + part.X, oy + part.Y, part.W, part.H})
			if !ok {
				r, ok = q, true
				continue
			}
			x0, y0 := min(r.X, q.X), min(r.Y, q.Y)
			x1, y1 := max(r.X+r.W, q.X+q.W), max(r.Y+r.H, q.Y+q.H)
			r = Rect{x0, y0, x1 - x0, y1 - y0}
		}
	}
	if id := rt.touchSelect.standalone; id != 0 {
		s := rt.states[id]
		if s == nil || s.editor == nil {
			return r, false
		}
		a, b := s.editor.selection()
		add(s, a, b)
		return r, ok
	}
	a, b, selected := rt.textSelectionBounds()
	if !selected {
		return r, false
	}
	first, last := rt.textPointIndex(a), rt.textPointIndex(b)
	for i := first; i <= last; i++ {
		p := rt.texts[i]
		if p.textScope != rt.selection.scope || p.editor == nil {
			continue
		}
		from, to := 0, p.editor.buf.n
		if i == first {
			from = min(a.at, to)
		}
		if i == last {
			to = min(b.at, to)
		}
		add(p, from, to)
	}
	return r, ok
}

// CopyTouchSelection copies the text a finger selected, including a
// container's CopyData, and reports whether there was a selection to copy.
func (e Element) CopyTouchSelection() bool {
	n := e.lookup()
	if n == nil {
		return false
	}
	rt := n.c.rt
	if !rt.touchSelect.active {
		return false
	}
	if id := rt.touchSelect.standalone; id != 0 {
		s := rt.states[id]
		if s == nil || s.editor == nil {
			return false
		}
		a, b := s.editor.selection()
		if a > b {
			a, b = b, a
		}
		if a == b {
			return false
		}
		rt.host.writeClipboard(s.editor.buf.slice(a, b))
		return true
	}
	a, _, selected := rt.textSelectionBounds()
	if !selected {
		return false
	}
	s := rt.states[a.id]
	return s != nil && rt.textSelectionCommand(s, "copy")
}

// ClearTouchSelection puts away the selection a finger made and its copy
// action. It leaves text inputs and a mouse's own selections alone.
func (e Element) ClearTouchSelection() {
	n := e.lookup()
	if n == nil {
		return
	}
	rt := n.c.rt
	st := &rt.touchSelect
	if !st.active {
		return
	}
	if p := rt.pressed; p != nil && p.id == st.press {
		if p.editor != nil {
			p.editor.release()
		}
		p.pressed = false
		rt.pressed = nil
		rt.setHover(nil)
	}
	rt.selection = textSelection{}
	for _, s := range rt.texts {
		if s.editor != nil && s.flags&flagSelectable != 0 && s.flags&flagEditable == 0 {
			s.editor.anchor, s.editor.caret = 0, 0
		}
	}
	*st = touchSelectState{}
	rt.requestFrame()
}
