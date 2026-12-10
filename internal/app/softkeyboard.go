package app

import (
	"os"
	"time"

	"github.com/egoist/mygo/ui"
)

// A softKeyboard is the system's on-screen keyboard while a text field has
// the focus, which a finger tapped there: Windows' touch keyboard
// (softkeyboard_windows.go), and nothing where the platform has none.
//
// Windows shows one of its own for a text field of a window that tells it
// where the text is, as a text store does. This app draws its own fields and
// keeps none, so the app starts the system's keyboard itself, once, as a
// finger taps a field. It goes as the field loses the focus: a tap anywhere
// else takes it from it, the window's root taking the focus of a press that no
// field of its own takes (view), and the system puts its keyboard away as the
// text field's input goes.
type softKeyboard struct {
	text   bool // a text field has the focus
	tapped bool // a finger tapped one, which shows the keyboard
	finger bool // a finger showed it, which shows it again as the window returns
	// started is when the app last started the keyboard's program: starting it
	// again toggles it, so one it started twice goes at once.
	started time.Time
	// lostAt is when the text field last lost the focus, which puts the
	// keyboard away once it stays lost: a frame's blip, as a field rebuilt or
	// a menu opening, must not put away the keyboard a tap just made.
	lostAt time.Time
	// launched says the app started the keyboard's program
	// (softkeyboard_windows.go).
	launched bool
}

// manualKeyboard says the app starts the touch keyboard's program itself, as
// it does where the system's keyboard comes and goes with no field of its own:
// DY_TOUCH_KEYBOARD=system lets the system's own, which follows the window's
// caret (third_party/mygo), have it.
var manualKeyboard = os.Getenv("DY_TOUCH_KEYBOARD") != "system"

const (
	// keyboardAgain is how long after starting the keyboard the app starts it
	// not again: a second start of TabTip.exe toggles it off. Short, so that a
	// field tapped after the keyboard's own ✕ puts it back.
	keyboardAgain = 500 * time.Millisecond
	// keyboardLost is how long the text field has to stay unfocused before
	// the app puts the keyboard away.
	keyboardLost = 600 * time.Millisecond
)

// touchKeyboard shows the system's on-screen keyboard as a finger taps a text
// field, and hides it once none has the focus: one tap, one keyboard, and none
// asked for again by itself, so one the user puts away stays away. A field
// tapped again while it shows starts nothing: the keyboard's own program
// toggles on a second start.
func (a *app) touchKeyboard(c *ui.Context, textFocused bool) {
	kb := &a.softKeyboard
	if !manualKeyboard {
		// The framework gives the window's thread a caret at the text field's,
		// which is what Windows' touch keyboard follows: it shows its keyboard
		// itself, as it does for an edit control's, and puts it away as the
		// caret goes. Starting TabTip here would toggle that keyboard off.
		kb.text = textFocused
		return
	}
	now := c.Now()
	switch {
	case textFocused && (!kb.text || kb.tapped): // a field takes the focus, or a finger taps it
		kb.lostAt = time.Time{}
		if wall := time.Now(); wall.Sub(kb.started) >= keyboardAgain {
			kb.started = wall
			a.showSoftKeyboard()
		}
		kb.finger, kb.tapped = true, false
	case !textFocused && kb.finger: // it is up, and the focus went
		// It stays up through a frame's blip, the focus of a field rebuilt or
		// of a menu opening, and goes once the focus stays elsewhere.
		if kb.lostAt.IsZero() {
			kb.lostAt = now
			c.After(keyboardLost)
		} else if now.Sub(kb.lostAt) >= keyboardLost {
			a.hideSoftKeyboard()
			kb.finger, kb.tapped, kb.lostAt = false, false, time.Time{}
			kb.started = time.Time{}
		}
	}
	if textFocused {
		kb.lostAt = time.Time{}
	}
	kb.text = textFocused
}

// edited notes that the text field in has the focus, for the touch keyboard,
// and gives it back, for the fields that bind no handle view knows.
func (a *app) edited(in ui.Element) ui.Element {
	if in.Focused() {
		a.textEditing = true
	}
	return in
}
