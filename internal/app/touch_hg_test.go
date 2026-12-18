package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/hg"
)

// hgTapTester opens an episode in 红果 and returns the app, the tester and the
// player, with the bar hidden as a window that has been left alone has it.
func hgTapTester(t *testing.T) (*app, *ui.Tester, *hgPlayer) {
	t.Helper()
	svc := &playerStubHGService{
		resolveFn: func(_ context.Context, epID string) (hg.Playback, error) {
			return hg.Playback{EpisodeID: epID, Duration: 120 * time.Second,
				Streams: []hg.Stream{{Definition: "1080p", Codec: "h264", URL: "https://cdn.example/" + epID + ".mp4", Height: 1080}}}, nil
		},
	}
	a, tt, _, _ := newHGPlayerTestEnv(t, svc, 120*time.Second)
	a.switchMode(modeHongguo)
	tt.Frame()
	a.hgOpenPlayer(hg.Series{ID: "s", Title: "剧", EpisodeCount: 2}, []hg.Episode{
		{ID: "e1", Index: 1, Duration: 120 * time.Second},
		{ID: "e2", Index: 2, Duration: 120 * time.Second},
	}, 0)
	waitUntil(t, a, tt, "episode playing", func() bool {
		return a.hg.player != nil && a.hg.player.pl.vp != nil && !a.hg.player.loading
	})
	// The bar a new player shows goes as its own timer runs out.
	tt.Advance(controlsHideAfter + 500*time.Millisecond)
	tt.Frame()
	return a, tt, a.hg.player
}

// A finger's tap shows 红果's bar, and a second hides it again, as 抖音's does.
func TestHGTouchTapTogglesTheBar(t *testing.T) {
	a, tt, hp := hgTapTester(t)
	if hp.hud.visible {
		t.Fatalf("the bar shows with the pointer away, and its timer out: activeAt=%v", hp.hud.activeAt)
	}
	fingerTap(tt, 610, 350)
	tt.Advance(touchTapWindow + 100*time.Millisecond)
	tt.Frame()
	if !hp.hud.visible {
		t.Fatalf("a finger's tap did not show the bar: hold=%v activeAt=%v wasVisible=%v", hp.hud.hold, hp.hud.activeAt, a.touch.wasVisible)
	}
	fingerTap(tt, 610, 350)
	tt.Advance(touchTapWindow + 100*time.Millisecond)
	tt.Frame()
	if hp.hud.visible {
		t.Fatalf("a second tap did not hide the bar: hold=%v activeAt=%v", hp.hud.hold, hp.hud.activeAt)
	}
	// It shows again as a third tap asks.
	fingerTap(tt, 610, 350)
	tt.Advance(touchTapWindow + 100*time.Millisecond)
	tt.Frame()
	if !hp.hud.visible {
		t.Fatal("a third tap did not show the bar again")
	}
	// And it goes as its own timer runs out, with no finger on it.
	tt.Advance(controlsHideAfter + 500*time.Millisecond)
	tt.Frame()
	if hp.hud.visible {
		t.Fatal("the bar a tap showed stayed past its timer")
	}
}

// 红果 in the touch shell: Douyin's layout, its drama's name and episode in
// the caption, and the episode picker as a sheet with the grid of numbers.
func TestHGShellShowsDramaAndEpisodePicker(t *testing.T) {
	a, tt, hp := hgTapTester(t)
	a.playerShell = true
	fingerTap(tt, 610, 350)
	tt.Advance(touchTapWindow + 100*time.Millisecond)
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if !tt.HasText("选集 · 全2集") {
		t.Fatalf("the shell caption has no episode pill: %q", tt.Texts())
	}
	if !tt.HasText("选集") {
		t.Fatalf("the shell bar has no 选集 button: %q", tt.Texts())
	}
	shot(t, tt, "hg-shell.png")
	if err := tt.Click("选集"); err != nil {
		t.Fatalf("click 选集 in the bottom bar: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !hp.shellEpisodes {
		t.Fatal("the episode pill did not open the picker sheet")
	}
	for _, want := range []string{"全2集", "关闭选集"} {
		if !tt.HasText(want) {
			t.Fatalf("the episode picker has no %q: %q", want, tt.Texts())
		}
	}
	if _, ok := tt.Access("第1集"); !ok {
		t.Fatalf("the picker's grid has no episode cell: %q", tt.Texts())
	}
	shot(t, tt, "hg-shell-episodes.png")
}
