// Command kbprobe lists the windows of Windows' touch keyboard programs, and
// says whether the app's own look for it (keyboardWindow, softkeyboard_windows.go)
// finds one: a window wide and tall enough to be the keyboard, of TabTip.exe,
// TextInputHost.exe or InputApp.exe, visible.
package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows        = user32.NewProc("EnumWindows")
	procEnumChildWindows   = user32.NewProc("EnumChildWindows")
	procIsWindowVisible    = user32.NewProc("IsWindowVisible")
	procGetWindowRect      = user32.NewProc("GetWindowRect")
	procGetClassNameW      = user32.NewProc("GetClassNameW")
	procGetWindowThreadPID = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowLongPtrW  = user32.NewProc("GetWindowLongPtrW")
	procGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
)

// smCxScreen and smCyScreen are SM_CXSCREEN and SM_CYSCREEN.
const (
	smCxScreen = 0
	smCyScreen = 1
)

type rect struct{ Left, Top, Right, Bottom int32 }

var keyboardPrograms = map[string]bool{
	"tabtip.exe":        true,
	"textinputhost.exe": true,
	"inputapp.exe":      true,
}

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

// find is the app's keyboardWindow: the window wide and tall enough to be the
// keyboard itself, of one of the keyboard's programs, that shows.
func find() uintptr {
	var got uintptr
	cb := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		var r rect
		if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
			return 1
		}
		if r.Right-r.Left < 240 || r.Bottom-r.Top < 120 {
			return 1
		}
		sx, _, _ := procGetSystemMetrics.Call(smCxScreen)
		sy, _, _ := procGetSystemMetrics.Call(smCyScreen)
		if int64(r.Right-r.Left) >= int64(sx) && int64(r.Bottom-r.Top) >= int64(sy) {
			return 1 // the whole screen: TextInputHost's own, not the keyboard
		}
		var pid uint32
		procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid == 0 || !keyboardPrograms[strings.ToLower(filepath.Base(processImage(pid)))] {
			return 1
		}
		got = hwnd
		return 0
	})
	procEnumWindows.Call(cb, 0)
	return got
}

func main() {
	fmt.Printf("the app's keyboardWindow(): %#x\n\n", find())
	cb := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var pid uint32
		procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		name := strings.ToLower(filepath.Base(processImage(pid)))
		if !keyboardPrograms[name] {
			return 1
		}
		var r rect
		procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
		class := make([]uint16, 256)
		n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		const gwlExStyle = uintptr(0xFFFFFFFFFFFFFFEC) // GWL_EXSTYLE, -20
		ex, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(gwlExStyle))
		fmt.Printf("%s hwnd=%#x visible=%v size=%dx%d at %d,%d class=%q exstyle=%#x\n",
			name, hwnd, vis != 0, r.Right-r.Left, r.Bottom-r.Top, r.Left, r.Top,
			windows.UTF16ToString(class[:n]), ex)
		// The keyboard may be a child of the program's top-level window, which
		// EnumWindows does not list (Windows 11's TextInputHost hosts its
		// keyboard in a full-screen window of its own).
		child := syscall.NewCallback(func(chwnd, _ uintptr) uintptr {
			var cr rect
			procGetWindowRect.Call(chwnd, uintptr(unsafe.Pointer(&cr)))
			cclass := make([]uint16, 256)
			cn, _, _ := procGetClassNameW.Call(chwnd, uintptr(unsafe.Pointer(&cclass)), uintptr(len(cclass)))
			cvis, _, _ := procIsWindowVisible.Call(chwnd)
			cw, ch := cr.Right-cr.Left, cr.Bottom-cr.Top
			if cw == 0 && ch == 0 {
				return 1
			}
			fmt.Printf("    child hwnd=%#x visible=%v size=%dx%d at %d,%d class=%q\n",
				chwnd, cvis != 0, cw, ch, cr.Left, cr.Top, windows.UTF16ToString(cclass[:cn]))
			return 1
		})
		procEnumChildWindows.Call(hwnd, child, 0)
		return 1
	})
	procEnumWindows.Call(cb, 0)
}
