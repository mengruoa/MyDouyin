package app

import "github.com/egoist/mygo/ui"

// shellDanmakuCopy draws the 复制 action beside a bullet comment a finger
// tapped. The comment itself stays still where it was caught, even as the
// picture and every other comment carry on; the button is beside it on the
// right where there is room, otherwise on the left or just below.
func (a *app) shellDanmakuCopy(c *ui.Context, d shellData, w, h float32) {
	if d.DanmakuPick == nil {
		return
	}
	picked, ok := d.DanmakuPick()
	if !ok {
		return
	}
	const buttonW, buttonH, gap, margin = float32(70), float32(32), float32(9), float32(8)
	r := picked.Rect
	x := r.X + r.W + gap
	y := r.Y + r.H/2 - buttonH/2
	if x+buttonW > w-margin {
		x = r.X - buttonW - gap
	}
	if x < margin {
		x = r.X + r.W/2 - buttonW/2
		y = r.Y + r.H + gap
		if y+buttonH > h-margin {
			y = r.Y - buttonH - gap
		}
	}
	x = max(margin, min(x, w-buttonW-margin))
	y = max(margin, min(y, h-buttonH-margin))
	b := ui.ButtonBase(c.Key("shell-dm-copy")).Absolute().Left(x).Top(y).Width(buttonW).Height(buttonH).
		ZIndex(86).Radius(buttonH/2).Background(ui.RGBA(0, 0, 0, 0.78)).
		Border(1, ui.RGBA(255, 255, 255, 0.28)).Shadow(0, 5, 14, -4, ui.RGBA(0, 0, 0, 0.45)).
		KeepFocus().Label(tl("复制"))
	if b.Hovered() || b.Pressed() {
		b.Background(ui.RGBA(38, 40, 48, 0.94))
	}
	b.Children(func() {
		ui.Icon(c, iconCopy).Size(13, 13).TextColor(white)
		ui.Text(c, tl("复制")).FontSize(13).FontWeight(600).TextColor(white)
	})
	if b.Clicked() {
		if err := copyText(picked.Text); err != nil {
			a.toast = "复制失败：" + err.Error()
		} else {
			a.toast = "文本已复制"
		}
		if d.OnDanmakuDismiss != nil {
			d.OnDanmakuDismiss()
		}
	}
}
