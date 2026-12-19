package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func shellActivityApp(t *testing.T, desc string) (*app, *ui.Tester) {
	t.Helper()
	a, p, tt, _, _ := touchTester(t, 1)
	a.playerShell = true
	p.list[0].v.Duration = time.Minute
	p.list[0].v.Desc = desc
	a.setVolume(0.5, false)
	for range 3 {
		tt.Frame()
	}
	return a, tt
}

// The right rail's white glyphs carry a thin dark edge, so they stay legible
// over a white picture; the shadow is only a hairline, not a dark disc.
func TestRailActionIconHasSubtleEdgeShadowOnWhite(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Center().Background(ui.RGB(255, 255, 255)).Children(func() {
			b := ui.ButtonBase(c.Key("probe")).TextColor(ui.RGB(255, 255, 255))
			b.Children(func() {
				railActionIcon(c, b, iconHeartFill, 34, ui.RGB(255, 255, 255))
			})
		})
	}, 120, 120)
	tt.Frame()
	img := tt.Image()
	dark, minR := 0, 255
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r := int(img.RGBAAt(x, y).R)
			if r < minR {
				minR = r
			}
			if r < 245 {
				dark++
			}
		}
	}
	if dark < 20 {
		t.Fatalf("the white rail icon has no visible edge shadow on white: %d shaded pixels", dark)
	}
	if minR < 140 {
		t.Fatalf("the rail icon's shadow is too heavy: darkest red channel %d, centre %v, dark %d", minR, img.RGBAAt(b.Dx()/2, b.Dy()/2), dark)
	}
	if dark > b.Dx()*b.Dy()/4 {
		t.Fatalf("the rail icon's shadow covers too much of its box: %d of %d pixels", dark, b.Dx()*b.Dy())
	}
}

// Unlocking brings the controls and a truncated caption's 展开 straight
// back, with a full idle countdown before they fade again.
func TestTouchShellUnlockShowsControlsAndKeepsExpand(t *testing.T) {
	desc := "第一行：这段简介在折叠时只显示两行。\n第二行：点开后可以完整看到所有文字。\n第三行：折叠后按钮必须马上回来。"
	a, tt := shellActivityApp(t, desc)
	if !tt.HasText("展开") {
		t.Fatalf("the long caption has no 展开 before locking: %q", tt.Texts())
	}
	if err := tt.Click("锁定播放器"); err != nil {
		t.Fatalf("click 锁定播放器: %v", err)
	}
	tt.Frame()
	if !a.shell.locked || tt.HasText("展开") {
		t.Fatalf("locked: locked=%v texts=%q", a.shell.locked, tt.Texts())
	}
	tt.Advance(controlsHideAfter + time.Second)
	tt.Frame()
	if err := tt.Click("解锁"); err != nil {
		t.Fatalf("click 解锁: %v", err)
	}
	tt.Frame()
	if a.shell.locked {
		t.Fatal("解锁 did not unlock the player")
	}
	if !a.stageHUD.visible {
		t.Fatal("unlocking did not bring the control bar back")
	}
	if !tt.HasText("展开") {
		t.Fatalf("after unlocking, 展开 disappeared until another change: %q", tt.Texts())
	}
	if !tt.HasText("暂停") && !tt.HasText("播放") {
		t.Fatalf("after unlocking, the bar's play control is missing: %q", tt.Texts())
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("after unlocking the controls hid before their new 2.5s countdown")
	}
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if a.stageHUD.visible {
		t.Fatal("after unlocking the controls never resumed auto-hiding")
	}
}

// Working with an unfolded caption keeps restarting the idle countdown;
// collapsing it starts a fresh 2.5 seconds, even as the pointer leaves.
func TestTouchShellCaptionOperationsRestartAutoHide(t *testing.T) {
	desc := "第一行：这段简介在折叠时只显示两行。\n第二行：点开后可以完整看到所有文字。\n第三行：折叠后按钮必须马上回来。"
	a, tt := shellActivityApp(t, desc)
	if err := tt.Click("展开"); err != nil {
		t.Fatalf("click 展开: %v", err)
	}
	tt.Frame()
	if !a.shell.descOpen {
		t.Fatal("展开 did not open the caption")
	}
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("controls hid less than 2.5s after 展开")
	}
	tt.Advance(2 * time.Second) // past the old countdown: the open caption keeps resetting it
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("controls hid while the caption was unfolded")
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatalf("click 收起: %v", err)
	}
	tt.Frame()
	if a.shell.descOpen {
		t.Fatal("收起 did not fold the caption")
	}
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("controls hid immediately after 收起 instead of restarting 2.5s")
	}
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if a.stageHUD.visible {
		t.Fatal("controls did not auto-hide 2.5s after 收起")
	}
}

// A subtitle menu keeps the bar up while it is open; closing it after the
// old countdown has passed gives the bar a fresh 2.5 seconds.
func TestTouchShellSubtitleMenuCloseRestartsAutoHide(t *testing.T) {
	a, tt := shellActivityApp(t, "字幕测试视频")
	if err := tt.Click("字幕"); err != nil {
		t.Fatalf("click 字幕: %v", err)
	}
	tt.Frame()
	if !a.shell.subtitle {
		t.Fatal("the subtitle menu did not open")
	}
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(controlsHideAfter + time.Second)
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("the open subtitle menu did not keep the controls visible")
	}
	if err := tt.Click("字幕"); err != nil {
		t.Fatalf("click 字幕 again: %v", err)
	}
	tt.Frame()
	if a.shell.subtitle {
		t.Fatal("the second click did not close the subtitle menu")
	}
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("closing the subtitle menu hid the controls immediately instead of restarting 2.5s")
	}
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if a.stageHUD.visible {
		t.Fatal("controls did not auto-hide 2.5s after closing the subtitle menu")
	}
}

// The brightness slider stays forced up while its hand holds it, even past
// the old countdown; releasing the hand gives a full 2.5 seconds before the
// bar and the slider go.
func TestTouchShellSideSliderReleaseRestartsAutoHide(t *testing.T) {
	a, tt := shellActivityApp(t, "亮度测试视频")
	if err := tt.Click("亮度"); err != nil {
		t.Fatalf("click 亮度: %v", err)
	}
	tt.Frame()
	if a.shell.slider != shellSliderBrightness {
		t.Fatalf("亮度's slider did not open: %v", a.shell.slider)
	}
	var sl ui.Rect
	for _, in := range tt.AccessAll() {
		if in.Name == tl("上下拖动") && in.Bounds.W > 0 {
			sl = in.Bounds
		}
	}
	if sl.W <= 0 || sl.H <= 0 {
		t.Fatalf("no brightness slider: %q", tt.Texts())
	}
	x, y := sl.X+sl.W/2, sl.Y+12
	tt.Press(x, y)
	tt.Frame()
	tt.Advance(controlsHideAfter + time.Second)
	tt.Frame()
	if !a.stageHUD.visible || a.shell.slider != shellSliderBrightness {
		t.Fatalf("while held, the brightness slider lost the controls: visible=%v slider=%v", a.stageHUD.visible, a.shell.slider)
	}
	tt.Move(x, sl.Y+sl.H-20)
	tt.Frame()
	tt.Release(x, sl.Y+sl.H-20)
	tt.Frame()
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("releasing the brightness slider hid the controls immediately instead of restarting 2.5s")
	}
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if a.stageHUD.visible {
		t.Fatal("controls did not auto-hide 2.5s after releasing the brightness slider")
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.shell.slider != shellSliderNone {
		t.Fatalf("the brightness slider stayed open on the hidden bar: %v", a.shell.slider)
	}
}

// The bottom bar's volume menu and its slider also keep the controls up
// while in use; putting the menu away after the old countdown has passed
// gives the bar a full new 2.5 seconds.
func TestTouchShellVolumeMenuCloseRestartsAutoHide(t *testing.T) {
	a, tt := shellActivityApp(t, "音量测试视频")
	var icon ui.Rect
	for _, in := range tt.AccessAll() {
		if in.Role == ui.RoleButton && in.Name == tl("音量") && in.Bounds.X > icon.X {
			icon = in.Bounds
		}
	}
	if icon.W <= 0 {
		t.Fatalf("no bottom-bar volume button: %+v", tt.AccessAll())
	}
	tt.ClickAt(icon.X+icon.W/2, icon.Y+icon.H/2)
	tt.Frame()
	if !a.shell.volume {
		t.Fatal("the bottom-bar volume button did not open its menu")
	}
	var slider ui.Rect
	for _, in := range tt.AccessAll() {
		if in.Name == tl("音量") && in.Bounds.W >= 130 && in.Bounds.W <= 150 {
			slider = in.Bounds
		}
	}
	if slider.W <= 0 {
		t.Fatalf("the bottom volume slider is missing: %+v", tt.AccessAll())
	}
	track, y := slider.W-12, slider.Y+slider.H/2
	x0, x1 := slider.X+6+track*0.2, slider.X+6+track*0.8
	tt.TouchDown(7, x0, y)
	tt.Frame()
	tt.TouchMove(7, x1, y)
	tt.Frame()
	tt.Advance(controlsHideAfter + time.Second)
	tt.Frame()
	if !a.stageHUD.visible || !a.shell.volume {
		t.Fatalf("while dragging the bottom volume slider: visible=%v menu=%v", a.stageHUD.visible, a.shell.volume)
	}
	if a.volume < 0.78 || a.volume > 0.82 {
		t.Fatalf("dragging the bottom volume slider to 80%% gave %v", a.volume)
	}
	tt.TouchUp(7, x1, y)
	tt.Frame()
	tt.ClickAt(icon.X+icon.W/2, icon.Y+icon.H/2)
	tt.Frame()
	if a.shell.volume {
		t.Fatal("clicking the volume button again did not put its menu away")
	}
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("putting the volume menu away hid the controls immediately instead of restarting 2.5s")
	}
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if a.stageHUD.visible {
		t.Fatal("controls did not auto-hide 2.5s after putting the volume menu away")
	}
}

// B站's own player follows the same rule: a volume menu (with its slider)
// keeps the bar up and restarting its countdown, and putting it away leaves
// a fresh 2.5 seconds before the bar hides.
func TestBiliNativeVolumeMenuCloseRestartsAutoHide(t *testing.T) {
	a, bp, _, tt := biliChapterTestApp(t, nil, 10*time.Second, false)
	if err := tt.Click("音量"); err != nil {
		t.Fatalf("click 音量 in B站's player: %v; %q", err, tt.Texts())
	}
	tt.Frame()
	if !bp.volumeOpen {
		t.Fatal("B站's volume menu did not open")
	}
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(controlsHideAfter + time.Second)
	tt.Frame()
	if !bp.hud.visible {
		t.Fatal("B站's open volume menu did not keep the controls visible")
	}
	if err := tt.Click("音量"); err != nil {
		t.Fatalf("click 音量 again: %v", err)
	}
	tt.Frame()
	if bp.volumeOpen {
		t.Fatal("B站's second click did not put the volume menu away")
	}
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !bp.hud.visible {
		t.Fatal("B站's controls hid immediately after the volume menu closed instead of restarting 2.5s")
	}
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if bp.hud.visible {
		t.Fatalf("B站's controls did not auto-hide 2.5s after the volume menu closed: hud=%+v paused=%v dragging=%v loading=%v err=%q volume=%v audio=%v quality=%v speed=%v dmSet=%v subtitle=%v chapters=%v coin=%v fav=%v sponsor=%v/%v accel=%v shell=%v",
			bp.hud, bp.paused, bp.dragging, bp.loading, bp.errMsg, bp.volumeOpen, bp.audioOpen, bp.qualityOpen, bp.speedOpen, bp.dmSettingsOpen, bp.subtitleOpen, bp.chaptersOpen, bp.coinOpen, bp.favOpen, bp.sponsor.menuOpen, bp.sponsor.hovered, bp.accel.menuOpen, a.shell.anyPanel())
	}
}

// B站's full-description window keeps its player's controls up for as long
// as it shows, and closing it restarts the full 2.5-second countdown.
func TestBiliFullDescriptionKeepsControlsThenRestartsAutoHide(t *testing.T) {
	_, bp, _, tt := biliChapterTestApp(t, nil, 10*time.Second, false)
	desc := "这是一段足够长的B站简介，用来验证打开完整简介窗口时播放器控制栏保持显示，关闭后再重新计时。\n" +
		"第二行说明。\n第三行说明。"
	bp.video.Desc, bp.detail.Desc = desc, desc
	for range 3 {
		tt.Frame()
	}
	bp.descDialogOpen = true
	tt.Frame()
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(controlsHideAfter + time.Second)
	tt.Frame()
	if !bp.hud.visible {
		t.Fatal("B站's controls hid while the full-description window was open")
	}
	if err := tt.Click("关闭完整简介"); err != nil {
		t.Fatalf("click 关闭完整简介: %v; %q", err, tt.Texts())
	}
	tt.Frame()
	if bp.descDialogOpen {
		t.Fatal("B站's full-description window stayed open")
	}
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !bp.hud.visible {
		t.Fatal("B站's controls hid immediately after closing the full description instead of restarting 2.5s")
	}
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if bp.hud.visible {
		t.Fatal("B站's controls did not auto-hide 2.5s after closing the full description")
	}
}

// Douyin图文's full-content window also keeps its touch player's controls
// visible while open; closing it restarts the same 2.5-second countdown.
func TestDouyinFullContentKeepsControlsThenRestartsAutoHide(t *testing.T) {
	desc := strings.Repeat("这是一段抖音图文完整内容里的文字，用来验证全文窗口显示期间播放器控制栏保持显示。\n", 12)
	v := albumVideo("p", 3, "")
	v.Desc = desc
	a, tt, _ := newAlbumApp(t, v)
	a.playerShell = true
	tt.SetSize(1200, 900)
	for range 3 {
		tt.Frame()
	}
	a.albumDescOpen, a.albumDescSlot = true, a.cur().list[0]
	tt.Frame()
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(controlsHideAfter + time.Second)
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("抖音图文's controls hid while the full-content window was open")
	}
	if err := tt.Click("关闭完整内容"); err != nil {
		t.Fatalf("click 关闭完整内容: %v; %q", err, tt.Texts())
	}
	tt.Frame()
	if a.albumDescDialogOpen() {
		t.Fatal("抖音图文's full-content window stayed open")
	}
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !a.stageHUD.visible {
		t.Fatal("抖音图文's controls hid immediately after closing the full content instead of restarting 2.5s")
	}
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if a.stageHUD.visible {
		t.Fatal("抖音图文's controls did not auto-hide 2.5s after closing the full content")
	}
}

// 红果's touch player uses the same countdown: a speed menu keeps its bar
// up and restarting, and closing it leaves a fresh 2.5 seconds.
func TestHGShellSpeedMenuCloseRestartsAutoHide(t *testing.T) {
	a, tt, hp := hgTapTester(t)
	a.playerShell = true
	fingerTap(tt, 610, 350)
	tt.Advance(touchTapWindow + 100*time.Millisecond)
	for range 4 {
		tt.Frame()
	}
	if !hp.hud.visible {
		t.Fatal("红果's shell bar did not show")
	}
	if err := tt.Click("倍速"); err != nil {
		t.Fatalf("click 倍速 in 红果's shell: %v; %q", err, tt.Texts())
	}
	tt.Frame()
	if !a.shell.speed {
		t.Fatal("红果's shell speed menu did not open")
	}
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(controlsHideAfter + time.Second)
	tt.Frame()
	if !hp.hud.visible {
		t.Fatal("红果's open speed menu did not keep the controls visible")
	}
	if err := tt.Click("倍速"); err != nil {
		t.Fatalf("click 倍速 again: %v", err)
	}
	tt.Frame()
	if a.shell.speed {
		t.Fatal("红果's second click did not close the speed menu")
	}
	tt.Move(10, 10)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !hp.hud.visible {
		t.Fatal("红果's controls hid immediately after the speed menu closed instead of restarting 2.5s")
	}
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if hp.hud.visible {
		t.Fatal("红果's controls did not auto-hide 2.5s after the speed menu closed")
	}
}
