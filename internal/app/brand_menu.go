package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// The window's brand switcher: the pill at the top left opens brandMenu, a grid
// of the modes shown (three to a row), and under it the window's own actions:
// quitting, which the frameless window has no button of its own for (#261).

// brandMenu renders the floating glass mode-switcher popover and an outside
// click-catcher backdrop while a.brandMenuOpen is true.
func (a *app) brandMenu(c *ui.Context, x float32) {
	if !a.brandMenuOpen || len(a.modes.shown()) <= 1 {
		a.brandMenuOpen = false
		return
	}
	ui.Box(c.Key("brand-menu-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(70).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				a.brandMenuOpen = false
				return true
			}
			return false
		})

	modes := a.modes.shown()

	menu := ui.Column(c.Key("brand-menu")).Absolute().Top(50).Left(x).Width(312).Padding(8).Gap(6).Radius(14).
		Background(pal.popover).Border(1, pal.popoverBd).Shadow(0, 14, 34, -6, pal.cardShadow).ZIndex(75)
	menu.Children(func() {
		a.brandMenuModeGrid(c, modes)
		ui.Box(c).Height(1).Margin(2, 4).Background(pal.hairline)
		a.brandActions(c)
	})
}

const brandMenuGridColumns = 3

// brandMenuModeGrid is the modes in rows of three: each a card with the
// mode's logo and its short name.
func (a *app) brandMenuModeGrid(c *ui.Context, modes []appMode) {
	if len(modes) == 0 {
		return
	}
	cols := min(brandMenuGridColumns, len(modes))
	grid := ui.Column(c.Key("brand-menu-grid")).Gap(6)
	if len(modes) > 12 {
		grid = ui.Scroll(c.Key("brand-menu-grid")).MaxHeight(318).Gap(6)
	}
	grid.Children(func() {
		for start := 0; start < len(modes); start += cols {
			end := min(start+cols, len(modes))
			rowModes := modes[start:end]
			ui.Row(c.Key("brand-menu-row:" + strconv.Itoa(start/cols))).Gap(6).Children(func() {
				for _, m := range rowModes {
					a.brandMenuModeCard(c, m)
				}
				for pad := len(rowModes); pad < cols; pad++ {
					ui.Box(c).Grow(1).Shrink(1).MinWidth(0)
				}
			})
		}
	})
}

// brandMenuModeCard is one mode of the grid: its logo, its name and a check
// while it is the one showing.
func (a *app) brandMenuModeCard(c *ui.Context, m appMode) {
	active := a.mode == m
	about := a.modeAboutOf(m)

	card := ui.ButtonBase(c.Key("mode:"+m.String())).Column().Grow(1).Shrink(1).MinWidth(0).Height(74).
		Padding(8, 4).Gap(6).Radius(10).Center().FocusRing(false).
		Label(tl("切换到 " + a.modeTitle(m))).Tooltip(tl(about.sub))
	switch {
	case card.Hovered():
		card.Background(pal.hover).Border(1, onOff(active, pal.accent, pal.hairline))
	case active:
		card.Background(pal.press).Border(1, pal.accent)
	default:
		card.Background(pal.pillBg).Border(1, pal.hairline)
	}
	card.Children(func() {
		if active {
			ui.Box(c).Absolute().Top(6).Right(6).Size(12, 12).Center().Children(func() {
				ui.Icon(c, iconCheck).Size(12, 12).TextColor(pal.accent)
			})
		}
		ui.Image(c, a.modeLogo(m)).Size(30, 30)
		ui.Text(c, tl(about.short)).FontSize(12.5).FontWeight(onOff(active, 700, 500)).
			TextColor(onOff(active || card.Hovered(), pal.strong, pal.text)).SingleLine()
	})
	if card.Clicked() {
		a.switchMode(m)
	}
}

// brandActions is what the switcher does besides switching: quitting, which
// the frameless window has no button of its own for (#261).
func (a *app) brandActions(c *ui.Context) {
	b := ui.ButtonBase(c.Key("quit")).Row().Padding(8, 10).Gap(10).Radius(10).AlignItems(ui.Center).FocusRing(false).Label(tl("退出 MyDouyin"))
	if b.Hovered() {
		b.Background(pal.hover)
	}
	b.Children(func() {
		ui.Box(c).Size(28, 28).Center().Children(func() { ui.Icon(c, iconLogout).Size(18, 18).TextColor(pal.text) })
		ui.Column(c).Gap(2).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			ui.Text(c, tl("退出 MyDouyin")).FontSize(13).FontWeight(600).TextColor(pal.text).SingleLine()
			ui.Text(c, tl("关闭窗口并退出程序")).FontSize(11.5).TextColor(pal.muted).SingleLine()
		})
	})
	if b.Clicked() {
		a.brandMenuOpen = false
		a.quit()
	}
}
