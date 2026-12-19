package app

import (
	"context"
	"testing"
	"time"

	"douyin/internal/hg"
)

// While the 红果 danmaku field has the keyboard focus, the control bar stays
// up instead of hiding on its idle timer.
func TestHGDanmakuInputKeepsControls(t *testing.T) {
	svc := &playerStubHGService{resolveFn: func(_ context.Context, epID string) (hg.Playback, error) {
		return hg.Playback{EpisodeID: epID, Duration: 90 * time.Second, ExpiresAt: time.Now().Add(time.Hour),
			Streams: []hg.Stream{{Definition: "720p", Codec: "h264", URL: "https://cdn.example/" + epID + ".mp4"}}}, nil
	}}
	a, tt, _, _ := newHGPlayerTestEnv(t, svc, 90*time.Second)
	a.switchMode(modeHongguo)
	tt.Frame()
	a.hgOpenPlayer(hg.Series{ID: "dm-focus", Title: "弹幕聚焦"}, []hg.Episode{{ID: "ep1", Index: 1, Duration: 90 * time.Second}}, 0)
	waitUntil(t, a, tt, "player ready", func() bool { return a.hg.player != nil && a.hg.player.pl.vp != nil && !a.hg.player.loading })
	tt.SetSize(1600, 900)
	tt.Move(300, 200)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("弹幕内容"); err != nil {
		t.Fatalf("focus the danmaku field: %v; %q", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("发送弹幕") {
		t.Fatalf("the danmaku field is not shown: %q", tt.Texts())
	}
	// Well past the bar's idle timeout: still focused, still showing.
	tt.Advance(controlsHideAfter + 5*time.Second)
	tt.Move(301, 200)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("发送弹幕") {
		t.Fatalf("the control bar hid while the danmaku field had focus: %q", tt.Texts())
	}
}
