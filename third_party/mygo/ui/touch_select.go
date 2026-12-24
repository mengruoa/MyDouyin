package ui

import "time"

// touchSelectState is a finger's long press on selectable text on a desktop
// touch screen. A press held still over Selectable text starts a selection;
// moving the finger then extends it, and lifting leaves the selection and its
// copy action in place. Only desktop builds handle it here: phones already
// select and edit text through touch.go and their system's edit menu.
type touchSelectState struct {
	// ids are the fingers down in this touch sequence, in the order they
	// landed. A second finger gives up the text gesture and lets it scroll
	// or pinch.
	ids []uint64
	// down says this finger began the gesture; finger is its platform ID.
	down   bool
	finger uint64
	// waiting says the press is held over selectable text, before its long
	// press is due at at; x0, y0 is where it landed and x, y where it is.
	waiting bool
	at      time.Time
	x0, y0  float32
	x, y    float32
	// active says touch selection made the current selection, which stays
	// selected and offers its copy action after the finger lifts.
	active bool
	// owned says the finger down began that selection and is still dragging
	// it. Its scrolls and its tap at the end belong to the gesture.
	owned bool
	// consume swallows the synthetic pointer events a backend makes when
	// the selecting finger lifts, until that sequence ends or a new finger
	// lands.
	consume bool
	// press is the paragraph whose press the drag holds, for letting go.
	press uint64
	// standalone is the paragraph selecting alone, with no Selectable
	// container and its selection in its own editor, or 0.
	standalone uint64
	// handleDrag is the selection handle a finger or the mouse is dragging
	// (handleStart or handleEnd), or handleNone. dragMouse says the mouse
	// holds it rather than the selecting finger.
	handleDrag int
	dragMouse  bool
}
