package app

import (
	"strconv"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
)

// The window speaks Simplified Chinese only. The code keeps its Chinese
// strings; tl is the single display hook and always returns the original
// Chinese text.

const langChinese = "zh-Hans"

// uiEnglish is kept as a permanently false flag for code paths that once
// offered an English interface. No English translation table ships anymore.
var uiEnglish atomic.Bool

func init() { syncMygoLocale() }

// setUILang is retained for settings compatibility and always selects Chinese.
func setUILang(string) { uiEnglish.Store(false) }

// syncMygoLocale keeps MyGo's own controls, menus and native dialogs Chinese.
func syncMygoLocale() {
	if langs := mygo.App.Languages(); len(langs) == 1 && langs[0] == langChinese {
		return
	}
	mygo.App.SetLanguages(langChinese)
}

// uiLang is the legacy language field for settings.json; Chinese is "".
func uiLang() string { return "" }

// tl returns s itself: Simplified Chinese is the only interface language.
func tl(s string) string { return s }

// english is retained for compatibility; no English translations exist.
func english(s string) string { return s }

// countEnglish formats a plain decimal count without English suffixes.
func countEnglish(n int64) string { return strconv.FormatInt(n, 10) }

// agoEnglish formats a date in Chinese.
func agoEnglish(t, now time.Time, d time.Duration) string {
	switch {
	case d < time.Hour:
		return strconv.Itoa(max(1, int(d.Minutes()))) + "分钟前"
	case d < 24*time.Hour:
		return strconv.Itoa(int(d.Hours())) + "小时前"
	case d < 48*time.Hour:
		return "1天前"
	case d < 7*24*time.Hour:
		return strconv.Itoa(int(d.Hours()/24)) + "天前"
	case t.Year() == now.Year():
		return t.Format("1月2日")
	default:
		return t.Format("2006年1月2日")
	}
}

// trSelect is ui.Select showing its Chinese options as they are.
func trSelect(c *ui.Context, selected *string, options []string) ui.Element {
	return styledSelect(c, selected, options)
}

// styledSelect matches ui.Select's look and returned trigger Element while
// guaranteeing an opaque popup panel background (#537). The root window theme
// leaves Background transparent so the native video layer shows through, which
// otherwise makes ui.Select popups outside themed dialogs translucent.
func styledSelect(c *ui.Context, selected *string, options []string) ui.Element {
	t := c.Theme()
	sel := ui.SelectBase(c, selected)
	b := sel.Trigger
	face := t.Surface
	if b.Pressed() {
		face = t.SurfacePressed
	} else if b.Hovered() {
		face = t.SurfaceHover
	}
	b.Padding(t.Space(1.5), t.Space(3.5)).Gap(t.Space(1.5)).Radius(t.Radius).
		Background(face).TextColor(t.Text).Justify(ui.SpaceBetween).MinWidth(t.Space(35))
	if t.Border.A > 0 {
		b.Border(1, t.Border)
	}
	b.Children(func() {
		ui.Text(c, *selected).SingleLine()
		ui.Box(c).Size(t.Space(2.5), t.Space(2.5)).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
			var path ui.Path
			path.MoveTo(r.X+r.W*0.1, r.Y+r.H*0.3).LineTo(r.X+r.W*0.5, r.Y+r.H*0.7).LineTo(r.X+r.W*0.9, r.Y+r.H*0.3)
			p.StrokePath(&path, 1.5, t.TextMuted)
		})
	})
	popupBg := t.Background
	if popupBg.A < 255 {
		popupBg = pal.popover
		if popupBg.A < 255 {
			popupBg = onOff(t.Dark, baseDark.Background, baseLight.Background)
		}
	}
	sel.Popup(func(panel ui.Element) {
		panel.Margin(t.Space(1), 0, 0, 0).Padding(t.Space(1)).Radius(t.Radius+2).
			Background(popupBg).Border(1, t.Border).
			Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, 0.18))
		ui.Scroll(c).Shrink(1).Children(func() {
			for _, opt := range options {
				item := sel.Item(opt).Padding(t.Space(1.5), t.Space(2.5)).Radius(t.Radius)
				switch {
				case item.Highlighted():
					item.Background(t.Accent).TextColor(t.AccentText)
				case opt == *selected:
					item.Background(t.Surface)
				}
				item.Children(func() { ui.Text(c, opt).SingleLine() })
			}
		})
	})
	return b
}
