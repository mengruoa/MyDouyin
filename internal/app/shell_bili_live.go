package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// biliLiveShellFits tells that the touch player shell draws lp: a B站 live
// room not playing in 小窗.
func (a *app) biliLiveShellFits(lp *biliLivePlayer) bool {
	return a.playerShell && lp != nil && !a.pipOn
}

// biliLiveShell is the touch player shell's data for a B站 live room
// (shell.go), laid out like Douyin's live shell: the anchor and room
// introduction above the bar; 复位, B站's "看过" line, 弹幕 with its settings
// and input, then 分辨率 / 字幕 / 音量 / 全屏 on the bar; the avatar, the
// reserved 点赞 place, 评论, 分享 and ⋯ on the right.
func (a *app) biliLiveShell(lp *biliLivePlayer) shellData {
	room := lp.room
	watched := strings.TrimSpace(lp.watchedShow)
	if watched == "" {
		watched = "看过 --"
	}
	date := strings.TrimSpace(room.AreaName)
	if date == "" {
		date = "直播中"
	}
	link := fmt.Sprintf("https://live.bilibili.com/%d", room.RoomID)
	d := shellData{
		Author:       biliFirstNonEmpty(room.UName, fmt.Sprintf("房间 %d", room.RoomID)),
		Date:         date,
		Desc:         strings.TrimSpace(room.Title),
		Avatar:       room.Face,
		NoAt:         true,
		Live:         true,
		LikeReserved: true,
		LiveViewers:  watched,
		Paused:       lp.paused,
		DanmakuOn:    !a.dmOff,
		HasDanmaku:   true,
		Muted:        a.muted,
		Volume:       a.volume,
		FullScreen:   a.fullScreen(),

		DanmakuText:         &lp.chatDraft,
		DanmakuBox:          &lp.shellChatBox,
		DanmakuSettingsOpen: &lp.dmSettingsOpen,

		DrawAvatar: func(c *ui.Context, size float32) {
			a.biliAvatar(c, a.bili, room.Face, room.UName, size)
		},
		OnToggle: func() { a.biliToggleLivePlay() },
		OnReload: func() { a.biliLoadLiveStream(lp) },
		OnComment: func() {
			if a.shell.comments {
				a.shell.comments, lp.drawerOpen = false, false
				return
			}
			a.shell.comments, lp.drawerOpen = true, true
		},
		OnShare:    func() { a.biliCopy(link, "已复制直播间链接") },
		OnCopyLink: func() { a.biliCopy(link, "已复制直播间链接") },
		OnAvatar: func() {
			if room.UID > 0 {
				a.biliOpenSpace(room.UID, room.UName, room.Face)
			}
		},
		OnAuthor: func() {
			if room.UID > 0 {
				a.biliOpenSpace(room.UID, room.UName, room.Face)
			}
		},
		OnVolume:      func(v float64) { a.setVolume(v, v == 0) },
		OnMute:        a.shellToggleMute,
		OnFullScreen:  func() { a.toggleFullScreen() },
		OnDanmaku:     func() { a.dmOff = !a.dmOff },
		OnDanmakuSend: func() { a.biliSendLiveChat(lp) },
	}
	for _, q := range lp.pb.AcceptQualities {
		if q.Label == "" {
			continue
		}
		on := q.QN == lp.pb.Quality
		if lp.pb.Quality == 0 && lp.pb.QualityLabel != "" {
			on = q.Label == lp.pb.QualityLabel
		}
		d.Qualities = append(d.Qualities, shellChoice{Label: q.Label, On: on})
	}
	d.OnQuality = func(i int) {
		if i < 0 || i >= len(lp.pb.AcceptQualities) {
			return
		}
		a.biliLiveSetQuality(lp, lp.pb.AcceptQualities[i])
	}
	aiOn := a.aiSub.on
	d.Subtitles = []shellChoice{{Label: "关闭字幕", On: !aiOn}, {Label: "AI 字幕", On: aiOn}}
	d.OnSubtitle = func(i int) { a.setAISubEnabled(i == 1) }
	return d
}
