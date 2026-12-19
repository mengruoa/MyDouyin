package app

import (
	"testing"
	"time"
)

// Holding a finger on a comment selects its text; dragging sideways extends
// the selection instead of swiping the sidebar, and the floating 复制 action
// copies it and puts the selection away.
func TestTouchLongPressDragsAndCopiesCommentText(t *testing.T) {
	a, tt, sh := sheetSwipeTestApp(t)
	tt.SetClipboard("")
	r, ok := tt.Find("评论页第一条")
	if !ok {
		t.Fatalf("comment text is not drawn: %q", tt.Texts())
	}
	x, y := r.X+1, r.Y+r.H/2
	tt.TouchDown(11, x, y)
	tt.Advance(touchHold + 60*time.Millisecond)
	tt.Frame()
	if !tt.HasText("复制") {
		t.Fatalf("holding on the comment showed no copy action: %q", tt.Texts())
	}
	tt.TouchMove(11, x+140, y)
	tt.Frame()
	tt.TouchUp(11, x+140, y)
	tt.Frame()
	if a.sheet != sh || sh.tab != sheetTabComments {
		t.Fatalf("dragging a text selection swiped the sidebar: open=%v tab=%v", a.sheet != nil, sh.tab)
	}
	if !tt.HasText("复制") {
		t.Fatalf("lifting the selecting finger lost the copy action: %q", tt.Texts())
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("click 复制: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "评论页第一条" {
		t.Fatalf("the copy action copied %q, want the selected comment", got)
	}
	if _, ok := tt.Access("复制"); ok {
		t.Fatalf("the copy action stayed after copying: %q", tt.Texts())
	}
	if !tt.HasText(tl("文本已复制")) {
		t.Fatalf("copying gave no confirmation: %q", tt.Texts())
	}
}
