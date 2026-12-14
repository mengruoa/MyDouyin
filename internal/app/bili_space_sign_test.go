package app

import (
	"context"
	"strings"
	"testing"

	"douyin/internal/bili"
)

// A space's long bio folds to two lines with 展开, which shows the rest, and
// 收起 folds it back.
func TestBiliSpaceLongSignExpands(t *testing.T) {
	sign := strings.Repeat("喜欢做一些抽象视频，十万粉你们指定女装或cos，", 10) + "简介最后一行在这里"
	svc := &stubBiliService{}
	svc.spaceProfileFn = func(_ context.Context, mid int64) (bili.SpaceProfile, error) {
		return bili.SpaceProfile{MID: mid, Name: "只因寄太美哦", Level: 6, Fans: 84000,
			Likes: 2635000, ArchiveCount: 75, Sign: sign}, nil
	}
	svc.spaceVideosFn = func(context.Context, int64, int, string, string) ([]bili.Video, bool, bool, error) {
		return nil, false, false, nil
	}
	a, tt := newBiliPlayingApp(t, svc)
	a.biliOpenSpace(777, "只因寄太美哦", "")
	tt.SetSize(1622, 1013)
	for i := 0; i < 6; i++ {
		tt.Frame()
	}
	waitUntil(t, a, tt, "the space's profile loaded", func() bool {
		top := a.bili.top()
		return top != nil && top.kind == biliPageSpace && top.space != nil && top.space.profileLoaded
	})
	tt.Frame()
	if !tt.HasText("展开") {
		t.Fatalf("a long bio has no 展开: %q", tt.Texts())
	}
	before, ok := tt.Find(sign)
	if !ok {
		t.Fatalf("the bio's text is missing: %q", tt.Texts())
	}
	if err := tt.Click("展开"); err != nil {
		t.Fatalf("click 展开: %v", err)
	}
	tt.Frame()
	after, _ := tt.Find(sign)
	if after.H <= before.H+2 {
		t.Fatalf("展开 did not show more of the bio: %v → %v", before.H, after.H)
	}
	if !tt.HasText("收起") {
		t.Fatalf("the opened bio has no 收起: %q", tt.Texts())
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatalf("click 收起: %v", err)
	}
	tt.Frame()
	if folded, _ := tt.Find(sign); folded.H > before.H+2 {
		t.Fatalf("收起 did not fold the bio: %v → %v", before.H, folded.H)
	}
}
