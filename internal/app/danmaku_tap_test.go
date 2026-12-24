package app

import (
	"testing"
	"time"

	"douyin/internal/dy"
)

// A tapped bullet comment stays where it was caught past its normal flight,
// while the others keep moving; dismissing it lets it finish its crossing
// from that spot instead of disappearing.
func TestDanmakuTapPinsOnlyTheChosenComment(t *testing.T) {
	a := &app{}
	list := []dy.Danmaku{{At: 0, Text: "点我暂停这一条"}, {At: 100 * time.Millisecond, Text: "其他弹幕继续飞"}}
	f := &dmField{}
	fly := func(at time.Duration) map[string]dmFlying {
		out, _ := flyDanmakuIn(a, f, list, sameDanmaku, at, 1280, 720, flight, dmPointer{})
		m := map[string]dmFlying{}
		for _, fl := range out {
			m[fl.d.Text] = fl
		}
		return m
	}
	at2 := fly(2 * time.Second)
	first, other := at2["点我暂停这一条"], at2["其他弹幕继续飞"]
	if first.d.Text == "" || other.d.Text == "" {
		t.Fatalf("both comments should be flying: %+v", at2)
	}
	if !f.pickAt(a, first.x+8, first.y+5) {
		t.Fatal("tapping the first comment found nothing to pause")
	}
	if f.pick == nil || f.held[first.bullet.mapKey()] == nil || !f.held[first.bullet.mapKey()].pinned {
		t.Fatal("the first comment was not pinned")
	}
	at20 := fly(20 * time.Second)
	if got, ok := at20["点我暂停这一条"]; !ok || !got.held || got.x != first.x || got.y != first.y {
		t.Fatalf("tapped comment after 18s = %+v, want it still held at %+v", got, first)
	}
	if got, ok := at20["其他弹幕继续飞"]; ok && got.x >= other.x {
		t.Fatalf("another comment stopped too: was %+v, now %+v", other, got)
	}
	if picked, ok := f.pickedInfo(a, 0); !ok || picked.Text != "点我暂停这一条" || picked.Rect.X != first.x || picked.Rect.Y != first.y {
		t.Fatalf("copy button geometry = %+v, %v; want text and position of %+v", picked, ok, first)
	}
	f.unpick()
	at20 = fly(20 * time.Second)
	if got := at20["点我暂停这一条"]; got.held || got.x != first.x {
		t.Fatalf("dismissing should let it go from where it stood: %+v, stood at %+v", got, first)
	}
	at21 := fly(21 * time.Second)
	if got := at21["点我暂停这一条"]; got.x >= first.x {
		t.Fatalf("after dismissal it did not fly on: %+v, stood at %+v", got, first)
	}
	if _, ok := f.pickedInfo(a, 0); ok {
		t.Fatal("the copy button stayed after dismissal")
	}
}

// In the touch player a finger's tap pauses the comment under it without
// pausing the video or toggling the bar, draws a 复制 button beside it, and
// that button copies exactly its text and puts the comment back in flight.
func TestTouchDanmakuTapFreezesAndCopies(t *testing.T) {
	oldCopy := copyText
	t.Cleanup(func() { copyText = oldCopy })
	copied := ""
	copyText = func(text string) error { copied = text; return nil }
	a, p, tt, _, _ := touchTester(t, 1)
	a.playerShell = true
	a.now = tt.Now
	s := p.list[0]
	s.v.Duration = time.Minute
	ready(t, s)
	s.resume = 5 * time.Second
	s.danmaku = []dy.Danmaku{{At: 0, Text: "点我暂停"}, {At: 100 * time.Millisecond, Text: "别停我"}}
	tt.Frame()
	tt.Frame()
	var target, other dmFlying
	for _, fl := range s.dm.shown {
		switch fl.d.Text {
		case "点我暂停":
			target = fl
		case "别停我":
			other = fl
		}
	}
	if target.d.Text == "" || other.d.Text == "" {
		t.Fatalf("both comments should be painted: %+v", s.dm.shown)
	}
	cx := a.pictureBounds.X + target.x + a.danmakuWidth(target.d.Text, target.n)/2
	cy := a.pictureBounds.Y + target.y + float32(a.dmLaneHeight())/2
	wasPaused := a.paused
	fingerTap(tt, cx, cy)
	tt.Frame()
	if a.paused != wasPaused {
		t.Fatal("tapping a bullet comment paused the video instead of the comment")
	}
	if s.dm.pick == nil {
		t.Fatalf("the tapped bullet comment was not paused: target=%+v picture=%+v touch=%+v dmOff=%v shown=%d", target, a.pictureBounds, a.touch, a.dmOff, len(s.dm.shown))
	}
	stood, ok := s.dm.pickedInfo(a, 0)
	if !ok || stood.Text != "点我暂停" {
		t.Fatalf("paused comment = %+v, %v", stood, ok)
	}
	button, ok := tt.Find("复制")
	if !ok || button.W <= 0 {
		t.Fatalf("no 复制 button beside the paused comment: %q", tt.Texts())
	}
	right := a.pictureBounds.X + stood.Rect.X + stood.Rect.W
	if button.X < right || button.X > right+40 {
		t.Fatalf("复制 at %+v is not beside the paused comment at %+v", button, stood.Rect)
	}
	// Playback moves on: the paused comment stays put, its neighbour does not.
	s.resume += 1500 * time.Millisecond
	tt.Advance(time.Second / 60)
	tt.Frame()
	still, ok := s.dm.pickedInfo(a, 0)
	if !ok || still.Rect != stood.Rect {
		t.Fatalf("paused comment moved from %+v to %+v while the video played on", stood.Rect, still.Rect)
	}
	var otherNow dmFlying
	for _, fl := range s.dm.shown {
		if fl.d.Text == "别停我" {
			otherNow = fl
		}
	}
	if otherNow.d.Text == "" || otherNow.x >= other.x {
		t.Fatalf("the neighbouring comment did not keep flying: was %+v, now %+v", other, otherNow)
	}
	fingerTap(tt, button.X+button.W/2, button.Y+button.H/2)
	tt.Frame()
	if copied != "点我暂停" {
		t.Fatalf("copying the paused comment got %q, want %q", copied, "点我暂停")
	}
	if s.dm.pick != nil {
		t.Fatal("copying left the comment paused")
	}
	if !tt.HasText(tl("文本已复制")) {
		t.Fatalf("copying gave no confirmation: %q", tt.Texts())
	}
}
