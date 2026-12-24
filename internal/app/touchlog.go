package app

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
)

// touchLog records what the touch player shell does with the input it gets,
// for a report that says an up-swipe turned the sound down: which control
// moved, by which finger, and where that finger landed. It is off unless
// asked for: MYDOUYIN_TOUCH_LOG names the file, or a file named
// touch-log.on beside the executable asks for touch.log there, which a
// tablet, with no console to set a variable in, can add and delete.
//
// Every line carries the finger's landing point in the control's own
// coordinates (落点), which tells a finger that landed on the control from
// one that only passed over it: a finger that began elsewhere reports a
// point outside the box.
var touchLog struct {
	mu   sync.Mutex
	f    *os.File
	size int64
}

var touchLogOnFlag atomic.Bool

// touchLogCaller names the function that asked for something, two frames up
// the stack, for the recording.
func touchLogCaller() string {
	if _, file, line, ok := runtime.Caller(2); ok {
		return fmt.Sprintf("%s:%d", filepath.Base(file), line)
	}
	return "?"
}

// shellSliderName names which of the shell's sliders is showing, for the
// recording.
func shellSliderName(s shellSlider) string {
	switch s {
	case shellSliderBrightness:
		return "亮度"
	case shellSliderVolume:
		return "音量"
	}
	return "无"
}

// touchModeName names what the fingers were doing, for the recording: its
// lines are read with the code beside them, so they say it in English.
func touchModeName(m touchMode) string {
	switch m {
	case touchIdle:
		return "idle"
	case touchTap:
		return "tap"
	case touchSeek:
		return "seek"
	case touchStep:
		return "step"
	case touchPinch:
		return "pinch"
	case touchBoost:
		return "boost"
	case touchPhoto:
		return "photo"
	}
	return "?"
}

// touchPhaseName names a finger's phase for the recording.
func touchPhaseName(p ui.TouchPhase) string {
	switch p {
	case ui.TouchBegan:
		return "down"
	case ui.TouchMoved:
		return "move"
	case ui.TouchStationary:
		return "still"
	case ui.TouchEnded:
		return "up"
	case ui.TouchCanceled:
		return "cancel"
	}
	return "?"
}

// touchLogMax is how much one recording takes before it stops: enough for
// hours of gestures, few enough for a tablet's storage.
const touchLogMax = 8 << 20

// touchLogStart opens the recording where it is asked for, and does nothing
// where it is not.
func touchLogStart() {
	path := os.Getenv("MYDOUYIN_TOUCH_LOG")
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		dir := filepath.Dir(exe)
		if _, err := os.Stat(filepath.Join(dir, "touch-log.on")); err != nil {
			return
		}
		path = filepath.Join(dir, "touch.log")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		log.Printf("douyin: touch log: %v", err)
		return
	}
	touchLog.mu.Lock()
	touchLog.f, touchLog.size = f, 0
	touchLog.mu.Unlock()
	touchLogOnFlag.Store(true)
	log.Printf("douyin: touch log: %s", path)
	touchLogf("启动 %s %s", appVersion(), osVersion())
}

// touchLogOn reports whether the recording goes anywhere, for a caller that
// has something to work out before it writes.
func touchLogOn() bool { return touchLogOnFlag.Load() }

// touchLogf writes a line to the recording, where it is on.
func touchLogf(format string, args ...any) {
	if !touchLogOnFlag.Load() {
		return
	}
	line := time.Now().Format("15:04:05.000") + " " + fmt.Sprintf(format, args...) + "\n"
	touchLog.mu.Lock()
	defer touchLog.mu.Unlock()
	if touchLog.f == nil {
		return
	}
	if touchLog.size+int64(len(line)) > touchLogMax {
		touchLog.f.Close()
		touchLog.f = nil
		touchLogOnFlag.Store(false)
		return
	}
	n, _ := touchLog.f.WriteString(line)
	touchLog.size += int64(n)
}
