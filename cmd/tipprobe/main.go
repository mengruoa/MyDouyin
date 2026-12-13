// Command tipprobe toggles Windows' touch keyboard through ITipInvocation, the
// interface the taskbar's own keyboard button uses, and lists the windows of
// the keyboard's programs before and after: the app shows and hides the
// keyboard with this, where starting TabTip.exe only toggles it and WM_CLOSE
// reaches the older keyboard's window alone.
package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32  = windows.NewLazySystemDLL("ole32.dll")
	user32 = windows.NewLazySystemDLL("user32.dll")

	procCoInitializeEx    = ole32.NewProc("CoInitializeEx")
	procCoCreateInstance  = ole32.NewProc("CoCreateInstance")
	procCoUninitialize    = ole32.NewProc("CoUninitialize")
	procGetForeground     = user32.NewProc("GetForegroundWindow")
	procEnumWindows       = user32.NewProc("EnumWindows")
	procIsWindowVisible   = user32.NewProc("IsWindowVisible")
	procGetWindowRect     = user32.NewProc("GetWindowRect")
	procGetClassNameW     = user32.NewProc("GetClassNameW")
	procGetWindowThreadID = user32.NewProc("GetWindowThreadProcessId")
	procGetSystemMetrics  = user32.NewProc("GetSystemMetrics")
)

// CLSID_TipInvocation and IID_ITipInvocation.
var (
	clsidTip = guid{0x4ce576fa, 0x83dc, 0x4f88, [8]byte{0x95, 0x1c, 0x9d, 0x07, 0x82, 0xb4, 0xe3, 0x76}}
	iidTip   = guid{0x37c994e7, 0x432b, 0x4834, [8]byte{0xa2, 0xf7, 0xdc, 0xe1, 0xf1, 0x3b, 0x83, 0x4b}}
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// tipToggle shows the touch keyboard where it hides, and hides it where it
// shows, as the taskbar's button does.
func tipToggle(hwnd uintptr) error {
	const (
		coinitApartmentThreaded = 0x2
		clsctxInprocServer      = 0x1
	)
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if int32(hr) != 0 && int32(hr) != 1 { // S_FALSE is fine: already initialized
		return fmt.Errorf("CoInitializeEx: %#x", hr)
	}
	defer procCoUninitialize.Call()
	var p unsafe.Pointer
	r, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidTip)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidTip)), uintptr(unsafe.Pointer(&p)))
	if int32(r) != 0 || p == nil {
		return fmt.Errorf("CoCreateInstance: %#x", r)
	}
	// IUnknown's three methods come first; Toggle is the fourth.
	vtbl := *(*[4]uintptr)(p)
	toggled, _, _ := syscall.Syscall(vtbl[3], 1, uintptr(p), hwnd, 0)
	release, _, _ := syscall.Syscall(vtbl[2], 1, uintptr(p), 0, 0)
	_, _ = release, toggled
	if int32(toggled) != 0 {
		return fmt.Errorf("Toggle: %#x", toggled)
	}
	return nil
}

type rect struct{ Left, Top, Right, Bottom int32 }

var keyboardPrograms = map[string]bool{"tabtip.exe": true, "textinputhost.exe": true, "inputapp.exe": true}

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

// list prints the keyboard programs' windows, and reports how many are the
// keyboard itself: visible, and smaller than the screen.
func list(label string) int {
	fmt.Printf("--- %s\n", label)
	keyboards := 0
	cb := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var pid uint32
		procGetWindowThreadID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		name := strings.ToLower(filepath.Base(processImage(pid)))
		if !keyboardPrograms[name] {
			return 1
		}
		var r rect
		procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
		class := make([]uint16, 256)
		n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		w, h := r.Right-r.Left, r.Bottom-r.Top
		sx, _, _ := procGetSystemMetrics.Call(0)
		sy, _, _ := procGetSystemMetrics.Call(1)
		keyboard := vis != 0 && w >= 240 && h >= 120 && !(int64(w) >= int64(sx) && int64(h) >= int64(sy))
		if keyboard {
			keyboards++
		}
		fmt.Printf("  %s hwnd=%#x visible=%v %dx%d at %d,%d class=%q keyboard=%v\n",
			name, hwnd, vis != 0, w, h, r.Left, r.Top, windows.UTF16ToString(class[:n]), keyboard)
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return keyboards
}

func main() {
	before := list("before")
	fg, _, _ := procGetForeground.Call()
	fmt.Printf("foreground window %#x\n", fg)
	if err := tipToggle(fg); err != nil {
		fmt.Printf("ITipInvocation: %v\n", err)
	} else {
		fmt.Println("ITipInvocation: Toggle returned S_OK")
	}
	time.Sleep(1500 * time.Millisecond)
	after := list("after")
	fmt.Printf("keyboards: %d before, %d after\n", before, after)
}
