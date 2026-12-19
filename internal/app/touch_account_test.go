package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/dy"
)

func accountTouchTestApp(t *testing.T) (*app, *ui.Tester, *page) {
	t.Helper()
	p := stub("推荐", 1)
	ready(t, p.list[0])
	a := withRoots(&app{pages: []*page{p}})
	a.me = dy.User{ID: "me", Name: "我", Signature: "签名", Followers: 12, Following: 3, Liked: 45}
	a.signedIn = true
	a.mine = map[string]*page{}
	for _, n := range mineTabs {
		a.mine[n] = stub(n, 1)
		a.mine[n].grid = true
	}
	a.mineTab = "作品"
	tt := newTester(a)
	tt.Frame()
	tt.Frame()
	return a, tt, p
}

func openAccountCardByFinger(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	r, ok := tt.Find("我")
	if !ok {
		t.Fatalf("no account capsule in the top bar: %q", tt.Texts())
	}
	if a.accountBtnRect.W <= 0 {
		t.Fatalf("the account capsule was not measured: %+v", a.accountBtnRect)
	}
	fingerTap(tt, r.X+r.W/2, r.Y+r.H/2)
	for range 8 {
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
	}
}

// A finger's single tap on 抖音's account capsule does not enter 我的: it
// pins the same card hover shows, and a second tap on the picture or the
// nickname in that card enters 我的.
func TestTouchAccountTapShowsCardThenAvatarOrNicknameOpensMine(t *testing.T) {
	for _, which := range []string{"avatar", "nickname"} {
		t.Run(which, func(t *testing.T) {
			a, tt, p := accountTouchTestApp(t)
			openAccountCardByFinger(t, a, tt)
			if !a.accountPinned {
				t.Fatal("the finger's tap did not pin the account card")
			}
			if a.cur() != p || a.isMine(a.cur()) {
				t.Fatalf("the finger's first tap entered %q instead of showing the card", a.cur().title)
			}
			if !tt.HasText("退出登录") || !tt.HasText("我的喜欢") || !tt.HasText("我的收藏") {
				t.Fatalf("the touch-opened card is not the hover card: %q", tt.Texts())
			}
			var target ui.Rect
			for _, in := range tt.AccessAll() {
				if in.Role != ui.RoleButton {
					continue
				}
				switch which {
				case "avatar":
					if in.Name == tl("进入我的主页") {
						target = in.Bounds
					}
				case "nickname":
					if in.Name == tl(a.me.Name) && in.Bounds.X >= a.accountRect.X && in.Bounds.X <= a.accountRect.X+a.accountRect.W {
						target = in.Bounds
					}
				}
			}
			if target.W <= 0 || target.H <= 0 {
				t.Fatalf("the card's %s is not a button: %+v, access=%+v", which, target, tt.AccessAll())
			}
			fingerTap(tt, target.X+target.W/2, target.Y+target.H/2)
			for range 3 {
				tt.Frame()
			}
			if !a.isMine(a.cur()) || a.cur() != a.mine["作品"] {
				t.Fatalf("tapping the card's %s opened %q, want 我的·作品", which, a.cur().title)
			}
			if a.accountPinned {
				t.Fatal("the account card stayed pinned after entering 我的")
			}
		})
	}
}

// A finger tapping away puts the pinned card away; a mouse's click on the
// capsule still goes straight to 我的 as it always did.
func TestTouchAccountCardDismissesOutsideAndMouseStillOpensMine(t *testing.T) {
	a, tt, p := accountTouchTestApp(t)
	openAccountCardByFinger(t, a, tt)
	if !tt.HasText("退出登录") {
		t.Fatalf("the card did not open: %q", tt.Texts())
	}
	fingerTap(tt, 600, 350)
	for range 20 {
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
	}
	if a.accountPinned || a.cur() != p {
		t.Fatalf("tapping away: pinned=%v page=%q", a.accountPinned, a.cur().title)
	}
	if tt.HasText("退出登录") {
		t.Fatalf("the pinned card stayed after a touch outside it: %q", tt.Texts())
	}

	a, tt, _ = accountTouchTestApp(t)
	r, ok := tt.Find("我")
	if !ok {
		t.Fatalf("no account capsule: %q", tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	for range 3 {
		tt.Frame()
	}
	if !a.isMine(a.cur()) || a.cur() != a.mine["作品"] {
		t.Fatalf("the mouse click opened %q, want 我的·作品 directly", a.cur().title)
	}
}
