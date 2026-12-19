package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/dy"
	"douyin/internal/hg"
)

// The tabs lead with 评论 in every right-hand sidebar, as a phone's do.
func TestRightSidebarTabsLeadWithComments(t *testing.T) {
	// 抖音: 评论, then the author's videos, the collection and related videos.
	if got := sheetTabOrder[0]; got != sheetTabComments {
		t.Fatalf("抖音's tabs lead with %v, want 评论", got)
	}
	want := []sheetTab{sheetTabComments, sheetTabAuthor, sheetTabMix, sheetTabRelated}
	if len(sheetTabOrder) != len(want) {
		t.Fatalf("抖音's tab order = %v, want %v", sheetTabOrder, want)
	}
	for i := range want {
		if sheetTabOrder[i] != want[i] {
			t.Fatalf("抖音's tab order = %v, want %v", sheetTabOrder, want)
		}
	}

	// 红果: 评论, 选集, 简介 and 弹幕, and a player's drawer opens on 评论.
	if hgDrawerTabOrder[0] != hgDrawerTabComments {
		t.Fatalf("红果's tabs lead with %d, want 评论", hgDrawerTabOrder[0])
	}
	if len(hgDrawerTabOrder) != 4 || hgDrawerTabOrder[1] != hgDrawerTabEpisodes || hgDrawerTabOrder[2] != hgDrawerTabInfo || hgDrawerTabOrder[3] != hgDrawerTabDanmaku {
		t.Fatalf("红果's tab order = %v, want 评论/选集/简介/弹幕", hgDrawerTabOrder)
	}
	a, tt, _, _ := newHGPlayerTestEnv(t, &playerStubHGService{}, time.Minute)
	a.switchMode(modeHongguo)
	a.hgOpenPlayer(hg.Series{ID: "tab-order", Title: "顺序测试", EpisodeCount: 2}, []hg.Episode{{ID: "tab-1", Index: 1}, {ID: "tab-2", Index: 2}}, 0)
	if hp := a.hg.player; hp == nil || hp.drawerTab != hgDrawerTabComments {
		t.Fatalf("红果's player opens on tab %v, want 评论", hp)
	}
	tt.Frame()

	// B站: 评论 first in the drawer's row, before the other tabs.
	a2, tt2 := newBiliPlayingApp(t, &stubBiliService{})
	bp := a2.bili.player
	bp.paused = true
	bp.drawerOpen = true
	tt2.Advance(sidebarSlideDuration)
	tt2.Frame()
	if len(bp.tabOrder) == 0 || bp.tabOrder[0] != biliDrawerTabComments {
		t.Fatalf("B站's drawer row = %v, want 评论 first", bp.tabOrder)
	}
	if bp.drawerTab != biliDrawerTabComments {
		t.Fatalf("B站's player opens on tab %d, want 评论", bp.drawerTab)
	}
}

func sheetSwipeTestApp(t *testing.T) (*app, *ui.Tester, *sheet) {
	t.Helper()
	p := stub("推荐", 1)
	s := p.list[0]
	s.v = dy.Video{ID: "swipe-video", Author: "作者", AuthorID: "author-1", Comments: 2}
	ready(t, s)
	comments := &sheet{
		total: 2, done: true, v: s.v,
		items: []dy.Comment{
			{ID: "c1", Author: "甲", Text: "评论页第一条"},
			{ID: "c2", Author: "乙", Text: "评论页第二条"},
		},
	}
	a := withRoots(&app{pages: []*page{p}, posted: make(chan func(), 64)})
	a.sheet = comments
	tt := newTesterSized(a, 1100, 760)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	return a, tt, comments
}

// A sideways drag inside 抖音's tab page, not on its tab row, moves to the
// next tab with the pages sliding across the panel; a drag back returns to
// 评论, and one more puts the sidebar away. A drag mostly up or down is no
// tab swipe.
func TestDouyinSidebarSwipeMovesTabsAndClosesFromComments(t *testing.T) {
	a, tt, sh := sheetSwipeTestApp(t)
	if sh.bodyRect.W <= 0 || sh.bodyRect.H <= 0 {
		t.Fatalf("the tab page has no area: %+v", sh.bodyRect)
	}
	x, y := sh.bodyRect.X+sh.bodyRect.W/2, sh.bodyRect.Y+sh.bodyRect.H/2
	if _, ok := tt.Find("评论页第一条"); !ok {
		t.Fatalf("comments not drawn: %q", tt.Texts())
	}
	tt.Press(x, y)
	tt.Move(x-140, y)
	tt.Release(x-140, y)
	tt.Frame()
	if sh.tab != sheetTabAuthor || sh.slideDir != 1 {
		t.Fatalf("swipe left from 评论: tab %d, direction %d; want TA的作品, +1", sh.tab, sh.slideDir)
	}
	dur := sidebarSlideDuration
	tt.Advance(dur / 2)
	midNew, okNew := tt.Find("还没有作品")
	if !okNew {
		t.Fatalf("half way, the arriving page should be sliding in: %q", tt.Texts())
	}
	tt.Advance(dur)
	doneNew, ok := tt.Find("还没有作品")
	if !ok {
		t.Fatal("settled TA的作品 page is missing")
	}
	if midNew.X <= doneNew.X+20 {
		t.Fatalf("the arriving page jumped into place: half way %v, settled %v", midNew, doneNew)
	}

	// A mostly vertical drag in the page leaves the tab alone.
	tt.Press(x, y)
	tt.Move(x-15, y+140)
	tt.Release(x-15, y+140)
	tt.Frame()
	if sh.tab != sheetTabAuthor {
		t.Fatalf("vertical drag switched to tab %d", sh.tab)
	}

	// Swiping right goes back to the previous tab, here 评论, sliding it in
	// from the left; the direction says so.
	tt.Press(x, y)
	tt.Move(x+140, y)
	tt.Release(x+140, y)
	tt.Frame()
	if sh.tab != sheetTabComments || sh.slideDir != -1 {
		t.Fatalf("swipe right from TA的作品: tab %d, direction %d; want 评论, -1", sh.tab, sh.slideDir)
	}
	tt.Advance(dur / 2)
	backMid, ok := tt.Find("评论页第一条")
	tt.Advance(dur)
	backDone, okDone := tt.Find("评论页第一条")
	if !ok || !okDone {
		t.Fatalf("comments did not slide back in: %q", tt.Texts())
	}
	if backMid.X >= backDone.X-20 {
		t.Fatalf("comments jumped back instead of sliding in from the left: half way %v, settled %v", backMid, backDone)
	}

	// At the first tab 评论, a right swipe puts the sidebar away.
	if a.sheet != sh {
		t.Fatal("the sidebar is not open on 评论")
	}
	tt.Press(x, y)
	tt.Move(x+140, y)
	tt.Release(x+140, y)
	tt.Frame()
	if a.sheet != nil {
		t.Fatalf("swipe right from 评论 left the sidebar open: tab %d", sh.tab)
	}
}

func (a *app) newBiliDrawerTestTester(t *testing.T, svc *stubBiliService) (*ui.Tester, *biliPlayer) {
	t.Helper()
	a.bili.player.paused, a.bili.player.drawerOpen = true, true
	a.bili.player.drawerTab = biliDrawerTabComments
	tt := newTesterSized(a, 1100, 760)
	tt.Frame()
	tt.Advance(sidebarSlideDuration)
	tt.Frame()
	return tt, a.bili.player
}

// B站: a drag inside the tab page moves along its tabs, a finger's swipe
// does the same, and a drag on the tab row itself no longer changes tabs.
// From 评论 a right swipe closes the drawer.
func TestBiliSidebarSwipeMovesTabsAndClosesFromComments(t *testing.T) {
	a, _ := newBiliPlayingApp(t, &stubBiliService{})
	tt, bp := a.newBiliDrawerTestTester(t, nil)
	if bp.drawerBody.W <= 0 || bp.drawerBody.H <= 0 {
		t.Fatalf("the B站 tab page has no area: %+v", bp.drawerBody)
	}
	// The first tab is 评论, the next in this video's row is 相关推荐.
	if len(bp.tabOrder) < 2 || bp.tabOrder[0] != biliDrawerTabComments {
		t.Fatalf("B站 tab row = %v, want 评论 first", bp.tabOrder)
	}
	next := bp.tabOrder[1]
	x, y := bp.drawerBody.X+bp.drawerBody.W/2, bp.drawerBody.Y+bp.drawerBody.H/2

	// The tab row is not the page: dragging across it leaves the tab as it is.
	rowX, rowY := bp.drawerBody.X+40, bp.drawerBody.Y-20
	tt.Press(rowX, rowY)
	tt.Move(rowX-140, rowY)
	tt.Release(rowX-140, rowY)
	tt.Frame()
	if bp.drawerTab != biliDrawerTabComments {
		t.Fatalf("swiping the tab row switched to %d, want the old row swipe gone", bp.drawerTab)
	}

	// Mouse drag left inside the page: the next tab arrives from the right.
	if _, ok := tt.Find("暂无评论"); !ok {
		t.Fatalf("B站 comments page not drawn: %q", tt.Texts())
	}
	tt.Press(x, y)
	tt.Move(x-140, y)
	tt.Release(x-140, y)
	tt.Frame()
	if bp.drawerTab != next || bp.drawerTabDir != 1 || !bp.drawerOpen {
		t.Fatalf("B站 swipe left inside 评论: tab %d, direction %d, open %v; want %d, +1, true", bp.drawerTab, bp.drawerTabDir, bp.drawerOpen, next)
	}
	tt.Advance(sidebarSlideDuration / 2)
	newLabel := "暂无相关推荐"
	midNew, okNew := tt.Find(newLabel)
	tt.Advance(sidebarSlideDuration)
	doneNew, okDone := tt.Find(newLabel)
	if !okNew || !okDone {
		t.Fatalf("B站 pages missing while sliding: newHalf=%v settled=%v texts=%q", okNew, okDone, tt.Texts())
	}
	if midNew.X <= doneNew.X+20 {
		t.Fatalf("B站's arriving page jumped into place: half way %v, settled %v", midNew, doneNew)
	}

	// A finger's touch drag right goes back to the tab on the left.
	tt.TouchDown(7, x, y)
	tt.Frame()
	tt.TouchMove(7, x+140, y)
	tt.Frame()
	tt.TouchUp(7, x+140, y)
	tt.Frame()
	if bp.drawerTab != biliDrawerTabComments || bp.drawerTabDir != -1 || !bp.drawerOpen {
		t.Fatalf("B站 finger swipe right: tab %d, direction %d, open %v; want 评论, -1, true", bp.drawerTab, bp.drawerTabDir, bp.drawerOpen)
	}
	tt.Advance(sidebarSlideDuration)

	// One more right swipe from 评论, the first tab, closes the drawer.
	tt.TouchDown(8, x, y)
	tt.Frame()
	tt.TouchMove(8, x+140, y)
	tt.Frame()
	tt.TouchUp(8, x+140, y)
	tt.Frame()
	if bp.drawerOpen {
		t.Fatalf("B站 swipe right from 评论 left the drawer open on tab %d", bp.drawerTab)
	}
}

func newHGSwipeTestEnv(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	const duration = 2 * time.Minute
	svc := &playerStubHGService{
		resolveFn: func(_ context.Context, epID string) (hg.Playback, error) {
			return hg.Playback{
				EpisodeID: epID, Duration: duration, ExpiresAt: time.Now().Add(10 * time.Minute),
				Streams: []hg.Stream{{Definition: "720p", Codec: "h264", URL: "https://cdn.example/" + epID + ".mp4", Height: 720}},
			}, nil
		},
		epCommentsFn: func(_ context.Context, _, _, _ string) (hg.CommentPage, error) {
			return hg.CommentPage{Total: 2, Items: []hg.Comment{{ID: "hg-c1", Author: "观众甲", Text: "红果评论第一条"}, {ID: "hg-c2", Author: "观众乙", Text: "红果评论第二条"}}}, nil
		},
	}
	a, tt, _, _ := newHGPlayerTestEnv(t, svc, duration)
	a.switchMode(modeHongguo)
	a.hgOpenPlayer(hg.Series{ID: "hg-swipe", Title: "滑动测试剧", EpisodeCount: 2}, []hg.Episode{
		{ID: "hg-ep1", Index: 1, Duration: duration},
		{ID: "hg-ep2", Index: 2, Duration: duration},
	}, 0)
	waitUntil(t, a, tt, "hg playing", func() bool {
		return a.hg.player != nil && a.hg.player.pl.vp != nil && !a.hg.player.loading
	})
	hp := a.hg.player
	hp.drawerOpen, hp.drawerTab = true, hgDrawerTabComments
	tt.Frame()
	tt.Advance(sidebarSlideDuration)
	tt.Frame()
	return a, tt
}

// 红果: dragging inside the page slides through its tabs; from 评论 a touch
// drag right closes the drawer.
func TestHongguoSidebarSwipeMovesTabsAndClosesFromComments(t *testing.T) {
	a, tt := newHGSwipeTestEnv(t)
	hp := a.hg.player
	if hp.drawerBody.W <= 0 || hp.drawerBody.H <= 0 {
		t.Fatalf("红果's tab page has no area: %+v", hp.drawerBody)
	}
	x, y := hp.drawerBody.X+hp.drawerBody.W/2, hp.drawerBody.Y+hp.drawerBody.H/2
	if _, ok := tt.Find("红果评论第一条"); !ok {
		t.Fatalf("红果 comments not drawn: %q", tt.Texts())
	}

	tt.Press(x, y)
	tt.Move(x-140, y)
	tt.Release(x-140, y)
	tt.Frame()
	if hp.drawerTab != hgDrawerTabEpisodes || hp.drawerTabDir != 1 || !hp.drawerOpen {
		t.Fatalf("红果 swipe left inside 评论: tab %d, direction %d, open %v; want 选集, +1, true", hp.drawerTab, hp.drawerTabDir, hp.drawerOpen)
	}
	tt.Advance(sidebarSlideDuration / 2)
	midNew, okNew := tt.Find("第1集")
	tt.Advance(sidebarSlideDuration)
	doneNew, okDone := tt.Find("第1集")
	if !okNew || !okDone {
		t.Fatalf("红果 pages missing while sliding: newHalf=%v settled=%v texts=%q", okNew, okDone, tt.Texts())
	}
	if midNew.X <= doneNew.X+20 {
		t.Fatalf("红果's arriving 选集 page jumped into place: half way %v, settled %v", midNew, doneNew)
	}

	// A finger's touch drag right from 选集 returns to 评论.
	tt.TouchDown(9, x, y)
	tt.Frame()
	tt.TouchMove(9, x+140, y)
	tt.Frame()
	tt.TouchUp(9, x+140, y)
	tt.Frame()
	if hp.drawerTab != hgDrawerTabComments || hp.drawerTabDir != -1 || !hp.drawerOpen {
		t.Fatalf("红果 finger swipe right: tab %d, direction %d, open %v; want 评论, -1, true", hp.drawerTab, hp.drawerTabDir, hp.drawerOpen)
	}
	tt.Advance(sidebarSlideDuration)

	// At 评论, one more right swipe puts the drawer away.
	tt.TouchDown(10, x, y)
	tt.Frame()
	tt.TouchMove(10, x+140, y)
	tt.Frame()
	tt.TouchUp(10, x+140, y)
	tt.Frame()
	if hp.drawerOpen {
		t.Fatalf("红果 swipe right from 评论 left the drawer open on tab %d", hp.drawerTab)
	}
}

// 直播's interaction panel has no tabs to move through: a right swipe on the
// chat puts it away, as its close button does, while a left or vertical drag
// leaves it showing.
func TestDouyinLiveChatRightSwipeCloses(t *testing.T) {
	p := stub("直播", 1)
	s := p.list[0]
	s.v.Live = &dy.Live{WebRID: "123", Viewers: "19"}
	a := withRoots(&app{pages: []*page{p}})
	chat := &liveRoomView{room: s.v.Live, started: time.Now(), status: "直播中"}
	a.liveChat = chat
	tt := newTester(a)
	tt.Frame()
	if chat.drawerBody.W <= 0 || chat.drawerBody.H <= 0 {
		t.Fatalf("抖音 live interaction panel has no area: %+v", chat.drawerBody)
	}
	x, y := chat.drawerBody.X+chat.drawerBody.W/2, chat.drawerBody.Y+chat.drawerBody.H/2
	// Swiping left has no previous page to go to: it stays open.
	tt.Press(x, y)
	tt.Move(x-140, y)
	tt.Release(x-140, y)
	tt.Frame()
	if chat.hidden {
		t.Fatal("left swipe closed 抖音's live chat")
	}
	// A right swipe from the interaction panel puts it away.
	tt.Press(x, y)
	tt.Move(x+140, y)
	tt.Release(x+140, y)
	tt.Frame()
	if !chat.hidden {
		t.Fatal("right swipe did not put 抖音's live chat away")
	}

	// A finger's right swipe does the same.
	chat.hidden = false
	tt.Frame()
	tt.TouchDown(11, x, y)
	tt.Frame()
	tt.TouchMove(11, x+140, y)
	tt.Frame()
	tt.TouchUp(11, x+140, y)
	tt.Frame()
	if !chat.hidden {
		t.Fatal("finger's right swipe did not put 抖音's live chat away")
	}
}

func TestBiliLiveChatRightSwipeCloses(t *testing.T) {
	for _, shell := range []bool{false, true} {
		t.Run(map[bool]string{false: "window", true: "touch-shell"}[shell], func(t *testing.T) {
			a, tt := newBiliLiveAnimApp(t)
			lp := a.bili.live
			lp.paused = true
			lp.drawerOpen = true
			if shell {
				a.playerShell = true
				a.shell.comments = true
			}
			tt.Frame()
			tt.Advance(sidebarSlideDuration)
			tt.Frame()
			if lp.drawerBody.W <= 0 || lp.drawerBody.H <= 0 {
				t.Fatalf("B站 live chat panel has no area: %+v", lp.drawerBody)
			}
			x, y := lp.drawerBody.X+lp.drawerBody.W/2, lp.drawerBody.Y+lp.drawerBody.H/2

			// Swiping left has no tab to advance to: the chat stays.
			tt.Press(x, y)
			tt.Move(x-140, y)
			tt.Release(x-140, y)
			tt.Frame()
			if !lp.drawerOpen {
				t.Fatal("left swipe closed B站 live's chat drawer")
			}

			// A right swipe puts the chat away while the live picture stays.
			tt.Press(x, y)
			tt.Move(x+140, y)
			tt.Release(x+140, y)
			tt.Frame()
			if lp.drawerOpen || !a.biliLivePlaying() {
				t.Fatalf("right swipe: drawerOpen %v, live playing %v; want closed, playing", lp.drawerOpen, a.biliLivePlaying())
			}

			// A finger's right swipe does the same.
			lp.drawerOpen = true
			if shell {
				a.shell.comments = true
			}
			tt.Frame()
			tt.Advance(sidebarSlideDuration)
			tt.Frame()
			tt.TouchDown(12, x, y)
			tt.Frame()
			tt.TouchMove(12, x+140, y)
			tt.Frame()
			tt.TouchUp(12, x+140, y)
			tt.Frame()
			if lp.drawerOpen || !a.biliLivePlaying() {
				t.Fatalf("finger's right swipe: drawerOpen %v, live playing %v; want closed, playing", lp.drawerOpen, a.biliLivePlaying())
			}
		})
	}
}
