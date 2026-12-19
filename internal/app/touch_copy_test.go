package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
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

// Long-pressing text in a full-description dialog selects it and floats the
// same 复制 action over the dialog, not under its dimmed backdrop. Both
// 抖音图文's 完整内容 and B站's 完整简介 take it.
func TestTouchLongPressCopiesFullDescriptionDialogText(t *testing.T) {
	t.Run("douyin album", func(t *testing.T) {
		desc := strings.Repeat("这是一段抖音图文完整内容里的文字，用来长按选择并复制。\n", 12)
		v := albumVideo("p", 3, "")
		v.Desc = desc
		a, tt, _ := newAlbumApp(t, v)
		a.playerShell = true
		tt.SetSize(1200, 900)
		for range 3 {
			tt.Frame()
		}
		a.albumDescOpen, a.albumDescSlot = true, a.cur().list[0]
		tt.SetClipboard("")
		tt.Frame()
		tt.Frame()
		var dialog ui.Rect
		for _, in := range tt.AccessAll() {
			if in.Role == ui.RoleDialog && in.Name == tl("完整内容") {
				dialog = in.Bounds
			}
		}
		if dialog.W <= 0 {
			t.Fatalf("抖音图文's 完整内容 window did not open: %q", tt.Texts())
		}
		var r ui.Rect
		for _, in := range tt.AccessAll() {
			if in.Role == ui.RoleText && in.Name == tl(strings.TrimSpace(desc)) && in.Bounds.X >= dialog.X && in.Bounds.Y >= dialog.Y &&
				in.Bounds.X <= dialog.X+dialog.W && in.Bounds.Y <= dialog.Y+dialog.H {
				r = in.Bounds
			}
		}
		if r.W <= 0 || r.H <= 0 {
			t.Fatalf("the full-content text is not drawn in its dialog: dialog=%+v access=%+v", dialog, tt.AccessAll())
		}
		x, y := r.X+2, r.Y+r.H/2
		tt.TouchDown(31, x, y)
		tt.Advance(touchHold + 60*time.Millisecond)
		tt.Frame()
		copyBtn, ok := tt.Access("复制")
		if !ok || copyBtn.Bounds.W <= 0 {
			t.Fatalf("selecting text in 抖音图文's 完整内容 showed no 复制 action: %q", tt.Texts())
		}
		tt.TouchUp(31, x, y)
		tt.Frame()
		if _, ok := tt.Access("复制"); !ok {
			t.Fatalf("lifting the finger lost the 复制 action in the dialog: %q", tt.Texts())
		}
		if err := tt.Click("复制"); err != nil {
			t.Fatalf("click 复制 in 完整内容: %v", err)
		}
		tt.Frame()
		if got := tt.Clipboard(); got == "" {
			t.Fatalf("the dialog's 复制 action copied %q", got)
		}
		if _, ok := tt.Access("复制"); ok {
			t.Fatalf("the 复制 action stayed after copying dialog text: %q", tt.Texts())
		}
	})
	t.Run("bilibili description", func(t *testing.T) {
		svc := &stubBiliService{}
		a, tt := newBiliPlayingApp(t, svc)
		bp := a.bili.player
		desc := "哔哩哔哩完整简介里可以长按选中的正文"
		bp.video.Desc, bp.detail.Desc = desc, desc
		bp.descDialogOpen = true
		tt.SetSize(1400, 900)
		for range 6 {
			tt.Frame()
		}
		tt.SetClipboard("")
		var dialog ui.Rect
		for _, in := range tt.AccessAll() {
			if in.Role == ui.RoleDialog && in.Name == tl("完整简介") {
				dialog = in.Bounds
			}
		}
		if dialog.W <= 0 {
			t.Fatalf("B站's 完整简介 window did not open: %q", tt.Texts())
		}
		var r ui.Rect
		for _, in := range tt.AccessAll() {
			if in.Role == ui.RoleText && in.Name == tl(desc) && in.Bounds.X >= dialog.X && in.Bounds.Y >= dialog.Y &&
				in.Bounds.X <= dialog.X+dialog.W && in.Bounds.Y <= dialog.Y+dialog.H {
				r = in.Bounds
			}
		}
		if r.W <= 0 || r.H <= 0 {
			t.Fatalf("B站's description text is not drawn in its dialog: dialog=%+v access=%+v", dialog, tt.AccessAll())
		}
		x, y := r.X+2, r.Y+r.H/2
		tt.TouchDown(32, x, y)
		tt.Advance(touchHold + 60*time.Millisecond)
		tt.Frame()
		if _, ok := tt.Access("复制"); !ok {
			t.Fatalf("selecting text in B站's 完整简介 showed no 复制 action: %q", tt.Texts())
		}
		tt.TouchUp(32, x, y)
		tt.Frame()
		if err := tt.Click("复制"); err != nil {
			t.Fatalf("click 复制 in 完整简介: %v", err)
		}
		tt.Frame()
		if got := tt.Clipboard(); got == "" {
			t.Fatalf("B站 dialog's 复制 action copied %q", got)
		}
		if _, ok := tt.Access("复制"); ok {
			t.Fatalf("the 复制 action stayed after copying B站 dialog text: %q", tt.Texts())
		}
	})
}
