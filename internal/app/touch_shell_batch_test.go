package app

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"douyin/internal/bili"
	"douyin/internal/dy"
)

// Dragging the touch player's brightness slider all the way down dims the
// picture to its lowest adjustable value and stays there: the foot of the
// track is the minimum, not zero's "unset, back to full" sentinel.
func TestTouchShellBrightnessBottomIsMinimum(t *testing.T) {
	a, _, tt, _, _ := touchTester(t, 1)
	a.playerShell = true
	a.brightness = 0
	tt.Frame()
	if err := tt.Click("亮度"); err != nil {
		t.Fatalf("亮度 takes a tap: %v", err)
	}
	tt.Frame()
	sl, ok := tt.Find("上下拖动")
	if !ok || sl.H <= 0 {
		t.Fatalf("no brightness slider: %+v, %q", sl, tt.Texts())
	}
	x := sl.X + sl.W/2
	// A finger that started on the slider keeps it as it moves past the foot.
	tt.TouchDown(17, x, sl.Y+10)
	tt.Frame()
	tt.TouchMove(17, x, sl.Y+sl.H+8)
	tt.Frame()
	if math.Abs(a.brightness-shellBrightnessLeast) > 0.0001 {
		t.Fatalf("slider at its foot set brightness %v, want the adjustable minimum %v", a.brightness, shellBrightnessLeast)
	}
	if got := a.brightnessLevel(); math.Abs(got-shellBrightnessLeast) > 0.0001 {
		t.Fatalf("brightness at the foot shows as %v, want %v", got, shellBrightnessLeast)
	}
	if got := a.brightnessSliderValue(); got > 0.0001 {
		t.Fatalf("the slider knob at the minimum is at %v, want the foot 0", got)
	}
	tt.TouchUp(17, x, sl.Y+sl.H+8)
	tt.Frame()
	if a.brightness < shellBrightnessLeast-0.0001 || a.brightnessLevel() >= 0.99 {
		t.Fatalf("releasing at the foot sprang back: brightness=%v shown=%v", a.brightness, a.brightnessLevel())
	}
	if _, ok := tt.Find("亮度遮罩"); !ok {
		t.Fatalf("the dimmed picture lost its veil: %q", tt.Texts())
	}
}

// Once a definition is chosen in 抖音's touch player it stays in the list,
// marked as the one playing, rather than vanishing and leaving no selection.
func TestTouchShellDouyinChosenQualityStaysListed(t *testing.T) {
	a, p, tt, _, _ := touchTester(t, 1)
	p.list[0].v.Qualities = []dy.Quality{{Name: "1080P"}, {Name: "720P"}}
	a.quality = ""
	a.playerShell = true
	tt.Frame()
	if err := tt.Click("智能"); err != nil {
		t.Fatalf("quality chip: %v", err)
	}
	tt.Frame()
	if err := tt.Click("1080P"); err != nil {
		t.Fatalf("1080P choice: %v", err)
	}
	tt.Frame()
	d := a.douyinShell(p, p.list[0])
	want := []string{"智能", "1080P", "720P"}
	if len(d.Qualities) != len(want) {
		t.Fatalf("quality list after choosing 1080P = %+v, want %v", d.Qualities, want)
	}
	for i, label := range want {
		if d.Qualities[i].Label != label || d.Qualities[i].On != (label == "1080P") {
			t.Fatalf("quality[%d] = %+v, want %q marked only when 1080P", i, d.Qualities[i], label)
		}
	}
	tt.Frame()
	if err := tt.Click("1080P"); err != nil {
		t.Fatalf("reopen the quality list on the chosen 1080P: %v", err)
	}
	tt.Frame()
	if !a.shell.quality {
		t.Fatal("the quality list did not open again")
	}
	for _, label := range want {
		if !tt.HasText(label) {
			t.Fatalf("reopened list is missing %q: %q", label, tt.Texts())
		}
	}
}

// A Bilibili quality above 1080P keeps its 大会员 crown in the touch player's
// list even for a VIP account, and choosing it without VIP only says at the
// top that it needs 大会员: playback stays on the definition it had.
func TestTouchShellBiliVIPQualityMarkedAndGated(t *testing.T) {
	a, tt := newBiliPlayingApp(t, &stubBiliService{})
	a.playerShell = true
	bp := a.bili.player
	bp.pb.AcceptQualities = []bili.QualityOption{
		{QN: 112, Label: "高清 1080P+", NeedLogin: true, NeedVIP: true, RequiresVIP: true},
		{QN: 80, Label: "高清 1080P"},
	}
	bp.pb.Quality = 80
	a.bili.account = bili.Account{}
	a.bili.signedIn = false
	a.toast = ""
	tt.Frame()
	d := a.biliShell(bp)
	if len(d.Qualities) != 2 || !d.Qualities[0].VIP || d.Qualities[1].VIP {
		t.Fatalf("B站 quality rows = %+v, want only 高清 1080P+ marked VIP", d.Qualities)
	}
	// A member sees the same crown on the tier, even though it is unlocked.
	a.bili.account = bili.Account{VIPType: 2, VIPStatus: 1}
	if d := a.biliShell(bp); !d.Qualities[0].VIP {
		t.Fatal("a VIP account lost the membership mark on a VIP tier")
	}
	a.bili.account = bili.Account{}
	tt.Frame()
	if err := tt.Click("高清 1080P"); err != nil {
		t.Fatalf("open the quality list: %v", err)
	}
	tt.Frame()
	if !tt.HasText("大会员") {
		t.Fatalf("the VIP tier has no membership mark in the list: %q", tt.Texts())
	}
	if err := tt.Click("高清 1080P+ · 大会员"); err != nil {
		t.Fatalf("tap the VIP tier: %v", err)
	}
	tt.Frame()
	if !tt.HasText("该清晰度需 B 站大会员账号") {
		t.Fatalf("choosing a VIP tier without VIP gave no top notice about 大会员: %q", tt.Texts())
	}
	if bp.wantQN == 112 || bp.pb.Quality != 80 {
		t.Fatalf("a non-VIP request changed the stream: wantQN=%d quality=%d", bp.wantQN, bp.pb.Quality)
	}
}

// A Bilibili PGC season's counters are shown by the touch player and its
// score, when it has one, is written in the introduction.
func TestTouchShellBiliPGCStatAndRating(t *testing.T) {
	svc := &stubBiliService{}
	a, tt, _ := newPGCResumeApp(t, svc)
	season := pgcTestSeason()
	season.Score = "9.7"
	season.Stat = bili.Stat{View: 987654, Reply: 678, Like: 12345, Coin: 789, Favorite: 23456, Share: 90}
	svc.pgcDetailFn = func(context.Context, int64, int64) (bili.PGCSeason, error) { return season, nil }
	a.playerShell = true
	a.biliOpenPGC(47836, 1001, "测试番剧", "")
	waitUntil(t, a, tt, "PGC detail loaded", func() bool {
		return a.bili.player != nil && a.bili.player.pgc != nil && a.bili.player.pgc.Score == "9.7"
	})
	tt.Frame()
	bp := a.bili.player
	if bp.video.Stat != season.Stat {
		t.Fatalf("PGC video stats = %+v, want %+v", bp.video.Stat, season.Stat)
	}
	d := a.biliShell(bp)
	if d.Likes != 12345 || d.Comments != 678 || d.Shares != 90 || d.Saves != 23456 || d.Coins != 789 {
		t.Fatalf("shell PGC counts = likes %d comments %d shares %d saves %d coins %d", d.Likes, d.Comments, d.Shares, d.Saves, d.Coins)
	}
	if d.Rating != "9.7" || strings.Contains(d.Desc, "评分") {
		t.Fatalf("shell PGC score = %q, introduction = %q; want the score as an icon, not words in the introduction", d.Rating, d.Desc)
	}
	tt.Frame()
	if !tt.HasText("评分 9.7") || !tt.HasText("9.7") {
		t.Fatalf("the score is not drawn in the introduction: %q", tt.Texts())
	}
}

// Bilibili's collection offers 选集 at the bottom right of the touch player,
// opening the same episode list as the caption's 合集 and stepping through it.
func TestTouchShellBiliEpisodesButtonAtBottom(t *testing.T) {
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
	if err := tt.Click("选集"); err != nil {
		t.Fatalf("bottom bar's 选集 takes a tap: %v", err)
	}
	tt.Frame()
	if !a.shell.episodes {
		t.Fatal("选集 did not open the same list as 合集")
	}
	if err := tt.Click("第一集"); err != nil {
		t.Fatalf("an episode takes a tap: %v", err)
	}
	tt.Frame()
	if top := a.bili.top(); top == nil || top.kind != biliPagePlayer || top.video.BVID != "BV1e1" {
		t.Fatalf("choosing an episode from 选集 did not play it: %+v", top)
	}
}

// TA 的作品 beside Bilibili's touch player marks a supporters-only upload,
// while the caption's @UP opens the uploader's own space.
func TestTouchShellBiliWorksBadgeAndAuthorSpace(t *testing.T) {
	svc := &stubBiliService{}
	svc.spaceVideosFn = func(context.Context, int64, int, string, string) ([]bili.Video, bool, bool, error) {
		return []bili.Video{
			{AID: 1, BVID: "BV1charge0001", Title: "充电专属作品", Duration: time.Minute, PayBadge: "充电专属"},
			{AID: 2, BVID: "BV1free000002", Title: "普通作品", Duration: time.Minute},
		}, false, false, nil
	}
	a, tt := newBiliPlayingApp(t, svc)
	a.playerShell = true
	bp := a.bili.player
	bp.video.Owner = bili.Author{MID: 9, Name: "讲师甲"}
	tt.Frame()
	if err := tt.Click("作者"); err != nil {
		t.Fatalf("the right rail avatar takes a tap: %v", err)
	}
	waitUntil(t, a, tt, "TA 的作品 loaded in the right sidebar", func() bool {
		return bp.works != nil && len(bp.works.videos.items) >= 2
	})
	tt.Frame()
	tt.Frame()
	if !a.shell.comments || !bp.drawerOpen || bp.drawerTab != biliDrawerTabWorks {
		t.Fatalf("the avatar did not open the right sidebar's TA的作品: shell=%v drawer=%v tab=%d", a.shell.comments, bp.drawerOpen, bp.drawerTab)
	}
	if !tt.HasText("充电专属") {
		t.Fatalf("the right sidebar's TA 的作品 has no 充电专属 mark: %q", tt.Texts())
	}
	// The caption's @name goes to the uploader's space, not TA的作品.
	if err := tt.Click("@讲师甲"); err != nil {
		t.Fatalf("the caption's @UP takes a tap: %v", err)
	}
	tt.Frame()
	top := a.bili.top()
	if top == nil || top.kind != biliPageSpace || top.space == nil || top.space.mid != 9 {
		t.Fatalf("tapping @讲师甲 opened %+v, want the UP's space page", top)
	}
	if a.shell.comments {
		t.Fatal("@UP left the right sidebar open over the uploader's space")
	}
}
