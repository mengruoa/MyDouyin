package app

import (
	"testing"
	"time"
)

// 抖音's 图文 posts use the touch player too: every picture lasts five
// seconds on a playback line, and the bar keeps the play button, time,
// volume and full-screen, without the controls a video has.
func TestTouchShellAlbumFiveSecondPicturesAndMinimalBar(t *testing.T) {
	a, tt, _ := newAlbumApp(t, albumVideo("p", 3, ""))
	a.playerShell = true
	tt.Frame()
	s := a.cur().list[0]
	a.showPhoto(s, 0)
	tt.Frame()

	d := a.douyinShell(a.cur(), s)
	if !d.Album || d.Of != 3*touchAlbumDwell || d.HasDanmaku {
		t.Fatalf("图文 shell data: album=%v duration=%v danmaku=%v", d.Album, d.Of, d.HasDanmaku)
	}
	if len(d.Qualities) != 0 || len(d.Subtitles) != 0 || len(d.Chapters) != 0 || d.OnLater != nil || d.OnSpeed != nil {
		t.Fatalf("a video's controls leaked into the 图文 bar: %+v", d)
	}
	for _, gone := range []string{"弹幕", "清晰度", "字幕", "倍速", "稍后再看", "连播", "查看原图", "小窗", "网页全屏", "图片进度", "下一张"} {
		if tt.HasText(gone) {
			t.Errorf("the 图文 touch bar still shows %q: %q", gone, tt.Texts())
		}
	}
	for _, want := range []string{"音量", "全屏"} {
		if _, ok := tt.Access(want); !ok {
			t.Errorf("the 图文 touch bar lacks %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasText("00:00 / 00:15") {
		t.Fatalf("the 图文 timeline does not count three pictures as 15 seconds: %q", tt.Texts())
	}

	run(a, tt, touchAlbumDwell-200*time.Millisecond)
	if s.clock.idx != 0 {
		t.Fatalf("picture changed before five seconds: %d after %v", s.clock.idx, touchAlbumDwell-200*time.Millisecond)
	}
	run(a, tt, 300*time.Millisecond)
	if s.clock.idx != 1 {
		t.Fatalf("the second picture did not come after five seconds: at %d", s.clock.idx)
	}
	d = a.douyinShell(a.cur(), s)
	if d.At < touchAlbumDwell || d.At >= touchAlbumDwell+time.Second {
		t.Fatalf("the timeline at the second picture is %v, want five seconds and a little", d.At)
	}
	// The bar hides itself while the picture plays; moving the pointer over
	// the stage brings it back with the time it is at.
	b := a.pictureBounds
	tt.Move(b.X+b.W/2, b.Y+b.H/2)
	tt.Frame()
	if !tt.HasText("00:05 / 00:15") {
		t.Fatalf("the timeline did not move to five seconds with the second picture: %q", tt.Texts())
	}
	// The old slideshow's dwell is still what the desktop bar uses.
	a.playerShell = false
	tt.Frame()
	if got := a.albumDwellFor(s, s.v.Album.Photos[0]); got != albumDwell {
		t.Fatalf("with the touch shell off, a picture dwells %v, want %v", got, albumDwell)
	}
}

// A finger swiping left on a 图文 picture brings the next one in, swiping
// right goes back, and each step starts its five seconds anew.
func TestTouchShellAlbumSwipeSwitchesPictures(t *testing.T) {
	a, tt, _ := newAlbumApp(t, albumVideo("p", 4, ""))
	a.playerShell = true
	tt.Frame()
	s := a.cur().list[0]
	a.showPhoto(s, 0)
	tt.Frame()
	b := a.pictureBounds
	if b.W <= 0 || b.H <= 0 {
		t.Fatalf("no stage bounds: %+v", b)
	}
	x, y := b.X+b.W*0.55, b.Y+b.H*0.42
	swipe := func(dx float32) {
		tt.TouchDown(1, x, y)
		tt.Frame()
		tt.TouchMove(1, x+dx, y)
		tt.Frame()
		tt.TouchUp(1, x+dx, y)
		tt.Frame()
	}
	swipe(-140)
	if s.clock.idx != 1 {
		t.Fatalf("a finger left on the picture shows %d, want the next (1)", s.clock.idx)
	}
	if got := s.clock.elapsed(tt.Now()); got > 200*time.Millisecond {
		t.Fatalf("switching pictures did not restart their five seconds: %v", got)
	}
	swipe(140)
	if s.clock.idx != 0 {
		t.Fatalf("a finger right on the picture shows %d, want the one before (0)", s.clock.idx)
	}
	swipe(-20)
	if s.clock.idx != 0 {
		t.Fatalf("a short sideways movement switched to picture %d", s.clock.idx)
	}
}

// Dragging the 图文 timeline goes to the picture and place on it that the
// five-seconds-a-picture line names.
func TestTouchShellAlbumTimelineSeeksPictures(t *testing.T) {
	a, tt, _ := newAlbumApp(t, albumVideo("p", 4, ""))
	a.playerShell = true
	tt.Frame()
	s := a.cur().list[0]
	a.showPhoto(s, 0)
	tt.Frame()
	bar, ok := tt.Find("进度")
	if !ok || bar.W <= 0 {
		t.Fatalf("no 图文 timeline: %+v", bar)
	}
	tt.Press(bar.X+bar.W*0.55, bar.Y+bar.H/2)
	tt.Frame()
	tt.Release(bar.X+bar.W*0.55, bar.Y+bar.H/2)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if s.clock.idx != 2 {
		t.Fatalf("pressing 55%% of the 20-second line shows picture %d, want 2", s.clock.idx)
	}
	if got := s.clock.elapsed(tt.Now()); got < time.Second || got > 2*time.Second {
		t.Fatalf("picture 3 resumed at %v into its five seconds, want about one second", got)
	}
}
