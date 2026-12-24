package app

import (
	"fmt"
	"testing"
	"time"

	"douyin/internal/dy"
)

// A private post on one's personal works page wears a small lock at the top
// right of its cover; public works have none.
func TestPrivateWorksCoverHasLockBadge(t *testing.T) {
	private := dy.Video{
		ID: "private-video", Desc: "我的私密视频", Author: "我", Private: true,
		Cover: "https://img.example/private.jpg", Created: time.Unix(1797702436, 0),
	}
	public := dy.Video{
		ID: "public-video", Desc: "我的公开视频", Author: "我", Public: true,
		Cover: "https://img.example/public.jpg", Created: time.Unix(1797702000, 0),
	}
	p := &page{title: "作品", grid: true, done: true, covers: portraitCovers, list: []*slot{{v: private}, {v: public}}}
	a := withRoots(&app{pages: []*page{p}, posted: make(chan func(), 32)})
	a.img = newImages(func(string) ([]byte, error) { return nil, fmt.Errorf("offline") }, a.post)
	tt := newTester(a)
	tt.SetSize(1200, 860)
	for range 3 {
		tt.Frame()
	}
	badges := 0
	for _, text := range tt.Texts() {
		if text == "私密作品" {
			badges++
		}
	}
	if badges != 1 {
		t.Fatalf("private works page shows %d lock badges, want 1 for the private post: %q", badges, tt.Texts())
	}
	badge, ok := tt.Find("私密作品")
	if !ok || badge.W <= 0 || badge.H <= 0 {
		t.Fatalf("the private lock badge is not laid out: %+v", badge)
	}
	card, ok := tt.Access("我的私密视频")
	if !ok || card.Bounds.W <= 0 || card.Bounds.H <= 0 {
		t.Fatalf("the private card is not in the grid: %+v, %q", card.Bounds, tt.Texts())
	}
	// The lock sits in the cover's top-right corner, not on the title or by
	// the public card beside it.
	if badge.X <= card.Bounds.X+card.Bounds.W/2 || badge.X+badge.W > card.Bounds.X+card.Bounds.W {
		t.Fatalf("lock badge %+v is not at the right of private card %+v", badge, card.Bounds)
	}
	if badge.Y < card.Bounds.Y || badge.Y+badge.H > card.Bounds.Y+card.Bounds.H/2 {
		t.Fatalf("lock badge %+v is not at the top of private card %+v", badge, card.Bounds)
	}
	if badge.W < 16 || badge.W > 28 || badge.H != badge.W {
		t.Fatalf("lock badge should be a small round icon, got %+v", badge)
	}
	if pub, ok := tt.Access("我的公开视频"); ok {
		insidePublic := badge.X >= pub.Bounds.X && badge.X+badge.W <= pub.Bounds.X+pub.Bounds.W &&
			badge.Y >= pub.Bounds.Y && badge.Y < pub.Bounds.Y+pub.Bounds.H
		if insidePublic {
			t.Fatalf("the lock badge %+v is on the public card %+v", badge, pub.Bounds)
		}
	}
}
