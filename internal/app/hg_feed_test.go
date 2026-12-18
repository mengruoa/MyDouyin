package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/hg"
)

func TestHGFeedEpisodeCount(t *testing.T) {
	a := &app{hg: &hgApp{}}
	hp := &hgPlayer{feed: true, series: hg.Series{ID: "s", Title: "被裁99次后，我反手把公司买了", FollowCount: 987654}}
	const width = 540
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(ui.RGB(0, 0, 0)).Children(func() {
			a.hgStageTopOverlay(c, a.hg, hp, 1, true)
		})
	}, width, 80)
	tt.Frame()
	if tt.HasText("共 0 集") || tt.HasText("第 1/0 集") {
		t.Fatal(tt.Texts())
	}
	hp.series.EpisodeCount = 998
	tt.Frame()
	if !tt.HasText("共 998 集") {
		t.Fatal(tt.Texts())
	}
	hp.episodes = make([]hg.Episode, 1000)
	for _, i := range []int{0, 999} {
		hp.epIdx = i
		tt.Frame()
		var right float32
		for _, label := range []string{fmt.Sprintf("第 %d/1000 集", i+1), "观看完整短剧", "点赞", "追剧"} {
			r, ok := tt.Find(label)
			if !ok || r.X < right || r.X+r.W > width || r.W == 0 {
				t.Fatalf("%s at %+v after %v: %q", label, r, right, tt.Texts())
			}
			right = r.X + r.W
		}
	}
	shot(t, tt, "hg-feed-total.png")
	defer uiEnglish.Store(uiEnglish.Swap(true))
	tt.Frame()
	if r, ok := tt.Find("Watch the full drama"); !ok || r.X+r.W > width || !tt.HasText("Ep 1000/1000") {
		t.Fatalf("English episode count or controls missing: %+v %q", r, tt.Texts())
	}
	if r, ok := tt.Find(tl("追剧")); !ok || r.X+r.W > width {
		t.Fatalf("favorite clipped: %+v", r)
	}
	shot(t, tt, "hg-feed-total-en.png")
}

// 刷剧 (#47) plays a random drama from 发现 at once; ↓ and the wheel play
// another one, ↑ the one before, and Back leaves for the root it came from.
func TestHGFeedSwipesDramas(t *testing.T) {
	t.Parallel()
	svc := &stubHGService{
		discoverFn: func(_ context.Context, channel, _ string) (hg.Page[hg.Series], error) {
			if channel != "推荐" {
				return hg.Page[hg.Series]{}, nil
			}
			return hg.Page[hg.Series]{Items: []hg.Series{
				{ID: "s1", Title: "逆袭龙王"}, {ID: "s2", Title: "太奶奶驾到"}, {ID: "s3", Title: "闪婚总裁"},
			}}, nil
		},
		episodesFn: func(_ context.Context, id string) ([]hg.Episode, error) {
			return []hg.Episode{{ID: id + "-1", Index: 1}, {ID: id + "-2", Index: 2}}, nil
		},
	}
	a, tt := newHGTestApp(t, svc)
	a.switchMode(modeHongguo)
	a.hgSelectRoot(hgRootDiscover)
	tt.Frame()
	if err := tt.Click("刷剧"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	playing := func() string {
		if hp := a.hg.player; hp != nil && hp.feed && a.hgPlaying() && len(hp.episodes) > 0 {
			return hp.series.ID
		}
		return ""
	}
	waitUntil(t, a, tt, "a drama playing in 刷剧", func() bool { return playing() != "" })
	first := playing()
	if !tt.HasText("滚动或 ↑↓") || !tt.HasText("观看完整短剧") {
		t.Fatalf("刷剧 does not say how to move on: %q", tt.Texts())
	}
	for _, scope := range []string{"全部", "真人剧", "漫剧"} {
		if _, ok := tt.Find(scope); !ok {
			t.Fatalf("the scope switch %q is not at the top: %q", scope, tt.Texts())
		}
	}

	tt.Key(0, ui.KeyDown)
	tt.Frame()
	waitUntil(t, a, tt, "another drama after ↓", func() bool { return playing() != "" && playing() != first })
	second := playing()
	if a.hg.player.epIdx != 0 {
		t.Fatalf("↓ moved to episode %d of %s; want another drama from its first episode", a.hg.player.epIdx, second)
	}

	a.hg.feedNav = a.hg.feedNav.Add(-time.Second) // past the wheel's debounce
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	waitUntil(t, a, tt, "the drama before after ↑", func() bool { return playing() == first })

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.hg.root != hgRootDiscover || a.hg.top() != nil || a.hg.player != nil {
		t.Fatalf("Back from 刷剧: root %v, page %+v", a.hg.root, a.hg.top())
	}
}

// 刷剧 in the touch shell: the scope switch is at the top, 观看完整短剧 is
// centered above the synopsis, and until it is pressed ↑/↓ switch dramas;
// pressing it enters the drama's player (no scope switch, ↑/↓ step its
// episodes) and the top bar's back arrow returns to 刷剧.
func TestHGShellFeedWatchWhole(t *testing.T) {
	svc := &stubHGService{
		discoverFn: func(_ context.Context, channel, _ string) (hg.Page[hg.Series], error) {
			return hg.Page[hg.Series]{Items: []hg.Series{{ID: "s1", Title: "逆袭龙王"}, {ID: "s2", Title: "太奶奶驾到"}, {ID: "s3", Title: "闪婚总裁"}}}, nil
		},
		episodesFn: func(_ context.Context, id string) ([]hg.Episode, error) {
			return []hg.Episode{{ID: id + "-1", Index: 1}, {ID: id + "-2", Index: 2}}, nil
		},
	}
	a, tt := newHGTestApp(t, svc)
	a.playerShell = true
	a.switchMode(modeHongguo)
	a.hgSelectRoot(hgRootDiscover)
	tt.Frame()
	if err := tt.Click("刷剧"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitUntil(t, a, tt, "a drama playing in 刷剧", func() bool {
		return a.hg.player != nil && a.hg.player.feed && len(a.hg.player.episodes) > 0
	})
	hp := a.hg.player
	first := hp.series.ID
	fingerTap(tt, 610, 350)
	tt.Advance(touchTapWindow + 100*time.Millisecond)
	for range 3 {
		tt.Frame()
	}
	for _, scope := range []string{"全部", "真人剧", "漫剧"} {
		r, ok := tt.Find(scope)
		if !ok || r.Y > 80 {
			t.Fatalf("the scope switch %q is not at the top: %+v %q", scope, r, tt.Texts())
		}
	}
	shot(t, tt, "hg-shell-feed.png")
	whole, ok := tt.Find("观看完整短剧")
	if !ok {
		t.Fatalf("no 观看完整短剧 above the synopsis: %q", tt.Texts())
	}
	if whole.Y > 700 {
		t.Fatalf("观看完整短剧 is not above the synopsis: button %+v", whole)
	}
	if err := tt.Click("观看完整短剧"); err != nil {
		t.Fatalf("观看完整短剧 above the synopsis: %v %q", err, tt.Texts())
	}
	tt.Frame()
	if !hp.binge {
		t.Fatalf("观看完整短剧 did not enter the drama's player: %q", tt.Texts())
	}
	if _, ok := tt.Find("全部"); ok {
		t.Fatalf("the scope switch still shows in the drama's player: %q", tt.Texts())
	}
	if _, ok := tt.Find("观看完整短剧"); ok {
		t.Fatalf("观看完整短剧 still shows after entering the drama: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	waitUntil(t, a, tt, "the next episode of the same drama", func() bool { return hp.series.ID == first && hp.epIdx == 1 })
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("the top bar's back arrow: %v %q", err, tt.Texts())
	}
	tt.Frame()
	if hp.binge {
		t.Fatal("the back arrow did not return to 刷剧")
	}
	if _, ok := tt.Find("全部"); !ok {
		t.Fatalf("刷剧's scope switch did not come back: %q", tt.Texts())
	}
	if _, ok := tt.Find("观看完整短剧"); !ok {
		t.Fatalf("观看完整短剧 did not come back above the synopsis: %q", tt.Texts())
	}
	a.hg.feedNav = time.Time{}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	waitUntil(t, a, tt, "another drama after leaving the lock", func() bool {
		return a.hg.player != nil && a.hg.player.feed && a.hg.player.series.ID != first
	})
}

// 刷剧: picking an episode from the picker enters the drama's own player just
// as 观看完整短剧 does — the scope switch goes, swipes step its episodes and
// stop at the first and the last, and the back arrow returns to 刷剧.
func TestHGShellFeedPickEpisodeEntersDrama(t *testing.T) {
	svc := &playerStubHGService{
		stubHGService: stubHGService{
			discoverFn: func(_ context.Context, channel, _ string) (hg.Page[hg.Series], error) {
				return hg.Page[hg.Series]{Items: []hg.Series{{ID: "s1", Title: "逆袭龙王"}, {ID: "s2", Title: "太奶奶驾到"}}}, nil
			},
			episodesFn: func(_ context.Context, id string) ([]hg.Episode, error) {
				return []hg.Episode{{ID: id + "-1", Index: 1}, {ID: id + "-2", Index: 2}, {ID: id + "-3", Index: 3}}, nil
			},
		},
		resolveFn: func(_ context.Context, epID string) (hg.Playback, error) {
			return hg.Playback{EpisodeID: epID, Duration: 120 * time.Second,
				Streams: []hg.Stream{{Definition: "720p", Codec: "h264", URL: "https://cdn.example/" + epID + ".mp4"}}}, nil
		},
	}
	a, tt, _, _ := newHGPlayerTestEnv(t, svc, 120*time.Second)
	a.playerShell = true
	a.switchMode(modeHongguo)
	a.hgSelectRoot(hgRootFeed)
	tt.Frame()
	waitUntil(t, a, tt, "a drama playing in 刷剧", func() bool {
		return a.hg.player != nil && a.hg.player.feed && len(a.hg.player.episodes) == 3
	})
	hp := a.hg.player
	drama := hp.series.ID
	fingerTap(tt, 610, 350)
	tt.Advance(touchTapWindow + 100*time.Millisecond)
	for range 3 {
		tt.Frame()
	}
	if err := tt.Click("选集 · 全3集"); err != nil {
		t.Fatalf("open 选集 in 刷剧: %v %q", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("第2集"); err != nil {
		t.Fatalf("pick 第2集: %v %q", err, tt.Texts())
	}
	tt.Frame()
	waitUntil(t, a, tt, "the picked episode playing in the drama's own player", func() bool {
		return hp.feed && hp.binge && hp.epIdx == 1 && hp.series.ID == drama && hp.pl.vp != nil && !hp.loading
	})
	if _, ok := tt.Find("全部"); ok {
		t.Fatalf("the scope switch still shows after picking an episode: %q", tt.Texts())
	}
	if _, ok := tt.Find("观看完整短剧"); ok {
		t.Fatalf("观看完整短剧 still shows after picking an episode: %q", tt.Texts())
	}
	// Last episode: ↓ stays. First episode: ↑ stays.
	hp.epIdx = 2
	a.hg.player.lastNav = time.Time{}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Frame()
	if hp.epIdx != 2 || hp.series.ID != drama || !hp.binge {
		t.Fatalf("↓ past the last episode left it for %s#%d (binge=%v)", hp.series.ID, hp.epIdx, hp.binge)
	}
	hp.epIdx = 0
	a.hg.player.lastNav = time.Time{}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	tt.Frame()
	if hp.epIdx != 0 || hp.series.ID != drama || !hp.binge {
		t.Fatalf("↑ before the first episode left it for %s#%d (binge=%v)", hp.series.ID, hp.epIdx, hp.binge)
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("the top bar's back arrow: %v %q", err, tt.Texts())
	}
	tt.Frame()
	if hp.binge || a.hg.player != hp {
		t.Fatalf("the back arrow did not return to 刷剧: binge=%v", hp.binge)
	}
	if _, ok := tt.Find("全部"); !ok {
		t.Fatalf("刷剧's scope switch did not come back: %q", tt.Texts())
	}
}

// Entered a drama from 刷剧, tapping its name opens 详情 above the player.
// The back arrow pops 详情 first, back onto the drama's own player with its
// lock kept; the next press leaves the player for 刷剧, and only then does
// another leave 刷剧.
func TestHGBingeDetailBackReturnsToPlayerThenFeed(t *testing.T) {
	svc := &playerStubHGService{
		stubHGService: stubHGService{
			discoverFn: func(_ context.Context, channel, _ string) (hg.Page[hg.Series], error) {
				return hg.Page[hg.Series]{Items: []hg.Series{{ID: "s1", Title: "逆袭龙王"}}}, nil
			},
			episodesFn: func(_ context.Context, id string) ([]hg.Episode, error) {
				return []hg.Episode{{ID: id + "-1", Index: 1}, {ID: id + "-2", Index: 2}}, nil
			},
		},
		resolveFn: func(_ context.Context, epID string) (hg.Playback, error) {
			return hg.Playback{EpisodeID: epID, Duration: 120 * time.Second,
				Streams: []hg.Stream{{Definition: "720p", Codec: "h264", URL: "https://cdn.example/" + epID + ".mp4"}}}, nil
		},
	}
	a, tt, _, _ := newHGPlayerTestEnv(t, svc, 120*time.Second)
	a.playerShell = true
	a.switchMode(modeHongguo)
	a.hgSelectRoot(hgRootFeed)
	tt.Frame()
	waitUntil(t, a, tt, "a drama playing in 刷剧", func() bool {
		return a.hg.player != nil && a.hg.player.feed && len(a.hg.player.episodes) == 2 && a.hg.player.pl.vp != nil
	})
	hp := a.hg.player
	fingerTap(tt, 610, 350)
	tt.Advance(touchTapWindow + 100*time.Millisecond)
	for range 3 {
		tt.Frame()
	}
	if err := tt.Click("观看完整短剧"); err != nil {
		t.Fatalf("观看完整短剧: %v %q", err, tt.Texts())
	}
	tt.Frame()
	if !hp.binge {
		t.Fatal("观看完整短剧 did not enter the drama's player")
	}
	// Tapping the drama's name in the caption opens 详情 above the player.
	a.hgOpenDetail(hp.series)
	tt.Frame()
	if top := a.hg.top(); top == nil || top.kind != hgPageDetail {
		t.Fatalf("drama name did not open 详情: %+v", top)
	}
	if a.hg.player != hp || !hp.binge {
		t.Fatal("opening 详情 lost the drama's player or its lock")
	}
	// First back: 详情 -> the same drama player, still locked.
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("back from 详情: %v %q", err, tt.Texts())
	}
	tt.Frame()
	if top := a.hg.top(); top == nil || top.kind != hgPagePlayer || a.hg.player != hp || !hp.binge {
		t.Fatalf("back from 详情 did not return to the locked player: top=%+v player same=%v binge=%v", top, a.hg.player == hp, hp.binge)
	}
	// Second back: the drama player -> 刷剧 mode on the same drama.
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("back from the drama player: %v %q", err, tt.Texts())
	}
	tt.Frame()
	if top := a.hg.top(); top == nil || top.kind != hgPagePlayer || a.hg.player != hp || hp.binge {
		t.Fatalf("back from the drama player did not return to 刷剧: top=%+v same=%v binge=%v", top, a.hg.player == hp, hp.binge)
	}
	if _, ok := tt.Find("全部"); !ok {
		t.Fatalf("刷剧's scope switch did not come back: %q", tt.Texts())
	}
}

// 刷剧 (#62) stays in 网页全屏 from one drama to the next; its 选集 panel does
// not open by itself on each drama, but stays as the user left it; and set to
// 漫剧 it plays only 漫剧, at once and after, kept for the next launch.
func TestHGFeedKeepsScreenPanelAndScope(t *testing.T) {
	t.Parallel()
	svc := &stubHGService{
		discoverFn: func(_ context.Context, channel, _ string) (hg.Page[hg.Series], error) {
			switch channel {
			case "推荐":
				return hg.Page[hg.Series]{Items: []hg.Series{{ID: "s1", Title: "逆袭龙王"}, {ID: "s2", Title: "太奶奶驾到"}, {ID: "s3", Title: "闪婚总裁"}}}, nil
			case "漫剧":
				return hg.Page[hg.Series]{Items: []hg.Series{{ID: "m1", Title: "修仙漫"}, {ID: "m2", Title: "重生漫"}, {ID: "m3", Title: "系统漫"}}}, nil
			}
			return hg.Page[hg.Series]{}, nil
		},
		episodesFn: func(_ context.Context, id string) ([]hg.Episode, error) {
			return []hg.Episode{{ID: id + "-1", Index: 1}, {ID: id + "-2", Index: 2}}, nil
		},
	}
	a, tt := newHGTestApp(t, svc)
	a.switchMode(modeHongguo)
	a.hgSelectRoot(hgRootDiscover)
	tt.Frame()
	if err := tt.Click("刷剧"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	playing := func() string {
		if hp := a.hg.player; hp != nil && hp.feed && a.hgPlaying() && len(hp.episodes) > 0 {
			return hp.series.ID
		}
		return ""
	}
	next := func(what string) string {
		t.Helper()
		before := playing()
		a.hg.feedNav = time.Time{} // past the wheel's debounce
		tt.Key(0, ui.KeyDown)
		tt.Frame()
		waitUntil(t, a, tt, what, func() bool { return playing() != "" && playing() != before })
		return playing()
	}
	waitUntil(t, a, tt, "a drama playing in 刷剧", func() bool { return playing() != "" })
	if a.hg.player.drawerOpen {
		t.Fatal("刷剧 opened 选集 by itself")
	}

	a.toggleTheater()
	next("another drama in 网页全屏")
	if !a.theater || a.hg.player.drawerOpen {
		t.Fatalf("after ↓: 网页全屏 %v, 选集 open %v", a.theater, a.hg.player.drawerOpen)
	}
	a.hg.player.drawerOpen, a.hg.player.drawerTab = true, hgDrawerTabEpisodes // as its 选集 chip opens it
	next("another drama with 选集 open")
	if hp := a.hg.player; !a.theater || !hp.drawerOpen || hp.drawerTab != hgDrawerTabEpisodes {
		t.Fatalf("after ↓ with 选集 open: 网页全屏 %v, open %v tab %d", a.theater, hp.drawerOpen, hp.drawerTab)
	}

	tt.Move(400, 200) // the top bar shows
	tt.Frame()
	if err := tt.Click("刷剧范围：漫剧"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()
	isComic := func() bool { return len(playing()) > 0 && playing()[0] == 'm' }
	waitUntil(t, a, tt, "a 漫剧 at once", isComic)
	for range 2 {
		if next("the next 漫剧"); !isComic() {
			t.Fatalf("刷剧 set to 漫剧 played %s", playing())
		}
	}
	if a.current().HGFeedScope != "漫剧" {
		t.Fatalf("saved scope %q", a.current().HGFeedScope)
	}
}

// 观看完整短剧 locks 刷剧 to the drama playing: ↑/↓ go through its episodes,
// past its last to the next drama and before its first back to the one
// before.
func TestHGFeedSwipesEpisodes(t *testing.T) {
	t.Parallel()
	svc := &stubHGService{
		discoverFn: func(_ context.Context, channel, _ string) (hg.Page[hg.Series], error) {
			if channel != "推荐" {
				return hg.Page[hg.Series]{}, nil
			}
			return hg.Page[hg.Series]{Items: []hg.Series{{ID: "s1", Title: "逆袭龙王"}, {ID: "s2", Title: "太奶奶驾到"}, {ID: "s3", Title: "闪婚总裁"}}}, nil
		},
		episodesFn: func(_ context.Context, id string) ([]hg.Episode, error) {
			return []hg.Episode{{ID: id + "-1", Index: 1}, {ID: id + "-2", Index: 2}}, nil
		},
	}
	a, tt := newHGTestApp(t, svc)
	a.switchMode(modeHongguo)
	a.hgSelectRoot(hgRootFeed)
	tt.Frame()
	at := func() string {
		if hp := a.hg.player; hp != nil && hp.feed && a.hgPlaying() && len(hp.episodes) > 0 {
			return fmt.Sprintf("%s#%d", hp.series.ID, hp.epIdx)
		}
		return ""
	}
	waitUntil(t, a, tt, "a drama playing in 刷剧", func() bool { return at() != "" })
	tt.Move(400, 200) // the top bar shows
	tt.Frame()
	if err := tt.Click("观看完整短剧"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	if !a.hg.player.binge {
		t.Fatal("观看完整短剧 did not lock the player to the drama")
	}
	swipe := func(key ui.Key, what string, want func(before, now string) bool) string {
		t.Helper()
		before := at()
		a.hg.feedNav, a.hg.player.lastNav = time.Time{}, time.Time{} // past the debounces
		tt.Key(0, key)
		tt.Frame()
		waitUntil(t, a, tt, what, func() bool { return at() != "" && at() != before })
		if !want(before, at()) {
			t.Fatalf("%s: %s, then %s", what, before, at())
		}
		return at()
	}
	drama := func(s string) string { return s[:2] }
	first := at()
	stay := func(key ui.Key, what string) {
		t.Helper()
		before := at()
		a.hg.feedNav, a.hg.player.lastNav = time.Time{}, time.Time{}
		tt.Key(0, key)
		tt.Frame()
		tt.Frame()
		if now := at(); now != before {
			t.Fatalf("%s: %s, then %s", what, before, now)
		}
	}
	// At the first episode ↑ does nothing: neither the previous episode nor
	// the drama before.
	stay(ui.KeyUp, "before the first episode")
	swipe(ui.KeyDown, "the next episode", func(b, n string) bool { return drama(n) == drama(b) && n[3:] == "1" })
	// At the last episode ↓ does nothing: not the next drama.
	stay(ui.KeyDown, "past the last episode")
	swipe(ui.KeyUp, "the previous episode", func(b, n string) bool { return n == first })
}

// 观看完整短剧 locks 刷剧 to the drama playing and 返回刷剧 lets go of it;
// Escape also leaves the lock without leaving the player.
func TestHGFeedWatchWholeOpensDetailAndComesBack(t *testing.T) {
	t.Parallel()
	svc := &stubHGService{
		discoverFn: func(_ context.Context, channel, _ string) (hg.Page[hg.Series], error) {
			if channel != "推荐" {
				return hg.Page[hg.Series]{}, nil
			}
			return hg.Page[hg.Series]{Items: []hg.Series{{ID: "s1", Title: "逆袭龙王"}, {ID: "s2", Title: "太奶奶驾到"}, {ID: "s3", Title: "闪婚总裁"}}}, nil
		},
		episodesFn: func(_ context.Context, id string) ([]hg.Episode, error) {
			return []hg.Episode{{ID: id + "-1", Index: 1}, {ID: id + "-2", Index: 2}}, nil
		},
	}
	a, tt := newHGTestApp(t, svc)
	a.switchMode(modeHongguo)
	a.hgSelectRoot(hgRootDiscover)
	tt.Frame()
	if err := tt.Click("刷剧"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	playing := func() string {
		if hp := a.hg.player; hp != nil && hp.feed && a.hgPlaying() && len(hp.episodes) > 0 {
			return hp.series.ID
		}
		return ""
	}
	waitUntil(t, a, tt, "a drama playing in 刷剧", func() bool { return playing() != "" })
	drama := playing()

	tt.Move(400, 200) // the top bar shows
	tt.Frame()
	if err := tt.Click("观看完整短剧"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()
	if hp := a.hg.player; hp == nil || !hp.binge || hp.series.ID != drama {
		t.Fatalf("观看完整短剧 on %s: player %+v", drama, hp)
	}
	if _, ok := tt.Find("全部"); ok {
		t.Fatalf("the scope switch still shows inside the drama's player: %q", tt.Texts())
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("the top bar's back arrow: %v %q", err, tt.Texts())
	}
	tt.Frame()
	if hp := a.hg.player; hp == nil || hp.binge || hp.series.ID != drama {
		t.Fatalf("the back arrow did not return to 刷剧: %+v", hp)
	}
	if err := tt.Click("观看完整短剧"); err != nil {
		t.Fatalf("观看完整短剧 again: %v", err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if hp := a.hg.player; hp == nil || hp.binge || hp.series.ID != drama {
		t.Fatalf("Escape did not leave the lock: %+v", hp)
	}
	if top := a.hg.top(); top == nil || top.kind != hgPagePlayer {
		t.Fatalf("Escape left the player page: %+v", top)
	}
}
