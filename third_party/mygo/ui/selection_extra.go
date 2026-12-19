package ui

// HasTextSelection reports whether the window holds a non-empty selection of
// selectable text, in a Selectable container or a Selectable paragraph alone.
// Apps that also take a drag for a gesture ask it to let a drag over text
// select as it always does.
func (e Element) HasTextSelection() bool {
	n := e.lookup()
	if n == nil {
		return false
	}
	rt := n.c.rt
	if sel := rt.selection; sel.scope != 0 && (sel.anchor.id != sel.caret.id || sel.anchor.at != sel.caret.at) {
		return true
	}
	// A Selectable paragraph of its own keeps its selection in its editor,
	// not in a container's shared scope.
	for _, s := range rt.texts {
		if s.editor != nil && s.flags&flagSelectable != 0 && s.editor.anchor != s.editor.caret {
			return true
		}
	}
	return false
}
