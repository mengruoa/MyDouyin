//go:build windows

package app

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows shows its touch keyboard as a program of its own: TextInputHost.exe
// on Windows 10 and 11, whose window the system moves about and shows as a
// text field takes the focus, and TabTip.exe before it. The framework keeps
// none up for a window that draws its own text fields, so the app starts the
// program as the taskbar's own keyboard button does, looks for its window to
// know whether it stayed up, and closes it as no field has the focus.
//
// Its window is found by the program it belongs to, as its class is not one:
// IPTip_Main_Window is TabTip's alone, and the keyboard of Windows 11 is a
// window of TextInputHost.exe that shows and hides with the text focus.

var user32lazy = windows.NewLazySystemDLL("user32.dll")

// tabTipWindow is the class of the touch keyboard's window, TabTip.exe's own.
const tabTipWindow = "IPTip_Main_Window"

// smCxScreen and smCyScreen are SM_CXSCREEN and SM_CYSCREEN: the primary
// screen, in pixels, which the keyboard is smaller than.
const (
	smCxScreen = 0
	smCyScreen = 1
)

// touchScreen says whether the machine has a touch screen, where a touch
// keyboard is of use. DY_TOUCH_KEYBOARD=1 or =0 says so instead of it.
func touchScreen() bool {
	switch os.Getenv("DY_TOUCH_KEYBOARD") {
	case "1":
		return true
	case "0":
		return false
	}
	// SM_DIGITIZER: NID_INTEGRATED_TOUCH and NID_EXTERNAL_TOUCH.
	const smDigitizer = 94
	n, _, _ := user32lazy.NewProc("GetSystemMetrics").Call(smDigitizer)
	return n&(1|2) != 0
}

// keyboardPrograms are the programs whose window a touch keyboard shows in.
var keyboardPrograms = map[string]bool{
	"tabtip.exe":        true, // Windows 7 to 10's, and the one an app starts
	"textinputhost.exe": true, // Windows 10 and 11's
	"inputapp.exe":      true, // the IME's touch layout
}

// The window EnumWindows is looking for, found by enumKeyboardWindow.
var (
	foundWindow  uintptr
	foundVisible bool
)

// enumKeyboardWindow is the callback of EnumWindows: it keeps the window of a
// keyboard program, one wide and tall enough to be the keyboard itself rather
// than a window of its program's, and stops there.
var enumKeyboardWindow = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
	vis, _, _ := user32lazy.NewProc("IsWindowVisible").Call(hwnd)
	if vis == 0 {
		return 1 // next
	}
	var r struct{ Left, Top, Right, Bottom int32 }
	if ok, _, _ := user32lazy.NewProc("GetWindowRect").Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return 1
	}
	if r.Right-r.Left < 240 || r.Bottom-r.Top < 120 {
		return 1 // not the keyboard, which is wide and tall
	}
	// TextInputHost keeps a window of the whole screen up whether its keyboard
	// shows or not, and it belongs to the same program as the keyboard: only a
	// window smaller than the screen is the keyboard itself.
	sx, _, _ := user32lazy.NewProc("GetSystemMetrics").Call(smCxScreen)
	sy, _, _ := user32lazy.NewProc("GetSystemMetrics").Call(smCyScreen)
	if int64(r.Right-r.Left) >= int64(sx) && int64(r.Bottom-r.Top) >= int64(sy) {
		return 1 // the whole screen: TextInputHost's own, not the keyboard
	}
	var pid uint32
	user32lazy.NewProc("GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || !keyboardPrograms[strings.ToLower(filepath.Base(processImage(pid)))] {
		return 1
	}
	foundWindow, foundVisible = hwnd, true
	return 0 // found
})

// keyboardWindow finds the touch keyboard's window, 0 where it shows none.
func keyboardWindow() uintptr {
	foundWindow, foundVisible = 0, false
	if r, _, _ := user32lazy.NewProc("EnumWindows").Call(enumKeyboardWindow, 0); r == 0 && !foundVisible {
		return 0
	}
	if !foundVisible {
		return 0
	}
	return foundWindow
}

// processImage is the program of pid, "" where it is gone.
func processImage(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

// tabTipPath is the touch keyboard's program, "" where the Windows at hand
// has none.
func tabTipPath() string {
	for _, dir := range []string{os.Getenv("CommonProgramFiles"), os.Getenv("ProgramFiles")} {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, "microsoft shared", "ink", "TabTip.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// shellOpen starts the program at path as the shell does, which starts Windows'
// own signed programs that ask for elevation, as TabTip.exe does, where a
// process creating it is refused ("The requested operation requires elevation").
func shellOpen(path string) error {
	verb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	shell32 := windows.NewLazySystemDLL("shell32.dll")
	const swShowNoActivate = 4 // it shows in front without taking the keyboard
	r, _, callErr := shell32.NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, 0, swShowNoActivate)
	if r <= 32 {
		return fmt.Errorf("ShellExecuteW: %d (%v)", r, callErr)
	}
	return nil
}

// keyboardShown reports whether the touch keyboard shows. The WinRT InputPane
// knows even where the keyboard has no window of its own to find: Windows 11's
// keyboard is drawn in a full-screen host that shows whether it does or not.
func (a *app) keyboardShown() bool {
	return keyboardWindow() != 0
}

// dumpKeyboardWindows logs every window of the keyboard's programs, so a
// report shows where the keyboard lives on the Windows at hand, and which of
// them the app's look for it takes.
func dumpKeyboardWindows() {
	if !touchLogOn() {
		return
	}
	sx, _, _ := user32lazy.NewProc("GetSystemMetrics").Call(smCxScreen)
	sy, _, _ := user32lazy.NewProc("GetSystemMetrics").Call(smCyScreen)
	type win struct {
		hwnd           uintptr
		vis            bool
		r              struct{ Left, Top, Right, Bottom int32 }
		class, program string
		isKb           bool
	}
	var wins []win
	cb := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var pid uint32
		user32lazy.NewProc("GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		name := strings.ToLower(filepath.Base(processImage(pid)))
		if !keyboardPrograms[name] {
			return 1
		}
		w := win{hwnd: hwnd, program: name}
		v, _, _ := user32lazy.NewProc("IsWindowVisible").Call(hwnd)
		w.vis = v != 0
		user32lazy.NewProc("GetWindowRect").Call(hwnd, uintptr(unsafe.Pointer(&w.r)))
		class := make([]uint16, 256)
		n, _, _ := user32lazy.NewProc("GetClassNameW").Call(hwnd, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
		w.class = syscall.UTF16ToString(class[:n])
		wd, ht := w.r.Right-w.r.Left, w.r.Bottom-w.r.Top
		w.isKb = w.vis && wd >= 240 && ht >= 120 && !(int64(wd) >= int64(sx) && int64(ht) >= int64(sy))
		wins = append(wins, w)
		return 1
	})
	user32lazy.NewProc("EnumWindows").Call(cb, 0)
	for _, w := range wins {
		touchLogf("键盘窗口: %s %#x visible=%v %dx%d at %d,%d class=%q 是键盘=%v",
			w.program, w.hwnd, w.vis, w.r.Right-w.r.Left, w.r.Bottom-w.r.Top, w.r.Left, w.r.Top, w.class, w.isKb)
	}
	if len(wins) == 0 {
		touchLogf("键盘窗口: 没有键盘程序的窗口")
	}
}

// showSoftKeyboard starts the touch keyboard, where the machine has a touch
// screen and the program is there, as the taskbar's keyboard button does.
func (a *app) showSoftKeyboard() {
	if a.win == nil || !touchScreen() || a.keyboardShown() {
		return
	}
	path := tabTipPath()
	if path == "" {
		return
	}
	if err := shellOpen(path); err != nil {
		log.Printf("touch keyboard: starting TabTip: %v", err)
		return
	}
	touchLogf("键盘: 启动 TabTip")
	log.Printf("touch keyboard: started for a text field a finger tapped")
}

// hideSoftKeyboard puts the touch keyboard away: TabTip's own window closes,
// and the keyboard of Windows 11, a window of TextInputHost's that closes for
// no WM_CLOSE of ours, goes by starting TabTip again, the same toggle the
// taskbar's button uses. Hiding its window instead would leave the keyboard
// thinking it still shows, and the next start would put it away.
func (a *app) hideSoftKeyboard() {
	if a.win == nil {
		return
	}
	name, err := syscall.UTF16PtrFromString(tabTipWindow)
	if err == nil {
		hwnd, _, _ := user32lazy.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(name)), 0)
		if hwnd != 0 {
			const wmClose = 0x0010
			user32lazy.NewProc("PostMessageW").Call(hwnd, wmClose, 0, 0)
			touchLogf("键盘: WM_CLOSE IPTip %#x", hwnd)
			log.Printf("touch keyboard: no text field has the focus, closing IPTip_Main_Window")
			return
		}
	}
	hwnd := keyboardWindow()
	if hwnd == 0 {
		touchLogf("键盘: 没找到键盘窗口")
		return
	}
	path := tabTipPath()
	if path == "" {
		return
	}
	if err := shellOpen(path); err != nil {
		log.Printf("touch keyboard: hiding: %v", err)
		return
	}
	touchLogf("键盘: 再次启动 TabTip 以收起 (窗口 %#x)", hwnd)
	log.Printf("touch keyboard: no text field has the focus, toggled it away")
}
