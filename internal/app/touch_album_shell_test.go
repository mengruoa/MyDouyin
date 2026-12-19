package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 抖音's 图文 posts use the touch player too: every picture lasts five
// seconds on a playback line, and the bar keeps the play button, time,
// volume and full-screen, without the controls a video has.
func TestTouchShellAlbumFiveSecondPicturesAndMinimalBar(t *testing.T) {
	a, tt, _ := newAlbumApp(t, albumVideo("p", 3, ""))
	a.playerShell = true
	tt.Frame()
	s := a.cur().list[0]
	a.showPhoto(s, 0)
	tt.Frame()

	d := a.douyinShell(a.cur(), s)
	if !d.Album || d.AlbumTotal != 3 || d.AlbumIndex != 0 || d.AlbumProgress == nil || d.HasDanmaku {
		t.Fatalf("图文 shell data: album=%v pictures=%d index=%d progress=%v danmaku=%v", d.Album, d.AlbumTotal, d.AlbumIndex, d.AlbumProgress != nil, d.HasDanmaku)
	}
	if len(d.Qualities) != 0 || len(d.Subtitles) != 0 || len(d.Chapters) != 0 || d.OnLater != nil || d.OnSpeed != nil {
		t.Fatalf("a video's controls leaked into the 图文 bar: %+v", d)
	}
	for _, gone := range []string{"弹幕", "清晰度", "字幕", "倍速", "稍后再看", "连播", "查看原图", "小窗", "网页全屏", "下一张"} {
		if tt.HasText(gone) {
			t.Errorf("the 图文 touch bar still shows %q: %q", gone, tt.Texts())
		}
	}
	if _, ok := tt.Access("图片进度"); !ok {
		t.Fatalf("the 图文 touch bar has no discrete picture progress: %q", tt.Texts())
	}
	for _, want := range []string{"音量", "全屏"} {
		if _, ok := tt.Access(want); !ok {
			t.Errorf("the 图文 touch bar lacks %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasText("1 / 3") || tt.HasText("00:00 / 00:15") {
		t.Fatalf("the 图文 progress text is not 1 / 3: %q", tt.Texts())
	}

	run(a, tt, touchAlbumDwell-200*time.Millisecond)
	if s.clock.idx != 0 {
		t.Fatalf("picture changed before five seconds: %d after %v", s.clock.idx, touchAlbumDwell-200*time.Millisecond)
	}
	run(a, tt, 300*time.Millisecond)
	if s.clock.idx != 1 {
		t.Fatalf("the second picture did not come after five seconds: at %d", s.clock.idx)
	}
	d = a.douyinShell(a.cur(), s)
	if d.AlbumIndex != 1 {
		t.Fatalf("the progress data shows picture index %d, want 1", d.AlbumIndex)
	}
	// The bar hides itself while the picture plays; moving the pointer over
	// the stage brings it back with the time it is at.
	b := a.pictureBounds
	tt.Move(b.X+b.W/2, b.Y+b.H/2)
	tt.Frame()
	if !tt.HasText("2 / 3") || tt.HasText("00:05 / 00:15") {
		t.Fatalf("the progress text did not move to 2 / 3 with the second picture: %q", tt.Texts())
	}
	// The old slideshow's dwell is still what the desktop bar uses.
	a.playerShell = false
	tt.Frame()
	if got := a.albumDwellFor(s, s.v.Album.Photos[0]); got != albumDwell {
		t.Fatalf("with the touch shell off, a picture dwells %v, want %v", got, albumDwell)
	}
}

// A finger swiping left on a 图文 picture brings the next one in, swiping
// right goes back, and each step starts its five seconds anew.
func TestTouchShellAlbumSwipeSwitchesPictures(t *testing.T) {
	a, tt, _ := newAlbumApp(t, albumVideo("p", 4, ""))
	a.playerShell = true
	tt.Frame()
	s := a.cur().list[0]
	a.showPhoto(s, 0)
	tt.Frame()
	b := a.pictureBounds
	if b.W <= 0 || b.H <= 0 {
		t.Fatalf("no stage bounds: %+v", b)
	}
	x, y := b.X+b.W*0.55, b.Y+b.H*0.42
	swipe := func(dx float32) {
		tt.TouchDown(1, x, y)
		tt.Frame()
		tt.TouchMove(1, x+dx, y)
		tt.Frame()
		tt.TouchUp(1, x+dx, y)
		tt.Frame()
	}
	swipe(-140)
	if s.clock.idx != 1 {
		t.Fatalf("a finger left on the picture shows %d, want the next (1)", s.clock.idx)
	}
	if got := s.clock.elapsed(tt.Now()); got > 200*time.Millisecond {
		t.Fatalf("switching pictures did not restart their five seconds: %v", got)
	}
	swipe(140)
	if s.clock.idx != 0 {
		t.Fatalf("a finger right on the picture shows %d, want the one before (0)", s.clock.idx)
	}
	swipe(-20)
	if s.clock.idx != 0 {
		t.Fatalf("a short sideways movement switched to picture %d", s.clock.idx)
	}
}

// The 图文 progress is the slideshow's discrete bars, one for each picture,
// and pressing a bar shows that picture and updates the number beside them.
func TestTouchShellAlbumDiscreteProgressSelectsPicture(t *testing.T) {
	a, tt, _ := newAlbumApp(t, albumVideo("p", 4, ""))
	a.playerShell = true
	tt.Frame()
	s := a.cur().list[0]
	a.showPhoto(s, 0)
	tt.Frame()
	var bar ui.Rect
	for _, in := range tt.AccessAll() {
		if in.Name == "图片进度" {
			bar = in.Bounds
		}
	}
	if bar.W <= 0 {
		t.Fatalf("no discrete 图文 progress bars: %q", tt.Texts())
	}
	tt.Press(bar.X+bar.W*0.55, bar.Y+bar.H/2)
	tt.Frame()
	tt.Release(bar.X+bar.W*0.55, bar.Y+bar.H/2)
	tt.Frame()
	if s.clock.idx != 2 {
		t.Fatalf("pressing 55%% of four bars shows picture %d, want 2", s.clock.idx)
	}
	if !tt.HasText("3 / 4") {
		t.Fatalf("selecting the third picture did not write 3 / 4: %q", tt.Texts())
	}
}

// After 连播 has taken a 图文 post to the next item, coming back to it starts
// its first picture's full five seconds again rather than advancing at once.
func TestTouchShellAlbumAutoNextReturnRestartsFirstPicture(t *testing.T) {
	for _, shell := range []bool{true, false} {
		name := "touch shell"
		dwell := touchAlbumDwell
		if !shell {
			name, dwell = "desktop bar", albumDwell
		}
		t.Run(name, func(t *testing.T) {
			a, tt, _ := newAlbumApp(t, albumVideo("p", 2, ""), albumVideo("q", 2, ""))
			a.playerShell, a.autoNext = shell, true
			tt.Frame()
			p := a.cur()
			s := p.list[0]
			a.showPhoto(s, 0)
			tt.Frame()
			run(a, tt, 2*dwell+400*time.Millisecond)
			if p.idx != 1 {
				t.Fatalf("连播 did not reach the next item: list at %d", p.idx)
			}
			a.lastNav = time.Time{}
			a.stepVideo(p, -1, a.clockNow())
			tt.Frame()
			if p.idx != 0 {
				t.Fatalf("swiping back landed on %d, want the 图文 post 0", p.idx)
			}
			if s.clock.idx != 0 {
				t.Fatalf("returning to the 图文 post kept finished picture %d, want its first", s.clock.idx)
			}
			if got := s.clock.elapsed(tt.Now()); got >= dwell {
				t.Fatalf("returning to the 图文 post kept a finished dwell of %v", got)
			}
			run(a, tt, 300*time.Millisecond)
			if p.idx != 0 {
				t.Fatalf("the returned 图文 post advanced immediately to %d", p.idx)
			}
			run(a, tt, dwell-500*time.Millisecond)
			if p.idx != 0 {
				t.Fatalf("the returned 图文 post advanced before its five seconds were up: list at %d", p.idx)
			}
			run(a, tt, 900*time.Millisecond)
			if p.idx != 0 || s.clock.idx != 1 {
				t.Fatalf("the restarted 图文 post did not play on to its second picture: list=%d picture=%d", p.idx, s.clock.idx)
			}
			run(a, tt, dwell+900*time.Millisecond)
			if p.idx != 1 {
				t.Fatalf("连播 did not advance again once the restarted 图文 post finished: list at %d", p.idx)
			}
		})
	}
}

// A 图文 post whose long caption still does not fit in eight unfolded lines
// has B站's circled ellipsis beside 展开/收起. It opens the whole caption,
// every last character of it, in a window centred over the player.
func TestTouchShellAlbumLongCaptionOpensCentredFullWindow(t *testing.T) {
	longDesc := strings.Repeat("这是一段很长的图文正文，用来验证展开八行之后仍然显示不全时，可以在中间的窗口里阅读完整内容。\n", 20) +
		"全文结尾标记 #长文测试 @尾部作者"
	v := albumVideo("p", 3, "")
	v.Desc = longDesc
	a, tt, _ := newAlbumApp(t, v)
	a.playerShell = true
	tt.SetSize(1200, 900)
	for range 3 {
		tt.Frame()
	}
	if !tt.HasText("展开") {
		t.Fatalf("a long 图文 caption did not offer 展开: %q", tt.Texts())
	}
	if err := tt.Click("展开"); err != nil {
		t.Fatalf("click 展开: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !a.shell.descOpen {
		t.Fatal("the 图文 caption did not unfold")
	}
	more, ok := tt.Access("完整内容")
	if !ok || more.Bounds.W <= 0 {
		t.Fatalf("the circled 完整内容 ellipsis is missing beside the unfolded caption: %q", tt.Texts())
	}
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "全文结尾标记"); n != 1 {
		t.Fatalf("before opening the window the tail is drawn %d times, want once: %q", n, tt.Texts())
	}
	if err := tt.Click("完整内容"); err != nil {
		t.Fatalf("click 完整内容: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !a.albumDescDialogOpen() {
		t.Fatal("clicking the ellipsis did not open the full caption window")
	}
	var dlg ui.Rect
	for _, in := range tt.AccessAll() {
		if in.Role == ui.RoleDialog && in.Name == tl("完整内容") {
			dlg = in.Bounds
		}
	}
	if dlg.W <= 0 || dlg.H <= 0 {
		t.Fatalf("no centred full-caption dialog: %+v, %q", dlg, tt.Texts())
	}
	if cx, cy := dlg.X+dlg.W/2, dlg.Y+dlg.H/2; cx < 598 || cx > 602 || cy < 448 || cy > 452 {
		t.Fatalf("the full-caption window is not centred in 1200×900: %+v (centre %.1f,%.1f)", dlg, cx, cy)
	}
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "全文结尾标记"); n < 2 {
		t.Fatalf("the full-caption window does not hold the whole text (tail drawn %d times): %q", n, tt.Texts())
	}
	if err := tt.Click("关闭完整内容"); err != nil {
		t.Fatalf("click 关闭完整内容: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.albumDescDialogOpen() {
		t.Fatal("closing the full-caption window left it open")
	}
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "全文结尾标记"); n != 1 {
		t.Fatalf("after closing the window the tail is drawn %d times, want once", n)
	}
}

// Ordinary videos do not get the 图文 caption's ellipsis or full window:
// they keep their own caption exactly as before.
func TestTouchShellOrdinaryVideoHasNoFullDescriptionEllipsis(t *testing.T) {
	a, p, tt, _, _ := touchTester(t, 1)
	p.list[0].v.Desc = strings.Repeat("这是一段很长的普通视频简介，即使展开八行也未必显示得下所有文字。\n", 20) + "普通视频结尾"
	a.playerShell = true
	for range 3 {
		tt.Frame()
	}
	if !tt.HasText("展开") {
		t.Fatalf("the ordinary video's long caption did not offer 展开: %q", tt.Texts())
	}
	if err := tt.Click("展开"); err != nil {
		t.Fatalf("click 展开: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !a.shell.descOpen {
		t.Fatal("the ordinary video's caption did not unfold")
	}
	if _, ok := tt.Access("完整内容"); ok || tt.HasText("完整内容") || tt.HasText("完整简介") {
		t.Fatalf("an ordinary video got the 图文 full-description ellipsis: %q", tt.Texts())
	}
	if a.albumDescDialogOpen() {
		t.Fatal("an ordinary video opened the 图文 full-description window")
	}
}

// A description that fits once unfolded but not in two lines keeps its 展开
// button the moment 收起 puts it back, not only after the next pointer move.
func TestTouchShellAlbumCollapseKeepsExpandImmediately(t *testing.T) {
	v := albumVideo("p", 3, "")
	v.Desc = "第一行：这段简介在折叠时只显示两行。\n第二行：点开后可以完整看到所有文字。\n第三行：折叠后按钮必须马上回来。"
	a, tt, _ := newAlbumApp(t, v)
	a.playerShell = true
	for range 3 {
		tt.Frame()
	}
	if !tt.HasText("展开") || tt.HasText("收起") {
		t.Fatalf("the collapsed three-line caption should offer only 展开: %q", tt.Texts())
	}
	if err := tt.Click("展开"); err != nil {
		t.Fatalf("click 展开: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !a.shell.descOpen || !tt.HasText("收起") || tt.HasText("展开") {
		t.Fatalf("the caption did not unfold: open=%v texts=%q", a.shell.descOpen, tt.Texts())
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatalf("click 收起: %v", err)
	}
	tt.Frame()
	if a.shell.descOpen {
		t.Fatal("收起 did not collapse the caption")
	}
	if !tt.HasText("展开") || tt.HasText("收起") {
		t.Fatalf("after 收起 the 展开 button disappeared instead of coming straight back: %q", tt.Texts())
	}
	if _, ok := tt.Access("完整内容"); !ok {
		t.Fatalf("after 收起 the circled 完整内容 button disappeared too: %q", tt.Texts())
	}
	// It stays there on later frames and pointer movement.
	tt.Move(40, 40)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("展开") || tt.HasText("收起") {
		t.Fatalf("the restored 展开 button did not stay: %q", tt.Texts())
	}
}
