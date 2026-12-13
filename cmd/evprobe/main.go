// Command evprobe logs the input a window receives, to tell a mouse, a
// touchpad and a touchscreen apart: the messages Windows sends the window
// (WM_POINTER, WM_MOUSEWHEEL, its extra information, raw input devices) and
// the events MyGo makes of them. It writes every line to evprobe.log beside
// the executable, and shows the last ones in its window.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// keep is how many lines the log holds; shown many of them the view draws,
// newest first.
const (
	keep  = 800
	shown = 24
)

// logFile is the probe's log: the last lines, and every line in a file.
type logFile struct {
	mu    sync.Mutex
	lines []string
	f     *os.File
	path  string
	err   string
}

func newLog() *logFile {
	l := &logFile{}
	if exe, err := os.Executable(); err == nil {
		l.path = filepath.Join(filepath.Dir(exe), "evprobe.log")
	} else {
		l.path = filepath.Join(os.TempDir(), "evprobe.log")
	}
	// Append: a second run keeps what the first saw.
	if f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err != nil {
		// An installed copy may not write beside itself: go to the temp dir.
		l.path = filepath.Join(os.TempDir(), "evprobe.log")
		if f, err = os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err != nil {
			l.err = err.Error()
		} else {
			l.f = f
		}
	} else {
		l.f = f
	}
	return l
}

func (l *logFile) add(line string) {
	full := time.Now().Format("15:04:05.000") + " " + line
	l.mu.Lock()
	l.lines = append(l.lines, full)
	if len(l.lines) > keep {
		l.lines = l.lines[len(l.lines)-keep:]
	}
	if l.f != nil {
		fmt.Fprintln(l.f, full)
	}
	l.mu.Unlock()
}

func (l *logFile) clear() {
	l.mu.Lock()
	l.lines = nil
	if l.f != nil {
		fmt.Fprintln(l.f, "---- 清空 ----")
	}
	l.mu.Unlock()
}

func (l *logFile) tail(n int) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.lines) <= n {
		return append([]string(nil), l.lines...)
	}
	return append([]string(nil), l.lines[len(l.lines)-n:]...)
}

// stats counts what came, by where it came from.
type stats struct {
	mu              sync.Mutex
	scrollFingers   int // scrolls that came while a finger was down
	scrollNoFingers int // scrolls with no finger down: a mouse, or a touchpad
	wheelTouch      int // WM_MOUSEWHEEL marked as a finger's
	wheelPlain      int // WM_MOUSEWHEEL of a mouse or a touchpad
	pointerTouch    int
	pointerPen      int
	pointerMouse    int
	pointerTouchpad int
}

func (s *stats) add(f func(*stats)) {
	s.mu.Lock()
	f(s)
	s.mu.Unlock()
}

func (s *stats) summary() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("滚动：有手指 %d / 无手指 %d　·　滚轮：触屏提升 %d / 原始 %d　·　指针：触屏 %d 笔 %d 鼠标 %d 触摸板 %d",
		s.scrollFingers, s.scrollNoFingers, s.wheelTouch, s.wheelPlain,
		s.pointerTouch, s.pointerPen, s.pointerMouse, s.pointerTouchpad)
}

// probe is the program's state.
type probe struct {
	log    *logFile
	detail bool
	st     stats
	win    *mygo.Window
	// fingers are the fingers down on the screen, as the last build saw
	// them: an event comes after a build, and that build's elements are
	// gone by then, so they are copied out here.
	fingers []finger
	// lastInvalidate throttles the redraws a stream of events would ask for.
	lastInvalidate time.Time
}

// finger is where a finger on the screen is, relative to the window.
type finger struct {
	id   uint64
	x, y float32
}

// touch redraws the window, at most every 60ms.
func (p *probe) touch() {
	if p.win == nil || time.Since(p.lastInvalidate) < 60*time.Millisecond {
		return
	}
	p.lastInvalidate = time.Now()
	p.win.Invalidate()
}

// note redraws the window after an event.
func (p *probe) note(line string) {
	p.log.add(line)
	p.touch()
}

func (p *probe) view(c *ui.Context) {
	root := ui.Column(c).Fill().Padding(12).Gap(6).Background(ui.RGBA(18, 19, 23, 1))
	root.HandleInput(func(ev ui.InputEvent) bool {
		p.onInput(ev)
		return false
	})
	p.fingers = p.fingers[:0]
	for _, f := range root.Touches() {
		p.noteFinger(f)
		if f.Phase != ui.TouchEnded && f.Phase != ui.TouchCanceled {
			p.fingers = append(p.fingers, finger{id: f.ID, x: f.X, y: f.Y})
		}
	}
	lines := p.log.tail(shown)
	root.Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Height(24).Children(func() {
			ui.Text(c, "输入事件探针").FontSize(13).Bold().TextColor(ui.RGBA(255, 255, 255, 1)).SingleLine()
			ui.Checkbox(c, &p.detail, "详细").FontSize(11).TextColor(ui.RGBA(210, 214, 222, 1))
			if ui.Button(c, "清空").Height(22).PaddingX(10).FontSize(11).Clicked() {
				p.log.clear()
			}
			ui.Text(c, p.logPath()).FontSize(9.5).TextColor(ui.RGBA(150, 152, 160, 1)).SingleLine()
		})
		ui.Text(c, p.st.summary()).FontSize(9.5).TextColor(ui.RGBA(196, 200, 210, 1)).SingleLine()
		ui.Column(c).Gap(1).Children(func() {
			// Newest first: the lines that fit are the ones just now.
			for i := len(lines) - 1; i >= 0; i-- {
				ui.Text(c, lines[i]).FontSize(9.5).TextColor(lineColor(lines[i])).SingleLine()
			}
		})
	})
}

func (p *probe) logPath() string {
	if p.log.err != "" {
		return "写不了日志：" + p.log.err
	}
	return "日志：" + p.log.path
}

// lineColor colors a line by what it reports, so that the messages of the
// window and the app's events read apart at a glance.
func lineColor(line string) ui.Color {
	switch {
	case strings.Contains(line, " mousemove"), strings.Contains(line, " pointerupdate"):
		return ui.RGBA(120, 126, 140, 1)
	case strings.HasPrefix(line, "APP "), strings.Contains(line, " APP "):
		return ui.RGBA(130, 220, 160, 1)
	case strings.Contains(line, " WIN "):
		return ui.RGBA(240, 190, 120, 1)
	case strings.Contains(line, " RAW "):
		return ui.RGBA(140, 190, 255, 1)
	case strings.Contains(line, " FNG "):
		return ui.RGBA(230, 150, 230, 1)
	}
	return ui.RGBA(200, 204, 212, 1)
}

// onInput logs the event that reached the window, and what else is going on
// at that moment: the fingers down, and where the pointer is.
func (p *probe) onInput(ev ui.InputEvent) {
	defer func() {
		if r := recover(); r != nil {
			p.log.add(fmt.Sprintf("ERR 记录事件时出错：%v", r))
		}
	}()
	var b strings.Builder
	b.WriteString("APP ")
	b.WriteString(kindName(ev.Kind))
	// The fingers go first, with the kinds: a line too long for the window
	// is cut at its end, and these are what the answer is about.
	if n := len(p.fingers); n > 0 {
		fmt.Fprintf(&b, " 手指=%d[", n)
		for i, f := range p.fingers {
			if i > 0 {
				b.WriteString(" ")
			}
			fmt.Fprintf(&b, "%d:(%.0f,%.0f)", f.id, f.x, f.y)
		}
		b.WriteString("]")
	}
	switch ev.Kind {
	case ui.InputScroll:
		fmt.Fprintf(&b, " dx=%+.1f dy=%+.1f precise=%v momentum=%v", ev.DX, ev.DY, ev.Precise, ev.Momentum)
	case ui.InputZoom:
		fmt.Fprintf(&b, " scale=%.3f", ev.Scale)
	case ui.InputPointerDown, ui.InputPointerUp, ui.InputPointerMove:
		if ev.Kind == ui.InputPointerMove {
			fmt.Fprintf(&b, " button=%d pointer=%s", ev.Button, pointerName(ev.Pointer))
		} else {
			fmt.Fprintf(&b, " button=%d clicks=%d pointer=%s pressure=%.2f", ev.Button, ev.Clicks, pointerName(ev.Pointer), ev.Pressure)
		}
	case ui.InputKeyDown, ui.InputKeyUp:
		fmt.Fprintf(&b, " code=%d", ev.Code)
	case ui.InputText:
		fmt.Fprintf(&b, " %q", ev.Text)
	}
	if ev.Mods != 0 {
		fmt.Fprintf(&b, " mods=%d", ev.Mods)
	}
	fmt.Fprintf(&b, " at=(%.0f,%.0f)", ev.X, ev.Y)
	if ev.Kind == ui.InputScroll {
		if len(p.fingers) > 0 {
			p.st.add(func(s *stats) { s.scrollFingers++ })
		} else {
			p.st.add(func(s *stats) { s.scrollNoFingers++ })
		}
	}
	switch ev.Kind {
	case ui.InputPointerDown, ui.InputPointerUp, ui.InputPointerMove:
		p.st.add(func(s *stats) {
			switch ev.Pointer {
			case ui.PointerTouch:
				s.pointerTouch++
			case ui.PointerPen:
				s.pointerPen++
			default:
				s.pointerMouse++
			}
		})
	}
	p.note(b.String())
}

// noteFinger logs a finger that landed, moved or lifted on the screen.
func (p *probe) noteFinger(f ui.Touch) {
	var phase string
	switch f.Phase {
	case ui.TouchBegan:
		phase = "落"
	case ui.TouchMoved:
		if !p.detail {
			return
		}
		phase = "移"
	case ui.TouchEnded:
		phase = "起"
	case ui.TouchCanceled:
		phase = "取消"
	default: // TouchStationary
		return
	}
	p.log.add(fmt.Sprintf("FNG 手指 id=%d %s at=(%.0f,%.0f) 起于=(%.0f,%.0f) 接触=%.1f×%.1f",
		f.ID, phase, f.X, f.Y, f.StartX, f.StartY, f.Width, f.Height))
}

func kindName(k ui.InputKind) string {
	switch k {
	case ui.InputKeyDown:
		return "keydown"
	case ui.InputKeyUp:
		return "keyup"
	case ui.InputText:
		return "text"
	case ui.InputPointerDown:
		return "pointerdown"
	case ui.InputPointerUp:
		return "pointerup"
	case ui.InputPointerMove:
		return "pointermove"
	case ui.InputScroll:
		return "scroll"
	case ui.InputZoom:
		return "zoom"
	}
	return fmt.Sprintf("kind%d", k)
}

func pointerName(p ui.PointerType) string {
	switch p {
	case ui.PointerTouch:
		return "触屏"
	case ui.PointerPen:
		return "笔"
	}
	return "鼠标/触摸板"
}

func main() {
	p := &probe{log: newLog()}
	p.log.add("evprobe 启动：" + runtimeInfo())
	p.log.add("用法：依次用鼠标、触摸板、手指在窗口里拖动、滚动、点按，然后把 evprobe.log 发回。")
	mygo.App.WhenReady(func() {
		p.win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "输入事件探针",
			Width:   1080,
			Height:  720,
			Content: ui.View(p.view),
		})
		go p.installInput()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

func runtimeInfo() string {
	host, _ := os.Hostname()
	return fmt.Sprintf("%s %s · 日志写入 evprobe.log", host, time.Now().Format("2006-01-02 15:04"))
}
