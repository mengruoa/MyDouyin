package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A text field taking the focus marks the app as editing text, which the
// framework turns into the window's caret, at the field's: Windows' touch
// keyboard follows that caret itself (softkeyboard.go).
func TestTextFocusIsTextEditing(t *testing.T) {
	a := withRoots(&app{pages: []*page{stub("推荐", 2)}})
	tt := newTester(a)
	tt.Frame()
	if a.textEditing {
		t.Fatal("nothing focused yet, and the app is editing text")
	}
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.textEditing {
		t.Fatal("the search field has the focus, and the app knows of no text editing")
	}
	tt.ClickAt(610, 350) // the picture, which keeps no text
	tt.Frame()
	if a.textEditing {
		t.Fatal("a press on the picture left the search field the focus")
	}
}

// manualKeyboard makes the app start the keyboard's program itself, for a
// Windows whose keyboard ignores the caret: one start per tap, and none within
// three seconds of one, since a second start of TabTip.exe toggles it off.
func TestManualKeyboardOncePerTap(t *testing.T) {
	manualKeyboard = true
	t.Cleanup(func() { manualKeyboard = false })
	a := withRoots(&app{pages: []*page{stub("推荐", 2)}})
	tt := newTester(a)
	tt.Frame()
	r, ok := tt.Find("搜索")
	if !ok {
		t.Fatal("the search field is not there")
	}
	fingerTap(tt, r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if !a.softKeyboard.finger || a.softKeyboard.started.IsZero() {
		t.Fatalf("a finger tapping the search field asked for no keyboard: keyboard=%t started=%v",
			a.softKeyboard.finger, a.softKeyboard.started)
	}
	started := a.softKeyboard.started
	time.Sleep(50 * time.Millisecond) // the wall clock of one start to the next
	fingerTap(tt, r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if !a.softKeyboard.started.Equal(started) {
		t.Fatal("a second tap started the keyboard's program again, which toggles it off")
	}
}

// A field that loses the focus for a frame, as one rebuilt or a menu opening
// does, keeps the keyboard; one that stays unfocused for longer puts it away.
func TestManualKeyboardWaitsOutFocusBlips(t *testing.T) {
	manualKeyboard = true
	t.Cleanup(func() { manualKeyboard = false })
	a := withRoots(&app{pages: []*page{stub("推荐", 2)}})
	tt := newTester(a)
	tt.Frame()
	r, ok := tt.Find("搜索")
	if !ok {
		t.Fatal("the search field is not there")
	}
	fingerTap(tt, r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if !a.softKeyboard.finger {
		t.Fatal("a finger's tap asked for no keyboard")
	}
	// The focus goes and comes back within a frame or two: the keyboard stays.
	tt.ClickAt(610, 350)
	tt.Frame()
	if a.softKeyboard.lostAt.IsZero() {
		t.Fatal("the focus going was not noted")
	}
	tt.Advance(keyboardLost - 100*time.Millisecond)
	tt.Frame()
	if !a.softKeyboard.finger {
		t.Fatal("the keyboard went at once, on the first frames of the focus going")
	}
	// It stays away: the keyboard goes.
	tt.Advance(keyboardLost + 100*time.Millisecond)
	tt.Frame()
	if !a.softKeyboard.lostAt.IsZero() || a.softKeyboard.finger {
		t.Fatalf("the keyboard stays with no field focused: keyboard=%t lostAt=%v",
			a.softKeyboard.finger, a.softKeyboard.lostAt)
	}
}

// The test's fingerTap helper lives in touch_test.go; this keeps ui imported
// here for it, where a test of the keyboard's own uses the same helpers.
var _ = ui.PointerTouch

// A keyboard that shows is asked to go when no text field has the focus, and
// one the user put away with its own ✕ is left alone: asking that one again
// would show it back, because TabTip's start is a toggle.
func TestManualKeyboardAsksOnlyAboutOneThatShows(t *testing.T) {
	manualKeyboard = true
	t.Cleanup(func() { manualKeyboard = false })
	old := keyboardShownFn
	shown := false
	keyboardShownFn = func(*app) bool { return shown }
	t.Cleanup(func() { keyboardShownFn = old })

	a := withRoots(&app{pages: []*page{stub("推荐", 2)}})
	tt := newTester(a)
	tt.Frame()
	r, ok := tt.Find("搜索")
	if !ok {
		t.Fatal("the search field is not there")
	}
	fingerTap(tt, r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if !a.softKeyboard.finger {
		t.Fatal("a finger tapping the search field asked for no keyboard")
	}

	// The keyboard came up, and the focus then goes and stays gone: it goes.
	shown = true
	a.softKeyboard.readAt = time.Time{} // read the keyboard again
	tt.Frame()
	a.softKeyboard.started = time.Time{} // the once-per-tap guard is free again
	tt.ClickAt(610, 350)
	tt.Frame()
	tt.Advance(keyboardLost + 100*time.Millisecond)
	tt.Frame()
	if a.softKeyboard.started.IsZero() {
		t.Fatal("a keyboard that shows was not asked to go when the focus went")
	}

	// The user closes the keyboard itself, then the focus goes: nothing to ask.
	shown = false
	a.softKeyboard.readAt = time.Time{} // read the keyboard again
	fingerTap(tt, r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	shown = false
	a.softKeyboard.readAt = time.Time{}
	tt.Frame()
	a.softKeyboard.started = time.Time{}
	tt.ClickAt(610, 350)
	tt.Frame()
	tt.Advance(keyboardLost + 100*time.Millisecond)
	tt.Frame()
	if !a.softKeyboard.started.IsZero() {
		t.Fatal("a keyboard the user put away was asked to go, which shows it again")
	}
}
