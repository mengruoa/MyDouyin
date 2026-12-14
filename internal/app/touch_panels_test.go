package app

import (
	"context"
	"fmt"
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

	// A real finger's drag sends touches and scrolls, no pointer press and
	// release: the window's touches themselves must move the tab.
	bp.drawerTab = biliDrawerTabWorks
	tt.Frame()
	r, _ := tt.Find("TA的作品")
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.TouchDown(7, x, y)
	tt.Frame()
	tt.TouchMove(7, x-140, y)
	tt.Frame()
	tt.TouchUp(7, x-140, y)
	tt.Frame()
	if bp.drawerTab != biliDrawerTabComments {
		t.Fatalf("a finger's touch drag left the tab at %d, want 评论", bp.drawerTab)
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
	// A finger's drag also comes as precise scrolls: they must not zoom the
	// picture as the wheel does.
	tt.Scroll(cx, cy, 0, -120)
	tt.Frame()
	if v.zoom != zoom {
		t.Fatalf("the finger's scroll zoomed the picture: %v → %v", zoom, v.zoom)
	}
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

// A work in TA的作品 is one button: a press on its text away from the cover
// opens it, and it says when it was published.
func TestBiliWorksRowClicksWholeAndShowsDate(t *testing.T) {
	svc := &stubBiliService{loggedIn: true, account: bili.Account{MID: 1, Name: "测试号"}}
	svc.spaceProfileFn = func(_ context.Context, mid int64) (bili.SpaceProfile, error) {
		return bili.SpaceProfile{MID: mid, Name: "迷弟", Level: 6, Fans: 527000, Sign: "简介"}, nil
	}
	svc.spaceVideosFn = func(context.Context, int64, int, string, string) ([]bili.Video, bool, bool, error) {
		return []bili.Video{
			{AID: 1, BVID: "BV1a5411c7Ab", Title: "第一年就刷出了反方向的钟和笔记本的含金量",
				Duration: 3*time.Minute + 23*time.Second, PubDate: time.Now().Add(-50 * time.Hour),
				Stat: bili.Stat{View: 11000, Danmaku: 4}},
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
	if !tt.HasText("2天前") {
		t.Fatalf("the work's publish time is missing: %q", tt.Texts())
	}
	// Press the right end of the title row, clear of the cover at its left.
	title, ok := tt.Find("第一年就刷出了反方向的钟和笔记本的含金量")
	if !ok {
		t.Fatalf("the work's title is missing: %q", tt.Texts())
	}
	tt.ClickAt(title.X+title.W-10, title.Y+title.H/2)
	tt.Frame()
	waitUntil(t, a, tt, "the work opened", func() bool {
		return a.bili.player != nil && a.bili.player.video.BVID == "BV1a5411c7Ab" && a.bili.player.video.BVID != bp.video.BVID
	})
}

// A link in a description opens in the browser unless it names a video.
func TestBiliDescLinksOnlyVideosOpenInApp(t *testing.T) {
	svc := &stubBiliService{}
	svc.detailFn = func(_ context.Context, bvid string) (bili.VideoDetail, error) {
		v := bili.Video{AID: 300, BVID: bvid, CID: 3001, Title: "视频 " + bvid, Duration: time.Minute}
		return bili.VideoDetail{Video: v, Pages: []bili.Page{{CID: 3001, Index: 1, Duration: time.Minute}}}, nil
	}
	a, tt := newBiliPlayingApp(t, svc)
	var opened []string
	a.openExternalURL = func(u string) error { opened = append(opened, u); return nil }
	bp := a.bili.player
	bp.video.Desc = "空间 https://space.bilibili.com/777 视频 https://www.bilibili.com/video/BV1Lk0000009 搜索 https://search.bilibili.com/all?keyword=x"
	bp.detail.Desc = bp.video.Desc
	bp.descOpen = true
	tt.Frame()
	if err := tt.Click("https://space.bilibili.com/777"); err != nil {
		t.Fatalf("space link: %v %q", err, tt.Texts())
	}
	tt.Frame()
	if len(opened) != 1 || opened[0] != "https://space.bilibili.com/777" {
		t.Fatalf("the space link did not go to the browser: %q", opened)
	}
	if top := a.bili.top(); top != nil && top.kind == biliPageSpace {
		t.Fatal("the space link opened in the app, not the browser")
	}
	if err := tt.Click("https://search.bilibili.com/all?keyword=x"); err != nil {
		t.Fatalf("search link: %v %q", err, tt.Texts())
	}
	tt.Frame()
	if len(opened) != 2 || opened[1] != "https://search.bilibili.com/all?keyword=x" {
		t.Fatalf("the search link did not go to the browser: %q", opened)
	}
	if err := tt.Click("https://www.bilibili.com/video/BV1Lk0000009"); err != nil {
		t.Fatalf("video link: %v %q", err, tt.Texts())
	}
	waitUntil(t, a, tt, "the video link plays in the app", func() bool {
		return a.bili.player != nil && a.bili.player.video.BVID == "BV1Lk0000009"
	})
	if len(opened) != 2 {
		t.Fatalf("a video link went to the browser: %q", opened)
	}
}

// TA的作品 marks the video playing, and while it is out of sight a floating
// 正在播放 pill loads the pages before it and centres it.
func TestBiliWorksMarksAndLocatesPlaying(t *testing.T) {
	svc := &stubBiliService{loggedIn: true, account: bili.Account{MID: 1, Name: "测试号"}}
	svc.spaceProfileFn = func(_ context.Context, mid int64) (bili.SpaceProfile, error) {
		return bili.SpaceProfile{MID: mid, Name: "小火猫meme日记", Fans: 325000, Level: 6}, nil
	}
	mk := func(page int) ([]bili.Video, bool, bool, error) {
		var out []bili.Video
		base := (page - 1) * 25
		for i := 0; i < 25; i++ {
			n := base + i
			bvid := fmt.Sprintf("BV1page%02d%04d", page, i)
			if page == 2 && i == 5 {
				bvid = "BV1cm0000001" // the video playing, 30 rows down
			}
			out = append(out, bili.Video{AID: int64(n + 1), BVID: bvid,
				Title: fmt.Sprintf("作品 %d", n+1), Duration: 3 * time.Minute,
				PubDate: time.Now().Add(-time.Duration(n) * time.Hour),
				Stat:    bili.Stat{View: int64(100000 + n), Danmaku: int64(100 + n)}})
		}
		return out, page < 2, false, nil
	}
	svc.spaceVideosFn = func(_ context.Context, _ int64, page int, _, _ string) ([]bili.Video, bool, bool, error) {
		return mk(page)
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
	waitUntil(t, a, tt, "the first page of works", func() bool {
		return bp.works != nil && len(bp.works.videos.items) >= 25
	})
	tt.Frame()
	if !tt.HasText("正在播放") {
		t.Fatalf("the out-of-sight video has no 正在播放 pill: %q", tt.Texts())
	}
	if err := tt.Click("正在播放"); err != nil {
		t.Fatalf("click 正在播放: %v", err)
	}
	waitUntil(t, a, tt, "the pages before it load and it is found", func() bool {
		sp := bp.works
		return sp != nil && biliWorkAt(sp.videos.items, bp.video) >= 0 && !bp.worksSeek
	})
	tt.Frame()
	first, last := bp.works.videos.list.Visible()
	if at := biliWorkAt(bp.works.videos.items, bp.video); at < 0 || at < first || at > last {
		t.Fatalf("正在播放 left the list at rows %d–%d, want the playing video %d", first, last, at)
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
