package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"douyin/internal/bili"
	"douyin/internal/dy"
)

func liveShellTester(a *app, d shellData) *ui.Tester {
	d.DrawAvatar = func(c *ui.Context, size float32) { ui.Box(c).Size(size, size).Radius(size / 2) }
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(ui.RGB(0, 0, 0)).Children(func() {
			a.shellStage(c, d, 1100, 760, 1, true)
		})
	}, 1100, 760)
	tt.Frame()
	return tt
}

// Clicking 互动 on a B站 live room's touch shell opens its chat drawer; it
// must not take the app down.
func TestBiliLiveTouchShellCommentOpensDrawer(t *testing.T) {
	svc := &stubBiliService{livePlayURLFn: func(_ context.Context, roomID int64, _ int) (bili.LivePlayback, error) {
		return bili.LivePlayback{RoomID: roomID, LiveStatus: 1, Quality: 10000, QualityLabel: "原画", URLs: []string{"https://live.example/a.flv"}}, nil
	}}
	a, tt, _ := newBiliTestApp(t, svc)
	a.playerShell = true
	a.switchMode(modeBili)
	a.biliOpenLive(bili.LiveRoom{RoomID: 7, Title: "深夜电台", UName: "主播"})
	waitUntil(t, a, tt, "live playing", func() bool {
		return a.bili.live != nil && a.bili.live.pl.vp != nil && !a.bili.live.loading
	})
	lp := a.bili.live
	lp.paused = true
	tt.Frame()
	if err := tt.Click("互动"); err != nil {
		t.Fatalf("click 互动 on the live rail: %v; %q", err, tt.Texts())
	}
	tt.Frame()
	tt.Frame()
	if !a.shell.comments || !lp.drawerOpen {
		t.Fatalf("互动 did not open the live chat drawer: comments=%v drawer=%v", a.shell.comments, lp.drawerOpen)
	}
	if _, ok := tt.Access("直播弹幕输入框"); !ok {
		t.Fatalf("the live chat drawer has no input: %q", tt.Texts())
	}
	if err := tt.Click("互动"); err != nil {
		t.Fatalf("second click on 互动: %v", err)
	}
	tt.Frame()
	if a.shell.comments || lp.drawerOpen {
		t.Fatal("second 互动 did not close the live chat drawer")
	}
}

// The bottom bar's volume slider follows a finger dragging it, as the left
// side's vertical slider does; ui.Slider alone only reads pointer presses.
func TestShellVolumeSliderDraggedByFinger(t *testing.T) {
	a := &app{posted: make(chan func(), 8)}
	vol := 0.2
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(40).Children(func() {
			a.shellVolumeSlider(c, shellData{Volume: vol, OnVolume: func(v float64) { vol = v }}, vol)
		})
	}, 300, 120)
	tt.Frame()
	r, ok := tt.Find("音量")
	if !ok || r.W != 140 {
		t.Fatalf("volume slider = %+v, %v", r, ok)
	}
	x0, track := r.X+6, r.W-12
	y := r.Y + r.H/2
	tt.TouchDown(1, x0+track*0.25, y)
	tt.Frame()
	tt.TouchMove(1, x0+track*0.8, y)
	tt.Frame()
	tt.TouchUp(1, x0+track*0.8, y)
	tt.Frame()
	if vol < 0.78 || vol > 0.82 {
		t.Fatalf("dragging the bar's volume slider to 80%% gave %v", vol)
	}
}

func TestDouyinLiveTouchShell(t *testing.T) {
	room := dy.Video{ID: "live:1", Desc: "房间标题", Author: "主播", Live: &dy.Live{RoomID: "1", WebRID: "777", Viewers: "1.2万"}}
	p := stub("推荐", 1)
	s := p.list[0]
	s.v = room
	a := withRoots(&app{pages: []*page{p}, posted: make(chan func(), 8), playerShell: true, volume: 0.8})
	a.liveChat = &liveRoomView{room: s.v.Live, status: "正在连接直播消息…", hidden: true}
	d := a.douyinShell(p, s)
	if !d.Live || !d.LikeReserved || d.LiveViewers != "1.2万 人在看" || d.OnReload == nil || !d.HasDanmaku {
		t.Fatalf("live shell data = %+v", d)
	}
	if d.DanmakuText != &a.liveChat.draft || d.DanmakuBox != &a.liveChat.shellInput || d.OnComment == nil || d.OnDanmakuSend == nil {
		t.Fatal("live danmaku field is not bound to the live chat")
	}
	if len(d.Qualities) == 0 || d.Qualities[0].Label != "智能" || len(d.Subtitles) < 2 {
		t.Fatalf("live quality/subtitle choices = %+v / %+v", d.Qualities, d.Subtitles)
	}
	tt := liveShellTester(a, d)
	shot(t, tt, "dy-live-shell.png")
	for _, want := range []string{"主播", "房间标题", "复位", "1.2万 人在看", "弹幕", "弹幕内容", "智能", "字幕", "全屏", "点赞", "互动", "转发", "更多"} {
		if !tt.HasText(want) {
			t.Fatalf("抖音 live shell lacks %q: %q", want, tt.Texts())
		}
	}
	if _, ok := tt.Access("点赞（暂未开放）"); !ok {
		t.Fatalf("the reserved like place is missing: %q", tt.Texts())
	}
	for _, unwanted := range []string{"收藏", "倍速", "00:00 / 00:00"} {
		if tt.HasText(unwanted) {
			t.Fatalf("抖音 live shell shows video-only %q: %q", unwanted, tt.Texts())
		}
	}
}

func TestBiliLiveTouchShell(t *testing.T) {
	a := &app{posted: make(chan func(), 8), playerShell: true, volume: 0.8}
	lp := &biliLivePlayer{
		room:        bili.LiveRoom{RoomID: 123, UID: 9, UName: "主播", Title: "房间标题", AreaName: "游戏"},
		watchedShow: "1.2万人看过",
		pb: bili.LivePlayback{Quality: 10000, QualityLabel: "原画", AcceptQualities: []bili.LiveQuality{
			{QN: 10000, Label: "原画"}, {QN: 400, Label: "蓝光"},
		}},
	}
	d := a.biliLiveShell(lp)
	if !d.Live || !d.LikeReserved || d.LiveViewers != "1.2万人看过" || d.OnReload == nil || !d.HasDanmaku {
		t.Fatalf("bili live shell data = %+v", d)
	}
	if d.Author != "主播" || d.Desc != "房间标题" || d.Date != "游戏" || len(d.Qualities) != 2 || len(d.Subtitles) != 2 {
		t.Fatalf("bili live shell data = %+v", d)
	}
	tt := liveShellTester(a, d)
	shot(t, tt, "bili-live-shell.png")
	for _, want := range []string{"主播", "房间标题", "游戏", "复位", "1.2万人看过", "弹幕", "弹幕内容", "原画", "字幕", "全屏", "点赞", "互动", "转发", "更多"} {
		if !tt.HasText(want) {
			t.Fatalf("B站 live shell lacks %q: %q", want, tt.Texts())
		}
	}
	if _, ok := tt.Access("点赞（暂未开放）"); !ok {
		t.Fatalf("the reserved like place is missing: %q", tt.Texts())
	}
	for _, unwanted := range []string{"收藏", "倍速", "00:00 / 00:00"} {
		if tt.HasText(unwanted) {
			t.Fatalf("B站 live shell shows video-only %q: %q", unwanted, tt.Texts())
		}
	}
}
