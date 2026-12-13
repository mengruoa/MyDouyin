//go:build windows && (amd64 || arm64)

package main

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The window's messages, and the API that tells where input came from.
var (
	user32 = windows.NewLazySystemDLL("user32.dll")

	procSetWindowLongPtrW       = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW         = user32.NewProc("CallWindowProcW")
	procGetMessageExtraInfo     = user32.NewProc("GetMessageExtraInfo")
	procGetPointerType          = user32.NewProc("GetPointerType")
	procGetPointerInfo          = user32.NewProc("GetPointerInfo")
	procRegisterRawInputDevices = user32.NewProc("RegisterRawInputDevices")
	procGetRawInputData         = user32.NewProc("GetRawInputData")
	procGetRawInputDeviceList   = user32.NewProc("GetRawInputDeviceList")
	procGetRawInputDeviceInfoW  = user32.NewProc("GetRawInputDeviceInfoW")
	procEnumChildWindows        = user32.NewProc("EnumChildWindows")
)

const (
	wmInput                 = 0x00FF
	wmGesture               = 0x0119
	wmMouseMove             = 0x0200
	wmLButtonDown           = 0x0201
	wmLButtonUp             = 0x0202
	wmRButtonDown           = 0x0204
	wmRButtonUp             = 0x0205
	wmMouseWheel            = 0x020A
	wmMouseHWheel           = 0x020E
	wmTouch                 = 0x0240
	wmPointerUpdate         = 0x0245
	wmPointerDown           = 0x0246
	wmPointerUp             = 0x0247
	wmPointerEnter          = 0x0249
	wmPointerLeave          = 0x024A
	wmPointerCaptureChanged = 0x024C

	gwlWndProc = ^uintptr(3) // GWLP_WNDPROC, -4

	ridiDeviceName = 0x20000007 // RIDI_DEVICENAME
	ridiDeviceInfo = 0x2000000B // RIDI_DEVICEINFO
	ridInput       = 0x10000003 // RID_INPUT
	ridInputSink   = 0x00000100 // RIDEV_INPUTSINK

	rimTypeMouse    = 0
	rimTypeKeyboard = 1
	rimTypeHID      = 2
)

type point struct{ X, Y int32 }

// rawInputHeader is RAWINPUTHEADER.
type rawInputHeader struct {
	Type, Size uint32
	Device     uintptr
	WParam     uintptr
}

// rawMouse is RAWMOUSE.
type rawMouse struct {
	Flags      uint16
	_          uint16
	Buttons    uint32
	RawButtons uint32
	LastX      int32
	LastY      int32
	Extra      uint32
}

// rawKeyboard is RAWKEYBOARD.
type rawKeyboard struct {
	MakeCode, Flags, _ uint16
	VKey, Message      uint16
	Extra              uint32
}

// rawInputDevice is RAWINPUTDEVICE.
type rawInputDevice struct {
	UsagePage uint16
	Usage     uint16
	Flags     uint32
	Target    uintptr
}

// rawInputDeviceList is RAWINPUTDEVICELIST.
type rawInputDeviceList struct {
	Device uintptr
	Type   uint32
	_      uint32
}

// ridDeviceInfo is RID_DEVICE_INFO, whose union is read as bytes.
type ridDeviceInfo struct {
	Size, Type uint32
	Data       [24]byte
}

// pointerInfo is POINTER_INFO.
type pointerInfo struct {
	Type, ID, FrameID, Flags uint32
	SourceDevice, Target     uintptr
	Pixel, Himetric          point
	PixelRaw, HimetricRaw    point
	Time, HistoryCount       uint32
	InputData                int32
	KeyStates                uint32
	PerformanceCount         uint64
	ButtonChangeType         uint32
}

// probeWin is the Windows side of the probe: the window proc it wraps, and
// the devices it has told apart.
type probeWin struct {
	// olds maps a wrapped window to the procedure it had, and windows
	// names what each one is: the content of a native UI is a child
	// window of its own, which takes the pointer's messages the outer
	// window does not.
	olds    map[uintptr]uintptr
	windows map[uintptr]string
	log     func(string)
	detail  func() bool
	// stat counts an event toward the probe's summary.
	stat  func(func(*stats))
	last  map[uint32]time.Time
	names map[uintptr]string
	// lastRaw is the device of the last raw input seen, and when: a wheel
	// comes from the device that reported just before it.
	lastRaw   string
	lastRawAt time.Time
}

// pw is the probe the window proc reports to, set before the proc is
// installed.
var pw *probeWin

// installInput wraps the window's proc, and registers for raw input: the
// messages then tell the devices apart where the events MyGo makes of them
// do not.
func (p *probe) installInput() {
	for i := 0; i < 300 && p.win.NativeHandle() == 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	hwnd := p.win.NativeHandle()
	if hwnd == 0 {
		p.note("ERR 拿不到窗口句柄，只记录 MyGo 的事件")
		return
	}
	p.win.Update(func() {
		w := &probeWin{
			log:     p.note,
			detail:  func() bool { return p.detail },
			stat:    p.st.add,
			olds:    map[uintptr]uintptr{},
			windows: map[uintptr]string{},
			last:    map[uint32]time.Time{},
			names:   map[uintptr]string{},
		}
		w.log(fmt.Sprintf("DEV 窗口句柄 %#x，开始记录窗口消息", hwnd))
		w.listDevices()
		w.wrap(hwnd, "窗口")
		// The content of a native UI is a child window of its own, which
		// takes the pointer's messages: wrap it too.
		w.wrapChildren(hwnd)
		pw = w
		w.registerRaw(hwnd)
	})
	// The content's window may come after the outer one, as a window shown
	// late does: look again for a moment.
	for _, delay := range []time.Duration{time.Second, 3 * time.Second, 6 * time.Second} {
		time.AfterFunc(delay, func() {
			p.win.Update(func() {
				if pw != nil {
					pw.wrapChildren(hwnd)
				}
			})
		})
	}
}

func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	w := pw
	if w == nil {
		return 0
	}
	old, ok := w.olds[hwnd]
	if !ok {
		return 0
	}
	if line := w.describe(hwnd, msg, wp, lp); line != "" {
		w.log(line)
	}
	r, _, _ := procCallWindowProcW.Call(old, hwnd, msg, wp, lp)
	return r
}

// wrap has the probe's procedure take the window's messages, and reports
// whether it did.
func (w *probeWin) wrap(hwnd uintptr, name string) bool {
	if _, ok := w.olds[hwnd]; ok {
		return true
	}
	proc := syscall.NewCallback(wndProc)
	old, _, err := procSetWindowLongPtrW.Call(hwnd, gwlWndProc, proc)
	if old == 0 {
		w.log(fmt.Sprintf("ERR 换不了%s %#x 的窗口过程：%v", name, hwnd, err))
		return false
	}
	w.olds[hwnd] = old
	w.windows[hwnd] = name
	w.log(fmt.Sprintf("DEV 记录%s %#x 的消息", name, hwnd))
	return true
}

// wrapChildren wraps the windows inside hwnd, which is where the surface of
// a native UI is.
func (w *probeWin) wrapChildren(hwnd uintptr) {
	var children []uintptr
	enum := syscall.NewCallback(func(child, _ uintptr) uintptr {
		children = append(children, child)
		return 1
	})
	procEnumChildWindows.Call(hwnd, enum, 0)
	for _, child := range children {
		w.wrap(child, "内容")
		w.wrapChildren(child)
	}
}

// describe returns a line for a message worth logging, and "" for the rest.
func (w *probeWin) describe(hwnd, msg, wp, lp uintptr) string {
	line := w.describeMessage(msg, wp, lp)
	if line == "" {
		return ""
	}
	// The window a message came to matters: MyGo's content is a child
	// window, and a message posted to the outer one never reaches it.
	return strings.Replace(line, "WIN ", fmt.Sprintf("WIN[%s] ", w.windows[hwnd]), 1)
}

func (w *probeWin) describeMessage(msg, wp, lp uintptr) string {
	switch msg {
	case wmInput:
		return w.describeRaw(lp)
	case wmMouseWheel, wmMouseHWheel:
		extra := extraInfo()
		delta := int32(int16(hiword(wp)))
		name := "滚轮"
		if msg == wmMouseHWheel {
			name = "横滚"
		}
		if extra&0xFFFFFF00 == 0xFF515700 {
			if extra&0x80 != 0 {
				w.stat(func(s *stats) { s.wheelTouch++ })
			}
		} else {
			w.stat(func(s *stats) { s.wheelPlain++ })
		}
		return fmt.Sprintf("WIN %s delta=%d %s%s", name, delta, describeExtra(extra), w.recentRaw())
	case wmMouseMove:
		if !w.detail() || !w.rate(msg, 60*time.Millisecond) {
			return ""
		}
		return fmt.Sprintf("WIN mousemove %s", describeExtra(extraInfo()))
	case wmLButtonDown, wmLButtonUp, wmRButtonDown, wmRButtonUp:
		name := map[uintptr]string{wmLButtonDown: "左键按下", wmLButtonUp: "左键抬起", wmRButtonDown: "右键按下", wmRButtonUp: "右键抬起"}[msg]
		return fmt.Sprintf("WIN %s %s", name, describeExtra(extraInfo()))
	case wmPointerDown, wmPointerUp, wmPointerUpdate, wmPointerEnter, wmPointerLeave, wmPointerCaptureChanged:
		if msg == wmPointerUpdate && (!w.detail() || !w.rate(msg, 60*time.Millisecond)) {
			return ""
		}
		return w.describePointer(msg, wp)
	case wmTouch:
		return fmt.Sprintf("WIN WM_TOUCH 触点数=%d", loword(wp))
	case wmGesture:
		return fmt.Sprintf("WIN WM_GESTURE id=%d", loword(wp))
	}
	return ""
}

// describePointer describes a WM_POINTER message: its pointer's kind, which
// tells a finger from a pen and, on Windows 10 1809 and later, a touchpad
// from a mouse.
func (w *probeWin) describePointer(msg, wp uintptr) string {
	id := uint32(loword(wp))
	flags := uint32(hiword(wp))
	var kind uint32
	r, _, _ := procGetPointerType.Call(uintptr(id), uintptr(unsafe.Pointer(&kind)))
	if r == 0 {
		return fmt.Sprintf("WIN %s id=%d flags=%#x（GetPointerType 失败）", pointerMsgName(msg), id, flags)
	}
	var info pointerInfo
	procGetPointerInfo.Call(uintptr(id), uintptr(unsafe.Pointer(&info)))
	src := ""
	if info.SourceDevice != 0 {
		src = " 设备=" + w.deviceLabel(info.SourceDevice)
	}
	w.countPointer(kind)
	return fmt.Sprintf("WIN %s 类型=%s id=%d flags=%#x at=(%d,%d)%s",
		pointerMsgName(msg), pointerTypeName(kind), id, flags, info.Pixel.X, info.Pixel.Y, src)
}

func (w *probeWin) countPointer(kind uint32) {
	switch kind {
	case 2:
		w.stat(func(s *stats) { s.pointerTouch++ })
	case 3:
		w.stat(func(s *stats) { s.pointerPen++ })
	case 4:
		w.stat(func(s *stats) { s.pointerMouse++ })
	case 5:
		w.stat(func(s *stats) { s.pointerTouchpad++ })
	}
}

// describeRaw describes a WM_INPUT's raw input: the device it came from,
// which is what tells a touchpad's scrolling from a mouse's.
func (w *probeWin) describeRaw(lp uintptr) string {
	var size uint32
	head := uint32(unsafe.Sizeof(rawInputHeader{}))
	r, _, _ := procGetRawInputData.Call(lp, ridInput, 0, uintptr(unsafe.Pointer(&size)), uintptr(head))
	if int32(r) < 0 || size == 0 {
		return ""
	}
	buf := make([]byte, size)
	r, _, _ = procGetRawInputData.Call(lp, ridInput, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), uintptr(head))
	if int32(r) < 0 || len(buf) < int(head) {
		return ""
	}
	hdr := (*rawInputHeader)(unsafe.Pointer(&buf[0]))
	dev := w.deviceLabel(hdr.Device)
	w.lastRaw, w.lastRawAt = dev, time.Now()
	switch hdr.Type {
	case rimTypeMouse:
		if len(buf) < int(head)+int(unsafe.Sizeof(rawMouse{})) {
			return ""
		}
		m := (*rawMouse)(unsafe.Pointer(&buf[head]))
		if !w.detail() && (m.LastX != 0 || m.LastY != 0) {
			return "" // a mouse's or a touchpad's moves come by the hundred
		}
		move := "相对"
		if m.Flags&1 != 0 {
			move = "绝对"
		}
		return fmt.Sprintf("RAW 鼠标 设备=%s 坐标=%s %s 位移=(%d,%d) extra=%#x",
			dev, move, mouseButtons(m.Buttons), m.LastX, m.LastY, m.Extra)
	case rimTypeHID:
		// A digitizer reports at the display's rate whether a finger is on
		// it or not: one line a second tells the device apart, no more.
		if !w.rate(wmInput+1, 700*time.Millisecond) {
			return ""
		}
		base := int(head)
		if len(buf) < base+8 {
			return ""
		}
		sizeHid := *(*uint32)(unsafe.Pointer(&buf[base]))
		count := *(*uint32)(unsafe.Pointer(&buf[base+4]))
		n := int(sizeHid) * int(count)
		if n <= 0 || base+8+n > len(buf) {
			n = len(buf) - base - 8
		}
		if n < 0 {
			n = 0
		}
		data := buf[base+8 : base+8+n]
		show := data
		if len(show) > 8 {
			show = show[:8]
		}
		return fmt.Sprintf("RAW HID 设备=%s 报告=%d字节×%d % X", dev, sizeHid, count, show)
	}
	return ""
}

// registerRaw registers for the input of the devices that matter, each on
// its own so that one the system refuses leaves the others.
func (w *probeWin) registerRaw(hwnd uintptr) {
	devices := []struct {
		name        string
		page, usage uint16
	}{
		{"鼠标", 0x01, 0x02},
		{"触屏", 0x0D, 0x04},
		{"触摸板", 0x0D, 0x05},
		{"数位板", 0x0D, 0x02},
	}
	for _, d := range devices {
		dev := rawInputDevice{UsagePage: d.page, Usage: d.usage, Flags: ridInputSink, Target: hwnd}
		r, _, err := procRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&dev)), 1, unsafe.Sizeof(dev))
		if r == 0 {
			w.log(fmt.Sprintf("DEV 原始输入 %s（%02X/%02X）：注册失败 %v", d.name, d.page, d.usage, err))
			continue
		}
		w.log(fmt.Sprintf("DEV 原始输入 %s（%02X/%02X）：已注册", d.name, d.page, d.usage))
	}
}

// listDevices logs the raw input devices the system has, which tells what
// the machine has: a mouse, a touchpad, a touchscreen.
func (w *probeWin) listDevices() {
	var n uint32
	size := unsafe.Sizeof(rawInputDeviceList{})
	if r, _, _ := procGetRawInputDeviceList.Call(0, uintptr(unsafe.Pointer(&n)), size); int32(r) < 0 || n == 0 {
		w.log("DEV 没有读到原始输入设备")
		return
	}
	list := make([]rawInputDeviceList, n)
	if r, _, _ := procGetRawInputDeviceList.Call(uintptr(unsafe.Pointer(&list[0])), uintptr(unsafe.Pointer(&n)), size); int32(r) < 0 {
		w.log("DEV 没有读到原始输入设备")
		return
	}
	w.log(fmt.Sprintf("DEV 原始输入设备 %d 个", n))
	for _, d := range list[:n] {
		w.log(fmt.Sprintf("DEV %s", w.deviceLabel(d.Device)))
	}
}

// recentRaw tells the device that reported just before a wheel message, which
// is the device the wheel came from where the message names none.
func (w *probeWin) recentRaw() string {
	if w.lastRaw == "" || time.Since(w.lastRawAt) > 400*time.Millisecond {
		return ""
	}
	return " 刚上报的原始设备=" + w.lastRaw
}

// deviceLabel names a raw input device, once: its kind, its usage, and its
// name, shortened.
func (w *probeWin) deviceLabel(dev uintptr) string {
	if dev == 0 {
		return "（无设备）"
	}
	if s, ok := w.names[dev]; ok {
		return s
	}
	kind := ""
	var info ridDeviceInfo
	info.Size = uint32(unsafe.Sizeof(info))
	isize := uint32(unsafe.Sizeof(info))
	if r, _, _ := procGetRawInputDeviceInfoW.Call(dev, ridiDeviceInfo, uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&isize))); int32(r) > 0 {
		switch info.Type {
		case rimTypeMouse:
			kind = "鼠标"
		case rimTypeKeyboard:
			kind = "键盘"
		case rimTypeHID:
			page := *(*uint16)(unsafe.Pointer(&info.Data[12]))
			usage := *(*uint16)(unsafe.Pointer(&info.Data[14]))
			kind = hidKind(page, usage)
		default:
			kind = fmt.Sprintf("类型%d", info.Type)
		}
	}
	name := ""
	var chars uint32
	if r, _, _ := procGetRawInputDeviceInfoW.Call(dev, ridiDeviceName, 0, uintptr(unsafe.Pointer(&chars))); int32(r) >= 0 && chars > 1 {
		buf := make([]uint16, chars)
		if r, _, _ := procGetRawInputDeviceInfoW.Call(dev, ridiDeviceName, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&chars))); int32(r) > 0 {
			name = shortName(windows.UTF16ToString(buf))
		}
	}
	s := fmt.Sprintf("%s %s", kind, name)
	w.names[dev] = s
	return s
}

// hidKind names a HID device by the usage the system gives it.
func hidKind(page, usage uint16) string {
	switch {
	case page == 0x0D && usage == 0x04:
		return "触屏"
	case page == 0x0D && usage == 0x05:
		return "触摸板（精确）"
	case page == 0x0D && usage == 0x06:
		return "触摸板"
	case page == 0x0D && usage == 0x02:
		return "数位板/笔"
	case page == 0x01 && usage == 0x02:
		return "鼠标（HID）"
	case page == 0x01 && usage == 0x06:
		return "键盘（HID）"
	case page == 0x0C && usage == 0x01:
		return "消费类设备"
	}
	return fmt.Sprintf("HID %02X/%02X", page, usage)
}

// mouseButtons names the buttons a raw mouse report's button flags tell, and
// the wheel's distance, which comes in the flags' high word.
func mouseButtons(buttons uint32) string {
	flags, data := uint16(buttons), int16(buttons>>16)
	names := []struct {
		bit  uint16
		name string
	}{
		{0x0001, "左键按下"}, {0x0002, "左键抬起"},
		{0x0004, "右键按下"}, {0x0008, "右键抬起"},
		{0x0010, "中键按下"}, {0x0020, "中键抬起"},
		{0x0040, "侧键4按下"}, {0x0080, "侧键4抬起"},
		{0x0100, "侧键5按下"}, {0x0200, "侧键5抬起"},
	}
	var parts []string
	for _, n := range names {
		if flags&n.bit != 0 {
			parts = append(parts, n.name)
		}
	}
	if flags&0x0400 != 0 {
		parts = append(parts, fmt.Sprintf("滚轮%+d", data))
	}
	if flags&0x0800 != 0 {
		parts = append(parts, fmt.Sprintf("横滚%+d", data))
	}
	if len(parts) == 0 {
		return "无按键"
	}
	return strings.Join(parts, "、")
}

// shortName keeps the useful part of a device's path: the vendor and product,
// and the collection, without the interface GUID.
func shortName(path string) string {
	path = strings.TrimPrefix(path, `\\?\`)
	if i := strings.Index(path, "#{"); i > 0 {
		path = path[:i]
	}
	if len(path) > 64 {
		path = path[:61] + "…"
	}
	return path
}

func pointerMsgName(msg uintptr) string {
	switch msg {
	case wmPointerDown:
		return "POINTERDOWN"
	case wmPointerUp:
		return "POINTERUP"
	case wmPointerUpdate:
		return "pointerupdate"
	case wmPointerEnter:
		return "pointerenter"
	case wmPointerLeave:
		return "pointerleave"
	case wmPointerCaptureChanged:
		return "pointercapturechanged"
	}
	return "pointer"
}

func pointerTypeName(kind uint32) string {
	switch kind {
	case 1:
		return "指针"
	case 2:
		return "触屏"
	case 3:
		return "笔"
	case 4:
		return "鼠标"
	case 5:
		return "触摸板"
	}
	return fmt.Sprintf("类型%d", kind)
}

// describeExtra names what GetMessageExtraInfo's value says of a mouse
// message: a pen's or a finger's, which Windows makes of the pointer
// messages, carries MI_WP_SIGNATURE, with 0x80 set for a finger's.
func describeExtra(extra uint32) string {
	switch {
	case extra == 0:
		return "extra=0（物理鼠标，或触摸板）"
	case extra&0xFFFFFF00 == 0xFF515700 && extra&0x80 != 0:
		return fmt.Sprintf("extra=%#x（触屏提升）", extra)
	case extra&0xFFFFFF00 == 0xFF515700:
		return fmt.Sprintf("extra=%#x（笔提升）", extra)
	}
	return fmt.Sprintf("extra=%#x（其他注入）", extra)
}

func extraInfo() uint32 {
	r, _, _ := procGetMessageExtraInfo.Call()
	return uint32(r)
}

// rate reports whether a message of kind msg may be logged now: a stream of
// moves is logged once every gap.
func (w *probeWin) rate(msg uintptr, gap time.Duration) bool {
	now := time.Now()
	if t, ok := w.last[uint32(msg)]; ok && now.Sub(t) < gap {
		return false
	}
	w.last[uint32(msg)] = now
	return true
}

func loword(v uintptr) uint16 { return uint16(v & 0xFFFF) }
func hiword(v uintptr) uint16 { return uint16((v >> 16) & 0xFFFF) }
