package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/bili"
	"douyin/internal/dy"
)

func guardDouyinApp(t *testing.T) (*app, *ui.Tester, *sheet) {
	t.Helper()
	a, tt, sh := sheetSwipeTestApp(t)
	p := a.pages[0]
	second := &slot{v: dy.Video{ID: "guard-second", Author: "作者", AuthorID: "author-1"}}
	ready(t, second)
	p.list = append(p.list, second)
	return a, tt, sh
}

func guardBiliApp(t *testing.T) (*app, *ui.Tester, *biliPlayer) {
	t.Helper()
	a, tt := newBiliPlayingApp(t, &stubBiliService{})
	a.now = tt.Now
	a.playerShell = true
	bp := a.bili.player
	cur := bp.video.BVID
	bp.detail.Season = &bili.Season{
		Title: "手势测试合集",
		Episodes: []bili.SeasonEpisode{
			{AID: bp.video.AID, BVID: cur, CID: bp.video.CID, Title: "当前"},
			{AID: 999, BVID: "BV1guardNext1", CID: 999001, Title: "下一条", Duration: time.Minute},
		},
	}
	bp.drawerOpen, a.shell.comments, bp.drawerTab = true, true, biliDrawerTabComments
	tt.Frame()
	tt.Advance(sidebarSlideDuration)
	tt.Frame()
	return a, tt, bp
}

func sidebarRawSwipe(tt *ui.Tester, x, y float32) {
	tt.TouchDown(41, x, y)
	tt.Frame()
	// The first movement is mostly downward, then the finger turns sideways:
	// the sidebar still reads the gesture as horizontal, and the player must
	// not read it as an up/down step.
	tt.TouchMove(41, x-10, y+50)
	tt.Frame()
	tt.TouchMove(41, x-140, y+50)
	tt.Frame()
	tt.TouchUp(41, x-140, y+50)
	tt.Frame()
}

func sidebarFingerSwipe(tt *ui.Tester, x, y float32) {
	tt.TouchDown(41, x, y)
	tt.Frame()
	tt.UsePointer(ui.PointerTouch, 0.5)
	tt.Press(x, y)
	tt.Frame()
	tt.TouchMove(41, x-10, y+50)
	tt.Move(x-10, y+50)
	tt.Frame()
	tt.TouchMove(41, x-140, y+50)
	tt.Move(x-140, y+50)
	tt.Frame()
	tt.TouchUp(41, x-140, y+50)
	tt.Release(x-140, y+50)
	tt.UsePointer(ui.PointerMouse, 0)
	tt.Frame()
}

// A horizontal swipe in the right sidebar moves one tab, never the video
// behind it, even when the first few pixels drift vertically. A real finger
// also brings a synthetic pointer: it must not step the tab a second time.
func TestRightSidebarSwipeDoesNotStepVideos(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(*testing.T) string
	}{
		{"douyin raw", func(t *testing.T) string {
			a, tt, sh := guardDouyinApp(t)
			p := a.pages[0]
			sidebarRawSwipe(tt, sh.bodyRect.X+sh.bodyRect.W/2, sh.bodyRect.Y+sh.bodyRect.H/2)
			if p.idx != 0 || a.touch.on || a.touch.mode != touchIdle {
				return "video changed or stage took the gesture"
			}
			if sh.tab != sheetTabAuthor {
				return "raw swipe should move exactly from 评论 to TA的作品"
			}
			return ""
		}},
		{"douyin finger", func(t *testing.T) string {
			a, tt, sh := guardDouyinApp(t)
			p := a.pages[0]
			sidebarFingerSwipe(tt, sh.bodyRect.X+sh.bodyRect.W/2, sh.bodyRect.Y+sh.bodyRect.H/2)
			if p.idx != 0 || a.touch.on {
				return "video changed or stage took the finger"
			}
			if sh.tab != sheetTabAuthor {
				return "finger swipe should move exactly one tab"
			}
			return ""
		}},
		{"bili raw", func(t *testing.T) string {
			a, tt, bp := guardBiliApp(t)
			sidebarRawSwipe(tt, bp.drawerBody.X+bp.drawerBody.W/2, bp.drawerBody.Y+bp.drawerBody.H/2)
			if a.bili.player != bp || a.touch.on || a.touch.mode != touchIdle {
				return "video changed or stage took the gesture"
			}
			if bp.drawerTab != biliDrawerTabWorks {
				return "raw swipe should move exactly from 评论 to TA的作品"
			}
			return ""
		}},
		{"bili finger", func(t *testing.T) string {
			a, tt, bp := guardBiliApp(t)
			sidebarFingerSwipe(tt, bp.drawerBody.X+bp.drawerBody.W/2, bp.drawerBody.Y+bp.drawerBody.H/2)
			if a.bili.player != bp || a.touch.on {
				return "video changed or stage took the finger"
			}
			if bp.drawerTab != biliDrawerTabWorks {
				return "finger swipe should move exactly one tab"
			}
			return ""
		}},
		{"hongguo raw", func(t *testing.T) string {
			a, tt := newHGSwipeTestEnv(t)
			hp := a.hg.player
			sidebarRawSwipe(tt, hp.drawerBody.X+hp.drawerBody.W/2, hp.drawerBody.Y+hp.drawerBody.H/2)
			if hp.epIdx != 0 || a.touch.on || a.touch.mode != touchIdle {
				return "episode changed or stage took the gesture"
			}
			if hp.drawerTab != hgDrawerTabEpisodes {
				return "raw swipe should move exactly from 评论 to 选集"
			}
			return ""
		}},
		{"hongguo finger", func(t *testing.T) string {
			a, tt := newHGSwipeTestEnv(t)
			hp := a.hg.player
			sidebarFingerSwipe(tt, hp.drawerBody.X+hp.drawerBody.W/2, hp.drawerBody.Y+hp.drawerBody.H/2)
			if hp.epIdx != 0 || a.touch.on {
				return "episode changed or stage took the finger"
			}
			if hp.drawerTab != hgDrawerTabEpisodes {
				return "finger swipe should move exactly one tab"
			}
			return ""
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if msg := tc.run(t); msg != "" {
				t.Fatal(msg)
			}
		})
	}
}
