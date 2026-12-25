package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// The touch player shell (shell.go) is one player drawn over a stage, laid out
// as Douyin's: the caption at the foot left, the rail at the right, and a bar
// of what a finger needs — 弹幕 (a switch, its settings, its field), the
// definition, subtitles, chapters, the speed, 稍后再看, the volume and 全屏.
// A mode fills shellData from its own state (shell_douyin.go, shell_bili.go),
// and the shell knows nothing of the site's types: Settings → 播放 → 触屏播放器
// 外壳 picks it instead of the mode's own player.

// shellState is the shell's own state: which popover shows, whether the
// caption is unfolded, and where a finger dragged the progress to.
type shellState struct {
	quality  bool
	subtitle bool
	chapters bool
	speed    bool
	episodes bool
	more     bool
	audio    bool
	infoOpen bool
	volume   bool
	comments bool
	descOpen bool
	// descKey identifies the caption and stage width last measured, and
	// descCut what its collapsed two-line layout was found to truncate.
	// Truncated() describes the previous layout, so a frame right after
	// 收起, or the first after unlocking or showing the caption again, still
	// says false while the remembered answer is true; descNeedMeasure waits
	// one frame for a new caption or width to be laid out before asking.
	descKey         string
	descCut         bool
	descNeedMeasure bool
	drag            bool
	dragAt          float32
	// slider is which of the sliders at the stage's left shows — the
	// brightness, the sound — and sliderAt where a finger dragged it.
	slider   shellSlider
	sliderAt float32
	// sliderDragging says a finger is on the slider, whose value it holds.
	sliderDragging bool
	// sliderAt0 is when the hand was last on the slider, which lets go of it.
	sliderAt0 time.Time
	// dragAt0 is when the hand was last on the progress line, which seeks where
	// it left it once the hand is away.
	dragAt0 time.Time
	// slideFrom and slideTo are the covers of a video stepped from and to, which
	// slide past each other as Douyin's do (shellStage); slideAt is when.
	slideFrom, slideTo string
	slideAt            time.Time
	slideDir           int
	slideSeq           int // which slide, keying its animation
	// sideH is the stage's height, which the column and its slider sit in.
	sideH float32
	// locked says the player takes no finger but the lock's own.
	locked bool
	// barHidden says a tap put the bar away, even while the video is paused,
	// which otherwise keeps it up; a tap brings it back.
	barHidden bool
	// lastPx, lastPy are where the pointer was the frame before: one that moves
	// brings the bar back, as it did before the tap put it away.
	lastPx, lastPy float32
	// trackW is the progress line's width, as it was last drawn: a finger's
	// x comes from the box's start, and this is where that ends.
	trackW float32
}

// shellSlider is one of the two sliders at the stage's left (shell.go).
type shellSlider uint8

const (
	shellSliderNone shellSlider = iota
	shellSliderBrightness
	shellSliderVolume
)

// closePanels hides every popover of the shell, the sliders beside the column
// with them: a tap away from them puts them all away, as it does a menu.
func (s *shellState) closePanels() {
	s.quality, s.subtitle, s.chapters, s.speed, s.episodes, s.more, s.volume, s.audio =
		false, false, false, false, false, false, false, false
	s.slider = shellSliderNone
}

// shellChapterIcon marks the chapters of a video: the marks Douyin puts on the
// progress bar, as a list.
var shellChapterIcon = strokeIcon(`<path d="M4 6h10"/><path d="M4 12h7"/><path d="M4 18h10"/><path d="m17 9 4 3-4 3z"/>`)

// The stage's left column: the brightness, the sound, and the lock.
var (
	shellSunIcon = strokeIcon(`<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2"/><path d="M12 19.5v2"/>` +
		`<path d="M2.5 12h2"/><path d="M19.5 12h2"/><path d="m5.2 5.2 1.4 1.4"/><path d="m17.4 17.4 1.4 1.4"/>` +
		`<path d="m5.2 18.8 1.4-1.4"/><path d="m17.4 6.6 1.4-1.4"/>`)
	shellLockIcon = strokeIcon(`<rect x="5" y="10.5" width="14" height="10" rx="2.5"/>` +
		`<path d="M8.5 10.5V7a3.5 3.5 0 0 1 7 0v3.5"/>`)
	shellUnlockIcon = strokeIcon(`<rect x="5" y="10.5" width="14" height="10" rx="2.5"/>` +
		`<path d="M8.5 10.5V7a3.5 3.5 0 0 1 6.6-1.6"/>`)
)

// shellSide is the column at the stage's left — the brightness, the sound and
// the lock — and the slider one of the first two opens beside it (shell.go).
// The three slots keep their places whether or not the player is locked, so
// the lock a finger locked with is where the same finger lets it go.
func (a *app) shellSide(c *ui.Context, d shellData, h, alpha float32, active bool) bool {
	if a.shell.locked {
		// The lock is the only way out: keep its button where it was even
		// after the control bar has gone, so one tap can unlock the player.
		alpha, active = max(alpha, 0.72), true
	}
	if alpha <= 0.01 && !active {
		// The bar went on its own, and the slider goes with it: it comes back
		// open otherwise, on a bar a later tap brings back (shell.go).
		a.shell.slider = shellSliderNone
		return false
	}
	a.shell.sideH = h
	slots := shellSideSlots(h)
	col := ui.Column(c.Key("shell-side")).Absolute().Left(shellSideX).Top(slots[0].top).Width(shellSideW).Gap(shellSideGap).AlignItems(ui.Center).
		Opacity(alpha)
	if !active {
		col.PassThrough()
	}
	hovered := false
	col.Children(func() {
		if a.shell.locked {
			ui.Box(c).Size(shellSideIcon+8, shellSideIcon+8)
			ui.Box(c).Size(shellSideIcon+8, shellSideIcon+8)
		} else {
			if b := a.shellSideButton(c, "shell-brightness", shellSunIcon, "亮度", a.shell.slider == shellSliderBrightness); b {
				a.keepStageControls(c.Now())
				a.toggleSlider(shellSliderBrightness, a.brightnessSliderValue())
			}
			if b := a.shellSideButton(c, "shell-volume-side", iconVolume, "音量", a.shell.slider == shellSliderVolume); b {
				a.keepStageControls(c.Now())
				a.toggleSlider(shellSliderVolume, d.Volume)
			}
		}
		icon, label := shellLockIcon, "锁定播放器"
		if a.shell.locked {
			icon, label = shellUnlockIcon, "解锁"
		}
		if a.shellSideButton(c, "shell-lock", icon, label, a.shell.locked) {
			a.shell.locked = !a.shell.locked
			a.shell.slider = shellSliderNone
			if a.shell.locked { // what the fingers were doing is done
				a.setTouchBoost(false)
				a.touch = stageTouch{}
				a.shell.sliderDragging = false
			} else {
				// Unlocking is an interaction with the player: bring the
				// caption, rail and bar straight back for a full countdown.
				a.keepStageControls(c.Now())
			}
		}
	})
	if a.shell.locked { // the lock takes the sliders with the rest
		return hovered
	}
	switch a.shell.slider {
	case shellSliderBrightness:
		a.shellSliderPanel(c, slots[0], "shell-brightness-slider", alpha, a.brightnessSliderValue(), func(v float64) {
			// The foot of the slider is the dimmest picture that can still be
			// seen, not zero: zero means "not set yet" and springs back to 1.
			a.brightness = shellBrightnessLeast + v*(1-shellBrightnessLeast)
		})
	case shellSliderVolume:
		a.shellSliderPanel(c, slots[1], "shell-volume-side-slider", alpha, d.Volume, func(v float64) {
			if d.OnVolume != nil {
				d.OnVolume(v)
			}
		})
	}
	return hovered
}

// shellSide layout: three 36-point buttons, 6 apart, centered down the stage.
const (
	shellSideX     = float32(8)
	shellSideW     = float32(40)
	shellSideIcon  = float32(21)
	shellSideGap   = float32(8)
	shellSideSlotH = float32(38)
)

// shellSideSlot is where one of the column's buttons sits.
type shellSideSlot struct{ x, top, w, h float32 }

// shellSideSlots returns where the column's three buttons sit, in the order
// 亮度, 音量, 锁定, for a stage h high.
func shellSideSlots(h float32) [3]shellSideSlot {
	const n = 3
	total := float32(n)*shellSideSlotH + float32(n-1)*shellSideGap
	top := (h - total) / 2
	var out [3]shellSideSlot
	for i := range out {
		out[i] = shellSideSlot{
			x:   shellSideX,
			top: top + float32(i)*(shellSideSlotH+shellSideGap),
			w:   shellSideW,
			h:   shellSideSlotH,
		}
	}
	return out
}

// shellSideButton draws one of the column's buttons in its circle, as the rail
// draws its own, and reports a tap on it.
func (a *app) shellSideButton(c *ui.Context, key string, icon *ui.SVG, label string, on bool) bool {
	b := ui.ButtonBase(c.Key(key)).Size(shellSideSlotH, shellSideSlotH).Radius(shellSideSlotH / 2).
		Center().FocusRing(false).Label(tl(label))
	bg, ink := ui.RGBA(0, 0, 0, 0.38), white
	switch {
	case on:
		bg, ink = ui.RGBA(255, 255, 255, 0.9), ui.RGB(18, 20, 26)
	case b.Hovered():
		bg = ui.RGBA(255, 255, 255, 0.26)
	}
	b.Background(bg).Children(func() {
		ui.Icon(c, icon).Size(shellSideIcon, shellSideIcon).TextColor(ink)
	})
	return b.Clicked()
}

// toggleSlider shows s at value, or puts the slider away as it is the one
// showing.
func (a *app) toggleSlider(s shellSlider, value float64) {
	touchLogf("滑块开关 %s → %s", shellSliderName(a.shell.slider), shellSliderName(s))
	if a.shell.slider == s {
		a.shell.slider = shellSliderNone
		return
	}
	a.shell.slider, a.shell.sliderAt = s, float32(max(0, min(1, value)))
}

// shellSliderPanel is the vertical slider beside the column, at slot: a finger
// drags it up for more and down for less, as a phone's does (shell.go).
func (a *app) shellSliderPanel(c *ui.Context, slot shellSideSlot, key string, alpha float32, value float64, set func(v float64)) {
	const w, hgt = float32(40), float32(168)
	frac := a.shell.sliderAt
	if !a.shell.sliderDragging {
		frac = float32(max(0, min(1, value)))
	}
	left := slot.x + slot.w + 6
	top := min(max(slot.top+slot.h/2-hgt/2, 8), max(8, a.shell.sideH-hgt-8))
	box := ui.Box(c.Key(key)).Absolute().Left(left).Top(top).Width(w).Height(hgt).
		Radius(w/2).Background(ui.RGBA(0, 0, 0, 0.55)).Border(1, ui.RGBA(255, 255, 255, 0.16)).
		Label(tl("上下拖动")).Cursor(ui.CursorPointer).Opacity(alpha)
	// The fingers that landed on the slider itself, and the mouse while it
	// presses it: a finger that began elsewhere, a swipe across the picture
	// that passes over the slider, is not the slider's (Touches).
	box.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown, ui.InputPointerMove, ui.InputPointerUp:
			return ev.Button == 0
		}
		return false
	})
	sliderAt := func(y float32, from string) {
		v := float64(max(0, min(1, 1-y/hgt)))
		a.shell.sliderAt, a.shell.sliderDragging = float32(v), true
		a.shell.sliderAt0 = c.Now()
		a.keepStageControls(c.Now())
		touchLogf("%s: %s y=%.0f → %.2f", key, from, y, v)
		set(v)
	}
	for _, f := range box.Touches() {
		switch f.Phase {
		case ui.TouchBegan, ui.TouchMoved, ui.TouchStationary:
			touchLogf("%s: 手指 %d %s 落点=(%.0f,%.0f) 现在=(%.0f,%.0f) 框=%.0f×%.0f",
				key, f.ID, touchPhaseName(f.Phase), f.StartX, f.StartY, f.X, f.Y, w, hgt)
			sliderAt(f.Y, fmt.Sprintf("finger %d", f.ID))
		}
	}
	now := c.Now()
	if box.Pressed() {
		_, y, _ := box.PointerPosition()
		touchLogf("%s: 鼠标按着 y=%.0f", key, y)
		sliderAt(y, "mouse")
	} else if a.shell.sliderDragging {
		// The hand is away: keep the bar up through the short settle and
		// then give it a fresh countdown from this moment.
		if left := 160*time.Millisecond - now.Sub(a.shell.sliderAt0); left > 0 {
			c.After(left)
		} else {
			a.shell.sliderDragging = false
			a.keepStageControls(now)
		}
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		track := r.W / 2
		p.Fill(ui.Rect{X: r.X + track - 2, Y: r.Y + 12, W: 4, H: r.H - 24}, ui.RGBA(255, 255, 255, 0.25), 2)
		fh := (r.H - 24) * frac
		p.Fill(ui.Rect{X: r.X + track - 2, Y: r.Y + 12 + (r.H - 24) - fh, W: 4, H: fh}, vid.accent, 2)
		p.Fill(ui.Rect{X: r.X + track - 7, Y: r.Y + 12 + (r.H-24)*(1-frac) - 7, W: 14, H: 14}, white, 7)
	})
}

// shellZoomReset puts the picture back whole after a pinch, at the stage's
// foot, as PiliPlus does (shell.go).
func (a *app) shellZoomReset(c *ui.Context) {
	if !a.hasCustomZoom() {
		return
	}
	ui.Row(c.Key("shell-zoom-row")).Absolute().Left(0).Right(0).Bottom(52).Justify(ui.Center).PassThrough().Children(func() {
		b := ui.ButtonBase(c.Key("shell-zoom-reset")).Height(32).PaddingX(14).Gap(7).Radius(999).
			AlignItems(ui.Center).FocusRing(false).Background(ui.RGBA(0, 0, 0, 0.62)).
			Border(1, ui.RGBA(255, 255, 255, 0.18)).Label(tl("还原屏幕"))
		b.Children(func() {
			ui.Icon(c, iconShrink).Size(15, 15).TextColor(white)
			ui.Text(c, tl("还原屏幕")).FontSize(12.5).FontWeight(600).TextColor(white).SingleLine()
		})
		if b.Clicked() {
			a.resetVideoZoom()
		}
	})
}

// anyPanel tells that one of the shell's popovers is open, which keeps the bar
// up as the mode's own popovers do.
func (s shellState) anyPanel() bool {
	return s.quality || s.subtitle || s.chapters || s.speed || s.episodes || s.more || s.infoOpen || s.volume || s.audio || s.drag
}

// shellFits tells that the shell draws s: a video the shell has the words and
// the buttons for, or 抖音's 图文 post with its own slideshow controls, not a
// local file or the sound alone.
func (a *app) shellFits(s *slot) bool {
	return s != nil
}

// shellChoice is a row of a shell popover: what it is called, and whether it
// is the one in use.
type shellChoice struct {
	Label string
	On    bool
	// VIP marks a quality that asks for Bilibili's 大会员. The picker keeps
	// its badge on the row whether or not the current account has one.
	VIP bool
}

// shellVIPIcon is the little crown beside a membership-only quality.
var shellVIPIcon = fillIcon(`<path d="M3 7.5a1.5 1.5 0 0 1 2.45-1.15L8 8.5l2.9-4.6a1.3 1.3 0 0 1 2.2 0L16 8.5l2.55-2.15A1.5 1.5 0 0 1 21 7.5l-1.6 10.1a1.5 1.5 0 0 1-1.48 1.25H6.08a1.5 1.5 0 0 1-1.48-1.25Z"/>`)

// shellChoiceRow is a menu choice that may carry a trailing badge, as a
// membership-only quality carries its crown.
func shellChoiceRow(c *ui.Context, q shellChoice) ui.Element {
	label := tl(q.Label)
	b := ui.ButtonBase(c.Key(q.Label)).Role(ui.RoleMenuItemRadio).Checked(q.On).Label(label).Height(30).PaddingX(10).Radius(7).
		AlignItems(ui.Center).Justify(ui.Center).FocusRing(false)
	if q.VIP {
		b.Label(label + " · " + tl("大会员"))
	}
	if b.Hovered() || b.FocusVisible() {
		b.Background(vid.press)
	}
	return b.Children(func() {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(13).FontWeight(onOff(q.On, 700, 500)).TextColor(onOff(q.On, vid.accent, vid.text)).
				SingleLine().Shrink(1).MinWidth(0)
			if q.VIP {
				ui.Icon(c, shellVIPIcon).Size(13, 13).TextColor(ui.Hex("#ffb020"))
			}
		})
	})
}

// shellChapter is a chapter the shell lists and jumps to.
type shellChapter struct {
	At    time.Duration
	Title string
}

// shellAction is one entry of the shell's ⋯ menu for a mode's own extra
// operations (download, external player, browser, and so on).
type shellAction struct {
	Label   string
	On      bool
	OnClick func()
}

// shellEpisode is one video of 合集, as the shell lists it.
type shellEpisode struct {
	Title string
	At    time.Duration
} // shellData is everything the shell shows of a video this frame, which each
// mode fills from its own state: its words, its counts, and what its buttons
// do. A field left empty draws nothing: a mode without subtitles passes no
// Subtitles, one without 稍后再看 passes no OnLater.
type shellData struct {
	Author string // 人名, written @人名
	Date   string // when it was posted, as Douyin writes it
	Title  string // B站's title, between @人名 and the caption; "" for Douyin
	Desc   string // the caption, its #话题 in it
	Avatar string // the author's picture
	NoAt   bool   // Author is written as it is, not @Author (红果's drama title)
	// TitleTag is a small card beside the title, as a Bilibili PGC work
	// shows the episode playing. Rating is a score drawn with a star icon
	// above the introduction. HideAvatar drops the rail's author picture
	// for a work without an uploader, as PGC films and series are.
	TitleTag   string
	Rating     string
	HideAvatar bool

	Likes, Comments, Shares, Saves int
	Liked, Saved                   bool

	At, Of     time.Duration
	Live       bool
	Album      bool // 抖音's 图文: pictures of five seconds each, with discrete bars
	AlbumIndex int  // the picture shown, from 0
	AlbumTotal int
	// AlbumProgress draws the 图文 post's discrete bars, one per picture,
	// in place of the video's continuous line.
	AlbumProgress func(c *ui.Context)
	Paused        bool
	DanmakuOn     bool
	HasDanmaku    bool
	Later         bool
	Muted         bool
	Volume        float64
	Speed         float64
	FullScreen    bool
	Coins         int // B站's 投币 count, 0 for a mode without it
	// LiveViewers is the live room's audience line: Douyin's "N 人在看", B站's
	// "看过 N" from watched_show. Empty for a video.
	LiveViewers string
	// LikeReserved keeps the like button's place on a live rail though live
	// likes are not implemented yet.
	LikeReserved bool

	Qualities   []shellChoice
	Subtitles   []shellChoice
	AudioTracks []shellChoice
	Actions     []shellAction
	Chapters    []shellChapter
	Episodes    []shellEpisode
	// EpisodesName is what 合集 is called, as "合集 · 某剧", and Current which
	// of Episodes is playing, -1 for none.
	EpisodesName string
	Current      int
	// BarEpisodes shows 选集 in the bottom bar beside the other controls, for
	// modes (红果) whose episode picker opens from there too.
	BarEpisodes bool

	// DanmakuText and DanmakuBox are the mode's field and its handle, which
	// the touch keyboard follows (softkeyboard.go); DanmakuSettings its
	// popover's switch.
	DanmakuText         *string
	DanmakuBox          *ui.Handle
	DanmakuSettingsOpen *bool
	// DanmakuPick reports the comment a finger paused and where it stands on
	// the stage, for the 复制 button beside it; OnDanmakuDismiss lets it fly
	// on again after copying or tapping away.
	DanmakuPick      func() (dmPicked, bool)
	OnDanmakuDismiss func()
	// Debug returns the mode's own playback diagnostics for 视频信息, shown
	// under the shell's common state rows.
	Debug func() []shellInfoRow

	// DrawAvatar draws the author's picture, from the mode's own image cache:
	// B站's pictures are loaded with its requests' headers, Douyin's with its.
	DrawAvatar func(c *ui.Context, size float32)
	// Caption draws the caption's text at most lines high, its #话题 links and
	// nothing else, as each mode writes them (desc_links.go, shell_bili.go).
	Caption func(c *ui.Context, key string, lines int, hovered *bool) ui.Element
	// OnDescFull opens the whole description in a window, where the caption
	// has room for only part of it; nil where the mode shows all of it.
	OnDescFull func()
	// DescFullLabel names that window's button for the mode: B站 calls it
	// 完整简介, 抖音图文 完整内容; empty is 完整简介.
	DescFullLabel string
	// DescFullAlways shows the circled ellipsis even when the caption fits:
	// a 抖音文章's short preview still has a whole article behind it.
	DescFullAlways bool
	// SeekPreview is a seek a finger makes over the picture: how far it went,
	// and whether it is going on (touch.go).
	SeekPreview func() (frac float32, on bool)
	// Panels draws what only this mode has over the stage, after the shell's
	// own (MyBili's TA的作品, shell_bili.go).
	Panels func(c *ui.Context)
	// CoverGet loads a cover for the slide a step makes, from the mode's own
	// image cache: nil where the mode steps nothing.
	CoverGet func(url string) *ui.Bitmap

	OnToggle      func()
	OnSeek        func(at time.Duration, commit bool)
	OnLike        func()
	OnComment     func()
	OnShare       func()
	OnSave        func()
	OnAvatar      func()
	OnAuthor      func()
	OnQuality     func(i int)
	OnSubtitle    func(i int)
	OnAudioTrack  func(i int)
	OnSpeed       func(v float64)
	OnLater       func()
	OnVolume      func(v float64)
	OnMute        func()
	OnFullScreen  func()
	OnDanmaku     func()
	OnDanmakuSend func()
	OnChapter     func(i int)
	OnEpisode     func(i int)
	OnCoin        func()
	OnEpisodes    func() // 合集's own panel, where the mode has one (Douyin's)
	OnCopyLink    func()
	// OnReload is a live room's 复位: reopen its stream.
	OnReload func()
	// CaptionTop draws a mode's own control above the caption, centered
	// (红果 刷剧's 观看完整短剧).
	CaptionTop        func(c *ui.Context) ui.Element
	danmakuSettingsAt func()
}

// shellLabel is the label of the choice in use, or fallback where none is.
func shellLabel(choices []shellChoice, fallback string) string {
	for _, ch := range choices {
		if ch.On {
			return ch.Label
		}
	}
	return fallback
}

// shellSpeedLabel is a speed as the bar writes it: 倍速 while it is 1.
func shellSpeedLabel(speed float64) string {
	if speed <= 0 || speed == 1 {
		return "倍速"
	}
	return fmt.Sprintf("%gx", speed)
}

// shellTopics writes tags as Douyin writes a caption's topics: #话题, each
// after a space.
func shellTopics(tags []string) string {
	var b strings.Builder
	for _, t := range tags {
		t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "#"))
		if t == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString("#" + t)
	}
	return b.String()
}

// shellStage draws the shell over a stage w wide and h tall, faded by alpha and
// taking no pointer while it is not active, and reports whether the pointer is
// over one of its own overlays.
func (a *app) shellStage(c *ui.Context, d shellData, w, h, alpha float32, active bool) bool {
	a.shellVeil(c)
	if a.shell.locked {
		// Locked, the player takes no finger but the lock's own: the caption,
		// the rail and the bar go, and the gestures wait (touch.go).
		a.shellSide(c, d, h, alpha, active)
		return false
	}
	hovered := false
	// One bottom shade for the whole stage: the caption and the bar used to
	// draw their own gradients, which overlapped on the left but not on the
	// right and left a visibly brighter rectangle at the foot right (#4).
	ui.Box(c.Key("shell-bottom-shade")).Absolute().Left(0).Right(0).Bottom(0).
		Height(min(h*0.45, 240)).Opacity(alpha).PassThrough().
		Gradient(ui.RGBA(0, 0, 0, 0), ui.RGBA(0, 0, 0, 0.62), 180)
	if d.Paused { // the play button a paused video shows, a tap from playing on
		ui.Row(c.Key("shell-play")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Justify(ui.Center).
			PassThrough().Children(func() {
			b := ui.ButtonBase(c.Key("shell-play-button")).Size(72, 72).Radius(36).Center().FocusRing(false).
				Background(ui.RGBA(0, 0, 0, 0.42)).Label(tl("播放"))
			b.Children(func() { ui.Icon(c, iconPlay).Size(34, 34).TextColor(white) })
			if b.Clicked() && d.OnToggle != nil {
				d.OnToggle()
			}
		})
	}
	if a.shellSide(c, d, h, alpha, active) {
		hovered = true
	}
	a.shellSlide(c, d, w, h)
	if a.shellRail(c, d, h, alpha, active) {
		hovered = true
	}
	if a.shellCaption(c, d, w, alpha, active) {
		hovered = true
	}
	a.shellBar(c, d, w, alpha, active)
	a.shellEpisodesPanel(c, d)
	if d.Panels != nil {
		d.Panels(c)
	}
	a.shellDanmakuCopy(c, d, w, h)
	a.shellVideoInfo(c, d)
	a.shellZoomReset(c)
	return hovered
}

// shellSlide draws the step from one video of 合集 to another, as Douyin's
// slide does: its cover goes off the way the fingers went while the one stepped
// to comes in behind it, over the picture, whose native layer cannot move.
func (a *app) shellSlide(c *ui.Context, d shellData, w, h float32) {
	if a.shell.slideAt.IsZero() || d.CoverGet == nil || h <= 0 {
		return
	}
	const slideDur = 320 * time.Millisecond
	key := "shell-slide-" + strconv.Itoa(a.shell.slideSeq)
	box := ui.Box(c.Key(key)).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().PassThrough()
	// As Douyin's slide: the engine turns the cover, a frame at a time.
	if started := ui.Local(box, "started", func() bool { return false }); !*started {
		box.Jump("t", 0)
		*started = true
	}
	t := box.AnimateTo("t", 1, ui.Animation{Duration: slideDur, Ease: func(x float32) float32 { return 1 - (1-x)*(1-x)*(1-x) }})
	if t >= 1 {
		a.shell.slideAt = time.Time{}
		return
	}
	off := h * float32(onOff(a.shell.slideDir < 0, -1, 1))
	// Black behind the covers, as Douyin's slide is: between them the picture
	// must not show through, or the step would look like a broken frame.
	box.Background(ui.RGB(0, 0, 0)).Children(func() {
		for _, it := range []struct {
			url string
			y   float32
		}{
			{a.shell.slideFrom, -off * t},
			{a.shell.slideTo, off * (1 - t)},
		} {
			row := ui.Box(c).Absolute().Left(0).Right(0).Top(it.y).Height(h).PassThrough()
			if it.url == "" {
				continue
			}
			if bmp := d.CoverGet(it.url); bmp != nil {
				row.Children(func() { ui.Image(c, bmp).Fill().Fit(ui.Contain) })
			}
		}
	})
}

// shellVeil dims the picture as the brightness slider says: the video's own
// brightness is the dimming a screen's backlight cannot be asked for, so a
// black veil over the picture stands in for it (shell.go).
func (a *app) shellVeil(c *ui.Context) {
	dim := 1 - a.brightnessLevel()
	if dim <= 0.004 {
		return
	}
	ui.Box(c.Key("shell-dim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(ui.RGBA(0, 0, 0, float32(dim))).PassThrough().Label(tl("亮度遮罩"))
}

const shellBrightnessLeast = 0.2

// brightnessLevel is the picture's brightness, 1 until the slider says less,
// and never below shellBrightnessLeast, past which the picture is not seen.
func (a *app) brightnessLevel() float64 {
	if a.brightness <= 0 {
		return 1
	}
	return max(shellBrightnessLeast, min(1, a.brightness))
}

// brightnessSliderValue is the brightness as the slider shows it: the
// adjustable range fills the whole track, from shellBrightnessLeast at the
// bottom to full brightness at the top.
func (a *app) brightnessSliderValue() float64 {
	return (a.brightnessLevel() - shellBrightnessLeast) / (1 - shellBrightnessLeast)
}

// shellCaption is the caption at the stage's foot left: @人名 · 日期, B站's
// title under it, the caption itself (its #话题 in it), and 合集 or 章节.
func (a *app) shellCaption(c *ui.Context, d shellData, w, alpha float32, active bool) bool {
	if alpha <= 0.01 && !active {
		return false
	}
	padBottom := float32(44 + 18 + 8)
	if d.Live {
		padBottom = 44 + 10 // a live bar has no progress line above it
	}
	col := ui.Column(c.Key("shell-caption")).Absolute().Left(0).Right(96).Bottom(0).Padding(40, 0, padBottom, 16).Gap(5).
		Opacity(alpha).Translate(0, (1-alpha)*8)
	if !active {
		col.PassThrough()
	}
	hovered := false
	col.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if d.Author != "" {
				name := d.Author
				if !d.NoAt {
					name = "@" + name
				}
				b := ui.ButtonBase(c.Key("shell-author")).FocusRing(false).Label(tl(name))
				if b.Hovered() {
					hovered = true
				}
				b.Children(func() {
					t := ui.Text(c, tl(name)).FontSize(16).FontWeight(700).TextColor(white).TextShadow(0, 1, 2, ui.RGBA(0, 0, 0, 0.4))
					if b.Hovered() {
						t.Underline()
					}
				})
				if b.Clicked() && d.OnAuthor != nil {
					d.OnAuthor()
				}
			}
			if d.Date != "" {
				sep := "· "
				if d.Author == "" {
					sep = ""
				}
				ui.Text(c, tl(sep+d.Date)).FontSize(12.5).TextColor(ui.RGBA(255, 255, 255, 0.6))
			}
		})
		if strings.TrimSpace(d.Title) != "" { // B站's title, between @人名 and the caption
			if tag := strings.TrimSpace(d.TitleTag); tag != "" {
				ui.Row(c.Key("shell-title-row")).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c.Key("shell-title"), tl(d.Title)).FontSize(14).FontWeight(600).TextColor(white).
						TextShadow(0, 1, 2, ui.RGBA(0, 0, 0, 0.4)).SingleLine().Shrink(1).MinWidth(0)
					ui.Row(c.Key("shell-title-tag")).Height(24).PaddingX(9).Radius(6).AlignItems(ui.Center).
						Background(ui.RGBA(255, 255, 255, 0.16)).Border(1, ui.RGBA(255, 255, 255, 0.22)).
						Label(tl(tag)).Children(func() {
						ui.Text(c, tl(tag)).FontSize(12).FontWeight(600).TextColor(white).SingleLine().MaxWidth(240)
					})
				})
			} else {
				ui.Text(c.Key("shell-title"), tl(d.Title)).FontSize(14).FontWeight(600).TextColor(white).
					TextShadow(0, 1, 2, ui.RGBA(0, 0, 0, 0.4)).MaxLines(2).SingleLine()
			}
		}
		if score := strings.TrimSpace(d.Rating); score != "" {
			ui.Row(c.Key("shell-rating")).AlignSelf(ui.Start).Gap(4).AlignItems(ui.Center).Label(tl("评分 " + score)).Children(func() {
				ui.Icon(c, iconStar).Size(13, 13).TextColor(ui.Hex("#ffb020"))
				ui.Text(c, score).FontSize(13).FontWeight(600).TextColor(ui.Hex("#ffd166")).SingleLine()
			})
		}
		if d.CaptionTop != nil {
			d.CaptionTop(c)
		}
		desc := strings.TrimSpace(d.Desc)
		if desc != "" {
			descKey := desc + "\x00" + strconv.Itoa(int(w+0.5))
			if a.shell.descKey != descKey {
				a.shell.descKey, a.shell.descCut, a.shell.descNeedMeasure = descKey, false, true
			}
			lines := 2
			if a.shell.descOpen {
				lines = 8
			}
			var t ui.Element
			if d.Caption != nil {
				t = d.Caption(c, "shell-desc", lines, &hovered)
			} else {
				t = ui.Text(c.Key("shell-desc"), tl(desc)).FontSize(13.5).TextColor(ui.RGBA(255, 255, 255, 0.88)).
					TextShadow(0, 1, 2, ui.RGBA(0, 0, 0, 0.4)).MaxLines(lines)
			}
			cut := false
			if !a.shell.descOpen {
				if a.shell.descNeedMeasure {
					a.shell.descNeedMeasure = false
					c.After(0)
				} else {
					if t.Truncated() {
						a.shell.descCut = true
					}
					cut = a.shell.descCut
				}
			}
			if cut || a.shell.descOpen {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if cut {
						eb := ui.ButtonBase(c.Key("shell-desc-more")).FocusRing(false).Label(tl("展开"))
						eb.Children(func() {
							x := ui.Text(c, tl("展开")).FontSize(12.5).FontWeight(500).TextColor(ui.RGBA(255, 255, 255, 0.78)).
								TextShadow(0, 1, 2, ui.RGBA(0, 0, 0, 0.4))
							if eb.Hovered() {
								x.Underline()
							}
						})
						if eb.Clicked() {
							a.shell.descOpen = true
							a.keepStageControls(c.Now())
						}
					} else if a.shell.descOpen {
						eb := ui.ButtonBase(c.Key("shell-desc-less")).FocusRing(false).Label(tl("收起"))
						eb.Children(func() {
							ui.Text(c, tl("收起")).FontSize(12.5).TextColor(ui.RGBA(255, 255, 255, 0.78))
						})
						if eb.Clicked() {
							a.shell.descOpen = false
							a.keepStageControls(c.Now())
						}
					}
					// The circled ellipsis beside 展开/收起: the whole
					// description in a window, as B站's own page has it.
					if d.OnDescFull != nil && (cut || a.shell.descOpen || d.DescFullAlways) {
						fullLabel := d.DescFullLabel
						if fullLabel == "" {
							fullLabel = "完整简介"
						}
						more := ui.ButtonBase(c.Key("shell-desc-full")).Size(22, 22).Radius(11).Center().
							FocusRing(false).Label(tl(fullLabel)).Background(ui.RGBA(255, 255, 255, 0.16)).
							Border(1, ui.RGBA(255, 255, 255, 0.32))
						if more.Hovered() {
							hovered = true
						}
						more.Children(func() {
							ui.Text(c, "…").FontSize(13).TextColor(ui.RGBA(255, 255, 255, 0.88)).Center()
						})
						if more.Clicked() {
							d.OnDescFull()
						}
					}
				})
			}
		} else {
			a.shell.descKey, a.shell.descCut, a.shell.descNeedMeasure = "", false, false
		}
		if len(d.Chapters) > 0 { // 章节 as Douyin marks them on the bar
			pill := func(key, label string, icon *ui.SVG, on func()) ui.Element {
				b := ui.ButtonBase(c.Key(key)).AlignSelf(ui.Start).Height(30).PaddingX(12).Gap(6).Radius(8).
					AlignItems(ui.Center).FocusRing(false).Label(tl(label)).Margin(2, 0, 0, 0)
				bg := ui.RGBA(255, 255, 255, 0.14)
				if b.Hovered() {
					hovered = true
					bg = ui.RGBA(255, 255, 255, 0.22)
				}
				b.Background(bg).Children(func() {
					ui.Icon(c, icon).Size(14, 14).TextColor(white)
					ui.Text(c, tl(label)).FontSize(12.5).FontWeight(500).TextColor(white).SingleLine()
				})
				if b.Clicked() && on != nil {
					on()
				}
				return b
			}
			if len(d.Episodes) > 1 || d.OnEpisodes != nil {
				pill("shell-episodes", d.EpisodesName, iconLayers, func() {
					if d.OnEpisodes != nil {
						d.OnEpisodes()
						return
					}
					a.shell.closePanels()
					a.shell.episodes = true
				})
			}
			pill("shell-chapters", fmt.Sprintf("章节 · %d", len(d.Chapters)), shellChapterIcon, func() {
				a.shell.closePanels()
				a.shell.chapters = true
			})
		} else if len(d.Episodes) > 1 || d.OnEpisodes != nil {
			b := ui.ButtonBase(c.Key("shell-episodes")).AlignSelf(ui.Start).Height(30).PaddingX(12).Gap(6).Radius(8).
				AlignItems(ui.Center).FocusRing(false).Label(tl(d.EpisodesName)).Margin(2, 0, 0, 0)
			bg := ui.RGBA(255, 255, 255, 0.14)
			if b.Hovered() {
				hovered = true
				bg = ui.RGBA(255, 255, 255, 0.22)
			}
			b.Background(bg).Children(func() {
				ui.Icon(c, iconLayers).Size(14, 14).TextColor(white)
				ui.Text(c, tl(d.EpisodesName)).FontSize(12.5).FontWeight(500).TextColor(white).SingleLine()
			})
			if b.Clicked() {
				if d.OnEpisodes != nil {
					d.OnEpisodes()
				} else {
					a.shell.closePanels()
					a.shell.episodes = true
				}
			}
		}
	})
	return hovered
}

// shellRail is the column at the stage's right: the author's picture, 赞, 评论,
// 分享, 收藏, and ⋯ for the rest (B站's 投币 among them).
func (a *app) shellRail(c *ui.Context, d shellData, h, alpha float32, active bool) bool {
	if alpha <= 0.01 && !active {
		return false
	}
	icon, gap := float32(34), float32(14)
	if h > 0 && h < 680 {
		icon, gap = 28, 8
	}
	col := ui.Column(c.Key("shell-rail")).Absolute().Right(10).Bottom(60).Gap(gap).AlignItems(ui.Center).Opacity(alpha)
	if !active {
		col.PassThrough()
	}
	hovered := false
	col.Children(func() {
		size := icon + 16
		if !d.HideAvatar {
			ab := ui.ButtonBase(c.Key("shell-avatar")).Size(size, size).FocusRing(false).Radius(999).Border(2, white).
				Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.24)).
				Label(tl("作者"))
			if d.DrawAvatar != nil {
				ab.Children(func() { d.DrawAvatar(c, size) })
			} else {
				ab.Children(func() { a.avatar(c, vid, d.Avatar, d.Author, size) })
			}
			if ab.Hovered() {
				hovered = true
			}
			if ab.Clicked() {
				if d.OnAvatar != nil {
					d.OnAvatar()
				} else if d.OnAuthor != nil {
					d.OnAuthor()
				}
			}
		}
		act := func(key string, ic *ui.SVG, label, text string, color ui.Color, on func()) {
			b := railAction(c, key, ic, icon, label, text, color)
			if b.Hovered() {
				hovered = true
			}
			if b.Clicked() && on != nil {
				on()
			}
		}
		commentText, shareText := count(d.Comments), count(d.Shares)
		commentLabel := "评论"
		shareLabel := "分享"
		if d.Live {
			// A room has no counts the client reads: the three actions show
			// their words under the icons instead.
			commentLabel, shareLabel, commentText, shareText = "互动", "转发", "互动", "转发"
		}
		if d.LikeReserved {
			// 直播点赞 is not implemented yet: keep its place on the rail.
			lb := railAction(c, "shell-like", iconHeart, icon, "点赞（暂未开放）", "点赞", ui.RGBA(255, 255, 255, 0.72))
			lb.Disabled(true)
			if lb.Hovered() {
				hovered = true
			}
		} else {
			act("shell-like", iconHeartFill, onOff(d.Liked, "取消点赞", "点赞"), count(d.Likes), onOff(d.Liked, vid.accent, white), d.OnLike)
		}
		act("shell-comment", iconComment, commentLabel, commentText, white, d.OnComment)
		act("shell-share", iconShare, shareLabel, shareText, white, d.OnShare)
		if !d.Live {
			act("shell-save", iconStar, onOff(d.Saved, "取消收藏", "收藏"), count(d.Saves), onOff(d.Saved, starColor, white), d.OnSave)
		}
		b := railAction(c, "shell-more", iconMore, icon, "更多", "", onOff(a.shell.more, vid.accent, white))
		if b.Hovered() {
			hovered = true
		}
		if b.Clicked() { // a finger opens it: there is no hover to
			open := !a.shell.more
			a.shell.closePanels()
			a.shell.more = open
		}
		barMenu(c, "shell-more-menu", b, &a.shell.more, 190, func() {
			if !d.Live {
				// 播放设置: what the video does when it ends, as Settings → 播放
				// 默认 sets it (shortcuts.go).
				ui.Text(c, tl("播放设置")).FontSize(11).FontWeight(600).TextColor(vid.faint).
					PaddingX(8).Margin(2, 0, 3, 0).SingleLine()
				for _, m := range playEndModes {
					if choice(c, playEndLabel(m), a.playEndMode() == m).Clicked() {
						a.setPlayEnd(m)
						a.shell.more = false
					}
				}
				ui.Box(c).Height(1).Margin(2, 3).Background(ui.RGBA(255, 255, 255, 0.12))
			}
			for _, act := range d.Actions {
				if choice(c, act.Label, act.On).Clicked() {
					a.shell.more = false
					if act.OnClick != nil {
						act.OnClick()
					}
				}
			}
			if d.OnCoin != nil {
				label := "投币"
				if d.Coins > 0 {
					label = "投币 · " + count(d.Coins)
				}
				if choice(c, label, false).Clicked() {
					d.OnCoin()
				}
			}
			if d.OnCopyLink != nil && choice(c, "复制链接", false).Clicked() {
				d.OnCopyLink()
			}
			if d.OnShare != nil && d.OnCopyLink == nil && choice(c, "分享", false).Clicked() {
				d.OnShare()
			}
			if d.Debug != nil && choice(c, "视频信息", false).Clicked() {
				a.shell.more = false
				a.shell.infoOpen = true
			}
		})
	})
	return hovered
}

// shellBar is the bar at the stage's foot: the progress a finger drags, and
// the row of what it needs.
func (a *app) shellBar(c *ui.Context, d shellData, w, alpha float32, active bool) {
	if alpha <= 0.01 && !active {
		return
	}
	col := ui.Column(c.Key("shell-bar")).Absolute().Left(0).Right(0).Bottom(0).
		Opacity(alpha).Translate(0, (1-alpha)*8)
	if !active {
		col.PassThrough()
	}
	col.Children(func() {
		if d.Album {
			if d.AlbumProgress != nil {
				d.AlbumProgress(c)
			}
		} else if !d.Live {
			a.shellProgress(c, d)
		}
		ui.Row(c).Height(44).PaddingX(10).Gap(6).AlignItems(ui.Center).Children(func() {
			ic, label := iconPause, "暂停"
			if d.Paused {
				ic, label = iconPlay, "播放"
			}
			if iconButton(c.Key("shell-toggle"), ic, 16, white, label).Clicked() && d.OnToggle != nil {
				d.OnToggle()
			}
			if d.Live {
				if d.OnReload != nil {
					if chip(c.Key("shell-live-reload"), "复位", false).Clicked() {
						d.OnReload()
					}
				}
				if strings.TrimSpace(d.LiveViewers) != "" {
					ui.Text(c, tl(d.LiveViewers)).FontSize(12).FontWeight(500).
						TextColor(ui.RGBA(255, 255, 255, 0.85)).Margin(0, 4, 0, 2).SingleLine().Shrink(0)
				}
			}
			if !d.Live {
				progress := clock(d.At) + " / " + clock(d.Of)
				if d.Album {
					progress = fmt.Sprintf("%d / %d", d.AlbumIndex+1, d.AlbumTotal)
				}
				ui.Text(c, tl(progress)).FontSize(12).FontWeight(500).
					TextColor(ui.RGBA(255, 255, 255, 0.85)).Margin(0, 6, 0, 2).SingleLine().Shrink(0)
			}
			if d.HasDanmaku {
				if chip(c.Key("shell-dm"), "弹幕", d.DanmakuOn).Clicked() && d.OnDanmaku != nil {
					d.OnDanmaku()
				}
				if d.DanmakuSettingsOpen != nil {
					a.danmakuSettingsButton(c, "shell-dm-set", d.DanmakuSettingsOpen, func() {
						a.shell.closePanels()
					})
				}
				// The field takes 260 DIPs, which a narrow stage does not have:
				// the bar keeps the switches and the menus there.
				if d.DanmakuText != nil && d.DanmakuBox != nil && w >= 720 {
					danmakuField(c, "shell-dm", d.DanmakuText, d.DanmakuBox, func() {
						if d.OnDanmakuSend != nil {
							d.OnDanmakuSend()
						}
					})
				}
			}
			ui.Box(c).Grow(1)
			if d.BarEpisodes {
				if chip(c.Key("shell-bar-episodes"), "选集", false).Clicked() && d.OnEpisodes != nil {
					d.OnEpisodes()
				}
			}
			// A finger opens a menu with a tap on its chip: no hover brings it
			// out, so the chip toggles what the menu shows (shellBar).
			menu := func(key, label string, on bool, open *bool, width float32, items func()) {
				b := chip(c.Key(key), label, on)
				if b.Clicked() {
					state := !*open
					a.shell.closePanels()
					*open = state
				}
				barMenu(c, key+"-menu", b, open, width, items)
			}
			if len(d.Qualities) > 0 { // 分辨率
				menu("shell-quality", shellLabel(d.Qualities, "画质"), false, &a.shell.quality, 190, func() {
					for i, q := range d.Qualities {
						if shellChoiceRow(c, q).Clicked() && d.OnQuality != nil {
							a.shell.quality = false
							d.OnQuality(i)
						}
					}
				})
			}
			if len(d.Subtitles) > 0 { // 字幕
				on := shellLabel(d.Subtitles, "") != "关闭"
				menu("shell-subtitle", "字幕", on, &a.shell.subtitle, 190, func() {
					for i, s := range d.Subtitles {
						if choice(c, s.Label, s.On).Clicked() && d.OnSubtitle != nil {
							a.shell.subtitle = false
							d.OnSubtitle(i)
						}
					}
				})
			}
			if len(d.AudioTracks) > 0 { // 音轨
				menu("shell-audiotrack", "音轨", shellLabel(d.AudioTracks, "") != "", &a.shell.audio, 200, func() {
					for i, tr := range d.AudioTracks {
						if choice(c, tr.Label, tr.On).Clicked() && d.OnAudioTrack != nil {
							a.shell.audio = false
							d.OnAudioTrack(i)
						}
					}
				})
			}
			if len(d.Chapters) > 0 { // 章节
				menu("shell-chapters-bar", "章节", a.shell.chapters, &a.shell.chapters, 260, func() {
					for i, ch := range d.Chapters {
						if choice(c, clock(ch.At)+"  "+ch.Title, false).Clicked() && d.OnChapter != nil {
							a.shell.chapters = false
							d.OnChapter(i)
						}
					}
				})
			}
			if !d.Live && !d.Album { // 倍速
				menu("shell-speed", shellSpeedLabel(d.Speed), d.Speed > 0 && d.Speed != 1, &a.shell.speed, 96, func() {
					for _, sp := range speeds {
						if choice(c, fmt.Sprintf("%gx", sp), d.Speed == sp).Clicked() && d.OnSpeed != nil {
							a.shell.speed = false
							d.OnSpeed(sp)
						}
					}
				})
			}
			if d.OnLater != nil && !d.Live { // 稍后再看
				if iconButton(c.Key("shell-later"), onOff(d.Later, iconLaterOn, iconLater), 17,
					onOff(d.Later, vid.accent, white), onOff(d.Later, "移出稍后再看", "稍后再看")).Clicked() {
					d.OnLater()
				}
			}
			a.shellVolume(c, d)
			full := d.FullScreen
			if iconButton(c.Key("shell-full"), onOff(full, iconShrink, iconExpand), 16, white,
				onOff(full, "退出全屏", "全屏")).Clicked() && d.OnFullScreen != nil {
				d.OnFullScreen()
			}
		})
	})
}

// shellProgress is the progress line a finger drags: it shows where the finger
// took it, and seeks there as it lifts.
func (a *app) shellProgress(c *ui.Context, d shellData) {
	frac := float32(0)
	if d.Of > 0 {
		frac = float32(max(0, min(d.At, d.Of))) / float32(d.Of)
	}
	// A finger dragging the picture's picture seeks too, and the line shows
	// where it is going, as Douyin's does.
	seeking := false
	if d.SeekPreview != nil {
		if f, on := d.SeekPreview(); on {
			frac, seeking = f, true
		}
	}
	if a.shell.drag {
		frac, seeking = a.shell.dragAt, true
	}
	bar := ui.Box(c.Key("shell-progress")).Height(20).Grow(1).Label(tl("进度")).Cursor(ui.CursorPointer)
	// The fingers that landed on the line itself, and the mouse while it
	// presses it: a finger that began on the picture seeks as a gesture, and
	// does not move the line (Touches).
	bar.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown, ui.InputPointerMove, ui.InputPointerUp:
			return ev.Button == 0
		}
		return false
	})
	lineAt := func(x float32, from string) {
		if a.shell.trackW <= 0 {
			return
		}
		a.shell.drag, a.shell.dragAt = true, max(0, min(1, x/a.shell.trackW))
		a.shell.dragAt0 = c.Now()
		touchLogf("进度条: %s x=%.0f → %.3f", from, x, a.shell.dragAt)
		if d.OnSeek != nil {
			d.OnSeek(time.Duration(float64(d.Of)*float64(a.shell.dragAt)), false)
		}
	}
	for _, f := range bar.Touches() {
		switch f.Phase {
		case ui.TouchBegan, ui.TouchMoved, ui.TouchStationary:
			touchLogf("进度条: 手指 %d %s 落点=(%.0f,%.0f) 现在=(%.0f,%.0f) 框=%.0f",
				f.ID, touchPhaseName(f.Phase), f.StartX, f.StartY, f.X, f.Y, a.shell.trackW)
			lineAt(f.X, fmt.Sprintf("finger %d", f.ID))
		}
	}
	if bar.Pressed() && a.shell.trackW > 0 {
		x, _, _ := bar.PointerPosition()
		lineAt(x, "mouse")
	} else if a.shell.drag && c.Now().Sub(a.shell.dragAt0) > 160*time.Millisecond {
		// The hand is away: the video goes where it left the line.
		a.shell.drag = false
		if d.OnSeek != nil && d.Of > 0 {
			d.OnSeek(time.Duration(float64(d.Of)*float64(a.shell.dragAt)), true)
		}
	}
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		a.shell.trackW = max(r.W, 1) // where a finger is on it, from the box's start
		if !d.Paused {
			p.AnimationFrameRate(progressFPS)
		}
		y := r.Y + r.H - 6
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 3}, ui.RGBA(255, 255, 255, 0.28), 2)
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * frac, H: 3}, vid.accent, 2)
		p.Fill(ui.Rect{X: r.X + r.W*frac - 5, Y: y - 4, W: 10, H: 10}, white, 5)
	})
	bar.Children(func() {
		if !seeking || d.Of <= 0 { // the time it would be at, as Douyin's bubble
			return
		}
		x := a.shell.trackW * frac
		const w = float32(56)
		ui.Box(c.Key("shell-seek-bubble")).Absolute().Left(max(0, min(x-w/2, a.shell.trackW-w))).
			Bottom(16).Width(w).Height(22).Radius(6).Center().PassThrough().
			Background(ui.RGBA(0, 0, 0, 0.72)).Children(func() {
			ui.Text(c, tl(clock(time.Duration(float64(d.Of)*float64(frac))))).FontSize(12).FontWeight(600).
				TextColor(white).SingleLine()
		})
	})
}

// shellVolume is the speaker of the bar, and the slider it opens.
func (a *app) shellVolume(c *ui.Context, d shellData) {
	silent := d.Muted || d.Volume == 0
	b := iconButton(c.Key("shell-volume"), onOff(silent, iconMuted, iconVolume), 17, white,
		onOff(silent, "取消静音", "音量"))
	if b.Clicked() { // a finger opens the slider: there is no hover to
		open := !a.shell.volume
		touchLogf("底栏音量面板 %v → %v", a.shell.volume, open)
		a.keepStageControls(c.Now())
		a.shell.closePanels()
		a.shell.volume = open
		if silent && d.OnMute != nil { // a press on the speaker brings the sound back
			d.OnMute()
		}
	}
	barMenu(c, "shell-volume-menu", b, &a.shell.volume, 210, func() {
		ui.Column(c).Padding(2, 6).Gap(6).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				v := d.Volume
				if d.Muted {
					v = 0
				}
				a.shellVolumeSlider(c, d, v)
				ui.Text(c, fmt.Sprintf("%d%%", int(v*100+0.5))).FontSize(11.5).TextColor(vid.muted).Width(34)
			})
			mb := ui.ButtonBase(c.Key("shell-mute")).Height(26).PaddingX(8).Radius(6).Center().FocusRing(false).
				Label(tl(onOff(silent, "取消静音", "静音")))
			if mb.Hovered() {
				mb.Background(vid.hover)
			}
			mb.Children(func() {
				ui.Text(c, tl(onOff(silent, "取消静音", "静音"))).FontSize(12).TextColor(white)
			})
			if mb.Clicked() && d.OnMute != nil {
				d.OnMute()
			}
		})
	})
}

// shellVolumeSlider is the bar's volume slider, dragged by a finger as well
// as a mouse: ui.Slider reads pointer presses only, which a finger dragging
// on Windows never makes (its moves come as touches and scrolls), so the
// shell draws its own and follows box.Touches().
func (a *app) shellVolumeSlider(c *ui.Context, d shellData, v float64) {
	const trackW, h, knob = float32(140), float32(24), float32(6)
	box := ui.Box(c.Key("shell-volume-slider")).Width(trackW).Height(h).Cursor(ui.CursorPointer).Label(tl("音量"))
	box.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown, ui.InputPointerMove, ui.InputPointerUp:
			return ev.Button == 0
		}
		return false
	})
	set := func(x float32, from string) {
		f := max(0, min(1, (x-knob)/(trackW-2*knob)))
		nv := math.Round(float64(f)*100) / 100
		if !d.Muted && math.Abs(nv-v) < 0.001 {
			return
		}
		touchLogf("底栏音量滑块 %s: x=%.0f → %.2f", from, x, nv)
		if d.OnVolume != nil {
			d.OnVolume(nv)
		}
	}
	for _, f := range box.Touches() {
		switch f.Phase {
		case ui.TouchBegan, ui.TouchMoved, ui.TouchStationary:
			set(f.X, fmt.Sprintf("finger %d", f.ID))
		}
	}
	if box.Pressed() {
		x, _, _ := box.PointerPosition()
		set(x, "mouse")
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		y := r.Y + r.H/2
		x0, w := r.X+knob, r.W-2*knob
		p.Fill(ui.Rect{X: x0, Y: y - 2, W: w, H: 4}, ui.RGBA(255, 255, 255, 0.24), 2)
		p.Fill(ui.Rect{X: x0, Y: y - 2, W: w * float32(v), H: 4}, vid.accent, 2)
		p.Fill(ui.Rect{X: x0 + w*float32(v) - knob, Y: y - knob, W: knob * 2, H: knob * 2}, white, knob)
	})
}

// shellEpisodesPanel lists 合集 as Douyin's sheet does: the videos in order,
// the one playing marked.
func (a *app) shellEpisodesPanel(c *ui.Context, d shellData) {
	if !a.shell.episodes || len(d.Episodes) == 0 {
		return
	}
	ui.Column(c.Key("shell-episodes-panel")).Absolute().Right(10).Bottom(52).Width(320).MaxHeight(420).
		Radius(12).Clip().Background(ui.Hex("#1d1e27")).Border(0.5, ui.RGBA(255, 255, 255, 0.14)).
		Shadow(0, 12, 32, -8, ui.RGBA(0, 0, 0, 0.55)).Children(func() {
		ui.Row(c).Padding(12, 8, 6, 14).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl(d.EpisodesName)).FontSize(13).FontWeight(700).TextColor(white).Grow(1).SingleLine()
			if iconButton(c.Key("shell-episodes-close"), iconClose, 14, vid.muted, "关闭合集").Clicked() {
				a.shell.episodes = false
			}
		})
		ui.Scroll(c.Key("shell-episodes-list")).Grow(1).Children(func() {
			for i, ep := range d.Episodes {
				on := i == d.Current
				row := ui.ButtonBase(c.Key(fmt.Sprintf("shell-ep-%d", i))).Height(34).PaddingX(12).Radius(7).
					AlignItems(ui.Center).FocusRing(false).Label(tl(ep.Title))
				if row.Hovered() {
					row.Background(ui.RGBA(255, 255, 255, 0.08))
				}
				row.Children(func() {
					ui.Text(c, fmt.Sprintf("%d", i+1)).FontSize(11.5).TextColor(vid.faint).Width(22)
					ui.Text(c, tl(ep.Title)).FontSize(12.5).FontWeight(onOff(on, 600, 500)).
						TextColor(onOff(on, vid.accent, white)).SingleLine().Shrink(1).MinWidth(0)
				})
				if row.Clicked() {
					a.shell.episodes = false
					if d.OnEpisode != nil {
						d.OnEpisode(i)
					}
				}
			}
		})
	})
}
