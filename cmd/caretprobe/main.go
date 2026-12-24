// Command caretprobe shows what Windows reports of a native UI window's
// caret, which its touch keyboard follows: GetGUIThreadInfo's hwndCaret and
// rcCaret for the thread that owns the window, beside the text field that
// says where its caret is. The framework's own side of it (third_party/mygo's
// PATCH.md) says the same with MYGO_CARET=1.
//
//	MYGO_CARET=1 go run ./cmd/caretprobe
package main

import (
	"fmt"
	"log"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

var (
	user32lazy                   = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW              = user32lazy.NewProc("FindWindowW")
	procGetWindowThreadProcessID = user32lazy.NewProc("GetWindowThreadProcessId")
	procGetGUIThreadInfo         = user32lazy.NewProc("GetGUIThreadInfo")
)

// guiThreadInfo is GUITHREADINFO.
type guiThreadInfo struct {
	CbSize        uint32
	Flags         uint32
	HwndActive    uintptr
	HwndFocus     uintptr
	HwndCapture   uintptr
	HwndMenuOwner uintptr
	HwndMoveSize  uintptr
	HwndCaret     uintptr
	RcCaret       struct{ Left, Top, Right, Bottom int32 }
}

// caretInfo says what the window's thread reports of its caret.
func caretInfo(title string) string {
	t, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return err.Error()
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(t)))
	if hwnd == 0 {
		return "window not found"
	}
	// The thread is the call's own return, the process id the one it writes.
	tid, _, _ := procGetWindowThreadProcessID.Call(hwnd, 0)
	var gti guiThreadInfo
	gti.CbSize = uint32(unsafe.Sizeof(gti))
	if r, _, callErr := procGetGUIThreadInfo.Call(uintptr(tid), uintptr(unsafe.Pointer(&gti))); r == 0 {
		return fmt.Sprintf("GetGUIThreadInfo: %v", callErr)
	}
	caret := "none"
	if gti.HwndCaret != 0 {
		caret = fmt.Sprintf("%#x rc=(%d,%d)-(%d,%d)", gti.HwndCaret,
			gti.RcCaret.Left, gti.RcCaret.Top, gti.RcCaret.Right, gti.RcCaret.Bottom)
	}
	return fmt.Sprintf("thread %d: caret %s flags=%#x focus=%#x", tid, caret, gti.Flags, gti.HwndFocus)
}

const title = "caret probe"

var win *mygo.Window

func main() {
	var text string
	info := "starting"
	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:  title,
			Width:  720,
			Height: 420,
			Content: ui.View(func(c *ui.Context) {
				info = caretInfo(title)
				c.AnimationFrame() // the caret moves as the text does
				ui.Column(c).Padding(24).Gap(12).Children(func() {
					ui.Text(c, "屏幕键盘的 caret 探针").FontSize(16).TextColor(ui.RGBA(255, 255, 255, 1))
					ui.TextInput(c, &text).Width(320).Focus()
					ui.Text(c, info).FontSize(11).TextColor(ui.RGBA(180, 200, 255, 1))
				})
			}),
		})
	})
	go func() {
		for range time.Tick(2 * time.Second) {
			if win != nil {
				log.Printf("caretprobe: %s", caretInfo(title))
			}
		}
	}()
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
