package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func fmtClock(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// Shared UI building blocks used by the retained long-video modes.

const (
	posterMinW   = 168
	posterGap    = 18
	wideCardMinW = 480

	playerDrawerDefaultMinW = 1060
)

var playerSpeeds = []float64{2, 1.5, 1.25, 1, 0.75, 0.5}

func playerPageInset(winW float32) float32 {
	return biliPageInset(winW)
}

func (a *app) posterCols(winW, inset float32) int {
	inner := max(360, winW-a.pageLeft()-inset*2-barGutter)
	return max(3, min(7, int((inner+posterGap)/(posterMinW+posterGap))))
}

func (a *app) modePill(c *ui.Context, key, label string, active bool) bool {
	btn := ui.ButtonBase(c.Key(key)).Height(28).PaddingX(12).Radius(14).Center().FocusRing(false).Label(tl(label))
	bg, tc := pal.pillBg, pal.muted
	switch {
	case active:
		bg, tc = pal.accent.Alpha(0.14), pal.accent
		btn.Border(1, pal.accent.Alpha(0.4))
	case btn.Hovered():
		bg, tc = pal.pillHoverBg, pal.text
		btn.Border(1, pal.pillBorder)
	default:
		btn.Border(1, pal.pillBorder)
	}
	btn.Background(bg).Children(func() {
		ui.Text(c, tl(label)).FontSize(12.5).FontWeight(onOff(active, 600, 500)).TextColor(tc).SingleLine()
	})
	return btn.Clicked()
}

func (a *app) underlineTab(c *ui.Context, key, label string, active bool) bool {
	btn := ui.ButtonBase(c.Key(key)).Column().Height(38).PaddingX(4).Justify(ui.Center).AlignItems(ui.Center).
		Gap(5).FocusRing(false).Label(tl(label))
	tc := pal.muted
	if active {
		tc = pal.accent
	} else if btn.Hovered() {
		tc = pal.text
	}
	btn.Children(func() {
		ui.Text(c, tl(label)).FontSize(14.5).FontWeight(onOff(active, 700, 500)).TextColor(tc).SingleLine()
		bar := ui.Box(c).Width(20).Height(2.5).Radius(2)
		if active {
			bar.Background(pal.accent)
		}
	})
	return btn.Clicked()
}

func (a *app) errorBanner(c *ui.Context, key, msg string, onRetry func()) {
	if msg == "" {
		return
	}
	ui.Row(c.Key("err:"+key)).Padding(14, 16).Gap(12).Radius(12).AlignItems(ui.Center).
		Background(pal.raised).Border(1, pal.accent.Alpha(0.32)).Children(func() {
		ui.Text(c, tl(msg)).FontSize(13).TextColor(pal.text).MaxLines(3).Grow(1).Shrink(1).MinWidth(0)
		if ui.Button(c.Key("retry:"+key), tl("重试")).Clicked() && onRetry != nil {
			onRetry()
		}
	})
}

func hasScore(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && s != "0" && s != "0.0"
}

const ytProxyHint = "当前账号已登录仍触发验证，通常是当前代理节点出口 IP 被 YouTube 风控，建议切换代理节点后点「重试」"
