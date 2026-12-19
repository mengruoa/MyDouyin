package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// albumDescDialogOpen reports whether 抖音图文's full-description window is up.
func (a *app) albumDescDialogOpen() bool {
	return a.albumDescOpen && a.albumDescSlot != nil
}

func (a *app) closeAlbumDescDialog() {
	a.albumDescOpen, a.albumDescSlot = false, nil
}

// albumDescDialog shows a 图文 post's whole caption in a window centred over
// the player. The caption over the picture clamps to two lines, or eight when
// unfolded; the circled ellipsis beside 展开/收起 opens this for the rest. It
// is only for 图文 posts in 抖音's touch player, never ordinary videos.
func (a *app) albumDescDialog(c *ui.Context) {
	if !a.albumDescOpen {
		return
	}
	s := a.albumDescSlot
	p := a.cur()
	if s == nil || p == nil || a.mode != modeDouyin || !a.playerShell || !a.shellFits(s) ||
		p.idx < 0 || p.idx >= len(p.list) || p.list[p.idx] != s || !s.v.IsAlbum() || strings.TrimSpace(s.v.Desc) == "" {
		a.closeAlbumDescDialog()
		return
	}
	desc := strings.TrimSpace(s.v.Desc)
	w, h := c.Size()
	if w <= 0 {
		w = 960
	}
	if h <= 0 {
		h = 680
	}
	ui.DialogBase(c.Key("album-desc-full"), &a.albumDescOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.5))
		panel.Width(min(float32(620), max(float32(280), w-32))).MaxHeight(min(float32(560), max(float32(220), h-48))).
			Radius(14).Padding(20).Gap(12).Background(pal.raised).Border(1, pal.cardBorder).Label(tl("完整内容"))
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("完整内容")).FontSize(17).FontWeight(700).TextColor(pal.strong).Grow(1)
			if iconButton(c.Key("album-desc-full-x"), iconClose, 14, pal.muted, "关闭完整内容").Clicked() {
				a.closeAlbumDescDialog()
			}
		})
		ui.Scroll(c.Key("album-desc-full-body")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				var hovered bool
				a.descTextWindowAt(c, "album-desc-full-text", p, s, desc, 14, pal.text, pal.accent, &hovered)
			})
		})
		if ui.Button(c.Key("album-desc-full-close"), tl("关闭")).Clicked() {
			a.closeAlbumDescDialog()
		}
	})
	if !a.albumDescOpen {
		a.albumDescSlot = nil
	}
}
