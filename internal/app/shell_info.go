package app

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"
)

// shellInfoRow is one labelled fact in the touch player's 视频信息 dialog.
type shellInfoRow struct {
	Label string
	Value string
}

// shellVideoInfo draws the playback diagnostics opened from ⋯ → 视频信息.
func (a *app) shellVideoInfo(c *ui.Context, d shellData) {
	if !a.shell.infoOpen || d.Debug == nil {
		return
	}
	rows := a.shellInfoRows(d)
	ui.DialogBase(c.Key("shell-video-info"), &a.shell.infoOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.56))
		panel.Width(520).MaxHeight(620).Padding(18, 20).Gap(12).Radius(16).
			AlignItems(ui.Stretch).Background(pal.popover).Border(1, pal.popoverBd).
			Shadow(0, 18, 44, -10, pal.cardShadow).Label(tl("视频信息"))
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, iconInfo).Size(18, 18).TextColor(pal.accent)
			ui.Text(c, tl("视频信息")).FontSize(15).FontWeight(700).TextColor(pal.strong).Grow(1)
			if iconButton(c.Key("shell-info-close"), iconClose, 16, pal.muted, "关闭").Clicked() {
				a.shell.infoOpen = false
			}
		})
		ui.Box(c).Height(1).Background(pal.hairline)
		ui.Scroll(c.Key("shell-video-info-list")).MaxHeight(500).Gap(10).Children(func() {
			for i, row := range rows {
				if strings.TrimSpace(row.Value) == "" {
					continue
				}
				ui.Row(c.Key(fmt.Sprintf("shell-info-row:%d", i))).AlignItems(ui.Start).Gap(10).Children(func() {
					ui.Text(c, tl(row.Label)).FontSize(12).FontWeight(600).TextColor(pal.faint).Width(92).Shrink(0)
					ui.Text(c, row.Value).FontSize(12.5).TextColor(pal.text).Grow(1).Shrink(1).MinWidth(0)
				})
			}
		})
	})
}

// shellInfoRows combines the shell's common playback state with the mode's
// own stream and container details.
func (a *app) shellInfoRows(d shellData) []shellInfoRow {
	rows := []shellInfoRow{{Label: "播放平台", Value: a.shellPlatformName()}}
	if title := strings.TrimSpace(d.Title); title != "" {
		rows = append(rows, shellInfoRow{Label: "视频标题", Value: title})
	}
	if d.Live {
		rows = append(rows, shellInfoRow{Label: "播放状态", Value: "直播"})
	} else if d.Paused {
		rows = append(rows, shellInfoRow{Label: "播放状态", Value: "已暂停"})
	} else {
		rows = append(rows, shellInfoRow{Label: "播放状态", Value: "播放中"})
	}
	if d.Of > 0 || d.At > 0 {
		rows = append(rows, shellInfoRow{Label: "播放进度", Value: fmt.Sprintf("%s / %s（%d ms / %d ms）", clock(d.At), clock(d.Of), d.At.Milliseconds(), d.Of.Milliseconds())})
	}
	speed := d.Speed
	if speed <= 0 {
		speed = 1
	}
	rows = append(rows, shellInfoRow{Label: "播放倍速", Value: fmt.Sprintf("%gx", speed)})
	muted := "否"
	if d.Muted {
		muted = "是"
	}
	rows = append(rows, shellInfoRow{Label: "音量 / 静音", Value: fmt.Sprintf("%.0f%% / %s", d.Volume*100, muted)})
	if quality := shellLabel(d.Qualities, ""); quality != "" {
		rows = append(rows, shellInfoRow{Label: "当前清晰度", Value: quality})
	}
	if d.Debug != nil {
		rows = append(rows, d.Debug()...)
	}
	return rows
}

func (a *app) shellPlatformName() string {
	switch a.mode {
	case modeDouyin:
		return "抖音"
	case modeTikTok:
		return "TikTok"
	case modeHongguo:
		return "红果短剧"
	case modeBili:
		return "哔哩哔哩"
	}
	return "视频播放器"
}

// videoBackendRows describes the actual decoder a mode's player is using.
func videoBackendRows(vp videoPlayer) []shellInfoRow {
	if vp == nil {
		return []shellInfoRow{{Label: "解码器", Value: "尚未就绪"}}
	}
	var rows []shellInfoRow
	if w, h := vp.Size(); w > 0 && h > 0 {
		rows = append(rows, shellInfoRow{Label: "解码输出", Value: fmt.Sprintf("%d × %d", w, h)})
	}
	if sp, ok := vp.(*streamPlayer); ok {
		decoder := "软件解码"
		if sp.native {
			decoder = "原生硬件解码"
		}
		rows = append(rows, shellInfoRow{Label: "解码器", Value: decoder})
		if sp.engine != nil {
			state := "就绪"
			if sp.engine.Buffering() {
				state = "缓冲中"
			}
			rows = append(rows,
				shellInfoRow{Label: "缓冲状态", Value: state},
				shellInfoRow{Label: "已解码帧", Value: fmt.Sprintf("%d", sp.engine.PictureCount())},
			)
		}
	}
	return rows
}

func infoURLHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "无"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "本地 / 非 HTTP 地址"
	}
	return u.Host
}

func infoBitrate(bits int) string {
	if bits <= 0 {
		return "未知"
	}
	if bits >= 1000000 {
		return fmt.Sprintf("%.2f Mbps（%d bps）", float64(bits)/1000000, bits)
	}
	return fmt.Sprintf("%.0f kbps（%d bps）", float64(bits)/1000, bits)
}

func infoBytes(n int64) string {
	if n <= 0 {
		return "未知"
	}
	if n >= 1<<20 {
		return fmt.Sprintf("%.2f MB", float64(n)/(1<<20))
	}
	if n >= 1<<10 {
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
