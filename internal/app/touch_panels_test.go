package app

import (
	"context"
	"image"
	"strings"
	"testing"
	"time"

	"douyin/internal/bili"
	"github.com/egoist/mygo/ui"
)

const touchLongDesc = "纯属娱乐！祝大家身体健康！！天天开心哦～\n#三用洲微光赛季#三用洲行动#萌牙家\n片头音乐出处：\nhttps://www.bilibili.com/video/BV16y4y1h7Dw/?spm_id_from=333.337.search-card.all.click&vd_source=8147ec7c3763c89eeffc60da57aab934\n背景音出处：\nhttps://www.bilibili.com/video/BV1Ws411C7MG/?spm_id_from=333.1391.0.0&vd_source=8147ec7c3763c89eeffc60da57aab934"

// The touch shell's B站 caption draws its text once, links its #话题 and
// web addresses, and opens the whole description from its circled ellipsis.
func TestBiliShellCaptionDrawsOnceAndLinks(t *testing.T) {
	svc := &stubBiliService{loggedIn: true, account: bili.Account{MID: 1, Name: "测试号"}}
	a, tt := newBiliPlayingApp(t, svc)
	a.playerShell = true
	bp := a.bili.player
	bp.video.Desc, bp.detail.Desc = touchLongDesc, touchLongDesc
	bp.drawerOpen, a.shell.comments = false, false
	tt.SetSize(1622, 1013)
	for i := 0; i < 6; i++ {
		tt.Frame()
	}
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "纯属娱乐！祝大家身体健康！！天天开心哦～"); n != 1 {
		t.Fatalf("the caption's first line drew %d times, want once: %q", n, tt.Texts())
	}
	for _, link := range []string{"#三用洲微光赛季"} {
		if _, ok := tt.Find(link); !ok {
			t.Fatalf("caption link %q not found: %q", link, tt.Texts())
		}
	}
	if err := tt.Click("展开"); err != nil {
		t.Fatalf("click 展开: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("完整简介"); !ok {
		t.Fatalf("the circled 完整简介 button is missing: %q", tt.Texts())
	}
	if _, ok := tt.Find("https://www.bilibili.com/video/BV16y4y1h7Dw/?spm_id_from=333.337.search-card.all.click&vd_source=8147ec7c3763c89eeffc60da57aab934"); !ok {
		t.Fatalf("the opened caption's web address is not a link: %q", tt.Texts())
	}
	if err := tt.Click("完整简介"); err != nil {
		t.Fatalf("click 完整简介: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "片头音乐出处"); n < 2 {
		t.Fatalf("the full description window did not open: %q", tt.Texts())
	}
}

// A finger or the mouse swiping across the drawer's tabs moves to the next
// tab, even when the lift lands off the tab row.
func TestBiliDrawerTabsSwipe(t *testing.T) {
	svc := &stubBiliService{loggedIn: true, account: bili.Account{MID: 1, Name: "测试号"}}
	a, tt := newBiliPlayingApp(t, svc)
	a.playerShell = true
	bp := a.bili.player
	bp.drawerOpen, a.shell.comments = true, true
	bp.drawerTab = biliDrawerTabWorks
	tt.SetSize(1622, 1013)
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	swipe := func(touch bool) {
		t.Helper()
		r, ok := tt.Find("TA的作品")
		if !ok {
			t.Fatalf("no tab: %q", tt.Texts())
		}
		x, y := r.X+r.W/2, r.Y+r.H/2
		if touch {
			tt.UsePointer(ui.PointerTouch, 0.5)
		} else {
			tt.UsePointer(ui.PointerMouse, 0.5)
		}
		tt.Press(x, y)
		tt.Move(x-140, y)
		tt.Release(x-140, y)
		tt.Frame()
	}
	swipe(false)
	if bp.drawerTab == biliDrawerTabWorks {
		t.Fatalf("the mouse's swipe left did not change the tab: %q", tt.Texts())
	}
	bp.drawerTab = biliDrawerTabWorks
	tt.Frame()
	swipe(true)
	if bp.drawerTab != biliDrawerTabComments {
		t.Fatalf("a finger's swipe left left the tab at %d, want 评论", bp.drawerTab)
	}
}

// A comment's picture zooms with two fingers and pans with one.
func TestPicViewerTouchPinchAndPan(t *testing.T) {
	svc := &stubBiliService{}
	svc.commentsFn = func(context.Context, int64, string, int) (bili.CommentPage, error) {
		return bili.CommentPage{Items: []bili.Comment{{
			RPID: 901, MID: 77, Author: "晒图的", Content: "看我拍的",
			Pictures: []bili.CommentPicture{{URL: "https://i0.hdslb.com/bfs/new_dyn/a.jpg", Width: 800, Height: 600}},
		}}}, nil
	}
	a, tt := newBiliPlayingApp(t, svc)
	a.bili.player.drawerTab = biliDrawerTabComments
	tt.SetSize(1200, 900)
	tt.Frame()
	if err := tt.Click("查看评论图片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	v := &a.picViewer
	v.img.m["@motion:@full:https://i0.hdslb.com/bfs/new_dyn/a.jpg"] = &picture{bmp: ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 800, 600)))}
	tt.Frame()
	tt.Frame()
	canvas, ok := tt.Find("切换图片缩放")
	if !ok {
		t.Fatalf("no picture canvas: %q", tt.Texts())
	}
	cx, cy := canvas.X+canvas.W/2, canvas.Y+canvas.H/2
	tt.TouchDown(1, cx-40, cy)
	tt.TouchDown(2, cx+40, cy)
	tt.Frame()
	tt.TouchMove(1, cx-100, cy)
	tt.TouchMove(2, cx+100, cy)
	tt.Frame()
	tt.TouchUp(1, cx-100, cy)
	tt.TouchUp(2, cx+100, cy)
	tt.Frame()
	if v.zoom <= 1.05 {
		t.Fatalf("the pinch did not zoom: %v", v.zoom)
	}
	zoom := v.zoom
	tt.TouchDown(3, cx, cy)
	tt.Frame()
	tt.TouchMove(3, cx+80, cy)
	tt.Frame()
	tt.TouchUp(3, cx+80, cy)
	tt.Frame()
	if v.zoom != zoom {
		t.Fatalf("the one-finger drag changed the zoom: %v → %v", zoom, v.zoom)
	}
	if v.panX <= 0 {
		t.Fatalf("the one-finger drag did not pan: panX=%v", v.panX)
	}
}

// The UP's bio in TA的作品 takes its real line height, not a box many lines
// tall with one line of text at its top.
func TestBiliWorksBioCompact(t *testing.T) {
	svc := &stubBiliService{loggedIn: true, account: bili.Account{MID: 1, Name: "测试号"}}
	svc.spaceProfileFn = func(_ context.Context, mid int64) (bili.SpaceProfile, error) {
		return bili.SpaceProfile{MID: mid, Name: "迷弟", Level: 6, Fans: 527000,
			Sign: "感谢每一位朋友！联系：mid1414", Place: "上海"}, nil
	}
	svc.spaceVideosFn = func(context.Context, int64, int, string, string) ([]bili.Video, bool, bool, error) {
		return []bili.Video{
			{AID: 1, BVID: "BV1a5411c7Ab", Title: "裸配3-7倍镜MCX！假大哥碰上真绿玩？",
				Duration: 17*time.Minute + 54*time.Second, Stat: bili.Stat{View: 997000, Danmaku: 1268}},
		}, false, false, nil
	}
	a, tt := newBiliPlayingApp(t, svc)
	a.playerShell = true
	bp := a.bili.player
	bp.drawerOpen, a.shell.comments = true, true
	bp.drawerTab = biliDrawerTabWorks
	tt.SetSize(1622, 1013)
	for i := 0; i < 6; i++ {
		tt.Frame()
	}
	waitUntil(t, a, tt, "works loaded", func() bool { return bp.works != nil && len(bp.works.videos.items) > 0 })
	tt.Frame()
	tt.Frame()
	sig, ok := tt.Find("感谢每一位朋友！联系：mid1414")
	if !ok {
		t.Fatalf("the UP's bio is missing: %q", tt.Texts())
	}
	if sig.H > 40 {
		t.Fatalf("the one-line bio is %v high, want at most two 17px lines", sig.H)
	}
	av, ok := tt.Access("作者主页")
	if !ok {
		t.Fatalf("the author's avatar button is missing: %q", tt.Texts())
	}
	if av.Bounds.Y > 190 {
		t.Fatalf("the bio pushed the author's avatar down to %+v", av.Bounds)
	}
}

// The classic watch page's description is drawn once, and its circled
// ellipsis opens the whole of it in a window of its own.
func TestBiliWatchDescFullWindow(t *testing.T) {
	svc := &stubBiliService{}
	a, tt := newBiliPlayingApp(t, svc)
	bp := a.bili.player
	bp.video.Desc, bp.detail.Desc = touchLongDesc, touchLongDesc
	tt.SetSize(1400, 900)
	for i := 0; i < 6; i++ {
		tt.Frame()
	}
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "纯属娱乐！祝大家身体健康！！天天开心哦～"); n != 1 {
		t.Fatalf("the watch page's description drew %d times, want once: %q", n, tt.Texts())
	}
	if _, ok := tt.Find("完整简介"); !ok {
		t.Fatalf("the circled 完整简介 button is missing: %q", tt.Texts())
	}
	if err := tt.Click("完整简介"); err != nil {
		t.Fatalf("click 完整简介: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "背景音出处"); n < 2 {
		t.Fatalf("the full description window did not open: %q", tt.Texts())
	}
}
