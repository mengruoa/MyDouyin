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
	if !tt.HasText("@"+p.list[0].v.Author) {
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
	if !a.shell.comments {
		t.Fatal("a tap on 评论 brings the comments out at the right")
	}
	if err := tt.Click("详情"); err != nil {
		t.Fatalf("the drawer's 详情 takes a tap: %v", err)
	}
	tt.Frame()
	if a.bili.player.drawerTab != biliDrawerTabDetail {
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
