//go:build !windows

package app

// showSoftKeyboard does nothing where the system has no touch keyboard of
// its own, which comes with the hardware only.
func (a *app) showSoftKeyboard() {}

// hideSoftKeyboard does nothing where the system has no touch keyboard of
// its own.
func (a *app) hideSoftKeyboard() {}

// keyboardShown reports no keyboard, where the system has none of its own.
func (a *app) keyboardShown() bool { return false }

// dumpKeyboardWindows logs nothing where the system has no touch keyboard.
func dumpKeyboardWindows() {}
