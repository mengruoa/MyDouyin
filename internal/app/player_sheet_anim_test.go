package app

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/bili"
	"douyin/internal/hg"
)

// The side panels of B站, 红果 and B站直播 slide in and out with the same
// motion as 抖音's comments, and the video beside them keeps step: the stage
// narrows or widens on the way instead of jumping to its new size.
func TestBiliSidePanelSlidesWithStage(t *testing.T) {
	for _, theater := range []bool{false, true} {
		t.Run(fmt.Sprintf("theater=%v", theater), func(t *testing.T) {
			a, tt := newBiliPlayingApp(t, &stubBiliService{})
			a.theater = theater
			bp := a.bili.player
			bp.paused, bp.drawerOpen = true, false
			tt.Frame()
			tt.Advance(600 * time.Millisecond)
			closedStage, ok := tt.Find("720P")
			if !ok || closedStage.W == 0 {
				t.Fatalf("closed: no 720P in the stage bar: %q", tt.Texts())
			}

			bp.drawerOpen = true
			tt.Frame()
			startStage, ok := tt.Find("720P")
			if !ok {
				t.Fatalf("opened: no 720P in the stage bar: %q", tt.Texts())
			}
			tt.Advance(videoSheetMotion.Duration / 2)
			midStage, ok := tt.Find("720P")
			if !ok {
				t.Fatal("mid-open: the stage bar went away")
			}
			drawerMid, ok := tt.Find("收起侧栏")
			if !ok {
				t.Fatal("mid-open: the drawer did not come in")
			}
			tt.Advance(videoSheetMotion.Duration)
			settledStage, _ := tt.Find("720P")
			drawerSettled, ok := tt.Find("收起侧栏")
			if !ok {
				t.Fatal("settled: the drawer is not there")
			}
			if startStage.X <= settledStage.X+40 {
				t.Fatalf("the stage bar did not move with the drawer: start %v, settled %v", startStage, settledStage)
			}
			if !(midStage.X < startStage.X-8 && midStage.X > settledStage.X+8) {
				t.Fatalf("the video jumped to its narrower stage instead of resizing: start %v, half way %v, settled %v", startStage, midStage, settledStage)
			}
			if drawerMid.X <= drawerSettled.X+24 {
				t.Fatalf("the drawer popped into place instead of sliding in: half way %v, settled %v", drawerMid, drawerSettled)
			}

			bp.drawerOpen = false
			tt.Frame()
			closeStart, ok := tt.Find("720P")
			if !ok {
				t.Fatalf("closing: no 720P in the stage bar: %q", tt.Texts())
			}
			tt.Advance(videoSheetMotion.Duration / 2)
			closeMid, ok := tt.Find("720P")
			if !ok {
				t.Fatal("mid-close: the stage bar went away")
			}
			tt.Advance(videoSheetMotion.Duration)
			closedAgain, _ := tt.Find("720P")
			if !(closeMid.X > closeStart.X+8 && closeMid.X < closedAgain.X-8) {
				t.Fatalf("the video jumped back to its wide stage instead of growing: start %v, half way %v, settled %v", closeStart, closeMid, closedAgain)
			}
			if math.Abs(float64(closedAgain.X-closedStage.X)) > 0.6 {
				t.Fatalf("the stage bar settled at %v, want its closed place %v", closedAgain, closedStage)
			}
		})
	}
}

// 红果's drawer and stage move together in a window and in 网页全屏.
func TestHongguoDrawerSlidesWithStage(t *testing.T) {
	for _, theater := range []bool{false, true} {
		t.Run(fmt.Sprintf("theater=%v", theater), func(t *testing.T) {
			const duration = 2 * time.Minute
			svc := &playerStubHGService{resolveFn: func(_ context.Context, epID string) (hg.Playback, error) {
				return hg.Playback{
					EpisodeID: epID, Duration: duration, ExpiresAt: time.Now().Add(10 * time.Minute),
					Streams: []hg.Stream{{Definition: "720p", Codec: "h264", URL: "https://cdn.example/" + epID + ".mp4", Height: 720}},
				}, nil
			}}
			a, tt, _, _ := newHGPlayerTestEnv(t, svc, duration)
			a.switchMode(modeHongguo)
			a.hgOpenPlayer(hg.Series{ID: "anim-series", Title: "动画测试剧", EpisodeCount: 2}, []hg.Episode{
				{ID: "anim-1", Index: 1, Duration: duration},
				{ID: "anim-2", Index: 2, Duration: duration},
			}, 0)
			waitUntil(t, a, tt, "hg playing", func() bool {
				return a.hg.player != nil && a.hg.player.pl.vp != nil && !a.hg.player.loading
			})
			hp := a.hg.player
			a.theater = theater
			hp.drawerOpen = false
			tt.Frame()
			tt.Advance(600 * time.Millisecond)
			closedStage, ok := tt.Find("倍速")
			if !ok || closedStage.W == 0 {
				t.Fatalf("closed: no 倍速 in the stage bar: %q", tt.Texts())
			}

			hp.drawerOpen = true
			tt.Frame()
			startStage, ok := tt.Find("倍速")
			if !ok {
				t.Fatalf("opened: no 倍速 in the stage bar: %q", tt.Texts())
			}
			tt.Advance(videoSheetMotion.Duration / 2)
			midStage, ok := tt.Find("倍速")
			if !ok {
				t.Fatal("mid-open: the stage bar went away")
			}
			drawerMid, ok := tt.Find("收起选集")
			if !ok {
				t.Fatal("mid-open: the drawer did not come in")
			}
			tt.Advance(videoSheetMotion.Duration)
			settledStage, _ := tt.Find("倍速")
			drawerSettled, ok := tt.Find("收起选集")
			if !ok {
				t.Fatal("settled: the drawer is not there")
			}
			if startStage.X <= settledStage.X+40 {
				t.Fatalf("the stage bar did not move with the drawer: start %v, settled %v", startStage, settledStage)
			}
			if !(midStage.X < startStage.X-8 && midStage.X > settledStage.X+8) {
				t.Fatalf("the video jumped to its narrower stage instead of resizing: start %v, half way %v, settled %v", startStage, midStage, settledStage)
			}
			if drawerMid.X <= drawerSettled.X+24 {
				t.Fatalf("the drawer popped into place instead of sliding in: half way %v, settled %v", drawerMid, drawerSettled)
			}

			hp.drawerOpen = false
			tt.Frame()
			closeStart, ok := tt.Find("倍速")
			if !ok {
				t.Fatalf("closing: no 倍速 in the stage bar: %q", tt.Texts())
			}
			tt.Advance(videoSheetMotion.Duration / 2)
			closeMid, ok := tt.Find("倍速")
			if !ok {
				t.Fatal("mid-close: the stage bar went away")
			}
			tt.Advance(videoSheetMotion.Duration)
			closedAgain, _ := tt.Find("倍速")
			if !(closeMid.X > closeStart.X+8 && closeMid.X < closedAgain.X-8) {
				t.Fatalf("the video jumped back to its wide stage instead of growing: start %v, half way %v, settled %v", closeStart, closeMid, closedAgain)
			}
			if math.Abs(float64(closedAgain.X-closedStage.X)) > 0.6 {
				t.Fatalf("the stage bar settled at %v, want its closed place %v", closedAgain, closedStage)
			}
		})
	}
}

func newBiliLiveAnimApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	svc := &stubBiliService{livePlayURLFn: func(_ context.Context, roomID int64, _ int) (bili.LivePlayback, error) {
		return bili.LivePlayback{RoomID: roomID, LiveStatus: 1, Quality: 10000, QualityLabel: "原画", URLs: []string{"https://live.example/a.flv"}}, nil
	}}
	a, tt, _ := newBiliTestApp(t, svc)
	a.switchMode(modeBili)
	a.biliOpenLive(bili.LiveRoom{RoomID: 7, Title: "深夜电台", UName: "主播"})
	waitUntil(t, a, tt, "live playing", func() bool {
		return a.bili.live != nil && a.bili.live.pl.vp != nil && !a.bili.live.loading
	})
	return a, tt
}

// B站直播's chat drawer slides in beside the picture, which narrows with it,
// in a window and in 网页全屏.
func TestBiliLiveChatDrawerSlidesWithStage(t *testing.T) {
	for _, theater := range []bool{false, true} {
		t.Run(fmt.Sprintf("theater=%v", theater), func(t *testing.T) {
			a, tt := newBiliLiveAnimApp(t)
			lp := a.bili.live
			lp.paused, a.theater, lp.drawerOpen = true, theater, false
			tt.Frame()
			tt.Advance(600 * time.Millisecond)
			closedStage, ok := tt.Find("原画")
			if !ok || closedStage.W == 0 {
				t.Fatalf("closed: no 原画 in the live bar: %q", tt.Texts())
			}

			lp.drawerOpen = true
			tt.Frame()
			startStage, ok := tt.Find("原画")
			if !ok {
				t.Fatalf("opened: no 原画 in the live bar: %q", tt.Texts())
			}
			tt.Advance(videoSheetMotion.Duration / 2)
			midStage, ok := tt.Find("原画")
			if !ok {
				t.Fatal("mid-open: the live bar went away")
			}
			drawerMid, ok := tt.Access("直播弹幕输入框")
			if !ok {
				t.Fatal("mid-open: the chat drawer did not come in")
			}
			tt.Advance(videoSheetMotion.Duration)
			settledStage, _ := tt.Find("原画")
			drawerSettled, ok := tt.Access("直播弹幕输入框")
			if !ok {
				t.Fatal("settled: the chat drawer is not there")
			}
			if startStage.X <= settledStage.X+40 {
				t.Fatalf("the live bar did not move with the chat drawer: start %v, settled %v", startStage, settledStage)
			}
			if !(midStage.X < startStage.X-8 && midStage.X > settledStage.X+8) {
				t.Fatalf("the live picture jumped to its narrower stage instead of resizing: start %v, half way %v, settled %v", startStage, midStage, settledStage)
			}
			if drawerMid.Bounds.X <= drawerSettled.Bounds.X+24 {
				t.Fatalf("the chat drawer popped into place instead of sliding in: half way %v, settled %v", drawerMid.Bounds, drawerSettled.Bounds)
			}

			lp.drawerOpen = false
			tt.Frame()
			closeStart, ok := tt.Find("原画")
			if !ok {
				t.Fatalf("closing: no 原画 in the live bar: %q", tt.Texts())
			}
			tt.Advance(videoSheetMotion.Duration / 2)
			closeMid, ok := tt.Find("原画")
			if !ok {
				t.Fatal("mid-close: the live bar went away")
			}
			tt.Advance(videoSheetMotion.Duration)
			closedAgain, _ := tt.Find("原画")
			if !(closeMid.X > closeStart.X+8 && closeMid.X < closedAgain.X-8) {
				t.Fatalf("the live picture jumped back to its wide stage instead of growing: start %v, half way %v, settled %v", closeStart, closeMid, closedAgain)
			}
		})
	}
}
