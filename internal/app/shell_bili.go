package app

import (
	"fmt"
	"strings"
	"time"

	"douyin/internal/bili"
)

// biliShell is the touch player shell's data for a B站 video (shell.go): the
// layout is Douyin's — full screen picture, the caption at the foot left with
// the title between @UP 主 and the video's introduction, its tags written as
// #话题, 合集 as Douyin lists one, the comments at the right — and 投币, with
// its count, is one of ⋯'s rows.
func (a *app) biliShell(bp *biliPlayer) shellData {
	d := shellData{
		Author:     bp.video.Owner.Name,
		Date:       biliPublished(bp.video),
		Title:      bp.video.Title,
		Avatar:     bp.video.Owner.Avatar,
		Likes:      int(bp.video.Stat.Like),
		Comments:   int(bp.video.Stat.Reply),
		Shares:     int(bp.video.Stat.Share),
		Saves:      int(bp.video.Stat.Favorite),
		Liked:      bp.rel.Liked,
		Saved:      bp.rel.Favorited,
		Paused:     bp.paused,
		DanmakuOn:  !a.dmOff,
		HasDanmaku: true,
		Later:      bp.laterIn,
		Muted:      a.muted,
		Volume:     a.volume,
		Speed:      a.playSpeed(),
		FullScreen: a.fullScreen(),
		Coins:      int(bp.video.Stat.Coin),
		At:         bp.at(),
		Of:         bp.duration(),

		DanmakuText:         &bp.dmDraft,
		DanmakuBox:          &bp.dmInputBox,
		DanmakuSettingsOpen: &bp.dmSettingsOpen,

		OnToggle: func() { a.biliTogglePlay() },
		OnSeek: func(at time.Duration, commit bool) {
			if !commit {
				bp.dragging, bp.dragAt = true, ratioOf(at, bp.duration())
				return
			}
			bp.dragging = false
			a.biliSeek(bp, at)
		},
		OnLike: func() { a.biliToggleLike(bp) },
		OnComment: func() {
			if a.shell.comments { // a second tap puts them away, as Douyin's
				a.shell.comments, bp.drawerOpen = false, false
				return
			}
			a.shell.comments, bp.drawerOpen, bp.drawerTab = true, true, biliDrawerTabComments
		},
		OnShare:   func() { a.biliCopy("https://www.bilibili.com/video/"+bp.video.BVID, "已复制视频链接") },
		OnSave:    func() { a.biliOpenFavDialog(bp) },
		OnCoin:    func() { a.biliCoinVideo(bp, 2) },
		OnCopyLink: func() {
			a.biliCopy("https://www.bilibili.com/video/"+bp.video.BVID, "已复制视频链接")
		},
		OnAvatar: func() {
			a.biliCopy(fmt.Sprintf("https://space.bilibili.com/%d", bp.video.Owner.MID), "已复制 UP 主主页")
		},
		OnAuthor: func() {
			a.biliCopy(fmt.Sprintf("https://space.bilibili.com/%d", bp.video.Owner.MID), "已复制 UP 主主页")
		},
		OnLater: func() {
			if bp.laterIn {
				a.biliRemoveWatchLater(bp.video.AID)
				bp.laterIn = false
				return
			}
			a.biliAddWatchLater(bp.video.BVID)
			bp.laterIn = true
		},
		OnVolume:     func(v float64) { a.setVolume(v, v == 0) },
		OnMute:       func() { a.shellToggleMute() },
		OnFullScreen: func() { a.toggleFullScreen() },
		OnDanmaku: func() {
			a.dmOff = !a.dmOff
			if !a.dmOff && !bp.dmLoaded && !bp.dmLoading {
				bp.dmLoading = true
			}
		},
		OnDanmakuSend: func() { a.biliSendDanmaku(bp) },
		OnSpeed:       func(v float64) { a.setSpeed(a.mode, v) },
	}

	// 简介: the video's introduction, its tags written as Douyin writes 话题.
	intro := strings.TrimSpace(bp.video.Desc)
	if intro == "" && bp.detail.Desc != "" {
		intro = strings.TrimSpace(bp.detail.Desc)
	}
	d.Desc = shellTextOf(intro, shellTopics(bp.detail.Tags))

	// 分辨率: B站's definitions, the one playing marked.
	for _, q := range bp.pb.AcceptQualities {
		if q.Label == "" {
			continue
		}
		d.Qualities = append(d.Qualities, shellChoice{Label: q.Label, On: q.QN == bp.pb.Quality})
	}
	label := make(map[int]string, len(d.Qualities))
	for _, q := range bp.pb.AcceptQualities {
		label[q.QN] = q.Label
	}
	d.OnQuality = func(i int) {
		if i < 0 || i >= len(bp.pb.AcceptQualities) {
			return
		}
		q := bp.pb.AcceptQualities[i]
		a.biliSetQuality(q.QN, label[q.QN])
	}

	// 字幕: 关闭, then the tracks B站 gave.
	if len(bp.subtitles) > 0 {
		d.Subtitles = append(d.Subtitles, shellChoice{Label: "关闭字幕", On: bp.activeSubIdx < 0})
		for i, t := range bp.subtitles {
			name := t.Label
			if name == "" {
				name = t.Lang
			}
			d.Subtitles = append(d.Subtitles, shellChoice{Label: name, On: i == bp.activeSubIdx})
		}
		d.OnSubtitle = func(i int) {
			if i == 0 {
				a.biliSelectSubtitle(bp, -1)
				return
			}
			a.biliSelectSubtitle(bp, i-1)
		}
	}

	// 章节, as B站 marks them on its bar.
	for _, ch := range bp.chapters {
		d.Chapters = append(d.Chapters, shellChapter{At: ch.From, Title: ch.Title})
	}
	d.OnChapter = func(i int) {
		if i >= 0 && i < len(bp.chapters) {
			a.biliSeek(bp, bp.chapters[i].From)
		}
	}

	// 合集: B站's 选集 (a season's episodes, or a video's pages), listed as
	// Douyin lists 合集.
	switch {
	case bp.pgc != nil && len(bp.pgc.Episodes) > 0:
		d.EpisodesName = "合集 · " + bp.pgc.Title
		for i, ep := range bp.pgc.Episodes {
			title := ep.Title
			if title == "" {
				title = ep.LongTitle
			}
			if title == "" {
				title = fmt.Sprintf("第%d集", i+1)
			}
			d.Episodes = append(d.Episodes, shellEpisode{Title: title})
		}
		d.OnEpisode = func(i int) { a.biliPlayPGCEpisode(i) }
	case len(bp.detail.Pages) > 1:
		d.EpisodesName = "合集 · " + bp.video.Title
		for i, part := range bp.detail.Pages {
			title := part.Part
			if title == "" {
				title = fmt.Sprintf("P%d", part.Index)
			}
			d.Episodes = append(d.Episodes, shellEpisode{Title: fmt.Sprintf("P%d  %s", i+1, title)})
		}
		d.OnEpisode = func(i int) { a.biliPlayPart(i) }
	case bp.detail.Season != nil && len(bp.detail.Season.Episodes) > 1:
		d.EpisodesName = "合集 · " + bp.detail.Season.Title
		for _, ep := range bp.detail.Season.Episodes {
			d.Episodes = append(d.Episodes, shellEpisode{Title: ep.Title})
		}
	}
	return d
}

// shellToggleMute mutes the app, or brings its sound back, as the speaker does.
func (a *app) shellToggleMute() {
	if a.muted || a.volume == 0 {
		v := a.volume
		if v == 0 {
			v = 0.5
		}
		a.setVolume(v, false)
		return
	}
	a.setVolume(a.volume, true)
}

// biliShellFits tells that the touch player shell draws bp: a video that is
// not an error, and not playing in 小窗.
func (a *app) biliShellFits(bp *biliPlayer) bool {
	return a.playerShell && bp != nil && bp.errMsg == "" && !a.pipOn
}

// biliPublished is when a B站 video was posted, as Douyin writes a date.
func biliPublished(v bili.Video) string {
	if !v.PubDate.IsZero() {
		return ago(v.PubDate, time.Now())
	}
	return strings.TrimSpace(v.PubText)
}
