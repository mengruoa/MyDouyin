package app

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"douyin/internal/bili"
	"douyin/internal/dy"
)

// A Bilibili PGC work shows the current episode as a card beside its title,
// keeps the uploader avatar and TA的作品 tab out of the player, and draws its
// score with a star icon rather than the word 评分 in the introduction.
func TestTouchBiliPGCEpisodeCardAndFilmSidebar(t *testing.T) {
	svc := &stubBiliService{}
	a, tt, _ := newPGCResumeApp(t, svc)
	season := pgcTestSeason()
	season.Score = "9.7"
	svc.pgcDetailFn = func(_ context.Context, _, _ int64) (bili.PGCSeason, error) { return season, nil }
	a.now = tt.Now
	a.playerShell = true
	a.biliOpenPGC(47836, 1001, "测试番剧", "")
	waitUntil(t, a, tt, "PGC loaded", func() bool {
		return a.bili.player != nil && a.bili.player.pgc != nil && a.bili.player.pgc.Score == "9.7"
	})
	tt.Frame()
	bp := a.bili.player
	d := a.biliShell(bp)
	if d.TitleTag != "第1话" {
		t.Fatalf("title card = %q, want the current episode 第1话", d.TitleTag)
	}
	if d.Rating != "9.7" || strings.Contains(d.Desc, "评分") {
		t.Fatalf("rating = %q, desc = %q; want the score as an icon", d.Rating, d.Desc)
	}
	if !d.HideAvatar {
		t.Fatal("a PGC work should hide the uploader avatar placeholder")
	}
	if _, ok := tt.Find("第1话"); !ok {
		t.Fatalf("the current episode card is not drawn beside the title: %q", tt.Texts())
	}
	if _, ok := tt.Access("作者"); ok {
		t.Fatalf("the PGC touch player still draws an author avatar placeholder: %q", tt.Texts())
	}
	if !tt.HasText("评分 9.7") {
		t.Fatalf("the star rating is not exposed in the introduction: %q", tt.Texts())
	}
	bp.pgcEpIdx = 1
	if got := a.biliShell(bp).TitleTag; got != "第2话" {
		t.Fatalf("after changing episode the title card = %q, want 第2话", got)
	}
	bp.pgcEpIdx = 0

	// Opening the sidebar on a PGC work has no TA的作品 tab, and asking for
	// that tab falls back to 评论.
	bp.drawerOpen, a.shell.comments, bp.drawerTab = true, true, biliDrawerTabComments
	tt.Frame()
	if slices.Contains(bp.tabOrder, biliDrawerTabWorks) {
		t.Fatalf("PGC sidebar tabs = %v, should not include TA的作品", bp.tabOrder)
	}
	if _, ok := tt.Find("TA的作品"); ok {
		t.Fatalf("PGC sidebar still draws TA的作品: %q", tt.Texts())
	}
	bp.drawerTab = biliDrawerTabWorks
	tt.Frame()
	if bp.drawerTab == biliDrawerTabWorks {
		t.Fatal("PGC sidebar stayed on the removed TA的作品 tab")
	}
}

// An open Bilibili sidebar stays open, on the same tab, when a vertical step
// replaces the video within a collection; leaving the player and opening a
// later video starts with the sidebar closed.
func TestTouchBiliSidebarStaysForStepAndClosesOnReenter(t *testing.T) {
	a, tt := newBiliPlayingApp(t, &stubBiliService{})
	a.now = tt.Now
	a.playerShell = true
	bp := a.bili.player
	bp.detail.Season = &bili.Season{
		Title: "测试合集",
		Episodes: []bili.SeasonEpisode{
			{AID: bp.video.AID, BVID: bp.video.BVID, CID: bp.video.CID, Title: "当前"},
			{AID: 777, BVID: "BV1next00002", CID: 777001, Title: "下一条", Duration: time.Minute},
		},
	}
	bp.drawerOpen, a.shell.comments, bp.drawerTab = true, true, biliDrawerTabComments
	tt.Frame()
	a.biliStepPart(1)
	tt.Frame()
	next := a.bili.player
	if next == nil || next == bp || next.video.BVID != "BV1next00002" {
		t.Fatalf("vertical step did not switch to the next video: %+v", next)
	}
	if !next.drawerOpen || !a.shell.comments || next.drawerTab != biliDrawerTabComments {
		t.Fatalf("after stepping, sidebar open=%v shell=%v tab=%d; want it still expanded on 评论", next.drawerOpen, a.shell.comments, next.drawerTab)
	}

	a.biliPop()
	tt.Frame()
	if a.shell.comments {
		t.Fatal("leaving the video left the shell sidebar state open")
	}
	a.biliOpenVideoAt(bili.Video{AID: 888, BVID: "BV1fresh00001", CID: 888001, Title: "退出后新开的视频", Duration: time.Minute}, 0)
	tt.Frame()
	tt.Frame()
	fresh := a.bili.player
	if fresh == nil || fresh.video.BVID != "BV1fresh00001" {
		t.Fatalf("new video did not open: %+v", fresh)
	}
	if fresh.drawerOpen || a.shell.comments {
		t.Fatalf("a video opened after leaving the last one should start with the sidebar closed: drawer=%v shell=%v", fresh.drawerOpen, a.shell.comments)
	}
}

func openTouchVideoInfo(t *testing.T, a *app, tt interface {
	Click(string) error
	Frame()
	HasText(string) bool
	Texts() []string
}) {
	t.Helper()
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("更多 takes a tap: %v", err)
	}
	tt.Frame()
	if err := tt.Click("视频信息"); err != nil {
		t.Fatalf("视频信息 is missing from ⋯: %v; texts=%q", err, tt.Texts())
	}
	tt.Frame()
	if !a.shell.infoOpen {
		t.Fatalf("视频信息 did not open its dialog: %q", tt.Texts())
	}
	if !tt.HasText("视频信息") {
		t.Fatalf("the diagnostics dialog has no title: %q", tt.Texts())
	}
}

// ⋯ → 视频信息 shows 抖音's source, decoder and current stream state.
func TestTouchVideoInfoDouyin(t *testing.T) {
	a, p, tt, _, _ := touchTester(t, 1)
	a.playerShell = true
	a.now = tt.Now
	s := p.list[0]
	s.v = dy.Video{ID: "dy-debug-1", Desc: "调试视频标题", Author: "作者", Duration: time.Minute, W: 1920, H: 1080,
		PlayURL: "https://v26.douyinvod.com/secret-token/video.mp4?token=secret"}
	ready(t, s)
	tt.Frame()
	openTouchVideoInfo(t, a, tt)
	text := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"抖音", "调试视频标题", "dy-debug-1", "1920 × 1080", "v26.douyinvod.com", "智能", "播放倍速", "解码输出"} {
		if !strings.Contains(text, want) {
			t.Fatalf("抖音 视频信息 missing %q: %q", want, text)
		}
	}
	if strings.Contains(text, "token=secret") || strings.Contains(text, "/secret-token/") {
		t.Fatalf("视频信息 exposed the signed media URL: %q", text)
	}
}

// ⋯ → 视频信息 shows 红果's resolved stream, codec, bitrate and decoder.
func TestTouchVideoInfoHongguo(t *testing.T) {
	a, tt := newHGSwipeTestEnv(t)
	a.playerShell = true
	a.now = tt.Now
	tt.Frame()
	openTouchVideoInfo(t, a, tt)
	text := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"红果短剧", "滑动测试剧", "当前剧集", "720p", "h264", "cdn.example", "解码输出", "播放倍速"} {
		if !strings.Contains(text, want) {
			t.Fatalf("红果 视频信息 missing %q: %q", want, text)
		}
	}
}

// ⋯ → 视频信息 shows B站's selected DASH video/audio tracks and decoder.
func TestTouchVideoInfoBilibili(t *testing.T) {
	a, tt := newBiliPlayingApp(t, &stubBiliService{})
	a.now = tt.Now
	a.playerShell = true
	bp := a.bili.player
	bp.video.AID, bp.video.CID, bp.video.BVID, bp.video.Title = 123, 456, "BV1debug00001", "调试用B站视频"
	bp.detail.Pages = []bili.Page{{CID: 456, Index: 1, Duration: 3 * time.Minute}}
	bp.pb.Quality, bp.pb.QualityLabel = 80, "高清 1080P"
	bp.pb.DASH = &bili.DASHStream{
		Video: bili.DASHMedia{ID: 80, Codecs: "avc1.640032", Bandwidth: 2500000, Width: 1920, Height: 1080, FrameRate: "30", URLs: []string{"https://upos.example/video.m4s?token=secret"}},
		Audio: &bili.DASHMedia{ID: 30280, Codecs: "mp4a.40.2", Bandwidth: 192000, URLs: []string{"https://upos.example/audio.m4s?token=secret"}},
	}
	tt.Frame()
	openTouchVideoInfo(t, a, tt)
	text := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"哔哩哔哩", "调试用B站视频", "BV1debug00001", "123 / 456", "DASH", "avc1.640032", "2.50 Mbps", "1920 × 1080", "mp4a.40.2", "upos.example", "高清 1080P"} {
		if !strings.Contains(text, want) {
			t.Fatalf("B站 视频信息 missing %q: %q", want, text)
		}
	}
	if strings.Contains(text, "token=secret") {
		t.Fatalf("B站 视频信息 exposed the signed media URL: %q", text)
	}
}
