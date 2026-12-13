package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// The window's brand switcher: the pill at the top left opens brandMenu, a grid
// of the modes shown (three to a row, as justream's), and under it the window's
// own actions — 分屏, 副屏独立窗口, 退出. A tap on a card switches to that mode;
// dragging it splits (modeDrag).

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

	a.ensurePluginRegistry()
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

// brandMenuModeGrid is the modes in rows of three, as justream draws them: each
// a card with the mode's logo and its short name.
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

// brandMenuModeCard is one mode of the grid: its logo, its name, a check while
// it is the one showing, and 副 while it plays in the side pane.
func (a *app) brandMenuModeCard(c *ui.Context, m appMode) {
	active := a.mode == m
	onSide := a.split.on && m == a.split.side
	about := a.modeAboutOf(m)
	subtitle := about.sub
	if onSide {
		subtitle = onOff(a.split.detached, "在副屏窗口播放 · 点这里换到主屏", "在副栏播放 · 点这里换到主栏")
	}

	card := ui.ButtonBase(c.Key("mode:"+m.String())).Column().Grow(1).Shrink(1).MinWidth(0).Height(74).
		Padding(8, 4).Gap(6).Radius(10).Center().FocusRing(false).
		Label(tl("切换到 " + a.modeTitle(m))).Tooltip(tl(subtitle)).Drag(modeDrag{mode: m})
	switch {
	case card.Hovered():
		card.Background(pal.hover).Border(1, onOff(active || onSide, pal.accent, pal.hairline))
	case active:
		card.Background(pal.press).Border(1, pal.accent)
	case onSide:
		card.Background(pal.pillBg).Border(1, pal.accent)
	default:
		card.Background(pal.pillBg).Border(1, pal.hairline)
	}
	card.Children(func() {
		if active {
			ui.Box(c).Absolute().Top(6).Right(6).Size(12, 12).Center().Children(func() {
				ui.Icon(c, iconCheck).Size(12, 12).TextColor(pal.accent)
			})
		} else if onSide {
			ui.Box(c).Absolute().Top(5).Right(5).Padding(1, 4).Radius(4).Background(pal.press).Children(func() {
				ui.Text(c, tl("副")).FontSize(9.5).FontWeight(700).TextColor(pal.accent).SingleLine()
			})
		}
		ui.Image(c, a.modeLogo(m)).Size(30, 30)
		ui.Text(c, tl(about.short)).FontSize(12.5).FontWeight(onOff(active, 700, 500)).
			TextColor(onOff(active || card.Hovered(), pal.strong, pal.text)).SingleLine()
	})
	if card.Clicked() {
		a.switchMode(m)
	}
	if card.Dragging() { // the menu and its backdrop go, for the drop targets under them
		a.brandMenuOpen = false
	}
}

// brandActions is what the switcher does besides switching: 分屏 and its
// window, and quitting, which the frameless window has no button of its own
// for (#261).
func (a *app) brandActions(c *ui.Context) {
	action := func(key string, icon *ui.SVG, title, sub, keys string) bool {
		b := ui.ButtonBase(c.Key(key)).Row().Padding(8, 10).Gap(10).Radius(10).AlignItems(ui.Center).FocusRing(false).Label(tl(title))
		if b.Hovered() {
			b.Background(pal.hover)
		}
		b.Children(func() {
			ui.Box(c).Size(28, 28).Center().Children(func() { ui.Icon(c, icon).Size(18, 18).TextColor(pal.text) })
			ui.Column(c).Gap(2).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				ui.Text(c, tl(title)).FontSize(13).FontWeight(600).TextColor(pal.text).SingleLine()
				ui.Text(c, tl(sub)).FontSize(11.5).TextColor(pal.muted).SingleLine()
			})
			if keys != "" {
				ui.Text(c, tl(keys)).FontSize(11).TextColor(pal.faint).SingleLine()
			}
		})
		if b.Clicked() {
			a.brandMenuOpen = false
			return true
		}
		return false
	}
	_, playing := a.playback(a.mode)
	splitKey, pinKey, closeKey := a.splitKeyName(), "", ""
	if sideable(a.mode) && playing { // what splitKey does now
		pinKey = splitKey
	} else {
		closeKey = splitKey
	}
	if !a.split.on {
		sub := "副栏接着播上次的长视频，主栏照常用"
		if playing {
			sub = "这里在播的挪到副栏，主栏回到上一个模式"
		}
		if action("split-open", iconLayers, "分屏", sub, splitKey) {
			a.splitOpen()
		}
		winSub := "在独立副窗看直播、长视频或小说，主屏保持 100% 宽度"
		if sideable(a.mode) {
			winSub = "把当前频道弹出到副屏独立窗口，主屏切换看其他内容"
		}
		if action("split-window-open", iconExternalWindow, "副屏独立窗口", winSub, "") {
			a.openSplitWindow(onOff(sideable(a.mode), a.mode, modeNone))
		}
	} else if !a.split.detached {
		if action("split-window-detach", iconExternalWindow, "弹出独立窗口", "把副栏弹出到独立副窗，主屏恢复 100% 宽度", "") {
			a.detachSplitWindow()
		}
		if sideable(a.mode) && action("split-pin", iconPin, "固定到分屏", "把这里在播的挪到副栏", pinKey) {
			a.splitPin()
		}
		if action("split-close", iconClose, "退出分屏", "副栏停止播放，只留主栏", closeKey) {
			a.splitClose()
		}
	} else {
		if sideable(a.mode) && action("split-window-send", iconExternalWindow, "发送到副屏窗口", "把当前频道移入副屏独立窗口，主屏回到上一频道", pinKey) {
			a.openSplitWindow(a.mode)
		}
		if action("split-window-dock", iconPipBack, "收回分屏", "把副屏独立窗口收回主窗口并排显示", "") {
			a.dockSplitWindow()
		}
		if action("split-close", iconClose, "关闭副窗", "关闭副屏独立窗口并停止副屏播放", closeKey) {
			a.splitClose()
		}
	}
	if action("quit", iconLogout, "退出 MyDouyin", "关闭窗口并退出程序", "") {
		a.quit()
	}
}
