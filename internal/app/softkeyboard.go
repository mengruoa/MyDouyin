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
	// tapWasEditing is whether a text field had the focus when the finger
	// landed: a tap that takes a field's focus asks for the keyboard, and a
	// tap that takes the focus away — the blur itself — must not.
	tapWasEditing bool
	finger        bool // a finger showed it, which shows it again as the window returns
	// started is when the app last started the keyboard's program: starting it
	// again toggles it, so one it started twice goes at once.
	started time.Time
	// lostAt is when the text field last lost the focus, which puts the
	// keyboard away once it stays lost: a frame's blip, as a field rebuilt or
	// a menu opening, must not put away the keyboard a tap just made.
	lostAt time.Time
	// shown is whether the keyboard showed as the app last read it, at readAt:
	// the app goes by what the keyboard does, not by what it asked of it, since
	// the user closes it with its own ✕ and the app never hears of that.
	shown  bool
	readAt time.Time
}

// manualKeyboard says the app starts the touch keyboard's program itself, as
// it does where the system's keyboard comes and goes with no field of its own:
// DY_TOUCH_KEYBOARD=system lets the system's own, which follows the window's
// caret (third_party/mygo), have it.
var manualKeyboard = os.Getenv("DY_TOUCH_KEYBOARD") != "system"

// keyboardShownFn reads whether a keyboard window shows; the tests set it,
// where there is no window of the app's to have a keyboard of its own.
var keyboardShownFn = func(a *app) bool {
	if a.win == nil {
		return false
	}
	return a.keyboardShown()
}

const (
	// keyboardAgain is how long after starting the keyboard the app starts it
	// not again: a second start of TabTip.exe toggles it off. Short, so that a
	// field tapped after the keyboard's own ✕ puts it back.
	keyboardAgain = 500 * time.Millisecond
	// keyboardLost is how long the text field has to stay unfocused before
	// the app puts the keyboard away.
	keyboardLost = 600 * time.Millisecond
	// keyboardPoll is how often the app reads whether the keyboard shows: it
	// takes a moment to come or go, and reading it every frame would count it
	// as gone while it opens.
	keyboardPoll = 200 * time.Millisecond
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
	shown := a.keyboardShownAt(now)
	tapped := kb.tapped
	wasEditing := kb.tapWasEditing
	if textFocused {
		// A tap is the field's from the frame the field has the focus: the
		// frame a finger lands in builds the field before the app knows it took
		// the focus, so the tap waits one frame for it.
		kb.tapped, kb.tapWasEditing = false, false
	}
	switch {
	case textFocused && tapped && !wasEditing:
		// A finger taking a field's focus asks for the keyboard; one that takes
		// the focus away — the blur itself — does not, or putting the keyboard
		// away would show it.
		kb.lostAt = time.Time{}
		if !shown { // one that shows already is not asked again, which toggles it off
			kb.finger = true
			touchLogf("键盘: 手指点了文本框, shown=%v → 请求弹出", shown)
			a.setSoftKeyboard(true)
		} else {
			touchLogf("键盘: 手指点了文本框, 已弹着 → 不动")
		}
	case !textFocused && kb.finger: // it is up, and the focus went
		// It stays up through a frame's blip, the focus of a field rebuilt or
		// of a menu opening, and goes once the focus stays elsewhere.
		if kb.lostAt.IsZero() {
			kb.lostAt = now
			c.After(keyboardLost)
		} else if now.Sub(kb.lostAt) >= keyboardLost {
			kb.finger, kb.lostAt = false, time.Time{}
			touchLogf("键盘: 焦点没了, shown=%v → %s", shown, onOff(shown, "请求收起", "什么也不做"))
			dumpKeyboardWindows() // the windows as they are with the keyboard up
			if shown {            // one the user put away already is nothing to put away
				a.setSoftKeyboard(false)
			}
		}
	}
	if textFocused {
		kb.lostAt = time.Time{}
	}
	kb.text = textFocused
}

// keyboardShownAt reads whether the keyboard shows, at most every keyboardPoll,
// and reports the reading since.
func (a *app) keyboardShownAt(now time.Time) bool {
	kb := &a.softKeyboard
	if now.Sub(kb.readAt) < keyboardPoll {
		return kb.shown
	}
	up := keyboardShownFn(a)
	if up != kb.shown {
		touchLogf("键盘: shown %v → %v", kb.shown, up)
		dumpKeyboardWindows()
	}
	kb.readAt, kb.shown = now, up
	return kb.shown
}

// setSoftKeyboard asks the keyboard to show, or to go, and asks nothing again
// until keyboardAgain passed: a keyboard that takes a moment to come or go
// must not be asked twice, which would undo the first ask.
func (a *app) setSoftKeyboard(show bool) {
	kb := &a.softKeyboard
	if wall := time.Now(); wall.Sub(kb.started) < keyboardAgain {
		return
	}
	kb.started = time.Now()
	kb.readAt = time.Time{} // read it again next frame
	if show {
		a.showSoftKeyboard()
		return
	}
	a.hideSoftKeyboard()
}

// edited notes that the text field in has the focus, for the touch keyboard,
// and gives it back, for the fields that bind no handle view knows.
func (a *app) edited(in ui.Element) ui.Element {
	if in.Focused() {
		a.textEditing = true
	}
	return in
}
