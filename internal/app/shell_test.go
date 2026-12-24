package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"douyin/internal/bili"
	"douyin/internal/dy"
)

// The touch player shell (shell.go) replaces the mode's own player when
// Settings → 播放 turns it on: Douyin's caption and rail, and a bar of only
// 弹幕, 画质, 字幕, 章节, 倍速, 稍后再看, 音量 and 全屏.
func TestTouchShellReplacesTheDouyinBar(t *testing.T) {
	a, p, tt, _, _ := touchTester(t, 2)
	tt.Frame()
	if !tt.HasText("连播") {
		t.Fatalf("the mode's own bar shows 连播: %q", tt.Texts())
	}
	a.playerShell = true
	tt.Frame()
	if tt.HasText("连播") {
		t.Fatalf("the shell's bar has no 连播: %q", tt.Texts())
	}
	if !tt.HasText("@" + p.list[0].v.Author) {
		t.Fatalf("the shell's caption shows @作者: %q", tt.Texts())
	}
	// The shell's own parts, which the mode's caption does not have.
	if !tt.HasText("进度") && !tt.HasText("稍后再看") {
		t.Fatalf("the shell's bar did not build: %q", tt.Texts())
	}
	a.playerShell = false
	tt.Frame()
	if !tt.HasText("连播") {
		t.Fatalf("turning the shell off brings the bar back: %q", tt.Texts())
	}
}

// The shell's 弹幕 switch and its field sit on the bar, as Douyin's do.
func TestTouchShellDanmakuRow(t *testing.T) {
	a, _, tt, _, _ := touchTester(t, 1)
	a.playerShell = true
	tt.Frame()
	if !tt.HasText("弹幕") {
		t.Fatalf("the shell's bar has its 弹幕 switch: %q", tt.Texts())
	}
	if err := tt.Click("弹幕"); err != nil {
		t.Fatalf("the 弹幕 switch takes a finger: %v", err)
	}
	tt.Frame()
	if !a.dmOff {
		t.Fatal("the 弹幕 switch turned the bullet comments off")
	}
}

// Dragging the progress line shows where it would go, as Douyin's bubble does,
// and seeks there as the finger lifts.
func TestTouchShellSeekBubble(t *testing.T) {
	a, p, tt, _, _ := touchTester(t, 1)
	p.list[0].v.Duration = time.Minute
	a.playerShell = true
	tt.Frame()
	bar, ok := tt.Find("进度")
	if !ok || bar.W <= 0 {
		t.Fatalf("no progress line: %+v", bar)
	}
	tt.Press(bar.X+bar.W*0.25, bar.Y+bar.H/2)
	tt.Frame()
	if !a.shell.drag {
		t.Fatal("a press on the line drags it")
	}
	if !tt.HasText("00:15") {
		t.Fatalf("the bubble shows where it would go: %q", tt.Texts())
	}
	tt.Move(bar.X+bar.W*0.75, bar.Y+bar.H/2)
	tt.Frame()
	if !tt.HasText("00:45") {
		t.Fatalf("the bubble follows the finger: %q", tt.Texts())
	}
	tt.Release(bar.X+bar.W*0.75, bar.Y+bar.H/2)
	tt.Advance(200 * time.Millisecond) // the hand away, the video goes there
	tt.Frame()
	if a.shell.drag {
		t.Fatal("the release ends the drag")
	}
	if tt.HasText("00:45") { // the bubble goes with the finger
		t.Fatalf("the bubble goes once it is let go: %q", tt.Texts())
	}
}

// A tap on the picture shows and hides the bar, the shell's as Douyin's.
func TestTouchShellTapTogglesTheBar(t *testing.T) {
	for _, shell := range []bool{false, true} {
		t.Run(fmt.Sprintf("shell=%v", shell), func(t *testing.T) {
			a, _, tt, x, y := touchTester(t, 1)
			a.playerShell = shell
			tt.Frame()
			if !a.stageHUD.visible {
				t.Fatal("the bar shows at first")
			}
			fingerTap(tt, x, y)
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			if a.stageHUD.visible {
				t.Fatal("a tap hides the bar")
			}
			fingerTap(tt, x, y)
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			if !a.stageHUD.visible {
				t.Fatal("a second tap brings the bar back")
			}
		})
	}
}

// The shell's menus open with a tap on their chip, and seek where the menu
// says: no hover brings them out on a touch screen.
func TestTouchShellMenusOpenOnATap(t *testing.T) {
	a, _, tt, _, _ := touchTester(t, 1)
	a.playerShell = true
	a.speeds[a.mode] = 1
	a.quality = ""
	tt.Frame()
	if err := tt.Click("倍速"); err != nil {
		t.Fatalf("the speed chip takes a tap: %v", err)
	}
	tt.Frame()
	if !a.shell.speed {
		t.Fatal("a tap on 倍速 opens its menu")
	}
	if err := tt.Click("2x"); err != nil {
		t.Fatalf("the menu's 2x takes a tap: %v", err)
	}
	tt.Frame()
	if a.playSpeed() != 2 {
		t.Fatalf("2x chosen: %v", a.playSpeed())
	}
	if a.shell.speed {
		t.Fatal("choosing one closes the menu")
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("the rail's ⋯ takes a tap: %v", err)
	}
	tt.Frame()
	if !a.shell.more {
		t.Fatal("a tap on ⋯ opens its menu")
	}
}

// 分辨率 opens with a tap too, and choosing one sets it.
func TestTouchShellQualityMenu(t *testing.T) {
	a, p, tt, _, _ := touchTester(t, 1)
	p.list[0].v.Qualities = []dy.Quality{{Name: "1080P"}, {Name: "720P"}}
	a.quality = ""
	a.playerShell = true
	tt.Frame()
	if err := tt.Click("智能"); err != nil {
		t.Fatalf("the quality chip takes a tap: %v", err)
	}
	tt.Frame()
	if !a.shell.quality {
		t.Fatal("a tap on 分辨率 opens its menu")
	}
	if err := tt.Click("1080P"); err != nil {
		t.Fatalf("the menu's 1080P takes a tap: %v", err)
	}
	tt.Frame()
	if a.quality != "1080P" {
		t.Fatalf("1080P chosen: %q", a.quality)
	}
	if a.shell.quality {
		t.Fatal("choosing one closes the menu")
	}
}

// its introduction with the tags written as #话题, and 投币 among ⋯'s rows.
func TestTouchShellBiliData(t *testing.T) {
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	bp := &biliPlayer{
		video: bili.Video{
			BVID:    "BV1xx",
			Title:   "标题",
			Desc:    "简介",
			PubDate: time.Now().Add(-2 * time.Hour),
			Owner:   bili.Author{Name: "某人", MID: 7},
			Stat:    bili.Stat{Like: 5, Reply: 2, Share: 1, Favorite: 3, Coin: 4},
		},
		detail: bili.VideoDetail{Tags: []string{"编程", "#音乐"}},
		rel:    bili.VideoRelation{Liked: true},
	}
	bp.pb.AcceptQualities = []bili.QualityOption{{QN: 80, Label: "1080P"}, {QN: 64, Label: "720P"}}
	bp.pb.Quality = 64
	bp.activeSubIdx = -1
	d := a.biliShell(bp)
	if d.Author != "某人" || d.Title != "标题" {
		t.Fatalf("author %q title %q", d.Author, d.Title)
	}
	if !strings.HasPrefix(d.Desc, "简介") {
		t.Fatalf("the caption starts with the introduction: %q", d.Desc)
	}
	if !strings.Contains(d.Desc, "#编程") || !strings.Contains(d.Desc, "#音乐") {
		t.Fatalf("the tags are #话题 in the caption: %q", d.Desc)
	}
	if strings.Contains(d.Desc, "##") {
		t.Fatalf("a tag that was already # keeps one: %q", d.Desc)
	}
	if d.Coins != 4 || d.OnCoin == nil {
		t.Fatalf("投币 and its count are the shell's: coins=%d", d.Coins)
	}
	if !d.Liked || d.Likes != 5 {
		t.Fatalf("liked %v, likes %d", d.Liked, d.Likes)
	}
	if len(d.Qualities) != 2 || d.Qualities[0].On || !d.Qualities[1].On {
		t.Fatalf("1080P and 720P, 720P playing: %+v", d.Qualities)
	}
}

// The comments a tap on 评论 brings out at the right take taps themselves: the
// tabs, and the × that puts them away.
func TestTouchShellBiliCommentsTakeTaps(t *testing.T) {
	a, tt := newBiliPlayingApp(t, &stubBiliService{})
	a.playerShell = true
	tt.Frame()
	if err := tt.Click("评论"); err != nil {
		t.Fatalf("the rail's 评论 takes a tap: %v", err)
	}
	tt.Frame()
	tt.Advance(videoSheetMotion.Duration) // let the comments finish sliding in
	if !a.shell.comments {
		t.Fatal("a tap on 评论 brings the comments out at the right")
	}
	if err := tt.Click("TA的作品"); err != nil {
		t.Fatalf("the drawer's 详情 takes a tap: %v", err)
	}
	tt.Frame()
	if a.bili.player.drawerTab != biliDrawerTabWorks {
		t.Fatalf("the drawer shows 详情: tab %d", a.bili.player.drawerTab)
	}
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatalf("the drawer's × takes a tap: %v", err)
	}
	tt.Frame()
	if a.shell.comments {
		t.Fatal("the × puts the comments away")
	}
}

func TestTouchShellBiliPagesAsCollection(t *testing.T) {
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	bp := &biliPlayer{
		video:  bili.Video{BVID: "BV1xx", Title: "多 P"},
		detail: bili.VideoDetail{Pages: []bili.Page{{Index: 1, Part: "第一段"}, {Index: 2, Part: "第二段"}}},
	}
	d := a.biliShell(bp)
	if len(d.Episodes) != 2 || d.OnEpisode == nil {
		t.Fatalf("two pages listed: %+v", d.Episodes)
	}
	if !strings.Contains(d.Episodes[0].Title, "第一段") {
		t.Fatalf("a page keeps its name: %q", d.Episodes[0].Title)
	}
}

// #话题 of a caption are links: they are one run each, and tapping one is a
// search, as Douyin's are.
func TestTouchShellBiliTopics(t *testing.T) {
	text := "看这个 #编程 和#音乐 还有 #a-b_c"
	want := []string{"#编程", "#音乐", "#a-b_c"}
	got := shellHashTags(text)
	if len(got) != len(want) {
		t.Fatalf("tags %v, want %v", got, want)
	}
	for i, w := range want {
		if s := text[got[i][0]:got[i][1]]; s != w {
			t.Fatalf("tag %d %q, want %q (all %v)", i, s, w, got)
		}
	}
	if got := shellHashTags("no tags here"); len(got) != 0 {
		t.Fatalf("no tags found: %v", got)
	}
	a, tt := newBiliPlayingApp(t, &stubBiliService{})
	a.playerShell = true
	bp := a.bili.player
	bp.video.Desc = "介绍 #编程"
	bp.detail.Tags = nil
	tt.Frame()
	if err := tt.Click("#编程"); err != nil {
		t.Fatalf("the caption's #话题 takes a tap: %v", err)
	}
	tt.Frame()
	if top := a.bili.top(); top == nil || top.kind != biliPageSearch || top.query != "编程" {
		t.Fatalf("the topic searches for 编程: %+v", top)
	}
}

// A season's episodes are listed as Douyin's 合集 are, the one playing marked,
// and picking one opens it.
func TestTouchShellBiliSeasonEpisodes(t *testing.T) {
	a, tt := newBiliPlayingApp(t, &stubBiliService{})
	a.playerShell = true
	bp := a.bili.player
	bp.video.BVID = "BV1cur"
	bp.detail.Season = &bili.Season{
		Title: "某合集",
		Episodes: []bili.SeasonEpisode{
			{AID: 400, BVID: "BV1e1", CID: 4001, Title: "第一集"},
			{AID: 500, BVID: "BV1cur", CID: 5001, Title: "第二集"},
		},
	}
	tt.Frame()
	d := a.biliShell(bp)
	if len(d.Episodes) != 2 || d.Current != 1 || d.OnEpisode == nil {
		t.Fatalf("two episodes, the second playing: %+v (current %d)", d.Episodes, d.Current)
	}
	tt.Frame()
	if err := tt.Click("合集 · 某合集"); err != nil {
		t.Fatalf("the caption's 合集 takes a tap: %v", err)
	}
	tt.Frame()
	if err := tt.Click("第一集"); err != nil {
		t.Fatalf("an episode takes a tap: %v", err)
	}
	tt.Frame()
	top := a.bili.top()
	if top == nil || top.kind != biliPagePlayer || top.video.BVID != "BV1e1" {
		t.Fatalf("the first episode plays: %+v", top)
	}
}

// The avatar opens the player's own right sidebar on TA的作品.
func TestTouchShellBiliWorks(t *testing.T) {
	a, tt := newBiliPlayingApp(t, &stubBiliService{})
	a.playerShell = true
	bp := a.bili.player
	bp.video.Owner = bili.Author{MID: 9, Name: "讲师甲"}
	tt.SetSize(1622, 1013)
	tt.Frame()
	if err := tt.Click("作者"); err != nil {
		t.Fatalf("the avatar takes a tap: %v", err)
	}
	tt.Frame()
	if !a.shell.comments || !bp.drawerOpen || bp.drawerTab != biliDrawerTabWorks {
		t.Fatalf("the avatar should open the right sidebar on TA的作品: shell=%v drawer=%v tab=%d", a.shell.comments, bp.drawerOpen, bp.drawerTab)
	}
	if _, ok := tt.Find("TA的作品"); !ok {
		t.Fatalf("the right sidebar has no TA的作品 tab: %q", tt.Texts())
	}
	// The drawer's own close puts it away and the shell lets its state go.
	bp.drawerOpen = false
	tt.Frame()
	if bp.drawerOpen || a.shell.comments {
		t.Fatal("closing the right sidebar left the shell showing it")
	}
}

// The stage's left column: 亮度 and 音量 each open a vertical slider that a
// finger drags, and 锁定 takes every other finger away until it is let go.
func TestTouchShellSideSlidersAndLock(t *testing.T) {
	a, _, tt, _, _ := touchTester(t, 1)
	a.playerShell = true
	a.brightness = 0
	a.setVolume(0.5, false)
	tt.Frame()

	// 亮度: its slider shows, and dragging it down dims the picture.
	if err := tt.Click("亮度"); err != nil {
		t.Fatalf("亮度 takes a finger: %v; %q", err, tt.Texts())
	}
	tt.Frame()
	if a.shell.slider != shellSliderBrightness {
		t.Fatalf("亮度's slider: %v", a.shell.slider)
	}
	sl, ok := tt.Find("上下拖动")
	if !ok || sl.H <= 0 {
		t.Fatalf("the slider's box: %+v", sl)
	}
	tt.Press(sl.X+sl.W/2, sl.Y+10)
	tt.Frame()
	tt.Move(sl.X+sl.W/2, sl.Y+sl.H-10)
	tt.Frame()
	tt.Release(sl.X+sl.W/2, sl.Y+sl.H-10)
	tt.Frame()
	if a.brightness >= 0.99 {
		t.Fatalf("dragging the slider down left the brightness at %v", a.brightness)
	}
	if _, ok := tt.Find("亮度遮罩"); !ok {
		t.Fatalf("a dimmed picture shows its veil: %q", tt.Texts())
	}

	// 音量: its slider sets the sound.
	if err := tt.Click("音量"); err != nil {
		t.Fatalf("音量 takes a finger: %v; %q", err, tt.Texts())
	}
	tt.Frame()
	if a.shell.slider != shellSliderVolume {
		t.Fatalf("音量's slider: %v", a.shell.slider)
	}
	sl, _ = tt.Find("上下拖动")
	tt.Press(sl.X+sl.W/2, sl.Y+10)
	tt.Frame()
	tt.Move(sl.X+sl.W/2, sl.Y+sl.H*0.8)
	tt.Frame()
	tt.Release(sl.X+sl.W/2, sl.Y+sl.H*0.8)
	tt.Frame()
	if a.volume >= 0.5 {
		t.Fatalf("dragging the volume slider down left the sound at %v", a.volume)
	}

	// 锁定: the bar goes, and no finger of the picture does anything.
	if err := tt.Click("锁定播放器"); err != nil {
		t.Fatalf("锁定 takes a finger: %v; %q", err, tt.Texts())
	}
	tt.Frame()
	if !a.shell.locked {
		t.Fatal("the lock did not lock")
	}
	if tt.HasText("弹幕") || tt.HasText("@作者") {
		t.Fatalf("locked, the bar and caption go: %q", tt.Texts())
	}
	paused := a.paused
	fingerTap(tt, 600, 350)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.paused != paused {
		t.Fatal("locked, a tap on the picture still played or paused it")
	}
	if err := tt.Click("解锁"); err != nil {
		t.Fatalf("解锁 takes a finger: %v; %q", err, tt.Texts())
	}
	tt.Frame()
	if a.shell.locked {
		t.Fatal("the lock did not let go")
	}
	if !tt.HasText("@作者") {
		t.Fatalf("unlocked, the caption comes back: %q", tt.Texts())
	}
}

// A paused video's play button, in the middle of the picture, plays it again
// with a tap; a tap elsewhere still shows or hides the bar.
func TestTouchShellPlayButton(t *testing.T) {
	a, _, tt, x, y := touchTester(t, 1)
	a.playerShell = true
	a.paused = true
	a.sync()
	tt.Frame()
	if err := tt.Click("播放"); err != nil {
		t.Fatalf("the play button takes a tap: %v; %q", err, tt.Texts())
	}
	tt.Frame()
	if a.paused {
		t.Fatal("the play button did not play the video")
	}
	a.paused = true
	a.sync()
	tt.Frame()
	barWas := a.stageHUD.visible
	fingerTap(tt, x, y)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.stageHUD.visible == barWas {
		t.Fatalf("a tap away from the button still toggles the bar (was %v)", barWas)
	}
}
